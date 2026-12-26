// convict gives a jailed program a private Nix store, so that it can
// `nix build` without reaching the host's nix daemon or store.
//
// It is one binary with three jobs:
//
//   - launch runs on the host, around bwrap. It picks the store that belongs
//     to the working directory, binds it at /nix and keeps it locked for as
//     long as the jail runs. (launch.go)
//   - prepare runs inside the jail, before the jailed program. It tells the
//     store which paths the jail mounts, removes what a changed jail left
//     behind and keeps the store within its budget. (prepare.go)
//   - list and remove are for the user, to see the stores and delete them.
//     (cli.go)
//
// The host only ever creates, locks, renames, measures and deletes store
// directories. It never runs nix on them or interprets their contents: they
// are written by the jailed program.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
)

// command is one of convict's commands. Everything known about a command is
// here, and running it, completing it in a shell and its help all go by it:
// a new flag or command needs nothing else to change.
type command struct {
	name string
	// Other names it goes by.
	aliases []string
	// What it does, in a few words.
	summary string
	// The same at length, for its help. Optional.
	description string
	// What follows its name and options on the command line, as its help
	// shows it.
	operands string
	// Command lines for its help to show. Optional.
	examples []string
	// Used by the combinator rather than by a person. Shells do not offer
	// it, and the list of commands leaves it out.
	internal bool
	// define declares the command's flags, and returns what runs the command
	// once they are parsed, given the arguments that follow them.
	define func(flags *flag.FlagSet) func(args []string) error
	// What the command's arguments can be, for a shell to offer.
	arguments func() []candidate
	// Likewise, what the value of a flag can be, by the flag's name.
	values map[string]func() []candidate
}

const summary = "Manage the private nix stores of jails"

func commands() []command {
	return []command{
		{
			name:    "list",
			aliases: []string{"ls"},
			summary: "List the stores",
			description: `Shows every store there is: one per jail and working directory.

A store is "in use" while a jail runs with it, "orphaned" when its directory
no longer exists, and "idle" otherwise.

The format is a Go template over the fields Store, Jail, Directory, State,
Size, SizeBytes, LastUsed and LastUsedAt. Starting it with "table " adds a
header and aligns the columns, which \t separates. The format "json" prints
one object per line.`,
			examples: []string{
				`convict list`,
				`convict list --quiet`,
				`convict list --format '{{.Store}}: {{.Size}}'`,
				`convict list --format 'table {{.Store}}\t{{.State}}'`,
				`convict list --format json`,
			},
			define: defineList,
			values: map[string]func() []candidate{"format": listFormats},
		},
		{
			name:    "remove",
			summary: "Remove one or more stores",
			description: `Deletes the named stores, the ones not used for some days, or all of them.

A STORE is named as "convict list" prints it, and the name of each store
removed is printed. Stores that a running jail is using are never deleted:
they are skipped.`,
			operands: "[STORE...]",
			examples: []string{
				`convict remove claude/dotfiles-b1f0df24705b`,
				`convict remove --unused 30`,
				`convict remove --all`,
			},
			define:    defineRemove,
			arguments: storeNames,
		},
		{
			name:    "completions",
			summary: "Print the completion script for a shell",
			description: `Prints the script that makes a shell complete convict's commands, for the
shell to load when it starts. SHELL is bash, zsh or fish.`,
			operands: "SHELL",
			examples: []string{
				`source <(convict completions zsh)`,
				`convict completions fish | source`,
			},
			define:    defineCompletions,
			arguments: shells,
		},
		{
			name:    "version",
			summary: "Show the version of convict",
			define:  defineVersion,
		},
		{
			name:      "help",
			summary:   "Help about any command",
			operands:  "[COMMAND]",
			define:    defineHelp,
			arguments: commandNames,
		},
		{
			name:    "launch",
			summary: "Run a jail with the store of the working directory",
			description: `Used by the nix-store jail combinator, not meant to be run by hand.

Runs on the host, in place of bwrap. It locks the store of the working
directory, binds it at /nix and runs the bwrap command, staying as its parent
for as long as the jail runs.`,
			operands: "-- BWRAP [ARGUMENT...]",
			internal: true,
			define:   defineLaunch,
		},
		{
			name:    "prepare",
			summary: "Prepare the store inside a jail, then run a program",
			description: `Used by the nix-store jail combinator, not meant to be run by hand.

Runs inside the jail. It tells the store which paths the jail mounts, removes
what a changed jail left behind, keeps the store within its budget and then
becomes the program.`,
			operands: "-- PROGRAM [ARGUMENT...]",
			internal: true,
			define:   definePrepare,
		},
		{
			name:     completeCommand,
			summary:  "Say what fits the words typed in a shell",
			operands: "-- [WORD...]",
			internal: true,
			define:   defineComplete,
		},
	}
}

func findCommand(name string) (command, bool) {
	for _, c := range commands() {
		if c.name == name || slices.Contains(c.aliases, name) {
			return c, true
		}
	}
	return command{}, false
}

// invoke runs the named command with its arguments.
func invoke(name string, args []string) error {
	switch name {
	case "-h", "--help":
		name = "help"
	case "--version":
		name = "version"
	}
	c, known := findCommand(name)
	if !known {
		return &exitError{2, fmt.Errorf("unrecognized command %q\nTry 'convict --help' for more information", name)}
	}
	flags := c.flags()
	run := c.define(flags)
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		c.writeHelp(os.Stdout)
		return nil
	case err != nil:
		return &exitError{2, fmt.Errorf("%w\nSee 'convict %s --help'", err, c.name)}
	}
	return run(flags.Args())
}

// flags returns a set for the command's flags to be declared in. What goes
// wrong parsing them is left to invoke to report.
func (c command) flags() *flag.FlagSet {
	flags := flag.NewFlagSet(c.name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
	return flags
}

// version is which convict this is. The package that builds it says: see
// ldflags in ../default.nix. Built any other way, it is not known.
var version = "unknown"

func defineVersion(*flag.FlagSet) func([]string) error {
	return func([]string) error {
		fmt.Println("convict", version)
		return nil
	}
}

// exitError is an error that decides the status convict exits with.
type exitError struct {
	status int
	err    error
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

func main() {
	if len(os.Args) < 2 {
		writeHelp(os.Stderr)
		os.Exit(2)
	}
	if err := invoke(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "convict:", err)
		status := 1
		if decided := (*exitError)(nil); errors.As(err, &decided) {
			status = decided.status
		}
		os.Exit(status)
	}
}
