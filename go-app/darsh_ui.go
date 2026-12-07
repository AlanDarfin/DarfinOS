package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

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
	pending string
	done    bool
	err     error
	width   int
	height  int
	prefs   uiPrefs
	history bool
	sanitizer terminalSanitizer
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
			select {
			case ch <- darshOutputMsg{line: string(append([]byte(nil), p...))}:
			default:
				// Keep the PTY reader non-blocking if the UI is being resized or
				// closed. The display is a bounded tail, not an audit log.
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

// splitPTYOutput preserves a partial final line between arbitrary PTY reads.
// PTYs are byte streams; a read boundary has no relationship to a newline.
func splitPTYOutput(pending string, chunk string) ([]string, string) {
	combined := pending + chunk
	parts := strings.Split(combined, "\n")
	if len(parts) == 1 {
		return nil, parts[0]
	}
	lines := parts[:len(parts)-1]
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines, parts[len(parts)-1]
}


// terminalSanitizer keeps printable text and SGR color formatting while
// dropping cursor control, clipboard OSC, hyperlinks, and other terminal
// control strings. State survives PTY read boundaries.
type terminalSanitizer struct {
	state       uint8
	csi         string
	utf8Pending string
}

const (
	terminalText uint8 = iota
	terminalEscape
	terminalCSI
	terminalOSC
	terminalOSCEscape
	terminalString
	terminalStringEscape
	terminalDiscardCSI
)

func validSGRParams(params string) bool {
	for i := 0; i < len(params); i++ {
		c := params[i]
		if (c < '0' || c > '9') && c != ';' && c != ':' {
			return false
		}
	}
	return true
}

func (s *terminalSanitizer) Write(chunk string) string {
	var out strings.Builder
	input := s.utf8Pending + chunk
	s.utf8Pending = ""
	for i := 0; i < len(input); {
		c := input[i]
		// Decode non-ASCII text as UTF-8 instead of forwarding arbitrary high
		// bytes. This rejects raw 8-bit C1 controls and their UTF-8 encodings
		// without corrupting ordinary multibyte text split across PTY reads.
		if s.state == terminalText && c >= 0x80 {
			if !utf8.FullRuneInString(input[i:]) {
				s.utf8Pending = input[i:]
				break
			}
			r, size := utf8.DecodeRuneInString(input[i:])
			if (r != utf8.RuneError || size > 1) && !unicode.IsControl(r) {
				out.WriteString(input[i : i+size])
			}
			i += size
			continue
		}
		switch s.state {
		case terminalText:
			switch {
			case c == 0x1b:
				s.state = terminalEscape
			case c == '\n' || c == '\t':
				out.WriteByte(c)
			case c >= 0x20 && c != 0x7f:
				out.WriteByte(c)
			}
		case terminalEscape:
			switch c {
			case '[':
				s.csi = ""
				s.state = terminalCSI
			case ']':
				s.state = terminalOSC
			case 'P', '^', '_', 'X':
				s.state = terminalString
			default:
				s.state = terminalText
			}
		case terminalCSI:
			if c >= 0x40 && c <= 0x7e {
				if c == 'm' && validSGRParams(s.csi) {
					out.WriteString("\x1b[")
					out.WriteString(s.csi)
					out.WriteByte(c)
				}
				s.csi = ""
				s.state = terminalText
			} else if c == 0x1b {
				s.csi = ""
				s.state = terminalEscape
			} else if len(s.csi) < 128 {
				s.csi += string(c)
			} else {
				s.csi = ""
				s.state = terminalDiscardCSI
			}
		case terminalDiscardCSI:
			if c >= 0x40 && c <= 0x7e {
				s.state = terminalText
			}
		case terminalOSC:
			if c == 0x07 {
				s.state = terminalText
			} else if c == 0x1b {
				s.state = terminalOSCEscape
			}
		case terminalOSCEscape:
			if c == '\\' || c == 0x07 {
				s.state = terminalText
			} else if c != 0x1b {
				s.state = terminalOSC
			}
		case terminalString:
			if c == 0x1b {
				s.state = terminalStringEscape
			}
		case terminalStringEscape:
			if c == '\\' {
				s.state = terminalText
			} else if c != 0x1b {
				s.state = terminalString
			}
		}
		i++
	}
	return out.String()
}

// darshKeyBytes translates Bubble Tea keys into the byte sequences expected by
// a normal interactive terminal. This keeps readline shortcuts and navigation
// working instead of forwarding only printable characters.
func darshKeyBytes(key tea.KeyMsg) ([]byte, bool) {
	switch key.String() {
	case "enter":
		return []byte("\r"), true
	case "backspace":
		return []byte{0x7f}, true
	case "tab":
		return []byte("\t"), true
	case "up":
		return []byte("\x1b[A"), true
	case "down":
		return []byte("\x1b[B"), true
	case "right":
		return []byte("\x1b[C"), true
	case "left":
		return []byte("\x1b[D"), true
	case "home", "ctrl+a":
		return []byte{0x01}, true
	case "end", "ctrl+e":
		return []byte{0x05}, true
	case "delete":
		return []byte("\x1b[3~"), true
	case "ctrl+d":
		return []byte{0x04}, true
	case "ctrl+u":
		return []byte{0x15}, true
	case "ctrl+w":
		return []byte{0x17}, true
	case "ctrl+l":
		return []byte{0x0c}, true
	case "ctrl+z":
		return []byte{0x1a}, true
	}
	if key.Type == tea.KeyRunes {
		return []byte(string(key.Runes)), true
	}
	return nil, false
}

func (r darshRunner) update(msg tea.Msg) (darshRunner, tea.Cmd, bool) {
	switch v := msg.(type) {
	case darshOutputMsg:
		clean := r.sanitizer.Write(v.line)
		lines, pending := splitPTYOutput(r.pending, clean)
		// A child can emit an unbroken stream (for example, a progress
		// indicator). Bound the unfinished line just like the visible history.
		if len(pending) > 16*1024 {
			pending = pending[len(pending)-(16*1024):]
		}
		r.pending = pending
		r.output = append(r.output, lines...)
		if len(r.output) > 400 {
			r.output = r.output[len(r.output)-400:]
		}
	case darshDoneMsg:
		if r.pending != "" {
			r.output = append(r.output, strings.TrimSuffix(r.pending, "\r"))
			r.pending = ""
		}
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
		if v.String() == "ctrl+c" {
			if r.session != nil {
				_ = r.session.Signal(os.Interrupt)
			}
		} else if data, ok := darshKeyBytes(v); ok && r.session != nil {
			_ = r.session.Feed(data)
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
	lines := r.output
	if r.pending != "" {
		lines = append(append([]string(nil), lines...), r.pending)
	}
	for _, line := range lines[len(lines)-min(limit, len(lines)):] {
		b.WriteString(fit(line, w) + "\n")
	}
	if r.done {
		if r.err != nil {
			b.WriteString(p.title().Render(fit("Encerrado: "+safeText(r.err.Error()), w)))
		} else {
			b.WriteString(p.title().Render(fit("Sessão encerrada. Esc voltar.", w)))
		}
	} else {
		b.WriteString(p.muted().Render(fit("Enter executar · setas/readline · Ctrl+C interrompe · Ctrl+D encerra entrada · Esc após sair", w)))
	}
	return strings.TrimRight(b.String(), "\n")
}
