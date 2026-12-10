package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestGoSystemReportReadOnly(t *testing.T) {
	calls := []string{}
	run := func(name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if name == "df" {
			return "Filesystem Size Used Avail Use% Mounted on\nbtrfs 100G 40G 60G 40% /\n", nil
		}
		return "ok\n", nil
	}
	p := suite.Platform{ID: "arch", Init: "systemd", Arch: "x86_64"}
	data := buildSystemReport(p, run)
	if data["environment"].(map[string]any)["distribution"] != "arch" || data["checks"].(map[string]any)["kernel"] != "ok" {
		t.Fatalf("data: %+v", data)
	}
	raw, _ := json.Marshal(data)
	view := formatReport(route{args: []string{"doctor"}}, string(raw))
	if !strings.Contains(view, "arch") || !strings.Contains(view, "Total: 100G") {
		t.Fatalf("view:\n%s", view)
	}
	for _, call := range calls {
		for _, forbidden := range []string{"sudo", "upgrade", "-S", "--noconfirm"} {
			if strings.Contains(call, forbidden) {
				t.Fatalf("mutating command: %s", call)
			}
		}
	}
}

func TestGoSettingsReportOnArchOnly(t *testing.T) {
	run := func(name string, args ...string) (string, error) { return name + " ok\n", nil }
	data := buildSettingsReport(suite.Platform{ID: "arch", Init: "systemd"}, run)
	values := data["settings"].(map[string]any)
	for _, key := range []string{"hostname", "locale", "timezone", "keymap", "bootloader"} {
		if values[key] == nil {
			t.Fatalf("missing %s", key)
		}
	}
	raw, _ := json.Marshal(data)
	view := formatReport(route{args: []string{"settings"}}, string(raw))
	if !strings.Contains(view, "GUIAS") || !strings.Contains(view, "bootloader") {
		t.Fatalf("view:\n%s", view)
	}
	// Non-systemd hosts do not probe keymap/bootloader.
	other := buildSettingsReport(suite.Platform{ID: "arch", Init: "openrc"}, run)
	if other["settings"].(map[string]any)["keymap"] != nil {
		t.Fatal("keymap probed on non-systemd")
	}
}

func TestGoReportUnavailableCommand(t *testing.T) {
	run := func(string, ...string) (string, error) { return "", os.ErrNotExist }
	data := buildSystemReport(suite.Platform{ID: "arch"}, run)
	for key, value := range data["checks"].(map[string]any) {
		if value != "indisponível" {
			t.Fatalf("%s: %v", key, value)
		}
	}
}
