package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	for _, mobile := range []bool{false, true} {
		found := false
		for _, r := range routes(mobile) {
			if len(r.args) > 0 && r.args[0] == "mobile-home" {
				found = true
			}
		}
		if found != mobile {
			t.Fatal("mobile route mismatch")
		}
	}
}
func TestSafeText(t *testing.T) {
	if strings.Contains(safeText("\x1b[31mhello"), "\x1b") {
		t.Fatal("escape leaked")
	}
}
func TestNavigation(t *testing.T) {
	m := model{items: routes(false), width: 30, height: 8}
	for i := 0; i < 50; i++ {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = next.(model)
	}
	if m.cursor != len(m.items)-1 || m.top > m.cursor {
		t.Fatal("cursor bounds")
	}
	if !strings.Contains(m.View(), "Manutenção") {
		t.Fatal("selected entry hidden")
	}
}
func TestNestedCompletions(t *testing.T) {
	for _, want := range []string{"browsh", "update", "upgrade", "--apply", "portable-plan", "labs", "services", "list", "plan", "networkmanager", "maintenance", "report"} {
		if !strings.Contains(bashCompletion, want) || !strings.Contains(fishCompletion, want) || !strings.Contains(zshCompletion, want) {
			t.Fatalf("completion missing %q", want)
		}
	}
	if !strings.Contains(fishCompletion, "__fish_seen_subcommand_from workspace; and __fish_seen_subcommand_from tool") {
		t.Fatal("Fish workspace tool completion must be scoped to the nested command")
	}
	if !strings.Contains(fishCompletion, "__fish_seen_subcommand_from ui; and __fish_seen_subcommand_from art") {
		t.Fatal("Fish UI art completion missing")
	}
}

func TestCommandNoShell(t *testing.T) {
	r := route{"", "darfinos_indie.py", []string{"plan", "a; echo b"}, false}
	cmd := command("/tmp/backend", r)
	if cmd.Args[3] != "a; echo b" || cmd.Dir != "/tmp/backend" {
		t.Fatal("argument changed")
	}
}

func TestNativeControlReadOnlyCommandsAllowed(t *testing.T) {
	for _, args := range [][]string{
		{"control", "maintenance"},
		{"control", "usage"},
		{"control", "snapshot"},
	} {
		if !legacyCLIAllowed(args) {
			t.Fatalf("read-only control command rejected: %v", args)
		}
	}
}

func TestRootIndependentNativeCommands(t *testing.T) {
	for _, args := range [][]string{
		{"doctor"},
		{"suite", "settings"},
		{"performance", "list"},
		{"performance", "plan", "gaming"},
	} {
		if !rootIndependentCommand(args) {
			t.Fatalf("native command still requires legacy backend: %v", args)
		}
	}
	for _, args := range [][]string{
		{"install"},
		{"update"},
		{"labs", "list"},
		{"suite", "desktop", "list"},
		{"performance", "game", "--", "steam"},
	} {
		if rootIndependentCommand(args) {
			t.Fatalf("legacy or unsupported command incorrectly bypasses backend discovery: %v", args)
		}
	}
}
