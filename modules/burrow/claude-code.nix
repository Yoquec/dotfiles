# https://github.com/anthropics/claude-code
{ den, yoq, ... }:
let
  # What claude is given in every jail that runs it.
  managed =
    { config, lib }:
    let
      isFileRef = lib.isAttrs;

      mcpServers = lib.optionalAttrs config.programs.mcp.enable (
        lib.filterAttrs (_: server: lib.hm.mcp.resolveEnabled server != false) config.programs.mcp.servers
      );
    in
    {
      # File-backed env values (`env.<VAR>.file`), as VAR -> path. They are
      # read on the host when claude launches and passed in through the
      # jail's environment, so secret files never have to be visible inside
      # it and secrets never enter the Nix store.
      secretEnv = lib.concatMapAttrs (
        _: server: lib.mapAttrs (_: ref: ref.file) (lib.filterAttrs (_: isFileRef) server.env)
      ) mcpServers;

      # Bound at /etc/claude-code inside the jail only, where claude treats
      # it as administrator-deployed. It takes exclusive control: nothing in
      # ~/.claude.json, a project's .mcp.json or a plugin loads, and
      # `claude mcp add` is refused, so these are the only servers besides
      # the claude.ai connectors that managedSettings allows back in.
      # https://code.claude.com/docs/en/managed-mcp
      managedMcp = builtins.toJSON {
        mcpServers = lib.mapAttrs (
          _: server:
          lib.hm.mcp.transformMcpServer {
            inherit server;
            exclude = [ "enabled" ];
            extraTransforms = [
              lib.hm.mcp.addType
              (server: server // { env = lib.filterAttrs (_: value: !isFileRef value) server.env; })
            ];
          }
        ) mcpServers;
      };
    };
in
{
  burrow.claude-code = rec {
    includes = [
      yoq.git
      yoq.lib.jail
      (den.batteries.unfree [ "claude-code" ])
      provides.paseo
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
        inherit (managed { inherit config lib; }) secretEnv managedMcp;
        claudeDir = "${config.home.homeDirectory}/.claude";
        certfile = "${pkgs.cacert}/etc/ssl/certs/ca-bundle.crt";

        managedSettings = builtins.toJSON { allowAllClaudeAiMcps = true; };

        # Instructions claude loads in every project, from the same directory.
        # https://code.claude.com/docs/en/memory
        managedInstructions = ''
          # Jail

          - `ssh` here has a single key: a read-only deploy key for the user's
            dotfiles repo. Any other ssh operation, such as pushing or fetching
            a private repo, cannot be done from this jail: ask the user to run
            it on the host instead of looking for another way.
        '';

        jailedClaude = jail "claude" pkgs.claude-code (
          with jail.combinators;
          [
            # claude's persistent state (incl. login credentials). Only this
            # directory persists; the rest of the home is a tmpfs.
            # CLAUDE_CONFIG_DIR makes claude keep its ~/.claude.json in here
            # too, rather than in the ephemeral home root.
            (add-runtime "mkdir -p ${lib.escapeShellArg claudeDir}")
            (readwrite claudeDir)
            (set-env "CLAUDE_CONFIG_DIR" claudeDir)
            (try-readonly "${claudeDir}/settings.json")

            # A private nix store per working directory, so claude can build
            # and enter dev environments without the host's daemon or store.
            (nix-store { })

            # write-text also adds the text's store references to the jail,
            # which is what makes the servers' own binaries visible in it.
            (write-text "/etc/claude-code/managed-mcp.json" managedMcp)
            (write-text "/etc/claude-code/managed-settings.json" managedSettings)
            (write-text "/etc/claude-code/CLAUDE.md" managedInstructions)

            network
            confirm-mount-cwd
            (git config.programs.git.settings.user)

            # A key of the jail's own: a read-only deploy key on the dotfiles
            # repo, which nix needs to fetch that repo's LFS files.
            (ssh {
              identityFile = "${config.home.homeDirectory}/.ssh/claude";
              knownHosts."github.com" =
                "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl";
            })

            agent.bash
            agent.commonTools
            agent.neovim

            # resolve ca certificates (fixes UNABLE_TO_GET_ISSUER_CERT_LOCALLY)
            # see: https://github.com/anthropics/claude-code/issues/2816
            (readonly certfile)
            (set-env "SSL_CERT_FILE" certfile)

            (set-env "DISABLE_TELEMETRY" "1")
            (set-env "DISABLE_ERROR_REPORTING" "1")

            (read-env-files secretEnv)
          ]
        );
      in
      {
        # Not using the broken home-manager module for configuration management
        # see: https://github.com/nix-community/home-manager/issues/9906
        home.packages = [ jailedClaude ];
      };

    # claude as an agent of burrow.paseo, wherever that is included too.
    provides.paseo = {
      includes = [ (den.batteries.unfree [ "claude-code" ]) ];

      homeManager =
        {
          pkgs,
          config,
          lib,
          options,
          ...
        }:
        let
          inherit (managed { inherit config lib; }) secretEnv managedMcp;

          managedConfig =
            pkgs.runCommand "claude-code-paseo"
              {
                inherit managedMcp;
                inherit (config.burrow.paseo) instructions;
                passAsFile = [
                  "managedMcp"
                  "instructions"
                ];
              }
              ''
                mkdir $out
                cp $managedMcpPath $out/managed-mcp.json
                cp $instructionsPath $out/CLAUDE.md
              '';
        in
        {
          config = lib.optionalAttrs (options ? burrow.paseo) {
            burrow.paseo = {
              providers.claude = {
                enable = true;
                package = pkgs.claude-code;
              };

              env = {
                DISABLE_TELEMETRY = "1";
                DISABLE_ERROR_REPORTING = "1";
              };
              envFiles = secretEnv;

              mounts."/etc/claude-code" = managedConfig;
            };
          };
        };
    };
  };
}
