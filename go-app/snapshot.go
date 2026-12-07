package main

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

// buildSnapshotStatus is the read-only Go equivalent of snapshot_status().
// Presence of a tool never proves a usable snapshot or HOME coverage.
func buildSnapshotStatus(p suite.Platform, look func(string) (string, error), run readOnlyRunner) map[string]any {
	if p.Guest || (p.ID != "arch" && p.ID != "cachyos" && p.ID != "omarchy" && p.ID != "artix") {
		return map[string]any{"scope": "Host não suportado; nenhuma sondagem de snapshot executada."}
	}
	fs := ""
	if _, err := look("findmnt"); err == nil {
		if out, err := run("findmnt", "-n", "-o", "FSTYPE", "--target", "/"); err == nil {
			fs = strings.TrimSpace(firstLine(out))
		}
	}
	tools := map[string]any{}
	for _, name := range []string{"snapper", "timeshift", "omarchy-snapshot", "lvs"} {
		_, err := look(name)
		tools[name] = err == nil
	}
	native := ""
	if p.ID == "omarchy" && tools["omarchy-snapshot"] == true {
		native = "Omarchy (ferramenta detectada; use o fluxo nativo)"
	}
	rootConfig := false
	if fs == "btrfs" && tools["snapper"] == true {
		if out, err := run("snapper", "--csvout", "--no-headers", "list-configs", "--columns", "config,subvolume"); err == nil {
			for _, row := range strings.Split(out, "\n") {
				fields := strings.Split(strings.TrimSpace(row), ",")
				if len(fields) == 2 && strings.TrimSpace(fields[1]) == "/" {
					rootConfig = true
					break
				}
			}
		}
	}
	return map[string]any{
		"root_filesystem":              fs,
		"detected_tools":               tools,
		"native_provider":              native,
		"snapper_root_config_detected": rootConfig,
		"scope":                        "Detecção apenas: ferramenta presente não comprova snapshot utilizável ou cobertura do HOME.",
		"automatic_snapshot":           false,
	}
}

func firstLine(raw string) string {
	return strings.TrimSpace(strings.Split(raw, "\n")[0])
}

func snapshotStatusJSON() string {
	run := func(name string, args ...string) (string, error) {
		out, err := exec.Command(name, args...).CombinedOutput()
		return string(out), err
	}
	raw, err := json.Marshal(buildSnapshotStatus(suite.Detect(context.Background()), exec.LookPath, run))
	if err != nil {
		return `{"scope":"Não foi possível gerar a prévia de snapshot."}`
	}
	return string(raw)
}
