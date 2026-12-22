package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type route struct {
	title, file string
	args        []string
	interactive bool
}

func routes(mobile bool) []route {
	common := []route{
		{"Instalador · presets nativos", "", nil, false},
		{"Catálogo legado (leitura)", "", []string{"legacy-catalog"}, false},
		{"Pacotes · repositórios nativos", "", []string{"native-packages"}, false},
		{"Pacotes · prévia de remoção", "", []string{"native-removal"}, false},
		{"Terminal Workspace", "", []string{"workspace-native"}, false},
		{"Ferramentas do workspace", "", []string{"workspace"}, false},
		{"Darsh · DarfinOS Shell", "", []string{"darsh-status"}, false},
		{"Darsh · terminal embutido", "", []string{"darsh-embedded"}, false},
		{"Obsidian CLI", "", []string{"workspace-obsidian"}, false},
		{"Visão geral", "darfinos_suite.py", []string{"doctor"}, false},
		{"Configurações recomendadas", "", []string{"recommended"}, false},
		{"Perfis de desempenho", "", []string{"performance"}, false},
		{"Diagnóstico", "darfinos_control.py", []string{"status", "--json"}, false},
		{"Aplicativos e ferramentas", "", []string{"indie"}, false},
		{"Progresso e histórico de instalação", "", []string{"runs"}, false},
	}
	if mobile {
		return []route{
			{"Catálogo mobile (consulta)", "", []string{"mobile"}, false},
			{"Workspace local", "", []string{"workspace-native"}, false},
			{"Ferramentas de bolso (consulta)", "", []string{"workspace"}, false},
			{"Pacotes nativos (consulta)", "", []string{"repository"}, false},
			{"Darsh · sessão opt-in", "", []string{"darsh-status"}, false},
			{"Darsh · terminal embutido", "", []string{"darsh-embedded"}, false},
			{"Recursos do Termux", "darfinos_suite.py", []string{"mobile-features"}, false},
			{"Diagnóstico", "darfinos_control.py", []string{"status", "--json"}, false},
			{"Mobile Home (pendente)", "darfinos_suite.py", []string{"mobile-home"}, true},
			{"Entrada no PRoot (pendente)", "darfinos_suite.py", []string{"menu"}, true},
		}
	}
	return append(common, route{"Ambientes desktop", "", []string{"desktop"}, false}, route{"Perfis de sistema", "", []string{"setup"}, false},
		route{"Configuração e serviços", "darfinos_suite.py", []string{"menu"}, true},
		route{"Temas e aparência do sistema", "", []string{"styles"}, false},
		route{"Histórico de temas e recuperação", "darfinos_control.py", []string{"style-history"}, false},
		route{"Manutenção", "darfinos_control.py", []string{"maintenance", "--json"}, false})
}

func isMobile() bool {
	if _, err := os.Stat("/etc/arch-release"); err == nil {
		return false
	}
	prefix := os.Getenv("PREFIX")
	return strings.Contains(prefix, "/com.termux/") || (strings.HasPrefix(prefix, "/data/") && strings.HasSuffix(prefix, "/files/usr"))
}

func backendRoot() (string, error) {
	candidates := []string{}
	if explicit := os.Getenv("DARFINOS_ROOT"); explicit != "" {
		candidates = append(candidates, explicit)
	} else if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			candidates = append(candidates, filepath.Dir(resolved), filepath.Dir(filepath.Dir(resolved)))
		}
	}
	for _, root := range candidates {
		root, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		valid := true
		for _, file := range []string{"DarfinOSInstallScript.sh", "DarfinOSInstallScript-TUI.py", "darfinos_suite.py", "darfinos_control.py", "darfinos_indie.py", "darfinos_go_bridge.py", "darfinos_go_catalog.py", "darfinos_recommended.py", "darfinos_update.py", "darfinos_profiles.py", "darfinos_integration.py", "darfinos_workspace.py", "darfinos_native_bridge.py"} {
			st, err := os.Stat(filepath.Join(root, file))
			if err != nil || !st.Mode().IsRegular() {
				valid = false
				break
			}
		}
		if valid {
			return root, nil
		}
	}
	return "", fmt.Errorf("backend não encontrado; configure DARFINOS_ROOT")
}

