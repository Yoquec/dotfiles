{ yoq, burrow, ... }: {
  den.aspects.framework = {
    includes = [
      yoq.ghostty
      burrow.fwupd
      burrow.nextcloud
      burrow.helvum
      burrow.blanket
      burrow.telegram
      burrow.keepassxc
      burrow.ssh-agent
      burrow.claude-code
    ];

    homeManager = { pkgs, ... }: {
      programs.htop.enable = true;

      home.packages = with pkgs; [
        jq
        bottom
        pciutils
        wdisplays
        signal-desktop
        yubikey-manager
      ];
    };
  };
}
