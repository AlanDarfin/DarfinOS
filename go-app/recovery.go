package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
)

// buildRecoveryPlan is the Go-native, read-only replacement for the Python
// bridge's recovery-plan verb. It uses the same private run journal already
// consumed by runMonitor and never re-executes steps itself.
func buildRecoveryPlan(dir, name, script string) ([]string, string, error) {
	record, err := readRun(dir, name)
	if err != nil {
		return nil, "", err
	}
	if record.ScriptSHA256 != "" {
		raw, err := os.ReadFile(script)
		if err != nil {
			return nil, "", fmt.Errorf("script indisponível: %w", err)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != record.ScriptSHA256 {
			return nil, "", fmt.Errorf("o Bash mudou desde a execução; retomada bloqueada")
		}
	}
	if len(record.Selected) == 0 {
		return nil, "", fmt.Errorf("registro sem etapas selecionadas")
	}
	retry := []string{}
	uncertain := []string{}
	for _, step := range record.Selected {
		status := record.Statuses[step]
		if status == "DONE" || status == "ALREADY" {
			continue
		}
		retry = append(retry, step)
		if status == "RUN" || status == "PEND" || status == "" {
			uncertain = append(uncertain, step)
		}
	}
	if len(retry) == 0 {
		return nil, "", fmt.Errorf("todas as etapas registradas já foram concluídas")
	}
	sort.Strings(retry)
	sort.Strings(uncertain)
	warning := "Etapas falhas/ignoradas selecionadas para nova tentativa."
	if len(uncertain) > 0 {
		warning = "ATENÇÃO: etapas RUN/PEND podem ter sido aplicadas parcialmente: " + strings.Join(uncertain, ", ")
	}
	warning += " Dependências e compatibilidade são revalidadas pelo instalador antes da execução."
	return retry, warning, nil
}
