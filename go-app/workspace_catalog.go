package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

// buildWorkspaceCatalog lists optional terminal tools from the local Go
// registry. It never installs anything and never starts a tool.
func buildWorkspaceCatalog(p suite.Platform, look func(string) (string, error)) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID,
		Note: "Ferramentas opcionais do Workspace; disponibilidade local, nenhuma instalação e nenhum AUR."}
	names := []string{}
	for name := range workspaceTools {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, id := range names {
		tool := workspaceTools[id]
		status := "available"
		blocked := ""
		warning := "Abertura explícita no Workspace; nenhuma alteração de configuração."
		if p.Guest || p.Mobile {
			blocked = "Ferramentas locais indisponíveis em guest/mobile."
		} else if _, err := look(tool.name); err != nil {
			status = "missing"
			blocked = "Ferramenta não encontrada no PATH."
		}
		if id == "browsh" {
			warning += " Browsh requer Firefox."
		}
		kind := "ferramenta"
		if tool.file {
			kind = "visualizador de arquivo"
		} else if tool.url {
			kind = "navegador de terminal"
		}
		c.Steps = append(c.Steps, moduleStep{ID: id, Title: tool.name,
			Description: fmt.Sprintf("%s · argumentos fixos e validados", kind),
			Group:       "Workspace", Status: status, Blocked: blocked, Warning: warning})
	}
	return c
}

// buildWorkspacePlan is read-only: it describes which tool would be opened and
// the fixed argv contract, but does not authorize execution from the catalog.
func buildWorkspacePlan(ids []string, p suite.Platform, look func(string) (string, error)) (modulePlan, error) {
	if len(ids) != 1 {
		return modulePlan{}, fmt.Errorf("selecione uma ferramenta")
	}
	tool, ok := workspaceTools[ids[0]]
	if !ok {
		return modulePlan{}, fmt.Errorf("ferramenta desconhecida")
	}
	if _, err := look(tool.name); err != nil {
		return modulePlan{}, fmt.Errorf("ferramenta não encontrada: %s", tool.name)
	}
	args := []string{tool.name}
	if tool.file {
		args = append(args, "ARQUIVO")
	}
	if tool.url {
		args = append(args, "URL-HTTP(S)")
	}
	sum := sha256.Sum256([]byte(strings.Join(args, " ")))
	return modulePlan{Schema: 1, Distribution: p.ID, Token: hex.EncodeToString(sum[:]),
		Requested: ids, Steps: ids, Commands: []string{strings.Join(args, " ")},
		Warnings: map[string]string{ids[0]: "Somente leitura: use a tecla X no Workspace para abrir a ferramenta explicitamente."},
		Denied:   "Nenhuma ferramenta é executada a partir desta prévia.",
		Note:     "Catálogo local; sem instalação, sem AUR e sem download."}, nil
}
