package main

import (
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
	tea "github.com/charmbracelet/bubbletea"
)

func TestNotebookReviewRequiresEndBeforeApplying(t *testing.T) {
	p := newNativePanel(fakeNative{"success"}, 80, 10, uiPrefs{Theme: "mono"})
	p, _, _ = p.update(tea.KeyMsg{Type: tea.KeyRight})
	p, _, _ = p.update(tea.KeyMsg{Type: tea.KeyRight})
	if !strings.Contains(p.view(), suite.NotebookProfileID) {
		t.Fatal("notebook is not selectable")
	}
	if _, cmd, _ := p.update(tea.KeyMsg{Type: tea.KeyEnter}); cmd == nil {
		t.Fatal("no native review")
	}
	plan := suite.Plan{Profile: suite.NotebookProfileID}
	for range 12 {
		plan.Files = append(plan.Files, suite.FileChange{Path: ".config/i3/config", Before: "absent", After: "checksum"})
	}
	p, _, _ = p.update(nativePlanMsg{p: plan})
	if !strings.Contains(p.reviewBody(), "criar · .config/i3/config") {
		t.Fatal(p.reviewBody())
	}
	p, cmd, _ := p.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || p.running {
		t.Fatal("skipped review")
	}
	p, _, _ = p.update(tea.KeyMsg{Type: tea.KeyEnd})
	p, cmd, _ = p.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !p.running {
		t.Fatal("could not confirm after review")
	}
}