func command(root string, r route) *exec.Cmd {
	args := append([]string{filepath.Join(root, r.file)}, r.args...)
	cmd := exec.Command("python3", args...)
	cmd.Dir = root
	if r.file == "DarfinOSInstallScript-TUI.py" {
		cmd.Env = append(os.Environ(), "DARFINOS_TUI_ICONS="+loadPrefs().iconMode())
	}
	return cmd
}

type result struct {
	text string
	err  error
}
type exited struct{ err error }

func jsonReport(value any) {
	raw, err := json.Marshal(value)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	fmt.Println(string(raw))
}

func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, s)
}

func query(root string, r route) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		args := append([]string{filepath.Join(root, r.file)}, r.args...)
		cmd := exec.CommandContext(ctx, "python3", args...)
		cmd.Dir = root
		raw, err := cmd.CombinedOutput()
		if len(raw) > 256*1024 {
			raw = append(raw[:256*1024], []byte("\n[Saída truncada]")...)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil {
			return result{formatReport(r, safeText(string(raw))), nil}
		}
		return result{safeText(string(raw)), err}
	}
}

type model struct {
	root                               string
	items                              []route
	grouped, mobile                    bool
	section                            int
	homeCursor                         int
	paletteInput                       string
	paletteOrigin                      int
	paletteCursor                      int
	cursor, top, offset, width, height int
	output, notice, reportTitle        string
	viewing, busy                      bool
	workspace                          *workspacePanel
	modules                            *moduleModel
	monitor                            *runMonitor
	darsh                              *darshRunner
	native                             *nativePanel
	nativeOpen                         bool
	art, smallArt, artBackend          string
	prefs                              uiPrefs
}
type recommendationsMsg struct{ count int }

