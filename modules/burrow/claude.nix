# https://claude.ai
{
  inputs,
  yoq,
  burrow,
  ...
}:
{
  burrow.whatsapp = {
    includes = [
      yoq.lib.jail
      burrow.graphics
    ];

    homeManager =
      {
        jail,
        pkgs,
        lib,
        config,
        ...
      }:
      {
        home.packages = [
          (inputs.self.lib.mkContainerizedWebapp
            {
              inherit pkgs lib jail;
              inherit (config.home) homeDirectory;
            }
            {
              name = "claude-website";
              browser = pkgs.ungoogled-chromium;
              url = "https://claude.ai";
              description = "Claude";
              extraCombinators = with jail.combinators; [
                notifications
                (try-readwrite "${config.home.homeDirectory}/Downloads")
              ];
            }
          )
        ];
      };
  };
}
