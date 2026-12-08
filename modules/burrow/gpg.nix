# https://nix-community.github.io/home-manager/options.xhtml#opt-services.gpg-agent.enable
{ ... }:
{
  burrow.gpg.homeManager =
    { pkgs, ... }:
    {
      programs.gpg.enable = true;

      services.gpg-agent = {
        enable = true;
        pinentry.package = pkgs.pinentry-gnome3;
      };

      # GnuPG recommends always setting this in shell startup, so gpg-agent
      # can fall back to the correct controlling terminal if it can't show a
      # graphical pinentry.
      programs.bash.initExtra = ''
        export GPG_TTY=$(tty)
      '';
      programs.zsh.initContent = ''
        export GPG_TTY=$(tty)
      '';
      programs.fish.interactiveShellInit = ''
        set -gx GPG_TTY (tty)
      '';
    };
}
