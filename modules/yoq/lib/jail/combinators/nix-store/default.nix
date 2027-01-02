# A private Nix store, so the jailed program can `nix build` without reaching
# the host's nix daemon or store. What it does and why is in ./README.md.
#
# The work is done by `convict`, the program in ./convict, which is also the
# command to see the stores and delete them by hand.
{ ... }:
let
  mkConvict =
    pkgs:
    pkgs.buildGoModule (finalAttrs: {
      pname = "convict";
      version = "0.1.0";
      src = ./convict;
      vendorHash = null;
      env.CGO_ENABLED = 0;

      # Completions for bash, zsh and fish.
      nativeBuildInputs = [ pkgs.installShellFiles ];
      postInstall = pkgs.lib.optionalString (pkgs.stdenv.buildPlatform.canExecute pkgs.stdenv.hostPlatform) ''
        for shell in bash zsh fish; do
          $out/bin/convict completions $shell > convict.$shell
        done
        installShellCompletion convict.{bash,zsh,fish}
      '';

      ldflags = [
        "-s"
        "-w"
        # What `convict version` prints.
        "-X main.version=${finalAttrs.version}"
      ];
      meta = {
        mainProgram = "convict";
        platforms = pkgs.lib.platforms.linux;
      };
    });
in
{
  yoq.lib.jail.homeManager =
    {
      pkgs,
      lib,
      config,
      ...
    }:
    let
      convict = mkConvict pkgs;
    in
    {
      options.yoq.convict.expireDays = lib.mkOption {
        type = lib.types.ints.positive;
        default = 30;
        description = "Days without use after which a jail's nix store is deleted.";
      };

      config = {
        home.packages = [ convict ];

        # Stores nobody uses any more are deleted here, once a day, rather
        # than when a jail launches. What it removes shows in the journal.
        systemd.user.services.convict-expire = {
          Unit.Description = "Delete jail nix stores that have not been used for a while";
          Service = {
            Type = "oneshot";
            ExecStart = "${lib.getExe convict} remove --unused ${toString config.yoq.convict.expireDays}";
          };
        };
        systemd.user.timers.convict-expire = {
          Unit.Description = "Delete jail nix stores that have not been used for a while";
          Timer = {
            OnCalendar = "daily";
            Persistent = true;
          };
          Install.WantedBy = [ "timers.target" ];
        };
      };
    };

  yoq.lib.jail.combinators =
    { pkgs, lib, ... }:
    [
      (builtin: {
        nix-store =
          {
            budgetGB ? 10,
            settings ? { },
          }:
          let
            ownSettings = {
              experimental-features = [
                "nix-command"
                "flakes"
              ];
              sandbox-fallback = false;
            };

            clashing = lib.attrNames (lib.intersectAttrs ownSettings settings);

            nixConfig =
              if clashing != [ ] then
                throw "nix-store: settings cannot set ${toString clashing}"
              else
                lib.generators.toKeyValue {
                  # Lists are space-separated in nix.conf.
                  mkKeyValue =
                    name: value:
                    "${name} = ${
                      if lib.isList value then toString value else lib.generators.mkValueStringDefault { } value
                    }";
                } (ownSettings // settings);

            convict = lib.getExe (mkConvict pkgs);
            budget = builtins.floor (budgetGB * 1000 * 1000 * 1000);

            # Inside the jail, where closureInfo of its packages is.
            closureDir = "/run/jail-nix-store";

            # The same closure jail.nix binds into the jail.
            closure =
              state:
              pkgs.closureInfo {
                rootPaths = [
                  (pkgs.writeText "${state.name}-runtime-closure" ''
                    ${lib.concatStringsSep "\n" state.additionalRuntimeClosures}
                    ${state.argv}
                    ${state.entry}
                  '')
                ];
              };
          in
          builtin.compose [
            (builtin.add-pkg-deps [
              pkgs.nix
              pkgs.cacert
            ])
            (builtin.set-env "NIX_SSL_CERT_FILE" "${pkgs.cacert}/etc/ssl/certs/ca-bundle.crt")
            (builtin.set-env "NIX_CONFIG" nixConfig)

            # Inside the jail, the store is prepared before the jailed
            # program starts.
            (builtin.wrap-entry (entry: ''
              exec ${convict} prepare --nix-bin ${pkgs.nix}/bin --closure ${closureDir} --budget ${toString budget} -- ${entry}
            ''))

            # Deferred, to see the jail as the other combinators leave it: its
            # final set of packages, and whether it ends with its parent.
            (builtin.defer (
              state:
              builtin.unsafe-add-raw-args "--ro-bind ${closure state} ${closureDir}" (
                state
                // {
                  # On the host, bwrap is started through the launcher, which
                  # binds the store at /nix and keeps it locked while the
                  # jail runs. It stands between bwrap and its parent, so it
                  # is told when the jail is meant to end with that parent.
                  cmd = "${convict} launch --jail ${lib.escapeShellArg state.name} ${lib.optionalString state.dieWithParent "--die-with-parent "}-- ${state.cmd}";
                }
              )
            ))
          ];
      })
    ];
}