func (m model) Init() tea.Cmd {
	if m.nativeOpen {
		return nil
	}
	if m.modules != nil {
		return loadCatalog(m.root, m.modules.kind)
	}
	if m.root == "" {
		return nil
	}
	return tea.Batch(loadArt(m.root), func() tea.Msg {
		catalog := buildRecommendedCatalog(hostRecommendedFacts())
		count := 0
		for _, s := range catalog.Steps {
			if s.Blocked == "" && s.Status != "installed" {
				count++
			}
		}
		return recommendationsMsg{count}
	})
}
func (m model) pageSize() int {
	n := m.height - 6
	if m.mobile || m.prefs.compact(m.width, m.height) {
		n = m.height - 4
	}
	if m.showSmallArt() {
		n -= 4
	}
	if m.section == -2 && !m.viewing {
		n--
	}
	return max(1, n)
}
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if a, ok := msg.(artMsg); ok {
		m.art, m.smallArt = a.text, a.small
		m.artBackend = ""
		if a.chafa {
			m.artBackend = "CHAFA"
		} else if a.text != "" {
			m.artBackend = "ASCII"
		}
		return m, nil
	}
	if m.native != nil {
		if key, ok := msg.(tea.KeyMsg); ok && m.native.running && (key.String() == "ctrl+c" || (!m.nativeOpen && key.String() == "q")) {
			m.notice = "Operação ativa; volte ao instalador para acompanhar."
			return m, nil
		}
		if m.nativeOpen || isNativeMsg(msg) {
			next, cmd, closed := m.native.update(msg)
			m.native = &next
			if closed {
				m.nativeOpen = false
				m.width, m.height = next.width, next.height
			}
			return m, cmd
		}
	}
	if m.workspace != nil {
		next, cmd, closed := m.workspace.update(msg)
		if closed {
			m.width, m.height = next.width, next.height
			m.workspace = nil
		} else {
			m.workspace = &next
		}
		return m, cmd
	}
	if m.monitor != nil {
		next, cmd, closed := m.monitor.update(msg)
		if closed {
			m.width, m.height = next.width, next.height
			m.monitor = nil
		} else {
			m.monitor = &next
		}
		return m, cmd
	}
	if m.darsh != nil {
		next, cmd, closed := m.darsh.update(msg)
		if closed {
			m.width, m.height = next.width, next.height
			m.darsh = nil
			m.viewing = false
			m.reportTitle = ""
		} else {
			m.darsh = &next
		}
		return m, cmd
	}
	if m.modules != nil {
		next, cmd, closed := m.modules.update(msg)
		if closed {
			m.width, m.height = next.width, next.height
			m.modules = nil
		} else {
			m.modules = &next
		}
		return m, cmd
	}
	switch v := msg.(type) {
	case recommendationsMsg:
		if v.count > 0 && m.notice == "" {
			m.notice = fmt.Sprintf("%d recomendações disponíveis no menu.", v.count)
		}
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
	case tea.MouseMsg:
		if m.busy || m.height < 4 || m.width < 16 {
			return m, nil
		}
		switch v.Button {
		case tea.MouseButtonWheelUp:
			if m.viewing {
				m.offset = max(0, m.offset-3)
			} else {
				m.cursor = max(0, m.cursor-3)
			}
		case tea.MouseButtonWheelDown:
			if m.viewing {
				m.offset = min(max(0, len(m.lines())-m.pageSize()), m.offset+3)
			} else {
				m.cursor = max(0, min(len(m.items)-1, m.cursor+3))
			}
		case tea.MouseButtonLeft:
			if v.Action == tea.MouseActionPress && !m.viewing {
				start := 3
				if m.mobile || m.prefs.compact(m.width, m.height) {
					start = 1
				}
				if m.showSmallArt() {
					start += 4
				}
				if m.section == -2 {
					start++
				}
				index := m.top + v.Y - start
				if v.X < m.menuWidth() && v.Y >= start && index < len(m.items) && index < m.top+m.pageSize() {
					m.cursor = index
					return m.Update(tea.KeyMsg{Type: tea.KeyEnter})
				}
			}
		}
	case result:
		m.busy = false
		m.output = v.text
		if v.err != nil {
			m.output += "\nErro: " + safeText(v.err.Error())
		}
	case exited:
		m.busy = false
		if v.err != nil {
			m.notice = "Processo encerrado: " + safeText(v.err.Error())
		} else {
			m.notice = "Processo concluído."
		}
	case tea.KeyMsg:
		key := v.String()
		if m.section == -2 && !m.viewing && !m.busy {
			switch key {
			case "esc":
				m.closePalette()
				return m, nil
			case "backspace":
				r := []rune(m.paletteInput)
				if len(r) > 0 {
					m.paletteInput = string(r[:len(r)-1])
					m.filterPalette()
				}
				return m, nil
			case " ":
				m.paletteInput += " "
				m.filterPalette()
				return m, nil
			case "enter", "up", "down", "pgup", "pgdown", "home", "end", "ctrl+c":
			default:
				if v.Type == tea.KeyRunes && len([]rune(m.paletteInput))+len(v.Runes) <= 120 {
					m.paletteInput += string(v.Runes)
					m.filterPalette()
				}
				return m, nil
			}
		}
		if key == "ctrl+c" || key == "q" {
			return m, tea.Quit
		}
		if m.busy {
			return m, nil
		}
		if m.height < 4 || m.width < 16 {
			return m, nil
		}
		if m.viewing {
			switch key {
			case "esc", "backspace":
				m.viewing = false
				m.output = ""
				m.reportTitle = ""
			case "home":
				m.offset = 0
			case "end":
				m.offset = max(0, len(m.lines())-m.pageSize())
			case "up", "k":
				m.offset = max(0, m.offset-1)
			case "down", "j":
				m.offset = min(max(0, len(m.lines())-m.pageSize()), m.offset+1)
			case "pgup":
				m.offset = max(0, m.offset-m.pageSize())
			case "pgdown":
				m.offset = min(max(0, len(m.lines())-m.pageSize()), m.offset+m.pageSize())
			case "s":
				if strings.Contains(m.reportTitle, "Darsh") {
					runner, cmd, err := newDarshRunner(m.root, "gruvbox", m.width, m.height, m.prefs)
					if err != nil {
						m.notice = err.Error()
						return m, nil
					}
					m.darsh = &runner
					m.viewing = false
					m.output = ""
					m.reportTitle = ""
					m.notice = ""
					return m, cmd
				}
			}
			return m, nil
		}
		switch key {
		case "/":
			if m.grouped && m.section != -2 {
				m.paletteOrigin, m.paletteCursor = m.section, m.cursor
				m.section = -2
				m.paletteInput = ""
				m.filterPalette()
				return m, nil
			}
		case "?":
			m.viewing = true
			m.reportTitle = "Ajuda"
			m.offset = 0
			m.output = dashboardHelp()
			return m, nil
		case "esc", "backspace":
			if m.grouped && m.section >= 0 {
				m.items = sectionRoutes(m.mobile)
				m.cursor, m.top = m.homeCursor, 0
				m.section = -1
				m.notice = ""
			}
		case "b":
			if m.prefs.Background == "terminal" {
				m.prefs.Background = "solid"
			} else {
				m.prefs.Background = "terminal"
			}
			m.notice = saveNotice(m.prefs)
		case "a":
			if m.prefs.Art == "off" {
				m.prefs.Art = "auto"
			} else {
				m.prefs.Art = "off"
			}
			m.notice = saveNotice(m.prefs)
		case "i":
			m.prefs.Icons = cycle(iconModes, m.prefs.iconMode())
			m.notice = saveNotice(m.prefs)
		case "t":
			m.prefs.Theme = nextTheme(m.prefs.Theme)
			m.notice = saveNotice(m.prefs)
		case "c":
			m.prefs.Layout = nextLayout(m.prefs.Layout)
			m.notice = saveNotice(m.prefs)
		case "home":
			m.cursor = 0
		case "end":
			m.cursor = max(0, len(m.items)-1)
		case "pgup":
			m.cursor = max(0, m.cursor-m.pageSize())
		case "pgdown":
			m.cursor = max(0, min(len(m.items)-1, m.cursor+m.pageSize()))
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = max(0, min(len(m.items)-1, m.cursor+1))
		case "enter":
			if len(m.items) == 0 {
				return m, nil
			}
			r := m.items[m.cursor]
			m.notice = ""
			if m.grouped && m.section == -1 {
				m.homeCursor = m.cursor
				m.section = m.cursor
				m.items = sections(m.mobile)[m.section].items
				m.cursor, m.top = 0, 0
				return m, nil
			}
			if r.file == "" && len(r.args) > 0 && (r.args[0] == "presets-all" || r.args[0] == "profiles-saved") {
				child := newModules(m.root, m.width, m.height)
				child.prefs = m.prefs
				child.openPresets = r.args[0] == "presets-all"
				child.openProfiles = r.args[0] == "profiles-saved"
				child.defaultPreset = true
				m.modules = &child
				return m, loadCatalog(m.root, "")
			}
			if r.file == "" && (len(r.args) == 0 || r.args[0] == "native-history") {
				if m.native == nil {
					s, e := suite.New(m.root)
					if e != nil {
						m.notice = e.Error()
						return m, nil
					}
					p := newNativePanel(s, m.width, m.height, m.prefs)
					p.root = m.root
					m.native = &p
				}
				m.native.width, m.native.height, m.native.prefs = m.width, m.height, m.prefs
				m.nativeOpen = true
				if len(r.args) > 0 && r.args[0] == "native-history" && !m.native.running && !m.native.busy {
					m.native.busy = true
					return m, m.native.historyCmd()
				}
				return m, nil
			}
			if r.file == "" && len(r.args) > 0 && r.args[0] == "workspace-native" {
				p := newWorkspacePanel(m.width, m.height, m.prefs)
				m.workspace = &p
				return m, p.load()
			}
			if r.file == "" && len(r.args) > 0 && r.args[0] == "suite-dependencies" {
				m.viewing = true
				m.reportTitle = r.title
				m.offset = 0
				m.output = dependencyReport().text
				return m, nil
			}
			if r.file == "" && len(r.args) > 0 && r.args[0] == "workspace-browsh" {
				cmd, e := workspaceToolCommand([]string{"browsh"})
				if e != nil {
					m.notice = safeText(e.Error())
					return m, nil
				}
				return m, tea.ExecProcess(cmd, func(err error) tea.Msg { return exited{err} })
			}
			if r.file == "" && len(r.args) > 0 && r.args[0] == "workspace-obsidian" {
				m.busy = true
				m.viewing = true
				m.reportTitle = r.title
				m.offset = 0
				return m, func() tea.Msg { return workspaceObsidianReport() }
			}
			if r.file == "" && len(r.args) > 0 && r.args[0] == "darsh-status" {
				m.busy = true
				m.viewing = true
				m.reportTitle = r.title
				m.offset = 0
				m.output = "Consultando Darsh..."
				return m, func() tea.Msg { return darshStatus(m.root) }
			}
			if r.file == "" && len(r.args) > 0 && r.args[0] == "darsh-embedded" {
				runner, cmd, err := newDarshRunner(m.root, "gruvbox", m.width, m.height, m.prefs)
				if err != nil {
					m.notice = err.Error()
					return m, nil
				}
				m.darsh = &runner
				m.busy = false
				m.notice = ""
				return m, cmd
			}
			if r.file == "" && len(r.args) > 0 && r.args[0] == "runs" {
				monitor := newRunMonitor(m.width, m.height, m.prefs)
				monitor.root = m.root
				m.monitor = &monitor
				return m, monitor.refresh()
			}
			if r.file == "" {
				child := newModules(m.root, m.width, m.height)
				child.prefs = m.prefs
				if len(r.args) > 0 && r.args[0] != "legacy-catalog" {
					child.kind = r.args[0]
				}
				child.defaultPreset = child.kind == ""
				m.modules = &child
				return m, loadCatalog(m.root, child.kind)
			}
			if r.interactive {
				m.notice = "Indisponível: interação ainda não migrada; nenhum terminal externo foi aberto."
				return m, nil
			}
			m.busy = true
			m.viewing = true
			m.reportTitle = r.title
			m.offset = 0
			m.output = "Consultando..."
			if r.file == "darfinos_control.py" && len(r.args) > 0 && r.args[0] == "xfce-look" {
				text, err := hostXfcePreview()
				if err != nil {
					return m, func() tea.Msg { return result{safeText(err.Error()), err} }
				}
				return m, func() tea.Msg { return result{text, nil} }
			}
			if r.file == "darfinos_control.py" && len(r.args) > 0 && (r.args[0] == "status" || r.args[0] == "--json") {
				home, _ := os.UserHomeDir()
				return m, func() tea.Msg {
					raw, _ := json.Marshal(buildControlStatus(home, exec.LookPath, hostReportRunner))
					return result{formatReport(route{args: []string{"status"}}, string(raw)), nil}
				}
			}
			if r.file == "darfinos_control.py" && len(r.args) > 0 && r.args[0] == "maintenance" {
				return m, func() tea.Msg { return result{formatReport(r, maintenanceReportJSON()), nil} }
			}
			if r.file == "darfinos_control.py" && len(r.args) > 0 && r.args[0] == "usage" {
				return m, func() tea.Msg { return result{formatReport(r, usageJSON(m.root)), nil} }
			}
			if r.file == "darfinos_suite.py" && len(r.args) == 1 {
				switch r.args[0] {
				case "doctor":
					return m, func() tea.Msg {
						return result{formatReport(r, suiteReportJSON(buildSystemReport(suite.Detect(context.Background()), hostReportRunner))), nil}
					}
				case "settings":
					return m, func() tea.Msg {
						return result{formatReport(r, suiteReportJSON(buildSettingsReport(suite.Detect(context.Background()), hostReportRunner))), nil}
					}
				}
			}
			return m, query(m.root, r)
		}
	}
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+m.pageSize() {
		m.top = m.cursor - m.pageSize() + 1
	}
	return m, nil
}

