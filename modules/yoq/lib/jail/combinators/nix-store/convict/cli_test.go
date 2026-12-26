package main

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// makeStore creates a store as a jail would leave it, last used at the given
// time. Stores live under root, which the test must have made the cache.
func makeStore(t *testing.T, root, key string, lastUsed time.Time) store {
	t.Helper()
	s := store{jail: "jail", key: key, dir: filepath.Join(root, "jail-nix-store", "jail", key)}
	// A read-only directory, as store paths are.
	path := filepath.Join(s.dir, storeDirName, "store", "abc-package")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(path, "file"), []byte("x"), 0o444)
	os.Chmod(path, 0o555)
	if err := s.markUsed("/somewhere/" + key); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(filepath.Join(s.dir, lastUsedName), lastUsed, lastUsed)
	return s
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}

func TestRemoveUnused(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	// What remains has read-only parts, which the test's own cleanup cannot
	// delete.
	t.Cleanup(func() { removeTree(root) })

	longAgo := time.Now().Add(-48 * time.Hour)
	stale := makeStore(t, root, "stale-000000000000", longAgo)
	recent := makeStore(t, root, "recent-000000000000", time.Now())
	staleButOpen := makeStore(t, root, "open-000000000000", longAgo)
	held, err := lockFile(filepath.Join(staleButOpen.dir, lockName), false)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	// This is what the timer runs: stores in use are skipped, not an error.
	if err := invoke("remove", []string{"--unused", "1"}); err != nil {
		t.Fatal(err)
	}
	if exists(stale.dir) {
		t.Error("a store unused for longer than asked is still there")
	}
	if !exists(recent.dir) || !exists(staleButOpen.dir) {
		t.Error("a store that is recent or in use was removed")
	}
	// Nothing is left in the trash: only the two stores and the lock.
	if entries, _ := os.ReadDir(filepath.Dir(stale.dir)); len(entries) != 3 {
		t.Errorf("%d entries left, want 3", len(entries))
	}

	// Naming a store that is in use is an error; --all skips it quietly.
	if err := invoke("remove", []string{staleButOpen.name()}); err == nil {
		t.Error("removing a named store that is in use succeeded")
	}
	if err := invoke("remove", []string{"--all"}); err != nil {
		t.Fatal(err)
	}
	if exists(recent.dir) || !exists(staleButOpen.dir) {
		t.Error("--all did not remove exactly the stores not in use")
	}
}

func TestPrintListings(t *testing.T) {
	listings := []listing{
		{Store: "claude/website-3f06149eb026", Jail: "claude", Directory: "/home/me/website", State: "in use", Size: "2.3 GB", SizeBytes: 2300000000, LastUsed: "today", LastUsedAt: "2026-12-26T10:00:00+01:00"},
		{Store: "claude/notes-d7ddd64f907a", Jail: "claude", Directory: "/home/me/notes", State: "orphaned", Size: "640 MB", SizeBytes: 640000000, LastUsed: "12 days ago", LastUsedAt: "2026-12-14T10:00:00+01:00"},
	}
	for name, test := range map[string]struct{ format, want string }{
		"default": {defaultListFormat, "" +
			"STORE                        SIZE    LAST USED    STATE     DIRECTORY\n" +
			"claude/website-3f06149eb026  2.3 GB  today        in use    /home/me/website\n" +
			"claude/notes-d7ddd64f907a    640 MB  12 days ago  orphaned  /home/me/notes\n"},
		"template": {"{{.Store}}: {{.SizeBytes}}", "" +
			"claude/website-3f06149eb026: 2300000000\n" +
			"claude/notes-d7ddd64f907a: 640000000\n"},
		"table": {`table {{.Jail}}\t{{.LastUsedAt}}`, "" +
			"JAIL    LAST USED AT\n" +
			"claude  2026-12-26T10:00:00+01:00\n" +
			"claude  2026-12-14T10:00:00+01:00\n"},
	} {
		var out strings.Builder
		if err := printListings(&out, test.format, listings); err != nil {
			t.Errorf("%s: %v", name, err)
		} else if out.String() != test.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, out.String(), test.want)
		}
	}

	var out strings.Builder
	if err := printListings(&out, "json", listings[:1]); err != nil {
		t.Fatal(err)
	}
	if want := `{"Store":"claude/website-3f06149eb026","Jail":"claude","Directory":"/home/me/website","State":"in use","Size":"2.3 GB","SizeBytes":2300000000,"LastUsed":"today","LastUsedAt":"2026-12-26T10:00:00+01:00"}` + "\n"; out.String() != want {
		t.Errorf("json: got %s", out.String())
	}

	// No stores: a table still shows its header, anything else prints nothing.
	out.Reset()
	printListings(&out, defaultListFormat, nil)
	if !strings.HasPrefix(out.String(), "STORE") {
		t.Errorf("an empty table printed %q", out.String())
	}

	out.Reset()
	if err := printListings(&out, "{{.Nope}}", listings); err == nil || out.Len() > 0 {
		t.Errorf("an unknown field: err %v, printed %q", err, out.String())
	}
}

