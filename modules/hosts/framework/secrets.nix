{ burrow, ... }:
{
  den.aspects.framework.nixos.age.rekey.localStorageDir =
    ../../../secrets + "/rekeyed/framework/nixos";

  den.aspects."yoquec@framework" = {
    includes = [ burrow.agenix ];

    homeManager.age.rekey = {
      localStorageDir = ../../../secrets + "/rekeyed/framework/yoquec";
      hostPubkey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKVuZC8VJWJKbi+wa3S8iXpp8/6EQZ53e4SBQ5wtWBOS yoquec@framework";
    };
  };
}
