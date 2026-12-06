package main

import (
	"github.com/charmbracelet/lipgloss"
	"strings"
)

type menuSection struct {
	title, icon string
	items       []route
}

func sections(mobile bool) []menuSection {
	module := func(title, kind string) route { return route{title, "", []string{kind}, false} }
	report := func(title, file string, args ...string) route { return route{title, file, args, false} }
	if mobile {
		return []menuSection{
			{"Termux e dispositivos", "mobile", []route{module("Perfis e ferramentas", "mobile"), report("Recursos do Termux", "darfinos_suite.py", "mobile-features"), report("Bateria", "darfinos_suite.py", "mobile-device", "battery"), report("Volume", "darfinos_suite.py", "mobile-device", "volume"), report("Wi-Fi", "darfinos_suite.py", "mobile-device", "wifi"), report("PRoot · inventário", "darfinos_suite.py", "proot", "list"), report("Configuração do teclado · prévia", "darfinos_suite.py", "mobile-config"), report("Acesso ao armazenamento · prévia", "darfinos_suite.py", "storage-access")}},
			{"Pacotes e aplicativos", "package", []route{module("Pacotes locais", "repository"), module("Indie · aplicativos", "indie"), module("Presets de instalação", "presets-all"), module("Perfis salvos", "profiles-saved")}},
			{"Terminal e workspace", "terminal", []route{module("Workspace local", "workspace-native"), module("Ferramentas de bolso", "workspace"), module("Darsh · shell", "darsh-status"), module("Darsh · terminal embutido", "darsh-embedded")}},
			{"Diagnóstico e manutenção", "tools", []route{report("Diagnóstico", "darfinos_control.py", "status", "--json"), report("Auditoria de uso", "darfinos_control.py", "usage"), report("Manutenção", "darfinos_control.py", "maintenance", "--json"), module("Histórico de instalação", "runs")}},
		}
	}
	return []menuSection{
		{"Instalação e presets", "download", []route{module("Presets completos", "presets-all"), module("Perfis salvos", "profiles-saved"), module("Seleção manual de módulos", "legacy-catalog"), {"Presets nativos · revisar / exportar / importar", "", nil, false}, module("Ambientes desktop", "desktop"), module("Perfis de sistema", "setup"), module("Configurações recomendadas", "recommended"), module("Histórico de instalação", "runs")}},
		{"Pacotes e aplicativos", "package", []route{module("Repositórios · instalar / atualizar (prévia)", "native-packages"), module("Remover pacotes (prévia)", "native-removal"), module("Indie · aplicativos e ferramentas", "indie"), module("DarfinOS Labs", "labs"), report("Auditoria de uso", "darfinos_control.py", "usage")}},
		{"Aparência e desempenho", "palette", []route{module("Temas do sistema", "styles"), module("Histórico e recuperação de temas", "style-undo"), report("Chicago95 · prévia", "darfinos_control.py", "xfce-look"), module("Perfis de desempenho", "performance"), report("Energia, kernel e swap ativos", "darfinos_profiles.py", "status")}},
		{"Terminal e workspace", "terminal", []route{module("Workspace · arquivos e projetos", "workspace-native"), module("Darsh · DarfinOS Shell", "darsh-status"), module("Darsh · terminal embutido", "darsh-embedded"), module("Gerenciar launcher Darsh", "darsh-launcher"), module("Ferramentas do workspace", "workspace"), module("Browsh · navegador no terminal", "workspace-browsh"), module("Obsidian CLI", "workspace-obsidian")}},
		{"Sistema e serviços", "settings", []route{report("Visão geral do sistema", "darfinos_suite.py", "doctor"), report("Configuração do sistema", "darfinos_suite.py", "settings"), module("Serviços · inventário", "services"), report("Diagnóstico", "darfinos_control.py", "status", "--json"), module("Dependências do aplicativo", "suite-dependencies")}},
		{"Manutenção e recuperação", "tools", []route{report("Manutenção", "darfinos_control.py", "maintenance", "--json"), report("Auditoria de uso", "darfinos_control.py", "usage"), module("Histórico de instalação", "runs"), module("Recuperação de temas", "style-undo"), module("Restaurar um arquivo gerenciado", "style-file-undo"), module("Recuperação i3", "native-history")}},
	}
}
func sectionRoutes(mobile bool) []route {
	out := []route{}
	for _, s := range sections(mobile) {
		out = append(out, route{s.title, "", []string{"section:" + s.icon}, false})
	}
	return out
}
func paintSurface(view string, w, h int, p uiPrefs) string {
	if w < 1 || h < 1 || p.Background == "terminal" || p.Theme == "mono" {
		return view
	}
	colors := map[string][2]string{"gruvbox": {"#282828", "#ebdbb2"}, "darfinos": {"#191919", "#f2e5c4"}, "breeze": {"#232629", "#eff0f1"}, "gruvbox-light": {"#fbf1c7", "#3c3836"}}
	pair, ok := colors[p.Theme]
	if !ok {
		pair = colors["gruvbox"]
	}
	style := lipgloss.NewStyle().Background(lipgloss.Color(pair[0])).Foreground(lipgloss.Color(pair[1])).Width(w).MaxWidth(w)
	lines := strings.Split(view, "\n")
	if len(lines) > h {
		return view
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	for i, line := range lines {
		lines[i] = style.Render(line)
	}
	// Do not insert extra rows before footer (mouse coordinates remain stable).
	return strings.Join(lines, "\n")
}

func (m model) splitMenu() bool {
	return !m.viewing && !m.prefs.compact(m.width, m.height) && m.width >= 72 && m.height >= 18 && (m.grouped || m.showArt())
}
func (m model) menuWidth() int {
	if m.splitMenu() {
		return m.width - 32
	}
	return max(1, m.width)
}
func (m model) contextPane(w int) string {
	colors := paletteFor(m.prefs.Theme)
	inner := max(1, w-2)
	lines := []string{
		colors.title().Render(fit("⚡ DARFINOS", inner)),
		colors.muted().Render(fit("SEU ARCH · MINHAS REGRAS", inner)),
	}
	if m.artBackend != "" {
		lines = append(lines, colors.muted().Render(fit("ARTE · "+m.artBackend, inner)))
	}
	if m.cursor >= 0 && m.cursor < len(m.items) {
		r := m.items[m.cursor]
		lines = append(lines, fit(r.title, inner))
		if m.grouped && m.section == -1 && m.cursor < len(sections(m.mobile)) {
			for _, child := range sections(m.mobile)[m.cursor].items {
				lines = append(lines, colors.muted().Render(fit("· "+child.title, inner)))
				if len(lines) >= 6 {
					break
				}
			}
		} else {
			desc := "Abra para consultar ou revisar."
			if r.file != "" {
				desc = "Consulta local · sem alterar o sistema."
			}
			for _, l := range wrapPlain(desc, inner) {
				lines = append(lines, colors.muted().Render(l))
			}
		}
	}
	if m.showArt() && m.pageSize()-len(lines) >= 9 {
		lines = append(lines, "")
		lines = append(lines, strings.Split(m.art, "\n")...)
	}
	if len(lines) > m.pageSize() {
		lines = lines[:m.pageSize()]
	}
	for i, l := range lines {
		lines[i] = colors.muted().Render("│") + " " + fit(l, inner)
	}
	return strings.Join(lines, "\n")
}
func wrapPlain(s string, w int) []string {
	return strings.Split(lipgloss.NewStyle().Width(max(1, w)).Render(safeText(s)), "\n")
}
func (m *model) filterPalette() {
	m.items = nil
	needle := strings.ToLower(strings.TrimSpace(m.paletteInput))
	for _, section := range sections(m.mobile) {
		for _, r := range section.items {
			if strings.Contains(strings.ToLower(section.title+" "+r.title+" "+strings.Join(r.args, " ")), needle) {
				m.items = append(m.items, r)
			}
		}
	}
	m.cursor, m.top = 0, 0
}
func (m *model) closePalette() {
	m.section = m.paletteOrigin
	m.paletteInput = ""
	m.cursor = m.paletteCursor
	m.top = 0
	if m.section < 0 {
		m.section = -1
		m.items = sectionRoutes(m.mobile)
	} else {
		m.items = sections(m.mobile)[m.section].items
	}
	m.cursor = max(0, min(m.cursor, len(m.items)-1))
	if m.cursor >= m.pageSize() {
		m.top = m.cursor - m.pageSize() + 1
	}
}
func dashboardHelp() string {
	return "DARFINOS · ATALHOS\n\n/  Buscar qualquer ação da suíte\n↑↓ ou J/K  Navegar\nEnter  Abrir / revisar\nEsc  Voltar\n?  Ajuda\nT  Tema\nB  Fundo\nA  Arte Chafa / alternativa interna\nC  Layout\nI  Ícones\nQ  Sair\n\nNos catálogos: Espaço marca, I inspeciona, / busca, Enter revisa.\nNenhuma prévia de pacotes autoriza execução por si só."
}
