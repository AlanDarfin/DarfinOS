package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

type performanceProfile struct {
	id, title, description string
	packages []string
}

var nativePerformanceProfiles = []performanceProfile{
	{"balanced", "Balanced", "Ferramentas de monitoramento e manutenção, sem forçar frequência de CPU.", []string{"btop", "pacman-contrib", "smartmontools"}},
	{"gaming", "Gaming", "GameMode, MangoHud e diagnóstico Vulkan. Não troca kernel, drivers nem pausa serviços.", []string{"gamemode", "mangohud", "vulkan-tools"}},
	{"laptop", "Laptop", "Diagnóstico de bateria, energia e armazenamento; preserva o gerenciador de energia ativo.", []string{"powertop", "upower", "smartmontools"}},
	{"workstation", "Workstation", "Diagnóstico de recursos, compilação e sessões de terminal.", []string{"btop", "git", "ripgrep", "tmux", "base-devel"}},
	{"minimal", "Minimal", "Ferramentas essenciais leves; não remove pacotes existentes.", []string{"htop", "ripgrep", "curl"}},
}

func buildPerformanceCatalog(p suite.Platform, installed, available map[string]bool) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID, Note: "Perfis nativos em Go. Catálogo e planos são somente leitura; não alteram governador, serviços, kernel ou sysctl."}
	supported := !p.Guest && !p.Mobile && (p.ID == "arch" || p.ID == "cachyos")
	for _, profile := range nativePerformanceProfiles {
		blocked := ""
		if !supported {
			blocked = "Prévia nativa de pacotes disponível somente em host Arch/CachyOS; este ambiente permanece em diagnóstico."
		}
		present := 0
		for _, name := range profile.packages {
			if installed[name] {
				present++
			}
		}
		status := "not_detected"
		if blocked != "" {
			status = "blocked"
		} else if present == len(profile.packages) {
			status = "installed"
		} else if present > 0 {
			status = "partial"
		} else if available == nil {
			status = "unknown"
		}
		c.Steps = append(c.Steps, moduleStep{
			ID: profile.id, Title: profile.title, Group: "Perfil",
			Description: profile.description + "\nPacotes: " + strings.Join(profile.packages, ", "),
			Packages: append([]string(nil), profile.packages...), Blocked: blocked,
			Warning: "Não modifica serviços, kernel, sysctl ou configurações de energia.",
			Status: status,
		})
	}
	return c
}

func nativePerformanceCatalog() catalogMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	p := suite.Detect(ctx)
	if p.Guest || p.Mobile || (p.ID != "arch" && p.ID != "cachyos") {
		return catalogMsg{catalog: buildPerformanceCatalog(p, nil, nil)}
	}
	installed, available := map[string]bool{}, map[string]bool{}
	service := packages.New()
	for _, profile := range nativePerformanceProfiles {
		for _, name := range profile.packages {
			if available[name] || installed[name] {
				continue
			}
			result, err := service.Search(ctx, packages.Install, name)
			if err != nil {
				return catalogMsg{err: fmt.Errorf("inventário do perfil %s: %w", profile.id, err)}
			}
			for _, entry := range result.Entries {
				if entry.Name == name {
					available[name] = true
					if entry.InstalledVersion != "" {
						installed[name] = true
					}
				}
			}
		}
	}
	return catalogMsg{catalog: buildPerformanceCatalog(p, installed, available)}
}

func nativePerformancePlan(ids []string) planMsg {
	if len(ids) != 1 {
		return planMsg{err: fmt.Errorf("selecione exatamente um perfil")}
	}
	var selected *performanceProfile
	for i := range nativePerformanceProfiles {
		if nativePerformanceProfiles[i].id == ids[0] {
			selected = &nativePerformanceProfiles[i]
			break
		}
	}
	if selected == nil {
		return planMsg{err: fmt.Errorf("perfil fora do catálogo nativo")}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	platform := suite.Detect(ctx)
	if err := platform.HostEligible(); err != nil {
		return planMsg{err: err}
	}

	service := packages.New()
	var targets, present, missing []string
	for _, name := range selected.packages {
		result, err := service.Search(ctx, packages.Install, name)
		if err != nil {
			return planMsg{err: fmt.Errorf("consulta de %s: %w", name, err)}
		}
		found := false
		for _, entry := range result.Entries {
			if entry.Name != name {
				continue
			}
			found = true
			if entry.InstalledVersion != "" {
				present = append(present, name)
			} else {
				targets = append(targets, entry.ID)
			}
			break
		}
		if !found {
			missing = append(missing, name)
		}
	}
	out := modulePlan{
		Schema: 1, Distribution: platform.ID, Requested: []string{selected.id},
		Steps: []string{selected.id}, Packages: map[string][]string{},
		Warnings: map[string]string{}, Denied: "Somente prévia: instalação de perfis de desempenho não está habilitada neste fluxo Go.",
		Note: "Perfil de ferramentas. Não altera governador, serviços, kernel, scheduler, sysctl ou política de energia.",
	}
	out.Packages[selected.id] = append([]string(nil), targets...)
	out.Packages["Já presentes"] = present
	out.Packages["Indisponíveis"] = missing
	if len(missing) > 0 {
		out.Warnings[selected.id] = "Pacotes ausentes do índice configurado serão omitidos: " + strings.Join(missing, ", ")
	}
	if len(targets) > 0 {
		preview, err := service.Preview(ctx, packages.Install, targets)
		if err != nil {
			return planMsg{err: fmt.Errorf("não foi possível resolver a prévia: %w", err)}
		}
		out.Native = &preview
		out.Token = preview.Token
		out.Denied += " " + preview.Denied
		out.Note += "\n" + strings.Join(preview.Warnings, "\n")
	} else {
		payload, _ := json.Marshal([]any{platform.ID, selected.id, present, missing})
		sum := sha256.Sum256(payload)
		out.Token = hex.EncodeToString(sum[:])
		if len(missing) == len(selected.packages) {
			out.Denied += " Nenhum pacote do perfil está disponível."
		}
	}
	out.Commands = []string{"Prévia nativa de pacotes · nenhuma alteração será aplicada"}
	return planMsg{plan: out}
}

func performanceCLI(args []string) int {
	if len(args) == 1 && args[0] == "list" {
		result := nativePerformanceCatalog()
		if result.err != nil {
			fmt.Fprintln(os.Stderr, safeText(result.err.Error()))
			return 1
		}
		if err := json.NewEncoder(os.Stdout).Encode(result.catalog); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	if len(args) == 2 && args[0] == "plan" {
		result := nativePerformancePlan([]string{args[1]})
		if result.err != nil {
			fmt.Fprintln(os.Stderr, safeText(result.err.Error()))
			return 1
		}
		if err := json.NewEncoder(os.Stdout).Encode(result.plan); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	fmt.Fprintln(os.Stderr, "Uso: darfinos performance list | plan PERFIL")
	return 2
}
