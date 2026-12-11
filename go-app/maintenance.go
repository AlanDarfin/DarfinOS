package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

const maintenanceCommandTimeout = 8 * time.Second
const maintenanceOutputLimit = 64 * 1024

// cappedBuffer prevents a broken or noisy optional system tool from consuming
// unbounded memory. It keeps the process contract intact while discarding tail
// output once the diagnostic limit is reached.
type cappedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := b.limit - b.buffer.Len()
	if remaining > 0 {
		if remaining > n {
			remaining = n
		}
		_, _ = b.buffer.Write(p[:remaining])
	}
	return n, nil
}

func (b *cappedBuffer) String() string { return b.buffer.String() }

// runMaintenanceProbe accepts only the fixed read-only probes used by the
// maintenance and snapshot inventories. No shell, sudo, or caller-provided
// executable is permitted.
func runMaintenanceProbe(name string, args ...string) (string, error) {
	allowed := map[string]map[string]bool{
		"systemctl": {"--user list-timers --all --no-pager --no-legend": true},
		"pacdiff":   {"--output": true},
		"findmnt":   {"-n -o FSTYPE --target /": true},
		"snapper":   {"--csvout --no-headers list-configs --columns config,subvolume": true},
	}
	if !allowed[name][strings.Join(args, " ")] {
		return "", errors.New("sondagem não permitida")
	}
	ctx, cancel := context.WithTimeout(context.Background(), maintenanceCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var output cappedBuffer
	output.limit = maintenanceOutputLimit
	cmd.Stdout, cmd.Stderr = &output, &output
	err := cmd.Run()
	if ctx.Err() != nil {
		return output.String(), ctx.Err()
	}
	return output.String(), err
}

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

func maintenanceReportForPlatform(home string, p suite.Platform, look func(string) (string, error), run readOnlyRunner) map[string]any {
	if !p.OfficialArchHost() {
		return map[string]any{
			"scope": "Manutenção estável restrita ao Arch Linux upstream em host local. Nenhuma ferramenta ou serviço foi sondado.",
			"blocked": true,
			"distribution": p.ID,
		}
	}
	report := buildMaintenanceReport(home, look, run)
	report["distribution"] = p.ID
	return report
}

func maintenanceJSON() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	raw, err := json.Marshal(maintenanceReportForPlatform(home, suite.Detect(context.Background()), exec.LookPath, runMaintenanceProbe))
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
	platform := suite.Detect(context.Background())
	maintenance := maintenanceJSON()
	if !platform.OfficialArchHost() {
		return maintenance
	}
	return combineMaintenanceSnapshot(maintenance, snapshotStatusJSON())
}


func buildMaintenanceReview(reportRaw string) map[string]any {
	var report map[string]any
	if err := json.Unmarshal([]byte(reportRaw), &report); err != nil || report == nil {
		return map[string]any{
			"schema": 1, "executable": false,
			"denied": "Relatório de manutenção inválido; nenhuma ação pode ser planejada.",
		}
	}
	if report["blocked"] == true {
		return map[string]any{
			"schema": 1, "distribution": report["distribution"],
			"executable": false, "denied": report["scope"],
			"checks": map[string]any{},
		}
	}
	tools := report["tools"]
	config := report["config_review"]
	timers := report["user_timers"]
	snapshots := object(report["snapshots"])
	return map[string]any{
		"schema": 1, "distribution": report["distribution"],
		"executable": false,
		"checks": map[string]any{
			"topgrade_available": object(tools)["topgrade"],
			"arch_update_available": object(tools)["arch-update"],
			"arch_update_tray_available": object(tools)["arch-update-tray"],
			"pending_config_review": object(config)["pending"],
			"arch_update_user_timer": object(timers)["arch_update_detected"],
			"root_filesystem": snapshots["root_filesystem"],
			"snapper_root_config_detected": snapshots["snapper_root_config_detected"],
			"automatic_snapshot": snapshots["automatic_snapshot"],
		},
		"review_order": []string{
			"Revisar arquivos pacnew/pacsave no fluxo Arch-Update, se a detecção estiver disponível.",
			"Confirmar manualmente os repositórios e ferramentas de atualização configurados.",
			"Verificar o provedor e a cobertura real dos snapshots; presença de Snapper não comprova backup do HOME.",
			"Executar o atualizador escolhido fora deste plano, após revisar as alterações.",
		},
		"denied": "Plano somente leitura. Topgrade, Arch-Update, pacdiff e operações de pacotes não são executados pelo comando.",
	}
}

func maintenanceCLI(args []string) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		fmt.Println("darfinos maintenance [report|list|plan]\n\nreport/list: inventário somente leitura. plan: ordem de revisão não executável.")
		return 0
	}
	if len(args) > 1 {
		fmt.Fprintln(os.Stderr, "uso: darfinos maintenance [report|list|plan]")
		return 2
	}
	switch {
	case len(args) == 0:
		fmt.Println(maintenanceReportJSON())
		return 0
	case args[0] == "report", args[0] == "list":
		fmt.Println(maintenanceReportJSON())
		return 0
	case args[0] == "plan":
		fmt.Println(suiteReportJSON(buildMaintenanceReview(maintenanceReportJSON())))
		return 0
	default:
		fmt.Fprintln(os.Stderr, "uso: darfinos maintenance [report|list|plan]")
		return 2
	}
}
