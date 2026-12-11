package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestGoRecommendedCatalogAndPlanOffline(t *testing.T) {
	facts := recommendedFacts{
		Dist: "arch", Init: "systemd", Arch: "x86_64",
		Local:   map[string]bool{"git": true, "curl": true},
		Remotes: "flathub\n", RemotesOK: true,
		RAMKiB: "16000000", Zswap: "y", Swappiness: "60",
		Disks:    []string{"nvme0n1: mq-deadline"},
		Multilib: "[multilib]\nServer = x\n",
	}
	c := buildRecommendedCatalog(facts)
	if c.Schema != 1 || c.Distribution != "arch" || len(c.Steps) == 0 {
		t.Fatalf("catalog: %+v", c)
	}
	ids := map[string]moduleStep{}
	for _, s := range c.Steps {
		ids[s.ID] = s
	}
	if ids["flathub"].Status != "installed" {
		t.Fatalf("flathub status: %+v", ids["flathub"])
	}
	if !strings.Contains(ids["memory-audit"].Description, "16000000") {
		t.Fatal("RAM fact missing")
	}
	if ids["multilib"].Blocked == "" {
		t.Fatal("multilib should block when already enabled")
	}
	p, err := buildRecommendedPlan(facts, []string{"maintenance", "disk-health"})
	if err != nil || p.Token == "" || len(p.Steps) != 2 || p.Denied == "" {
		t.Fatalf("plan: %+v %v", p, err)
	}
	if p.Note == "" || strings.Contains(p.Note, "instalará") {
		t.Fatalf("note: %q", p.Note)
	}
	if _, err := buildRecommendedPlan(facts, []string{"maintenance", "maintenance"}); err == nil {
		t.Fatal("duplicate selection accepted")
	}
	if _, err := buildRecommendedPlan(facts, []string{"host-policy"}); err == nil {
		t.Fatal("blocked entry accepted")
	}
}

func TestGoRecommendedGuestAndTermux(t *testing.T) {
	guest := buildRecommendedCatalog(recommendedFacts{Dist: "arch", Guest: true})
	if len(guest.Steps) != 1 || guest.Steps[0].ID != "host-policy" || guest.Steps[0].Blocked == "" {
		t.Fatalf("guest: %+v", guest.Steps)
	}
	mobile := buildRecommendedCatalog(recommendedFacts{Dist: "termux"})
	if len(mobile.Steps) != 3 || mobile.Steps[2].ID != "mobile-host" {
		t.Fatalf("termux: %+v", mobile.Steps)
	}
}

func TestGoRecommendedFactsReadersAreInjectable(t *testing.T) {
	home := t.TempDir()
	block := filepath.Join(home, "nvme0n1")
	if err := os.MkdirAll(block, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(block, "scheduler"), []byte("[mq-deadline] none\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Glob paths are fixed under /sys; only confirm the reader never panics and
	// normalizes first lines. The catalog stays read-only.
	read := func(path string) string { return firstValue("unused") }
	facts := readRecommendedFacts(suite.Platform{ID: "arch", Init: "systemd", Arch: "x86_64", Tools: map[string]bool{}},
		read, func(string) (string, error) { return "", os.ErrNotExist },
		func(string, ...string) (string, error) { t.Fatal("no process expected"); return "", nil }, nil)
	if facts.Dist != "arch" || facts.Local == nil {
		t.Fatalf("facts: %+v", facts)
	}
}


func TestStableRecommendationsAreArchOnly(t *testing.T) {
	for _, dist := range []string{"cachyos", "omarchy", "artix", "fedora", "ubuntu"} {
		c := buildRecommendedCatalog(recommendedFacts{Dist: dist, Init: "systemd", Arch: "x86_64"})
		if len(c.Steps) != 1 || c.Steps[0].ID != "host-policy" || c.Steps[0].Blocked == "" {
			t.Fatalf("non-Arch policy boundary missing for %s: %+v", dist, c.Steps)
		}
	}
}
