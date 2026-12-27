# A safe and minimal alternative to jail.nix's `gui`: Wayland through a
# way-secure socket, on which the compositor withholds its privileged
# protocols (security-context-v1).
# https://git.sr.ht/~whynothugo/way-secure
# https://todo.sr.ht/~alexdavid/jail.nix/5
{ ... }:
{
  yoq.lib.jail.combinators =
    { pkgs, lib, ... }:
    [
      (
        builtin:
        let
          # TODO: move to `pkgs.way-secure` once it is in nixpkgs.
          way-secure = pkgs.callPackage ./_way-secure.nix { };

          engine = "com.yoquec.jail";

          # The socket's name inside the jail. A name of its own rather than
          # the host's $WAYLAND_DISPLAY, which may also be an absolute path.
          socket = "wayland-jail";

          compositorSocket = ''"$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY"'';

          cleanup = ''
            if [ -n "''${WL_SANDBOX_ALIVE_FD-}" ]; then
              exec {WL_SANDBOX_ALIVE_FD}>&-
            fi
            if [ -n "''${WL_SANDBOX_DIR-}" ]; then
              rm -rf "$WL_SANDBOX_DIR"
            fi
          '';

          sandboxed =
            state:
            if lib.hasInfix compositorSocket state.cmd then
              throw ''
                jail "${state.name}": wayland-safe cannot be combined with wayland, gui or xwayland, which bind the compositor's own socket into the jail.
              ''
            else
              builtin.compose
                [
                  (builtin.set-env "WAYLAND_DISPLAY" socket)
                  (builtin.fwd-env "XDG_RUNTIME_DIR")
                  (builtin.fwd-env "XDG_SESSION_TYPE")

                  (builtin.add-runtime /* bash */ ''
                    WL_SANDBOX_DIR=$(mktemp -d -p "$XDG_RUNTIME_DIR" jail-wayland.XXXXXX)
                    mkfifo "$WL_SANDBOX_DIR/alive"

                    # Opened read-write first so that neither open below blocks.
                    exec {WL_SANDBOX_TMP_FD}<>"$WL_SANDBOX_DIR/alive"

                    # The compositor listens on the socket until the read end
                    # of this pipe hangs up. The write end is inherited by
                    # bwrap and everything in the jail, so the socket lives as
                    # long as the jail, however it ends, with no process to
                    # supervise.
                    exec {WL_SANDBOX_ALIVE_FD}>"$WL_SANDBOX_DIR/alive"

                    ${lib.getExe way-secure} \
                      --socket-path "$WL_SANDBOX_DIR/socket" \
                      --sandbox-engine ${lib.escapeShellArg engine} \
                      --app-id ${lib.escapeShellArg state.name} \
                      --instance-id "$$" \
                      --close-fd 0 <"$WL_SANDBOX_DIR/alive"

                    exec {WL_SANDBOX_TMP_FD}>&-
                    rm "$WL_SANDBOX_DIR/alive"
                  '')

                  (builtin.ro-bind (builtin.noescape "\"$WL_SANDBOX_DIR/socket\"") (
                    builtin.noescape "\"$XDG_RUNTIME_DIR/${socket}\""
                  ))
                ]
                (
                  state
                  // {
                    # Ahead of the other combinators' cleanup rather than
                    # after it (`add-cleanup`): they run as one function
                    # under errexit, so one that fails skips the rest.
                    cleanup = [ cleanup ] ++ state.cleanup;
                  }
                );

          # Deferred, for two reasons. The check above has to see what every
          # other combinator binds, whichever side of this one it is listed
          # on. And the pipe's write end has to be opened after the other
          # combinators have started their host-side helpers (`xdg-open`'s
          # channel to the browser), which would otherwise inherit it and
          # keep the socket alive after the jail is gone.
          wayland-safe = builtin.include-once "wayland-safe" (builtin.defer sandboxed);
        in
        {
          inherit wayland-safe;

          gui-safe = builtin.compose [
            (builtin.add-runtime "mkdir -p ~/.config/dconf")
            wayland-safe
            (builtin.runtime-deep-ro-bind (builtin.noescape "/etc/fonts"))
            (builtin.readonly (builtin.noescape "~/.config/dconf"))
            (builtin.fwd-env "XDG_DATA_DIRS")
            (builtin.readonly-paths-from-var "XDG_DATA_DIRS" ":")

            # Cursor
            (builtin.try-fwd-env "XCURSOR_THEME")
            (builtin.try-fwd-env "XCURSOR_PATH")
            (builtin.try-fwd-env "XCURSOR_SIZE")
            (builtin.readonly-paths-from-var "XCURSOR_PATH" ":")
          ];
        }
      )
    ];
}
