# ssh client with pinned host keys.
{ ... }:
{
  yoq.lib.jail.combinators =
    { pkgs, lib, ... }:
    [
      (builtin: {
        # `identityFile` is a private key on the host, bound read-only at the
        # same path. Anything in the jail can read it, so it should be a key
        # made for the jail that grants no more than the jail may do, never
        # one of the user's own.
        #
        # `knownHosts` is `host -> public host key`. Other hosts are refused
        # rather than trusted on first use.
        ssh =
          { identityFile, knownHosts }:
          builtin.compose [
            (builtin.add-pkg-deps [ pkgs.openssh ])
            (builtin.try-readonly identityFile)

            (builtin.write-text "/etc/ssh/ssh_config" ''
              IdentityFile ${identityFile}
              IdentitiesOnly yes
              StrictHostKeyChecking yes
            '')
            (builtin.write-text "/etc/ssh/ssh_known_hosts" (
              lib.concatLines (lib.mapAttrsToList (host: key: "${host} ${key}") knownHosts)
            ))
          ];
      })
    ];
}
