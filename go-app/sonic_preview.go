package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

const sonicAccent = "#ffcb2e"

// buildSonicPreviewPlan renders the SonicDE/Kvantum profile with the pure Go
// renderer and shows the result as a read-only plan. It never writes files.
func buildSonicPreviewPlan(home, base string, ids []string, read func(string) ([]byte, error)) (modulePlan, error) {
	if len(ids) != 1 || ids[0] != "sonicde-kvantum" {
		return modulePlan{}, fmt.Errorf("selecione SonicDE · Kvantum")
	}
	baseConfig, err := read(filepath.Join(base, "KvDark.kvconfig"))
	if err != nil {
		return modulePlan{}, fmt.Errorf("tema KvDark ausente: %v", err)
	}
	baseSVG, err := read(filepath.Join(base, "KvDark.svg"))
	if err != nil {
		return modulePlan{}, fmt.Errorf("SVG KvDark ausente: %v", err)
	}
	kde, _ := read(filepath.Join(home, suite.SonicKDEGlobals))
	selector, _ := read(filepath.Join(home, suite.SonicKvantumSelector))
	files, err := suite.RenderSonicKvantum(sonicAccent, kde, selector, baseConfig, baseSVG)
	if err != nil {
		return modulePlan{}, err
	}
	names := []string{suite.SonicKDEGlobals, suite.SonicKvantumSelector,
		suite.SonicKvantumConfig, suite.SonicKvantumSVG}
	lines := []string{}
	for _, name := range names {
		old, _ := read(filepath.Join(home, name))
		if string(old) == string(files[name]) {
			lines = append(lines, name+": inalterado")
			continue
		}
		lines = append(lines, name+": "+fmt.Sprintf("%d bytes → %d bytes", len(old), len(files[name])))
	}
	sum := sha256.Sum256([]byte(sonicAccent + "|" + strings.Join(names, "|")))
	return modulePlan{
		Schema: 1, Distribution: "arch", Token: hex.EncodeToString(sum[:]),
		Requested: ids, Steps: ids, Commands: []string{},
		Warnings: map[string]string{"sonicde-kvantum": strings.Join(lines, "\n")},
		Denied:   "Prévia somente leitura: aplicação transacional do SonicDE/Kvantum ainda não homologada.",
		Note:     "Renderizador Go puro; nenhum arquivo de HOME foi escrito e nenhum serviço foi recarregado.",
	}, nil
}
