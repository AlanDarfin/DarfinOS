package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

const defaultStyleAccent = "#ffcb2e"
const maxStylePreview = 1024 * 1024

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

func styleProfileByID(id string) (styleProfile, bool) {
	for _, p := range nativeStyleProfiles {
		if p.id == id { return p, true }
	}
	return styleProfile{}, false
}

func buildNativeStylesCatalog(p suite.Platform) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: p.ID, Note: "Catálogo Go nativo. A prévia está disponível inicialmente para i3 compacto e Window Maker; aplicação e restauração continuam bloqueadas até a migração transacional."}
	hostOK := !p.Guest && !p.Mobile && (p.ID == "arch" || p.ID == "cachyos")
	for _, item := range nativeStyleProfiles {
		blocked := ""
		status := "available"
		if !hostOK { blocked = "Aparência nativa homologada somente em host Arch/CachyOS; guest e mobile permanecem bloqueados." }
		if blocked == "" {
			for _, dep := range item.dependencies {
				if !p.Tools[dep] { blocked = "Pré-requisito ausente: " + dep; break }
			}
		}
		if blocked != "" { status = "blocked" }
		if item.target == "" && blocked == "" {
			status = "preview-only"
			blocked = "Renderizador deste perfil ainda não foi portado para Go."
		}
		c.Steps = append(c.Steps, moduleStep{ID:item.id, Title:item.title, Description:item.description, Group:"Aparência", Blocked:blocked, Status:status, Dependencies:item.dependencies})
	}
	return c
}

func nativeStylesCatalog(root string) catalogMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 3_000_000_000)
	defer cancel()
	return catalogMsg{catalog: buildNativeStylesCatalog(suite.Detect(ctx))}
}

func renderNativeStyle(id string) ([]byte, string, error) {
	if id == "i3-compacto" {
		template := `# DarfinOS · i3 compacto
set $mod Mod4
font pango:OpenMono 9
default_border pixel 2
default_floating_border pixel 2
gaps inner 4
gaps outer 0
floating_modifier $mod
bindsym $mod+Return exec i3-sensible-terminal
bindsym $mod+d exec dmenu_run
bindsym $mod+Shift+q kill
bindsym $mod+Shift+r restart
bindsym $mod+Left focus left
bindsym $mod+Down focus down
bindsym $mod+Up focus up
bindsym $mod+Right focus right
bindsym $mod+Shift+Left move left
bindsym $mod+Shift+Down move down
bindsym $mod+Shift+Up move up
bindsym $mod+Shift+Right move right
bindsym $mod+h split h
bindsym $mod+v split v
bindsym $mod+w layout tabbed
bindsym $mod+e layout toggle split
bindsym $mod+f fullscreen toggle
bindsym $mod+Shift+space floating toggle
bindsym $mod+1 workspace number 1
bindsym $mod+2 workspace number 2
bindsym $mod+3 workspace number 3
bindsym $mod+Shift+1 move container to workspace number 1
bindsym $mod+Shift+2 move container to workspace number 2
bindsym $mod+Shift+3 move container to workspace number 3
client.focused {{ .accent }} #1c2026 #ffffff {{ .accent }} {{ .accent }}
bar {
    status_command i3status
    colors {
        background #171a1f
        statusline #f2f2f2
        focused_workspace {{ .accent }} #272727 #ffffff
    }
}
`
		return []byte(strings.ReplaceAll(template, "{{ .accent }}", defaultStyleAccent)), ".config/i3/config", nil
	}
	if id == "workstation-1995" {
		template := `{
  FTitleBack = (solid, "#2a2d32");
  FTitleColor = "{{ .accent }}";
  UTitleBack = (solid, "#1b1d20");
  UTitleColor = "#d4d4d4";
  MenuTitleBack = (solid, "#2a2d32");
  MenuTitleColor = "{{ .accent }}";
  MenuTextBack = (solid, "#1b1d20");
  MenuTextColor = "#f0f0f0";
  IconBack = (solid, "#30343a");
}
`
		return []byte(strings.ReplaceAll(template, "{{ .accent }}", defaultStyleAccent)), "GNUstep/Library/WindowMaker/Styles/DarfinOS-1995.style", nil
	}
	return nil, "", fmt.Errorf("renderizador Go indisponível para o perfil %q", id)
}

