{ yoq, ... }:
let
  # yubikey identities used for decryption
  # See: https://github.com/oddlama/agenix-rekey/pull/28
  #
  # Interpolated rather than passed as paths: agenix-rekey `toString`s a path,
  # which yields a context-free string into the flake's `-source` store path.
  # Nothing then forces that tree to exist on disk when `agenix rekey` runs
  # ("Identity file not found"). Interpolating copies each stub to its own
  # store path and carries the dependency. These are public YubiKey stubs.
  masterIdentities = [
    {
      identity = "${../../secrets/identities/d8a12e1d.pub}";
      pubkey = "age1yubikey1qwp387mvs0n3jana7mmhqqaphaljdyaf4wf42xrxsknygzugs2yczvc60hu";
    }
    {
      identity = "${../../secrets/identities/d3f3fff5.pub}";
      pubkey = "age1yubikey1q0vg69n4ksl2kk2ahqqhellvw33hkl4al26rpa2hsmfc9teamny36d06sca";
    }
  ];
in
{
  burrow.agenix = {
    includes = [ yoq.agenix ];

    homeManager.age.rekey = { inherit masterIdentities; };
    nixos.age.rekey = { inherit masterIdentities; };
  };
}
