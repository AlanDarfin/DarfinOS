package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

type workspaceSnapshot struct {
	Files    workspace.Listing
	Git      workspace.GitStatus
	Obsidian workspace.ObsidianStatus
}

func inspectWorkspace(dir, query string) (workspaceSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	list, err := workspace.List(ctx, dir, query)
	if err != nil {
		return workspaceSnapshot{}, err
	}
	home, _ := os.UserHomeDir()
	return workspaceSnapshot{list, workspace.Git(ctx, list.Directory), workspace.Obsidian(home)}, nil
}

type workspaceToolDone struct{ err error }
type workspacePreview struct {
	text string
	err  error
}
type workspaceLoaded struct {
	data workspaceSnapshot
	err  error
}
type workspacePanel struct {
	width, height, cursor, top int
	previewOffset              int
	preview, previewTitle      string
	previewing                 bool
	prefs                      uiPrefs
	dir, query, input, notice  string
	editing, busy              bool
	data                       workspaceSnapshot
}

func newWorkspacePanel(w, h int, prefs uiPrefs) workspacePanel {
	dir, err := os.Getwd()
	if err != nil {
		dir, _ = os.UserHomeDir()
	}
	return workspacePanel{width: w, height: h, prefs: prefs, dir: dir, busy: true}
}
func (p workspacePanel) load() tea.Cmd {
	return func() tea.Msg { data, err := inspectWorkspace(p.dir, p.query); return workspaceLoaded{data, err} }
}
func (p workspacePanel) page() int { return max(1, p.height-8) }
func (p *workspacePanel) clamp() {
	p.cursor = max(0, min(p.cursor, len(p.data.Files.Entries)-1))
	if p.cursor < p.top {
		p.top = p.cursor
	}
	if p.cursor >= p.top+p.page() {
		p.top = p.cursor - p.page() + 1
	}
}
func (p workspacePanel) reload(dir, query string) (workspacePanel, tea.Cmd, bool) {
	p.dir, p.query, p.cursor, p.top, p.busy, p.notice = dir, query, 0, 0, true, ""
	return p, p.load(), false
}
func (p workspacePanel) update(msg tea.Msg) (workspacePanel, tea.Cmd, bool) {
	switch v := msg.(type) {
	case workspaceToolDone:
		p.busy = false
		if v.err != nil {
			p.notice = safeText(v.err.Error())
		} else {
			p.notice = "Ferramenta encerrada; de volta ao workspace."
		}
	case workspacePreview:
		p.busy = false
		p.previewing = true
		p.preview = v.text
		if v.err != nil {
			p.preview = "Não foi possível visualizar: " + safeText(v.err.Error())
		}
	case workspaceLoaded:
		p.busy = false
		if v.err != nil {
			p.notice = "Não foi possível listar: " + safeText(v.err.Error())
			if p.data.Files.Directory != "" {
				p.dir, p.query = p.data.Files.Directory, p.data.Files.Query
			}
		} else {
			p.data = v.data
			p.dir = v.data.Files.Directory
			p.clamp()
		}
	case tea.WindowSizeMsg:
		p.width, p.height = v.Width, v.Height
		p.clamp()
	case tea.MouseMsg:
		if p.previewing && !p.busy {
			switch v.Button {
			case tea.MouseButtonWheelUp:
				p.previewOffset = max(0, p.previewOffset-3)
			case tea.MouseButtonWheelDown:
				p.previewOffset += 3
			}
			return p, nil, false
		}
		if !p.busy && !p.editing {
			switch v.Button {
			case tea.MouseButtonWheelUp:
				p.cursor -= 3
			case tea.MouseButtonWheelDown:
				p.cursor += 3
			}
			p.clamp()
		}
	case tea.KeyMsg:
		key := v.String()
		if p.busy {
			return p, nil, false
		}
		if p.previewing {
			switch key {
			case "esc", "q", "backspace", "ctrl+c":
				p.previewing = false
				p.preview = ""
			case "up", "k":
				p.previewOffset = max(0, p.previewOffset-1)
			case "down", "j":
				p.previewOffset++
			case "pgup":
				p.previewOffset = max(0, p.previewOffset-p.page())
			case "pgdown":
				p.previewOffset += p.page()
			case "end":
				p.previewOffset = 100000
			case "home":
				p.previewOffset = 0
			}
			return p, nil, false
		}
		if p.editing {
			switch v.Type {
			case tea.KeyEsc, tea.KeyCtrlC:
				p.editing = false
			case tea.KeyEnter:
				p.editing = false
				return p.reload(p.dir, p.input)
			case tea.KeyBackspace:
				r := []rune(p.input)
				if len(r) > 0 {
					p.input = string(r[:len(r)-1])
				}
			case tea.KeyRunes:
				if len([]rune(p.input))+len(v.Runes) <= 200 {
					p.input += string(v.Runes)
				}
			case tea.KeySpace:
				if len([]rune(p.input)) < 200 {
					p.input += " "
				}
			}
			return p, nil, false
		}
		switch key {
		case "esc", "q", "ctrl+c":
			return p, nil, true
		case "/":
			p.editing = true
			p.input = p.query
		case "p":
			if p.cursor >= 0 && p.cursor < len(p.data.Files.Entries) {
				e := p.data.Files.Entries[p.cursor]
				if !e.Directory && !e.Symlink {
					p.busy = true
					p.previewTitle = e.Name
					p.previewOffset = 0
					return p, previewWorkspace(e.Path), false
				}
				p.notice = "Selecione um arquivo de texto regular."
			}
		case "x":
			if p.cursor < 0 || p.cursor >= len(p.data.Files.Entries) {
				return p, nil, false
			}
			e := p.data.Files.Entries[p.cursor]
			tool := map[string]string{".json": "jless", ".log": "lnav"}[strings.ToLower(filepath.Ext(e.Name))]
			if tool == "" || e.Directory || e.Symlink {
				p.notice = "X abre somente arquivos .json ou .log regulares."
				return p, nil, false
			}
			cmd, err := workspaceToolCommand([]string{tool, e.Path})
			if err != nil {
				p.notice = safeText(err.Error())
				return p, nil, false
			}
			p.busy = true
			return p, tea.ExecProcess(cmd, func(err error) tea.Msg { return workspaceToolDone{err} }), false
		case "r":
			return p.reload(p.dir, p.query)
		case "backspace", "left":
			if p.query != "" {
				return p.reload(p.dir, "")
			}
			return p.reload(filepath.Dir(p.dir), "")
		case "home":
			p.cursor = 0
		case "end":
			p.cursor = len(p.data.Files.Entries) - 1
		case "up", "k":
			p.cursor--
		case "down", "j":
			p.cursor++
		case "pgup":
			p.cursor -= p.page()
		case "pgdown":
			p.cursor += p.page()
		case "enter", "right":
			if p.cursor >= 0 && p.cursor < len(p.data.Files.Entries) {
				e := p.data.Files.Entries[p.cursor]
				if e.Directory && !e.Symlink {
					return p.reload(e.Path, "")
				}
				if !e.Symlink {
					p.busy = true
					p.previewTitle = e.Name
					p.previewOffset = 0
					return p, previewWorkspace(e.Path), false
				}
				p.notice = "Links simbólicos não são abertos."
			}
		}
		p.clamp()
	}
	return p, nil, false
}
func workspaceLine(s string) string {
	return safeText(strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(s))
}
func (p workspacePanel) view() string {
	w := max(1, p.width)
	colors := paletteFor(p.prefs.Theme)
	var b strings.Builder
	line := func(s string) { b.WriteString(fit(workspaceLine(s), w) + "\n") }
	b.WriteString(colors.title().Render(fit("DarfinOS | Workspace", w)) + "\n")
	if p.height < 5 {
		return b.String() + fit("Amplie o terminal · Esc voltar", w)
	}
	if p.previewing {
		line("Prévia · " + p.previewTitle)
		lines := model{width: w, output: p.preview}.lines()
		page := max(1, p.height-4)
		start := min(p.previewOffset, max(0, len(lines)-page))
		for _, l := range lines[start:min(len(lines), start+page)] {
			b.WriteString(fit(l, w) + "\n")
		}
		return b.String() + fit("↑↓ rolar · Esc voltar · somente leitura", w)
	}
	line(p.dir)
	g := p.data.Git
	git := "Git: " + g.State
	if g.State == "ok" {
		git = fmt.Sprintf("Git: %s · %d alterações", g.Branch, g.Changes)
	}
	line(git)
	o := p.data.Obsidian
	obs := "Obsidian CLI: não detectado"
	if o.Registered != "" {
		obs = "Obsidian CLI: registro detectado"
	} else if o.Executable != "" {
		obs = "Obsidian: executável detectado (CLI não confirmado)"
	}
	line(obs)
	if p.editing {
		line("Busca: " + p.input + "▏")
	} else if p.busy {
		line("Consultando…")
	} else {
		line(fmt.Sprintf("%d itens · busca: %s", len(p.data.Files.Entries), p.query))
	}
	if p.height >= 8 {
		for i := p.top; i < min(len(p.data.Files.Entries), p.top+p.page()); i++ {
			e := p.data.Files.Entries[i]
			kind := "  "
			if e.Project {
				kind = "G "
			} else if e.Directory {
				kind = "/ "
			} else if e.Symlink {
				kind = "@ "
			}
			label := e.Name
			if p.query != "" {
				if rel, err := filepath.Rel(p.dir, e.Path); err == nil {
					label = rel
				}
			}
			row := fit(workspaceLine(p.prefs.cursorPrefix(i == p.cursor)+kind+label), w)
			if i == p.cursor {
				row = colors.selected().Render(row)
			}
			b.WriteString(row + "\n")
		}
		note := p.notice
		if note == "" && (p.data.Files.Truncated || p.data.Files.Skipped > 0) {
			note = "Busca limitada ou diretórios inacessíveis."
		}
		line(note)
		line("↑↓ Enter abrir · P prévia · X ferramenta · / busca")
	}
	return b.String() + fit("Esc voltar · sem execução de arquivos", w)
}
func workspaceObsidianReport() result {
	home, _ := os.UserHomeDir()
	o := workspace.Obsidian(home)
	return result{text: fmt.Sprintf("Obsidian CLI\nRegistro: %s\nExecutável: %s\n%s", o.Registered, o.Executable, o.Note)}
}
func workspaceCLI(args []string) int {
	usage := func() {
		fmt.Println("darfinos workspace list [DIR] | search QUERY [DIR] | git [DIR] | obsidian | note TÍTULO --dir DIR --body TEXTO [--apply] | tool gitui|lnav ARQUIVO|jless ARQUIVO|browsh [URL] | suggest TÓPICO")
	}
	if len(args) == 0 || args[0] == "help" {
		usage()
		return 0
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var value any
	switch args[0] {
	case "tool":
		return runWorkspaceTool(args[1:])
	case "suggest":
		return suggestWorkspace(args[1:])
	case "list", "search":
		query := ""
		rest := args[1:]
		if args[0] == "search" {
			if len(rest) == 0 || strings.TrimSpace(rest[0]) == "" || len([]rune(rest[0])) > 200 {
				usage()
				return 2
			}
			query = rest[0]
			rest = rest[1:]
		}
		if len(rest) > 1 {
			usage()
			return 2
		}
		if len(rest) == 1 {
			dir = rest[0]
		}
		data, e := inspectWorkspace(dir, query)
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			return 1
		}
		value = data
	case "git":
		if len(args) > 2 {
			usage()
			return 2
		}
		if len(args) == 2 {
			dir = args[1]
		}
		dir, e := filepath.Abs(dir)
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			return 1
		}
		value = workspace.Git(context.Background(), dir)
	case "obsidian":
		if len(args) != 1 {
			usage()
			return 2
		}
		home, _ := os.UserHomeDir()
		value = workspace.Obsidian(home)
	case "note":
		if len(args) < 2 {
			usage()
			return 2
		}
		title := args[1]
		dir := ""
		body := ""
		apply := false
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--dir":
				if i+1 >= len(args) {
					usage()
					return 2
				}
				i++
				dir = args[i]
			case "--body":
				if i+1 >= len(args) {
					usage()
					return 2
				}
				i++
				body = args[i]
			case "--apply":
				apply = true
			default:
				usage()
				return 2
			}
		}
		if dir == "" || body == "" {
			usage()
			return 2
		}
		home, e := os.UserHomeDir()
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			return 1
		}
		if !apply {
			value = workspace.PreviewNote(home, dir, title, body)
			break
		}
		path, e := workspace.WriteNote(home, dir, title, body)
		if e != nil {
			fmt.Fprintln(os.Stderr, "DarfinOS:", e)
			return 2
		}
		fmt.Println("Nota criada:", path)
		return 0
	default:
		usage()
		return 2
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func previewWorkspace(path string) tea.Cmd {
	return func() tea.Msg {
		f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if e != nil {
			return workspacePreview{err: e}
		}
		defer f.Close()
		info, e := f.Stat()
		if e != nil {
			return workspacePreview{err: e}
		}
		if !info.Mode().IsRegular() {
			return workspacePreview{err: fmt.Errorf("somente arquivos regulares")}
		}
		raw, e := io.ReadAll(io.LimitReader(f, 16385))
		if e != nil {
			return workspacePreview{err: e}
		}
		truncated := len(raw) > 16384
		if truncated {
			raw = raw[:16384]
			for len(raw) > 0 && !utf8.Valid(raw) && len(raw) > 16380 {
				raw = raw[:len(raw)-1]
			}
		}
		if !utf8.Valid(raw) || strings.ContainsRune(string(raw), 0) {
			return workspacePreview{err: fmt.Errorf("arquivo binário ou codificação não suportada")}
		}
		out := safeText(string(raw))
		if truncated {
			out += "\n\n[Prévia limitada a 16 KiB]"
		}
		return workspacePreview{text: out}
	}
}
