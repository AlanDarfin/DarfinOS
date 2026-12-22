package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/install"
	tea "github.com/charmbracelet/bubbletea"
)

// installOutputMsg carries terminal output from the child process. Sudo input
// is echoed by the PTY; it is never placed on the structured event channel.
type installOutputMsg struct {
	id   int64
	line string
}

// installSudoMsg signals that a native sudo password prompt appeared on the PTY.
type installSudoMsg struct{ id int64 }

// installDoneMsg is emitted once the child exits and both readers drained.
type installDoneMsg struct {
	id  int64
	err error
}

// installRunner is a Bubble Tea view of one legacy installer execution driven
// entirely from Go. It never starts libalpm or Polkit itself.
type installRunner struct {
	id            int64
	ch            <-chan tea.Msg
	session       *install.Session
	names         []string
	state         install.State
	prompt        string
	promptKind    string
	promptDefault string
	promptOptions []string
	promptBuf     string
	sudoPrompt    bool
	output        []string
	done          bool
	err           error
	width         int
	height        int
	prefs         uiPrefs
}

// beginInstall starts the existing Bash backend on a Go-owned PTY. The caller
// must have already reviewed the plan and confirmed execution explicitly.
func beginInstall(root string, ids []string, w, h int, prefs uiPrefs) (installRunner, tea.Cmd, error) {
	if len(ids) == 0 {
		return installRunner{}, nil, os.ErrInvalid
	}
	id := time.Now().UnixNano()
	ch := make(chan tea.Msg, 256)
	argv := []string{"bash", filepath.Join(root, "DarfinOSInstallScript.sh"), "--only", strings.Join(ids, ",")}
	cb := install.Callbacks{
		Event: func(line string) {
			event, ok := install.Parse(line)
			if !ok {
				return
			}
			select {
			case ch <- installEventMsg{id: id, event: event}:
			default: // UI is behind; drop a line rather than block the child
			}
		},
		Output: func(p []byte) {
			for _, line := range strings.Split(strings.TrimRight(string(p), "\r\n"), "\n") {
				if line == "" {
					continue
				}
				select {
				case ch <- installOutputMsg{id: id, line: strings.TrimRight(line, "\r")}:
				default:
				}
			}
		},
		Prompt: func() {
			select {
			case ch <- installSudoMsg{id: id}:
			default:
			}
		},
	}
	session, err := install.Start(root, nil, argv, cb)
	if err != nil {
		return installRunner{}, nil, err
	}
	r := installRunner{id: id, ch: ch, session: session, names: ids,
		state: install.NewState(ids), width: w, height: h, prefs: prefs}
	go func() {
		err := session.Wait()
		ch <- installDoneMsg{id: id, err: err}
		close(ch)
	}()
	return r, r.next(), nil
}

func (r installRunner) next() tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-r.ch
		if !ok {
			return nil
		}
		return msg
	}
}

func (r installRunner) update(msg tea.Msg) (installRunner, tea.Cmd, bool) {
	switch v := msg.(type) {
	case installEventMsg:
		if v.id != r.id {
			return r, nil, false
		}
		if v.event.Kind == install.PromptConfirm || v.event.Kind == install.PromptChoose {
			r.prompt = v.event.Question
			r.promptKind = v.event.Kind
			r.promptDefault = v.event.Default
			r.promptBuf = ""
			r.promptOptions = nil
			if v.event.Kind == install.PromptChoose {
				for _, opt := range strings.Split(v.event.Options, "/") {
					if opt = strings.TrimSpace(opt); opt != "" {
						r.promptOptions = append(r.promptOptions, opt)
					}
				}
			}
		} else {
			r.state.Ensure(v.event.Step)
			r.state.Apply(v.event)
		}
	case installSudoMsg:
		if v.id == r.id {
			r.sudoPrompt = true
		}
	case installOutputMsg:
		if v.id == r.id {
			r.output = append(r.output, v.line)
			if len(r.output) > 200 {
				r.output = r.output[len(r.output)-200:]
			}
		}
	case installDoneMsg:
		if v.id == r.id {
			r.done = true
			r.err = v.err
			r.prompt = ""
			r.promptKind = ""
			r.sudoPrompt = false
			return r, nil, false
		}
	case tea.WindowSizeMsg:
		r.width, r.height = v.Width, v.Height
	case tea.KeyMsg:
		if v.String() == "ctrl+c" && !r.done && r.session != nil {
			_ = r.session.Signal(os.Interrupt)
		}
		if r.done && (v.String() == "esc" || v.String() == "q" || v.String() == "enter") {
			return r, nil, true
		}
		if r.done {
			break
		}
		if r.promptKind != "" {
			r.answerPrompt(v)
		} else if r.session != nil {
			r.forwardTerminalKey(v)
		}
	}
	if !r.done {
		return r, r.next(), false
	}
	return r, nil, false
}

