package install

import "testing"

func TestParseBashContract(t *testing.T) {
	cases := []struct {
		line string
		kind string
		step string
	}{
		{"STEP_START:base", StepStart, "base"},
		{"STEP_DONE:base", StepDone, "base"},
		{"STEP_ALREADY:i3", StepAlready, "i3"},
		{"STEP_FAIL:fonts:7", StepFail, "fonts"},
		{"STEP_SKIP:mirrors:dependencia:base", StepSkip, "mirrors"},
	}
	for _, tc := range cases {
		e, ok := Parse(tc.line)
		if !ok || e.Kind != tc.kind || e.Step != tc.step {
			t.Fatalf("parse %q: %+v %v", tc.line, e, ok)
		}
		if e.Schema != ContractVersion {
			t.Fatalf("schema: %d", e.Schema)
		}
	}
	if e, ok := Parse("STEP_FAIL:base:0"); ok || e.Kind != "" {
		t.Fatal("zero exit code must be rejected")
	}
}

func TestParsePackagesAndPrompts(t *testing.T) {
	e, ok := Parse("PKG:pacman:git curl")
	if !ok || e.Manager != "pacman" || len(e.Packages) != 2 || e.Packages[1] != "curl" {
		t.Fatalf("pkg: %+v %v", e, ok)
	}
	e, ok = Parse("PROMPT_CONFIRM:n:Continuar?")
	if !ok || e.Default != "n" || e.Question != "Continuar?" {
		t.Fatalf("confirm: %+v %v", e, ok)
	}
	e, ok = Parse("PROMPT_CHOOSE:labs:labs/n:Digite LABS")
	if !ok || e.Default != "labs" || e.Options != "labs/n" || e.Question != "Digite LABS" {
		t.Fatalf("choose: %+v %v", e, ok)
	}
	for _, bad := range []string{"", "STEP_START:", "STEP_START:bad name", "PKG:pacman:", "PROMPT_CONFIRM:x:pergunta", "unknown:coisa"} {
		if _, ok := Parse(bad); ok {
			t.Fatalf("accepted invalid line: %q", bad)
		}
	}
}

func TestReducePreservesAlreadyAndPackages(t *testing.T) {
	s := NewState([]string{"base", "i3"})
	lines := []string{"STEP_START:base", "STEP_ALREADY:i3", "PKG:pacman:git curl", "STEP_DONE:base", "STEP_FAIL:missing:1"}
	for _, line := range lines {
		e, ok := Parse(line)
		if !ok {
			t.Fatalf("unexpected parse failure: %q", line)
		}
		s.Apply(e)
	}
	if s.Statuses["base"] != "DONE" || s.Statuses["i3"] != "ALREADY" {
		t.Fatalf("statuses: %+v", s.Statuses)
	}
	if s.Done() != 2 || s.Failed() != 0 {
		t.Fatalf("counts: done=%d failed=%d", s.Done(), s.Failed())
	}
	if len(s.Packages) != 2 {
		t.Fatalf("packages: %+v", s.Packages)
	}
	if _, ok := s.Packages[Package{Manager: "pacman", Name: "git"}]; !ok {
		t.Fatal("git not recorded")
	}
	if s.Current != "base" {
		t.Fatalf("current: %q", s.Current)
	}
}