func (m model) lines() []string {
	var out []string
	width := max(1, m.width-2)
	for _, line := range strings.Split(strings.ReplaceAll(m.output, "\t", "  "), "\n") {
		// Lip Gloss measures terminal cells, including wide Unicode.
		out = append(out, strings.Split(lipgloss.NewStyle().Width(width).Render(line), "\n")...)
	}
	return out
}

func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(s)
}

func (m model) View() string { return paintSurface(m.rawView(), m.width, m.height, m.prefs) }
func (m model) rawView() string {
	if m.nativeOpen && m.native != nil {
		return m.native.view()
	}
	if m.workspace != nil {
		return m.workspace.view()
	}
	if m.darsh != nil {
		return m.darsh.view()
	}
	if m.monitor != nil {
		return m.monitor.view()
	}
	if m.modules != nil {
		return m.modules.view()
	}
	w := max(1, m.width)
	colors := paletteFor(m.prefs.Theme)
	title := colors.title()
	muted := colors.muted()
	selected := colors.selected()
	var b strings.Builder
	heading := "Suite"
	if m.section == -2 {
		heading = "Buscar ações"
	}
	if m.grouped && m.section >= 0 && m.section < len(sections(m.mobile)) {
		heading = sections(m.mobile)[m.section].title
	}
	if m.viewing && m.reportTitle != "" {
		heading = m.reportTitle
	}
	b.WriteString(title.Render(fit(m.prefs.iconPrefix("bolt")+"DarfinOS | "+heading, w)) + "\n")
	if m.height < 4 {
		return b.String() + fit("Amplie o terminal · q sair", w)
	}
	compact := m.mobile || m.prefs.compact(m.width, m.height)
	if !compact {
		subtitle := "Seu Arch, minhas regras."
		if m.grouped && m.section >= 0 {
			subtitle = "Suite / " + heading
		}
		b.WriteString(muted.Render(fit(subtitle, w)) + "\n\n")
	}
	if m.showSmallArt() {
		b.WriteString(m.smallArt + "\n")
	}
	if m.section == -2 && !m.viewing {
		b.WriteString(title.Render(fit("/ "+m.paletteInput+"▏", w)) + "\n")
	}
	if m.viewing {
		lines := m.lines()
		start := min(m.offset, max(0, len(lines)-m.pageSize()))
		for _, line := range lines[start:min(len(lines), start+m.pageSize())] {
			b.WriteString(fit(line, w) + "\n")
		}
	} else {
		start := min(m.top, max(0, len(m.items)-1))
		var menu strings.Builder
		menuWidth := m.menuWidth()
		for i := start; i < min(len(m.items), start+m.pageSize()); i++ {
			label := m.prefs.iconPrefix(routeIcon(m.items[i])) + m.items[i].title
			if m.grouped && m.section == -1 {
				label += "  ›"
			}
			if i == m.cursor {
				menu.WriteString(selected.Width(menuWidth).Render(fit(m.prefs.cursorPrefix(true)+label, menuWidth)) + "\n")
			} else {
				menu.WriteString(fit(m.prefs.cursorPrefix(false)+label, menuWidth) + "\n")
			}
		}
		if len(m.items) == 0 {
			menu.WriteString("Nenhuma ação encontrada.\n")
		}
		if m.splitMenu() {
			b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(menuWidth).Render(strings.TrimSuffix(menu.String(), "\n")), m.contextPane(w-menuWidth)) + "\n")
		} else {
			b.WriteString(menu.String())
		}
	}
	if !compact {
		b.WriteString("\n")
	}
	b.WriteString(muted.Render(fit(safeText(strings.ReplaceAll(m.notice, "\n", " ")), w)) + "\n")
	footer := "↑↓ Enter · / buscar · ? ajuda · Esc voltar · T/B/A/C/I · Q"
	if m.viewing {
		footer = "↑↓ rolar · Esc voltar · Q sair"
	}
	if w < 42 && !m.viewing {
		footer = "↑↓ Enter / ? Esc T B A Q"
	}
	if m.mobile && !m.viewing {
		// Keep Termux hints focused on navigation; Android keyboards and extra-keys consume space.
		footer = "↑↓ mover · Enter abrir · / busca · ? ajuda · Esc voltar"
	}
	if m.section == -2 && !m.viewing {
		footer = "Digite para buscar · Enter abrir · Esc voltar"
	}
	b.WriteString(muted.Render(fit(footer, w)))
	return b.String()
}

