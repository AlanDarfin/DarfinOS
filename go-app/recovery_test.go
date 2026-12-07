package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRun(t *testing.T, dir, name, scriptHash string, statuses map[string]string) {
	t.Helper()
	data := map[string]any{
		"schema": 1, "state": "RUNNING", "script_sha256": scriptHash,
		"selected": []string{"base", "i3", "fonts"}, "statuses": statuses,
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGoRecoveryPlan(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(t.TempDir(), "DarfinOSInstallScript.sh")
	body := []byte("#!/bin/bash\n")
	if err := os.WriteFile(script, body, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	name := "run-20261207T120000000000Z.json"
	writeRun(t, dir, name, hash, map[string]string{"base": "DONE", "i3": "ALREADY", "fonts": "RUN"})
	selected, warning, err := buildRecoveryPlan(dir, name, script)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 1 || selected[0] != "fonts" || !strings.Contains(warning, "parcialmente") {
		t.Fatalf("selected=%v warning=%q", selected, warning)
	}
	// Changed Bash must block recovery.
	if err := os.WriteFile(script, []byte("#!/bin/bash\n# changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := buildRecoveryPlan(dir, name, script); err == nil {
		t.Fatal("drifted script accepted")
	}
	// All complete has no retry.
	writeRun(t, dir, name, hash, map[string]string{"base": "DONE", "i3": "ALREADY", "fonts": "DONE"})
	if _, _, err := buildRecoveryPlan(dir, name, script); err == nil {
		t.Fatal("complete run accepted")
	}
}
