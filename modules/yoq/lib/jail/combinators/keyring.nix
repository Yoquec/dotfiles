# Grants dbus access to the Secret Service API (org.freedesktop.secrets),
# used by Electron's safeStorage to encrypt local data via the host's
# keyring (see burrow.keyring).
# https://www.electronjs.org/docs/latest/api/safe-storage
{ ... }:
{
  yoq.lib.jail.combinators = _: [
    (builtin: {
      keyring = builtin.dbus { talk = [ "org.freedesktop.secrets" ]; };
    })
  ];
}
