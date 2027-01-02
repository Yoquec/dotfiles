# Tools for sandboxed agents
{ ... }:
{
  yoq.lib.jail.combinators =
    { pkgs, lib, ... }:
    [
      (builtin: {
        agent = {
          neovim = builtin.compose (
            with builtin;
            [
              (set-env "EDITOR" "nvim --clean")
              (add-pkg-deps [ pkgs.neovim ])
            ]
          );

          bash = builtin.compose (
            let
              shell = pkgs.bashNonInteractive;
            in
            [
              (builtin.set-env "SHELL" (lib.getExe' shell "bash"))
              (builtin.add-pkg-deps [ shell ])
            ]
          );

          commonTools = builtin.add-pkg-deps (
            with pkgs;
            [
              coreutils
              gnugrep
              gnused
              findutils
              gawk
              diffutils
              curl
              wget
              which
              jq
              python3Minimal
            ]
          );
        };
      })
    ];
}
