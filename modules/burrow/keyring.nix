# https://wiki.nixos.org/wiki/GNOME/Keyring
{ ... }:
{
  burrow.keyring.nixos = {
    # NOTE: Must update ./element.nix's
    # --password-store flag if changed
    services.gnome.gnome-keyring.enable = true;
    programs.seahorse.enable = true;
    security.pam.services.login.enableGnomeKeyring = true;
  };
}
