package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// buildXfcePreview is a read-only Go port of xfce_look(apply=False). It never
// calls xfconf-query --set and never changes themes, icons or cursors.
func buildXfcePreview(home, display, desktop string,
	look func(string) (string, error), run readOnlyRunner, stat func(string) (os.FileInfo, error)) (string, error) {
	if _, err := look("xfconf-query"); err != nil {
		return "", fmt.Errorf("instale lab_desktop_config para usar Xfconf")
	}
	if strings.TrimSpace(display) == "" || !strings.Contains(strings.ToLower(desktop), "xfce") {
		return "", fmt.Errorf("abra esta opção dentro de uma sessão Xfce")
	}
	for _, rel := range []string{
		".themes/Chicago95/index.theme", ".icons/Chicago95/index.theme",
		".icons/Chicago95_Standard_Cursors/index.theme",
	} {
		info, err := stat(filepath.Join(home, rel))
		if err != nil || !info.Mode().IsRegular() {
			return "", fmt.Errorf("instale lab_chicago95 antes de aplicar o tema")
		}
	}
	props := []struct{ channel, property, value string }{
		{"xsettings", "/Net/ThemeName", "Chicago95"},
		{"xsettings", "/Net/IconThemeName", "Chicago95"},
		{"xsettings", "/Gtk/CursorThemeName", "Chicago95_Standard_Cursors"},
		{"xfwm4", "/general/theme", "Chicago95"},
	}
	lines := []string{}
	for _, item := range props {
		out, err := run("xfconf-query", "--channel", item.channel, "--property", item.property)
		previous := "(padrão)"
		if err == nil && strings.TrimSpace(out) != "" {
			previous = strings.TrimSpace(out)
		}
		lines = append(lines, fmt.Sprintf("%s/%s: %s → %s", item.channel, item.property, previous, item.value))
	}
	return strings.Join(lines, "\n"), nil
}

func hostXfcePreview() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return buildXfcePreview(home, os.Getenv("DISPLAY"), os.Getenv("XDG_CURRENT_DESKTOP"),
		exec.LookPath, hostReportRunner, os.Stat)
}
