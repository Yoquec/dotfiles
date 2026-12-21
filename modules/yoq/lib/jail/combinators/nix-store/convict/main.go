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
	"os"
)

const usage = `Usage:
  convict list [--format FORMAT]   show every store
  convict list --quiet             show only their names
  convict remove STORE...          delete the named stores
  convict remove --unused DAYS     delete stores not used for DAYS days
  convict remove --all             delete every store
  convict completions SHELL        print the completion script for bash, zsh or fish
  convict help                     show this

A STORE is named as "list" prints it, such as claude/dotfiles-b1f0df24705b.
Stores that a running jail is using are never deleted.

FORMAT is a Go template over the fields Store, Jail, Directory, State, Size,
SizeBytes, LastUsed and LastUsedAt, as in:
  convict list --format '{{.Store}}: {{.Size}}'
  convict list --format 'table {{.Store}}\t{{.State}}'    with a header, aligned
  convict list --format json                              one object per line

Used by the nix-store jail combinator, not meant to be run by hand:
  convict launch --jail NAME [--die-with-parent] -- BWRAP ARGS...
  convict prepare --nix-bin DIR --closure DIR --budget BYTES -- PROGRAM ARGS...
`

// command is one of convict's commands. Everything known about a command is
// here, and both running it and completing it in a shell go by it: a new
// flag or command is completed without anything else to change.
type command struct {
	name string
	// What it does, in a few words.
	summary string
	// Used by the combinator rather than by a person. Shells do not offer it.
	internal bool
	// define declares the command's flags, and returns what runs the command
	// once they are parsed, given the arguments that follow them.
	define func(flags *flag.FlagSet) func(args []string) error
	// What the command's arguments can be, for a shell to offer.
	arguments func() []candidate
	// Likewise, what the value of a flag can be, by the flag's name.
	values map[string]func() []candidate
}

func commands() []command {
	return []command{
		{
			name: "list", summary: "show every store", define: defineList,
			values: map[string]func() []candidate{"format": listFormats},
		},
		{name: "remove", summary: "delete stores", define: defineRemove, arguments: storeNames},
		{name: "completions", summary: "print the completion script for a shell", define: defineCompletions, arguments: shells},
		{name: "help", summary: "show how to use convict", define: defineHelp},
		{name: "launch", internal: true, define: defineLaunch},
		{name: "prepare", internal: true, define: definePrepare},
		{name: completeCommand, internal: true, define: defineComplete},
	}
}

func findCommand(name string) (command, bool) {
	for _, c := range commands() {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}

var errUnknownCommand = errors.New("no such command")

// invoke runs the named command with its arguments.
func invoke(name string, args []string) error {
	if name == "-h" || name == "--help" {
		name = "help"
	}
	c, known := findCommand(name)
	if !known {
		return errUnknownCommand
	}
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	run := c.define(flags)
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return nil // the flags were just shown
	case err != nil:
		return err
	}
	return run(flags.Args())
}

func defineHelp(*flag.FlagSet) func([]string) error {
	return func([]string) error {
		fmt.Print(usage)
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
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	err := invoke(os.Args[1], os.Args[2:])
	if errors.Is(err, errUnknownCommand) {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "convict:", err)
		status := 1
		if decided := (*exitError)(nil); errors.As(err, &decided) {
			status = decided.status
		}
		os.Exit(status)
	}
}
