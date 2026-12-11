package main

import (
	"strings"
	"errors"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

const labsFixture = `
LABS=(
  i3 chicago95 nscde
)
declare -A LABS_URL=(
  [i3]="https://i3wm.org/"
  [chicago95]="https://github.com/grassmunk/Chicago95"
  [nscde]="https://github.com/NsCDE/NsCDE"
)
declare -A LABS_INFO=(
  [i3]="Janela"
  [chicago95]="Tema"
  [nscde]="Desktop"
)
declare -A LABS_RISK=(
  [i3]="baixo"
  [chicago95]="medio"
  [nscde]="alto"
)
declare -A LABS_MODE=(
  [i3]="pacman"
  [chicago95]="assets"
  [nscde]="aur"
)
declare -A LABS_STEP=(
  [i3]="i3"
  [chicago95]="lab_chicago95"
  [nscde]="lab_nscde"
)
`

func TestGoLabsCatalogAndPlan(t *testing.T) {
	entries, err := parseLabs(labsFixture)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[0].ID != "chicago95" || entries[0].Risk != "medio" {
		t.Fatalf("entries: %+v", entries)
	}
	p := suite.Platform{ID: "arch", Init: "systemd"}
	c := buildLabsCatalog(entries, p)
	if c.Schema != 1 || len(c.Steps) != 3 {
		t.Fatalf("catalog: %+v", c)
	}
	for _, row := range c.Steps {
		if row.Blocked != "" || !strings.Contains(row.Description, "https://") {
			t.Fatalf("row: %+v", row)
		}
	}
	plan, err := buildLabsPlan(entries, []string{"i3", "nscde"}, p)
	if err != nil || plan.Token == "" || len(plan.Steps) != 2 || plan.Denied == "" {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	if !strings.Contains(plan.Warnings["lab_nscde"], "https://") {
		t.Fatalf("warning missing URL: %+v", plan.Warnings)
	}
	// Stable Labs are exclusive to upstream Arch Linux.
	for _, platform := range []suite.Platform{{ID: "termux", Mobile: true}, {ID: "cachyos"}, {ID: "omarchy"}, {ID: "artix"}, {ID: "fedora"}} {
		blocked := buildLabsCatalog(entries, platform)
		if blocked.Steps[0].Blocked == "" {
			t.Fatalf("non-Arch Labs not blocked: %+v", platform)
		}
	}
}

func TestGoLabsFromBashScript(t *testing.T) {
	entries, err := hostLabs("..")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 29 {
		t.Fatalf("expected 29 Labs, got %d", len(entries))
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.URL, "https://") {
			t.Fatalf("non-HTTPS upstream: %+v", e)
		}
	}
}

func TestGoLabsRejectsUnsafeCatalog(t *testing.T) {
	bad := strings.Replace(labsFixture, `[i3]="https://i3wm.org/"`, `[i3]="http://insecure/"`, 1)
	if _, err := parseLabs(bad); err == nil {
		t.Fatal("non-HTTPS URL accepted")
	}
	entries, _ := parseLabs(labsFixture)
	p := suite.Platform{ID: "arch"}
	if _, err := buildLabsPlan(entries, []string{"i3", "i3"}, p); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, err := buildLabsPlan(entries, []string{"unknown"}, p); err == nil {
		t.Fatal("unknown accepted")
	}
}


func TestLabsCLICommandIsNativeAndReadOnly(t *testing.T) {
	load := func(string) ([]labsEntry, error) { return parseLabs(labsFixture) }
	listed, err := labsCommand(t.TempDir(), []string{"list"}, suite.Platform{ID: "arch"}, load)
	if err != nil { t.Fatal(err) }
	catalog, ok := listed.(moduleCatalog)
	if !ok || len(catalog.Steps) != 3 { t.Fatalf("catalog: %#v", listed) }
	planned, err := labsCommand(t.TempDir(), []string{"plan", "i3"}, suite.Platform{ID: "arch"}, load)
	if err != nil { t.Fatal(err) }
	plan, ok := planned.(modulePlan)
	if !ok || plan.Token == "" || plan.Denied == "" { t.Fatalf("plan: %#v", planned) }
	if _, err := labsCommand(t.TempDir(), []string{"plan", "i3"}, suite.Platform{ID: "cachyos"}, load); err == nil {
		t.Fatal("non-Arch stable Labs plan accepted")
	}
	if _, err := labsCommand(t.TempDir(), []string{"unknown"}, suite.Platform{ID: "arch"}, load); err == nil {
		t.Fatal("unknown command accepted")
	}
	if _, err := labsCommand(t.TempDir(), []string{"list"}, suite.Platform{ID: "arch"}, func(string) ([]labsEntry, error) { return nil, errors.New("missing") }); err == nil {
		t.Fatal("missing source swallowed")
	}
}
