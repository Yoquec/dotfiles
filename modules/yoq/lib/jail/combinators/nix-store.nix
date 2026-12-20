# A private Nix store, so the jailed program can `nix build` without reaching
# the host's nix daemon or store.
#
# The store is a host directory bound at /nix, underneath the read-only
# packages jail.nix mounts. There is one per jail and working directory:
#
#   ~/.cache/jail-nix-store/<jail>/<dirname>-<hash>/store      bound at /nix
#                                                  /locks      never in the jail
#                                                  /last-used
#
# Things are only ever removed for a reason, and each removal is announced:
#
# - A store path the jail used to mount is gone. Whatever in the store
#   depended on it would now find an empty directory, so it is deleted with
#   it.
# - The store exceeds its budget. Everything but the jail's own packages is
#   garbage collected (nix has no least-recently-used cleanup).
# - A store has not been used for `expireDays`. It is deleted.
#
# The host only ever creates, locks, renames and deletes these directories.
# It never runs nix on them or reads their contents: they are written by the
# jailed program.
#
# Put this before any combinator that binds a /nix/store path by hand; such
# a bind would end up hidden underneath the store.
{ ... }:
{
  yoq.lib.jail.combinators =
    { pkgs, lib, ... }:
    [
      (builtin: {
        nix-store =
          {
            budgetGB ? 10,
            expireDays ? 30,
          }:
          let
            budget = builtins.floor (budgetGB * 1000 * 1000 * 1000);
            budgetMB = toString (budget / 1000000);

            # Inside the jail, where closureInfo of its packages is.
            closureDir = "/run/jail-nix-store";

            # Runs inside the jail, before the jailed program.
            startup = entry: /* bash */ ''
              set +e
              (
                set -e
                export LC_ALL=C
                PATH=${
                  lib.makeBinPath [
                    pkgs.nix
                    pkgs.coreutils
                    pkgs.gnugrep
                    pkgs.gnused
                    pkgs.findutils
                  ]
                }

                state=/nix/var/jail
                roots=/nix/var/nix/gcroots/jail
                say() { echo "nix store: $*" >&2; }

                # Only a session that has the store to itself may change it.
                if [ "$JAIL_NIX_MODE" != joined ]; then
                  mkdir -p /nix/var/nix "$state"
                  work=$(mktemp -d)

                  # Every store path mounted whole into the jail: its
                  # packages, plus whatever other combinators bind at launch
                  # (`network` binds what the host's /etc points to).
                  while read -r _ _ _ _ mountpoint _; do
                    case $mountpoint in /nix/store/*) echo "$mountpoint" ;; esac
                  done </proc/self/mountinfo | sort -u >"$work/mountpoints"
                  sed '\|^/nix/store/[^/]*/|d' "$work/mountpoints" |
                    sort -u - ${closureDir}/store-paths >"$work/mounted"

                  # A path with only some file in it mounted cannot be
                  # described to nix, and a build that needs it would fail.
                  while read -r path; do
                    say "warning: only part of $path is mounted; builds needing it will fail"
                  done < <(
                    sed -n 's|^\(/nix/store/[^/]*\)/.*|\1|p' "$work/mountpoints" |
                      sort -u | comm -23 - "$work/mounted"
                  )

                  # A path this store relied on is no longer mounted: remove
                  # its entry and everything that depended on it.
                  if [ -f "$state/paths" ]; then
                    dropped=()
                    while read -r path; do
                      if nix-store --check-validity "$path" 2>/dev/null; then dropped+=("$path"); fi
                    done < <(comm -23 <(sort "$state/paths") "$work/mounted")
                    if ((''${#dropped[@]})); then
                      mapfile -t doomed < <(nix-store -q --referrers-closure "''${dropped[@]}")
                      # --ignore-liveness: bwrap's own environment holds host
                      # paths, which nix would otherwise count as in use.
                      if nix-store --delete --ignore-liveness "''${doomed[@]}" >/dev/null 2>&1; then
                        say "''${#dropped[@]} mounted paths changed; removed ''${#doomed[@]} paths that depended on them"
                      else
                        say "could not clean up selectively, starting over"
                        rm -rf /nix/var
                        for entry in /nix/store/* /nix/store/.[!.]*; do
                          [ -e "$entry" ] || [ -L "$entry" ] || continue
                          grep -qxF "$entry" "$work/mounted" && continue
                          chmod -R u+w "$entry" 2>/dev/null || true
                          rm -rf "$entry"
                        done
                        mkdir -p /nix/var/nix "$state"
                      fi
                    fi
                  fi

                  # Tell the store which paths are mounted, so it reuses them
                  # instead of trying to replace them. The packages come with
                  # a description; the rest is described here. Left unknown,
                  # garbage collection would try to delete those mounts and
                  # abort with "cannot unlink ...: Device or resource busy",
                  # and so would a build that needs one of them.
                  nix-store --load-db <${closureDir}/registration
                  while read -r path; do
                    nix-store --check-validity "$path" 2>/dev/null && continue
                    mapfile -t references < <(
                      nix-store --dump "$path" |
                        { grep -aoF -f <(cut -c12-43 "$work/mounted") || true; } |
                        sort -u |
                        while read -r hash; do grep -m1 -F "/nix/store/$hash-" "$work/mounted"; done
                    )
                    printf '%s\n' "$path" "$(nix-hash --type sha256 --base16 "$path")" \
                      "$(nix-store --dump "$path" | wc -c)" "" "''${#references[@]}" "''${references[@]}"
                  done < <(comm -23 "$work/mounted" <(sort ${closureDir}/store-paths)) >"$work/registration"
                  nix-store --load-db <"$work/registration"

                  # Keep all of them out of garbage collection.
                  rm -rf "$roots"
                  mkdir -p "$roots"
                  while read -r path; do ln -s "$path" "$roots/''${path##*/}"; done <"$work/mounted"
                  rm -f "$state/paths"
                  cp "$work/mounted" "$state/paths"
                  rm -rf "$work"
                fi

                size=0
                while read -r bytes; do size=$((size + bytes)); done < <(
                  nix path-info --all 2>/dev/null |
                    { grep -vxF -f "$state/paths" || true; } |
                    xargs -r nix-store -q --size
                )
                if ((size > ${toString budget})); then
                  if [ "$JAIL_NIX_MODE" != joined ]; then
                    say "$((size / 1000000)) MB exceeds the ${budgetMB} MB budget; collecting garbage"
                    nix-collect-garbage 2>&1 | tail -n 1 >&2
                  else
                    say "$((size / 1000000)) MB exceeds the ${budgetMB} MB budget; it is collected at the next launch with no other session open"
                  fi
                elif ((size * 100 >= ${toString budget} * 80)); then
                  say "warning: $((size / 1000000)) MB used of the ${budgetMB} MB budget; everything is collected once it is exceeded"
                fi
              )
              status=$?
              set -e
              if ((status)); then
                echo "nix store: preparation failed; nix may not work in this session" >&2
              fi

              # Tell the launcher it can stop holding the store exclusively,
              # and keep the descriptor away from the jailed program.
              if [ -n "''${JAIL_NIX_DONE_FD-}" ]; then
                if [ "$JAIL_NIX_MODE" = alone ]; then echo ready >&"$JAIL_NIX_DONE_FD"; fi
                exec {JAIL_NIX_DONE_FD}>&-
              fi
              unset JAIL_NIX_DONE_FD JAIL_NIX_MODE

              exec ${entry}
            '';

            # Runs on the host, before bwrap.
            launcher =
              state:
              let
                # The same closure jail.nix binds into the jail.
                closure = pkgs.closureInfo {
                  rootPaths = [
                    (pkgs.writeText "${state.name}-runtime-closure" ''
                      ${lib.concatStringsSep "\n" state.additionalRuntimeClosures}
                      ${state.argv}
                      ${state.entry}
                    '')
                  ];
                };
                flock = lib.getExe' pkgs.util-linux "flock";
                find = lib.getExe pkgs.findutils;
                grep = lib.getExe pkgs.gnugrep;
              in
              /* bash */ ''
                jail_nix_cache="''${XDG_CACHE_HOME:-$HOME/.cache}/jail-nix-store/${state.name}"
                jail_nix_workspace=$(pwd -P)
                # Without leading dots: hidden entries in the cache directory
                # are stores on their way out.
                jail_nix_name=''${jail_nix_workspace##*/}
                jail_nix_name=''${jail_nix_name#"''${jail_nix_name%%[!.]*}"}
                jail_nix_key=$(printf %s "$jail_nix_name" | tr -c 'A-Za-z0-9._-' _)-$(printf %s "$jail_nix_workspace" | sha256sum | cut -c1-12)
                jail_nix_dir=$jail_nix_cache/$jail_nix_key
                mkdir -p "$jail_nix_dir/store" "$jail_nix_dir/locks"
                printf '%s\n' "$jail_nix_workspace" >"$jail_nix_dir/workspace"

                # Identifies the store paths this launch mounts: the jail's
                # packages, and what other combinators bind at launch.
                jail_nix_version=$(
                  {
                    echo ${closure}
                    printf '%s\n' "''${RUNTIME_ARGS[@]}" | { ${grep} -o '^/nix/store/[^/]*' || true; } | sort -u
                  } | sha256sum | cut -c1-32
                )

                # Expire stores nobody used for a while. One launch at a time
                # decides, and marking this store as used happens under the
                # same lock, so a store that is about to be used is never
                # picked. This is housekeeping: if it fails, say so and launch
                # anyway.
                set +e
                (
                  set -e
                  exec {jail_nix_global}>"$jail_nix_cache/lock"
                  ${flock} -x "$jail_nix_global"
                  touch "$jail_nix_dir/last-used"
                  for jail_nix_other in "$jail_nix_cache"/*/; do
                    jail_nix_other=''${jail_nix_other%/}
                    [ -d "$jail_nix_other" ] || continue
                    [ "$jail_nix_other" = "$jail_nix_dir" ] && continue
                    [ -n "$(${find} "$jail_nix_other/last-used" -mtime -${toString expireDays} 2>/dev/null)" ] && continue
                    jail_nix_busy=
                    for jail_nix_lock in "$jail_nix_other"/locks/*.lock; do
                      [ -e "$jail_nix_lock" ] || continue
                      ${flock} -n -x "$jail_nix_lock" true || jail_nix_busy=1
                    done
                    [ -n "$jail_nix_busy" ] && continue
                    echo "${state.name}: nix store ''${jail_nix_other##*/} unused for ${toString expireDays} days, removing it" >&2
                    # Separate, so that a failing mktemp stops here instead of
                    # leaving mv with "/" as its target.
                    jail_nix_trash=$(mktemp -d "$jail_nix_cache/.trash-XXXXXX")
                    mv "$jail_nix_other" "$jail_nix_trash/"
                  done
                )
                jail_nix_status=$?
                set -e
                if ((jail_nix_status)); then
                  echo "${state.name}: could not expire unused nix stores" >&2
                fi
                # Store paths are read-only, hence the chmod.
                for jail_nix_trash in "$jail_nix_cache"/.trash-*; do
                  [ -d "$jail_nix_trash" ] || continue
                  (
                    chmod -R u+w "$jail_nix_trash"
                    rm -rf "$jail_nix_trash"
                  ) >/dev/null 2>&1 &
                done

                # A session that mounts different store paths still uses the
                # store. Cleaning up underneath it would break its nix, so
                # this session gets a throwaway store: the jail's own /nix,
                # which is a tmpfs.
                jail_nix_mode=persistent
                for jail_nix_lock in "$jail_nix_dir"/locks/*.lock; do
                  [ -e "$jail_nix_lock" ] || continue
                  [ "$jail_nix_lock" = "$jail_nix_dir/locks/$jail_nix_version.lock" ] && continue
                  if ${flock} -n -x "$jail_nix_lock" true; then
                    rm -f "$jail_nix_lock"
                  else
                    jail_nix_mode=throwaway
                  fi
                done

                JAIL_NIX_ARGS=(--ro-bind ${closure} ${closureDir})
                if [ "$jail_nix_mode" = persistent ]; then
                  # The lock is held by this helper and never by anything
                  # inside the jail. It is exclusive while the jail prepares
                  # the store and shared afterwards, and lasts as long as
                  # this script's PID, which becomes bwrap's.
                  coproc JAIL_NIX_HOLDER {
                    exec {jail_nix_lock_fd}>"$jail_nix_dir/locks/$jail_nix_version.lock"
                    if ${flock} -n -x "$jail_nix_lock_fd"; then
                      echo alone
                      read -r _ || true
                      ${flock} -s "$jail_nix_lock_fd"
                    else
                      if ! ${flock} -n -s "$jail_nix_lock_fd"; then
                        echo "${state.name}: waiting for another session to prepare the nix store" >&2
                        ${flock} -s "$jail_nix_lock_fd"
                      fi
                      echo joined
                    fi
                    exec tail -s 0.2 --pid=$$ -f /dev/null </dev/null >/dev/null
                  }
                  read -r jail_nix_mode <&"''${JAIL_NIX_HOLDER[0]}"
                  # bash marks a coproc's descriptors close-on-exec, and a
                  # plain duplicate inherits that; reopening does not.
                  exec {jail_nix_done}>"/proc/self/fd/''${JAIL_NIX_HOLDER[1]}"
                  jail_nix_out=''${JAIL_NIX_HOLDER[0]} jail_nix_in=''${JAIL_NIX_HOLDER[1]}
                  exec {jail_nix_out}<&- {jail_nix_in}>&-
                  JAIL_NIX_ARGS+=(--bind "$jail_nix_dir/store" /nix --setenv JAIL_NIX_DONE_FD "$jail_nix_done")
                else
                  echo "${state.name}: another session with different packages is open here; using a throwaway nix store" >&2
                fi
                JAIL_NIX_ARGS+=(--setenv JAIL_NIX_MODE "$jail_nix_mode")
              '';
          in
          builtin.compose [
            (builtin.add-pkg-deps [
              pkgs.nix
              pkgs.cacert
            ])
            (builtin.set-env "NIX_SSL_CERT_FILE" "${pkgs.cacert}/etc/ssl/certs/ca-bundle.crt")
            # No fallback: a build that cannot be sandboxed should fail
            # rather than quietly run unsandboxed.
            (builtin.set-env "NIX_CONFIG" "experimental-features = nix-command flakes\nsandbox-fallback = false\n")

            # Placed here, the bind lands before the package binds jail.nix
            # adds last, and so underneath them.
            (builtin.unsafe-add-raw-args ''"''${JAIL_NIX_ARGS[@]}"'')
            (builtin.wrap-entry startup)

            # Deferred, to see the final set of packages.
            (builtin.defer (state: builtin.add-runtime (launcher state) state))
          ];
      })
    ];
}
