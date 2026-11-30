{ ... }:
{
  yoq.browser.homeManager =
    { lib, config, ... }:
    let
      cfg = config.yoq.tridactyl;

      lines =
        (lib.mapAttrsToList (name: url: "set searchurls.${name} ${url}") cfg.searchUrls)
        ++ (lib.mapAttrsToList (key: command: "bind ${key} ${command}") cfg.keybindings)
        ++ [ cfg.extraConfig ];
    in
    {
      options.yoq.tridactyl = {
        searchUrls = lib.mkOption {
          type = lib.types.attrsOf lib.types.str;
          default = { };
          description = "Tridactyl search engines, as `set searchurls.<name> <url>` lines.";
        };

        keybindings = lib.mkOption {
          type = lib.types.attrsOf lib.types.str;
          default = { };
          description = "Default-mode tridactyl keybindings, as `bind <key> <command>` lines.";
        };

        extraConfig = lib.mkOption {
          type = lib.types.lines;
          default = "";
          description = "Raw tridactylrc lines, appended last (mode-specific binds, unbinds, colourscheme, etc).";
        };
      };

      config.xdg.configFile."tridactyl/tridactylrc".text = lib.concatStringsSep "\n" lines;
    };
}
