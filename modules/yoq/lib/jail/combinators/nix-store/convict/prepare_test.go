package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestReadStoreMounts(t *testing.T) {
	mountinfo := filepath.Join(t.TempDir(), "mountinfo")
	os.WriteFile(mountinfo, []byte(strings.Join([]string{
		"1 0 0:1 / / rw - tmpfs tmpfs rw",
		"2 1 0:2 /cache/store /nix rw - btrfs /dev/x rw",
		"3 2 0:2 /nix/store/aaa-bash /nix/store/aaa-bash ro - btrfs /dev/x rw",
		"4 2 0:2 /nix/store/bbb-hosts /nix/store/bbb-hosts ro - btrfs /dev/x rw",
		"5 2 0:2 /nix/store/ccc-cacert/etc/ssl/ca.crt /nix/store/ccc-cacert/etc/ssl/ca.crt ro - btrfs /dev/x rw",
		"6 2 0:2 /nix/store/aaa-bash/bin/sh /nix/store/aaa-bash/bin/sh ro - btrfs /dev/x rw",
		"7 1 0:2 /nix/store/ddd-text /etc/hostname ro - btrfs /dev/x rw",
		"",
	}, "\n")), 0o644)

	got, err := readStoreMounts(mountinfo)
	if err != nil {
		t.Fatal(err)
	}
	want := storeMounts{
		whole:   []string{"/nix/store/aaa-bash", "/nix/store/bbb-hosts"},
		partial: []string{"/nix/store/aaa-bash", "/nix/store/ccc-cacert"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestSets(t *testing.T) {
	if got, want := union([]string{"b", "a"}, []string{"c", "a"}), []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("union = %v, want %v", got, want)
	}
	if got, want := difference([]string{"a", "b", "c"}, []string{"b"}), []string{"a", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("difference = %v, want %v", got, want)
	}
}

// The record of previous mounts is written by the jailed program. Whatever
// it puts in its place must not hold up the launch.
func TestReadRecord(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain")
	os.WriteFile(plain, []byte("/nix/store/aaa-bash\n"), 0o644)
	if lines := readRecord(plain); !reflect.DeepEqual(lines, []string{"/nix/store/aaa-bash"}) {
		t.Errorf("a plain file: %v", lines)
	}

	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	os.Symlink(fifo, link)
	unreadable := filepath.Join(dir, "unreadable")
	os.WriteFile(unreadable, []byte("/nix/store/aaa-bash\n"), 0o000)
	oneLongLine := filepath.Join(dir, "one-long-line")
	os.WriteFile(oneLongLine, []byte(strings.Repeat("x", 1<<20)), 0o644)
	huge := filepath.Join(dir, "huge")
	os.WriteFile(huge, []byte(strings.Repeat("/nix/store/aaa-bash\n", 100000)), 0o644)

	for _, path := range []string{fifo, link, dir, filepath.Join(dir, "missing"), unreadable, oneLongLine, huge} {
		read := make(chan []string, 1)
		go func() { read <- readRecord(path) }()
		select {
		case lines := <-read:
			if lines != nil {
				t.Errorf("%s: read %d lines, want nothing", path, len(lines))
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: reading it never returned", path)
		}
	}
}

func TestBoundStore(t *testing.T) {
	for name, test := range map[string]struct{ nix, want string }{
		"a store of its own": {"2 1 0:2 /home/me/.cache/jail-nix-store/claude/notes-d7ddd64f907a/store /nix rw - btrfs /dev/x rw", "claude/notes-d7ddd64f907a"},
		"in a subvolume":     {"2 1 0:2 /@home/me/.cache/jail-nix-store/claude/notes-d7ddd64f907a/store /nix rw - btrfs /dev/x rw", "claude/notes-d7ddd64f907a"},
		"something else":     {"2 1 0:2 /somewhere /nix rw - btrfs /dev/x rw", ""},
		"too short":          {"2 1 0:2 /store /nix rw - btrfs /dev/x rw", ""},
		"a throwaway store":  {"2 1 0:2 /nix/store/aaa-bash /nix/store/aaa-bash ro - btrfs /dev/x rw", ""},
	} {
		mountinfo := filepath.Join(t.TempDir(), "mountinfo")
		os.WriteFile(mountinfo, []byte("1 0 0:1 / / rw - tmpfs tmpfs rw\n"+test.nix+"\n"), 0o644)
		if got := boundStore(mountinfo); got != test.want {
			t.Errorf("%s: got %q, want %q", name, got, test.want)
		}
	}
}

// What a shell would run, prepare runs, and fails as a shell would.
func TestBecomeFailsLikeAShell(t *testing.T) {
	dir := t.TempDir()
	notExecutable := filepath.Join(dir, "not-executable")
	os.WriteFile(notExecutable, []byte("x"), 0o644)
	for program, want := range map[string]int{
		"no-such-program-anywhere":         127,
		filepath.Join(dir, "no-such-file"): 127,
		notExecutable:                      126,
	} {
		var failed *exitError
		if err := become([]string{program}); !errors.As(err, &failed) || failed.status != want {
			t.Errorf("%s: %v, want status %d", program, err, want)
		}
	}
}
