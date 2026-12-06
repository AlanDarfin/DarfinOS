package suite

import (
	"encoding/json"
	"testing"
)

func TestPlanPortableCompleteAndUnmet(t *testing.T) {
	p := PortableProfile{
		Schema: PortableSchema, Kind: "darfinos-portable-profile", Profile: "workstation",
		Compatible: []string{"arch", "cachyos"},
		Targets: []PortableTarget{{
			Distribution: "arch", PackageManager: "pacman", InitSystems: []string{"systemd"},
			RequiredPackages: []string{"i3-wm", "rofi"}, Dependencies: []string{"xorg-xinit"},
			Services: []string{"systemd-logind"},
		}},
		Desktop: "i3", Files: []string{"i3/config"}, Preferences: []string{"tema=gruvbox"},
	}
	platform := Platform{ID: "arch", Init: "systemd", Tools: map[string]bool{"pacman": true}}
	plan, err := PlanPortable(p, platform)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Schema != PortableSchema || plan.Profile != "workstation" || !plan.PrerequisitesMet {
		t.Fatalf("plan: %+v", plan)
	}
	if plan.Executable || len(plan.RequiredPackages) != 2 || len(plan.Services) != 1 || plan.Desktop != "i3" {
		t.Fatalf("payload: %+v", plan)
	}
	if len(plan.Diff) == 0 {
		t.Fatal("empty diff")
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
