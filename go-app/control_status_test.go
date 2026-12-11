package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoControlStatusReadOnly(t *testing.T) {
	home := t.TempDir()
	runs := filepath.Join(home, ".local/state/darfinos-tui/runs")
	if err := os.MkdirAll(runs, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, "run-20261211T120000000000Z.json"),
		[]byte(`{"schema":1,"state":"RUNNING","selected":["base"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	look := func(name string) (string, error) {
		if name == "pacman" {
			return "/usr/bin/pacman", nil
		}
		return "", os.ErrNotExist
	}
	run := func(name string, args ...string) (string, error) {
		if name == "pacman" {
			return "base\ngit\n", nil
		}
		return "", nil
	}
	data := buildControlStatus(home, look, run)
	if data["packages_installed"] != 2 || data["tools"].(map[string]any)["pacman"] != true {
		t.Fatalf("status: %+v", data)
	}
	if data["last_run"].(map[string]any)["state"] != "RUNNING" {
		t.Fatalf("last run: %+v", data["last_run"])
	}
	if data["free_home_gib"] == nil {
		t.Fatal("free space missing")
	}
}

func TestGoControlStatusAllowsFixedProbes(t *testing.T) {
	for _, probe := range [][]string{{"pacman", "-Qq"}, {"findmnt", "-n", "-o", "FSTYPE", "/"}} {
		if _, err := hostReportRunner(probe[0], probe[1:]...); err != nil {
			t.Fatalf("fixed probe rejected %v: %v", probe, err)
		}
	}
}

func TestGoXfcePreviewIsReadOnly(t *testing.T) {
	home := t.TempDir()
	for _, rel := range []string{
		".themes/Chicago95/index.theme", ".icons/Chicago95/index.theme",
		".icons/Chicago95_Standard_Cursors/index.theme",
	} {
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("[Desktop Entry]\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	look := func(name string) (string, error) { return "/usr/bin/" + name, nil }
	queries := []string{}
	run := func(name string, args ...string) (string, error) {
		queries = append(queries, name+" "+strings.Join(args, " "))
		return "Adwaita\n", nil
	}
	text, err := buildXfcePreview(home, ":0", "Xfce", look, run, os.Stat)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Chicago95") || len(queries) != 4 {
		t.Fatalf("preview: %q %v", text, queries)
	}
	for _, q := range queries {
		if strings.Contains(q, "--set") {
			t.Fatalf("mutating xfconf call: %s", q)
		}
	}
	if _, err := buildXfcePreview(home, "", "Xfce", look, run, os.Stat); err == nil {
		t.Fatal("missing DISPLAY accepted")
	}
	if _, err := buildXfcePreview(home, ":0", "plasma", look, run, os.Stat); err == nil {
		t.Fatal("non-Xfce session accepted")
	}
}
