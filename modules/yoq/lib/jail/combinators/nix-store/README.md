# `nix-store`

A jail combinator that gives the jailed program a working `nix`, backed by a
private store instead of the host's nix daemon and store. The program can
evaluate, build and enter dev shells; nothing it builds reaches the host, and
of the host's store it sees only the packages the jail already mounts.

## Using the combinator

```nix
jail "claude" pkgs.claude-code (with jail.combinators; [
  network # nix needs it to download anything
  (nix-store { })
])
```

| Argument   | Default | Meaning                                       |
| ---------- | ------- | --------------------------------------------- |
| `budgetGB` | `10`    | Size above which a store is garbage collected |
| `settings` | `{ }`   | `nix.conf` settings for the jail's nix        |

## How it behaves

- **One store per jail and working directory.** It is a directory on the
  host, bound at `/nix` inside the jail. The jail's own packages are mounted
  read-only on top of it, and the store reuses them instead of downloading
  them again.
- **One session at a time.** The store is locked while a jail runs with it. A
  second session started in the same directory still gets a working `nix`,
  but in a throwaway store that lives in memory and is gone when it exits.
- **Builds are sandboxed by default**, and fail rather than fall back to an
  unsandboxed build.

## `convict`

[`convict`](convict/README.md) is the program that sets up the store when a
jail starts. It is also the command to see the stores and delete them:

```console
$ convict list
$ convict remove claude/notes-d7ddd64f907a
```

It is installed for any user whose configuration includes `yoq.lib.jail`,
with completions for bash, zsh and fish, along with a systemd user timer that
deletes stores left unused for `yoq.convict.expireDays` days (30 by default).
[`default.nix`](default.nix) builds it and wires it into the jail.
