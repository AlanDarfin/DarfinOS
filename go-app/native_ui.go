package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"strings"
	"unicode"
	"unicode/utf8"
)

type nativePlanMsg struct {
	p   suite.Plan
	err error
}
type portableResult struct {
	plan     suite.Plan
	exported string
	err      error
}
type portablePreviewMsg struct {
	report string
	err    error
}
type nativeHistoryMsg struct {
	records []suite.Record
	err     error
}
type nativeStarted struct {
	events <-chan suite.Event
	cancel context.CancelFunc
}
type nativeEventMsg struct {
	event  suite.Event
	events <-chan suite.Event
	closed bool
}

func isNativeMsg(msg tea.Msg) bool {
	switch msg.(type) {
	case portableResult, portablePreviewMsg, nativePlanMsg, nativeHistoryMsg, nativeStarted, nativeEventMsg:
		return true
	}
	return false
}

type nativePanel struct {
	engine                       suite.Engine
	width, height, offset, index int
	prefs                        uiPrefs
	screen, notice               string
	portableMode, portablePath   string
	root, portableReport         string
	portableIndex                int
	imported                     bool
	plan                         suite.Plan
	records                      []suite.Record
	events                       []suite.Event
	running, busy                bool
	cancel                       context.CancelFunc
}

func newNativePanel(e suite.Engine, w, h int, p uiPrefs) nativePanel {
	return nativePanel{engine: e, width: w, height: h, prefs: p, screen: "select"}
}
func (p nativePanel) page() int { return max(1, p.height-4) }
func (p nativePanel) planCmd(id string, undo bool) tea.Cmd {
	return func() tea.Msg {
		var plan suite.Plan
		var err error
		if undo {
			plan, err = p.engine.UndoPlan(context.Background(), id)
		} else {
			plan, err = p.engine.Plan(context.Background(), id)
		}
		return nativePlanMsg{plan, err}
	}
}
func (p nativePanel) historyCmd() tea.Cmd {
	return func() tea.Msg { r, e := p.engine.History(); return nativeHistoryMsg{r, e} }
}
func nextNativeEvent(ch <-chan suite.Event) tea.Cmd {
	return func() tea.Msg { e, ok := <-ch; return nativeEventMsg{e, ch, !ok} }
}
func (p nativePanel) start() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		ch := make(chan suite.Event, 32)
		go func() {
			defer close(ch)
			defer cancel()
			_ = p.engine.Run(ctx, p.plan, func(e suite.Event) { ch <- e })
		}()
		return nativeStarted{ch, cancel}
	}
}
func (p nativePanel) update(msg tea.Msg) (nativePanel, tea.Cmd, bool) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = v.Width, v.Height
	case portableResult:
		p.busy = false
		p.offset = 0
		p.portableMode = ""
		if v.err != nil {
			p.notice = v.err.Error()
			return p, nil, false
		}
		if v.exported != "" {
			p.notice = "Perfil exportado: " + v.exported
			return p, nil, false
		}
		p.plan = v.plan
		p.imported = true
		p.screen = "review"
		p.notice = "Perfil importado: leia até End, Enter aplica somente os arquivos revisados."
	case portablePreviewMsg:
		p.busy = false
		p.offset = 0
		p.portableMode = ""
		if v.err != nil {
			p.notice = v.err.Error()
			return p, nil, false
		}
		p.portableReport = v.report
		p.screen = "portable-readonly"
		p.notice = "Somente prévia. Nenhum arquivo, pacote ou serviço alterado."
	case nativePlanMsg:
		p.busy = false
		p.offset = 0
		p.imported = false
		if v.err != nil {
			p.notice = v.err.Error()
			return p, nil, false
		}
		p.plan = v.p
		p.screen = "review"
		p.notice = "Revise o alvo e a configuração. Enter confirma."
	case nativeHistoryMsg:
		p.busy = false
		p.offset, p.index = 0, 0
		if v.err != nil {
			p.notice = v.err.Error()
		} else {
			p.records = v.records
			p.screen = "history"
		}
	case nativeStarted:
		p.cancel = v.cancel
		return p, nextNativeEvent(v.events), false
	case nativeEventMsg:
		if v.closed {
			p.running = false
			p.cancel = nil
			if p.screen == "running" {
				p.screen = "result"
			}
			return p, nil, false
		}
		if len(p.events) < 128 {
			p.events = append(p.events, v.event)
		}
		if v.event.Final {
			p.notice = v.event.Message
			p.screen = "result"
			p.offset = 100000
		}
		return p, nextNativeEvent(v.events), false
	case tea.MouseMsg:
		if v.Button == tea.MouseButtonWheelUp {
			p.offset = max(0, p.offset-3)
		}
		if v.Button == tea.MouseButtonWheelDown {
			p.offset += 3
		}
		if v.Button == tea.MouseButtonLeft && v.Action == tea.MouseActionPress && v.Y == 1 && p.screen == "select" && p.width >= 24 && p.height >= 6 {
			return p.update(tea.KeyMsg{Type: tea.KeyEnter})
		}
	case tea.KeyMsg:
		k := v.String()
		if p.portableMode != "" && !p.busy {
			switch k {
			case "esc", "ctrl+c":
				p.portableMode = ""
				p.portablePath = ""
			case "backspace":
				if len(p.portablePath) > 0 {
					_, n := utf8.DecodeLastRuneInString(p.portablePath)
					p.portablePath = p.portablePath[:len(p.portablePath)-n]
				}
			case "enter":
				if strings.TrimSpace(p.portablePath) != "" && p.width >= 24 && p.height >= 6 {
					p.busy = true
					return p, p.portableCmd(), false
				}
			default:
				if v.Type == tea.KeyRunes || v.Type == tea.KeySpace {
					value := string(v.Runes)
					if v.Type == tea.KeySpace {
						value = " "
					}
					if len(p.portablePath)+len(value) <= 4096 && strings.IndexFunc(value, unicode.IsControl) < 0 {
						p.portablePath += value
					}
				}
			}
			return p, nil, false
		}
		if k == "esc" || k == "q" {
			if p.busy {
				return p, nil, false
			}
			if p.running || p.screen == "select" {
				return p, nil, true
			}
			p.screen = "select"
			p.offset = 0
			return p, nil, false
		}
		if k == "ctrl+c" {
			if p.running || p.busy {
				return p, nil, false
			}
			return p, nil, true
		}
		if p.running {
			if k == "c" && p.cancel != nil {
				p.cancel()
				p.notice = "Cancelamento solicitado; commit não será interrompido."
			}
			if k == "up" || k == "k" {
				p.offset = max(0, p.offset-1)
			}
			if k == "down" || k == "j" {
				p.offset++
			}
			return p, nil, false
		}
		if p.busy || p.width < 24 || p.height < 6 {
			return p, nil, false
		}
		switch k {
		case "left", "right":
			if p.screen == "select" {
				delta := 1
				if k == "left" {
					delta = -1
				}
				p.portableIndex = (p.portableIndex + delta + len(suite.PortableIDs())) % len(suite.PortableIDs())
			}
		case "e", "i":
			if p.screen == "select" {
				p.portableMode = k
				p.portablePath = ""
				p.notice = "Digite um caminho de arquivo JSON; não sobrescreve arquivos."
			}
		case "home":
			p.offset = 0
		case "end":
			p.offset = 100000
		case "h":
			p.busy = true
			p.notice = "Lendo histórico..."
			return p, p.historyCmd(), false
		case "up", "k":
			if p.screen == "history" {
				p.index = max(0, p.index-1)
			} else {
				p.offset = max(0, p.offset-1)
			}
		case "down", "j":
			if p.screen == "history" {
				p.index = max(0, min(len(p.records)-1, p.index+1))
			} else {
				p.offset++
			}
		case "pgup":
			p.offset = max(0, p.offset-p.page())
		case "pgdown":
			p.offset += p.page()
		case "enter":
			switch p.screen {
			case "select":
				id := suite.PortableIDs()[p.portableIndex]
				p.busy = true
				p.notice = "Detectando e validando sem alterar arquivos..."
				if _, native := suite.Profile(id); native {
					return p, p.planCmd(id, false), false
				}
				return p, p.catalogPreviewCmd(id), false
			case "history":
				if len(p.records) > 0 {
					p.busy = true
					p.notice = "Preparando recuperação sem alterar arquivos..."
					return p, p.planCmd(p.records[p.index].ID, true), false
				}
			case "review":
				if (p.imported || p.plan.Profile == suite.StarshipProfileID || p.plan.Profile == suite.NotebookProfileID) && p.offset < max(0, len(model{width: p.width, output: safeText(p.reviewBody())}.lines())-p.page()) {
					p.notice = "Leia a revisão até o final (End)."
					return p, nil, false
				}
				p.running = true
				p.screen = "running"
				p.events = nil
				p.offset = 0
				p.notice = "Execução iniciada."
				return p, p.start(), false
			}
		}
	}
	return p, nil, false
}
func (p nativePanel) view() string {
	w := max(1, p.width)
	col := paletteFor(p.prefs.Theme)
	var b strings.Builder
	b.WriteString(col.title().Render(fit(p.prefs.iconPrefix("desktop")+"Instalador nativo", w)) + "\n")
	if p.width < 24 || p.height < 6 {
		return b.String() + fit("Amplie · Esc volta", w)
	}
	var body string
	if p.portableMode != "" {
		body = "PERFIL PORTÁTIL · JSON\nCaminho: " + safeText(p.portablePath) + "▏\nEnter confirma · Esc cancela"
		if p.portableMode == "e" {
			body = "EXPORTAR " + suite.PortableIDs()[p.portableIndex] + " · JSON\nCaminho: " + safeText(p.portablePath) + "▏\nEnter salva sem sobrescrever · Esc cancela"
		}
		if p.busy {
			body += "\nConsultando..."
		}
		lines := model{width: w, output: body}.lines()
		for _, line := range lines[:min(len(lines), p.page())] {
			b.WriteString(fit(line, w) + "\n")
		}
		return b.String() + fit(safeText(p.notice), w)
	}
	switch p.screen {
	case "select":
		id := suite.PortableIDs()[p.portableIndex]
		description := "Exportação e revisão local; execução ainda não disponível."
		if actions, native := suite.Profile(id); native {
			for _, a := range suite.Catalog() {
				if a.ID == actions[0] {
					description = a.DescriptionPT + "\nSem sudo, com recuperação pelo histórico."
					break
				}
			}
		}
		body = "> " + id + "\n" + description
		if w >= 80 {
			left := lipgloss.NewStyle().Width(28).Render("> " + id)
			right := lipgloss.NewStyle().Width(w - 30).Render(description)
			body = lipgloss.JoinHorizontal(lipgloss.Top, left, right)
		}
	case "portable-readonly":
		body = p.portableReport
	case "review":
		body = p.reviewBody()
	case "history":
		if len(p.records) == 0 {
			body = "Nenhuma execução registrada."
		} else {
			var lines []string
			start := max(0, p.index-p.page()+1)
			for i := start; i < min(len(p.records), start+p.page()); i++ {
				r := p.records[i]
				lines = append(lines, p.prefs.cursorPrefix(i == p.index)+r.ID+" · "+r.Status)
			}
			body = strings.Join(lines, "\n")
		}
	case "running", "result":
		var lines []string
		for _, e := range p.events {
			lines = append(lines, fmt.Sprintf("%3d%% %s · %s", e.Progress, e.Kind, e.Message))
			if e.RunID != "" && e.Final {
				lines = append(lines, "Registro: "+e.RunID)
			}
		}
		body = strings.Join(lines, "\n")
	}
	if p.screen == "select" {
		body += "\n←/→ escolher perfil · Enter revisar"
	}
	lines := model{width: w, output: safeText(body)}.lines()
	start := min(p.offset, max(0, len(lines)-p.page()))
	if p.screen == "history" {
		start = 0
	}
	for _, line := range lines[start:min(len(lines), start+p.page())] {
		b.WriteString(fit(line, w) + "\n")
	}
	b.WriteString(col.muted().Render(fit(safeText(strings.ReplaceAll(p.notice, "\n", " ")), w)) + "\n")
	footer := "Enter prévia · E exportar · I importar · H histórico · Esc"
	switch p.screen {
	case "review":
		footer = "End · Enter aplicar · ↑↓ ler · Esc"
	case "running":
		footer = "C cancelar · Esc painel"
	case "result":
		footer = "H histórico · Esc voltar"
	case "history":
		footer = "Enter recuperar · ↑↓ · Esc"
	}
	b.WriteString(col.muted().Render(fit(footer, w)))
	return b.String()
}

