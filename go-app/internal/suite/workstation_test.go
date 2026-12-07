package suite

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func workstationFixture(t *testing.T) Service {
	t.Helper()
	s := fixture(t)
	previous := s.Detect
	s.Detect = func(ctx context.Context) Platform {
		p := previous(ctx)
		p.Tools["wmaker"] = true
		return p
	}
	return s
}

func TestWindowMakerNativeApplyUndo(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("native runner requires regular user")
	}
	s := workstationFixture(t)
	ctx := context.Background()
	plan, err := s.Plan(ctx, WorkstationProfileID)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(s.Home, "GNUstep", "Library", "WindowMaker", "Styles", "DarfinOS-1995.style")
	if plan.Target != target || plan.Action != WorkstationActionID {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if _, err = os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("preview wrote a file")
	}
	if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(target, []byte("original style\n"), 0640); err != nil {
		t.Fatal(err)
	}
	plan, err = s.Plan(ctx, WorkstationProfileID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Run(ctx, plan, func(Event) {}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(target)
	if err != nil || string(body) != workstationStyle {
		t.Fatalf("applied style mismatch: %v", err)
	}
	history, err := s.History()
	if err != nil || len(history) != 1 || history[0].Profile != WorkstationProfileID {
		t.Fatalf("history: %+v, %v", history, err)
	}
	undo, err := s.UndoPlan(ctx, history[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Run(ctx, undo, func(Event) {}); err != nil {
		t.Fatal(err)
	}
	body, err = os.ReadFile(target)
	if err != nil || string(body) != "original style\n" {
		t.Fatalf("restore mismatch: %q, %v", body, err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0640 {
		t.Fatalf("mode not preserved: %v, %v", info, err)
	}
}

func TestWindowMakerPlanRejectsSymlinkAndUnknownProfile(t *testing.T) {
	s := workstationFixture(t)
	target := filepath.Join(s.Home, "GNUstep", "Library", "WindowMaker", "Styles", "DarfinOS-1995.style")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(s.Home, "outside"), target); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Plan(context.Background(), WorkstationProfileID); err == nil {
		t.Fatal("symlink accepted")
	}
	if _, err := s.Plan(context.Background(), "unknown"); err == nil {
		t.Fatal("unknown style accepted")
	}
}

func TestWindowMakerValidatorRejectsModifiedPayload(t *testing.T) {
	if err := validateWindowMaker(context.Background(), []byte(workstationStyle+"command=bad\n")); err == nil {
		t.Fatal("modified payload accepted")
	}
}

func TestAppearanceDoesNotRequirePackageManager(t *testing.T) {
	s := workstationFixture(t)
	s.Detect = func(context.Context) Platform {
		return Platform{ID: "arch", Tools: map[string]bool{"wmaker": true}}
	}
	if _, err := s.Plan(context.Background(), WorkstationProfileID); err != nil {
		t.Fatalf("appearance plan should not require pacman or configured repositories: %v", err)
	}
}
