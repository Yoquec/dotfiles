{ inputs, ... }:
let
  config = {
    programs.nixfmt.enable = true;
    programs.gofmt.enable = true;
    programs.stylua.enable = true;
    settings.global.excludes = [
      "*.qcow2"
      "flake.lock"
      # snipmate format: indentation (literal tabs) is semantically
      # significant, no formatter understands this format safely.
      "*.snippets"
    ];
  };
in
{
  flake-file.inputs.treefmt-nix.url = "github:numtide/treefmt-nix";

  imports = [ inputs.treefmt-nix.flakeModule ];
  perSystem.treefmt =
    { pkgs, ... }:
    {
      imports = [ config ];

      # Broken on darwin: https://github.com/numtide/treefmt-nix/pull/418
      programs.actionlint.enable = pkgs.stdenv.hostPlatform.isLinux;
    };

  # export the configuration to consumers
  flake.flakeModules.treefmt = {
    imports = [ inputs.treefmt-nix.flakeModule ];
    perSystem.treefmt = config;
  };
}
