package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

type suiteProfileEntry struct {
	ID, Title, Packages, Detail string
}

var suiteProfileRE = regexp.MustCompile(`(?m)^\s*"([a-z0-9_-]+)"\s*:\s*\(\s*"([^"]*)"\s*,\s*"([^"]*)"\s*,\s*"([^"]*)"\s*\),?\s*$`)

// parseSuiteProfiles reads the declarative desktop/setup tables from the Bash
// backend source without executing Python. The source stays authoritative.
func parseSuiteProfiles(source, table string) ([]suiteProfileEntry, error) {
	start := strings.Index(source, table+"={")
	if start < 0 {
		return nil, fmt.Errorf("tabela %s ausente", table)
	}
	end := strings.Index(source[start:], "\n}")
	if end < 0 {
		return nil, fmt.Errorf("tabela %s sem fechamento", table)
	}
	block := source[start : start+end+2]
	out := []suiteProfileEntry{}
	for _, m := range suiteProfileRE.FindAllStringSubmatch(block, -1) {
		out = append(out, suiteProfileEntry{ID: m[1], Title: m[2], Packages: m[3], Detail: m[4]})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tabela %s vazia", table)
	}
	return out, nil
}

func hostSuiteProfiles(root, table string) ([]suiteProfileEntry, error) {
	raw, err := os.ReadFile(filepath.Join(root, "darfinos_suite.py"))
	if err != nil {
		return nil, err
	}
	name := map[string]string{"desktop": "DESKTOPS", "setup": "PROFILES"}[table]
	if name == "" {
		return nil, fmt.Errorf("tabela desconhecida: %s", table)
	}
	return parseSuiteProfiles(string(raw), name)
}

func profileBlocked(kind string, e suiteProfileEntry, p suite.Platform) string {
	if p.Guest || p.ID != "arch" {
		return "Perfis nativos disponíveis somente em host Arch não isolado."
	}
	if kind == "setup" && strings.HasPrefix(e.ID, "kernel-") && p.Init != "systemd" {
		return "Kernel: apenas Arch com systemd."
	}
	return ""
}

// buildProfileCatalog is read-only: the desktop/setup tables describe package
// candidates, never automatic service or session changes.
func buildProfileCatalog(kind string, entries []suiteProfileEntry, p suite.Platform, installed map[string]bool) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID,
		Note: "Perfis declarativos: nenhum serviço é ativado, login alterado ou sessão substituída automaticamente."}
	for _, e := range entries {
		packages := strings.Fields(e.Packages)
		status := "not_detected"
		present := 0
		for _, pkg := range packages {
			if installed[pkg] {
				present++
			}
		}
		if present == len(packages) {
			status = "installed"
		} else if present > 0 {
			status = "partial"
		}
		blocked := profileBlocked(kind, e, p)
		if blocked != "" {
			status = "blocked"
		}
		c.Steps = append(c.Steps, moduleStep{ID: e.ID, Title: e.Title,
			Description: e.Detail, Group: kind, Status: status,
			Blocked: blocked, Packages: packages})
	}
	return c
}

func buildProfilePlan(kind string, entries []suiteProfileEntry, ids []string, p suite.Platform) (modulePlan, error) {
	if p.Guest || p.ID != "arch" {
		return modulePlan{}, fmt.Errorf("perfil incompatível com o ambiente")
	}
	if len(ids) == 0 || len(ids) != len(uniqueStrings(ids)) {
		return modulePlan{}, fmt.Errorf("seleção vazia ou duplicada")
	}
	byID := map[string]suiteProfileEntry{}
	for _, e := range entries {
		byID[e.ID] = e
	}
	steps := []string{}
	packages := map[string][]string{}
	warnings := map[string]string{}
	for _, id := range ids {
		e, ok := byID[id]
		if !ok {
			return modulePlan{}, fmt.Errorf("perfil desconhecido: %s", id)
		}
		if blocked := profileBlocked(kind, e, p); blocked != "" {
			return modulePlan{}, fmt.Errorf("%s", blocked)
		}
		steps = append(steps, id)
		packages[id] = strings.Fields(e.Packages)
		warnings[id] = e.Detail
	}
	if kind == "setup" && containsString(ids, "audio-pipewire") && containsString(ids, "audio-pulseaudio") {
		return modulePlan{}, fmt.Errorf("escolha somente um sistema de áudio")
	}
	sum := sha256.Sum256([]byte(kind + "|" + strings.Join(steps, "|")))
	return modulePlan{Schema: 1, Distribution: p.ID, Token: hex.EncodeToString(sum[:]),
		Requested: ids, Steps: steps, Packages: packages, Warnings: warnings,
		Denied: "Perfis somente leitura: nenhum pacote é instalado e nenhum serviço é ativado.",
		Note:   "Planos declarativos resolvidos contra as tabelas locais; a instalação permanece no instalador revisado."}, nil
}
