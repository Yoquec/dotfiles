{ ... }:
{
  yoq.lib.jail.combinators =
    { lib, ... }:
    [
      (
        builtin:
        let
          # Sets an environment variable from a file read on the host at
          # launch (the path may use shell variables). The value reaches
          # bwrap through a file descriptor rather than through its
          # arguments, which any process on the host can read.
          read-env-file =
            name: path:
            assert lib.isValidPosixName name;
            builtin.compose [
              (builtin.add-runtime ''
                exec {JAIL_ENV_FILE_FD_${name}}< <(printf '%s\0' --setenv ${name} "$(<"${path}")")
              '')
              (builtin.unsafe-add-raw-args "--args \"\$JAIL_ENV_FILE_FD_${name}\"")
            ];
        in
        {
          inherit read-env-file;

          # The same for a set of them, as NAME -> path.
          read-env-files = files: builtin.compose (lib.mapAttrsToList read-env-file files);
        }
      )
    ];
}
