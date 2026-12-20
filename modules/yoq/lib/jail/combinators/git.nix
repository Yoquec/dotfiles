# Everything a jail that mounts the cwd read-write needs to use git safely.
# https://git.github.io/htmldocs/gitsecurityboundary.html
{ ... }:
{
  yoq.lib.jail.combinators =
    { pkgs, lib, ... }:
    [
      (builtin: {
        # `identity` is `{ name, email }`, e.g. `config.programs.git.settings.user`.
        # It is an argument because combinators have no access to the
        # home-manager config.
        git =
          identity:
          builtin.compose [
            (builtin.add-pkg-deps [
              pkgs.git
              pkgs.git-lfs
            ])

            # The jail gets its own minimal git config
            (builtin.write-text "/etc/gitconfig" (
              lib.generators.toGitINI (
                {
                  filter.lfs = {
                    clean = "${lib.getExe pkgs.git-lfs} clean -- %f";
                    smudge = "${lib.getExe pkgs.git-lfs} smudge -- %f";
                    process = "${lib.getExe pkgs.git-lfs} filter-process";
                    required = true;
                  };
                }
                // lib.optionalAttrs (identity != { }) { user = identity; }
              )
            ))

            # Keeps the parts of the repo's metadata that execute code
            # read-only: otherwise the jail could plant a hook, or a
            # `core.fsmonitor`/`core.sshCommand`/alias in the repo config, that
            # runs unjailed on the next git command on the host.
            #
            # Runtime args are appended after every static bind, so these land
            # on top of the cwd bind regardless of combinator order.
            (builtin.add-runtime /* bash */ ''
              if [ -d "$PWD/.git" ]; then
                # Must exist to be bound; otherwise the jail could create it.
                mkdir -p "$PWD/.git/hooks"
                RUNTIME_ARGS+=(
                  --ro-bind "$PWD/.git/hooks" "$PWD/.git/hooks"
                  --ro-bind-try "$PWD/.git/config" "$PWD/.git/config"
                )
              elif [ -f "$PWD/.git" ]; then
                # Worktree or submodule: the pointer to the real git directory,
                # which must not be re-aimed at one the jail controls.
                RUNTIME_ARGS+=(--ro-bind "$PWD/.git" "$PWD/.git")
              fi
            '')
          ];
      })
    ];
}
