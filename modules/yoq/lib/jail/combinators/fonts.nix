# Fonts for a jail, which sees the system's fontconfig but not the home's.
{ ... }:
{
  yoq.lib.jail.combinators =
    { pkgs, lib, ... }:
    [
      (builtin: {
        fonts =
          families:
          let
            generic = {
              sansSerif = "sans-serif";
              serif = "serif";
              monospace = "monospace";
              emoji = "emoji";
            };

            # https://github.com/NixOS/nixpkgs/blob/master/nixos/modules/config/fonts/fontconfig.nix
            dir = package: "<dir>${package}</dir>";

            genericName =
              family:
              generic.${family}
                or (throw "fonts: unknown family `${family}`, expected one of: ${toString (lib.attrNames generic)}");

            alias = family: font: ''
              <alias binding="same">
                <family>${genericName family}</family>
                <prefer><family>${lib.escapeXML font.name}</family></prefer>
              </alias>
            '';

            # Once each: families may share a package.
            packages = lib.unique (lib.mapAttrsToList (_: font: "${font.package}") families);

            conf = pkgs.writeText "jail-fonts.conf" ''
              <?xml version="1.0"?>
              <!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">
              <fontconfig>
              ${lib.concatMapStringsSep "\n" dir packages}
              ${lib.concatStrings (lib.mapAttrsToList alias families)}</fontconfig>
            '';
          in
          # Where fontconfig looks for the user's configuration, read ahead
          # of the system's defaults, which these then come before. bind-pkg
          # also adds the fonts themselves to the jail.
          builtin.bind-pkg (builtin.noescape "~/.config/fontconfig/conf.d/50-jail-fonts.conf") conf;
      })
    ];
}
