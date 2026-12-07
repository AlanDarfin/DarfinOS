package main

import (
	"context"
	"fmt"
	"time"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

type styleProfile struct {
	id, title, description, target string
	dependencies []string
}

var nativeStyleProfiles = []styleProfile{
	{"terminal", "Terminal", "Fish, Starship e Fastfetch do DarfinOS", "", nil},
	{"i3-compacto", "i3 compacto", "i3 compacto para telas de 720p", ".config/i3/config", []string{"i3", "i3status", "dmenu_run", "i3-sensible-terminal"}},
	{"workstation-1995", "Workstation 1995", "Window Maker grafite e amarelo", "GNUstep/Library/WindowMaker/Styles/DarfinOS-1995.style", []string{"wmaker"}},
	{"sonicde-kvantum", "SonicDE · Kvantum", "Kvantum grafite e amarelo, sem mudar o painel", "", nil},
	{"i3-notebook", "i3 Notebook · 720p", "Painel, áudio, rede, calendário e tema local", "", nil},
	{"adwaita-yellow", "Adwaita Yellow", "GTK escuro, fontes e ícones DarfinOS", "", nil},
	{"gruvbox-dark", "Gruvbox Dark", "GTK, Qt/Kvantum, KDE, i3 Notebook e terminal", "", nil},
}

func buildNativeStylesCatalog(p suite.Platform) moduleCatalog {
	c := moduleCatalog{
		Schema: 1,
		Distribution: p.ID,
		Note: "Catálogo Go nativo. i3 compacto e Window Maker já possuem prévia, aplicação transacional, histórico e restauração; os outros cinco perfis continuam no renderizador legado.",
	}
	hostOK := !p.Guest && !p.Mobile && (p.ID == "arch" || p.ID == "cachyos")
	for _, item := range nativeStyleProfiles {
		blocked, warning, status := "", "", "available"
		native := item.target != ""
		if native && !hostOK {
			blocked = "Aparência nativa homologada somente em host Arch/CachyOS; guest e mobile permanecem bloqueados."
		}
		if native && blocked == "" {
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
		if !native {
			status = "legacy"
			warning = "Este perfil permanece temporariamente no backend Python; a migração Go ainda não foi concluída."
		}
		c.Steps = append(c.Steps, moduleStep{
			ID: item.id, Title: item.title, Description: item.description,
			Group: "Aparência", Blocked: blocked, Warning: warning, Status: status,
			Dependencies: item.dependencies,
		})
	}
	return c
}

func nativeStylesCatalog(root string) catalogMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return catalogMsg{catalog: buildNativeStylesCatalog(suite.Detect(ctx))}
}

func nativeStyleGoSupported(id string) bool {
	return id == suite.ProfileID || id == suite.WorkstationProfileID
}

func nativeStylePlan(root string, ids []string) planMsg {
	if len(ids) != 1 {
		return planMsg{err: fmt.Errorf("selecione exatamente um perfil de aparência")}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	platform := suite.Detect(ctx)
	catalog := buildNativeStylesCatalog(platform)
	for _, row := range catalog.Steps {
		if row.ID == ids[0] && row.Blocked != "" {
			return planMsg{err: fmt.Errorf("%s", row.Blocked)}
		}
	}
	service, err := suite.New(root)
	if err != nil {
		return planMsg{err: err}
	}
	return buildNativeStylePlan(service, ids)
}

func buildNativeStylePlan(service suite.Service, ids []string) planMsg {
	if len(ids) != 1 {
		return planMsg{err: fmt.Errorf("selecione exatamente um perfil de aparência")}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	native, err := service.Plan(ctx, ids[0])
	if err != nil {
		return planMsg{err: err}
	}
	content := string(native.Content)
	if len(content) > 16*1024 {
		content = content[:16*1024] + "\n… prévia truncada …"
	}
	summary := fmt.Sprintf("Destino: %s\nAntes: %s\nDepois: %s\nRisco: %s\nRecuperação: %s\n\nProposta:\n%s",
		native.Target, native.Before, native.After, native.Risk, native.Recovery, content)
	p := modulePlan{
		Schema: 1, Distribution: native.Platform.ID,
		Requested: []string{native.Profile}, Steps: []string{native.Profile},
		Token: native.Token, Note: "Plano de aparência gerado e validado pelo motor Go. A aplicação usa backup privado, verificação de hash e histórico.",
		Warnings: map[string]string{native.Profile: summary},
		NativeSuite: &native,
	}
	return planMsg{plan: p}
}