func rootIndependentCommand(args []string) bool {
	if len(args) == 1 && args[0] == "doctor" {
		return true
	}
	if len(args) == 2 && args[0] == "suite" && args[1] == "settings" {
		return true
	}
	return len(args) > 1 && args[0] == "performance" &&
		(args[1] == "list" || args[1] == "plan")
}

func run(args []string) int {
	if len(args) > 0 && (args[0] == "--help" || args[0] == "help") {
		fmt.Println("darfinos [install|doctor|status|maintenance|usage|snapshot|suite|indie|control|recommended|performance|services|ui|update|upgrade|completion|integrate|darsh|workspace|obsidian|native|packages|labs|tui] [argumentos]\ninstall abre o instalador Go/Bubble Tea; update atualiza somente o app; upgrade planeja a atualização do Arch. Use darfinos <comando> --help para detalhes.\nSem argumentos: abre o dashboard Bubble Tea.")
		return 0
	}
	if os.Geteuid() == 0 {
		fmt.Fprintln(os.Stderr, "Execute como usuário normal, sem sudo.")
		return 1
	}
	if len(args) > 0 && args[0] == "upgrade" {
		return upgradeCLI(args[1:])
	}
	if len(args) > 0 && args[0] == "maintenance" {
		return maintenanceCLI(args[1:])
	}
	if len(args) == 1 && args[0] == "usage" {
		backend, _ := backendRoot()
		fmt.Println(usageJSON(backend))
		return 0
	}
	if len(args) == 1 && args[0] == "snapshot" {
		fmt.Println(snapshotStatusJSON())
		return 0
	}
	if len(args) > 0 && args[0] == "completion" {
		return completionCLI(args[1:])
	}
	// These read-only/native commands do not need the legacy Python backend.
	// Keep them usable from a standalone Go installation.
	if rootIndependentCommand(args) {
		switch args[0] {
		case "doctor":
			jsonReport(buildSystemReport(suite.Detect(context.Background()), hostReportRunner))
			return 0
		case "suite":
			jsonReport(buildSettingsReport(suite.Detect(context.Background()), hostReportRunner))
			return 0
		case "performance":
			return performanceCLI(args[1:])
		}
	}
	if len(args) > 0 && args[0] == "ui" {
		return uiCLI(args[1:])
	}
	if len(args) > 0 && args[0] == "packages" {
		return packagesCLI(args[1:])
	}
	if len(args) > 0 && args[0] == "services" {
		return servicesCLI(args[1:])
	}
	if len(args) > 0 && args[0] == "workspace" {
		return workspaceCLI(args[1:])
	}
	root, err := backendRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if len(args) == 1 && args[0] == "status" {
		args = []string{"control", "status", "--json"}
	}
	if len(args) > 0 && args[0] == "darsh" {
		return darshCLI(root, args[1:])
	}
	if len(args) > 0 && args[0] == "update" {
		if _, e := exec.LookPath("python3"); e != nil {
			fmt.Fprintln(os.Stderr, "Python 3 é necessário para o atualizador autenticado.")
			return 1
		}
		return updateCLI(root, args[1:])
	}
	if len(args) > 0 && args[0] == "labs" {
		return labsCLI(root, args[1:])
	}
	if _, err = exec.LookPath("python3"); err != nil {
		fmt.Fprintln(os.Stderr, "Python 3 é necessário para o backend.")
		return 1
	}
	if len(args) > 0 && args[0] == "native" {
		s, e := suite.New(root)
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			return 1
		}
		return nativeCLI(root, s, args[1:])
	}
	if len(args) == 1 && (args[0] == "tui" || args[0] == "install") {
		mobile := isMobile()
		_, err = tea.NewProgram(model{root: root, items: sections(mobile)[0].items, grouped: true, mobile: mobile, section: 0, width: 80, height: 24, prefs: loadPrefs()}, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	if len(args) > 0 {
		if !legacyCLIAllowed(args) {
			fmt.Fprintln(os.Stderr, "Operação ainda indisponível no motor nativo; use darfinos native help.")
			return 2
		}
		var r route
		switch args[0] {
		case "palette":
			if len(args) != 2 {
				fmt.Fprintln(os.Stderr, "use: darfinos palette IMAGEM")
				return 2
			}
			colors, err := hostPalette(args[1])
			if err != nil {
				fmt.Fprintln(os.Stderr, "DarfinOS:", err)
				return 2
			}
			raw, err := json.Marshal(colors)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			fmt.Println(string(raw))
			return 0
		case "obsidian":
			r = route{"", "darfinos_workspace.py", append([]string{"obsidian"}, args[1:]...), true}
		case "integrate":
			r = route{"", "darfinos_integration.py", args[1:], true}
		case "performance":
			r = route{"", "darfinos_profiles.py", args[1:], true}
		case "recommended":
			r = route{"", "darfinos_recommended.py", args[1:], true}
		case "doctor":
			r = route{"", "darfinos_suite.py", []string{"doctor"}, false}
		case "suite":
			r = route{"", "darfinos_suite.py", args[1:], true}
		case "indie":
			r = route{"", "darfinos_indie.py", args[1:], true}
		case "control":
			r = route{"", "darfinos_control.py", args[1:], true}
		default:
			fmt.Fprintln(os.Stderr, "Comando desconhecido. Use darfinos --help.")
			return 2
		}
		if args[0] == "doctor" && len(args) > 1 {
			fmt.Fprintln(os.Stderr, "doctor não recebe argumentos")
			return 2
		}
		if args[0] == "control" && len(args) == 2 && args[1] == "snapshot" {
			fmt.Println(snapshotStatusJSON())
			return 0
		}
		if args[0] == "control" && len(args) >= 2 && args[1] == "status" {
			home, _ := os.UserHomeDir()
			jsonReport(buildControlStatus(home, exec.LookPath, hostReportRunner))
			return 0
		}
		if args[0] == "control" && len(args) == 2 && args[1] == "xfce-look" {
			text, err := hostXfcePreview()
			if err != nil {
				fmt.Fprintln(os.Stderr, "DarfinOS:", err)
				return 2
			}
			fmt.Println(text)
			return 0
		}
		if args[0] == "control" && len(args) == 2 && args[1] == "usage" {
			fmt.Println(usageJSON(root))
			return 0
		}
		if args[0] == "control" && len(args) == 2 && args[1] == "maintenance" {
			fmt.Println(maintenanceReportJSON())
			return 0
		}
		cmd := command(root, r)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			if e, ok := err.(*exec.ExitError); ok && e.ExitCode() >= 0 {
				return e.ExitCode()
			}
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	notice := ""
	if os.Getenv("DARFINOS_AUTO_UPDATE") == "1" && os.Getenv("DARFINOS_UPDATE_RESTART") != "1" && os.Getenv("DARFINOS_NO_UPDATE") != "1" {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		update := exec.CommandContext(ctx, "python3", filepath.Join(root, "darfinos_update.py"), "startup")
		update.Dir = root
		raw, e := update.Output()
		cancel()
		if e == nil {
			var state struct {
				Message string
				Restart string
			}
			if json.Unmarshal(raw, &state) == nil {
				notice = safeText(state.Message)
				if trustedRestart(state.Restart) {
					next := exec.Command(state.Restart)
					next.Env = append(os.Environ(), "DARFINOS_UPDATE_RESTART=1")
					next.Stdin, next.Stdout, next.Stderr = os.Stdin, os.Stdout, os.Stderr
					if e := next.Run(); e == nil {
						return 0
					} else if x, ok := e.(*exec.ExitError); ok {
						return x.ExitCode()
					}
					notice = "Não foi possível reiniciar a nova versão; use darfinos update rollback."
				}
			}
		}
	}
	_, err = tea.NewProgram(model{root: root, items: sectionRoutes(isMobile()), grouped: true, mobile: isMobile(), section: -1, width: 80, height: 24, notice: notice, prefs: loadPrefs()}, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// trustedRestart accepts only the current executable or a DarfinOS-managed
// version binary owned by this user with no symlinks or group/world write bits.
func trustedRestart(path string) bool {
	if path == "" || !filepath.IsAbs(path) || filepath.Base(path) != "darfinos" {
		return false
	}
	clean := filepath.Clean(path)
	current, err := os.Executable()
	if err == nil {
		if resolved, err := filepath.EvalSymlinks(current); err == nil && clean == resolved {
			return true
		}
		if clean == current {
			return true
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	versions := filepath.Join(home, ".local/share/darfinos-app/versions") + string(os.PathSeparator)
	if !strings.HasPrefix(clean, versions) {
		return false
	}
	parent := home
	for _, part := range strings.Split(strings.TrimPrefix(clean, parent+string(os.PathSeparator)), string(os.PathSeparator)) {
		parent = filepath.Join(parent, part)
		info, err := os.Lstat(parent)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	info, err := os.Lstat(clean)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 {
		return false
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		return false
	}
	return true
}

func main() { _ = os.Setenv("PYTHONDONTWRITEBYTECODE", "1"); os.Exit(run(os.Args[1:])) }
