# Makes path arguments absolute. Useful when the jail does not start in the
# caller's working directory.
{ ... }:
{
  yoq.lib.jail.combinators = _: [
    (builtin: {
      absolute-args = builtin.include-once "absolute-args" (
        builtin.add-runtime /* bash */ ''
          JAIL_ABSOLUTE_ARGS=()
          for arg in "$@"; do
            if [ -e "$arg" ]; then
              arg=$(realpath "$arg")
            fi
            JAIL_ABSOLUTE_ARGS+=("$arg")
          done
          set -- "''${JAIL_ABSOLUTE_ARGS[@]}"
        ''
      );
    })
  ];
}
