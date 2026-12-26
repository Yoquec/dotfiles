package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Inside the jail.
const (
	nixStore = "/nix/store"
	// Everything nix knows about the store. Deleting it forgets every path.
	nixVar = "/nix/var"
	// Where nix keeps that. Unless it exists, nix does not use /nix at all:
	// it quietly makes a store of its own under the home directory.
	nixState = "/nix/var/nix"
	// The store paths the jail mounted at its previous launch.
	previousMounts = "/nix/var/jail/paths"
	// Keeps the mounted store paths out of garbage collection.
	gcRoots = "/nix/var/nix/gcroots/jail"
	// What is mounted in the jail, and from where.
	mountinfo = "/proc/self/mountinfo"
)

type preparer struct {
	nix nixTools
	// A closureInfo of the jail's packages: `store-paths` lists them and
	// `registration` describes them to nix.
	closure string
	// How large what the jail built or downloaded may grow, in bytes.
	budget int64
}

// definePrepare is `prepare`, which runs inside the jail, before the jailed
// program, which it then becomes. A store that cannot be prepared is
// reported, never fatal: the program starts anyway.
func definePrepare(flags *flag.FlagSet) func([]string) error {
	nixBin := flags.String("nix-bin", "", "Directory of the nix executables")
	closure := flags.String("closure", "", "closureInfo of the jail's packages, a `directory`")
	budget := flags.Int64("budget", 0, "Size in `bytes` above which the store is garbage collected")

	return func(program []string) error {
		if *nixBin == "" || *closure == "" || len(program) == 0 {
			return errors.New("prepare needs --nix-bin, --closure and the program to run")
		}
		p := preparer{nix: nixTools{bin: *nixBin}, closure: *closure, budget: *budget}

		// The store is in the hands of the jailed program between sessions,
		// which can leave it so that preparing it fails, or never ends. The
		// way out is the same for both: delete it.
		remove := ""
		if name := boundStore(mountinfo); name != "" {
			remove = "convict remove " + name
		}
		slow := time.AfterFunc(slowAfter, func() {
			if remove == "" {
				say("still preparing the store")
			} else {
				say("still preparing the store. If this never ends, stop the jail with Ctrl-C and delete the store with: %s", remove)
			}
		})
		err := p.prepare()
		slow.Stop()
		if err != nil {
			say("preparation failed (%v); nix may not work in this session", err)
			if remove != "" {
				say("if it fails again next time, deleting the store may help: %s", remove)
			}
		}
		return become(program)
	}
}

// How long preparing a store may take before something is said about it. It
// is normally a matter of a second or less.
const slowAfter = 10 * time.Second

// become turns this process into the program, found and run as a shell would.
func become(program []string) error {
	// The program may be named without a directory, to be found in PATH.
	executable, err := exec.LookPath(program[0])
	if errors.Is(err, exec.ErrDot) {
		err = nil // found through a relative entry of PATH, which is fine
	}
	if err == nil {
		err = syscall.Exec(executable, program, os.Environ())
	}
	if errors.Is(err, syscall.ENOEXEC) {
		// A script without a "#!" line: a shell runs those itself.
		if sh, shErr := exec.LookPath("sh"); shErr == nil {
			err = syscall.Exec(sh, append([]string{"sh", executable}, program[1:]...), os.Environ())
		}
	}
	// The statuses a shell exits with: not found, and found but not run.
	status := 126
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		status = 127
	}
	return &exitError{status, fmt.Errorf("cannot run %s: %w", program[0], err)}
}

func say(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "nix store: "+format+"\n", args...)
}

