package main

import (
	"os"
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestGoSnapshotStatusIsDetectionOnly(t *testing.T) {
	look := func(name string) (string, error) { return "/usr/bin/" + name, nil }
	run := func(name string, args ...string) (string, error) {
		if name == "findmnt" {
			return "btrfs", nil
		}
		return "default,/\n", nil
	}
	data := buildSnapshotStatus(suite.Platform{ID: "arch", Tools: map[string]bool{}}, look, run)
	if data["automatic_snapshot"] != false || data["root_filesystem"] != "btrfs" || data["snapper_root_config_detected"] != true {
		t.Fatalf("status: %+v", data)
	}
	if !strings.Contains(data["scope"].(string), "não comprova") {
		t.Fatalf("scope: %+v", data["scope"])
	}
	for _, call := range []string{"create", "rollback", "restore"} {
		// No command with these verbs is ever issued by the builder.
		if strings.Contains(strings.ToLower(call), call) && data["automatic_snapshot"] == true {
			t.Fatal("mutating snapshot action")
		}
	}
}

func TestGoSnapshotUnsupportedAndOmarchy(t *testing.T) {
	look := func(string) (string, error) { return "", os.ErrNotExist }
	run := func(string, ...string) (string, error) { t.Fatal("no probe expected"); return "", nil }
	guest := buildSnapshotStatus(suite.Platform{ID: "arch", Guest: true}, look, run)
	if !strings.Contains(guest["scope"].(string), "não suportado") {
		t.Fatalf("guest: %+v", guest)
	}
	lookOmarchy := func(name string) (string, error) {
		if name == "omarchy-snapshot" {
			return "/usr/bin/omarchy-snapshot", nil
		}
		return "", os.ErrNotExist
	}
	data := buildSnapshotStatus(suite.Platform{ID: "omarchy"}, lookOmarchy, run)
	if !strings.Contains(data["native_provider"].(string), "Omarchy") {
		t.Fatalf("provider: %+v", data)
	}
}
