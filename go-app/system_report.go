package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

const reportLimit = 6000
const reportCommandTimeout = 5 * time.Second

var allowedReportCommands = map[string]bool{
	"uname -r":                  true,
	"df -h /":                   true,
	"free -h":                   true,
	"lsblk -f":                  true,
	"hostname":                  true,
	"locale":                    true,
	"date +%Z %z":               true,
	"localectl status":          true,
	"bootctl status --no-pager": true,
	"pacman -Qq":                true,
	"findmnt -n -o FSTYPE /":    true,
	"xfconf-query --channel xsettings --property /Net/ThemeName":       true,
	"xfconf-query --channel xsettings --property /Net/IconThemeName":   true,
	"xfconf-query --channel xsettings --property /Gtk/CursorThemeName": true,
	"xfconf-query --channel xfwm4 --property /general/theme":           true,
}

// buildSystemReport is the read-only Go equivalent of system_report(). Every
// command is fixed argv; no shell, sudo or mutation is involved.
func buildSystemReport(p suite.Platform, run readOnlyRunner) map[string]any {
	checks := map[string]any{}
	for name, argv := range map[string][]string{
		"kernel": {"uname", "-r"},
		"disk":   {"df", "-h", "/"},
		"memory": {"free", "-h"},
		"boot":   {"lsblk", "-f"},
	} {
		checks[name] = reportValue(argv, run)
	}
	return map[string]any{
		"environment": environmentReport(p),
		"checks":      checks,
		"note":        "Somente leitura. Locale, timezone, bootloader, usuários e discos não são alterados.",
	}
}

// buildSettingsReport mirrors settings_report(). On non-Arch or non-systemd
// hosts it still reports, but guided mutations stay out of scope.
func buildSettingsReport(p suite.Platform, run readOnlyRunner) map[string]any {
	checks := map[string]any{}
	for name, argv := range map[string][]string{
		"hostname":   {"hostname"},
		"locale":     {"locale"},
		"timezone":   {"date", "+%Z %z"},
		"keymap":     {"localectl", "status"},
		"bootloader": {"bootctl", "status", "--no-pager"},
	} {
		if (name == "keymap" || name == "bootloader") && p.Init != "systemd" {
			continue
		}
		checks[name] = reportValue(argv, run)
	}
	return map[string]any{
		"environment": environmentReport(p),
		"settings":    checks,
		"guided": []any{"timezone", "hostname", "locale", "keymap", "users",
			"bootloader", "disk", "encryption", "swap"},
		"note": "Bootloader, usuários, partições, criptografia e swap: inspeção/guia, sem mutação. Aplicação de locale/timezone/hostname/keymap apenas em Arch/systemd nesta fase.",
	}
}

func reportValue(argv []string, run readOnlyRunner) string {
	out, err := run(argv[0], argv[1:]...)
	if err != nil || strings.TrimSpace(out) == "" {
		return "indisponível"
	}
	return strings.TrimSpace(truncateUTF8(out, reportLimit))
}

// truncateUTF8 keeps the report byte limit without returning malformed UTF-8.
func truncateUTF8(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(value) <= limit {
		return value
	}
	value = value[:limit]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

func environmentReport(p suite.Platform) map[string]any {
	return map[string]any{
		"distribution": p.ID,
		"init":         p.Init,
		"arch":         p.Arch,
		"guest":        p.Guest,
	}
}

func suiteReportJSON(value map[string]any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return `{"note":"Não foi possível gerar o relatório."}`
	}
	return string(raw)
}

// hostReportRunner executes only the fixed, read-only probes used by the
// system and settings reports. It has no shell, sudo, caller-defined argv,
// unbounded output, or unbounded runtime.
func hostReportRunner(name string, args ...string) (string, error) {
	command := strings.TrimSpace(name + " " + strings.Join(args, " "))
	if !allowedReportCommands[command] {
		return "", fmt.Errorf("sondagem de relatório não permitida")
	}
	ctx, cancel := context.WithTimeout(context.Background(), reportCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var output cappedBuffer
	output.limit = reportLimit
	if command == "pacman -Qq" {
		output.limit = 64 * 1024
	}
	cmd.Stdout, cmd.Stderr = &output, &output
	err := cmd.Run()
	if ctx.Err() != nil {
		return output.String(), ctx.Err()
	}
	return output.String(), err
}
