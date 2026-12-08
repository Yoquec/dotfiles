# https://wiki.nixos.org/wiki/Waydroid
{
  burrow.virtualization.waydroid = {
    nixos =
      { pkgs, ... }:
      {
        virtualisation.waydroid = {
          enable = true;
          # https://github.com/waydroid/waydroid/issues/2094
          package = pkgs.waydroid-nftables;
        };

        # Clipboard sharing between host and container.
        environment.systemPackages = [ pkgs.wl-clipboard ];
      };
  };
}
