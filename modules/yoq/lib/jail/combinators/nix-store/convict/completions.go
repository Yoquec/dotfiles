package main

import (
	"errors"
	"flag"
	"fmt"
	"sort"
)

// The completion scripts, one per shell. None of them knows convict's
// commands or flags: each asks `convict __complete` what fits what was typed
// and offers that, so they stay as they are when the commands change. See
// complete.go.
var completionScripts = map[string]string{
	"bash": bashCompletion,
	"zsh":  zshCompletion,
	"fish": fishCompletion,
}

const bashCompletion = `# bash completion for convict. convict itself says what fits.

_convict() {
    local line word
    COMPREPLY=()
    while IFS= read -r line; do
        # Without the description, and quoted: what is offered ends up on the
        # command line as it is.
        printf -v word '%q' "${line%%$'\t'*}"
        COMPREPLY+=("$word")
    done < <(convict __complete -- "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
}

complete -F _convict convict
`

const zshCompletion = `#compdef convict
# zsh completion for convict. convict itself says what fits.

_convict() {
    local line
    local -a found
    for line in "${(@f)$(convict __complete -- "${(@)words[2,CURRENT]}" 2>/dev/null)}"; do
        # "word<tab>description" becomes "word:description", which is what
        # _describe takes, with the colons of the word itself escaped.
        if [[ $line == *$'\t'* ]]; then
            found+=("${${line%%$'\t'*}//:/\\:}:${line#*$'\t'}")
        elif [[ -n $line ]]; then
            found+=("${line//:/\\:}")
        fi
    done
    _describe -t convict 'convict' found
}

# Works both installed as a completion function and sourced by hand.
if [ "$funcstack[1]" = "_convict" ]; then
    _convict "$@"
else
    compdef _convict convict
fi
`

const fishCompletion = `# fish completion for convict. convict itself says what fits.

function __convict_complete
    set -l before (commandline -opc)
    set -l current (commandline -ct)
    convict __complete -- $before[2..] "$current" 2>/dev/null
end

# Nothing convict takes is a file.
complete -c convict -f -a '(__convict_complete)'
`

// defineCompletions prints the completion script for a shell, for the shell
// to load when it starts. The home-manager module in ../default.nix sets
// that up; by hand it is `source <(convict completions zsh)`.
func defineCompletions(*flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if len(args) != 1 {
			return errors.New("completions needs a shell: bash, zsh or fish")
		}
		script, known := completionScripts[args[0]]
		if !known {
			return fmt.Errorf("no completions for %s: only for bash, zsh and fish", args[0])
		}
		fmt.Print(script)
		return nil
	}
}

// shells are the shells there is a completion script for.
func shells() []candidate {
	var names []candidate
	for shell := range completionScripts {
		names = append(names, candidate{word: shell})
	}
	sort.Slice(names, func(i, j int) bool { return names[i].word < names[j].word })
	return names
}
