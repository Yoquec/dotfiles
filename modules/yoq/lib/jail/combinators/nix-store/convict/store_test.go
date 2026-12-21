package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreKey(t *testing.T) {
	// The key the shell version of the launcher gave this directory, so
	// that stores made by it are still found.
	if got, want := storeKey("/home/yoquec/.dotfiles"), "dotfiles-b1f0df24705b"; got != want {
		t.Errorf("storeKey = %q, want %q", got, want)
	}
	if got, want := storeKey("/srv/my project (v2)"), "my_project__v2_-"; !strings.HasPrefix(got, want) {
		t.Errorf("storeKey = %q, want it to start with %q", got, want)
	}
	if storeKey("/a/project") == storeKey("/b/project") {
		t.Error("two directories with the same name share a key")
	}
}

// inDir runs do with the given working directory.
func inDir(t *testing.T, dir string, do func()) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	do()
}

func TestClaim(t *testing.T) {
	jailDir := filepath.Join(t.TempDir(), "jail")
	workspace := filepath.Join(t.TempDir(), "project")

	inDir(t, workspace, func() {
		own, err := claim(jailDir)
		if err != nil {
			t.Fatal(err)
		}
		defer sessionLock.Close()

		if info, err := os.Stat(filepath.Join(own.dir, storeDirName)); err != nil || !info.IsDir() {
			t.Errorf("the store directory was not created: %v", err)
		}
		if real, _ := filepath.EvalSymlinks(workspace); own.workspace() != real {
			t.Errorf("workspace recorded as %q, want %q", own.workspace(), real)
		}
		if !own.inUse() {
			t.Error("a claimed store does not count as in use")
		}

		// A second session in the same directory must not get the store.
		first := sessionLock
		if _, err := claim(jailDir); !errors.Is(err, errBusy) {
			t.Errorf("second claim returned %v, want errBusy", err)
		}
		if sessionLock != first {
			t.Error("a failed claim replaced the session's lock")
		}
	})
}

