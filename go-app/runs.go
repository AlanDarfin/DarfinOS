package main

import (
	"encoding/json"
	"fmt"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/install"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type runRecord struct {
	Schema       int               `json:"schema"`
	State        string            `json:"state"`
	Selected     []string          `json:"selected"`
	Statuses     map[string]string `json:"statuses"`
	ExitCode     *int              `json:"exit_code"`
	ScriptSHA256 string            `json:"script_sha256"`
}

var journalName = regexp.MustCompile(`^run-[0-9TZ]+\.json$`)

func readRuns(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := []string{}
	for i := len(entries) - 1; i >= 0 && len(names) < 100; i-- {
		e := entries[i]
		if e.Type().IsRegular() && journalName.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}
func readRun(dir, name string) (runRecord, error) {
	var r runRecord
	if !journalName.MatchString(name) {
		return r, fmt.Errorf("registro inválido")
	}
	path := filepath.Join(dir, name)
	st, err := os.Lstat(path)
	if err != nil {
		return r, err
	}
	if !st.Mode().IsRegular() || st.Size() > 4*1024*1024 {
		return r, fmt.Errorf("registro inválido ou muito grande")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err = json.Unmarshal(raw, &r); err != nil {
		return r, err
	}
	if r.Schema != 1 || len(r.Selected) > 500 {
		return r, fmt.Errorf("registro incompatível")
	}
	return r, nil
}

type runTick struct{ id int64 }
type runSnapshot struct {
	id     int64
	names  []string
	name   string
	record runRecord
	err    error
}
type recoveryMsg struct {
	id   int64
	text string
	err  error
}
type installEventMsg struct {
	id    int64
	event install.Event
}
type runMonitor struct {
	root, recovery               string
	recovering                   bool
	width, height, offset, index int
	id                           int64
	prefs                        uiPrefs
	dir, name                    string
	names                        []string
	record                       runRecord
	err                          error
	live                         bool
	liveState                    install.State
	livePrompt                   string
}

func newRunMonitor(w, h int, p uiPrefs) runMonitor {
	home, _ := os.UserHomeDir()
	return runMonitor{width: w, height: h, prefs: p, dir: filepath.Join(home, ".local/state/darfinos-tui/runs"), id: time.Now().UnixNano(), liveState: install.NewState(nil)}
}
func (m runMonitor) refresh() tea.Cmd {
	return func() tea.Msg {
		names, err := readRuns(m.dir)
		s := runSnapshot{id: m.id, names: names, err: err}
		if err != nil || len(names) == 0 {
			return s
		}
		idx := 0
		if m.index > 0 && m.name != "" {
			for i, n := range names {
				if n == m.name {
					idx = i
					break
				}
			}
		}
		s.name = names[idx]
		s.record, s.err = readRun(m.dir, s.name)
		return s
	}
}
func (m runMonitor) tick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return runTick{m.id} })
}
func (m runMonitor) update(msg tea.Msg) (runMonitor, tea.Cmd, bool) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
	case runTick:
		if v.id == m.id {
			if m.recovering || m.recovery != "" {
				return m, m.tick(), false
			}
			return m, m.refresh(), false
		}
	case recoveryMsg:
		if v.id == m.id {
			m.recovering = false
			m.offset = 0
			m.recovery = v.text
			if v.err != nil {
				m.recovery = safeText(v.err.Error())
			}
		}
	case installEventMsg:
		if v.id != m.id {
			return m, nil, false
		}
		if v.event.Kind == install.PromptConfirm || v.event.Kind == install.PromptChoose {
			m.live = true
			m.livePrompt = v.event.Question
			return m, nil, false
		}
		m.live = true
		m.liveState.Ensure(v.event.Step)
		m.liveState.Apply(v.event)
		return m, nil, false
	case runSnapshot:
		if v.id != m.id || m.live {
			return m, nil, false
		}
		m.names, m.name, m.record, m.err = v.names, v.name, v.record, v.err
		for i, n := range m.names {
			if n == m.name {
				m.index = i
				break
			}
		}
		return m, m.tick(), false
	case tea.KeyMsg:
		if m.recovering {
			return m, nil, false
		}
		if m.recovery != "" {
			switch v.String() {
			case "esc", "q", "ctrl+c":
				m.recovery = ""
				m.offset = 0
			case "up", "k":
				m.offset = max(0, m.offset-1)
			case "down", "j":
				m.offset++
			case "end":
				m.offset = 100000
			}
			return m, nil, false
		}
		switch v.String() {
		case "r":
			if m.root != "" && m.name != "" {
				m.recovering = true
				return m, m.recoveryCmd(), false
			}
		case "esc", "q", "ctrl+c":
			return m, nil, true
		case "up", "k":
			m.offset = max(0, m.offset-1)
		case "down", "j":
			m.offset = min(max(0, len(m.record.Selected)-max(1, m.height-5)), m.offset+1)
		case "left", "right":
			if len(m.names) > 0 {
				if v.String() == "left" {
					m.index = min(len(m.names)-1, m.index+1)
				} else {
					m.index = max(0, m.index-1)
				}
				m.name = m.names[m.index]
				m.record, m.err = readRun(m.dir, m.name)
				m.offset = 0
			}
		}
	}
	return m, nil, false
}
func (m runMonitor) view() string {
	w := max(1, m.width)
	p := paletteFor(m.prefs.Theme)
	var b strings.Builder
	b.WriteString(p.title().Render(fit(m.prefs.iconPrefix("history")+"Progresso e histórico", w)) + "\n")
	if m.height < 5 {
		return b.String() + fit("Esc voltar", w)
	}
	if m.recovering {
		return b.String() + fit("Calculando prévia de recuperação...", w)
	}
	if m.recovery != "" {
		lines := model{width: w, output: m.recovery}.lines()
		page := max(1, m.height-2)
		start := min(m.offset, max(0, len(lines)-page))
		for _, line := range lines[start:min(len(lines), start+page)] {
			b.WriteString(fit(line, w) + "\n")
		}
		return b.String() + fit("↑↓ ler · Esc volta", w)
	}
	if m.live {
		names := make([]string, 0, len(m.liveState.Statuses))
		for name := range m.liveState.Statuses {
			names = append(names, name)
		}
		sort.Strings(names)
		total := len(names)
		done, failed := m.liveState.Done(), m.liveState.Failed()
		barWidth := max(1, min(18, w-10))
		filled := done * barWidth / max(1, total)
		b.WriteString(fit(fmt.Sprintf("AO VIVO · %d/%d · %d falhas · %d pacotes", done, total, failed, len(m.liveState.Packages)), w) + "\n")
		b.WriteString(p.title().Render(fit(strings.Repeat("=", filled)+strings.Repeat("-", barWidth-filled), w)) + "\n")
		if m.livePrompt != "" {
			b.WriteString(p.title().Render(fit("AGUARDANDO RESPOSTA: "+m.livePrompt, w)) + "\n")
		}
		start := min(m.offset, max(0, total-max(1, m.height-7)))
		for _, name := range names[start:min(total, start+max(1, m.height-7))] {
			b.WriteString(fit(m.prefs.iconPrefix(runIcon(m.liveState.Statuses[name]))+safeText(m.liveState.Statuses[name]+" "+name), w) + "\n")
		}
		b.WriteString(p.muted().Render(fit("Eventos em tempo real · protocolo v1 · Esc", w)))
		return b.String()
	}
	if m.err != nil {
		return b.String() + fit(safeText(m.err.Error()), w) + "\nEsc voltar"
	}
	if len(m.record.Selected) == 0 {
		return b.String() + fit("Nenhuma execução registrada.", w) + "\nEsc voltar"
	}
	done, failed := 0, 0
	for _, name := range m.record.Selected {
		switch m.record.Statuses[name] {
		case "DONE", "ALREADY":
			done++
		case "FAIL":
			failed++
		}
	}
	total := len(m.record.Selected)
	barWidth := max(1, min(18, w-10))
	filled := done * barWidth / max(1, total)
	b.WriteString(fit(fmt.Sprintf("%s · %d/%d · %d falhas", m.record.State, done, total, failed), w) + "\n")
	b.WriteString(p.title().Render(fit(strings.Repeat("=", filled)+strings.Repeat("-", barWidth-filled), w)) + "\n")
	start := min(m.offset, max(0, total-max(1, m.height-5)))
	for _, name := range m.record.Selected[start:min(total, start+max(1, m.height-5))] {
		b.WriteString(fit(m.prefs.iconPrefix(runIcon(m.record.Statuses[name]))+safeText(m.record.Statuses[name]+" "+name), w) + "\n")
	}
	b.WriteString(p.muted().Render(fit("←→ Execução · R recuperação · Esc", w)))
	return b.String()
}

func (m runMonitor) recoveryCmd() tea.Cmd {
	return func() tea.Msg {
		selected, warning, e := buildRecoveryPlan(m.dir, m.name, filepath.Join(m.root, "DarfinOSInstallScript.sh"))
		if e != nil {
			return recoveryMsg{id: m.id, err: e}
		}
		v := struct {
			Selected      []string
			Warning, Note string
		}{Selected: selected, Warning: warning,
			Note: "Prévia de recuperação. Não executa novamente etapas nem altera o sistema."}
		return recoveryMsg{id: m.id, text: v.Warning + "\n" + v.Note + "\n\n" + strings.Join(v.Selected, "\n")}
	}
}
