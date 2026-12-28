{ ... }:
{
  den.aspects.framework.provides.to-users.homeManager = { pkgs, lib, ... }: {
    wayland.windowManager.sway.config = {
      output."eDP-1".scale = "1.33";

      input."*" = {
        xkb_layout = "eu";
      };

      input."1:1:AT_Translated_Set_2_keyboard" = {
        xkb_options = "caps:swapescape";
        repeat_delay = "300";
        repeat_rate = "50";
      };

      input."type:touchpad" = {
        natural_scroll = "enabled";
      };

      keybindings = {
        "XF86MonBrightnessDown" = "exec ${lib.getExe pkgs.brightnessctl} -d amdgpu_bl1 set 5%-";
        "XF86MonBrightnessUp" = "exec ${lib.getExe pkgs.brightnessctl} -d amdgpu_bl1 set 5%+";
      };
    };
  };
}
