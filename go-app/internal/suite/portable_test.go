package suite

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableRoundTrip(t *testing.T) {
	p, err := Portable(ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Schema != PortableSchema || len(p.Targets) != 2 ||
		len(p.Targets[0].RequiredPackages) == 0 || len(p.Targets[0].Dependencies) == 0 ||
		p.Targets[0].PackageManager != "pacman" || len(p.Targets[0].InitSystems) == 0 ||
		len(p.Preferences) == 0 {
		t.Fatalf("incomplete portable schema: %+v", p)
	}
	b, err := EncodePortable(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"Token", "/home/", "password", "Before", "Content", "pacman -"} {
		if strings.Contains(string(b), secret) {
			t.Fatal(secret)
		}
	}
	got, err := DecodePortable(b)
	if err != nil || got.Profile != ProfileID {
		t.Fatal(got, err)
	}
	badInputs := []string{
		strings.Replace(string(b), "\"schema\": 2", "\"schema\": 1", 1),
		strings.Replace(string(b), "\"schema\": 2", "\"schema\": 2, \"schema\": 2", 1),
		strings.Replace(string(b), "\"schema\": 2", "\"schema\": 2, \"token\": \"bad\"", 1),
		strings.Replace(string(b), ".config/i3/config", "/etc/passwd", 1),
		strings.Replace(string(b), "\"services\": []", "\"services\": null", 1),
		strings.Replace(string(b), "\"init_systems\": [", "\"init_systems\": null, \"x\": [", 1),
		strings.Replace(string(b), "\"distribution\": \"arch\"", "\"distribution\": \"ubuntu\"", 1),
		strings.Replace(string(b), "\"distribution\": \"arch\",", "\"distribution\": \"arch\", \"distribution\": \"arch\",", 1),
		string(b) + "{}",
		strings.Repeat(" ", maxPortableSize+1),
	}
	for _, bad := range badInputs {
		if _, err := DecodePortable([]byte(bad)); err == nil {
			t.Fatal("accepted invalid profile")
		}
	}
	for name, mutate := range map[string]func(*PortableProfile){
		"package": func(p *PortableProfile) { p.Targets[0].RequiredPackages = append(p.Targets[0].RequiredPackages, "evil") },
		"manager": func(p *PortableProfile) { p.Targets[0].PackageManager = "apt" },
		"init": func(p *PortableProfile) { p.Targets[0].InitSystems = []string{"evil-init"} },
		"dependency": func(p *PortableProfile) { p.Targets[0].Dependencies = []string{"curl | sh"} },
		"service": func(p *PortableProfile) { p.Targets[0].Services = []string{"enable-anything"} },
		"preference": func(p *PortableProfile) { p.Preferences = []string{"../../etc/passwd"} },
	} {
		t.Run(name, func(t *testing.T) {
			altered := p
			altered.Targets = append([]PortableTarget(nil), p.Targets...)
			mutate(&altered)
			raw, _ := json.Marshal(altered)
			if _, err := DecodePortable(raw); err == nil {
				t.Fatal("accepted altered metadata")
			}
		})
	}
}

func TestEveryPortableCatalogEntryRoundTrips(t *testing.T) {
	for _, id := range PortableIDs() {
		t.Run(id, func(t *testing.T) {
			profile, err := Portable(id)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := EncodePortable(profile)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := DecodePortable(encoded)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Profile != id || decoded.Schema != PortableSchema {
				t.Fatalf("unexpected decoded profile: %+v", decoded)
			}
			if decoded.Compatible == nil || decoded.Targets == nil ||
				decoded.Files == nil || decoded.Preferences == nil || decoded.Actions == nil {
				t.Fatal("schema collections must be explicit arrays, never null")
			}
			for _, target := range decoded.Targets {
				if target.Distribution == "" || target.PackageManager == "" ||
					target.InitSystems == nil || target.RequiredPackages == nil ||
					target.Dependencies == nil || target.Services == nil {
					t.Fatalf("incomplete distro target: %+v", target)
				}
			}
		})
	}
}

func TestPortableFileAndLocalReview(t *testing.T) {
	s := fixture(t)
	p, err := Portable(ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Home, "profile.json")
	if err := WritePortable(path, p); err != nil {
		t.Fatal(err)
	}
	if err := WritePortable(path, p); err == nil {
		t.Fatal("overwrite")
	}
	link := filepath.Join(s.Home, "link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPortable(link); err == nil {
		t.Fatal("symlink import")
	}
	got, err := ReadPortable(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	first, err := ReviewPortable(ctx, s, got)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.State); !os.IsNotExist(err) {
		t.Fatal("preview wrote state")
	}
	target, _ := s.target()
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("destination secret"), 0600); err != nil {
		t.Fatal(err)
	}
	second, err := ReviewPortable(ctx, s, got)
	if err != nil || first.Token == second.Token || second.Before == first.Before {
		t.Fatal("not replanned", err)
	}
	p.Compatible = []string{"ubuntu"}
	if _, err := ReviewPortable(ctx, s, p); err == nil {
		t.Fatal("invalid review")
	}
}

func TestWorkstationPortableProfileIsNativeAndDeclarative(t *testing.T) {
	profile, err := Portable(WorkstationProfileID)
	if err != nil {
		t.Fatal(err)
	}
	if len(PortableIDs()) != 15 || profile.Desktop != "windowmaker" || len(profile.Targets) != 2 ||
		len(profile.Files) != 1 || profile.Files[0] != "GNUstep/Library/WindowMaker/Styles/DarfinOS-1995.style" ||
		len(profile.Actions) != 1 || profile.Actions[0] != WorkstationActionID {
		t.Fatalf("unexpected portable Workstation profile: %+v", profile)
	}
	encoded, err := EncodePortable(profile)
	if err != nil { t.Fatal(err) }
	decoded, err := DecodePortable(encoded)
	if err != nil || decoded.Profile != WorkstationProfileID { t.Fatalf("round trip: %+v %v", decoded, err) }
	plan, err := PlanPortable(profile, Platform{ID:"arch", Init:"systemd", Tools:map[string]bool{"pacman":true,"wmaker":true}})
	if err != nil || !plan.PrerequisitesMet || plan.Executable { t.Fatalf("portable plan must remain read-only: %+v %v", plan, err) }
}
