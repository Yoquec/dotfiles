# `paseoPlugins.<name>` among the flake's packages, as nixpkgs has
# `vimPlugins`. Under `legacyPackages`: `packages` cannot nest.
{ ... }:
{
  perSystem =
    { config, lib, ... }:
    {
      options.paseoPlugins = lib.mkOption {
        type = lib.types.lazyAttrsOf lib.types.package;
        default = { };
        description = "Paseo plugins.";
      };

      config.legacyPackages.paseoPlugins = config.paseoPlugins;
    };
}
