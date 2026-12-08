# https://wiki.nixos.org/wiki/Waydroid
{
  burrow.virtualization.waydroid = {
    nixos =
      { pkgs, ... }:
      {
        virtualisation.waydroid.enable = true;

        # Clipboard sharing between host and container.
        environment.systemPackages = [ pkgs.wl-clipboard ];
      };
  };
}
