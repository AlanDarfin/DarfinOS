package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestPortableLegacyProfileHasNoExecutionPayload(t *testing.T) {
	if len(suite.PortableIDs()) != 14 {
		t.Fatal(suite.PortableIDs())
	}
	p, e := suite.Portable("full")
	if e != nil || len(p.Files) != 0 {
		t.Fatal(p, e)
	}
	// Schema v2 has no top-level packages/services; requirements live per target.
	for _, target := range p.Targets {
		if len(target.RequiredPackages) != 0 || len(target.Services) != 0 {
			t.Fatalf("legacy profile gained an execution payload: %+v", target)
		}
	}
	p.Actions[0] = "sh"
	if e = suite.ValidatePortable(p); e == nil {
		t.Fatal("arbitrary action accepted")
	}
}

func TestWorkspaceFixedToolAndRegularFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	exe := filepath.Join(dir, "jless")
	if e := os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0700); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(dir, "--example.json")
	if e := os.WriteFile(file, []byte("{}\n"), 0600); e != nil {
		t.Fatal(e)
	}
	c, e := workspaceToolCommand([]string{"jless", file})
	if e != nil || len(c.Args) != 2 || c.Args[1] != file {
		t.Fatal(c, e)
	}
	link := filepath.Join(dir, "link")
	if e := os.Symlink(file, link); e != nil {
		t.Fatal(e)
	}
	for _, args := range [][]string{{"sh", "anything"}, {"jless", link}, {"jless", file, "extra"}, {"trippy", "localhost"}} {
		if c, e := workspaceToolCommand(args); e == nil {
			t.Fatal(args, c)
		}
	}
}

func TestBrowshHasDesktopMenuShortcutOnly(t *testing.T) {
	found := false
	for _, section := range sections(false) {
		for _, item := range section.items {
			if len(item.args) > 0 && item.args[0] == "workspace-browsh" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("desktop terminal menu must expose Browsh")
	}
	for _, section := range sections(true) {
		for _, item := range section.items {
			if len(item.args) > 0 && item.args[0] == "workspace-browsh" {
				t.Fatal("Browsh must not be offered in Termux")
			}
		}
	}
}

func TestBrowshToolValidatesURLAndUsesFixedArguments(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	exe := filepath.Join(dir, "browsh")
	if e := os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0700); e != nil {
		t.Fatal(e)
	}
	firefox := filepath.Join(dir, "firefox")
	if e := os.WriteFile(firefox, []byte("#!/bin/sh\nexit 0\n"), 0700); e != nil {
		t.Fatal(e)
	}
	c, e := workspaceToolCommand([]string{"browsh", "https://example.org/path?q=1"})
	if e != nil || len(c.Args) != 3 || c.Args[1] != "--startup-url" || c.Args[2] != "https://example.org/path?q=1" {
		t.Fatal(c, e)
	}
	if _, e = workspaceToolCommand([]string{"browsh"}); e != nil {
		t.Fatal("default Browsh launch should be allowed:", e)
	}
	for _, args := range [][]string{
		{"browsh", "file:///etc/passwd"},
		{"browsh", "javascript:alert(1)"},
		{"browsh", "https://user:pass@example.org"},
		{"browsh", "https://example.org", "--debug"},
	} {
		if c, e := workspaceToolCommand(args); e == nil {
			t.Fatalf("unsafe Browsh arguments accepted: %v (%v)", args, c)
		}
	}
}

func TestBrowshRequiresFirefox(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	exe := filepath.Join(dir, "browsh")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\\nexit 0\\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := workspaceToolCommand([]string{"browsh"}); err == nil {
		t.Fatal("Browsh must report its missing Firefox dependency")
	}
}

func TestDarfinOSUpdateShorthandIsAllowed(t *testing.T) {
	if !legacyCLIAllowed([]string{"update"}) {
		t.Fatal("darfinos update must be a supported shorthand")
	}
	if got := updaterArgs(nil); len(got) != 1 || got[0] != "install" {
		t.Fatalf("bare update must apply the authenticated update: %v", got)
	}
	if got := updaterArgs([]string{"check"}); len(got) != 1 || got[0] != "check" {
		t.Fatalf("explicit check must remain read-only: %v", got)
	}
	for _, args := range [][]string{{"update", "unknown"}, {"update", "install", "--force"}} {
		if legacyCLIAllowed(args) {
			t.Fatalf("unexpected updater arguments accepted: %v", args)
		}
	}
}

func TestScopedEnergyDispatch(t *testing.T) {
	if !legacyCLIAllowed([]string{"performance", "energy", "performance", "--", "game"}) {
		t.Fatal("explicit temporary profile blocked")
	}
	for _, a := range [][]string{{"performance", "apply", "gaming"}, {"performance", "energy", "performance", "game"}, {"performance", "energy", "balanced", "--", "game"}} {
		if legacyCLIAllowed(a) {
			t.Fatal(a)
		}
	}
}
