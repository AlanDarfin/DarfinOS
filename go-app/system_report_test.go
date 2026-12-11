package main

import (
	"encoding/json"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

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

func TestGoSuiteReportRoutesDoNotCallPython(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // any python3 subprocess would fail
	for _, args := range [][]string{{"doctor"}, {"settings"}} {
		m := model{root: t.TempDir(), items: []route{{"", "darfinos_suite.py", args, false}},
			width: 80, height: 24}
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if cmd == nil {
			t.Fatalf("no report cmd for %v", args)
		}
		msg, ok := cmd().(result)
		if !ok || msg.err != nil || strings.TrimSpace(msg.text) == "" {
			t.Fatalf("report failed for %v: %+v", args, msg)
		}
		if strings.Contains(strings.ToLower(msg.text), "python3") {
			t.Fatalf("Python fallback used for %v", args)
		}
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


func TestHostReportRunnerRejectsUnlistedCommands(t *testing.T) {
	for _, probe := range [][]string{
		{"sh", "-c", "echo unsafe"},
		{"sudo", "pacman", "-Syu"},
		{"uname", "-a"},
		{"df", "-h", "/home"},
	} {
		if _, err := hostReportRunner(probe[0], probe[1:]...); err == nil {
			t.Fatalf("unlisted probe accepted: %v", probe)
		}
	}
}

func TestReportValueCapsOutput(t *testing.T) {
	large := strings.Repeat("x", reportLimit+1024)
	got := reportValue([]string{"fake"}, func(string, ...string) (string, error) {
		return large, nil
	})
	if len(got) > reportLimit {
		t.Fatalf("report output exceeded cap: %d", len(got))
	}
}

func TestReportValueTruncatesAtUTF8Boundary(t *testing.T) {
	input := strings.Repeat("a", reportLimit-1) + "é" + "tail"
	got := reportValue([]string{"fake"}, func(string, ...string) (string, error) {
		return input, nil
	})
	if len(got) > reportLimit {
		t.Fatalf("report output exceeded cap: %d", len(got))
	}
	if !utf8.ValidString(got) {
		t.Fatal("report output contains invalid UTF-8")
	}
	if !strings.HasSuffix(got, strings.Repeat("a", 8)) {
		t.Fatalf("expected truncation before partial rune, got suffix %q", got[max(0, len(got)-8):])
	}
}