func styleTarget(home, rel string) (string, error) {
	if !filepath.IsAbs(home) || rel == "" || filepath.IsAbs(rel) || filepath.Clean(rel) != rel || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("destino de aparência inválido")
	}
	path := home
	for _, part := range strings.Split(filepath.Clean(rel), string(filepath.Separator)) {
		path = filepath.Join(path, part)
		st, err := os.Lstat(path)
		if err == nil && st.Mode()&os.ModeSymlink != 0 { return "", fmt.Errorf("link simbólico recusado: %s", path) }
		if err != nil && !os.IsNotExist(err) { return "", err }
	}
	return path, nil
}

func nativeStylePlan(ids []string) planMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 3_000_000_000)
	defer cancel()
	platform := suite.Detect(ctx)
	catalog := buildNativeStylesCatalog(platform)
	if len(ids) != 1 {
		return planMsg{err: fmt.Errorf("selecione exatamente um perfil de aparência")}
	}
	for _, row := range catalog.Steps {
		if row.ID == ids[0] && row.Blocked != "" {
			return planMsg{err: fmt.Errorf("%s", row.Blocked)}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil { return planMsg{err: err} }
	return buildNativeStylePlan(home, platform.ID, ids)
}

func buildNativeStylePlan(home, distro string, ids []string) planMsg {
	if len(ids) != 1 { return planMsg{err: fmt.Errorf("selecione exatamente um perfil de aparência")} }
	item, ok := styleProfileByID(ids[0])
	if !ok { return planMsg{err: fmt.Errorf("perfil de aparência fora do catálogo")} }
	body, rel, err := renderNativeStyle(item.id)
	if err != nil { return planMsg{err: err} }
	target, err := styleTarget(home, rel)
	if err != nil { return planMsg{err: err} }
	var before []byte
	mode := uint32(0600)
	st, err := os.Lstat(target)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) { return planMsg{err: err} }
	if exists {
		if !st.Mode().IsRegular() || st.Size() > maxStylePreview { return planMsg{err: fmt.Errorf("destino não é arquivo regular ou excede 1 MiB")} }
		before, err = os.ReadFile(target)
		if err != nil { return planMsg{err: err} }
		mode = uint32(st.Mode().Perm())
	}
	hash := func(b []byte, present bool) string {
		if !present { return "absent" }
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	beforeHash, afterHash := hash(before, exists), hash(body, true)
	summary := fmt.Sprintf("Destino: %s\nAntes: %s\nDepois: %s\nTamanho proposto: %d bytes\n\nPrévia do conteúdo proposto:\n%s", target, beforeHash, afterHash, len(body), previewLines(string(body), 48))
	if exists && string(before) == string(body) { summary += "\n\nNada a mudar." }
	p := modulePlan{Schema:1, Distribution:distro, Requested:[]string{item.id}, Steps:[]string{item.id}, Denied:"Prévia Go somente leitura. Aplicação transacional, histórico e desfazer ainda não foram migrados; nenhum arquivo será alterado.", Warnings:map[string]string{item.id:summary}, Note:"Plano de aparência gerado em Go. Nenhuma escrita, recarga de sessão ou instalação de pacote é executada."}
	raw, err := json.Marshal(p)
	if err != nil { return planMsg{err:err} }
	sum := sha256.Sum256(raw)
	p.Token = hex.EncodeToString(sum[:])
	_ = mode
	return planMsg{plan:p}
}

func previewLines(value string, limit int) string {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	if len(lines) > limit { lines = append(lines[:limit], "… prévia truncada …") }
	for i, line := range lines { if len(line) > 240 { lines[i] = line[:240] + "…" } }
	return strings.Join(lines, "\n")
}

var styleAccentPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
