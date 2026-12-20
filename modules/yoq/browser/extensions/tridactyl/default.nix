# https://github.com/tridactyl/tridactyl
#
# tridactyl-native is required for the rc file (~/.config/tridactyl/tridactylrc)
# to be read from disk; without it, settings only persist in extension storage.
{ ... }:
{
  yoq.browser.homeManager =
    {
      host,
      lib,
      pkgs,
      firefoxAddons,
      ...
    }:
    let
      program = if lib.hasSuffix "-darwin" host.system then "firefox" else "librewolf";
    in
    {
      programs."${program}" = {
        nativeMessagingHosts = [ pkgs.tridactyl-native ];
        profiles.default.extensions.packages = [ firefoxAddons.tridactyl ];
      };

      yoq.tridactyl = {
        searchUrls = {
          dd = "https://duckduckgo.com/?q=%s";
          yt = "https://www.youtube.com/results?search_query=%s";
          w = "https://www.wikipedia.org/w/index.php?title=Special:Search&search=%s";
          gh = "https://github.com/search?q=%s";
          ghu = "https://github.com/search?q=%s&type=users";
          ghi = "https://github.com/search?q=%s&type=issues";
          ghp = "https://github.com/search?q=%s&type=pullrequests";
          ghr = "https://github.com/search?q=%s&type=repositories";
          home = "https://nix-community.github.io/home-manager/?search=%s";
        };

        extraConfig = ''
          " cycle completions with C-j/C-k instead of Tab/S-Tab.
          unbind --mode=ex <Tab>
          unbind --mode=ex <S-Tab>
          bind --mode=ex <C-j> ex.next_completion
          bind --mode=ex <C-k> ex.prev_completion
        '';
      };
    };
}
