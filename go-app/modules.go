package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/transactions"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type moduleStep struct {
	ID, Title, Description, Group, Blocked, Warning, Status string
	Dependencies, Packages                                  []string
}
type moduleCatalog struct {
	Schema       int
	Distribution string
	Steps        []moduleStep
	Presets      map[string][]string
	PresetInfo   map[string]struct {
		Description, Blocked string
		Declared             []string
	}
	DefaultPreset string
	Note          string
}
type modulePlan struct {
	NativeSuite                       *suite.Plan `json:"-"`
	Schema                            int
	Distribution, Token, Note         string
	Requested, Steps, Added, Commands []string
	Denied                            string
	Warnings                          map[string]string
	Packages                          map[string][]string
	Native                            *packages.Plan `json:"-"`
}
type catalogMsg struct {
	catalog moduleCatalog
	err     error
}
type planMsg struct {
	plan modulePlan
	err  error
}
type moduleExit struct{ err error }
type auditResult struct {
	text string
	err  error
}
type userApplyResult struct {
	text string
	err  error
}
type systemReviewResult struct {
	frame transactions.SystemReviewFrame
	err   error
}

func bridge(root string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", append([]string{"darfinos_go_bridge.py"}, args...)...)
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("%w: %s", err, safeText(string(e.Stderr)))
		}
		return nil, err
	}
	if len(raw) > 4*1024*1024 {
		return nil, fmt.Errorf("resposta muito grande")
	}
	return raw, nil
}
func loadModules(root string) tea.Cmd       { return loadCatalog(root, "") }
func loadCatalog(root, kind string) tea.Cmd { return loadCatalogQuery(root, kind, "") }
func loadCatalogQuery(root, kind, search string) tea.Cmd {
	return func() tea.Msg {
		if isPackageKind(kind) {
			return nativePackageCatalog(kind, search)
		}
		if kind == "darsh-launcher" {
			return catalogMsg{catalog: darshLauncherCatalog(root)}
		}
		if kind == "services" {
			return nativeServicesCatalog()
		}
		if kind == "performance" {
			return nativePerformanceCatalog()
		}
		if kind == "styles" {
			return nativeStylesCatalog(root)
		}
		if kind == "style-undo" {
			return nativeStyleUndoCatalog(root)
		}
		if kind == "style-file-undo" {
			home, e := os.UserHomeDir()
			if e != nil {
				return catalogMsg{err: e}
			}
			return catalogMsg{buildStyleFileUndoCatalog(home, suite.Detect(context.Background()), os.ReadFile, hostStyleRunList), nil}
		}
		if kind == "recommended" {
			c := buildRecommendedCatalog(hostRecommendedFacts())
			return catalogMsg{c, nil}
		}
		if kind == "workspace" {
			return catalogMsg{buildWorkspaceCatalog(suite.Detect(context.Background()), exec.LookPath), nil}
		}
		if kind == "indie" {
			data, e := hostIndieCatalog(root)
			if e != nil {
				return catalogMsg{err: e}
			}
			return catalogMsg{buildIndieCatalog(data, suite.Detect(context.Background()), hostInstalledNames()), nil}
		}
		if kind == "desktop" || kind == "setup" {
			entries, e := hostSuiteProfiles(root, kind)
			if e != nil {
				return catalogMsg{err: e}
			}
			return catalogMsg{buildProfileCatalog(kind, entries, suite.Detect(context.Background()), hostInstalledNames()), nil}
		}
		if kind == "repository" {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			catalog, e := packages.New().Search(ctx, packages.Install, search)
			if e != nil {
				return catalogMsg{err: e}
			}
			return catalogMsg{buildRepositoryCatalog(catalog, search), nil}
		}
		if kind == "labs" {
			entries, e := hostLabs(root)
			if e != nil {
				return catalogMsg{err: e}
			}
			return catalogMsg{buildLabsCatalog(entries, suite.Detect(context.Background())), nil}
		}
		var c moduleCatalog
		args := []string{"catalog"}
		if kind != "" {
			args = []string{"store-catalog", kind}
		}
		if kind == "repository" {
			args = append(args, "--query", search)
		}
		if kind == "labs" {
			args = []string{"labs-catalog"}
		}
		raw, err := bridge(root, args...)
		if err == nil {
			err = json.Unmarshal(raw, &c)
		}
		if err == nil && (c.Schema != 1 || (len(c.Steps) == 0 && kind != "repository" && kind != "style-undo" && kind != "style-file-undo")) {
			err = fmt.Errorf("catálogo incompatível")
		}
		return catalogMsg{c, err}
	}
}
func requestPlan(root string, ids []string) tea.Cmd { return requestCatalogPlan(root, "", ids) }
func requestCatalogPlan(root, kind string, ids []string) tea.Cmd {
	return func() tea.Msg {
		if isPackageKind(kind) {
			return nativePackagePlan(kind, ids)
		}
		if kind == "darsh-launcher" {
			p, e := darshLauncherPlan(root, ids)
			return planMsg{p, e}
		}
		if kind == "services" {
			return nativeServicePlan(ids)
		}
		if kind == "performance" {
			return nativePerformancePlan(ids)
		}
		if kind == "styles" && len(ids) == 1 && nativeStyleProfile(ids[0]) {
			return nativeStylePlan(root, ids)
		}
		if kind == "style-undo" && len(ids) == 1 && strings.HasPrefix(ids[0], "native:") {
			return nativeStyleUndoPlan(root, ids[0])
		}
		if kind == "style-file-undo" {
			home, e := os.UserHomeDir()
			if e != nil {
				return planMsg{err: e}
			}
			p, e := buildStyleFileUndoPlan(home, suite.Detect(context.Background()), ids, os.ReadFile, hostStyleRunList)
			return planMsg{p, e}
		}
		if kind == "recommended" {
			p, e := buildRecommendedPlan(hostRecommendedFacts(), ids)
			return planMsg{p, e}
		}
		if kind == "workspace" {
			p, e := buildWorkspacePlan(ids, suite.Detect(context.Background()), exec.LookPath)
			return planMsg{p, e}
		}
		if kind == "indie" {
			data, e := hostIndieCatalog(root)
			if e != nil {
				return planMsg{err: e}
			}
			p, e := buildIndiePlan(data, ids)
			return planMsg{p, e}
		}
		if kind == "desktop" || kind == "setup" {
			entries, e := hostSuiteProfiles(root, kind)
			if e != nil {
				return planMsg{err: e}
			}
			p, e := buildProfilePlan(kind, entries, ids, suite.Detect(context.Background()))
			return planMsg{p, e}
		}
		if kind == "repository" {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			catalog, e := packages.New().Search(ctx, packages.Install, "")
			if e != nil {
				return planMsg{err: e}
			}
			p, e := buildRepositoryPlan(catalog, ids)
			return planMsg{p, e}
		}
		if kind == "labs" {
			entries, e := hostLabs(root)
			if e != nil {
				return planMsg{err: e}
			}
			p, e := buildLabsPlan(entries, ids, suite.Detect(context.Background()))
			return planMsg{p, e}
		}
		var p modulePlan
		args := []string{"plan"}
		if kind != "" {
			args = []string{"store-plan", kind}
		}
		if kind == "labs" {
			args = []string{"labs-plan"}
		}
		raw, err := bridge(root, append(args, ids...)...)
		if err == nil {
			err = json.Unmarshal(raw, &p)
		}
		if err == nil && (p.Schema != 1 || p.Token == "" || len(p.Steps) == 0) {
			err = fmt.Errorf("plano incompatível")
		}
		return planMsg{p, err}
	}
}

