package main

import (
	"context"
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
	tea "github.com/charmbracelet/bubbletea"
)

type starshipUIEngine struct {
	fakeNative
	chosen *string
}

func (f starshipUIEngine) Plan(_ context.Context, id string) (suite.Plan, error) {
	*f.chosen = id
	return suite.Plan{Profile: id, Target: "/tmp/starship.toml", Content: []byte(strings.Repeat("line\n", 32))}, nil
}

func TestChooseAndReviewStarshipInNativePanel(t *testing.T) {
	id := ""
	p := newNativePanel(starshipUIEngine{fakeNative{"success"}, &id}, 40, 10, uiPrefs{Theme: "mono"})
	p, _, _ = p.update(tea.KeyMsg{Type: tea.KeyRight})
	p, cmd, _ := p.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("no Starship review")
	}
	p, _, _ = p.update(cmd())
	if id != suite.StarshipProfileID || p.screen != "review" || p.running {
		t.Fatal(id, p.screen)
	}
	_, cmd, _ = p.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("applied without reading review")
	}
	p, _, _ = p.update(tea.KeyMsg{Type: tea.KeyEnd})
	p, cmd, _ = p.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !p.running {
		t.Fatal("review did not authorize application")
	}
	p, cmd, _ = p.update(cmd())
	for cmd != nil {
		p, cmd, _ = p.update(cmd())
	}
	if p.screen != "result" || p.running {
		t.Fatal(p.screen)
	}
}
