# https://ghostty.org
{ yoq, burrow, ... }:
{
  yoq.ghostty = {
    includes = [
      yoq.theme
      burrow.graphics
    ];

    homeManager =
      {
        pkgs,
        lib,
        config,
        ...
      }:
      let
        inherit (config.lib.stylix) colors;
        inherit (pkgs.stdenv.hostPlatform) isDarwin isLinux;

        shader = pkgs.callPackage ./_shader.nix { };
      in
      {
        programs.ghostty = {
          enable = true;
          package = if isDarwin then pkgs.ghostty-bin else pkgs.ghostty;

          settings = {
            cursor-style = "block";
            cursor-style-blink = false;

            custom-shader = "${shader}";

            window-padding-x = "20";
            window-padding-y = "25, 5";
          }
          // lib.optionalAttrs isLinux {
            window-decoration = "server";
            window-theme = "system";
            gtk-titlebar = false;
            gtk-single-instance = true;

            font-style = "Medium";
            font-style-bold = "Bold";
            font-style-italic = "Medium Italic";
            font-style-bold-italic = "Bold Italic";
          }
          // lib.optionalAttrs isDarwin {
            font-thicken = true;
            macos-titlebar-style = "hidden";
          };

          themes.stylix.cursor-color = lib.mkForce colors.withHashtag.base0E;
        };

        wayland.windowManager.sway.config.terminal = "ghostty";
      };
  };
}