// Launching a jail only ever adds: stores that have not been used for long
// are left for `remove` to delete.
func TestClaimRemovesNothing(t *testing.T) {
	jailDir := filepath.Join(t.TempDir(), "jail")
	old := store{jail: "jail", key: "old-000000000000", dir: filepath.Join(jailDir, "old-000000000000")}
	if err := os.MkdirAll(filepath.Join(old.dir, storeDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	longAgo := time.Now().Add(-1000 * 24 * time.Hour)
	os.Chtimes(old.dir, longAgo, longAgo)

	inDir(t, filepath.Join(t.TempDir(), "project"), func() {
		if _, err := claim(jailDir); err != nil {
			t.Fatal(err)
		}
		defer sessionLock.Close()
	})
	if _, err := os.Stat(old.dir); err != nil {
		t.Errorf("launching removed a store: %v", err)
	}
}

func TestDiscardRefusesStoreInUse(t *testing.T) {
	s := store{jail: "jail", key: "key", dir: filepath.Join(t.TempDir(), "key")}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	held, err := lockFile(filepath.Join(s.dir, lockName), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.discard(); !errors.Is(err, errBusy) {
		t.Errorf("discard of a store in use returned %v, want errBusy", err)
	}
	held.Close()
	if _, err := s.discard(); err != nil {
		t.Errorf("discard of an idle store: %v", err)
	}
}

// A tree far deeper than a path may be long, read-only at the bottom: what a
// jailed program can leave behind to keep its store from being deleted.
func TestRemoveTreeDeeperThanAPath(t *testing.T) {
	tree := filepath.Join(t.TempDir(), "tree")
	if err := os.Mkdir(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(tree)
	if err != nil {
		t.Fatal(err)
	}
	const name = "twenty-characters-00"
	for depth := 0; depth < 300; depth++ { // 6000 bytes of path
		if err := dir.Mkdir(name, 0o755); err != nil {
			t.Fatal(err)
		}
		child, err := dir.OpenRoot(name)
		if err != nil {
			t.Fatal(err)
		}
		dir.Close()
		dir = child
	}
	if err := dir.WriteFile("file", []byte("x"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := dir.Chmod(".", 0o555); err != nil {
		t.Fatal(err)
	}
	dir.Close()

	if err := removeTree(tree); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the tree is still there: %v", err)
	}
}

// Whatever a symlink in the tree points to is neither deleted nor touched.
func TestRemoveTreeStaysInside(t *testing.T) {
	base := t.TempDir()
	outside := filepath.Join(base, "outside")
	if err := os.Mkdir(outside, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(outside, 0o700) })
	secret := filepath.Join(base, "secret")
	os.WriteFile(secret, []byte("x"), 0o640)

	tree := filepath.Join(base, "tree")
	os.MkdirAll(filepath.Join(tree, "store"), 0o555)
	os.Chmod(filepath.Join(tree, "store"), 0o755)
	os.Symlink(outside, filepath.Join(tree, "store", "to-directory"))
	os.Symlink(secret, filepath.Join(tree, "store", "to-file"))
	os.Symlink("../../outside", filepath.Join(tree, "store", "relative"))
	os.Chmod(filepath.Join(tree, "store"), 0o555)

	if err := removeTree(tree); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(outside); err != nil || info.Mode().Perm() != 0o500 {
		t.Errorf("the directory outside the tree was touched: %v, %v", info, err)
	}
	if info, err := os.Stat(secret); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("the file outside the tree was touched: %v, %v", info, err)
	}
}

// The same, against a program that still has the tree and swaps a directory
// for a symlink while the tree is being deleted.
func TestRemoveTreeStaysInsideUnderARace(t *testing.T) {
	base := t.TempDir()
	victim := filepath.Join(base, "victim")
	os.WriteFile(victim, []byte("x"), 0o640)
	dir := filepath.Join(base, "tree", "store")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const count = 3000
	entry := func(i int) string { return filepath.Join(dir, fmt.Sprintf("x%04d", i)) }
	for i := 0; i < count; i++ {
		if err := os.Mkdir(entry(i), 0o555); err != nil {
			t.Fatal(err)
		}
	}

	swapped := make(chan struct{})
	go func() {
		defer close(swapped)
		// Once the deletion has started on the first entries, swap the last.
		for {
			if info, err := os.Lstat(entry(0)); err != nil || info.Mode().Perm() == 0o700 {
				break
			}
		}
		os.Rename(entry(count-1), filepath.Join(dir, "moved"))
		os.Symlink(victim, entry(count-1))
	}()
	removeTree(filepath.Join(base, "tree"))
	<-swapped

	if info, err := os.Stat(victim); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("a file outside the tree was touched: %v, %v", info, err)
	}
}

// A store's age counts from the end of its last session: a long session
// must not leave behind a store that already looks old.
func TestTouchMakesAStoreRecent(t *testing.T) {
	s := store{jail: "jail", key: "key", dir: t.TempDir()}
	if err := s.markUsed("/somewhere"); err != nil {
		t.Fatal(err)
	}
	longAgo := time.Now().Add(-40 * 24 * time.Hour)
	os.Chtimes(filepath.Join(s.dir, lastUsedName), longAgo, longAgo)
	if time.Since(s.lastUsed()) < 39*24*time.Hour {
		t.Fatal("the store does not look old to begin with")
	}

	if err := s.touch(); err != nil {
		t.Fatal(err)
	}
	if age := time.Since(s.lastUsed()); age > time.Minute {
		t.Errorf("after a session ended the store is %v old", age)
	}
}

func TestUnusable(t *testing.T) {
	s := store{jail: "jail", key: "key", dir: t.TempDir()}
	outer := filepath.Join(s.dir, storeDirName) // /nix in the jail
	inner := filepath.Join(outer, "store")      // /nix/store in the jail
	t.Cleanup(func() { os.Chmod(outer, 0o755); os.Chmod(inner, 0o755) })
	expect := func(what, want string) {
		t.Helper()
		if got := s.unusable(); !strings.Contains(got, want) || (want == "" && got != "") {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}

	os.MkdirAll(outer, 0o755)
	expect("a new store, without /nix/store yet", "")
	os.Mkdir(inner, 0o755)
	expect("a store with a /nix/store directory", "")
	os.Chmod(inner, 0o555)
	expect("a read-only /nix/store", "")

	// What the jailed program can do to keep the next jail from starting.
	os.Chmod(inner, 0o000)
	expect("/nix/store without permissions", "/nix/store in it cannot be entered")
	os.Chmod(inner, 0o755)
	os.Chmod(outer, 0o000)
	expect("/nix without permissions", "/nix in it cannot be entered")
	os.Chmod(outer, 0o755)

	os.Remove(inner)
	os.WriteFile(inner, nil, 0o644)
	expect("a file in place of /nix/store", "/nix/store in it is not a directory")
	os.Remove(inner)
	os.Symlink(s.dir, inner)
	expect("a symlink in place of /nix/store", "/nix/store in it is not a directory")
}
