package main

import (
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestNativePerformanceCatalogReportsPackageState(t *testing.T) {
	p := suite.Platform{ID: "arch"}
	installed := map[string]bool{"btop": true}
	available := map[string]bool{"btop": true, "pacman-contrib": true, "smartmontools": true}
	c := buildPerformanceCatalog(p, installed, available)
	if len(c.Steps) != len(nativePerformanceProfiles) {
		t.Fatalf("unexpected profile count: %d", len(c.Steps))
	}
	if c.Steps[0].ID != "balanced" || c.Steps[0].Status != "partial" {
		t.Fatalf("installed package state not reflected: %+v", c.Steps[0])
	}
	if c.Steps[0].Blocked != "" || len(c.Steps[0].Packages) != 3 {
		t.Fatalf("valid Arch host should expose profile preview: %+v", c.Steps[0])
	}
	if c.Steps[1].ID != "gaming" || c.Steps[1].Group != "Perfil" {
		t.Fatalf("profile metadata missing: %+v", c.Steps[1])
	}
}

func TestNativePerformanceCatalogBlocksUnsupportedEnvironments(t *testing.T) {
	for _, p := range []suite.Platform{
		{ID: "arch", Guest: true},
		{ID: "termux", Mobile: true},
		{ID: "fedora"},
		{ID: "artix"},
		{ID: "cachyos"},
		{ID: "omarchy"},
	} {
		c := buildPerformanceCatalog(p, nil, nil)
		if len(c.Steps) != len(nativePerformanceProfiles) {
			t.Fatalf("missing diagnostic profiles for %+v", p)
		}
		for _, row := range c.Steps {
			if row.Blocked == "" || row.Status != "blocked" {
				t.Fatalf("unsupported host exposed actionable profile: %+v / %+v", p, row)
			}
		}
	}
}

func TestNativePerformanceCatalogNeverOffersExecution(t *testing.T) {
	c := buildPerformanceCatalog(suite.Platform{ID: "cachyos"}, nil, map[string]bool{})
	if c.Note == "" {
		t.Fatal("missing read-only scope")
	}
	for _, row := range c.Steps {
		if row.Warning == "" || row.Blocked == "" {
			t.Fatalf("profile must remain a review-only option: %+v", row)
		}
	}
}
