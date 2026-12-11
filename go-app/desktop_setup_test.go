package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestGoProfileTablesFromSource(t *testing.T) {
	entries, err := hostSuiteProfiles("..", "desktop")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 20 {
		t.Fatalf("desktop entries: %d", len(entries))
	}
	setup, err := hostSuiteProfiles("..", "setup")
	if err != nil || len(setup) == 0 {
		t.Fatalf("setup: %v %d", err, len(setup))
	}
	c := buildProfileCatalog("desktop", entries, suite.Platform{ID: "arch", Init: "systemd"},
		map[string]bool{"xfce4": true})
	if len(c.Steps) != len(entries) || c.Steps[0].Status == "" {
		t.Fatalf("catalog: %+v", c.Steps)
	}
	plan, err := buildProfilePlan("desktop", entries, []string{"xfce"}, suite.Platform{ID: "arch", Init: "systemd"})
	if err != nil || plan.Token == "" || plan.Denied == "" || len(plan.Packages["xfce"]) == 0 {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	if _, err := buildProfilePlan("desktop", entries, []string{"unknown"}, suite.Platform{ID: "arch"}); err == nil {
		t.Fatal("unknown profile accepted")
	}
	if _, err := buildProfilePlan("setup", setup, []string{"audio-pipewire", "audio-pulseaudio"}, suite.Platform{ID: "arch", Init: "systemd"}); err == nil {
		t.Fatal("two audio backends accepted")
	}
}

func TestGoProfileBlocksGuestAndKernel(t *testing.T) {
	setup := []suiteProfileEntry{{ID: "kernel-linux", Title: "Kernel", Packages: "linux", Detail: "teste"}}
	if got := profileBlocked("setup", setup[0], suite.Platform{ID: "arch", Init: "openrc"}); got == "" {
		t.Fatal("kernel on non-systemd accepted")
	}
	if got := profileBlocked("setup", setup[0], suite.Platform{ID: "arch", Guest: true}); got == "" {
		t.Fatal("guest accepted")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "darfinos_suite.py"), []byte("nothing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := hostSuiteProfiles(dir, "desktop"); err == nil {
		t.Fatal("missing table accepted")
	}
}
