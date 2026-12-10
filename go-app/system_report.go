package main

import (
	"encoding/json"
	"os/exec"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

const reportLimit = 6000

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
	if len(out) > reportLimit {
		out = out[:reportLimit]
	}
	return strings.TrimSpace(out)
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

func hostReportRunner(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}
