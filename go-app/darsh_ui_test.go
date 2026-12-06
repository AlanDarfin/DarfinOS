package main

import (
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
	next, _, _ := r.update(darshOutputMsg{line: "bem-vindo ao Darsh"})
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
