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

func nativeStyleUndoCatalog(root string) catalogMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	service, err := suite.New(root)
	if err != nil {
		return catalogMsg{err: err}
	}
	legacy := moduleCatalog{Schema: 1, Distribution: service.Detect(ctx).ID}
	if raw, bridgeErr := bridge(root, "store-catalog", "style-undo"); bridgeErr == nil {
		_ = json.Unmarshal(raw, &legacy)
	}
	history, err := service.History()
	if err != nil {
		return catalogMsg{err: err}
	}
	for _, record := range history {
		if record.Profile != suite.ProfileID && record.Profile != suite.WorkstationProfileID {
			continue
		}
		if record.Status != "success" && record.Status != "committing" && record.Status != "error" {
			continue
		}
		legacy.Steps = append(legacy.Steps, moduleStep{
			ID: "native:" + record.ID, Title: "Go · " + record.Profile,
			Description: record.Detail + "\n" + record.Target,
			Group: "Histórico nativo", Status: "available",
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
	plan, err := service.UndoPlan(recordID)
	if err != nil {
		return planMsg{err: err}
	}
	summary := fmt.Sprintf(
		"Destino: %s\nRisco: %s\nRecuperação: %s\nHash atual esperado: %s\nHash restaurado: %s\n\nConteúdo restaurado:\n%s",
		plan.Target, plan.Risk, plan.Recovery, plan.Before, plan.After, previewLines(string(plan.Content), 48),
	)
	return planMsg{plan: modulePlan{
		Schema: 1, Distribution: plan.Platform.ID,
		Requested: []string{"native:" + recordID}, Steps: []string{plan.Profile},
		Token: plan.Token, NativeSuite: &plan,
		Warnings: map[string]string{plan.Profile: summary},
		Commands: []string{"Desfazer transação Go · verificação de hash antes da restauração"},
		Note: "A restauração altera somente o arquivo ainda correspondente ao resultado registrado. Divergências são recusadas.",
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
