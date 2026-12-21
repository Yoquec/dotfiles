# `convict`

The program behind the [`nix-store`](../README.md) jail combinator. It gives a
jailed program a private Nix store, and it is the command to see those stores
and delete them. `convict help` lists its commands.

## Installing completions

The home-manager module loads them from the startup file of bash, zsh and
fish. Without it, load the script that `convict completions` prints yourself:

```console
$ source <(convict completions zsh)    # or bash
$ convict completions fish | source
```
