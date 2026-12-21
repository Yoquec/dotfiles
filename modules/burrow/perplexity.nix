{ burrow, ... }: {
  burrow.perplexity = {
    includes = [ burrow.agenix ];

    homeManager =
      {
        config,
        pkgs,
        lib,
        ...
      }:
      {
        age.secrets.perplexity.rekeyFile = ../../secrets/perplexity.age;

        programs.mcp = {
          enable = true;
          servers.perplexity = {
            command = lib.getExe pkgs.perplexity-mcp;
            env.PERPLEXITY_API_KEY.file = config.age.secrets.perplexity.path;
          };
        };
      };
  };
}
