package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"errors"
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
	if !p.OfficialArchHost() {
		return "Labs estáveis disponíveis somente no Arch Linux upstream; outras distribuições permanecem em trilhas beta separadas."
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

func labsCommand(root string, args []string, p suite.Platform, load func(string) ([]labsEntry, error)) (any, error) {
	if len(args) == 0 {
		return nil, errors.New("uso: darfinos labs list | plan LAB...")
	}
	entries, err := load(root)
	if err != nil {
		return nil, fmt.Errorf("catálogo Labs: %w", err)
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return nil, errors.New("uso: darfinos labs list")
		}
		return buildLabsCatalog(entries, p), nil
	case "plan":
		if len(args) < 2 {
			return nil, errors.New("uso: darfinos labs plan LAB...")
		}
		return buildLabsPlan(entries, args[1:], p)
	default:
		return nil, errors.New("uso: darfinos labs list | plan LAB...")
	}
}

func labsCLI(root string, args []string) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		fmt.Println("darfinos labs list | darfinos labs plan LAB...\n\nCatálogo e planos Go somente leitura. Execução de Labs continua no fluxo legado revisado.")
		return 0
	}
	value, err := labsCommand(root, args, suite.Detect(context.Background()), hostLabs)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
