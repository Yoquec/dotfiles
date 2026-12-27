# `convict`

The program behind the [`nix-store`](../README.md) jail combinator. It gives a
jailed program a private Nix store, and it is the command to see those stores
and delete them. `convict help` lists its commands.

## Installing completions

The package comes with completions for bash, zsh and fish, installed where
each shell looks for them. Without the package, load the script that
`convict completions` prints yourself:

```console
$ source <(convict completions zsh)    # or bash
$ convict completions fish | source
```
