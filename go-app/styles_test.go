package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func styleSuiteFixture(t *testing.T) suite.Service {
	t.Helper()
	// Tests use an isolated temporary HOME; do not inherit the runner or developer XDG target.
	t.Setenv("XDG_CONFIG_HOME", "")
	root := t.TempDir()
	service, err := suite.New(root)
	if err != nil {
		t.Fatal(err)
	}
	service.Home = t.TempDir()
	service.State = filepath.Join(service.Home, ".local", "state", "darfinos", "native")
	service.Detect = func(context.Context) suite.Platform {
		return suite.Platform{
			ID: "arch", Arch: "amd64", Repositories: []string{"core", "extra"},
			Tools: map[string]bool{
				"pacman": true, "starship": true, "python3": true, "i3": true, "i3status": true, "dmenu_run": true,
				"i3-sensible-terminal": true, "wmaker": true, "polybar": true, "polybar-msg": true, "rofi": true, "dunst": true, "xterm": true, "i3status-rs": true, "xdotool": true, "feh": true,
			},
		}
	}
	starship := filepath.Join(root, "themes", "gruvbox-dark", "gruvbox-starship.toml")
	if err := os.MkdirAll(filepath.Dir(starship), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(starship, []byte("format = \"{{ .accent }}\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	service.Template = func(context.Context) ([]byte, error) {
		return []byte("# DarfinOS i3 fixture\n"), nil
	}
	service.Validate = func(context.Context, []byte) error { return nil }
	return service
}

func TestNativeStylesCatalogListsMigratedAndPendingProfiles(t *testing.T) {
	c := buildNativeStylesCatalog(suite.Platform{ID: "arch", Tools: map[string]bool{
		"i3": true, "i3status": true, "dmenu_run": true,
		"i3-sensible-terminal": true, "wmaker": true, "starship": true, "python3": true, "polybar": true, "polybar-msg": true, "rofi": true, "dunst": true, "xterm": true, "i3status-rs": true, "xdotool": true, "feh": true,
	}})
	if c.Schema != 1 || len(c.Steps) != 8 {
		t.Fatalf("unexpected catalog: %+v", c)
	}
	ready := map[string]bool{}
	for _, row := range c.Steps {
		ready[row.ID] = row.Blocked == ""
	}
	if !ready[suite.ProfileID] || !ready[suite.StarshipProfileID] || !ready[suite.NotebookProfileID] || !ready[suite.WorkstationProfileID] {
		t.Fatalf("native profiles should be available: %+v", ready)
	}
	for _, id := range []string{"terminal", "adwaita-yellow", "gruvbox-dark"} {
		found := false
		for _, row := range c.Steps {
			if row.ID == id {
				found = true
				if row.Status != "legacy" || row.Warning == "" || row.Blocked != "" {
					t.Fatalf("legacy fallback unavailable: %+v", row)
				}
			}
		}
		if !found {
			t.Fatalf("missing legacy profile: %s", id)
		}
	}
	for _, row := range c.Steps {
		if row.ID == "sonicde-kvantum" && (row.Status != "preview" || row.Warning == "" || row.Blocked != "") {
			t.Fatalf("SonicDE preview unavailable: %+v", row)
		}
	}
}

func TestNativeStylesCatalogBlocksUnsupportedHosts(t *testing.T) {
	for _, p := range []suite.Platform{{ID: "arch", Guest: true}, {ID: "termux", Mobile: true}, {ID: "fedora"}} {
		c := buildNativeStylesCatalog(p)
		for _, row := range c.Steps {
			if row.Blocked == "" || row.Status != "blocked" {
				t.Fatalf("host was not blocked: %+v / %+v", p, row)
			}
		}
	}
}

func TestNativeStylePlanUsesSuiteAndDoesNotWriteDuringReview(t *testing.T) {
	service := styleSuiteFixture(t)
	result := buildNativeStylePlan(service, []string{suite.ProfileID})
	if result.err != nil {
		t.Fatal(result.err)
	}
	if result.plan.NativeSuite == nil || result.plan.Token == "" || result.plan.Warnings[suite.ProfileID] == "" || result.plan.Denied != "" {
		t.Fatalf("incomplete native plan: %+v", result.plan)
	}
	target := filepath.Join(service.Home, ".config", "i3", "config")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("review wrote to HOME")
	}
}

func TestNativeStarshipProfileUsesNativeSuite(t *testing.T) {
	service := styleSuiteFixture(t)
	result := buildNativeStylePlan(service, []string{suite.StarshipProfileID})
	if result.err != nil {
		t.Fatal(result.err)
	}
	if result.plan.NativeSuite == nil || result.plan.NativeSuite.Action != suite.StarshipActionID {
		t.Fatalf("Starship profile did not use native suite: %+v", result.plan)
	}
	target := filepath.Join(service.Home, ".config", "starship.toml")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("review wrote Starship configuration")
	}
	if result.plan.NativeSuite.Target != target {
		t.Fatalf("unexpected target: %s", result.plan.NativeSuite.Target)
	}
}

