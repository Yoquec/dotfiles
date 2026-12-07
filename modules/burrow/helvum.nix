{ burrow, ... }: {
  burrow.helvum = {
    includes = [ burrow.audio ];

    homeManager =
      { pkgs, lib, ... }:
      let
        inherit (pkgs.stdenv.hostPlatform) isLinux;
      in
      {
        home.packages = lib.mkIf isLinux [ pkgs.helvum ];
      };
  };
}
