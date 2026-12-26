package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// The help is laid out as podman's: what the command does in a line, then
// whichever of Description, Usage, Aliases, Examples, Available Commands and
// Options apply, in that order. All of it comes from the table of commands.

// defineHelp is `help`: about convict, or about the command it is given.
func defineHelp(*flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if len(args) == 0 {
			writeHelp(os.Stdout)
			return nil
		}
		c, known := findCommand(args[0])
		if !known {
			return &exitError{2, fmt.Errorf("unrecognized command %q\nTry 'convict --help' for more information", args[0])}
		}
		c.writeHelp(os.Stdout)
		return nil
	}
}

// commandNames are the commands a person uses.
func commandNames() []candidate {
	var names []candidate
	for _, c := range commands() {
		if !c.internal {
			names = append(names, candidate{c.name, c.summary})
		}
	}
	return names
}

// writeHelp writes the help of convict itself.
func writeHelp(out io.Writer) {
	listed := commandNames()
	sort.Slice(listed, func(i, j int) bool { return listed[i].word < listed[j].word })
	var rows [][2]string
	for _, c := range listed {
		rows = append(rows, [2]string{c.word, c.description})
	}

	fmt.Fprintf(out, "%s\n\nUsage:\n  convict [command]\n", summary)
	writeSection(out, "Available Commands", columns(rows, 2))
}

// writeHelp writes the help of one command.
func (c command) writeHelp(out io.Writer) {
	fmt.Fprintln(out, c.summary)
	if c.description != "" {
		writeSection(out, "Description", strings.Split(c.description, "\n"))
	}

	options := c.options()
	usage := "convict " + c.name
	if len(options) > 0 {
		usage += " [options]"
	}
	if c.operands != "" {
		usage += " " + c.operands
	}
	writeSection(out, "Usage", []string{usage})

	if len(c.aliases) > 0 {
		writeSection(out, "Aliases", []string{strings.Join(append([]string{c.name}, c.aliases...), ", ")})
	}
	if len(c.examples) > 0 {
		writeSection(out, "Examples", c.examples)
	}
	if len(options) > 0 {
		writeSection(out, "Options", columns(options, 3))
	}
}

// options describes the command's flags, each as how it is written and what
// it is for:
//
//	-q, --quiet           Print only the names of the stores
//	    --format string   How to print each store
//
// A flag of one letter that sets the same thing as a longer one is its short
// form, and shares its line.
func (c command) options() [][2]string {
	flags := c.flags()
	c.define(flags)
	var all []*flag.Flag
	flags.VisitAll(func(defined *flag.Flag) { all = append(all, defined) })

	short := map[*flag.Flag]string{} // by the flag it is short for
	isShort := map[*flag.Flag]bool{}
	for _, letter := range all {
		for _, long := range all {
			if len(letter.Name) == 1 && len(long.Name) > 1 && letter.Value == long.Value {
				short[long], isShort[letter] = letter.Name, true
			}
		}
	}

	var options [][2]string
	for _, defined := range all {
		if isShort[defined] {
			continue
		}
		written := "    --" + defined.Name
		switch letter := short[defined]; {
		case letter != "":
			written = "-" + letter + ", --" + defined.Name
		case len(defined.Name) == 1:
			written = "-" + defined.Name
		}
		// What kind of value it takes, if it takes one.
		value, purpose := flag.UnquoteUsage(defined)
		if value != "" {
			written += " " + value
		}
		options = append(options, [2]string{written, purpose})
	}
	return options
}

// writeSection writes a titled part of the help, its lines indented.
func writeSection(out io.Writer, title string, lines []string) {
	fmt.Fprintf(out, "\n%s:\n", title)
	for _, line := range lines {
		if line == "" {
			fmt.Fprintln(out)
			continue
		}
		fmt.Fprintf(out, "  %s\n", line)
	}
}

// columns lines up rows of two: the second column starts the given number of
// spaces after the widest entry of the first.
func columns(rows [][2]string, gap int) []string {
	widest := 0
	for _, row := range rows {
		widest = max(widest, len(row[0]))
	}
	var lines []string
	for _, row := range rows {
		lines = append(lines, fmt.Sprintf("%-*s%s", widest+gap, row[0], row[1]))
	}
	return lines
}
