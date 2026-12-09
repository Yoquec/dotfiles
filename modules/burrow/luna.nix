# https://luna.amazon.es
{
  inputs,
  den,
  yoq,
  burrow,
  ...
}:
{
  burrow.luna = {
    includes = [
      yoq.lib.jail
      burrow.graphics
      (den.batteries.unfree [ "google-chrome" ])
    ];

    homeManager =
      {
        jail,
        pkgs,
        lib,
        config,
        ...
      }:
      {
        # uses proprietary google chrome for DRM
        home.packages = [
          (inputs.self.lib.mkContainerizedWebapp
            {
              inherit pkgs lib jail;
              inherit (config.home) homeDirectory;
            }
            {
              name = "luna";
              browser = pkgs.google-chrome;
              url = "https://luna.amazon.es";
              description = "Amazon Luna";
              extraCombinators = with jail.combinators; [
                gpu
                yubikey
                notifications
                # MPRIS control
                (dbus { own = [ "org.mpris.MediaPlayer2.*" ]; })
              ];
            }
          )
        ];
      };
  };
}
