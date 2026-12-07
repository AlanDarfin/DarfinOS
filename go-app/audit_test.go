package main

import "testing"

const auditFixture = `
step_base() {
  install_pkgs base-devel git curl
  info "base"
}
step_fonts() {
  install_pkgs ttf-dejavu \
    noto-fonts
}
step_lab_x() {
  install_pkgs yay || return 1
}
`

func TestParseStepPackages(t *testing.T) {
	prefixes := parseStepPackages(auditFixture)
	if len(prefixes["base"]) != 3 || prefixes["base"][0] != "base-devel" {
		t.Fatalf("base: %v", prefixes["base"])
	}
	if len(prefixes["fonts"]) != 2 || prefixes["fonts"][0] != "noto-fonts" || prefixes["fonts"][1] != "ttf-dejavu" {
		t.Fatalf("fonts: %v", prefixes["fonts"])
	}
	if len(prefixes["lab_x"]) != 1 || prefixes["lab_x"][0] != "yay" {
		t.Fatalf("lab: %v", prefixes["lab_x"])
	}
}

func TestGoSelectionAudit(t *testing.T) {
	installed := map[string]bool{"git": true}
	report, err := buildSelectionAudit(auditFixture, []string{"base", "fonts"}, installed)
	if err != nil {
		t.Fatal(err)
	}
	if report["selected_steps"] != 2 || report["packages_previewed"] != 5 {
		t.Fatalf("report: %+v", report)
	}
	counts := report["counts"].(map[string]any)
	if counts["instalado"] != 1 || counts["não detectado"] != 4 || counts["indisponível"] != 0 {
		t.Fatalf("counts: %+v", counts)
	}
	unavailable, err := buildSelectionAudit(auditFixture, []string{"base"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if unavailable["counts"].(map[string]any)["indisponível"] != 3 {
		t.Fatalf("unavailable: %+v", unavailable)
	}
	if _, err := buildSelectionAudit(auditFixture, []string{"base", "base"}, installed); err == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestGoAuditFromBashScript(t *testing.T) {
	source, err := auditScriptSource("..")
	if err != nil {
		t.Fatal(err)
	}
	prefixes := parseStepPackages(source)
	if len(prefixes) < 20 || len(prefixes["base"]) == 0 || len(prefixes["i3"]) == 0 {
		t.Fatalf("parsed %d steps", len(prefixes))
	}
}
