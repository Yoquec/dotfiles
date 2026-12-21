package main

import (
	"flag"
	"fmt"
	"strings"
)

// The command the shells' completion scripts run to ask what fits.
const completeCommand = "__complete"

// candidate is something a shell can offer for the word being typed.
type candidate struct {
	word string
	// Shown next to it by the shells that do that.
	description string
}

// defineComplete answers a shell's completion script:
//
//	convict __complete -- WORDS...
//
// WORDS are the ones typed after "convict", the last being the one the
// cursor is on, which may be empty. What could stand there is printed one
// per line, followed by a tab and a description if there is one.
func defineComplete(*flag.FlagSet) func([]string) error {
	return func(words []string) error {
		for _, found := range complete(words) {
			if found.description == "" {
				fmt.Println(found.word)
				continue
			}
			fmt.Printf("%s\t%s\n", found.word, strings.Join(strings.Fields(found.description), " "))
		}
		return nil
	}
}

// complete works out what could stand in place of the last word, from the
// commands and their flags as they are defined.
func complete(words []string) []candidate {
	if len(words) == 0 {
		words = []string{""}
	}
	before, current := words[:len(words)-1], words[len(words)-1]

	if len(before) == 0 {
		var names []candidate
		for _, c := range commands() {
			if !c.internal {
				names = append(names, candidate{c.name, c.summary})
			}
		}
		return matching(names, current)
	}
	c, known := findCommand(before[0])
	if !known || c.internal {
		return nil
	}
	flags := flag.NewFlagSet(c.name, flag.ContinueOnError)
	c.define(flags)
	valuesOf := func(given *flag.Flag) []candidate {
		if values := c.values[given.Name]; values != nil {
			return values()
		}
		return nil
	}

	// Read the words before as the command itself will: flags come first,
	// and one that is not a switch takes the next word as its value.
	var awaitsValue *flag.Flag
	flagsOver := false
	given := map[string]bool{}
	for _, word := range before[1:] {
		given[word] = true
		switch {
		case word == "=":
			// bash hands over --flag=value as three words.
		case awaitsValue != nil:
			awaitsValue = nil
		case flagsOver:
		case word == "--":
			flagsOver = true
		case len(word) > 1 && word[0] == '-':
			name, _, hasValue := strings.Cut(strings.TrimLeft(word, "-"), "=")
			if named := flags.Lookup(name); named != nil && !isSwitch(named) && !hasValue {
				awaitsValue = named
			}
		default:
			flagsOver = true
		}
	}

	switch {
	case awaitsValue != nil:
		if current == "=" {
			current = "" // bash again: the value is yet to be typed
		}
		return matching(valuesOf(awaitsValue), current)

	case !flagsOver && strings.HasPrefix(current, "-") && strings.Contains(current, "="):
		// --flag=value in one word, as zsh and fish hand it over.
		name, _, _ := strings.Cut(current, "=")
		named := flags.Lookup(strings.TrimLeft(name, "-"))
		if named == nil || isSwitch(named) {
			return nil
		}
		var values []candidate
		for _, value := range valuesOf(named) {
			values = append(values, candidate{name + "=" + value.word, value.description})
		}
		return matching(values, current)

	case !flagsOver && (strings.HasPrefix(current, "-") || c.arguments == nil):
		// Flags, when one is being typed or there is nothing else to offer.
		var names []candidate
		flags.VisitAll(func(defined *flag.Flag) {
			name := "--" + defined.Name
			if len(defined.Name) == 1 {
				name = "-" + defined.Name
			}
			if !given[name] {
				names = append(names, candidate{name, defined.Usage})
			}
		})
		return matching(names, current)

	case c.arguments != nil:
		var arguments []candidate
		for _, argument := range c.arguments() {
			if !given[argument.word] {
				arguments = append(arguments, argument)
			}
		}
		return matching(arguments, current)
	}
	return nil
}

// isSwitch reports whether a flag is given without a value.
func isSwitch(defined *flag.Flag) bool {
	boolean, ok := defined.Value.(interface{ IsBoolFlag() bool })
	return ok && boolean.IsBoolFlag()
}

// matching returns the candidates that begin with what was typed.
func matching(candidates []candidate, typed string) []candidate {
	var fitting []candidate
	for _, found := range candidates {
		// One per line, a tab before the description: a word with either in
		// it could not be told apart from that, and no real one has them.
		if strings.HasPrefix(found.word, typed) && !strings.ContainsAny(found.word, "\t\n") {
			fitting = append(fitting, found)
		}
	}
	return fitting
}