// A number of days too large to be a duration must match nothing, not
// everything.
func TestRemoveUnusedTakesAnyNumberOfDays(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	t.Cleanup(func() { removeTree(root) })
	fresh := makeStore(t, root, "fresh-000000000000", time.Now())
	old := makeStore(t, root, "old-000000000000", time.Now().Add(-400*24*time.Hour))

	for _, days := range []string{"106751", "106752", "999999", "1e300"} {
		if err := invoke("remove", []string{"--unused", days}); err != nil {
			t.Fatalf("--unused %s: %v", days, err)
		}
		if !exists(fresh.dir) || !exists(old.dir) {
			t.Fatalf("--unused %s removed a store used more recently than that", days)
		}
	}
	for _, days := range []string{"NaN", "Inf", "-Inf", "-1"} {
		if err := invoke("remove", []string{"--unused", days}); err == nil {
			t.Errorf("--unused %s was accepted", days)
		}
	}
	if !exists(fresh.dir) || !exists(old.dir) {
		t.Fatal("a rejected --unused removed a store")
	}

	if err := invoke("remove", []string{"--unused", "365"}); err != nil {
		t.Fatal(err)
	}
	if !exists(fresh.dir) || exists(old.dir) {
		t.Error("--unused 365 did not remove exactly the store unused for 400 days")
	}
}

// The scripts only pass on what convict answers: none of them may know a
// command or a flag, or it would have to change whenever they do.
func TestCompletionScriptsKnowNothing(t *testing.T) {
	for shell, marker := range map[string]string{
		"bash": "complete -F _convict convict",
		"zsh":  "#compdef convict",
		"fish": "complete -c convict",
	} {
		script := completionScripts[shell]
		for _, needed := range []string{marker, "convict " + completeCommand + " -- "} {
			if !strings.Contains(script, needed) {
				t.Errorf("the %s script does not contain %q", shell, needed)
			}
		}
		for _, c := range commands() {
			if c.name == completeCommand {
				continue
			}
			if strings.Contains(script, c.name) {
				t.Errorf("the %s script spells out the command %s", shell, c.name)
			}
			flags := c.flags()
			c.define(flags)
			flags.VisitAll(func(defined *flag.Flag) {
				if strings.Contains(script, "--"+defined.Name) {
					t.Errorf("the %s script spells out the flag --%s", shell, defined.Name)
				}
			})
		}
	}
	if err := invoke("completions", []string{"powershell"}); err == nil {
		t.Error("an unknown shell was accepted")
	}
	if err := invoke("completions", nil); err == nil {
		t.Error("no shell at all was accepted")
	}
}