func (p preparer) prepare() error {
	packages, err := readLines(filepath.Join(p.closure, "store-paths"))
	if err != nil {
		return err
	}
	mounts, err := readStoreMounts(mountinfo)
	if err != nil {
		return err
	}

	// Every store path the jail mounts: its packages, plus whatever other
	// combinators bind at launch (`network` binds what the host's /etc
	// points to).
	mounted := union(packages, mounts.whole)

	// A path with only some file in it mounted cannot be described to nix,
	// and a build that needs it would fail.
	for _, path := range difference(mounts.partial, mounted) {
		say("warning: only part of %s is mounted; builds needing it will fail", path)
	}

	if err := makeStateDirs(); err != nil {
		return err
	}
	if err := p.removeStale(mounted, mounts); err != nil {
		return err
	}
	if err := p.register(packages, mounted); err != nil {
		return err
	}
	if err := pin(mounted); err != nil {
		return err
	}
	// Replaced rather than written to, whatever is there: see readRecord.
	if err := removeTree(previousMounts); err != nil {
		return err
	}
	if err := os.WriteFile(previousMounts, []byte(strings.Join(mounted, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return p.enforceBudget(mounted)
}

// removeStale deals with store paths the jail mounted last time and no longer
// does, because its packages changed. On disk such a path is now the empty
// directory it used to be mounted on, so it is deleted along with everything
// in the store that depended on it.
func (p preparer) removeStale(mounted []string, mounts storeMounts) error {
	gone := difference(readRecord(previousMounts), mounted)
	if len(gone) == 0 {
		return nil
	}
	// Only what the store still knows needs deleting. Asked in one go: the
	// record is as long as the jailed program made it.
	known, err := p.nix.allPaths()
	if err != nil {
		return err
	}
	isKnown := map[string]bool{}
	for _, info := range known {
		isKnown[info.path] = true
	}
	var dropped []string
	for _, path := range gone {
		if isKnown[path] {
			dropped = append(dropped, path)
		}
	}
	if len(dropped) == 0 {
		return nil
	}

	doomed, err := p.nix.referrersClosure(dropped)
	if err == nil {
		err = p.nix.deleteIgnoringLiveness(doomed)
	}
	if err == nil {
		say("%d mounted paths changed; removed %d paths that depended on them", len(dropped), len(doomed))
		return nil
	}
	say("could not clean up selectively, starting over")
	return resetStore(mounts)
}

// resetStore empties the store, leaving only what is mounted.
func resetStore(mounts storeMounts) error {
	if err := removeTree(nixVar); err != nil {
		return err
	}
	entries, err := os.ReadDir(nixStore)
	if err != nil {
		return err
	}
	keep := toSet(union(mounts.whole, mounts.partial))
	for _, entry := range entries {
		path := filepath.Join(nixStore, entry.Name())
		if keep[path] {
			continue
		}
		if err := removeTree(path); err != nil {
			return err
		}
	}
	return makeStateDirs()
}

func makeStateDirs() error {
	for _, dir := range []string{nixState, filepath.Dir(previousMounts)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// register tells the store which paths are mounted, so that it reuses them
// instead of trying to replace them. Left unknown, garbage collection would
// try to delete those mounts and abort with "cannot unlink ...: Device or
// resource busy", and so would a build that needs one of them.
func (p preparer) register(packages, mounted []string) error {
	// The packages come with a description.
	registration, err := os.Open(filepath.Join(p.closure, "registration"))
	if err != nil {
		return err
	}
	defer registration.Close()
	if err := p.nix.loadDB(registration); err != nil {
		return err
	}

	// The rest is described here.
	var described strings.Builder
	for _, path := range difference(mounted, packages) {
		if p.nix.isValid(path) {
			continue
		}
		info, err := p.nix.describe(path, mounted)
		if err != nil {
			return err
		}
		info.write(&described)
	}
	if described.Len() == 0 {
		return nil
	}
	return p.nix.loadDB(strings.NewReader(described.String()))
}

// pin keeps the mounted paths out of garbage collection.
func pin(mounted []string) error {
	if err := removeTree(gcRoots); err != nil {
		return err
	}
	if err := os.MkdirAll(gcRoots, 0o755); err != nil {
		return err
	}
	for _, path := range mounted {
		if err := os.Symlink(path, filepath.Join(gcRoots, filepath.Base(path))); err != nil {
			return err
		}
	}
	return nil
}

// enforceBudget garbage collects the store once what the jail itself put in
// it exceeds the budget. Everything unused goes: nix has no
// least-recently-used cleanup.
func (p preparer) enforceBudget(mounted []string) error {
	paths, err := p.nix.allPaths()
	if err != nil {
		return err
	}
	isMounted := toSet(mounted)
	var size int64
	for _, info := range paths {
		if !isMounted[info.path] {
			size += info.narSize
		}
	}

	const mb = 1000 * 1000
	switch {
	case size > p.budget:
		say("%d MB exceeds the %d MB budget; collecting garbage", size/mb, p.budget/mb)
		summary, err := p.nix.collectGarbage()
		if err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, summary)
	case size*100 >= p.budget*80:
		say("warning: %d MB used of the %d MB budget; everything is collected once it is exceeded", size/mb, p.budget/mb)
	}
	return nil
}

// storeMounts are the store paths with something mounted on them.
type storeMounts struct {
	// Mounted whole: the path itself is a mount point.
	whole []string
	// Mounted in part: some file or directory inside it is a mount point.
	partial []string
}

func readStoreMounts(file string) (storeMounts, error) {
	lines, err := readLines(file)
	if err != nil {
		return storeMounts{}, err
	}
	var mounts storeMounts
	for _, line := range lines {
		// "36 35 98:0 /root /mount/point rw,noatime - ext3 /dev/root rw"
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		name, inStore := strings.CutPrefix(fields[4], nixStore+"/")
		if !inStore {
			continue
		}
		if top, _, inside := strings.Cut(name, "/"); inside {
			mounts.partial = append(mounts.partial, nixStore+"/"+top)
		} else {
			mounts.whole = append(mounts.whole, nixStore+"/"+name)
		}
	}
	mounts.whole = union(mounts.whole)
	mounts.partial = union(mounts.partial)
	return mounts, nil
}

// readRecord reads the record of previous mounts, which the jailed program
// can write. Whatever is not the record prepare leaves counts as no record,
// and is replaced by one: a FIFO in its place, which would block the launch
// forever, a file that cannot be read, or one far larger than a list of
// mounts gets.
func readRecord(path string) []string {
	const largest = 1 << 20
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Size() > largest {
		return nil
	}
	lines, err := readLines(path)
	if err != nil {
		return nil
	}
	return lines
}

// boundStore names the store bound at /nix, as `convict remove` takes it. It
// goes by where that mount comes from, which ends in <jail>/<key>/store.
// There is no name for a throwaway store, which is not a mount of its own.
func boundStore(file string) string {
	lines, _ := readLines(file)
	name := ""
	for _, line := range lines {
		// "36 35 98:0 /root /mount/point rw,noatime - ext3 /dev/root rw"
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[4] != "/nix" {
			continue
		}
		// .../<jail>/<key>/store
		parts := strings.Split(fields[3], "/")
		if n := len(parts); n >= 4 && parts[n-1] == storeDirName && parts[n-2] != "" && parts[n-3] != "" {
			name = parts[n-3] + "/" + parts[n-2]
		}
	}
	return name
}

func readLines(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var lines []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		if line := scanner.Text(); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, scanner.Err()
}

func toSet(items []string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, item := range items {
		set[item] = true
	}
	return set
}

// union returns the items of all lists, sorted and without duplicates.
func union(lists ...[]string) []string {
	set := map[string]bool{}
	for _, list := range lists {
		for _, item := range list {
			set[item] = true
		}
	}
	items := make([]string, 0, len(set))
	for item := range set {
		items = append(items, item)
	}
	sort.Strings(items)
	return items
}

// difference returns the items of a that are not in b, in a's order.
func difference(a, b []string) []string {
	exclude := toSet(b)
	var items []string
	for _, item := range a {
		if !exclude[item] {
			items = append(items, item)
		}
	}
	return items
}
