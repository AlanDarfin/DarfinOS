package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

var styleRunRE = regexp.MustCompile(`^[a-z0-9-]+-[A-Za-z0-9_]{8}$`)

// styleUndoAllowlist mirrors the Python manifest allowlist. Only files the
// project actually manages can appear in the selective undo catalog.
func styleUndoAllowlist(profile string) []string {
	switch profile {
	case "i3-compacto":
		return []string{".config/i3/config"}
	case "workstation-1995":
		return []string{"GNUstep/Library/WindowMaker/Styles/DarfinOS-1995.style"}
	case "terminal":
		return []string{".config/fish/conf.d/90-darfinos.fish", ".config/starship.toml"}
	default:
		return nil
	}
}

type styleRun struct {
	ID      string
	Profile string
	Files   []string
	Raw     []byte
}

// readStyleRuns inspects private style-apply manifests without executing any
// restoration. A corrupted or foreign record is ignored, never trusted.
func readStyleRuns(home string, read func(string) ([]byte, error), list func(string) ([]string, error)) []styleRun {
	root := filepath.Join(home, ".local/state/darfinos-customization")
	names, err := list(root)
	if err != nil {
		return nil
	}
	sort.Strings(names)
	runs := []styleRun{}
	for _, name := range names {
		if !styleRunRE.MatchString(name) {
			continue
		}
		raw, err := read(filepath.Join(root, name, "manifest.json"))
		if err != nil || len(raw) > 2*1024*1024 {
			continue
		}
		var payload struct {
			Profile string         `json:"profile"`
			Files   map[string]any `json:"files"`
		}
		if json.Unmarshal(raw, &payload) != nil || payload.Files == nil {
			continue
		}
		allowed := styleUndoAllowlist(payload.Profile)
		selected := []string{}
		for _, path := range allowed {
			if _, ok := payload.Files[path]; ok {
				selected = append(selected, path)
			}
		}
		if len(selected) > 0 {
			runs = append(runs, styleRun{ID: name, Profile: payload.Profile, Files: selected, Raw: raw})
		}
	}
	return runs
}

// buildLegacyStyleUndoCatalog lists locally recorded style applies without
// calling the Python bridge. It is read-only; applying a legacy row still goes
// through the existing reviewed user-apply path.
func buildLegacyStyleUndoCatalog(home string, p suite.Platform,
	read func(string) ([]byte, error), list func(string) ([]string, error)) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID,
		Note: "Histórico legado de aparência lido dos manifests privados; a aplicação exige revisão separada."}
	if !p.OfficialArchHost() {
		return c
	}
	root := filepath.Join(home, ".local/state/darfinos-customization")
	names, err := list(root)
	if err != nil {
		return c
	}
	sort.Strings(names)
	for _, name := range names {
		if !styleRunRE.MatchString(name) {
			continue
		}
		raw, err := read(filepath.Join(root, name, "manifest.json"))
		if err != nil || len(raw) > 2*1024*1024 {
			continue
		}
		var payload struct {
			Profile string         `json:"profile"`
			Files   map[string]any `json:"files"`
		}
		if json.Unmarshal(raw, &payload) != nil || payload.Profile == "" || len(payload.Files) == 0 {
			continue
		}
		managed := 0
		for _, path := range styleUndoAllowlist(payload.Profile) {
			if _, ok := payload.Files[path]; ok {
				managed++
			}
		}
		if managed == 0 {
			continue
		}
		c.Steps = append(c.Steps, moduleStep{
			ID: "legacy:" + name, Title: "Legado · " + payload.Profile,
			Description: name + " · " + fmt.Sprintf("%d arquivo(s) gerenciado(s)", managed),
			Group:       "Histórico legado", Status: "unknown",
		})
	}
	return c
}

func hostStyleRunList(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

// buildStyleFileUndoCatalog is a pure, read-only preview of locally recorded
// style file changes. It never restores anything.
func buildStyleFileUndoCatalog(home string, p suite.Platform, read func(string) ([]byte, error), list func(string) ([]string, error)) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID,
		Note: "Somente arquivos independentes gerenciados pela Suite; a restauração exige revisão e confirmação separadas."}
	if !p.OfficialArchHost() {
		return c
	}
	for _, run := range readStyleRuns(home, read, list) {
		for i, path := range run.Files {
			c.Steps = append(c.Steps, moduleStep{
				ID: fmt.Sprintf("%s:%d", run.ID, i), Title: path,
				Description: run.ID + " · revisa diff local antes de restaurar",
				Group:       "Restauração seletiva", Status: "unknown",
			})
		}
	}
	return c
}

// buildStyleFileUndoPlan describes one selected file. Denied stays set until
// a Go apply path can validate the current hash, show a diff, and recover writes.
func buildStyleFileUndoPlan(home string, p suite.Platform, ids []string,
	read func(string) ([]byte, error), list func(string) ([]string, error)) (modulePlan, error) {
	if p.Guest || p.ID != "arch" {
		return modulePlan{}, fmt.Errorf("restauração seletiva indisponível neste host")
	}
	if len(ids) != 1 {
		return modulePlan{}, fmt.Errorf("selecione um arquivo")
	}
	parts := strings.Split(ids[0], ":")
	if len(parts) != 2 || !styleRunRE.MatchString(parts[0]) {
		return modulePlan{}, fmt.Errorf("registro de arquivo inválido")
	}
	parsed, err := strconv.Atoi(parts[1])
	index := parsed
	if err != nil || parsed < 0 || strconv.Itoa(parsed) != parts[1] {
		return modulePlan{}, fmt.Errorf("índice inválido")
	}
	target := ""
	for _, run := range readStyleRuns(home, read, list) {
		if run.ID == parts[0] && index < len(run.Files) {
			target = run.Files[index]
			break
		}
	}
	if target == "" {
		return modulePlan{}, fmt.Errorf("arquivo não pertence ao registro")
	}
	sum := sha256.Sum256([]byte(ids[0] + "|" + target))
	return modulePlan{
		Schema: 1, Distribution: p.ID, Token: hex.EncodeToString(sum[:]),
		Requested: ids, Steps: []string{target}, Commands: []string{},
		Warnings: map[string]string{target: "Prévia de restauração seletiva; nenhum arquivo foi alterado."},
		Denied:   "Restauração exige revisão do diff e confirmação no caminho de aplicação existente.",
		Note:     "Restaura somente o arquivo selecionado do registro local; não restaura um snapshot do sistema.",
	}, nil
}
