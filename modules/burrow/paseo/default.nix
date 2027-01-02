# https://github.com/getpaseo/paseo
{ yoq, burrow, ... }:
{
  burrow.paseo = {
    includes = [
      yoq.git
      yoq.theme
      yoq.lib.jail
      yoq.browser
      burrow.graphics
    ];

    homeManager =
      {
        jail,
        pkgs,
        config,
        lib,
        ...
      }:
      let
        cfg = config.burrow.paseo;
        home = config.home.homeDirectory;
        # Where persist-home keeps the jail's home on the host.
        persisted = "${home}/.local/share/jail.nix/home/paseo-desktop";
        paseoHome = "${home}/.paseo";
        dotfilesRepo = "${home}/.dotfiles";
        userData = "${config.xdg.configHome}/Paseo";
        projects = "${home}/workplace";
        certfile = "${pkgs.cacert}/etc/ssl/certs/ca-bundle.crt";

        defaultProviders = [
          "claude"
          "codex"
          "copilot"
          "opencode"
          "pi"
          "omp"
          "antigravity"
          "muse"
          "mock"
          "mock-slow"
        ];

        # Bound read-only, so the jail cannot restore the defaults: a TCP
        # listener on the host's loopback with no password.
        daemonConfig = pkgs.writeText "paseo-config.json" (
          builtins.toJSON (
            {
              version = 1;
              daemon = {
                listen = "${paseoHome}/paseo.sock";

                # On when missing.
                relay.enabled = false;

                # Paseo's own tools for the agents, served on loopback.
                mcp.enabled = false;
                tools.groups = {
                  orchestration = false;
                  schedules = false;
                  changeRequests = false;
                  browser = false;
                };
              };

              # Off unless enabled through the `providers` option.
              agents.providers =
                lib.genAttrs defaultProviders (_: {
                  enabled = false;
                })
                // lib.mapAttrs (_: provider: { enabled = provider.enable; }) cfg.providers;

              # Dictation downloads a 480 MB speech model on first start.
              features = {
                dictation.enabled = false;
                voiceMode.enabled = false;
              };
            }
            # Off when missing. The config being read-only, the plugins cannot
            # be managed from the app.
            // lib.optionalAttrs (cfg.plugins != { }) {
              pluginsEnabled = true;
              plugins = lib.mapAttrs (_: plugin: {
                source = "directory";
                path = "${plugin}";
              }) cfg.plugins;
            }
          )
        );

        # Extracts bcrypt generated passwords and writes them into the paseo config file
        extractPassword = pkgs.writeText "paseo-config-password.jq" /* jq */ ''
          input as $hash
          | if $hash | test("^\\$2b\\$12\\$[./A-Za-z0-9]{53}$") then . else error("not a bcrypt hash") end
          | $config[0]
          | .daemon.auth.password = $hash
        '';

        # The app's lock on its data, in the persisted home. It is there
        # while an instance is up, which a second launch hands over to.
        singletonLock = "${persisted}${lib.removePrefix home userData}/SingletonLock";

        # Seconds a second launch waits for the first one's app to be up.
        startupTimeout = 30;

        # The lock is held while another launch is running. The first launch
        # drops what a crash left behind. A second one waits for the first's
        # app: up sooner, on the throwaway nix store a second session gets,
        # it would be the one the first hands over to.
        awaitFirstLaunch = /* bash */ ''
          exec {PASEO_JAIL_LOCK_FD}>"$XDG_RUNTIME_DIR/jail-paseo.lock"
          PASEO_JAIL_DEADLINE=$((SECONDS + ${toString startupTimeout}))
          while true; do
            if ${lib.getExe' pkgs.util-linux "flock"} --nonblock "$PASEO_JAIL_LOCK_FD"; then
              rm -f ${
                lib.escapeShellArgs [
                  "${persisted}/.paseo/paseo.pid"
                  singletonLock
                ]
              }
              break
            elif [ -L ${lib.escapeShellArg singletonLock} ] || ((SECONDS >= PASEO_JAIL_DEADLINE)); then
              break
            fi
            sleep 0.2
          done
        '';

        # New generated password on every launch: the app gets in with the
        # daemon's local credential.
        bindConfig = /* bash */ ''
          PASEO_CONFIG=$(
            ${lib.getExe pkgs.mkpasswd} --method=bcrypt --rounds=12 --stdin </proc/sys/kernel/random/uuid \
              | ${lib.getExe pkgs.jq} --raw-input --null-input --slurpfile config ${daemonConfig} --from-file ${extractPassword}
          )
          exec {PASEO_CONFIG_FD}<<<"$PASEO_CONFIG"
          RUNTIME_ARGS+=(--ro-bind-data "$PASEO_CONFIG_FD" ${lib.escapeShellArg "${paseoHome}/config.json"})
        '';

        # Unpackaged, as in nixpkgs, the app downloads React DevTools here
        # and loads it on every launch.
        reactDevTools = "${userData}/extensions/fmkadmapgofadopljbjfkapdkoienihi";

        jailed = jail "paseo-desktop" pkgs.paseo-desktop (
          with jail.combinators;
          [
            # Has to come before any other bind.
            (persist-home "paseo-desktop")

            gui-safe
            (fonts {
              inherit (config.stylix.fonts)
                sansSerif
                serif
                monospace
                emoji
                ;
            })
            gpu
            network
            notifications
            xdg-open

            (add-runtime "mkdir -p ${
              lib.escapeShellArgs [
                projects
                "${persisted}/.paseo"
              ]
            }")
            (readwrite projects)
            # Bound on its own: a mount point cannot be renamed, so the jail
            # cannot move it aside to escape the read-only config.json in it.
            (rw-bind "${persisted}/.paseo" paseoHome)
            (try-readwrite dotfilesRepo)

            (add-runtime awaitFirstLaunch)
            (add-runtime bindConfig)
            (ro-bind "${pkgs.emptyDirectory}" reactDevTools)
            # Otherwise named after the git worktree the app starts in.
            (set-env "PASEO_ELECTRON_USER_DATA_DIR" userData)

            (git-config config.programs.git.settings.user)
            (git-protect projects)

            (readonly certfile)
            (set-env "SSL_CERT_FILE" certfile)

            (add-pkg-deps (
              lib.mapAttrsToList (_: provider: provider.package) (
                lib.filterAttrs (_: provider: provider.enable) cfg.providers
              )
            ))
            (compose (lib.mapAttrsToList set-env cfg.env))
            (read-env-files cfg.envFiles)
            (compose (lib.mapAttrsToList bind-pkg cfg.mounts))
            (compose (map (plugin: readonly "${plugin}") (lib.attrValues cfg.plugins)))
            (compose cfg.extraCombinators)

            # Also the shell of Paseo's terminals.
            (set-env "SHELL" (lib.getExe pkgs.bashInteractive))
            (add-pkg-deps [ pkgs.bashInteractive ])
            agent.commonTools
            agent.neovim

            # One store for all agents, named after the working directory.
            (add-runtime ''cd "$HOME"'')
            (nix-store { budgetGB = 100; })

            # See burrow.element: lets a second launch join the first.
            (tmpdir "${userData}/tmp")
          ]
        );

        # The desktop entry names the jailed app by path, rather than
        # whichever paseo-desktop comes first on PATH.
        share = pkgs.runCommand "paseo-desktop-share" { } ''
          mkdir -p $out/share/applications
          ln -s ${pkgs.paseo-desktop}/share/icons $out/share/
          substitute ${pkgs.paseo-desktop}/share/applications/paseo-desktop.desktop \
            $out/share/applications/paseo-desktop.desktop \
            --replace-fail "Exec=paseo-desktop" "Exec=${jailed}/bin/paseo-desktop"
        '';
      in
      {
        # Paseo ships no agent. Each one adds itself here, and all of them
        # share the one jail.
        options.burrow.paseo = with lib.types; {
          providers = lib.mkOption {
            type = attrsOf (submodule {
              options = {
                enable = lib.mkEnableOption "the provider";
                package = lib.mkOption {
                  type = package;
                  description = "The agent it runs, put on the jail's PATH.";
                };
              };
            });
            default = { };
            description = "Paseo's agent providers, by its id for them. All are off unless enabled here.";
          };

          # Each one adds itself from the plugins directory.
          plugins = lib.mkOption {
            type = attrsOf package;
            default = { };
            description = "Paseo's plugins, by the id in their `paseo-plugin.json`: directories Paseo compiles by itself.";
          };

          env = lib.mkOption {
            type = attrsOf str;
            default = { };
            description = "Environment variables.";
          };

          envFiles = lib.mkOption {
            type = attrsOf str;
            default = { };
            description = "Environment variables read from host files at launch.";
          };

          mounts = lib.mkOption {
            type = attrsOf package;
            default = { };
            description = "Derivations mounted read-only, by path in the jail.";
          };

          extraCombinators = lib.mkOption {
            type = listOf raw;
            default = [ ];
            description = "Jail combinators, for what the options above cannot express.";
          };

          instructions = lib.mkOption {
            type = lines;
            readOnly = true;
            default = ''
              # Jail

              - You run inside a jail around Paseo. It has no ssh key, so
                pushing or fetching over ssh cannot be done from here: ask the
                user to run it on the host instead of looking for another way.
              - `.git/hooks` and `.git/config` of the repositories are
                read-only, so git commands that write them fail (setting an
                upstream, adding a remote).
              - `nix` works, on a store of the jail's own that every agent in
                it shares, rather than the host's daemon and store. Nothing
                built here reaches the host.
            '';
            description = "What an agent should know about the jail, for its instructions file.";
          };
        };

        config = {
          home.packages = [
            (pkgs.symlinkJoin {
              name = "paseo-desktop";
              paths = [
                jailed
                share
              ];
            })
          ];

          xdg.mimeApps.defaultApplications."x-scheme-handler/paseo" = "paseo-desktop.desktop";
        };
      };
  };
}
