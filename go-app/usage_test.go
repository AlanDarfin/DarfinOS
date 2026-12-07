package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoUsageAuditIsReadOnlyAndHeuristic(t *testing.T) {
	home := t.TempDir()
	auto := filepath.Join(home, ".config", "autostart")
	if err := os.MkdirAll(auto, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(auto, "syncthing.desktop"), []byte("[Desktop Entry]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".bash_history"), []byte("git status\nls\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "step_base() {\n install_pkgs base-devel git\n}\nrequired=(i3-wm rofi)\n"
	look := func(name string) (string, error) { return "/usr/bin/" + name, nil }
	run := func(name string, args ...string) (string, error) {
		switch name {
		case "pacman":
			switch args[0] {
			case "-Qq":
				return "base\ngit\nsyncthing\ni3-wm\nrofi\nunused-one\n", nil
			case "-Qqe":
				return "git\nsyncthing\nunused-one\n", nil
			case "-Qqdt":
				return "old-dep\n", nil
			case "-Qqm":
				return "yay\n", nil
			}
		case "flatpak":
			return "org.example.App\n", nil
		case "ps":
			return "bash\nsyncthing\n", nil
		}
		return "", nil
	}
	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return string(raw)
	}
	data := buildUsageAudit(home, script, look, run, read)
	if data["read_only"] != true || data["counts"].(map[string]any)["orphan_dependencies"] != 1 {
		t.Fatalf("data: %+v", data)
	}
	candidates := data["unused_candidates"].([]any)
	if len(candidates) != 1 || candidates[0].(map[string]any)["package"] != "unused-one" {
		t.Fatalf("candidates: %+v", candidates)
	}
	suggestions := data["suggestions"].([]any)
	if len(suggestions) == 0 || !strings.Contains(suggestions[0].(string), "-Rns old-dep") {
		t.Fatalf("suggestions: %+v", suggestions)
	}
	if strings.Contains(fmt.Sprint(suggestions), "unused-one") {
		t.Fatal("candidate removal suggested without review")
	}
	raw, _ := json.Marshal(data)
	view := formatReport(route{args: []string{"usage"}}, string(raw))
	if !strings.Contains(view, "unused-one") || !strings.Contains(view, "old-dep") {
		t.Fatalf("view:\n%s", view)
	}
}

func TestGoUsageWithoutPacman(t *testing.T) {
	home := t.TempDir()
	look := func(string) (string, error) { return "", os.ErrNotExist }
	run := func(string, ...string) (string, error) { t.Fatal("no process expected"); return "", nil }
	data := buildUsageAudit(home, "", look, run, func(string) string { return "" })
	if data["counts"].(map[string]any)["native"] != 0 || len(data["unused_candidates"].([]any)) != 0 {
		t.Fatalf("data: %+v", data)
	}
}
