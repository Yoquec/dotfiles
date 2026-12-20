{ yoq, burrow, ... }: {
  den.aspects.framework = {
    includes = [
      yoq.ghostty
      burrow.gpg
      burrow.luna
      burrow.fwupd
      burrow.nextcloud
      burrow.helvum
      burrow.blanket
      burrow.element
      burrow.telegram
      burrow.keepassxc
      burrow.ssh-agent
      burrow.perplexity
      burrow.claude-code
      burrow.virtualization.waydroid
    ];

    homeManager = { pkgs, ... }: {
      programs.htop.enable = true;

      home.packages = with pkgs; [
        jq
        tlrc
        bottom
        pciutils
        wdisplays
        gnome-clocks
        signal-desktop
        yubikey-manager
      ];
    };
  };
}
