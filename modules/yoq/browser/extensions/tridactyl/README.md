# `tridactyl`

Installs [Tridactyl](https://github.com/tridactyl/tridactyl) and renders
`~/.config/tridactyl/tridactylrc` from Nix instead of committing a static rc
file. `tridactyl.nix` declares the options below and generates the file;
`default.nix` sets the current search engines/keybindings, and `stylix.nix`
contributes the `colourscheme stylix` line through `extraConfig`.

Set any of these from any module that's part of this aspect (same pattern
`stylix.nix` uses for `extraConfig`) — they all merge into the one generated
file.

## Options

### `yoq.tridactyl.searchUrls`

Search engines, rendered as `set searchurls.<name> <url>` lines.

*Type:* attribute set of string

*Default:* `{ }`

*Example:*

```nix
yoq.tridactyl.searchUrls = {
  nw = "https://nixos.wiki/index.php?search=%s";
};
```

### `yoq.tridactyl.keybindings`

Default-mode keybindings, rendered as `bind <key> <command>` lines. For
anything that needs tridactyl's own flags (e.g. `--mode=ex`) or `unbind`, use
`extraConfig` instead — raw tridactyl syntax, not this option.

*Type:* attribute set of string

*Default:* `{ }`

*Example:*

```nix
yoq.tridactyl.keybindings = {
  "gm" = "tabopen https://mail.proton.me";
};
```

### `yoq.tridactyl.extraConfig`

Raw `tridactylrc` lines, appended after `searchUrls` and `keybindings`.
Multiple modules can set this; the values are concatenated (it's a
`types.lines` option), not overwritten.

*Type:* strings concatenated with `"\n"`

*Default:* `""`

*Example:*

```nix
yoq.tridactyl.extraConfig = ''
  unbind --mode=ex <Tab>
  bind --mode=ex <C-j> ex.next_completion
'';
```
