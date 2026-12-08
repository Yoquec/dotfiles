# https://librewolf.net
{ yoq, ... }:
{
  yoq.browser = {
    includes = [ yoq.theme ];

    homeManager =
      {
        host,
        lib,
        config,
        ...
      }:
      let
        isDarwin = lib.hasSuffix "-darwin" host.system;

        profiles.default = {
          settings = {
            # Enables sidebars, vertical tabs.
            "sidebar.revamp" = true;
            "sidebar.visibility" = "hide-sidebar";
            "sidebar.verticalTabs" = true;

            # Disable the new firefox branding
            "browser.nova.enabled" = false;

            "extensions.activeThemeID" =
              if config.yoq.theme.polarity == "dark" then
                "firefox-compact-dark@mozilla.org"
              else
                "firefox-compact-light@mozilla.org";
          };

          search = {
            force = true;
            default = "DuckDuckGo (No AI)";
            engines."DuckDuckGo (No AI)" = {
              urls = [ { template = "https://noai.duckduckgo.com/?q={searchTerms}"; } ];
              icon = "https://duckduckgo.com/favicon.ico";
            };
          };
        };
      in
      (
        if isDarwin then
          {
            stylix.targets.firefox.profileNames = [ "default" ];
            programs.firefox = {
              inherit profiles;
              enable = true;
              package = null;
            };
          }
        else
          {
            stylix.targets.librewolf.profileNames = [ "default" ];
            programs.librewolf = {
              inherit profiles;
              enable = true;
            };
            home.sessionVariables.BROWSER = lib.getExe config.programs.librewolf.package;
          }
      );
  };
}
