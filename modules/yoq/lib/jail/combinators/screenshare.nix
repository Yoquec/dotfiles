# Wayland screen sharing via the ScreenCast portal.
# https://wiki.nixos.org/wiki/Wayland#Electron_and_Chromium
# https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.ScreenCast.html
{ ... }:
{
  yoq.lib.jail.combinators = _: [
    (builtin: {
      screenshare = builtin.dbus { talk = [ "org.freedesktop.portal.Desktop" ]; };
    })
  ];
}
