{ inputs, ... }:
{
  flake-file.inputs = {
    agenix.url = "github:ryantm/agenix";
    agenix-rekey.url = "github:oddlama/agenix-rekey";
  };

  yoq.agenix = {
    homeManager = {
      imports = [
        inputs.agenix.homeManagerModules.default
        inputs.agenix-rekey.homeManagerModules.default
      ];

      age.rekey.storageMode = "local";
    };

    nixos = {
      imports = [ inputs.agenix-rekey.nixosModules.default ];
      age.rekey.storageMode = "local";

      # Yubikey support
      services.pcscd.enable = true;
    };
  };
}
