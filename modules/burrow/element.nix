# https://element.io
{
  yoq,
  burrow,
  ...
}:
{
  burrow.element = {
    includes = [
      yoq.lib.jail
      yoq.browser
      burrow.graphics
    ];

    homeManager =
      {
        jail,
        pkgs,
        lib,
        ...
      }:
      let
        # Force the backend to be burrow.keyring's actual gnome-keyring
        # setup instead of relying on broken automatic detection.
        element-desktop = pkgs.element-desktop.override {
          commandLineArgs = "--password-store=gnome-libsecret";
        };

        jailed = jail "element-desktop" (lib.getExe element-desktop) (
          with jail.combinators;
          [
            gui
            gpu
            camera
            network
            keyring
            xdg-open
            screenshare
            notifications
            (persist-home "element-desktop")
            (dbus {
              talk = [
                "org.kde.StatusNotifierWatcher"
                "com.canonical.AppMenu.Registrar"
                "com.canonical.indicator.application"
                "org.ayatana.indicator.application"
                "org.gnome.Mutter.IdleMonitor"
              ];
            })

            # Electron's single-instance lock hands off to the running
            # instance over a socket under $TMPDIR, which bwrap otherwise
            # resets to an empty tmpfs on every invocation, breaking that
            # handoff (e.g. a second launch from an SSO login redirect opens
            # a new window instead). Point TMPDIR at the already-persisted
            # $HOME so it's shared across invocations.
            (wrap-entry (entry: ''
              export TMPDIR="$HOME/.cache/tmp"
              mkdir -p "$TMPDIR"
              ${entry} "$@"
            ''))
          ]
        );

        # Icons for the real element-desktop package; our jailed wrapper
        # only produces bin/element-desktop, so these are lost otherwise.
        icons = pkgs.runCommand "element-desktop-icons" { } ''
          mkdir -p $out/share
          ln -s ${pkgs.element-desktop}/share/icons $out/share/icons
        '';

        # https://github.com/element-hq/element-web/issues/33359
        desktopItem = pkgs.makeDesktopItem {
          name = "element-desktop";
          exec = "element-desktop %u";
          icon = "element";
          desktopName = "Element";
          comment = "Matrix client for desktop";
          mimeTypes = [
            "x-scheme-handler/element"
            "x-scheme-handler/io.element.desktop"
          ];
        };
      in
      {
        programs.element-desktop.enable = true;
        programs.element-desktop.package = pkgs.symlinkJoin {
          name = "element-desktop";
          paths = [
            jailed
            icons
            desktopItem
          ];
        };

        xdg.mimeApps.defaultApplications = {
          "x-scheme-handler/element" = "element-desktop.desktop";
          "x-scheme-handler/io.element.desktop" = "element-desktop.desktop";
        };
      };
  };
}
