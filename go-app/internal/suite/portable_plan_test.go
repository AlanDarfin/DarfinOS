package suite

import (
	"encoding/json"
	"testing"
)

func TestPlanPortableCompleteAndUnmet(t *testing.T) {
	p := PortableProfile{
		Schema: PortableSchema, Kind: "darfinos-portable-profile", Profile: "workstation", Revision: 3,
		Actions: []string{"catalog.preset.workstation"},
		Compatible: []string{"arch", "cachyos"},
		Targets: []PortableTarget{{
			Distribution: "arch", PackageManager: "pacman", InitSystems: []string{"systemd"},
			RequiredPackages: []string{"i3-wm", "rofi"}, Dependencies: []string{"xorg-xinit"},
			Services: []string{"systemd-logind"},
		}},
		Desktop: "i3", Files: []string{"i3/config"}, Preferences: []string{"tema=gruvbox"},
	}
	platform := Platform{ID: "arch", Init: "systemd", Tools: map[string]bool{"pacman": true, "xorg-xinit": true}}
	plan, err := PlanPortable(p, platform)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Schema != PortableSchema || plan.Profile != "workstation" || plan.Revision != 3 ||
		len(plan.Actions) != 1 || plan.Actions[0] != "catalog.preset.workstation" || !plan.PrerequisitesMet {
		t.Fatalf("plan: %+v", plan)
	}
	if plan.Executable || len(plan.RequiredPackages) != 2 || len(plan.Services) != 1 || plan.Desktop != "i3" {
		t.Fatalf("payload: %+v", plan)
	}
	if len(plan.Diff) == 0 {
		t.Fatal("empty diff")
	}
	foundAction := false
	for _, item := range plan.Diff {
		if item == "~ ação nativa catalog.preset.workstation" {
			foundAction = true
		}
	}
	if !foundAction {
		t.Fatalf("native action missing from review diff: %v", plan.Diff)
	}
	// A platform without pacman and with a different init reports unmet prerequisites.
	bad := Platform{ID: "arch", Init: "openrc", Tools: map[string]bool{}}
	plan2, err := PlanPortable(p, bad)
	if err != nil {
		t.Fatal(err)
	}
	if plan2.PrerequisitesMet || len(plan2.Unmet) < 2 {
		t.Fatalf("unmet not reported: %+v", plan2)
	}
	// Unknown distribution with no matching target is rejected.
	if _, err := PlanPortable(p, Platform{ID: "debian", Tools: map[string]bool{}}); err == nil {
		t.Fatal("unknown target accepted")
	}
}



func TestPlanPortableFailsClosedWhenInitOrDependencyIsUnknown(t *testing.T) {
	profile := PortableProfile{
		Schema: PortableSchema, Kind: "darfinos-profile", Profile: "probe", Revision: 1,
		Compatible: []string{"arch"},
		Targets: []PortableTarget{{
			Distribution: "arch", PackageManager: "pacman",
			InitSystems: []string{"systemd"}, Dependencies: []string{"i3"},
			RequiredPackages: []string{}, Services: []string{},
		}},
		Files: []string{}, Preferences: []string{}, Actions: []string{},
	}
	plan, err := PlanPortable(profile, Platform{ID: "arch", Tools: map[string]bool{"pacman": true}})
	if err != nil {
		t.Fatal(err)
	}
	if plan.PrerequisitesMet || len(plan.Unmet) != 2 {
		t.Fatalf("unknown init/dependency must block readiness: %+v", plan)
	}
}

func TestP4ArchPresetCompatibilityMatrix(t *testing.T) {
	// P4's first automated gate: every requested preset must resolve to a
	// coherent Arch/systemd plan without turning metadata into execution.
	presets := []string{"minimal", "desktop", "i3", "retro", "workstation", "gaming", "full", "safe"}
	platform := Platform{
		ID: "arch", Init: "systemd",
		Tools: map[string]bool{"pacman": true},
	}
	for _, id := range presets {
		t.Run(id, func(t *testing.T) {
			profile, err := Portable(id)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := PlanPortable(profile, platform)
			if err != nil {
				t.Fatalf("Arch plan rejected: %v", err)
			}
			if !plan.PrerequisitesMet || len(plan.Unmet) != 0 {
				t.Fatalf("unexpected unmet prerequisites: %+v", plan.Unmet)
			}
			if plan.Executable {
				t.Fatal("portable metadata must never authorize execution")
			}
			if plan.Revision != profile.Revision || len(plan.Actions) == 0 {
				t.Fatalf("plan lost profile revision/actions: %+v", plan)
			}
			if plan.Distribution != "arch" || plan.TargetDistribution != "arch" {
				t.Fatalf("wrong target selected: %+v", plan)
			}
			if plan.PackageManager != "pacman" || len(plan.InitSystems) == 0 {
				t.Fatalf("incomplete platform requirements: %+v", plan)
			}
		})
	}
}

func TestP4RejectsDistroSpecificPresetOnWrongDistribution(t *testing.T) {
	for _, tc := range []struct {
		profile string
		distro  string
	}{
		{profile: "cachyos", distro: "arch"},
		{profile: "omarchy", distro: "cachyos"},
		{profile: "termux", distro: "arch"},
	} {
		t.Run(tc.profile+"-on-"+tc.distro, func(t *testing.T) {
			profile, err := Portable(tc.profile)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := PlanPortable(profile, Platform{ID: tc.distro, Tools: map[string]bool{}}); err == nil {
				t.Fatal("incompatible distribution accepted")
			}
		})
	}
}

func TestPlanPortableRoundTripEveryCatalogEntry(t *testing.T) {
	for _, id := range PortableIDs() {
		p, err := Portable(id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		// Exported profile must round-trip and still validate.
		raw, err := EncodePortable(p)
		if err != nil {
			t.Fatalf("%s encode: %v", id, err)
		}
		var back PortableProfile
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatalf("%s round trip: %v", id, err)
		}
		if err := ValidatePortable(back); err != nil {
			t.Fatalf("%s validate after round trip: %v", id, err)
		}
		// Plan generation must not panic and never marks executable.
		for _, distro := range []string{"arch", "cachyos", "termux", "unknown-distro"} {
			plan, err := PlanPortable(back, Platform{ID: distro, Tools: map[string]bool{}})
			if err != nil {
				continue // no compatible target is a clean rejection
			}
			if plan.Executable {
				t.Fatalf("%s marked executable on %s", id, distro)
			}
		}
	}
}
