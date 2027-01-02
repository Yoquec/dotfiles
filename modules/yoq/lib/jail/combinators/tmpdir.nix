# Points TMPDIR at a directory every launch of the jail shares.
{ ... }:
{
  yoq.lib.jail.combinators =
    { lib, ... }:
    [
      (builtin: {
        tmpdir =
          dir:
          builtin.wrap-entry (entry: ''
            export TMPDIR=${lib.escapeShellArg dir}
            mkdir -p "$TMPDIR"
            exec ${entry}
          '');
      })
    ];
}
