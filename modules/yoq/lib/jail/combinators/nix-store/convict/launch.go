package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// sessionLock keeps this session's store locked. It is released when this
// process ends, which is when the jail does: nothing inside the jail ever
// holds it. It is a global so that it is never garbage collected, which
// would close the file and with it release the lock.
var sessionLock *os.File

// defineLaunch is `launch`, which runs on the host. It is given the bwrap
// command that starts the jail, and runs it with the working directory's
// store bound at /nix.
func defineLaunch(flags *flag.FlagSet) func([]string) error {
	jail := flags.String("jail", "", "name of the jail")
	dieWithParent := flags.Bool("die-with-parent", false, "end the jail when the process that launched it ends")

	return func(bwrap []string) error {
		if *jail == "" || len(bwrap) == 0 {
			return errors.New("launch needs --jail and the bwrap command")
		}
		if *dieWithParent {
			if err := followParent(); err != nil {
				return err
			}
		}
		os.Exit(launch(*jail, bwrap))
		return nil
	}
}

// launch runs the jail and returns the status to exit with.
func launch(jail string, bwrap []string) int {
	warn := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, jail+": "+format+"\n", args...)
	}

	// Without a store of its own the jail still gets a working nix, in a
	// throwaway store: its own /nix, which is a tmpfs.
	var own store
	root, err := cacheRoot()
	if err == nil {
		own, err = claim(filepath.Join(root, jail))
	}
	claimed := err == nil
	problem := ""
	if claimed {
		problem = own.unusable()
	}
	switch {
	case errors.Is(err, errBusy):
		warn("another session is using this directory's nix store; using a throwaway one")
	case err != nil:
		warn("cannot use this directory's nix store (%v); using a throwaway one", err)
	case problem != "":
		// Not held on to, so that it can be removed while this session runs.
		sessionLock.Close()
		sessionLock, claimed = nil, false
		warn("this directory's nix store is broken: %s", problem)
		warn("using a throwaway one; delete the broken one with: convict remove %s", own.name())
	default:
		// First among bwrap's arguments, so that everything else the jail
		// binds under /nix lands on top of the store.
		bind := []string{"--bind", filepath.Join(own.dir, storeDirName), "/nix"}
		bwrap = append([]string{bwrap[0]}, append(bind, bwrap[1:]...)...)
	}

	status := run(bwrap)
	if claimed {
		// The store was in use until now, not just when the jail launched.
		own.touch()
	}
	return status
}

// followParent makes this process die when the one that started it does.
//
// A jail is normally meant to end with whatever launched it, and bwrap sees
// to that when it is that process's child. Here bwrap is this process's
// child instead, so this process has to pass the death on: it asks to be
// killed when its parent dies, and bwrap follows as it would have.
func followParent() error {
	parent := os.Getppid()
	// The request belongs to the thread that makes it, and lapses if that
	// thread ends. Tied to this goroutine, it lasts as long as the process.
	runtime.LockOSThread()
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, syscall.PR_SET_PDEATHSIG, uintptr(syscall.SIGKILL), 0); errno != 0 {
		return fmt.Errorf("cannot follow the parent process: %w", errno)
	}
	// Nothing is sent for a parent that was already gone.
	if os.Getppid() != parent {
		return errors.New("the process that launched the jail is gone")
	}
	return nil
}

// claim locks the working directory's store for this session, creating it
// if this is the first. It returns errBusy if another session has the store.
func claim(jailDir string) (store, error) {
	workspace, err := os.Getwd()
	if err == nil {
		workspace, err = filepath.EvalSymlinks(workspace)
	}
	if err != nil {
		return store{}, err
	}
	own := store{
		jail: filepath.Base(jailDir),
		key:  storeKey(workspace),
		dir:  filepath.Join(jailDir, storeKey(workspace)),
	}

	if err := os.MkdirAll(jailDir, 0o755); err != nil {
		return own, err
	}
	guard, err := lockFile(filepath.Join(jailDir, lockName), true)
	if err != nil {
		return own, err
	}
	defer guard.Close()

	if err := os.MkdirAll(filepath.Join(own.dir, storeDirName), 0o755); err != nil {
		return own, err
	}
	held, err := lockFile(filepath.Join(own.dir, lockName), false)
	if err != nil {
		return own, err
	}
	if err := own.markUsed(workspace); err != nil {
		held.Close()
		return own, err
	}
	sessionLock = held
	return own, nil
}

// markUsed records that the store is in use now, and by which directory.
func (s store) markUsed(workspace string) error {
	if err := os.WriteFile(filepath.Join(s.dir, workspaceName), []byte(workspace+"\n"), 0o644); err != nil {
		return err
	}
	return s.touch()
}

// touch records that the store was used now. It is called when a session
// starts and again when it ends, so a store's age counts from the end of its
// last session. A launcher that is killed never gets to the second: the age
// then counts from the start.
func (s store) touch() error {
	lastUsed := filepath.Join(s.dir, lastUsedName)
	if err := os.WriteFile(lastUsed, nil, 0o644); err != nil {
		return err
	}
	now := time.Now()
	return os.Chtimes(lastUsed, now, now)
}

// run runs the jail and waits for it, returning its exit status.
//
// This process stays around as bwrap's parent rather than becoming bwrap,
// because it is what holds the store's lock. Signals meant for the jail
// arrive here, so they are passed on.
func run(command []string) int {
	jail := exec.Command(command[0], command[1:]...)
	jail.Stdin, jail.Stdout, jail.Stderr = os.Stdin, os.Stdout, os.Stderr

	// A signal this process was started ignoring, as under nohup, stays
	// ignored, here and in the jail: asking to be notified of it would undo
	// that for both.
	var passedOn []os.Signal
	for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		if !signal.Ignored(sig) {
			passedOn = append(passedOn, sig)
		}
	}
	signals := make(chan os.Signal, 8)
	if len(passedOn) > 0 { // none would mean all of them
		signal.Notify(signals, passedOn...)
	}

	if err := jail.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "convict:", err)
		return 1
	}
	go func() {
		for sig := range signals {
			jail.Process.Signal(sig)
		}
	}()

	err := jail.Wait()
	var exited *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exited):
		if status, ok := exited.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal())
		}
		return exited.ExitCode()
	default:
		fmt.Fprintln(os.Stderr, "convict:", err)
		return 1
	}
}
