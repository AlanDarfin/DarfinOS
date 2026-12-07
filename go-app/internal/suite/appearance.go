package suite

import (
	"context"
	"fmt"
)

const nativeStyleAccent = "#ffcb2e"

const compactI3Style = `# DarfinOS · i3 compacto
set $mod Mod4
font pango:OpenMono 9
default_border pixel 2
default_floating_border pixel 2
gaps inner 4
gaps outer 0
floating_modifier $mod
bindsym $mod+Return exec i3-sensible-terminal
bindsym $mod+d exec dmenu_run
bindsym $mod+Shift+q kill
bindsym $mod+Shift+r restart
bindsym $mod+Left focus left
bindsym $mod+Down focus down
bindsym $mod+Up focus up
bindsym $mod+Right focus right
bindsym $mod+Shift+Left move left
bindsym $mod+Shift+Down move down
bindsym $mod+Shift+Up move up
bindsym $mod+Shift+Right move right
bindsym $mod+h split h
bindsym $mod+v split v
bindsym $mod+w layout tabbed
bindsym $mod+e layout toggle split
bindsym $mod+f fullscreen toggle
bindsym $mod+Shift+space floating toggle
bindsym $mod+1 workspace number 1
bindsym $mod+2 workspace number 2
bindsym $mod+3 workspace number 3
bindsym $mod+Shift+1 move container to workspace number 1
bindsym $mod+Shift+2 move container to workspace number 2
bindsym $mod+Shift+3 move container to workspace number 3
client.focused #ffcb2e #1c2026 #ffffff #ffcb2e #ffcb2e
bar {
    status_command i3status
    colors {
        background #171a1f
        statusline #f2f2f2
        focused_workspace #ffcb2e #272727 #ffffff
    }
}
`

func (s Service) i3CompactTemplate(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []byte(compactI3Style), nil
}

func validateWindowMaker(ctx context.Context, body []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(body) == 0 || len(body) > 16*1024 || string(body) != workstationStyle {
		return fmt.Errorf("arquivo de estilo Window Maker não corresponde ao preset nativo")
	}
	return nil
}
