package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func styleService(home string) suite.Service {
	return suite.Service{
		Home: home, State: filepath.Join(home, ".local", "state", "darfinos", "native"),
		Detect: func(context.Context) suite.Platform {
			return suite.Platform{ID: "arch", Arch: "amd64", Repositories: []string{"core", "extra"},
				Tools: map[string]bool{"pacman": true, "i3": true, "i3status": true,
					"dmenu_run": true, "i3-sensible-terminal": true, "wmaker": true}}
		},
		Template: func(context.Context) ([]byte, error) { return []byte("# native i3 test\n"), nil },
		Validate: func(context.Context, []byte) error { return nil },
	}
}

func TestNativeStylesCatalogListsMigratedAndPendingProfiles(t *testing.T) {
	c := buildNativeStylesCatalog(suite.Platform{ID: "arch", Tools: map[string]bool{
		"i3": true, "i3status": true, "dmenu_run": true, "i3-sensible-terminal": true, "wmaker": true,
	}})
	if c.Schema != 1 || len(c.Steps) != 7 {
		t.Fatalf("unexpected catalog: %+v", c)
	}
	ready := map[string]bool{}
	for _, row := range c.Steps {
		ready[row.ID] = row.Blocked == ""
	}
	if !ready["i3-compacto"] || !ready["workstation-1995"] {
		t.Fatalf("native profiles should be available: %+v", ready)
	}
	for _, id := range []string{"terminal", "sonicde-kvantum", "i3-notebook", "adwaita-yellow", "gruvbox-dark"} {
		if ready[id] {
			t.Fatalf("unported renderer was exposed: %s", id)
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

func TestNativeStylePlanIsReviewableAndReadOnly(t *testing.T) {
	home := t.TempDir()
	result := buildNativeStylePlan(styleService(home), []string{"i3-compacto"})
	if result.err != nil {
		t.Fatal(result.err)
	}
	if result.plan.Denied != "" || result.plan.Token == "" || result.plan.NativeSuite == nil {
		t.Fatalf("native transaction missing: %+v", result.plan)
	}
	if result.plan.NativeSuite.Target != filepath.Join(home, ".config", "i3", "config") {
		t.Fatal(result.plan.NativeSuite.Target)
	}
	if result.plan.Warnings["i3-compacto"] == "" {
		t.Fatal("preview summary missing")
	}
	if _, err := os.Stat(result.plan.NativeSuite.Target); !os.IsNotExist(err) {
		t.Fatal("preview wrote to HOME")
	}
}

func TestNativeStylePlanRejectsSymlinksAndInvalidSelections(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, ".config", "i3", "config")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "outside"), target); err != nil {
		t.Fatal(err)
	}
	if got := buildNativeStylePlan(styleService(home), []string{"i3-compacto"}); got.err == nil {
		t.Fatal("symlink target accepted")
	}
	for _, ids := range [][]string{{}, {"i3-compacto", "workstation-1995"}, {"unknown"}, {"gruvbox-dark"}} {
		if got := buildNativeStylePlan(styleService(t.TempDir()), ids); got.err == nil {
			t.Fatalf("accepted selection %#v", ids)
		}
	}
}
