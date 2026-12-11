package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

type styleProfile struct {
	id, title, description string
	dependencies           []string
}

var nativeStyleProfiles = []styleProfile{
	{"terminal", "Terminal", "Fish, Starship e Fastfetch do DarfinOS", nil},
	{"terminal-gruvbox", "Terminal Gruvbox · Starship", "Prompt Gruvbox nativo sem alterar Fish, Bash ou shell padrão", []string{"starship", "python3"}},
	{"i3-compacto", "i3 compacto", "i3 compacto para telas de 720p", []string{"i3", "i3status", "dmenu_run", "i3-sensible-terminal"}},
	{"workstation-1995", "Workstation 1995", "Window Maker grafite e amarelo", []string{"wmaker"}},
	{"sonicde-kvantum", "SonicDE · Kvantum", "Kvantum grafite e amarelo, sem mudar o painel", nil},
	{"i3-notebook", "i3 Notebook · 720p", "Painel, áudio, rede, calendário e tema local", nil},
	{"adwaita-yellow", "Adwaita Yellow", "GTK escuro, fontes e ícones DarfinOS", nil},
	{"gruvbox-dark", "Gruvbox Dark", "GTK, Qt/Kvantum, KDE, i3 Notebook e terminal", nil},
}

func nativeStyleProfile(id string) bool {
	return id == suite.ProfileID || id == suite.StarshipProfileID || id == suite.NotebookProfileID || id == suite.WorkstationProfileID
}

func nativeStyleGoSupported(id string) bool { return nativeStyleProfile(id) }

func buildNativeStylesCatalog(p suite.Platform) moduleCatalog {
	c := moduleCatalog{
		Schema: 1, Distribution: p.ID,
		Note: "Escopo Arch: i3 compacto, i3 Notebook, Terminal Gruvbox · Starship e Workstation 1995 usam renderização e transações Go; SonicDE · Kvantum tem prévia Go. Os demais perfis seguem no backend legado.",
	}
	hostOK := !p.Guest && !p.Mobile && p.ID == "arch"
	for _, item := range nativeStyleProfiles {
		blocked, warning, status := "", "", "available"
		if !hostOK {
			blocked = "Aparência nativa homologada somente em host Arch; guest, mobile e outras distribuições ficam de fora deste escopo."
		} else if item.id == "sonicde-kvantum" {
			status = "preview"
			warning = "Renderizador Go puro: prévia disponível, aplicação transacional ainda não homologada."
		} else if !nativeStyleProfile(item.id) {
			status = "legacy"
			warning = "Este perfil continua no backend Python até a migração do renderizador e do fluxo transacional."
		} else {
			for _, dep := range item.dependencies {
				if !p.Tools[dep] {
					blocked = "Pré-requisito ausente: " + dep
					break
				}
			}
		}
		if blocked != "" {
			status = "blocked"
		}
		c.Steps = append(c.Steps, moduleStep{
			ID: item.id, Title: item.title, Description: item.description,
			Group: "Aparência", Blocked: blocked, Warning: warning, Status: status,
			Dependencies: append([]string(nil), item.dependencies...),
		})
	}
	return c
}

func nativeStylesCatalog(root string) catalogMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	service, err := suite.New(root)
	if err != nil {
		return catalogMsg{err: err}
	}
	catalog := buildNativeStylesCatalog(service.Detect(ctx))
	for i := range catalog.Steps {
		row := &catalog.Steps[i]
		if row.Blocked != "" || !nativeStyleProfile(row.ID) {
			continue
		}
		if _, err := service.Plan(ctx, row.ID); err != nil {
			row.Blocked = err.Error()
			row.Status = "blocked"
		}
	}
	return catalogMsg{catalog: catalog}
}

func nativeStylePlan(root string, ids []string) planMsg {
	if len(ids) == 1 && ids[0] == "sonicde-kvantum" {
		home, err := os.UserHomeDir()
		if err != nil {
			return planMsg{err: err}
		}
		p, err := buildSonicPreviewPlan(home, "/usr/share/Kvantum/KvDark", ids, os.ReadFile)
		return planMsg{p, err}
	}
	service, err := suite.New(root)
	if err != nil {
		return planMsg{err: err}
	}
	return buildNativeStylePlan(service, ids)
}

