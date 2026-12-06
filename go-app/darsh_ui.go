package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/install"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
	tea "github.com/charmbracelet/bubbletea"
)

// darshRunner hosts a Darsh shell inside the Go UI. It reuses the install PTY
// layer but never installs packages or changes the login shell.
type darshRunner struct {
	ch      <-chan tea.Msg
	session *install.Session
	profile string
	output  []string
	prompt  string
	done    bool
	err     error
	width   int
	height  int
	prefs   uiPrefs
	history bool
}

type darshOutputMsg struct {
	line string
}

type darshDoneMsg struct {
	err error
}

// newDarshRunner validates the environment and starts an isolated Bash session
// with the project's Darsh profile. History stays under private XDG state.
func newDarshRunner(root string, profile string, w, h int, prefs uiPrefs) (darshRunner, tea.Cmd, error) {
	if profile == "" {
		profile = "gruvbox"
	}
	if profile != "gruvbox" && profile != "minimal" && profile != "plain" {
		return darshRunner{}, nil, fmt.Errorf("perfil Darsh inválido: %s", profile)
	}
	platform := suite.Detect(context.Background())
	report := inspectDarsh(root, platform)
	if !report.Eligible {
		return darshRunner{}, nil, fmt.Errorf("%s", report.Reason)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return darshRunner{}, nil, err
	}
	history, historyErr := suite.DarshHistory(home, os.Getenv("XDG_STATE_HOME"))
	if historyErr != nil {
		// Private history is optional; the shell still works without it.
		history = ""
	}
	rcfile := filepath.Join(root, "shell/darsh.bash")
	argv := []string{"bash", "--noprofile", "--rcfile", rcfile, "-i"}
	ch := make(chan tea.Msg, 256)
	session, err := install.Start(root, darshEnv(os.Environ(), profile, history), argv, install.Callbacks{
		Output: func(p []byte) {
			for _, line := range strings.Split(strings.TrimRight(string(p), "\r\n"), "\n") {
				if line != "" {
					select {
					case ch <- darshOutputMsg{line: strings.TrimRight(line, "\r")}:
					default:
					}
				}
			}
		},
	})
	if err != nil {
		return darshRunner{}, nil, err
	}
	_ = session.Resize(h, w)
	r := darshRunner{ch: ch, session: session, profile: profile, width: w, height: h,
		prefs: prefs, history: history != ""}
	go func() {
		err := session.Wait()
		ch <- darshDoneMsg{err: err}
		close(ch)
	}()
	return r, r.next(), nil
}

func (r darshRunner) next() tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-r.ch
		if !ok {
			return nil
		}
		return msg
	}
}

func (r darshRunner) update(msg tea.Msg) (darshRunner, tea.Cmd, bool) {
	switch v := msg.(type) {
	case darshOutputMsg:
		r.output = append(r.output, v.line)
		if len(r.output) > 400 {
			r.output = r.output[len(r.output)-400:]
		}
	case darshDoneMsg:
		r.done = true
		r.err = v.err
		return r, nil, false
	case tea.WindowSizeMsg:
		r.width, r.height = v.Width, v.Height
		if r.session != nil {
			_ = r.session.Resize(v.Height, v.Width)
		}
	case tea.KeyMsg:
		if r.done {
			if v.String() == "esc" || v.String() == "q" || v.String() == "enter" {
				return r, nil, true
			}
			return r, nil, false
		}
		switch v.String() {
		case "ctrl+c":
			if r.session != nil {
				_ = r.session.Signal(os.Interrupt)
			}
		case "backspace":
			if r.session != nil {
				_ = r.session.Feed([]byte("\x7f"))
			}
		case "enter":
			if r.session != nil {
				_ = r.session.Feed([]byte("\r"))
			}
		default:
			if v.Type == tea.KeyRunes && r.session != nil {
				_ = r.session.Feed([]byte(string(v.Runes)))
			}
		}
	}
	if !r.done {
		return r, r.next(), false
	}
	return r, nil, false
}

func (r darshRunner) view() string {
	w := max(1, r.width)
	p := paletteFor(r.prefs.Theme)
	var b strings.Builder
	b.WriteString(p.title().Render(fit(r.prefs.iconPrefix("terminal")+"Darsh · "+r.profile, w)) + "\n")
	limit := max(1, r.height-3)
	for _, line := range r.output[len(r.output)-min(limit, len(r.output)):] {
		b.WriteString(fit(line, w) + "\n")
	}
	if r.done {
		if r.err != nil {
			b.WriteString(p.title().Render(fit("Encerrado: "+safeText(r.err.Error()), w)))
		} else {
			b.WriteString(p.title().Render(fit("Sessão encerrada. Esc voltar.", w)))
		}
	} else {
		b.WriteString(p.muted().Render(fit("Terminal integrado · Ctrl+C interrompe · Esc só após sair", w)))
	}
	return strings.TrimRight(b.String(), "\n")
}
