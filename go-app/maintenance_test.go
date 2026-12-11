package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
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

func TestGoMaintenanceWithoutToolsReportsUnknownConfigReview(t *testing.T) {
	home := t.TempDir()
	look := func(string) (string, error) { return "", os.ErrNotExist }
	run := func(string, ...string) (string, error) { t.Fatal("no process expected"); return "", nil }
	data := buildMaintenanceReport(home, look, run)
	if data["config_review"] == nil || object(data["config_review"])["pending"] != nil || data["tools"] == nil {
		t.Fatalf("unavailable pacdiff must remain unknown, not an empty result: %+v", data)
	}
}

func TestGoMaintenanceEmptyConfigReviewIsDistinctFromUnknown(t *testing.T) {
	home := t.TempDir()
	look := func(name string) (string, error) {
		if name == "pacdiff" {
			return "/usr/bin/pacdiff", nil
		}
		return "", os.ErrNotExist
	}
	run := func(name string, args ...string) (string, error) {
		if name != "pacdiff" || strings.Join(args, " ") != "--output" {
			t.Fatalf("unexpected command: %s %v", name, args)
		}
		return "", nil
	}
	pending := object(buildMaintenanceReport(home, look, run)["config_review"])["pending"]
	items, ok := pending.([]any)
	if !ok || items == nil || len(items) != 0 {
		t.Fatalf("successful empty check must return an empty array, got %#v", pending)
	}
}

func TestGoMaintenancePacdiffFailureReportsUnknown(t *testing.T) {
	home := t.TempDir()
	look := func(name string) (string, error) {
		if name == "pacdiff" {
			return "/usr/bin/pacdiff", nil
		}
		return "", os.ErrNotExist
	}
	run := func(string, ...string) (string, error) { return "", os.ErrPermission }
	pending := object(buildMaintenanceReport(home, look, run)["config_review"])["pending"]
	if pending != nil {
		t.Fatalf("failed pacdiff check must remain unknown, got %#v", pending)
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


func TestMaintenanceReportBlocksNonOfficialArchWithoutProbing(t *testing.T) {
	calls := 0
	probe := func(string) (string, error) {
		calls++
		return "", nil
	}
	for _, p := range []suite.Platform{
		{ID: "cachyos", Init: "systemd"},
		{ID: "omarchy", Init: "systemd"},
		{ID: "artix", Init: "openrc"},
		{ID: "arch", Init: "systemd", Guest: true},
		{ID: "arch", Init: "systemd", Mobile: true},
	} {
		report := maintenanceReportForPlatform(t.TempDir(), p, probe, func(string, ...string) (string, error) {
			calls++
			return "", nil
		})
		if report["blocked"] != true || report["distribution"] != p.ID {
			t.Fatalf("unsupported host was not explicitly blocked: %+v", report)
		}
	}
	if calls != 0 {
		t.Fatalf("unsupported hosts triggered probes: %d", calls)
	}
}

func TestMaintenanceReportAllowsOnlyOfficialArchHost(t *testing.T) {
	calls := 0
	report := maintenanceReportForPlatform(t.TempDir(), suite.Platform{ID: "arch", Init: "systemd"}, func(name string) (string, error) {
		calls++
		return "/usr/bin/" + name, nil
	}, func(string, ...string) (string, error) {
		calls++
		return "", nil
	})
	if report["blocked"] != nil || calls == 0 {
		t.Fatalf("official Arch host should receive a live inventory: %+v calls=%d", report, calls)
	}
}

func TestMaintenanceProbeRejectsUnknownCommandsAndArguments(t *testing.T) {
	for _, tc := range []struct{name string; args []string}{
		{"sh", []string{"-c", "touch /tmp/should-not-exist"}},
		{"systemctl", []string{"start", "sshd"}},
		{"pacdiff", []string{"--output", "--apply"}},
		{"findmnt", []string{"--target", "/"}},
	} {
		if _, err := runMaintenanceProbe(tc.name, tc.args...); err == nil {
			t.Fatalf("unsafe probe accepted: %s %v", tc.name, tc.args)
		}
	}
}

func TestCappedBufferKeepsOutputBounded(t *testing.T) {
	var b cappedBuffer
	b.limit = 5
	n, err := b.Write([]byte("abcdefgh"))
	if err != nil || n != 8 || b.String() != "abcde" {
		t.Fatalf("unexpected capped output: n=%d err=%v value=%q", n, err, b.String())
	}
}


func TestMaintenanceReviewNeverEnablesExecution(t *testing.T) {
	report := `{"distribution":"arch","tools":{"topgrade":true,"arch-update":false,"arch-update-tray":true},"config_review":{"pending":[]},"user_timers":{"arch_update_detected":false},"snapshots":{"root_filesystem":"btrfs","snapper_root_config_detected":true,"automatic_snapshot":false}}`
	plan := buildMaintenanceReview(report)
	if plan["executable"] != false || plan["denied"] == "" {
		t.Fatalf("maintenance review must remain non-executable: %+v", plan)
	}
	checks := object(plan["checks"])
	if checks["topgrade_available"] != true || checks["arch_update_available"] != false {
		t.Fatalf("tool inventory lost: %+v", checks)
	}
	if _, ok := checks["pending_config_review"].([]any); !ok {
		t.Fatalf("empty review list must remain distinct from unknown: %#v", checks["pending_config_review"])
	}
	if checks["root_filesystem"] != "btrfs" || checks["snapper_root_config_detected"] != true || checks["automatic_snapshot"] != false {
		t.Fatalf("snapshot evidence was not preserved without claiming automation: %+v", checks)
	}
}

func TestMaintenanceReviewPreservesUnsupportedHostBlock(t *testing.T) {
	report := `{"blocked":true,"distribution":"cachyos","scope":"Arch upstream only"}`
	plan := buildMaintenanceReview(report)
	if plan["executable"] != false || plan["distribution"] != "cachyos" || plan["denied"] != "Arch upstream only" {
		t.Fatalf("host policy was not preserved: %+v", plan)
	}
	if len(object(plan["checks"])) != 0 {
		t.Fatalf("blocked host must not receive checks: %+v", plan)
	}
}
