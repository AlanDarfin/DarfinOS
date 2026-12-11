package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func fixtureStyleRuns(t *testing.T) (string, func(string) ([]byte, error), func(string) ([]string, error)) {
	t.Helper()
	home := t.TempDir()
	root := filepath.Join(home, ".local/state/darfinos-customization", "i3-compacto-abcd1234")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"profile":"i3-compacto","files":{".config/i3/config":{"backup":"0","before":"a","after":"b","mode":384}}}`
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(home, ".local/state/darfinos-customization", "../outside")
	if err := os.MkdirAll(foreign, 0o700); err != nil {
		t.Fatal(err)
	}
	return home, os.ReadFile, func(dir string) ([]string, error) {
		return []string{"i3-compacto-abcd1234", "../outside", "bad-id"}, nil
	}
}

func TestGoStyleFileUndoCatalogAndPlan(t *testing.T) {
	home, read, list := fixtureStyleRuns(t)
	p := suite.Platform{ID: "arch"}
	c := buildStyleFileUndoCatalog(home, p, read, list)
	if len(c.Steps) != 1 || c.Steps[0].ID != "i3-compacto-abcd1234:0" || c.Steps[0].Title != ".config/i3/config" {
		t.Fatalf("catalog: %+v", c.Steps)
	}
	plan, err := buildStyleFileUndoPlan(home, p, []string{"i3-compacto-abcd1234:0"}, read, list)
	if err != nil || plan.Token == "" || plan.Denied == "" || len(plan.Steps) != 1 {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	if _, err := buildStyleFileUndoPlan(home, p, []string{"i3-compacto-abcd1234:9"}, read, list); err == nil {
		t.Fatal("out-of-range index accepted")
	}
	for _, platform := range []suite.Platform{
		{ID: "termux", Mobile: true},
		{ID: "cachyos"},
		{ID: "omarchy"},
		{ID: "artix"},
		{ID: "fedora"},
	} {
		if _, err := buildStyleFileUndoPlan(home, platform, []string{"i3-compacto-abcd1234:0"}, read, list); err == nil {
			t.Fatalf("non-Arch host accepted: %+v", platform)
		}
		if got := buildStyleFileUndoCatalog(home, platform, read, list); len(got.Steps) != 0 {
			t.Fatalf("non-Arch catalog exposed: %+v / %+v", platform, got.Steps)
		}
	}
}

func TestGoLegacyStyleUndoCatalog(t *testing.T) {
	home, read, list := fixtureStyleRuns(t)
	c := buildLegacyStyleUndoCatalog(home, suite.Platform{ID: "arch"}, read, list)
	if len(c.Steps) != 1 || c.Steps[0].ID != "legacy:i3-compacto-abcd1234" {
		t.Fatalf("catalog: %+v", c.Steps)
	}
	guest := buildLegacyStyleUndoCatalog(home, suite.Platform{ID: "arch", Guest: true}, read, list)
	if len(guest.Steps) != 0 {
		t.Fatalf("guest catalog: %+v", guest.Steps)
	}
}

func TestGoStyleFileUndoGuestHasNoCatalog(t *testing.T) {
	home, read, list := fixtureStyleRuns(t)
	c := buildStyleFileUndoCatalog(home, suite.Platform{ID: "arch", Guest: true}, read, list)
	if len(c.Steps) != 0 {
		t.Fatalf("guest catalog: %+v", c.Steps)
	}
	if !strings.Contains(c.Note, "Suite") {
		t.Fatalf("note: %q", c.Note)
	}
}


func TestSelectiveStyleUndoRemainsReadOnly(t *testing.T) {
	if isUserApply("style-file-undo") {
		t.Fatal("selective style restore must not enter the user-apply path before Go hash/diff review exists")
	}
	home, read, list := fixtureStyleRuns(t)
	plan, err := buildStyleFileUndoPlan(home, suite.Platform{ID: "arch"}, []string{"i3-compacto-abcd1234:0"}, read, list)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Denied == "" || plan.Token == "" || len(plan.Steps) != 1 {
		t.Fatalf("expected a blocked read-only plan: %+v", plan)
	}
}


func TestStyleUndoRejectsNonCanonicalIndices(t *testing.T) {
	home, read, list := fixtureStyleRuns(t)
	for _, selection := range []string{
		"i3-compacto-abcd1234:0junk",
		"i3-compacto-abcd1234:+0",
		"i3-compacto-abcd1234:00",
		"i3-compacto-abcd1234:-0",
	} {
		if _, err := buildStyleFileUndoPlan(home, suite.Platform{ID: "arch"}, []string{selection}, read, list); err == nil {
			t.Fatalf("non-canonical index accepted: %q", selection)
		}
	}
}

func TestLegacyStyleUndoCatalogIgnoresUnmanagedManifestPaths(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".local/state/darfinos-customization", "i3-compacto-abcd1234")
	if err := os.MkdirAll(root, 0o700); err != nil { t.Fatal(err) }
	manifest := `{"profile":"i3-compacto","files":{"../../.ssh/authorized_keys":{"backup":"0"}}}`
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte(manifest), 0o600); err != nil { t.Fatal(err) }
	c := buildLegacyStyleUndoCatalog(home, suite.Platform{ID:"arch"}, os.ReadFile, hostStyleRunList)
	if len(c.Steps) != 0 { t.Fatalf("unmanaged path surfaced in legacy catalog: %+v", c.Steps) }
}
