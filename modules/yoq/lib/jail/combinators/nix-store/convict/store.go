package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Where the stores live on the host. There is one per jail and working
// directory:
//
//	~/.cache/jail-nix-store/<jail>/lock                serialises the changes below
//	                              /<key>/store         bound at /nix
//	                                    /lock          held while a jail uses the store
//	                                    /last-used     its mtime is when it was last used
//	                                    /workspace     the directory it belongs to
//	                              /.trash-*            stores on their way out
//
// Only `store` is ever visible inside a jail.
//
// Claiming a store for a session and taking one away to remove it both
// happen under the jail's lock. So whoever holds that lock can ask
// whether a store is in use and act on the answer.
const (
	storeDirName  = "store"
	lockName      = "lock"
	lastUsedName  = "last-used"
	workspaceName = "workspace"
	trashPrefix   = ".trash-"
)

type store struct {
	jail string
	key  string
	dir  string
}

// name is how the store is shown to and named by the user.
func (s store) name() string { return s.jail + "/" + s.key }

func cacheRoot() (string, error) {
	if dir := os.Getenv("XDG_CACHE_HOME"); dir != "" {
		return filepath.Join(dir, "jail-nix-store"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "jail-nix-store"), nil
}

// storeKey names the store of a working directory: the directory's name, to
// be recognisable, and a hash of its full path, to be unique.
func storeKey(workspace string) string {
	// Without leading dots: hidden entries next to the stores are trash.
	name := []byte(strings.TrimLeft(filepath.Base(workspace), "."))
	for i, c := range name {
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		case c == '.', c == '_', c == '-':
		default:
			name[i] = '_'
		}
	}
	sum := sha256.Sum256([]byte(workspace))
	return fmt.Sprintf("%s-%x", name, sum[:6])
}

// listJails returns the directory of every jail that has stores.
func listJails(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var jails []string
	for _, entry := range entries {
		if entry.IsDir() {
			jails = append(jails, filepath.Join(root, entry.Name()))
		}
	}
	return jails, nil
}

// listStores returns the stores of one jail.
func listStores(jailDir string) ([]store, error) {
	entries, err := os.ReadDir(jailDir)
	if err != nil {
		return nil, err
	}
	var stores []store
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			stores = append(stores, store{
				jail: filepath.Base(jailDir),
				key:  entry.Name(),
				dir:  filepath.Join(jailDir, entry.Name()),
			})
		}
	}
	return stores, nil
}

// lastUsed is when a jail last launched with the store.
func (s store) lastUsed() time.Time {
	info, err := os.Stat(filepath.Join(s.dir, lastUsedName))
	if err != nil {
		// Never marked: go by the directory itself.
		if info, err = os.Stat(s.dir); err != nil {
			return time.Time{}
		}
	}
	return info.ModTime()
}

// workspace is the directory the store belongs to.
func (s store) workspace() string {
	content, err := os.ReadFile(filepath.Join(s.dir, workspaceName))
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(content), "\n")
}

// unusable says why a jail can no longer start with the store, or nothing if
// it can. bwrap mounts the jail's packages under /nix/store and then runs
// one of them. Both fail unless /nix and /nix/store are directories that can
// be entered, and the jailed program is free to make them something else.
func (s store) unusable() string {
	inside := filepath.Join(s.dir, storeDirName)
	for _, dir := range []struct{ path, inJail string }{
		{inside, "/nix"},
		{filepath.Join(inside, "store"), "/nix/store"},
	} {
		info, err := os.Lstat(dir.path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "" // a new store: bwrap creates it
		case err != nil:
			return fmt.Sprintf("%s in it cannot be looked at (%v)", dir.inJail, err)
		case !info.IsDir():
			return fmt.Sprintf("what should be %s in it is not a directory", dir.inJail)
		case info.Mode().Perm()&0o500 != 0o500:
			return fmt.Sprintf("%s in it cannot be entered: its permissions are %04o", dir.inJail, info.Mode().Perm())
		}
	}
	return ""
}

// lockFile takes an exclusive lock on path, creating it if needed. The lock
// lasts until the returned file is closed, or the process ends. If wait is
// false and someone else holds the lock, it returns errBusy.
func lockFile(path string, wait bool) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := flock(file, wait); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

var errBusy = errors.New("in use")

func flock(file *os.File, wait bool) error {
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	for {
		err := syscall.Flock(int(file.Fd()), how)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			return errBusy
		default:
			return err
		}
	}
}

// inUse reports whether a jail is running with the store. Only meaningful
// while holding the jail's lock.
func (s store) inUse() bool {
	file, err := os.OpenFile(filepath.Join(s.dir, lockName), os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	return errors.Is(flock(file, false), errBusy)
}

// discard takes a store that is not in use out of circulation, by moving it
// to the trash, and returns where it went. Deleting it from there can take a
// while and needs no lock. The caller must hold the jail's lock.
//
// Only `remove` discards and deletes. Launching a jail never does.
func (s store) discard() (trash string, err error) {
	if s.inUse() {
		return "", errBusy
	}
	trash, err = os.MkdirTemp(filepath.Dir(s.dir), trashPrefix)
	if err != nil {
		return "", err
	}
	return trash, os.Rename(s.dir, filepath.Join(trash, s.key))
}

// emptyTrash deletes the discarded stores of a jail: what a removal that was
// interrupted, or that failed, left behind.
func emptyTrash(jailDir string) error {
	entries, err := os.ReadDir(jailDir)
	if err != nil {
		return err
	}
	var failed error
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), trashPrefix) {
			if err := removeTree(filepath.Join(jailDir, entry.Name())); err != nil {
				failed = err
			}
		}
	}
	return failed
}

// removeTree deletes a directory tree that a jailed program filled, whatever
// its shape. Store paths are read-only, so every directory is made writable
// first.
//
// That is done from one open directory to the next rather than by spelling
// out paths. It therefore works however deep the tree is, and a symlink
// cannot lead it outside the tree: one that points out is refused.
func removeTree(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil && info.IsDir() {
		os.Chmod(path, 0o700)
		if top, err := os.OpenRoot(path); err == nil {
			makeWritable(top)
			top.Close()
		}
	}
	return os.RemoveAll(path)
}

// makeWritable gives the owner full access to every directory under dir.
// What it cannot reach is left for the deletion to report.
func makeWritable(dir *os.Root) {
	listing, err := dir.Open(".")
	if err != nil {
		return
	}
	entries, _ := listing.ReadDir(-1)
	listing.Close()
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir.Chmod(entry.Name(), 0o700)
		if child, err := dir.OpenRoot(entry.Name()); err == nil {
			makeWritable(child)
			child.Close()
		}
	}
}
