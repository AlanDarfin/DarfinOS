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
	dependencies []string
}

var nativeStyleProfiles = []styleProfile{
	{"terminal", "Terminal", "Fish, Starship e Fastfetch do DarfinOS", nil},
	{"i3-compacto", "i3 compacto", "i3 compacto para telas de 720p", []string{"i3", "i3status", "dmenu_run", "i3-sensible-terminal"}},
	{"workstation-1995", "Workstation 1995", "Window Maker grafite e amarelo", []string{"wmaker"}},
	{"sonicde-kvantum", "SonicDE · Kvantum", "Kvantum grafite e amarelo, sem mudar o painel", nil},
	{"i3-notebook", "i3 Notebook · 720p", "Painel, áudio, rede, calendário e tema local", nil},
	{"adwaita-yellow", "Adwaita Yellow", "GTK escuro, fontes e ícones DarfinOS", nil},
	{"gruvbox-dark", "Gruvbox Dark", "GTK, Qt/Kvantum, KDE, i3 Notebook e terminal", nil},
}

func nativeStyleProfile(id string) bool {
	return id == suite.ProfileID || id == suite.WorkstationProfileID
}

func buildNativeStylesCatalog(p suite.Platform) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID,
		Note: "Renderização, prévia, aplicação transacional, histórico e desfazer nativos em Go para i3 compacto e Workstation 1995. Os outros cinco perfis permanecem bloqueados até a migração dos respectivos renderizadores."}
	hostOK := !p.Guest && !p.Mobile && (p.ID == "arch" || p.ID == "cachyos")
	for _, item := range nativeStyleProfiles {
		blocked := ""
		status := "available"
		if !hostOK {
			blocked = "Aparência nativa homologada somente em host Arch/CachyOS; guest e mobile permanecem bloqueados."
		} else if !nativeStyleProfile(item.id) {
			blocked = "Renderizador e fluxo transacional deste perfil ainda não foram portados para Go."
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
			Group: "Aparência", Blocked: blocked, Status: status,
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
	platform := service.Detect(ctx)
	catalog := buildNativeStylesCatalog(platform)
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

func buildNativeStylePlan(service suite.Service, ids []string) planMsg {
	if len(ids) != 1 {
		return planMsg{err: fmt.Errorf("selecione exatamente um perfil de aparência")}
	}
	if !nativeStyleProfile(ids[0]) {
		return planMsg{err: fmt.Errorf("perfil ainda não foi migrado para o executor nativo")}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	plan, err := service.Plan(ctx, ids[0])
	if err != nil {
		return planMsg{err: err}
	}
	summary := fmt.Sprintf(
		"Destino: %s\nRisco: %s\nRecuperação: %s\nAntes: %s\nDepois: %s\n\nPrévia do arquivo proposto:\n%s",
		plan.Target, plan.Risk, plan.Recovery, plan.Before, plan.After, previewLines(string(plan.Content), 48),
	)
	out := modulePlan{
		Schema: 1, Distribution: plan.Platform.ID,
		Requested: []string{plan.Profile}, Steps: []string{plan.Profile},
		Token: plan.Token, NativeSuite: &plan,
		Warnings: map[string]string{plan.Profile: summary},
		Commands: []string{"Executor transacional Go · backup privado · verificação por hash"},
		Note: "A confirmação aplica somente o arquivo deste perfil. Não instala pacotes, não executa comandos de shell e não recarrega a sessão.",
	}
	if plan.Before == plan.After {
		out.Note += " O arquivo já corresponde ao preset; nenhuma escrita será necessária."
	}
	return planMsg{plan: out}
}

func nativeStylePlan(root string, ids []string) planMsg {
	service, err := suite.New(root)
	if err != nil {
		return planMsg{err: err}
	}
	return buildNativeStylePlan(service, ids)
}

func previewLines(value string, limit int) string {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	if len(lines) > limit {
		lines = append(lines[:limit], "… prévia truncada …")
	}
	for i, line := range lines {
		if len(line) > 240 {
			lines[i] = line[:240] + "…"
		}
	}
	return strings.Join(lines, "\n")
}

var _ = os.ErrNotExist
