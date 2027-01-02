{ yoq, burrow, ... }:
{
  burrow.desktop = {
    includes = [
      yoq.theme
      burrow.sway
      burrow.file-manager
      burrow.polkit
      burrow.portals
      burrow.zathura
      burrow.swayimg
      burrow.network-manager-applet
      burrow.audio
      burrow.input
      burrow.notifications
      burrow.bluetooth
    ];

    homeManager =
      {
        pkgs,
        config,
        ...
      }:
      let
        inherit (config.yoq.theme) polarity;
      in
      {
        home.packages = with pkgs; [
          wdisplays
        ];

        fonts.fontconfig.enable = true;
        xdg.mimeApps.enable = true;

        gtk.iconTheme = {
          package = pkgs.papirus-icon-theme;
          name = if polarity == "dark" then "Papirus-Dark" else "Papirus-Light";
        };
      };
  };
}
