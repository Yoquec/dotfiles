# https://github.com/emersion/mako
{ yoq, ... }:
{
  burrow.notifications = {
    includes = [ yoq.theme ];

    homeManager =
      { pkgs, ... }:
      {
        services.mako = {
          enable = true;
          settings = {
            default-timeout = 7500;
          };
        };
        home.packages = [ pkgs.libnotify ];
      };
  };
}
