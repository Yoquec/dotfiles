# Safer version of mount-cwd that asks for confirmation first.
{ ... }:
{
  yoq.lib.jail.combinators =
    { pkgs, lib, ... }:
    [
      (builtin: {
        confirm-mount-cwd = builtin.compose [
          (builtin.add-runtime /* bash */ ''
            workspace=$(pwd -P)
            query="Allow ''${0##*/} to read and write $workspace?"

            # Never the home directory or anything above it: binding it would
            # undo the jail's whole point.
            if [ "$workspace" = / ] || [[ "$(realpath "$HOME")/" == "$workspace"/* ]]; then
              echo "''${0##*/}: refusing to mount $workspace, it contains your home directory" >&2
              exit 1
            fi

            # /dev/tty rather than stdin/stdout, so piped use still gets
            # asked; with no terminal at all, fail closed.
            if ! { : </dev/tty; } 2>/dev/null; then
              echo "''${0##*/}: no terminal to confirm access to $workspace on" >&2
              exit 1
            fi

            # Full-screen prompt on the alternate screen. Subshell so the EXIT
            # trap leaves it however gum ends (yes, no, ctrl-c).
            if ! (
              trap 'printf "\033[?1049l" >/dev/tty' EXIT
              read -r rows cols < <(stty size </dev/tty)
              # gum renders three lines: prompt, blank, buttons.
              vpad=$(((rows - 3) / 2))
              hpad=$(((cols - ''${#query}) / 2))
              ((vpad < 0)) && vpad=0
              ((hpad < 0)) && hpad=0
              printf '\033[?1049h\033[H' >/dev/tty
              ${lib.getExe pkgs.gum} confirm --default=false --padding "$vpad $hpad" "$query" \
                </dev/tty >/dev/tty 2>&1
            ); then
              exit 1
            fi
          '')
          builtin.mount-cwd
        ];
      })
    ];
}
