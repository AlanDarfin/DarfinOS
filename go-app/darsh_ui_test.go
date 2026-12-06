package main

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDarshEmbeddedRejectsInvalidProfile(t *testing.T) {
	if _, _, err := newDarshRunner(t.TempDir(), "injected", 80, 24, uiPrefs{}); err == nil {
		t.Fatal("invalid profile accepted")
	}
}

func TestDarshEmbeddedRunnerViewAndLifecycle(t *testing.T) {
	ch := make(chan tea.Msg)
	close(ch)
	r := darshRunner{ch: ch, profile: "gruvbox", width: 48, height: 12}
	next, _, _ := r.update(darshOutputMsg{line: "bem-vindo ao Darsh\n"})
	r = next
	if !strings.Contains(r.view(), "bem-vindo ao Darsh") || !strings.Contains(r.view(), "Darsh · gruvbox") {
		t.Fatalf("view: %s", r.view())
	}
	// Keys are harmless without a live session: no panic, no cmd needed.
	next, _, _ = r.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ls")})
	r = next
	next, _, _ = r.update(tea.KeyMsg{Type: tea.KeyEnter})
	r = next
	next, cmd, _ := r.update(darshDoneMsg{})
	r = next
	if !r.done || cmd != nil {
		t.Fatalf("done state: %+v", r)
	}
	_, _, closed := r.update(tea.KeyMsg{Type: tea.KeyEsc})
	if !closed {
		t.Fatal("esc must close a finished Darsh session")
	}
}

func TestDarshPTYOutputKeepsPartialLines(t *testing.T) {
	lines, pending := splitPTYOutput("", "prompt")
	if len(lines) != 0 || pending != "prompt" {
		t.Fatalf("first chunk: lines=%v pending=%q", lines, pending)
	}
	lines, pending = splitPTYOutput(pending, " > echo ok\r\nnext")
	if !reflect.DeepEqual(lines, []string{"prompt > echo ok"}) || pending != "next" {
		t.Fatalf("second chunk: lines=%v pending=%q", lines, pending)
	}
	lines, pending = splitPTYOutput(pending, "\n")
	if !reflect.DeepEqual(lines, []string{"next"}) || pending != "" {
		t.Fatalf("third chunk: lines=%v pending=%q", lines, pending)
	}
}

func TestDarshKeyTranslation(t *testing.T) {
	cases := []struct {
		key  tea.KeyMsg
		want []byte
	}{
		{tea.KeyMsg{Type: tea.KeyEnter}, []byte("\r")},
		{tea.KeyMsg{Type: tea.KeyTab}, []byte("\t")},
		{tea.KeyMsg{Type: tea.KeyUp}, []byte("\x1b[A")},
		{tea.KeyMsg{Type: tea.KeyDown}, []byte("\x1b[B")},
		{tea.KeyMsg{Type: tea.KeyLeft}, []byte("\x1b[D")},
		{tea.KeyMsg{Type: tea.KeyRight}, []byte("\x1b[C")},
		{tea.KeyMsg{Type: tea.KeyHome}, []byte{0x01}},
		{tea.KeyMsg{Type: tea.KeyEnd}, []byte{0x05}},
		{tea.KeyMsg{Type: tea.KeyDelete}, []byte("\x1b[3~")},
		{tea.KeyMsg{Type: tea.KeyCtrlD}, []byte{0x04}},
	}
	for _, tc := range cases {
		got, ok := darshKeyBytes(tc.key)
		if !ok || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("key %q: got %v, %v; want %v", tc.key.String(), got, ok, tc.want)
		}
	}
}

func TestDarshEmbeddedRouteExists(t *testing.T) {
	for _, mobile := range []bool{true, false} {
		found := false
		for _, r := range routes(mobile) {
			if len(r.args) == 1 && r.args[0] == "darsh-embedded" {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing embedded Darsh route (mobile=%v)", mobile)
		}
	}
}

func TestDarshTerminalSanitizerKeepsSGRAndDropsHostControls(t *testing.T) {
	var s terminalSanitizer
	first := s.Write("safe\x1b]52;c;Zm9v")
	if first != "safe" {
		t.Fatalf("OSC payload leaked: %q", first)
	}
	second := s.Write("YmFy\x07done\x1b[31mred\x1b[2Jclear\x1b]8;;https://evil.invalid\x1b\\link")
	want := "done\x1b[31mredclearlink"
	if second != want {
		t.Fatalf("sanitized output = %q, want %q", second, want)
	}
}

func TestDarshTerminalSanitizerHandlesSplitSequences(t *testing.T) {
	var s terminalSanitizer
	if got := s.Write("prompt\x1b[3"); got != "prompt" {
		t.Fatalf("first chunk = %q", got)
	}
	if got := s.Write("1mred\x1bPprivate"); got != "\x1b[31mred" {
		t.Fatalf("second chunk = %q", got)
	}
	if got := s.Write("payload\x1b\\plain\x00text\r\n"); got != "plaintext\n" {
		t.Fatalf("third chunk = %q", got)
	}
}

func TestDarshTerminalSanitizerRejectsNonSGRCSI(t *testing.T) {
	var s terminalSanitizer
	got := s.Write("\x1b[?25lhidden\x1b[2Kvisible\x1b[38;2;255;180;0mcolor")
	want := "hiddenvisible\x1b[38;2;255;180;0mcolor"
	if got != want {
		t.Fatalf("sanitized output = %q, want %q", got, want)
	}
}

func TestDarshTerminalSanitizerRejectsC1AndPreservesUTF8(t *testing.T) {
	var s terminalSanitizer
	if got := s.Write("café 世界 🦊 "); got != "café 世界 🦊 " {
		t.Fatalf("UTF-8 text changed: %q", got)
	}
	// Raw 8-bit CSI and its UTF-8 C1 encoding must not reach the terminal.
	got := s.Write("safe" + string([]byte{0x9b}) + "31mraw" + string([]byte{0xc2, 0x9b}) + "2Jtail")
	if got != "safe31mraw2Jtail" {
		t.Fatalf("C1 control leaked or text lost: %q", got)
	}
	if got := s.Write("split-\xc3"); got != "split-" {
		t.Fatalf("incomplete rune emitted: %q", got)
	}
	if got := s.Write("\xa9-ok"); got != "é-ok" {
		t.Fatalf("split UTF-8 rune lost: %q", got)
	}
}

func TestDarshTerminalSanitizerRejectsNonSGRCSI(t *testing.T) {
	var s terminalSanitizer
	got := s.Write("\x1b[?25lhidden\x1b[2Kvisible\x1b[38;2;255;180;0mcolor")
	want := "hiddenvisible\x1b[38;2;255;180;0mcolor"
	if got != want {
		t.Fatalf("sanitized output = %q, want %q", got, want)
	}
}
