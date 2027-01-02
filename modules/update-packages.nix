# Updates the repo's package derivations using `passthru.updateScript`.
{ ... }:
{
  perSystem =
    {
      pkgs,
      lib,
      config,
      ...
    }:
    let
      # The derivations of a set, nested ones included, by attribute path.
      derivations =
        prefix:
        lib.concatMapAttrs (
          name: value:
          let
            path = prefix ++ [ name ];
          in
          if lib.isDerivation value then
            { ${lib.concatStringsSep "." path} = value; }
          else if lib.isAttrs value then
            derivations path value
          else
            { }
        );

      packages = config.packages // derivations [ ] config.legacyPackages;

      updatable = lib.filterAttrs (_: package: package ? updateScript) packages;

      update =
        attr: package:
        let
          command = lib.toList (package.updateScript.command or package.updateScript);
          # https://github.com/NixOS/nixpkgs/blob/master/pkgs/README.md#how-are-update-scripts-executed
          environment = [
            "UPDATE_NIX_NAME=${package.name}"
            "UPDATE_NIX_PNAME=${lib.getName package}"
            "UPDATE_NIX_OLD_VERSION=${lib.getVersion package}"
            "UPDATE_NIX_ATTR_PATH=${attr}"
            # Same as nix-update's `--flake`: https://github.com/Mic92/nix-update#usage
            "UPDATE_NIX_FLAKE=1"
          ];
        in
        ''
          echo "updating ${attr}" >&2
          env ${lib.escapeShellArgs environment} ${lib.escapeShellArgs command}
        '';
    in
    {
      apps.update-packages = {
        meta.description = "Runs the update script of every package of the flake that has one";
        program = pkgs.writeShellApplication {
          name = "update-packages";
          runtimeInputs = [ pkgs.coreutils ];
          text = lib.concatStrings (lib.mapAttrsToList update updatable);
        };
      };
    };
}
