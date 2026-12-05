package suite

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func starshipFixture(t *testing.T) Service {
	t.Helper()
	if _, e := exec.LookPath("python3"); e != nil {
		t.Skip("Python 3 required for Starship TOML validation")
	}
	s := fixture(t)
	t.Setenv("STARSHIP_CONFIG", "")
	s.Root = t.TempDir()
	path := filepath.Join(s.Root, "themes", "gruvbox-dark", "gruvbox-starship.toml")
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte("format = \"{{ .accent }}\"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	// No i3 dependencies are present.
	s.Detect = func(context.Context) Platform {
		return Platform{ID: "arch", Arch: "amd64", Repositories: []string{"core", "extra"}, Tools: map[string]bool{"pacman": true, "starship": true, "python3": true}}
	}
	return s
}

func TestStarshipPortableApplyAndUndo(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("native runner does not run as root")
	}
	s := starshipFixture(t)
	ctx := context.Background()
	p, e := Portable(StarshipProfileID)
	if e != nil {
		t.Fatal(e)
	}
	b, e := EncodePortable(p)
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := DecodePortable(b)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := ReviewPortable(ctx, s, decoded)
	if e != nil {
		t.Fatal(e)
	}
	target := filepath.Join(s.Home, ".config", "starship.toml")
	if plan.Target != target || plan.Action != StarshipActionID {
		t.Fatal(plan)
	}
	if _, e = os.Stat(target); !os.IsNotExist(e) {
		t.Fatal("review wrote a file")
	}
	if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(target, []byte("original\n"), 0640); e != nil {
		t.Fatal(e)
	}
	if e = s.Run(ctx, plan, func(Event) {}); e == nil {
		t.Fatal("stale plan accepted")
	}
	plan, e = ReviewPortable(ctx, s, decoded)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Run(ctx, plan, func(Event) {}); e != nil {
		t.Fatal(e)
	}
	if got, e := os.ReadFile(target); e != nil || string(got) != "format = \"#689d6a\"\n" {
		t.Fatal(string(got), e)
	}
	history, e := s.History()
	if e != nil || len(history) != 1 || history[0].Profile != StarshipProfileID {
		t.Fatal(history, e)
	}
	undo, e := s.UndoPlan(ctx, history[0].ID)
	if e != nil || undo.Target != target || undo.Profile != StarshipProfileID {
		t.Fatal(undo, e)
	}
	if e = s.Run(ctx, undo, func(Event) {}); e != nil {
		t.Fatal(e)
	}
	if got, e := os.ReadFile(target); e != nil || string(got) != "original\n" {
		t.Fatal(string(got), e)
	}
	if mode, e := os.Stat(target); e != nil || mode.Mode().Perm() != 0640 {
		t.Fatal(mode, e)
	}
	if _, e = os.Stat(filepath.Join(s.Home, ".config", "i3", "config")); !os.IsNotExist(e) {
		t.Fatal("other profile was modified")
	}
}

func TestStarshipRejectsRedirectAndInvalidTemplate(t *testing.T) {
	s := starshipFixture(t)
	ctx := context.Background()
	t.Setenv("STARSHIP_CONFIG", filepath.Join(s.Home, "alternate.toml"))
	if _, e := s.Plan(ctx, StarshipProfileID); e == nil {
		t.Fatal("redirect accepted")
	}
	t.Setenv("STARSHIP_CONFIG", "")
	if e := validateStarship(ctx, []byte("format = 'ok'\n[custom.demo]\ncommand = 'echo no'\n")); e == nil {
		t.Fatal("custom prompt command accepted")
	}
	if e := validateStarship(ctx, []byte("broken TOML")); e == nil {
		t.Fatal("invalid TOML accepted")
	}
	target := filepath.Join(s.Home, ".config", "starship.toml")
	if e := os.MkdirAll(filepath.Dir(target), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(filepath.Join(s.Home, "other"), target); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Plan(ctx, StarshipProfileID); e == nil {
		t.Fatal("symlink accepted")
	}
}