func buildNativeStylePlan(service suite.Service, ids []string) planMsg {
	if len(ids) != 1 || !nativeStyleProfile(ids[0]) {
		return planMsg{err: fmt.Errorf("selecione exatamente um perfil de aparência nativo")}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	plan, err := service.Plan(ctx, ids[0])
	if err != nil {
		return planMsg{err: err}
	}
	preview := previewLines(string(plan.Content), 48)
	if len(plan.Files) > 0 {
		preview = suite.NotebookPreview(plan.Files)
	}
	summary := fmt.Sprintf(
		"Destino: %s\nRisco: %s\nRecuperação: %s\nAntes: %s\nDepois: %s\n\nPrévia dos arquivos propostos:\n%s",
		plan.Target, plan.Risk, plan.Recovery, plan.Before, plan.After, preview,
	)
	out := modulePlan{
		Schema: 1, Distribution: plan.Platform.ID,
		Requested: []string{plan.Profile}, Steps: []string{plan.Profile},
		Token: plan.Token, NativeSuite: &plan,
		Warnings: map[string]string{plan.Profile: summary},
		Commands: []string{"Executor transacional Go · backup privado · verificação por hash"},
		Note:     "A confirmação aplica somente o arquivo deste perfil. Não instala pacotes, não executa comandos de shell e não recarrega a sessão.",
	}
	if plan.Before == plan.After {
		out.Note += " O arquivo já corresponde ao preset; nenhuma escrita será necessária."
	}
	return planMsg{plan: out}
}

func nativeStyleUndoCatalog(root string) catalogMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	service, err := suite.New(root)
	if err != nil {
		return catalogMsg{err: err}
	}
	legacy := moduleCatalog{Schema: 1, Distribution: service.Detect(ctx).ID}
	home, homeErr := os.UserHomeDir()
	if homeErr == nil {
		p := service.Detect(ctx)
		legacy = buildLegacyStyleUndoCatalog(home, p, os.ReadFile, hostStyleRunList)
	}
	history, err := service.History()
	if err != nil {
		return catalogMsg{err: err}
	}
	for _, record := range history {
		if record.Profile != suite.ProfileID && record.Profile != suite.StarshipProfileID && record.Profile != suite.NotebookProfileID && record.Profile != suite.WorkstationProfileID {
			continue
		}
		if record.Status != "success" && record.Status != "committing" && record.Status != "error" {
			continue
		}
		legacy.Steps = append(legacy.Steps, moduleStep{
			ID: "native:" + record.ID, Title: "Go · " + record.Profile,
			Description: record.Detail + "\n" + record.Target,
			Group:       "Histórico nativo", Status: "available",
			Warning: "Desfazer revisa o hash atual e preserva arquivos alterados depois da aplicação.",
		})
	}
	if legacy.Note == "" {
		legacy.Note = "Histórico legado e transações de aparência nativas."
	} else {
		legacy.Note += "\nTransações de aparência Go aparecem como Histórico nativo."
	}
	return catalogMsg{catalog: legacy}
}

func buildNativeStyleUndoPlan(service suite.Service, recordID string) planMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	plan, err := service.UndoPlan(ctx, recordID)
	if err != nil {
		return planMsg{err: err}
	}
	preview := previewLines(string(plan.Content), 48)
	if len(plan.Files) > 0 {
		preview = suite.NotebookPreview(plan.Files)
	}
	summary := fmt.Sprintf(
		"Destino: %s\nRisco: %s\nRecuperação: %s\nHash atual esperado: %s\nHash restaurado: %s\n\nConteúdo restaurado:\n%s",
		plan.Target, plan.Risk, plan.Recovery, plan.Before, plan.After, preview,
	)
	return planMsg{plan: modulePlan{
		Schema: 1, Distribution: plan.Platform.ID,
		Requested: []string{"native:" + recordID}, Steps: []string{plan.Profile},
		Token: plan.Token, NativeSuite: &plan,
		Warnings: map[string]string{plan.Profile: summary},
		Commands: []string{"Desfazer transação Go · verificação de hash antes da restauração"},
		Note:     "A restauração altera somente o arquivo ainda correspondente ao resultado registrado. Divergências são recusadas.",
	}}
}

func nativeStyleUndoPlan(root, selection string) planMsg {
	if !strings.HasPrefix(selection, "native:") {
		return planMsg{err: fmt.Errorf("registro nativo inválido")}
	}
	service, err := suite.New(root)
	if err != nil {
		return planMsg{err: err}
	}
	return buildNativeStyleUndoPlan(service, strings.TrimPrefix(selection, "native:"))
}

func previewLines(value string, limit int) string {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	if len(lines) > limit {
		lines = append(lines[:limit], "… prévia truncada …")
	}
	for i, line := range lines {
		if len(line) > 240 {
			lines[i] = truncateUTF8(line, 240) + "…"
		}
	}
	return strings.Join(lines, "\n")
}