func (p nativePanel) reviewBody() string {
	v := p.plan
	if v.Profile == suite.NotebookProfileID {
		return fmt.Sprintf("REVISÃO · %s\nOrigem: %s\nRisco: %s\nRecuperação: %s\nSistema: %s / %s\n\n%s", v.Profile, v.Origin, v.Risk, v.Recovery, v.Platform.ID, v.Platform.Arch, suite.NotebookPreview(v.Files))
	}
	body := fmt.Sprintf("REVISÃO · %s\nAlvo: %s\nOrigem: %s\nRisco: %s\nRecuperação: %s\nSistema: %s / %s\nAntes: %s\nDepois: %s\n\nCONFIGURAÇÃO PREVISTA\n%s", v.Profile, v.Target, v.Origin, v.Risk, v.Recovery, v.Platform.ID, v.Platform.Arch, v.Before, v.After, string(v.Content))
	if v.After == "absent" {
		body += "\nArquivo será removido (era inexistente)."
	}
	return body
}
func (p nativePanel) portableCmd() tea.Cmd {
	return func() tea.Msg {
		if p.portableMode == "e" {
			profile, e := suite.Portable(suite.PortableIDs()[p.portableIndex])
			if e == nil {
				e = suite.WritePortable(p.portablePath, profile)
			}
			if e != nil {
				return portableResult{err: e}
			}
			return portableResult{exported: p.portablePath}
		}
		profile, e := suite.ReadPortable(p.portablePath)
		if e != nil {
			return portableResult{err: e}
		}
		if _, native := suite.Profile(profile.Profile); !native {
			return p.catalogPreviewCmd(profile.Profile)()
		}
		plan, e := suite.ReviewPortable(context.Background(), p.engine, profile)
		return portableResult{plan: plan, err: e}
	}
}

func (p nativePanel) catalogPreviewCmd(id string) tea.Cmd {
	return func() tea.Msg {
		profile, e := suite.Portable(id)
		if e != nil {
			return portablePreviewMsg{"Prévia indisponível.", e}
		}
		platform := suite.Detect(context.Background())
		plan, e := suite.PlanPortable(profile, platform)
		if e != nil {
			return portablePreviewMsg{"Prévia indisponível.", e}
		}
		raw, e := json.Marshal(plan)
		if e != nil {
			return portablePreviewMsg{"Prévia indisponível.", e}
		}
		return portablePreviewMsg{prettyPortablePreview(raw), nil}
	}
}
func prettyPortablePreview(raw []byte) string {
	var b bytes.Buffer
	if json.Indent(&b, raw, "", "  ") != nil {
		return "Prévia indisponível."
	}
	return b.String()
}
