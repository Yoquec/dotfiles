{ ... }:
{
  burrow.browser.homeManager =
    {
      firefoxAddons,
      config,
      lib,
      ...
    }:
    let
      inherit (config.programs.librewolf.profiles.default) containers;

      alwaysOpenIn =
        container: hostnames:
        lib.listToAttrs (
          map (
            hostname:
            lib.nameValuePair "siteContainerMap@@_${hostname}" {
              userContextId = toString container.id;
              neverAsk = true;
            }
          ) hostnames
        );
    in
    {
      programs.librewolf.profiles.default.extensions = {
        packages = [ firefoxAddons.multi-account-containers ];

        # Keyed by the extension's addon ID. Its storage is rewritten from
        # this on every switch, so assignments made in the UI don't stick.
        settings."@testpilot-containers" = {
          force = true;
          settings = alwaysOpenIn containers.AI [
            "perplexity.ai"
            "www.perplexity.ai"
          ];
        };
      };
    };
}