func TestNativeStylePlanRejectsSymlinkAndInvalidSelection(t *testing.T) {
	service := styleSuiteFixture(t)
	target := filepath.Join(service.Home, ".config", "i3", "config")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(service.Home, "outside"), target); err != nil {
		t.Fatal(err)
	}
	if got := buildNativeStylePlan(service, []string{suite.ProfileID}); got.err == nil {
		t.Fatal("symlink target accepted")
	}
	for _, ids := range [][]string{{}, {suite.ProfileID, suite.WorkstationProfileID}, {"unknown"}, {"gruvbox-dark"}} {
		if got := buildNativeStylePlan(service, ids); got.err == nil {
			t.Fatalf("accepted selection %#v", ids)
		}
	}
}

func TestNativeStyleUndoPlanUsesSuiteRecoveryToken(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("native runner requires regular user")
	}
	service := styleSuiteFixture(t)
	plan := buildNativeStylePlan(service, []string{suite.ProfileID})
	if plan.err != nil || plan.plan.NativeSuite == nil {
		t.Fatalf("style plan: %+v", plan.err)
	}
	if err := service.Run(context.Background(), *plan.plan.NativeSuite, func(suite.Event) {}); err != nil {
		t.Fatal(err)
	}
	history, err := service.History()
	if err != nil || len(history) != 1 {
		t.Fatalf("history: %+v, %v", history, err)
	}
	undo := buildNativeStyleUndoPlan(service, history[0].ID)
	if undo.err != nil || undo.plan.NativeSuite == nil || undo.plan.Token == "" {
		t.Fatalf("undo plan: %+v", undo.err)
	}
	if undo.plan.NativeSuite.UndoID != history[0].ID || undo.plan.Requested[0] != "native:"+history[0].ID {
		t.Fatalf("wrong native undo target: %+v", undo.plan)
	}
}


func TestPreviewLinesTruncatesUTF8Safely(t *testing.T) {
	line := strings.Repeat("a", 239) + "ç" + "tail"
	got := previewLines(line, 48)
	if !utf8.ValidString(got) {
		t.Fatal("preview returned malformed UTF-8")
	}
	if got != strings.Repeat("a", 239) + "…" {
		t.Fatalf("unexpected preview truncation: %q", got)
	}
}

func TestPreviewLinesKeepsMultilineAndLimit(t *testing.T) {
	input := "primeira\n" + strings.Repeat("x", 241) + "\nterceira"
	got := previewLines(input, 2)
	if !strings.Contains(got, "primeira") || !strings.Contains(got, "… prévia truncada …") {
		t.Fatalf("unexpected preview: %q", got)
	}
	if strings.Contains(got, "terceira") {
		t.Fatalf("line limit was not enforced: %q", got)
	}
}
