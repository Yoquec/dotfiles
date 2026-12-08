# Allows shelling out to a fake `xdg-open` that uses
# `open-urls-in-browser` combinator.
{ ... }:
{
  yoq.lib.jail.combinators =
    { pkgs, ... }:
    [
      (builtin: {
        xdg-open = builtin.compose [
          # Composed to yank the implementation of `browserchannel`
          builtin.open-urls-in-browser
          (builtin.add-pkg-deps [
            (pkgs.writeShellApplication {
              name = "xdg-open";
              text = ''exec browserchannel "$1"'';
            })
          ])
        ];
      })
    ];
}
