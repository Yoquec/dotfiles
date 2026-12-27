# https://github.com/artemsen/swayimg
{ yoq, ... }:
{
  burrow.swayimg = {
    includes = [ yoq.lib.jail ];

    homeManager =
      {
        jail,
        pkgs,
        ...
      }:
      let
        jailed = jail "swayimg" pkgs.swayimg (
          with jail.combinators;
          [
            gui-safe

            absolute-args
            readonly-runtime-args
          ]
        );

        share = pkgs.runCommand "swayimg-share" { } ''
          mkdir -p $out
          ln -s ${pkgs.swayimg}/share $out/share
        '';
      in
      {
        home.packages = [
          (pkgs.symlinkJoin {
            name = "swayimg";
            paths = [
              jailed
              share
            ];
          })
        ];

        xdg.mimeApps.defaultApplications = {
          "image/png" = "swayimg.desktop";
          "image/jpeg" = "swayimg.desktop";
          "image/gif" = "swayimg.desktop";
        };
      };
  };
}
