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
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

var (
	labsBlockRE = regexp.MustCompile(`(?ms)(?:declare -A )?([A-Z_]+)=\(\s*\n(.*?)^\s*\)`)
	labsPairRE  = regexp.MustCompile(`(?m)^\s*\[([\w-]+)\]\s*=\s*["']([^"']*)["']`)
)

type labsEntry struct {
	ID, Step, URL, Info, Risk, Mode string
}

// parseLabs reads the declarative Labs catalog from the Bash source without
// executing it. The Bash file remains the single source of truth.
func parseLabs(source string) ([]labsEntry, error) {
	blocks := map[string]map[string]string{}
	for _, m := range labsBlockRE.FindAllStringSubmatch(source, -1) {
		values := map[string]string{}
		for _, pair := range labsPairRE.FindAllStringSubmatch(m[2], -1) {
			values[pair[1]] = pair[2]
		}
		blocks[m[1]] = values
	}
	names := []string{}
	if list := blocks["LABS"]; len(list) > 0 {
		for name := range list {
			names = append(names, name)
		}
	} else {
		// The LABS array is a plain list, not associative.
		if m := regexp.MustCompile(`(?ms)^LABS=\(\s*\n(.*?)^\s*\)`).FindStringSubmatch(source); m != nil {
			for _, line := range strings.Split(m[1], "\n") {
				for _, token := range strings.Fields(strings.SplitN(line, "#", 2)[0]) {
					names = append(names, token)
				}
			}
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("catálogo Labs ausente")
	}
	sort.Strings(names)
	out := []labsEntry{}
	for _, name := range names {
		url := blocks["LABS_URL"][name]
		if !strings.HasPrefix(url, "https://") {
			return nil, fmt.Errorf("Lab %s sem URL HTTPS", name)
		}
		out = append(out, labsEntry{ID: name, Step: blocks["LABS_STEP"][name],
			URL: url, Info: blocks["LABS_INFO"][name], Risk: blocks["LABS_RISK"][name],
			Mode: blocks["LABS_MODE"][name]})
	}
	return out, nil
}

func labsBlocked(e labsEntry, p suite.Platform) string {
	if e.Step == "" {
		return "Guia de referência; não possui instalador."
	}
	if p.Guest || p.ID == "termux" {
		return "Termux/PRoot: Labs gráficos e AUR não homologados."
	}
	if p.ID != "arch" && p.ID != "cachyos" && p.ID != "omarchy" && p.ID != "artix" {
		return "Distribuição não homologada para Labs."
	}
	return ""
}

// buildLabsCatalog is read-only: every row either is a guide or an installer
// whose execution remains gated by the Bash Labs confirmation protocol.
func buildLabsCatalog(entries []labsEntry, p suite.Platform) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID,
		Note: "Labs: consulte risco e upstream. Planos são somente leitura."}
	for _, e := range entries {
		blocked := labsBlocked(e, p)
		desc := strings.TrimSpace(e.Info + "\n" + e.URL)
		c.Steps = append(c.Steps, moduleStep{ID: e.ID, Title: e.ID, Description: desc,
			Group: e.Mode, Warning: e.Risk, Blocked: blocked, Status: emptyStringWhen("blocked", blocked != "")})
	}
	return c
}

func buildLabsPlan(entries []labsEntry, ids []string, p suite.Platform) (modulePlan, error) {
	if len(ids) == 0 || len(ids) != len(uniqueStrings(ids)) {
		return modulePlan{}, fmt.Errorf("seleção vazia ou duplicada")
	}
	byID := map[string]labsEntry{}
	for _, e := range entries {
		byID[e.ID] = e
	}
	steps := []string{}
	warnings := map[string]string{}
	for _, id := range ids {
		e, ok := byID[id]
		if !ok {
			return modulePlan{}, fmt.Errorf("Lab desconhecido: %s", id)
		}
		if blocked := labsBlocked(e, p); blocked != "" {
			return modulePlan{}, fmt.Errorf("%s", blocked)
		}
		steps = append(steps, e.Step)
		warnings[e.Step] = e.Risk + " · " + e.URL
	}
	sort.Strings(steps)
	raw, err := json.Marshal([]any{p.ID, steps})
	if err != nil {
		return modulePlan{}, err
	}
	sum := sha256.Sum256(raw)
	return modulePlan{Schema: 1, Distribution: p.ID, Token: hex.EncodeToString(sum[:]),
		Requested: ids, Steps: steps, Warnings: warnings,
		Denied: "Labs exige confirmação individual; nenhuma instalação é autorizada por esta prévia.",
		Note:   "Plano somente leitura; risco e link original são exibidos antes de qualquer decisão."}, nil
}

func hostLabs(root string) ([]labsEntry, error) {
	path := filepath.Join(root, "DarfinOSInstallScript.sh")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseLabs(string(raw))
}
