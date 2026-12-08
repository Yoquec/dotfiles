# https://github.com/telegramdesktop/tdesktop
# https://github.com/flathub/org.telegram.desktop/blob/master/org.telegram.desktop.yml
{
  yoq,
  burrow,
  ...
}:
{
  burrow.telegram = {
    includes = [
      yoq.lib.jail
      burrow.graphics
    ];

    homeManager =
      { jail, pkgs, ... }:
      let
        jailed = jail "telegram-desktop" "${pkgs.telegram-desktop}/bin/Telegram" (
          with jail.combinators;
          [
            gui
            network
            gpu
            notifications
            (persist-home "telegram-desktop")
            (dbus {
              talk = [
                "org.kde.StatusNotifierWatcher"
                "com.canonical.AppMenu.Registrar"
                "com.canonical.indicator.application"
                "org.ayatana.indicator.application"
                "org.gnome.Mutter.IdleMonitor"
              ];
            })
          ]
        );

        # Icons for the original telegram package. The actual "telegram-desktop" package
        # is not included into `home.packages`, so its icons are not installed.
        icons = pkgs.runCommand "telegram-desktop-icons" { } ''
          mkdir -p $out/share
          ln -s ${pkgs.telegram-desktop}/share/icons $out/share/icons
        '';

        desktopItem = pkgs.makeDesktopItem {
          name = "telegram-desktop";
          exec = "telegram-desktop";
          icon = "org.telegram.desktop";
          desktopName = "Telegram";
          comment = "Telegram Desktop";
        };
      in
      {
        home.packages = [
          (pkgs.symlinkJoin {
            name = "telegram-desktop";
            paths = [
              jailed
              icons
              desktopItem
            ];
          })
        ];
      };
  };
}
