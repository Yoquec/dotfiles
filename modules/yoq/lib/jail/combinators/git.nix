# https://git.github.io/htmldocs/gitsecurityboundary.html
{ ... }:
{
  yoq.lib.jail.combinators =
    { pkgs, lib, ... }:
    let
      # Keeps the parts of a repository's metadata that execute code
      # read-only, for every repository under `root` (a shell word): otherwise
      # the jail could plant a hook, or a `core.fsmonitor`/`core.sshCommand`/
      # alias in the repo config, that runs unjailed on the next git command
      # on the host.
      #
      # Covers the repositories that are there when the jail launches. One
      # the jail creates afterwards is the jail's, a repository nested in a
      # protected one included: freezing it at the next launch only keeps
      # what the jail wrote.
      #
      # Runtime args are appended after every static bind, so these land on
      # top of the bind of `root` regardless of combinator order.
      protect = root: /* bash */ ''
        jail_git_root=${root}
        jail_git_real=$(realpath -e "$jail_git_root")
        declare -A jail_git_pinned=() jail_git_done=()

        jail_git_warn() {
          echo "''${0##*/}: $1, left unprotected" >&2
        }

        # Binds a directory onto itself, after every directory between it and
        # the root. A mount point cannot be renamed, so neither the
        # repository nor its git directory can be swapped for another.
        jail_git_pin() {
          if [[ $1 != "$jail_git_root"/* ]] || [ -n "''${jail_git_pinned[$1]-}" ]; then
            return
          fi
          jail_git_pin "''${1%/*}"
          jail_git_pinned[$1]=1
          RUNTIME_ARGS+=(--bind "$1" "$1")
        }

        jail_git_readonly() {
          if [ -L "$1" ]; then
            jail_git_warn "$1 is a symlink"
          elif [ -e "$1" ]; then
            RUNTIME_ARGS+=(--ro-bind "$1" "$1")
          fi
        }

        # A file git reads when it is there has to be there to be bound:
        # otherwise the jail could create it. $2: what to create it with.
        jail_git_file() {
          if [ ! -e "$1" ] && [ ! -L "$1" ]; then
            printf %s "''${2-}" >"$1" || jail_git_warn "$1 cannot be written"
          fi
          jail_git_readonly "$1"
        }

        # $1: a directory of submodule git directories, nested by name. They
        # are looked for here as well as through the submodules' pointers,
        # which are gone when a submodule is not checked out.
        jail_git_modules() {
          local entry
          for entry in "$1"/* "$1"/.[!.]*; do
            if [ ! -d "$entry" ] || [ -L "$entry" ]; then
              continue
            elif [ -f "$entry/HEAD" ] && [ -d "$entry/objects" ]; then
              jail_git_dir "$entry"
            else
              jail_git_modules "$entry"
            fi
          done
        }

        # $1: a git directory.
        jail_git_dir() {
          local gitdir=$1
          if [ -n "''${jail_git_done[$gitdir]-}" ]; then
            return
          fi
          jail_git_done[$gitdir]=1
          jail_git_pin "$gitdir"

          # Where git looks for the config and the hooks instead, when the
          # file is there. Made to point back at this directory: `.` would
          # do for git, but not for libgit2.
          jail_git_file "$gitdir/commondir" "../''${gitdir##*/}"$'\n'
          # Read once `extensions.worktreeConfig` is set.
          jail_git_file "$gitdir/config.worktree"

          # A worktree's git directory has neither: they are its repository's.
          if [ -d "$gitdir/objects" ]; then
            if [ ! -e "$gitdir/hooks" ] && [ ! -L "$gitdir/hooks" ]; then
              mkdir "$gitdir/hooks" || jail_git_warn "$gitdir/hooks cannot be created"
            fi
            jail_git_readonly "$gitdir/hooks"
            jail_git_file "$gitdir/config"

            if [ -d "$gitdir/modules" ] && [ ! -L "$gitdir/modules" ]; then
              jail_git_modules "$gitdir/modules"
            fi
          fi
        }

        while IFS= read -r -d "" dotgit; do
          if [ -L "$dotgit" ]; then
            jail_git_warn "$dotgit is a symlink"
          elif [ -d "$dotgit" ]; then
            jail_git_dir "$dotgit"
          elif [ -f "$dotgit" ]; then
            # Worktree or submodule: a pointer to the git directory, which
            # must not be re-aimed at one the jail controls.
            jail_git_pin "''${dotgit%/*}"
            RUNTIME_ARGS+=(--ro-bind "$dotgit" "$dotgit")

            # Followed only within the root: nothing outside is touched.
            IFS= read -r pointer <"$dotgit" || true
            gitdir=''${pointer#gitdir: }
            [[ $gitdir == /* ]] || gitdir=''${dotgit%/*}/$gitdir
            if [[ $pointer == "gitdir: "* ]] \
              && gitdir=$(realpath -e "$gitdir" 2>/dev/null) \
              && [[ $gitdir == "$jail_git_real"/* ]] \
              && [ -d "$gitdir" ]; then
              jail_git_dir "$jail_git_root''${gitdir#"$jail_git_real"}"
            fi
          fi
        done < <(find "$jail_git_root" -name node_modules -prune -o -name .git -prune -print0)
      '';
    in
    [
      (builtin: rec {
        # git with a minimal config of the jail's own. `identity` is
        # `{ name, email }`, e.g. `config.programs.git.settings.user`: an
        # argument because combinators have no access to the home-manager
        # config.
        git-config =
          identity:
          builtin.compose [
            (builtin.add-pkg-deps [
              pkgs.git
              pkgs.git-lfs
            ])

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
          ];

        # For a jail that binds a tree of projects read-write.
        git-protect = root: builtin.add-runtime (protect (lib.escapeShellArg root));

        # For a jail that mounts the cwd read-write.
        git =
          identity:
          builtin.compose [
            (git-config identity)
            (builtin.add-runtime (protect ''"$PWD"''))
          ];
      })
    ];
}
