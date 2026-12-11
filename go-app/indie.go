package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

var indieToken = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+@-]{0,99}$`)

type indieTool struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Group       string   `json:"group"`
	Mode        string   `json:"mode"`
	Arch        []string `json:"arch"`
	AUR         []string `json:"aur"`
	Upstream    string   `json:"upstream"`
	Distros     []string `json:"distros"`
	Requires    []string `json:"requires"`
	Note        string   `json:"note"`
}

type indieCatalogData struct {
	Schema int         `json:"schema"`
	Groups []string    `json:"groups"`
	Tools  []indieTool `json:"tools"`
}

// readIndieCatalog validates the local manifest without executing Python.
func readIndieCatalog(root string) (indieCatalogData, error) {
	var data indieCatalogData
	raw, err := os.ReadFile(filepath.Join(root, "indie-catalog.json"))
	if err != nil {
		return data, err
	}
	if len(raw) > 2*1024*1024 || json.Unmarshal(raw, &data) != nil || data.Schema != 1 || len(data.Tools) == 0 {
		return data, fmt.Errorf("manifesto Indie inválido")
	}
	groups := map[string]bool{}
	for _, g := range data.Groups {
		groups[g] = true
	}
	seen := map[string]bool{}
	for _, item := range data.Tools {
		if !indieToken.MatchString(item.ID) || seen[item.ID] || !groups[item.Group] {
			return indieCatalogData{}, fmt.Errorf("entrada Indie inválida: %s", item.ID)
		}
		if item.Mode != "package" && item.Mode != "guide" && item.Mode != "builtin" {
			return indieCatalogData{}, fmt.Errorf("modo Indie inválido: %s", item.Mode)
		}
		for _, list := range [][]string{item.Arch, item.AUR, item.Distros, item.Requires} {
			for _, token := range list {
				if !indieToken.MatchString(token) {
					return indieCatalogData{}, fmt.Errorf("identificador inválido: %s", token)
				}
			}
		}
		seen[item.ID] = true
	}
	return data, nil
}

// buildIndieCatalog exposes only the Arch subset as a read-only catalog.
func buildIndieCatalog(data indieCatalogData, p suite.Platform, installed map[string]bool) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID,
		Note: "Indie local: catálogo validado, sem instalação automática; AUR e guias ficam fora do executor."}
	for _, item := range data.Tools {
		arch := false
		for _, d := range item.Distros {
			if d == "arch" {
				arch = true
			}
		}
		if !arch || (p.Guest && item.Mode != "guide") {
			continue
		}
		desc := item.Description
		if item.Upstream != "" {
			desc += "\n" + item.Upstream
		}
		if item.Note != "" {
			desc += "\n" + item.Note
		}
		status := "unknown"
		if len(item.Arch) > 0 {
			status = "not_detected"
			for _, pkg := range item.Arch {
				if installed[pkg] {
					status = "installed"
					break
				}
			}
		}
		if item.Mode == "guide" {
			status = "blocked"
		}
		if p.Guest && item.Mode != "guide" {
			status = "blocked"
		}
		warning := ""
		if len(item.AUR) > 0 {
			warning = "AUR: revisar PKGBUILD e instalar manualmente; este catálogo não executa AUR."
		}
		c.Steps = append(c.Steps, moduleStep{ID: item.ID, Title: item.Title,
			Description: desc, Group: item.Group, Status: status,
			Warning: warning, Blocked: blockedReason(item.Mode, p.Guest),
			Dependencies: append([]string(nil), item.Requires...)})
	}
	return c
}

func buildIndiePlan(data indieCatalogData, ids []string) (modulePlan, error) {
	if len(ids) == 0 || len(ids) != len(uniqueStrings(ids)) {
		return modulePlan{}, fmt.Errorf("seleção vazia ou duplicada")
	}
	byID := map[string]indieTool{}
	for _, item := range data.Tools {
		byID[item.ID] = item
	}
	steps := []string{}
	warnings := map[string]string{}
	for _, id := range ids {
		item, ok := byID[id]
		if !ok {
			return modulePlan{}, fmt.Errorf("ferramenta Indie desconhecida: %s", id)
		}
		if item.Mode == "guide" {
			return modulePlan{}, fmt.Errorf("guia não possui instalador: %s", id)
		}
		steps = append(steps, id)
		warnings[id] = strings.Join(append(append([]string(nil), item.Arch...), item.AUR...), ", ")
	}
	sum := sha256.Sum256([]byte(strings.Join(steps, "|")))
	return modulePlan{Schema: 1, Token: hex.EncodeToString(sum[:]),
		Requested: ids, Steps: steps, Warnings: warnings,
		Denied: "Catálogo Indie somente leitura; instalação de pacotes/AUR não é autorizada.",
		Note:   "Planos declarativos validados contra o manifesto local; nenhum pacote é baixado."}, nil
}

func blockedReason(mode string, guest bool) string {
	if mode == "guide" {
		return "Guia de referência; não possui instalador."
	}
	if guest {
		return "Ferramentas locais indisponíveis em guest."
	}
	return ""
}

func hostIndieCatalog(root string) (indieCatalogData, error) { return readIndieCatalog(root) }

func hostInstalledNames() map[string]bool {
	out := map[string]bool{}
	raw, err := hostReportRunner("pacman", "-Qq")
	if err != nil {
		return out
	}
	for _, name := range strings.Split(raw, "\n") {
		if v := strings.TrimSpace(name); v != "" {
			out[v] = true
		}
	}
	return out
}