type moduleModel struct {
	root                                                 string
	width, height, cursor, top, offset                   int
	catalog                                              moduleCatalog
	selected                                             map[string]bool
	search, notice, detail, kind, group                  string
	statusFilter                                         int
	editing, onlySelected, busy, showBlocked             bool
	plan                                                 *modulePlan
	prefs                                                uiPrefs
	defaultPreset, presetMenu, openPresets, openProfiles bool
	presetIndex                                          int
	userConfirm, userRunning                             bool
	profileMode, profileName                             string
	profileRows                                          []profileEntry
	profileIndex                                         int
	profileDelete                                        bool
	txRunner                                             *transactions.Runner // nil in production until authorization is homologated
	tx                                                   *transactionPanel
	reviewCancel                                         context.CancelFunc
	install                                              *installRunner
	installConfirm                                       bool
}

func newModules(root string, w, h int) moduleModel {
	return moduleModel{root: root, width: w, height: h, selected: map[string]bool{}, busy: true, notice: "Carregando módulos..."}
}
func (m moduleModel) visible() []moduleStep {
	var out []moduleStep
	q := strings.ToLower(strings.TrimSpace(m.search))
	for _, s := range m.catalog.Steps {
		if m.onlySelected && !m.selected[s.ID] {
			continue
		}
		if m.kind == "" && s.Blocked != "" && !m.showBlocked {
			continue
		}
		if m.group != "" && s.Group != m.group {
			continue
		}
		if m.statusFilter == 1 && s.Status != "installed" {
			continue
		}
		if m.statusFilter == 2 && (s.Blocked != "" || s.Status == "installed") {
			continue
		}
		if strings.Contains(strings.ToLower(s.ID+" "+s.Title+" "+s.Description+" "+s.Group+" "+strings.Join(s.Packages, " ")), q) {
			out = append(out, s)
		}
	}
	return out
}
func (m moduleModel) groups() []string {
	set := map[string]bool{}
	for _, s := range m.catalog.Steps {
		if s.Group != "" {
			set[s.Group] = true
		}
	}
	out := []string{}
	for g := range set {
		out = append(out, g)
	}
	sort.Strings(out)
	return append([]string{""}, out...)
}
func (m moduleModel) ids() []string {
	var ids []string
	for id, yes := range m.selected {
		if yes {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
func (m moduleModel) page() int {
	if m.prefs.compact(m.width, m.height) {
		return max(1, m.height-5)
	}
	return max(1, m.height-7)
}
func (m *moduleModel) clamp() {
	m.cursor = min(max(0, m.cursor), max(0, len(m.visible())-1))
	m.top = min(m.top, m.cursor)
	if m.cursor >= m.top+m.page() {
		m.top = m.cursor - m.page() + 1
	}
}
func (m moduleModel) update(msg tea.Msg) (moduleModel, tea.Cmd, bool) {
	if m.install != nil {
		next, cmd, closed := m.install.update(msg)
		m.width, m.height = next.width, next.height
		if closed {
			m.install = nil
			m.plan = nil
			m.installConfirm = false
			m.busy = true
			m.notice = "Instalação encerrada; atualizando inventário..."
			return m, loadCatalogQuery(m.root, m.kind, m.search), false
		}
		m.install = &next
		return m, cmd, false
	}
	if m.tx != nil {
		next, cmd, closed := m.tx.update(msg)
		m.width, m.height = next.width, next.height
		if closed {
			m.tx = nil
			m.plan = nil
			m.offset = 0
			m.busy = true
			m.notice = "Atualizando inventário..."
			return m, loadCatalogQuery(m.root, m.kind, m.search), false
		}
		m.tx = &next
		return m, cmd, false
	}
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
	case tea.MouseMsg:
		if m.presetMenu && !m.busy && m.height >= 5 {
			if v.Button == tea.MouseButtonLeft && v.Action == tea.MouseActionPress && m.prefs.compact(m.width, m.height) && v.Y == len(strings.Split(m.view(), "\n"))-1 {
				if key, ok := m.touchKey(v.X); ok {
					return m.update(key)
				}
			}
			names := m.presetNames()
			if v.Button == tea.MouseButtonWheelUp {
				m.presetIndex = max(0, m.presetIndex-1)
			}
			if v.Button == tea.MouseButtonWheelDown {
				m.presetIndex = max(0, min(len(names)-1, m.presetIndex+1))
			}
			if v.Button == tea.MouseButtonLeft && v.Action == tea.MouseActionPress && v.Y >= 3 && v.Y < 3+m.page() {
				idx := max(0, m.presetIndex-m.page()+1) + v.Y - 3
				if idx < len(names) {
					m.presetIndex = idx
					return m.update(tea.KeyMsg{Type: tea.KeyEnter})
				}
			}
			return m, nil, false
		}
		if m.busy || m.editing || m.profileMode != "" || m.height < 5 || m.width < 16 {
			return m, nil, false
		}
		if v.Action == tea.MouseActionPress && v.Button == tea.MouseButtonLeft && m.prefs.compact(m.width, m.height) && v.Y == len(strings.Split(m.view(), "\n"))-1 {
			if key, ok := m.touchKey(v.X); ok {
				return m.update(key)
			}
			return m, nil, false
		}
		switch v.Button {
		case tea.MouseButtonWheelUp:
			if m.plan != nil || m.detail != "" {
				m.offset = max(0, m.offset-3)
			} else {
				m.cursor -= 3
			}
		case tea.MouseButtonWheelDown:
			if m.plan != nil || m.detail != "" {
				m.offset = min(max(0, len(m.detailLines())-m.page()), m.offset+3)
			} else {
				m.cursor += 3
			}
		case tea.MouseButtonLeft:
			if v.Action == tea.MouseActionPress && m.plan == nil && m.detail == "" && v.Y >= 3 && v.X < m.listWidth() {
				index := m.top + v.Y - 3
				if index < len(m.visible()) && index < m.top+m.page() {
					m.cursor = index
					return m.update(tea.KeyMsg{Type: tea.KeySpace})
				}
			}
		}
	case catalogMsg:
		m.busy = false
		if v.err != nil {
			m.notice = v.err.Error()
			m.catalog = moduleCatalog{}
			if !isPackageKind(m.kind) {
				m.selected = map[string]bool{}
			}
		} else {
			m.catalog = v.catalog
			if m.defaultPreset {
				m.choosePreset(v.catalog.DefaultPreset)
				m.defaultPreset = false
			}
			if m.openPresets {
				m.presetMenu = true
				m.openPresets = false
			}
			if m.openProfiles {
				m.openProfiles = false
				m.openProfileList()
			}
			if m.notice == "Carregando módulos..." || m.notice == "Atualizando inventário..." || m.notice == "Consultando índice local..." {
				m.notice = v.catalog.Note
			}
		}
	case planMsg:
		m.busy = false
		m.notice = ""
		m.userConfirm = false
		m.installConfirm = false
		if v.err != nil {
			m.notice = v.err.Error()
		} else {
			m.plan = &v.plan
			m.offset = 0
		}
	case auditResult:
		m.busy = false
		m.offset = 0
		m.detail = safeText(v.text)
		if v.err != nil {
			m.notice = v.err.Error()
		} else {
			m.notice = "Auditoria parcial; não comprova conclusão da etapa."
		}
	case userApplyResult:
		m.busy, m.userRunning, m.userConfirm = false, false, false
		m.plan = nil
		m.offset = 0
		m.detail = safeText(v.text)
		if v.err != nil {
			m.detail += "\n" + safeText(v.err.Error())
			m.notice = "Resultado não confirmado; revise o histórico antes de repetir."
		} else {
			m.notice = "Operação concluída; R atualiza inventário."
		}
	case systemReviewResult:
		if m.reviewCancel != nil {
			m.reviewCancel()
			m.reviewCancel = nil
		}
		m.busy = false
		if v.err != nil {
			m.notice = transactions.SafeDiagnostic(v.err)
		} else {
			m.notice = "Prévia revalidada por Polkit; nenhuma execução autorizada."
		}
	case moduleExit:
		m.busy = false
		m.plan = nil
		m.offset = 0
		if v.err != nil {
			m.notice = v.err.Error()
		} else {
			m.notice = "Processo encerrado; revise o inventário atualizado."
		}
		m.busy = true
		m.selected = map[string]bool{}
		return m, loadCatalogQuery(m.root, m.kind, m.search), false
	case tea.KeyMsg:
		k := v.String()
		if m.userRunning {
			return m, nil, false
		}
		if m.reviewCancel != nil && (k == "ctrl+c" || k == "esc") {
			m.reviewCancel()
			m.notice = "Cancelando consulta autorizada..."
			return m, nil, false
		}
		if k == "ctrl+c" {
			return m, tea.Quit, false
		}
		if m.busy {
			return m, nil, false
		}
		if m.height < 5 || m.width < 16 {
			if k == "esc" || k == "q" {
				return m, nil, true
			}
			return m, nil, false
		}
		if m.profileMode != "" {
			if m.width >= 24 && m.height >= 8 || k == "esc" {
				m.profileKey(v)
			}
			return m, nil, false
		}
		if m.presetMenu {
			names := m.presetNames()
			switch k {
			case "esc", "backspace", "q":
				m.presetMenu = false
			case "up", "k":
				m.presetIndex = max(0, m.presetIndex-1)
			case "down", "j":
				m.presetIndex = max(0, min(len(names)-1, m.presetIndex+1))
			case "i":
				if len(names) > 0 {
					m.detail = m.presetDetails(names[m.presetIndex])
					m.offset = 0
					m.presetMenu = false
				}
			case "d":
				if len(names) > 0 {
					m.detail = m.comparePreset(names[m.presetIndex])
					m.offset = 0
					m.presetMenu = false
				}
			case "enter":
				if len(names) > 0 {
					name := names[m.presetIndex]
					if m.catalog.PresetInfo[name].Blocked != "" {
						m.notice = m.catalog.PresetInfo[name].Blocked
					} else {
						m.choosePreset(name)
						m.presetMenu = false
					}
				}
			}
		} else if m.editing {
			switch k {
			case "esc":
				m.editing = false
			case "enter":
				m.editing = false
				if m.kind == "repository" || isPackageKind(m.kind) {
					m.busy = true
					if !isPackageKind(m.kind) {
						m.selected = map[string]bool{}
					}
					m.group = ""
					m.onlySelected = false
					m.notice = "Consultando índice local..."
					return m, loadCatalogQuery(m.root, m.kind, m.search), false
				}
			case " ":
				if len(m.search) < 200 {
					m.search += " "
				}
			case "backspace":
				if len(m.search) > 0 {
					_, n := utf8.DecodeLastRuneInString(m.search)
					m.search = m.search[:len(m.search)-n]
				}
			default:
				if v.Type == tea.KeyRunes && len(m.search) < 200 {
					m.search += string(v.Runes)
				}
			}
			m.cursor, m.top = 0, 0
		} else if m.plan != nil || m.detail != "" {
			switch k {
			case "esc", "backspace":
				m.plan = nil
				m.detail = ""
				m.offset = 0
				m.userConfirm = false
				m.installConfirm = false
			case "up", "k":
				m.offset = max(0, m.offset-1)
			case "down", "j":
				m.offset = min(max(0, len(m.detailLines())-m.page()), m.offset+1)
			case "pgup":
				m.offset = max(0, m.offset-m.page())
			case "pgdown":
				m.offset = min(max(0, len(m.detailLines())-m.page()), m.offset+m.page())
			case "end":
				m.offset = max(0, len(m.detailLines())-m.page())
			case "h":
				if isPackageKind(m.kind) && m.plan != nil && m.plan.Native != nil && m.txRunner == nil {
					if m.width < 24 || m.height < 6 || m.offset < max(0, len(m.detailLines())-m.page()) {
						m.notice = "Leia a prévia até o final (End)."
						return m, nil, false
					}
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
					m.reviewCancel = cancel
					m.busy = true
					m.notice = "Autorização externa para revalidar prévia; Esc cancela."
					p := *m.plan.Native
					return m, func() tea.Msg { f, e := transactions.AuthorizeSystemReview(ctx, p); return systemReviewResult{f, e} }, false
				}
			case "a":
				if m.plan != nil && isUserApply(m.kind) && m.plan.Denied == "" && m.width >= 24 && m.height >= 6 {
					if m.offset < max(0, len(m.detailLines())-m.page()) {
						m.notice = "Leia a prévia até o final (End)."
					} else {
						m.userConfirm = true
						m.notice = "Enter confirma a alteração de arquivos do usuário; Esc cancela."
					}
				}
			case "x":
				if m.plan != nil && m.kind == "" && m.plan.Denied == "" && m.width >= 24 && m.height >= 6 {
					if m.offset < max(0, len(m.detailLines())-m.page()) {
						m.notice = "Leia a prévia até o final (End)."
					} else {
						m.installConfirm = true
						m.notice = "Enter executa as etapas revisadas pelo backend legado; Esc cancela."
					}
				}
			case "enter":
				if m.plan != nil {
					if isUserApply(m.kind) && m.userConfirm && m.plan.Denied == "" && m.width >= 24 && m.height >= 6 && m.offset >= max(0, len(m.detailLines())-m.page()) {
						m.userRunning, m.busy = true, true
						m.notice = "Aplicando arquivos revisados; aguardando resultado."
						return m, applyUser(m.root, m.kind, *m.plan), false
					}
					if isPackageKind(m.kind) && m.txRunner != nil && m.plan.Native != nil {
						p, cmd := beginTransaction(m.txRunner, *m.plan.Native, m.width, m.height, m.prefs)
						m.tx = &p
						return m, cmd, false
					}
					if m.kind == "" && m.installConfirm && m.plan.Denied == "" {
						runner, cmd, err := beginInstall(m.root, m.plan.Steps, m.width, m.height, m.prefs)
						if err != nil {
							m.notice = err.Error()
							return m, nil, false
						}
						m.install = &runner
						m.busy = false
						m.notice = "Execução acompanhada pelo Go; Ctrl+C interrompe o grupo."
						return m, cmd, false
					}
					if m.plan.Denied != "" {
						m.notice = m.plan.Denied
						return m, nil, false
					}
					if isPackageKind(m.kind) {
						m.notice = "Executor de pacotes não homologado; nenhuma alteração executada."
					} else {
						m.notice = "Indisponível nesta fatia: plano legado somente leitura. Use Instalador / presets nativos."
					}
					return m, nil, false
				}
			}
		} else {
			rows := m.visible()
			switch k {
			case "esc", "q", "ctrl+c":
				return m, nil, true
			case "/":
				m.editing = true
			case "?":
				m.detail = "CONTROLES\nEspaço: marcar módulo\nEnter: prévia\nNa prévia: X habilita execução (após ler até o fim) · Enter confirma\nO: presets · I: detalhes · D: comparar (em presets)\nV: salvar seleção · L: carregar perfil (no instalador)\nE: auditoria da seleção · F: estado · B: bloqueados\nTab: grupos · S: selecionados · N: limpar\n/: buscar · R: atualizar · Esc: voltar"
				m.offset = 0
			case "v":
				if m.kind == "" && len(m.ids()) > 0 && m.width >= 24 && m.height >= 8 {
					m.profileMode = "save"
					m.profileName = ""
					m.notice = ""
				}
			case "l":
				if m.kind == "" {
					m.openProfileList()
				}
			case "e":
				if m.kind == "" && len(m.ids()) > 0 {
					m.busy = true
					m.notice = "Auditando seleção..."
					return m, auditSelection(m.root, m.ids()), false
				}
			case "b":
				if m.kind == "" {
					m.showBlocked = !m.showBlocked
					m.cursor, m.top = 0, 0
				}
			case "n":
				m.selected = map[string]bool{}
				m.notice = "Seleção limpa."
			case "s":
				m.onlySelected = !m.onlySelected
				m.cursor, m.top = 0, 0
			case "home":
				m.cursor = 0
			case "end":
				m.cursor = len(rows) - 1
			case "up", "k":
				m.cursor--
			case "down", "j":
				m.cursor++
			case "pgup":
				m.cursor -= m.page()
			case "pgdown":
				m.cursor += m.page()
			case "r":
				m.busy = true
				m.notice = "Atualizando inventário..."
				return m, loadCatalogQuery(m.root, m.kind, m.search), false
			case "o":
				if m.kind == "" && len(m.catalog.Presets) > 0 {
					m.presetMenu = true
					m.presetIndex = 0
				}
			case "tab":
				groups := m.groups()
				for i, g := range groups {
					if g == m.group {
						m.group = groups[(i+1)%len(groups)]
						break
					}
				}
				m.cursor, m.top = 0, 0
			case "f":
				{
					m.statusFilter = (m.statusFilter + 1) % 3
					m.cursor, m.top = 0, 0
				}
			case " ":
				if len(rows) > 0 {
					step := rows[m.cursor]
					if step.Blocked != "" {
						m.notice = step.Blocked
					} else {
						was := m.selected[step.ID]
						if m.kind == "performance" || m.kind == "styles" || m.kind == "style-undo" || m.kind == "style-file-undo" || m.kind == "services" || m.kind == "darsh-launcher" {
							m.selected = map[string]bool{}
						}
						m.selected[step.ID] = !was
						m.notice = ""
					}
				}
			case "i":
				if len(rows) > 0 {
					s := rows[m.cursor]
					m.detail = s.Title + " [" + s.ID + "]\n" + s.Description + "\nEstado: " + statusLabel(s.Status) + "\nGrupo: " + s.Group + "\nDependências: " + strings.Join(s.Dependencies, ", ") + "\nBloqueio: " + s.Blocked + "\nAviso: " + s.Warning + "\nPacotes (prévia parcial):\n" + strings.Join(s.Packages, "\n")
					m.offset = 0
				}
			case "u":
				if m.kind == "native-packages" {
					if len(m.ids()) > 0 {
						m.notice = "Limpe a seleção (N) antes de planejar apenas a atualização."
						return m, nil, false
					}
					m.busy = true
					m.notice = "Calculando atualização integral..."
					return m, requestCatalogPlan(m.root, m.kind, []string{"@upgrade"}), false
				}
			case "enter", "p":
				ids := m.ids()
				if len(ids) == 0 {
					m.notice = "Selecione ao menos um módulo com Espaço."
				} else {
					m.busy = true
					m.notice = "Calculando plano..."
					return m, requestCatalogPlan(m.root, m.kind, ids), false
				}
			}
		}
	}
	m.clamp()
	return m, nil, false
}
func (m moduleModel) detailLines() []string {
	s := m.detail
	if m.plan != nil {
		p := m.plan
		var b strings.Builder
		label := "Prévia de módulos"
		if isPackageKind(m.kind) {
			label = "Prévia nativa de pacotes"
		}
		scope := "Revisão: X habilita a execução pelo backend legado."
		if isUserApply(m.kind) {
			scope = "Apenas arquivos do usuário · revisão e recuperação."
		}
		fmt.Fprintf(&b, "%s%s · %s\n%s\n%s\nDependências adicionadas: %s\n", m.prefs.iconPrefix("clipboard"), label, p.Distribution, scope, p.Note, strings.Join(p.Added, ", "))
		for _, id := range p.Steps {
			fmt.Fprintf(&b, "\n• %s\n", id)
			if warning := p.Warnings[id]; warning != "" {
				fmt.Fprintf(&b, "  %sAviso: %s\n", m.prefs.iconPrefix("warning"), warning)
			}
			for _, pkg := range p.Packages[id] {
				fmt.Fprintf(&b, "  %s\n", pkg)
			}
		}
		if p.Denied != "" {
			fmt.Fprintf(&b, "\n%sBloqueado: %s\n", m.prefs.iconPrefix("lock"), p.Denied)
		}
		for _, cmd := range p.Commands {
			fmt.Fprintf(&b, "\n> %s\n", cmd)
		}
		s = b.String()
	}
	return model{width: m.width, output: safeText(s)}.lines()
}
func statusLabel(s string) string {
	if label := map[string]string{"installed": "instalado", "partial": "parcial", "unknown": "desconhecido", "not_detected": "não detectado", "blocked": "bloqueado"}[s]; label != "" {
		return label
	}
	return s
}
func (m moduleModel) view() string {
	if m.install != nil {
		return m.install.view()
	}
	if m.tx != nil {
		return m.tx.view()
	}
	w := max(1, m.width)
	colors := paletteFor(m.prefs.Theme)
	title := colors.title()
	muted := colors.muted()
	var b strings.Builder
	heading := map[string]string{"indie": "Aplicativos", "desktop": "Desktops", "setup": "Sistema", "mobile": "Termux", "recommended": "Recomendações", "performance": "Desempenho", "styles": "Aparência", "style-undo": "Recuperação de temas", "style-file-undo": "Restaurar um arquivo", "darsh-launcher": "Launcher Darsh", "labs": "DarfinOS Labs", "services": "Serviços", "repository": "Repositórios", "workspace": "Terminal Workspace", "native-packages": "Pacotes nativos", "native-removal": "Remoção (prévia)"}[m.kind]
	if heading == "" {
		heading = "Módulos"
	}
	b.WriteString(title.Render(fit(m.prefs.iconPrefix(kindIcon(m.kind))+"DarfinOS | "+heading, w)) + "\n")
	if m.height < 5 {
		return b.String() + fit("Amplie o terminal", w)
	}
	b.WriteString(fit(fmt.Sprintf("%s · %d selecionados", m.catalog.Distribution, len(m.ids())), w) + "\n")
	if m.profileMode != "" {
		lines := m.profileLines()
		for _, line := range lines[:min(len(lines), m.page())] {
			b.WriteString(fit(safeText(line), w) + "\n")
		}
	} else if m.presetMenu {
		b.WriteString(fit("Presets · Enter seleciona · I info · D compara", w) + "\n")
		names := m.presetNames()
		start := max(0, m.presetIndex-m.page()+1)
		for i := start; i < min(len(names), start+m.page()); i++ {
			line := fit(m.prefs.cursorPrefix(i == m.presetIndex)+names[i]+fmt.Sprintf(" (%d)", len(m.catalog.Presets[names[i]]))+func() string {
				if m.catalog.PresetInfo[names[i]].Blocked != "" {
					return " · bloqueado"
				}
				return ""
			}(), w)
			if i == m.presetIndex {
				line = colors.selected().Render(line)
			}
			b.WriteString(line + "\n")
		}
	} else if m.plan != nil || m.detail != "" {
		lines := m.detailLines()
		start := min(m.offset, max(0, len(lines)-m.page()))
		for _, line := range lines[start:min(len(lines), start+m.page())] {
			b.WriteString(fit(line, w) + "\n")
		}
	} else {
		search := m.search
		if m.editing {
			search += "▏"
		}
		group := m.group
		if group == "" {
			group = "Todos"
		}
		status := []string{"Todos", "Instalados", "Selecionáveis"}[m.statusFilter]
		if m.kind == "" && !m.showBlocked {
			status = "Compatíveis / " + status
		}
		b.WriteString(fit(m.prefs.iconPrefix("search")+"Busca: "+safeText(search)+" | "+group+" / "+status, w) + "\n")
		rows := m.visible()
		var list strings.Builder
		lw := m.listWidth()
		start := min(m.top, len(rows))
		for i := start; i < min(len(rows), start+m.page()); i++ {
			s := rows[i]
			mark := m.prefs.selectionMark(m.selected[s.ID], s.Blocked != "")
			prefix := m.prefs.cursorPrefix(i == m.cursor)
			status := ""
			if s.Status != "" {
				status = " · " + m.prefs.iconPrefix(statusIcon(s.Status)) + statusLabel(s.Status)
			}
			line := fit(prefix+mark+" "+m.prefs.iconPrefix(kindIcon(m.kind))+safeText(s.Title)+status, lw)
			if i == m.cursor {
				line = colors.selected().Width(lw).Render(line)
			} else if s.Blocked != "" {
				line = muted.Render(line)
			}
			list.WriteString(line + "\n")
		}
		if len(rows) == 0 && !m.busy {
			list.WriteString(fit("Nenhum resultado. Revise os filtros.", lw) + "\n")
		}
		if lw < w && len(rows) > 0 && m.cursor < len(rows) {
			b.WriteString(joinModulePane(strings.TrimSuffix(list.String(), "\n"), rows[m.cursor], lw, w-lw, m.page(), m.prefs) + "\n")
		} else {
			b.WriteString(list.String())
		}
	}
	b.WriteString(muted.Render(fit(safeText(strings.ReplaceAll(m.notice, "\n", " ")), w)) + "\n")
	footer := "Espaço marcar · / busca · I info · Enter plano"
	if m.plan != nil {
		footer = "Somente leitura · Esc voltar"
		if m.plan.Denied != "" {
			footer = "Plano bloqueado · Esc voltar"
		}
		if isUserApply(m.kind) && m.plan.Denied == "" {
			footer = "End · A revisar aplicação · Esc"
			if m.userConfirm {
				footer = "Enter confirma · Esc cancela"
			}
		}
		if isPackageKind(m.kind) && m.plan.Native != nil && m.txRunner == nil {
			footer = "End · H revalidar via Polkit · Esc"
		}
	} else if m.detail != "" {
		footer = "↑↓ rolar · Esc voltar"
	}
	if m.profileMode != "" {
		b.WriteString(muted.Render(fit("Enter · X excluir · Esc", w)))
		return b.String()
	}
	if m.prefs.compact(m.width, m.height) {
		if m.editing {
			footer = "Enter concluir busca · Esc"
		} else if m.presetMenu {
			footer = m.touchBar()
		} else {
			footer = m.touchBar()
		}
		b.WriteString(muted.Render(fit(footer, w)))
	} else {
		extra := "Tab categoria · F estado · S seleção · R atualizar"
		if m.kind == "" {
			extra = "O presets · V/L perfis · E auditoria · F estado · ? ajuda"
		}
		if m.kind == "native-packages" {
			extra = "U atualização integral · N limpar · Tab origem"
		}
		b.WriteString(muted.Render(fit(footer, w)) + "\n" + muted.Render(fit(extra, w)))
	}
	return b.String()
}

type touchAction struct {
	label string
	key   tea.KeyMsg
}

func (m moduleModel) touchActions() []touchAction {
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	back := touchAction{"Voltar", tea.KeyMsg{Type: tea.KeyEsc}}
	runeKey := func(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }
	if m.presetMenu {
		return []touchAction{{"Info", runeKey('i')}, {"Comparar", runeKey('d')}, back}
	}
	if m.plan != nil {
		if isUserApply(m.kind) {
			if m.userConfirm {
				return []touchAction{{"Confirmar", enter}, back}
			}
			return []touchAction{{"Final", tea.KeyMsg{Type: tea.KeyEnd}}, {"Aplicar", runeKey('a')}, back}
		}
		if m.txRunner != nil && m.plan.Native != nil && isPackageKind(m.kind) {
			return []touchAction{{"Preparar", enter}, back}
		}
		if isPackageKind(m.kind) && m.plan.Native != nil {
			return []touchAction{{"Final", tea.KeyMsg{Type: tea.KeyEnd}}, {"Revalidar", runeKey('h')}, back}
		}
		return []touchAction{back}
	}
	if m.detail != "" {
		return []touchAction{back}
	}
	if m.kind == "" && m.width >= 45 {
		return []touchAction{{"Plano", enter}, {"Info", runeKey('i')}, {"Busca", runeKey('/')}, {"Presets", runeKey('o')}, back}
	}
	if m.kind == "native-packages" && m.width >= 36 {
		return []touchAction{{"Plano", enter}, {"Upgrade", runeKey('u')}, {"Busca", runeKey('/')}, {"Limpar", runeKey('n')}, back}
	}
	if m.width < 32 {
		return []touchAction{{"Plano", enter}, {"Busca", runeKey('/')}, back}
	}
	return []touchAction{{"Plano", enter}, {"Info", runeKey('i')}, {"Busca", runeKey('/')}, back}
}
func (m moduleModel) touchBar() string {
	actions := m.touchActions()
	var b strings.Builder
	for i, a := range actions {
		width := (i+1)*m.width/len(actions) - i*m.width/len(actions)
		b.WriteString(fit(a.label, width))
		for j := len(fit(a.label, width)); j < width; j++ {
			b.WriteByte(' ')
		}
	}
	return b.String()
}
func (m moduleModel) touchKey(x int) (tea.KeyMsg, bool) {
	actions := m.touchActions()
	for i, a := range actions {
		if x >= i*m.width/len(actions) && x < (i+1)*m.width/len(actions) {
			return a.key, true
		}
	}
	return tea.KeyMsg{}, false
}

func (m moduleModel) presetNames() []string {
	set := map[string]bool{}
	for k := range m.catalog.Presets {
		set[k] = true
	}
	for k := range m.catalog.PresetInfo {
		set[k] = true
	}
	names := []string{}
	for k := range set {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
func (m *moduleModel) choosePreset(name string) {
	ids, ok := m.catalog.Presets[name]
	if !ok {
		return
	}
	m.selected = map[string]bool{}
	allowed := map[string]bool{}
	for _, s := range m.catalog.Steps {
		allowed[s.ID] = s.Blocked == ""
	}
	for _, id := range ids {
		if allowed[id] {
			m.selected[id] = true
		}
	}
	m.notice = "Preset: " + name
}

func (m moduleModel) presetDetails(name string) string {
	info := m.catalog.PresetInfo[name]
	return name + "\n" + info.Description + "\n" + info.Blocked + "\n\nEtapas declaradas:\n" + strings.Join(info.Declared, "\n") + "\n\nEtapas compatíveis:\n" + strings.Join(m.catalog.Presets[name], "\n")
}
func (m moduleModel) comparePreset(name string) string {
	from := m.ids()
	to := m.catalog.Presets[name]
	info := m.catalog.PresetInfo[name]
	if info.Blocked != "" {
		return name + "\n" + info.Blocked
	}
	a, b := map[string]bool{}, map[string]bool{}
	for _, v := range from {
		a[v] = true
	}
	for _, v := range to {
		b[v] = true
	}
	var add, remove []string
	same := 0
	for _, v := range to {
		if !a[v] {
			add = append(add, v)
		} else {
			same++
		}
	}
	for _, v := range from {
		if !b[v] {
			remove = append(remove, v)
		}
	}
	return fmt.Sprintf("Seleção atual → %s\nComparação declarativa; não instala ou remove pacotes.\nEm comum: %d\n\nAdicionar à seleção:\n%s\n\nRetirar da seleção:\n%s", name, same, strings.Join(add, "\n"), strings.Join(remove, "\n"))
}

func isUserApply(kind string) bool {
	return kind == "styles" || kind == "style-undo" || kind == "darsh-launcher"
}
func applyUser(root, kind string, p modulePlan) tea.Cmd {
	return func() tea.Msg {
		if !isUserApply(kind) || len(p.Requested) != 1 || p.Token == "" || p.Denied != "" {
			return userApplyResult{err: fmt.Errorf("Plano indisponível")}
		}
		if kind == "darsh-launcher" {
			text, e := applyDarshLauncher(root, p)
			return userApplyResult{text, e}
		}
		if (kind == "styles" || kind == "style-undo") && p.NativeSuite != nil {
			service, e := suite.New(root)
			if e != nil {
				return userApplyResult{err: e}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			var messages []string
			e = service.Run(ctx, *p.NativeSuite, func(event suite.Event) {
				if event.Message != "" {
					messages = append(messages, event.Message)
				}
			})
			return userApplyResult{text: strings.Join(messages, "\n"), err: e}
		}
		// No automatic cancellation/retry during file writes.
		args := append([]string{"darfinos_go_bridge.py", "store-user-apply", kind, "--token", p.Token, "--"}, p.Requested...)
		cmd := exec.Command("python3", args...)
		cmd.Dir = root
		raw, e := cmd.CombinedOutput()
		if len(raw) > 256*1024 {
			raw = raw[:256*1024]
		}
		return userApplyResult{safeText(string(raw)), e}
	}
}

func auditSelection(root string, ids []string) tea.Cmd {
	return func() tea.Msg {
		source, e := auditScriptSource(root)
		if e == nil {
			var report map[string]any
			report, e = buildSelectionAudit(source, ids, hostInstalledPackages())
			if e == nil {
				var pretty []byte
				pretty, e = json.MarshalIndent(report, "", "  ")
				if e == nil {
					return auditResult{string(pretty), nil}
				}
			}
		}
		raw, e := bridge(root, append([]string{"audit-selection", "--"}, ids...)...)
		if e != nil {
			return auditResult{err: e}
		}
		var v any
		if e = json.Unmarshal(raw, &v); e != nil {
			return auditResult{err: e}
		}
		pretty, e := json.MarshalIndent(v, "", "  ")
		return auditResult{string(pretty), e}
	}
}

func (m moduleModel) listWidth() int {
	if m.width >= 88 && !m.prefs.compact(m.width, m.height) && m.height >= 16 {
		return m.width - 36
	}
	return max(1, m.width)
}
func joinModulePane(list string, s moduleStep, lw, rw, page int, p uiPrefs) string {
	col := paletteFor(p.Theme)
	inner := max(1, rw-2)
	lines := []string{col.title().Render(fit("INSPEÇÃO", inner)), fit(safeText(s.Title), inner), fit("Estado: "+statusLabel(s.Status), inner)}
	if s.Blocked != "" {
		lines = append(lines, wrapPlain("Bloqueado: "+s.Blocked, inner)...)
	} else if s.Warning != "" {
		lines = append(lines, wrapPlain(s.Warning, inner)...)
	}
	lines = append(lines, wrapPlain(s.Description, inner)...)
	if len(s.Packages) > 0 {
		lines = append(lines, wrapPlain("Pacotes: "+strings.Join(s.Packages, ", "), inner)...)
	}
	if len(lines) > page {
		lines = lines[:page]
		lines[page-1] = col.muted().Render(fit("I · detalhes completos", inner))
	}
	for i, l := range lines {
		lines[i] = col.muted().Render("│") + " " + fit(l, inner)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(lw).Render(list), strings.Join(lines, "\n"))
}
