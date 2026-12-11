package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestGoIndieCatalogFromManifest(t *testing.T) {
	data, err := readIndieCatalog("..")
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Tools) == 0 || data.Schema != 1 {
		t.Fatalf("manifest: %+v", data)
	}
	c := buildIndieCatalog(data, suite.Platform{ID: "arch"}, map[string]bool{"lnav": true})
	if len(c.Steps) == 0 {
		t.Fatal("empty Arch catalog")
	}
	for _, row := range c.Steps {
		if row.Blocked != "" && row.Status != "blocked" {
			t.Fatalf("inconsistent row: %+v", row)
		}
	}
	plan, err := buildIndiePlan(data, []string{"lnav"})
	if err != nil || plan.Token == "" || plan.Denied == "" {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	if _, err := buildIndiePlan(data, []string{"lnav", "lnav"}); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, err := buildIndiePlan(data, []string{"missing-tool"}); err == nil {
		t.Fatal("unknown accepted")
	}
}

func TestGoIndieTerminalToolEntries(t *testing.T) {
	data, err := readIndieCatalog("..")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]indieTool{}
	for _, item := range data.Tools {
		byID[item.ID] = item
	}
	for _, id := range []string{"bat", "eza", "fd", "fzf", "zoxide", "lazygit", "yazi", "jq", "btop", "ncdu", "starship", "tmux", "fastfetch"} {
		item, ok := byID[id]
		if !ok || item.Mode != "package" || !strings.HasPrefix(item.Upstream, "https://") || len(item.Arch) == 0 {
			t.Fatalf("missing/invalid indie entry %s: %+v", id, item)
		}
	}
}

func TestGoIndieRejectsBadManifest(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "indie-catalog.json")
	payload := `{"schema":1,"groups":["Terminal"],"tools":[{"id":"ok","title":"x","description":"y","group":"Terminal","mode":"package","arch":["ok"],"aur":[],"distros":["arch"],"requires":[]},{"id":"bad id","title":"x","description":"y","group":"Terminal","mode":"package","arch":[],"aur":[],"distros":["arch"],"requires":[]}]}`
	if err := os.WriteFile(bad, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readIndieCatalog(dir); err == nil {
		t.Fatal("invalid manifest accepted")
	}
}

func TestGoIndieGuestHasNoInstallableRows(t *testing.T) {
	data, err := readIndieCatalog("..")
	if err != nil {
		t.Fatal(err)
	}
	c := buildIndieCatalog(data, suite.Platform{ID: "arch", Guest: true}, map[string]bool{})
	for _, row := range c.Steps {
		if row.Blocked == "" {
			t.Fatalf("guest row not blocked: %+v", row)
		}
	}
	if !strings.Contains(c.Note, "Indie") {
		t.Fatalf("note: %q", c.Note)
	}
}
