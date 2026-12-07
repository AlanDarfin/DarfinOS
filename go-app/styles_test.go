package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestNativeStylesCatalogListsLegacyProfiles(t *testing.T) {
	c := buildNativeStylesCatalog(suite.Platform{ID:"arch", Tools:map[string]bool{"i3":true,"i3status":true,"dmenu_run":true,"i3-sensible-terminal":true,"wmaker":true}})
	if c.Schema != 1 || len(c.Steps) != 7 { t.Fatalf("unexpected catalog: %+v", c) }
	for _, id := range []string{"terminal","i3-compacto","workstation-1995","sonicde-kvantum","i3-notebook","adwaita-yellow","gruvbox-dark"} {
		found := false
		for _, row := range c.Steps { if row.ID == id { found = true; break } }
		if !found { t.Fatalf("missing legacy profile %q", id) }
	}
}

func TestNativeStylesCatalogBlocksUnsupportedHosts(t *testing.T) {
	for _, p := range []suite.Platform{{ID:"arch",Guest:true},{ID:"termux",Mobile:true},{ID:"fedora"}} {
		c := buildNativeStylesCatalog(p)
		for _, row := range c.Steps {
			if row.Blocked == "" || row.Status != "blocked" { t.Fatalf("host was not blocked: %+v / %+v", p, row) }
		}
	}
}

func TestNativeStyleRendererPreservesLegacyPresetIdentity(t *testing.T) {
	for _, id := range []string{"i3-compacto","workstation-1995"} {
		body, target, err := renderNativeStyle(id)
		if err != nil { t.Fatal(err) }
		if len(body) == 0 || !strings.Contains(string(body), defaultStyleAccent) { t.Fatalf("accent missing for %s", id) }
		if strings.Contains(string(body), "{{ .accent }}") { t.Fatalf("unrendered placeholder in %s", id) }
		if id == "i3-compacto" && target != ".config/i3/config" { t.Fatal(target) }
		if id == "workstation-1995" && target != "GNUstep/Library/WindowMaker/Styles/DarfinOS-1995.style" { t.Fatal(target) }
	}
	if _, _, err := renderNativeStyle("gruvbox-dark"); err == nil { t.Fatal("complex profile unexpectedly rendered") }
}

func TestNativeStylePlanIsReadOnlyAndRejectsSymlinks(t *testing.T) {
	home := t.TempDir()
	result := buildNativeStylePlan(home, "arch", []string{"i3-compacto"})
	if result.err != nil { t.Fatal(result.err) }
	if result.plan.Denied == "" || result.plan.Token == "" || result.plan.Warnings["i3-compacto"] == "" { t.Fatalf("incomplete read-only plan: %+v", result.plan) }
	target := filepath.Join(home, ".config", "i3", "config")
	if _, err := os.Stat(target); !os.IsNotExist(err) { t.Fatal("preview wrote to HOME") }

	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil { t.Fatal(err) }
	if err := os.Symlink(filepath.Join(home, "outside"), target); err != nil { t.Fatal(err) }
	if got := buildNativeStylePlan(home, "arch", []string{"i3-compacto"}); got.err == nil { t.Fatal("symlink target accepted") }
}

func TestNativeStylePlanRejectsUnknownAndMultipleSelections(t *testing.T) {
	home := t.TempDir()
	for _, ids := range [][]string{{},{ "i3-compacto", "workstation-1995" },{"unknown"}} {
		if got := buildNativeStylePlan(home, "arch", ids); got.err == nil { t.Fatalf("accepted selection %#v", ids) }
	}
}
