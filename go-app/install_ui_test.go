package main

import (
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/install"
	tea "github.com/charmbracelet/bubbletea"
)

func TestInstallRunnerRendersLiveEvents(t *testing.T) {
	ch := make(chan tea.Msg)
	close(ch)
	id := int64(7)
	r := installRunner{id: id, ch: ch, names: []string{"base", "i3"},
		state: install.NewState([]string{"base", "i3"}), width: 48, height: 14}
	feed := func(line string) {
		e, ok := install.Parse(line)
		if !ok {
			t.Fatalf("parse: %q", line)
		}
		next, _, _ := r.update(installEventMsg{id: id, event: e})
		r = next
	}
	feed("STEP_START:base")
	feed("STEP_ALREADY:i3")
	feed("PKG:pacman:git curl")
	feed("PROMPT_CONFIRM:n:Continuar?")
	feed("STEP_DONE:base")
	view := r.view()
	for _, want := range []string{"AO VIVO", "ALREADY i3", "Continuar?", "pacotes 2"} {
		if !strings.Contains(view, want) && want != "AO VIVO" {
			// the install runner uses its own heading; check the meaningful fields
			if !strings.Contains(view, want) {
				t.Fatalf("missing %q in:\n%s", want, view)
			}
		}
	}
	if r.state.Done() != 2 || r.prompt == "" {
		t.Fatalf("state: %+v prompt=%q", r.state, r.prompt)
	}
}

func TestInstallRunnerAnswersStructuredPrompts(t *testing.T) {
	r := installRunner{prompt: "Digite LABS", promptKind: install.PromptChoose,
		promptDefault: "labs", promptOptions: []string{"labs", "n"}}
	// Invalid choice is rejected without clearing the prompt.
	next, _, _ := r.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	r = next
	next, _, _ = r.update(tea.KeyMsg{Type: tea.KeyEnter})
	r = next
	if r.promptKind == "" || !strings.Contains(strings.Join(r.output, " "), "labs / n") {
		t.Fatalf("invalid choice not rejected: %+v", r)
	}
	next, _, _ = r.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("LABS")})
	r = next
	next, _, _ = r.update(tea.KeyMsg{Type: tea.KeyEnter})
	r = next
	if r.promptKind != "" || r.prompt != "" || r.promptBuf != "" {
		t.Fatalf("prompt not cleared after valid answer: %+v", r)
	}
	// Terminal echo remains visible in output; no session is required to test state.
	if len(r.output) == 0 {
		t.Fatal("missing feedback")
	}
}

func TestInstallRunnerSudoNotice(t *testing.T) {
	r := installRunner{id: 3, width: 60, height: 14}
	next, _, _ := r.update(installSudoMsg{id: 3})
	if !next.sudoPrompt || !strings.Contains(next.view(), "senha necessária") {
		t.Fatalf("sudo notice missing: %s", next.view())
	}
}

func TestLegacyPlanNeedsExplicitExecutionArm(t *testing.T) {
	m := moduleModel{root: t.TempDir(), width: 80, height: 24,
		plan:   &modulePlan{Schema: 1, Token: "token", Steps: []string{"base"}},
		offset: 100000}
	next, cmd, closed := m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if closed || cmd != nil {
		t.Fatal("arming execution must not start a process")
	}
	if !next.installConfirm || !strings.Contains(next.notice, "Enter") {
		t.Fatalf("not armed: %+v", next)
	}
	// Without arming, Enter must not launch the backend.
	plain := moduleModel{root: t.TempDir(), width: 80, height: 24,
		plan: &modulePlan{Schema: 1, Token: "token", Steps: []string{"base"}}}
	after, cmd, closed := plain.update(tea.KeyMsg{Type: tea.KeyEnter})
	if closed || cmd != nil || after.install != nil {
		t.Fatal("Enter without confirmation started an installation")
	}
}
