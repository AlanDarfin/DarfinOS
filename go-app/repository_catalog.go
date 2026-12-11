package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)

// buildRepositoryCatalog maps the Go package inventory into the module catalog
// shape. It is read-only and bounded like the Python-backed view.
func buildRepositoryCatalog(catalog packages.Catalog, search string) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: catalog.Distribution,
		Note: fmt.Sprintf("%d resultados · até 160 por busca; / e Enter consultam o índice local.", catalog.Total)}
	q := strings.ToLower(strings.TrimSpace(search))
	rows := catalog.Entries
	if len(rows) > 160 {
		rows = rows[:160]
	}
	for _, entry := range rows {
		group := "Índice local"
		if i := strings.Index(entry.ID, "/"); i > 0 {
			group = entry.ID[:i]
		}
		status := "not_detected"
		if entry.InstalledVersion != "" {
			status = "installed"
		}
		c.Steps = append(c.Steps, moduleStep{ID: entry.ID, Title: entry.Name,
			Description: "Candidato nativo: " + entry.ID, Group: group, Status: status,
			Packages: []string{entry.ID}})
	}
	if q != "" && len(rows) == 0 {
		c.Note = "Nenhum candidato para esta busca."
	}
	return c
}

func buildRepositoryPlan(catalog packages.Catalog, ids []string) (modulePlan, error) {
	if len(ids) == 0 || len(ids) > 160 || len(ids) != len(uniqueStrings(ids)) {
		return modulePlan{}, fmt.Errorf("seleção inválida")
	}
	byID := map[string]packages.Entry{}
	for _, entry := range catalog.Entries {
		byID[entry.ID] = entry
	}
	steps := []string{}
	pkgs := map[string][]string{}
	for _, id := range ids {
		entry, ok := byID[id]
		if !ok {
			return modulePlan{}, fmt.Errorf("pacote indisponível: %s", id)
		}
		steps = append(steps, id)
		pkgs[id] = []string{entry.ID}
	}
	sum := sha256.Sum256([]byte(strings.Join(steps, "|") + "|" + catalog.Snapshot))
	return modulePlan{Schema: 1, Distribution: catalog.Distribution,
		Token: hex.EncodeToString(sum[:]), Requested: ids, Steps: steps, Packages: pkgs,
		Warnings: map[string]string{}, Note: "Plano somente leitura; nenhuma transação pacman foi preparada.",
		Denied: "Consulta de repositório não autoriza instalação."}, nil
}
