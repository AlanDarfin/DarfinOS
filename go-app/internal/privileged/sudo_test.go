package privileged

import (
	"context"
	"strings"
	"testing"
)

func withOptIn(t *testing.T) {
	t.Helper()
	t.Setenv(OptInEnv, "1")
}

func TestPlanRequiresOptIn(t *testing.T) {
	t.Setenv(OptInEnv, "")
	p := Plan(Request{Mode: ModeInstall, Targets: []string{"git"}})
	if p.Allowed || !strings.Contains(p.Reason, OptInEnv) {
		t.Fatalf("plan: %+v", p)
	}
}

func TestPlanBuildsExactCommand(t *testing.T) {
	withOptIn(t)
	cases := []struct {
		req  Request
		want string
	}{
		{Request{Mode: ModeInstall, Targets: []string{"curl", "git"}}, "sudo pacman -S --needed curl git"},
		{Request{Mode: ModeUpgrade}, "sudo pacman -Syu"},
		{Request{Mode: ModeRemove, Targets: []string{"vim"}}, "sudo pacman -R vim"},
	}
	for _, tc := range cases {
		p := Plan(tc.req)
		if !p.Allowed || strings.Join(p.Command, " ") != tc.want {
			t.Fatalf("got %+v, want %q", p, tc.want)
		}
		for _, flag := range []string{"--noconfirm", "-y", "--nodeps", "--force", "-s", "-n", "-c"} {
			for _, arg := range p.Command {
				if arg == flag {
					t.Fatalf("unsafe flag %q in %q", flag, tc.want)
				}
			}
		}
		if len(p.Risk) < 3 || p.Recovery == "" {
			t.Fatal("risk disclosure missing")
		}
	}
}

func TestPlanRejectsInjectionAndBadModes(t *testing.T) {
	withOptIn(t)
	bad := []Request{
		{Mode: "install;rm", Targets: []string{"git"}},
		{Mode: ModeInstall, Targets: []string{"git; echo oops"}},
		{Mode: ModeInstall, Targets: []string{"../etc"}},
		{Mode: ModeInstall, Targets: []string{"git", "git"}},
		{Mode: ModeUpgrade, Targets: []string{"git"}},
		{Mode: ModeRemove},
	}
	for _, req := range bad {
		if p := Plan(req); p.Allowed {
			t.Fatalf("allowed unsafe request: %+v", req)
		}
	}
}

func TestExecuteRefusesWithoutExplicitConfirmation(t *testing.T) {
	withOptIn(t)
	if err := Execute(context.Background(), Request{Mode: ModeUpgrade}, "", nil); err == nil {
		t.Fatal("empty confirmation executed")
	}
	if err := Execute(context.Background(), Request{Mode: ModeUpgrade}, "sim", nil); err == nil {
		t.Fatal("wrong confirmation executed")
	}
	t.Setenv(OptInEnv, "")
	if err := Execute(context.Background(), Request{Mode: ModeUpgrade}, Confirmation, nil); err == nil {
		t.Fatal("executed without opt-in")
	}
}
