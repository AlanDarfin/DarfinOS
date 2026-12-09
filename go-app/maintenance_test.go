package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoMaintenanceReportIsReadOnly(t *testing.T) {
	home := t.TempDir()
	auto := filepath.Join(home, ".config", "autostart")
	if err := os.MkdirAll(auto, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(auto, "arch-update-tray.desktop"), []byte("[Desktop Entry]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(auto, "foreign.desktop")); err != nil {
		t.Fatal(err)
	}
	look := func(name string) (string, error) {
		if name == "pacdiff" {
			return "/usr/bin/pacdiff", nil
		}
		if name == "systemctl" {
			return "/usr/bin/systemctl", nil
		}
		return "", os.ErrNotExist
	}
	calls := []string{}
	run := func(name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if name == "systemctl" {
			return "arch-update.timer  scheduled", nil
		}
		return "/etc/pacman.conf.pacnew\n\n", nil
	}
	data := buildMaintenanceReport(home, look, run)
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	view := formatReport(route{args: []string{"maintenance"}}, string(raw))
	for _, want := range []string{"arch-update-tray.desktop", "pacman.conf.pacnew", "Sim"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in:\n%s", want, view)
		}
	}
	if strings.Contains(view, "foreign.desktop") {
		t.Fatal("symlinked autostart entry leaked")
	}
	if len(calls) != 2 {
		t.Fatalf("unexpected processes: %v", calls)
	}
	for _, call := range calls {
		if strings.Contains(call, "topgrade") || strings.Contains(call, "upgrade") || strings.Contains(call, "sudo") {
			t.Fatalf("mutating command: %s", call)
		}
	}
}

func TestGoMaintenanceWithoutToolsDoesNotFail(t *testing.T) {
	home := t.TempDir()
	look := func(string) (string, error) { return "", os.ErrNotExist }
	run := func(string, ...string) (string, error) { t.Fatal("no process expected"); return "", nil }
	data := buildMaintenanceReport(home, look, run)
	if object(data["config_review"])["pending"] == nil || data["tools"] == nil {
		t.Fatalf("incomplete report: %+v", data)
	}
}

func TestCombineMaintenanceSnapshot(t *testing.T) {
	got := combineMaintenanceSnapshot(
		`{"tools":{"pacman":true},"config_review":{"pending":[]}}`,
		`{"root_filesystem":"btrfs","automatic_snapshot":false}`,
	)
	var report map[string]any
	if err := json.Unmarshal([]byte(got), &report); err != nil {
		t.Fatal(err)
	}
	if report["tools"] == nil || report["config_review"] == nil || report["snapshots"] == nil {
		t.Fatalf("combined report lost a section: %s", got)
	}
	snapshots := object(report["snapshots"])
	if snapshots["root_filesystem"] != "btrfs" || snapshots["automatic_snapshot"] != false {
		t.Fatalf("unexpected snapshot report: %+v", snapshots)
	}
}

func TestCombineMaintenanceSnapshotKeepsMaintenanceOnInvalidOptionalData(t *testing.T) {
	maintenance := `{"tools":{"pacman":true}}`
	if got := combineMaintenanceSnapshot(maintenance, "not-json"); got != maintenance {
		t.Fatalf("invalid optional snapshot data changed maintenance report: %s", got)
	}
}
