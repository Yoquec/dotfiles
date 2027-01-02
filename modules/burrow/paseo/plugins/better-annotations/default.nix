{ ... }:
{
  perSystem =
    { pkgs, ... }:
    {
      paseoPlugins.better-annotations = pkgs.callPackage ./_package.nix { };
    };

  burrow.paseo.homeManager =
    { pkgs, ... }:
    {
      burrow.paseo.plugins.better-annotations = pkgs.callPackage ./_package.nix { };
    };
}
