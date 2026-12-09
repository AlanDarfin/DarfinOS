package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// readOnlyRunner mirrors the Python _read_only helper: fixed argv, no shell,
// no sudo. Tests inject a fake so no process is started offline.
type readOnlyRunner func(name string, args ...string) (string, error)

// buildMaintenanceReport is the Go-native, read-only equivalent of
// darfinos_control.maintenance_status(). It only inspects tools, autostart
// entries and a couple of user services; it never runs topgrade or pacdiff.
func buildMaintenanceReport(home string, look func(string) (string, error), run readOnlyRunner) map[string]any {
	tools := map[string]any{}
	for _, name := range []string{"topgrade", "arch-update", "arch-update-tray"} {
		_, err := look(name)
		tools[name] = err == nil
	}
	autostart := []any{}
	folder := filepath.Join(home, ".config", "autostart")
	if info, err := os.Lstat(folder); err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		entries, err := os.ReadDir(folder)
		if err == nil {
			names := []string{}
			for _, e := range entries {
				if e.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(e.Name(), ".desktop") {
					continue
				}
				if strings.Contains(strings.ToLower(e.Name()), "arch-update") {
					names = append(names, e.Name())
				}
			}
			sort.Strings(names)
			for _, n := range names {
				autostart = append(autostart, n)
			}
		}
	}
	timers := map[string]any{"available": false, "arch_update_detected": nil}
	if _, err := look("systemctl"); err == nil {
		out, err := run("systemctl", "--user", "list-timers", "--all", "--no-pager", "--no-legend")
		if err == nil {
			timers["available"] = true
			timers["arch_update_detected"] = strings.Contains(strings.ToLower(out), "arch-update")
		} else {
			timers["reason"] = "systemctl --user não acessível nesta sessão"
		}
	}
	// nil means the check could not be performed; an empty slice means the
	// check succeeded and found no pending files. Keep these states distinct.
	var pending any
	if _, err := look("pacdiff"); err == nil {
		if out, err := run("pacdiff", "--output"); err == nil {
			items := []any{}
			for _, line := range strings.Split(out, "\n") {
				if strings.TrimSpace(line) != "" {
					items = append(items, strings.TrimSpace(line))
				}
			}
			pending = items
		}
	}
	return map[string]any{
		"config_review": map[string]any{
			"pending": pending,
			"note":    "Lista somente leitura. Use Arch-Update para revisar.",
		},
		"tools":                         tools,
		"arch_update_autostart_entries": autostart,
		"user_timers":                   timers,
		"note":                          "Detecção local parcial; iniciar bandeja e atualizar exigem teste em sessão gráfica.",
	}
}

func maintenanceJSON() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	run := func(name string, args ...string) (string, error) {
		out, err := exec.Command(name, args...).CombinedOutput()
		return string(out), err
	}
	raw, err := json.Marshal(buildMaintenanceReport(home, exec.LookPath, run))
	if err != nil {
		return `{"note":"Não foi possível gerar o relatório de manutenção."}`
	}
	return string(raw)
}

// combineMaintenanceSnapshot keeps the maintenance report aligned with the
// legacy CLI contract while collecting both sections through read-only Go
// probes. Invalid optional snapshot data never discards the maintenance data.
func combineMaintenanceSnapshot(maintenanceRaw, snapshotRaw string) string {
	var report map[string]any
	if err := json.Unmarshal([]byte(maintenanceRaw), &report); err != nil || report == nil {
		return maintenanceRaw
	}
	var snapshots map[string]any
	if err := json.Unmarshal([]byte(snapshotRaw), &snapshots); err == nil && snapshots != nil {
		report["snapshots"] = snapshots
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return maintenanceRaw
	}
	return string(raw)
}

func maintenanceReportJSON() string {
	return combineMaintenanceSnapshot(maintenanceJSON(), snapshotStatusJSON())
}