func TestComplete(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	t.Cleanup(func() { removeTree(root) })
	makeStore(t, root, "notes-000000000000", time.Now())
	makeStore(t, root, "website-000000000000", time.Now())
	// A name that is a command to a shell is offered as the name it is.
	makeStore(t, root, "$(touch pwned)-000000000000", time.Now())

	const notes, website, hostile = "jail/notes-000000000000", "jail/website-000000000000", "jail/$(touch pwned)-000000000000"
	for typed, want := range map[string][]string{
		// The commands a person uses, not the combinator's.
		"":   {"list", "remove", "completions", "version", "help"},
		"re": {"remove"},
		"x":  nil,

		// list takes no arguments, so its flags are all there is to offer.
		"list ":              {"--format", "-q", "--quiet"},
		"list --f":           {"--format"},
		"list --quiet ":      {"--format", "-q"},
		"list --format ":     {"json"},
		"list --format j":    {"json"},
		"list --format x":    nil,
		"list --format=":     {"--format=json"}, // zsh and fish
		"list --format = ":   {"json"},          // bash
		"list --format =":    {"json"},          // bash, nothing typed yet
		"list --format json": {"json"},
		"list --quiet=":      nil,

		// remove takes stores: flags only once one is being typed.
		"remove ":                    {hostile, notes, website},
		"remove jail/n":              {notes},
		"remove -":                   {"--all", "--unused"},
		"remove --unused ":           nil, // a number of days
		"remove --unused 7 ":         {hostile, notes, website},
		"remove --unused=7 ":         {hostile, notes, website},
		"remove " + notes + " ":      {hostile, website},
		"remove " + notes + " --":    nil, // read as a store from here on
		"remove -- -":                nil,
		"remove --all " + notes + "": {notes},

		"completions ":        {"bash", "fish", "zsh"},
		"completions z":       {"zsh"},
		"help ":               {"list", "remove", "completions", "version", "help"},
		"help l":              {"list"},
		"ls --f":              {"--format"},
		"launch --":           nil,
		"prepare --":          nil,
		"nothing-such ":       nil,
		completeCommand + " ": nil,
	} {
		var got []string
		for _, found := range complete(strings.Split(typed, " ")) {
			got = append(got, found.word)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: offered %q, want %q", typed, got, want)
		}
	}

	// Descriptions come from where the commands and flags are defined.
	described := map[string]string{}
	for _, typed := range []string{"", "list --", "remove "} {
		for _, found := range complete(strings.Split(typed, " ")) {
			described[found.word] = found.description
		}
	}
	for word, want := range map[string]string{
		"remove":   "Remove one or more stores",
		"--format": "How to print each store: a Go template, or json",
		notes:      "/somewhere/notes-000000000000",
	} {
		if described[word] != want {
			t.Errorf("%s is described as %q, want %q", word, described[word], want)
		}
	}
}

// The help is laid out as podman's, from the table of commands.
func TestHelp(t *testing.T) {
	var out strings.Builder
	writeHelp(&out)
	if want := `Manage the private nix stores of jails

Usage:
  convict [command]

Available Commands:
  completions  Print the completion script for a shell
  help         Help about any command
  list         List the stores
  remove       Remove one or more stores
  version      Show the version of convict
`; out.String() != want {
		t.Errorf("the help of convict is\n%s\nwant\n%s", out.String(), want)
	}

	remove, _ := findCommand("remove")
	out.Reset()
	remove.writeHelp(&out)
	if want := `Remove one or more stores

Description:
  Deletes the named stores, the ones not used for some days, or all of them.

  A STORE is named as "convict list" prints it, and the name of each store
  removed is printed. Stores that a running jail is using are never deleted:
  they are skipped.

Usage:
  convict remove [options] [STORE...]

Examples:
  convict remove claude/dotfiles-b1f0df24705b
  convict remove --unused 30
  convict remove --all

Options:
      --all           Remove every store
      --unused days   Remove the stores not used for this many days
`; out.String() != want {
		t.Errorf("the help of remove is\n%s\nwant\n%s", out.String(), want)
	}

	// A short flag shares the line of the one it is short for, and the
	// other names of a command are listed.
	list, _ := findCommand("list")
	out.Reset()
	list.writeHelp(&out)
	for _, want := range []string{
		"\nAliases:\n  list, ls\n",
		"\n      --format string   How to print each store: a Go template, or json\n",
		"\n  -q, --quiet           Print only the names of the stores\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the help of list lacks %q:\n%s", want, out.String())
		}
	}

	// Every command has help that says how to call it and names its flags.
	for _, c := range commands() {
		out.Reset()
		c.writeHelp(&out)
		if !strings.HasPrefix(out.String(), c.summary+"\n") || !strings.Contains(out.String(), "\nUsage:\n  convict "+c.name) {
			t.Errorf("the help of %s:\n%s", c.name, out.String())
		}
		flags := c.flags()
		c.define(flags)
		flags.VisitAll(func(defined *flag.Flag) {
			if len(defined.Name) > 1 && !strings.Contains(out.String(), "--"+defined.Name) {
				t.Errorf("the help of %s does not mention --%s", c.name, defined.Name)
			}
		})
	}
}

func TestInvoke(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, name := range []string{"list", "ls"} {
		if err := invoke(name, []string{"--quiet"}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for command, want := range map[string]string{
		"nope": "Try 'convict --help'",
		"ls":   "See 'convict list --help'",
	} {
		var failed *exitError
		err := invoke(command, []string{"--no-such-flag"})
		if !errors.As(err, &failed) || failed.status != 2 || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want status 2 and %q", command, err, want)
		}
	}
}