func (r *installRunner) forwardTerminalKey(key tea.KeyMsg) {
	switch key.String() {
	case "enter":
		_ = r.session.Feed([]byte("\r"))
		r.sudoPrompt = false
	case "backspace":
		_ = r.session.Feed([]byte("\x7f"))
	case "tab":
		_ = r.session.Feed([]byte("\t"))
	case "up":
		_ = r.session.Feed([]byte("\x1b[A"))
	case "down":
		_ = r.session.Feed([]byte("\x1b[B"))
	case "right":
		_ = r.session.Feed([]byte("\x1b[C"))
	case "left":
		_ = r.session.Feed([]byte("\x1b[D"))
	default:
		if key.Type == tea.KeyRunes {
			_ = r.session.Feed([]byte(string(key.Runes)))
		}
	}
}

// answerPrompt writes the structured answer to the installer's PTY so Bash's
// read -rp in confirm()/choose() can continue. Invalid choices are rejected
// without sending anything; Enter alone uses the declared default.
func (r *installRunner) answerPrompt(key tea.KeyMsg) {
	switch key.String() {
	case "backspace":
		if len(r.promptBuf) > 0 {
			_, size := utf8.DecodeLastRuneInString(r.promptBuf)
			r.promptBuf = r.promptBuf[:len(r.promptBuf)-size]
		}
		return
	case "enter":
		answer := strings.TrimSpace(r.promptBuf)
		if answer == "" {
			answer = r.promptDefault
		}
		if r.promptKind == install.PromptChoose && len(r.promptOptions) > 0 {
			valid := false
			for _, option := range r.promptOptions {
				if strings.EqualFold(answer, option) {
					answer = option
					valid = true
					break
				}
			}
			if !valid {
				r.output = append(r.output, "Opções válidas: "+strings.Join(r.promptOptions, " / "))
				r.promptBuf = ""
				return
			}
		} else if r.promptKind == install.PromptConfirm {
			lower := strings.ToLower(answer)
			switch lower {
			case "s", "sim", "y", "yes", "n", "nao", "não", "no":
			default:
				r.output = append(r.output, "Responda s/sim/y/yes ou n/não/no (Enter usa o padrão).")
				r.promptBuf = ""
				return
			}
		}
		_ = r.session.Feed([]byte(answer + "\n"))
		r.prompt, r.promptKind, r.promptDefault, r.promptOptions, r.promptBuf = "", "", "", nil, ""
	case "esc":
		r.promptBuf = ""
		r.output = append(r.output, "Esc não responde ao instalador; use Enter para o padrão ou Ctrl+C para interromper.")
	default:
		if key.Type == tea.KeyRunes && len(r.promptBuf) < 160 {
			r.promptBuf += string(key.Runes)
		}
	}
}

func (r installRunner) view() string {
	w := max(1, r.width)
	p := paletteFor(r.prefs.Theme)
	var b strings.Builder
	b.WriteString(p.title().Render(fit(r.prefs.iconPrefix("history")+"Instalação · monitor Go", w)) + "\n")
	total := len(r.names)
	filled := r.state.Done() * max(1, min(18, w-10)) / max(1, total)
	b.WriteString(fit("DONE "+fmt.Sprint(r.state.Done())+"/"+fmt.Sprint(total)+" · pacotes "+fmt.Sprint(len(r.state.Packages)), w) + "\n")
	b.WriteString(fit(strings.Repeat("=", filled)+strings.Repeat("-", max(1, min(18, w-10))-filled), w) + "\n")
	if r.prompt != "" {
		b.WriteString(p.title().Render(fit("AGUARDANDO RESPOSTA: "+r.prompt, w)) + "\n")
		b.WriteString(fit("> "+r.promptBuf, w) + "\n")
		b.WriteString(p.muted().Render(fit("Enter envia / usa padrão · Ctrl+C interrompe.", w)) + "\n")
	} else if r.sudoPrompt {
		b.WriteString(p.title().Render(fit("[sudo] senha necessária: digite no terminal (não é lida pelo Go).", w)) + "\n")
	}
	limit := max(1, r.height-7)
	for _, name := range r.names {
		status := r.state.Statuses[name]
		if status == "" {
			status = "PEND"
		}
		b.WriteString(fit(r.prefs.iconPrefix(runIcon(status))+safeText(status+" "+name), w) + "\n")
	}
	if len(r.output) > 0 && r.height > 8 {
		for _, line := range r.output[len(r.output)-min(limit, len(r.output)):] {
			b.WriteString(p.muted().Render(fit("  "+line, w)) + "\n")
		}
	}
	if r.done {
		if r.err != nil {
			b.WriteString(p.title().Render(fit("Encerrado: "+safeText(r.err.Error()), w)) + "\n")
		} else {
			b.WriteString(p.title().Render(fit("Concluído. Revise o log antes de repetir.", w)) + "\n")
		}
		b.WriteString(p.muted().Render(fit("Esc voltar", w)))
	} else {
		b.WriteString(p.muted().Render(fit("Ctrl+C interromper · eventos via FD dedicado", w)))
	}
	return strings.TrimRight(b.String(), "\n")
}
