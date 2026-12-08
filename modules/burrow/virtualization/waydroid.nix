# https://wiki.nixos.org/wiki/Waydroid
{
  burrow.virtualization.waydroid = {
    nixos =
      { pkgs, lib, ... }:
      {
        virtualisation.waydroid = {
          enable = true;
          # https://github.com/waydroid/waydroid/issues/2094
          package = pkgs.waydroid-nftables;
        };

        # Disable startup at boot
        systemd.services.waydroid-container.wantedBy = lib.mkForce [ ];

        # Clipboard sharing between host and container.
        environment.systemPackages = [ pkgs.wl-clipboard ];
      };
  };
}
