package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	usageRequiredRE = regexp.MustCompile(`(?m)^\s*required=\(([^)]*)\)`)
	usageNameRE     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+@-]*$`)
)

// buildUsageAudit is the Go-native, read-only usage report. "Unused" is a
// heuristic: processes, enabled units, autostart, shell history and the
// project's own package declarations. It never authorizes a removal.
func buildUsageAudit(home, scriptSource string, look func(string) (string, error), run readOnlyRunner, readFile func(string) string) map[string]any {
	lines := func(name string, args ...string) []string {
		if _, err := look(name); err != nil {
			return nil
		}
		out, err := run(name, args...)
		if err != nil {
			return nil
		}
		result := []string{}
		for _, line := range strings.Split(out, "\n") {
			if v := strings.TrimSpace(line); v != "" {
				result = append(result, v)
			}
		}
		return result
	}
	native := lines("pacman", "-Qq")
	explicit := lines("pacman", "-Qqe")
	orphans := lines("pacman", "-Qqdt")
	foreign := lines("pacman", "-Qqm")
	flatpak := lines("flatpak", "list", "--app", "--columns=application")

	evidence := map[string][]string{
		"running":   []string{},
		"autostart": []string{},
		"history":   []string{},
	}
	for _, comm := range lines("ps", "-eo", "comm=") {
		evidence["running"] = append(evidence["running"], normalizeUsage(comm))
	}
	for _, folder := range []string{filepath.Join(home, ".config", "autostart"), "/etc/xdg/autostart"} {
		entries, err := os.ReadDir(folder)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".desktop") && e.Type()&os.ModeSymlink == 0 {
				evidence["autostart"] = append(evidence["autostart"], normalizeUsage(strings.TrimSuffix(e.Name(), ".desktop")))
			}
		}
	}
	for _, path := range []string{
		filepath.Join(home, ".local/share/fish/fish_history"),
		filepath.Join(home, ".bash_history"),
		filepath.Join(home, ".zsh_history"),
		filepath.Join(home, ".local/share/recently-used.xbel"),
	} {
		for _, token := range usageTokens(readFile(path)) {
			evidence["history"] = append(evidence["history"], token)
		}
	}
	for key := range evidence {
		evidence[key] = uniqueSorted(evidence[key])
	}

	managed := map[string]bool{}
	for _, pkg := range parseStepPackages(scriptSource)["base"] {
		managed[normalizeUsage(pkg)] = true
	}
	for _, m := range usageRequiredRE.FindAllStringSubmatch(scriptSource, -1) {
		for _, token := range strings.Fields(m[1]) {
			token = strings.Trim(token, `"'`)
			if usageNameRE.MatchString(token) {
				managed[normalizeUsage(token)] = true
			}
		}
	}
	signals := map[string]bool{}
	for _, values := range evidence {
		for _, v := range values {
			signals[v] = true
		}
	}
	candidates := []any{}
	for _, name := range explicit {
		token := normalizeUsage(name)
		if signals[token] || managed[token] || isCriticalPackage(name) {
			continue
		}
		candidates = append(candidates, map[string]any{"package": name})
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].(map[string]any)["package"].(string) < candidates[j].(map[string]any)["package"].(string)
	})
	suggestions := []any{}
	if len(orphans) > 0 {
		suggestions = append(suggestions, "sudo pacman -Rns "+strings.Join(orphans[:min(40, len(orphans))], " "))
	}
	return map[string]any{
		"read_only": true,
		"counts": map[string]any{
			"native": len(native), "explicit": len(explicit),
			"orphan_dependencies": len(orphans), "foreign_aur": len(foreign),
			"flatpak_apps": len(flatpak),
		},
		"orphan_dependencies": orphans,
		"foreign_aur":         foreign,
		"flatpak_apps":        flatpak,
		"unused_candidates":   candidates,
		"evidence":            evidence,
		"suggestions":         suggestions,
		"note":                "Nenhum comando de remoção foi executado; 'sem evidência' é heurística e não prova que o pacote é dispensável.",
	}
}

func normalizeUsage(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.' || r == '+' || r == '@' {
			return r
		}
		return -1
	}, strings.ToLower(strings.TrimSpace(value)))
}

var usageTokenRE = regexp.MustCompile(`[A-Za-z0-9_.-]{3,}`)

func usageTokens(raw string) []string {
	out := []string{}
	for _, token := range usageTokenRE.FindAllString(raw, -1) {
		out = append(out, normalizeUsage(token))
	}
	return out
}

func uniqueSorted(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range values {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

var criticalPackages = map[string]bool{
	"base": true, "base-devel": true, "bash": true, "glibc": true, "gcc": true,
	"linux": true, "linux-firmware": true, "linux-headers": true, "grub": true,
	"systemd": true, "pacman": true, "sudo": true, "networkmanager": true,
	"openssh": true, "coreutils": true, "filesystem": true, "pacman-contrib": true,
}

func isCriticalPackage(name string) bool {
	if criticalPackages[name] {
		return true
	}
	return strings.HasSuffix(name, "-keyring") || strings.HasSuffix(name, "-mirrorlist") ||
		strings.HasSuffix(name, "-meta") || strings.Contains(name, "firmware")
}

func usageJSON(root string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	script := ""
	if root != "" {
		if raw, err := os.ReadFile(filepath.Join(root, "DarfinOSInstallScript.sh")); err == nil {
			script = string(raw)
		}
	}
	run := func(name string, args ...string) (string, error) {
		out, err := exec.Command(name, args...).CombinedOutput()
		return string(out), err
	}
	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return string(raw)
	}
	raw, err := json.Marshal(buildUsageAudit(home, script, exec.LookPath, run, read))
	if err != nil {
		return `{"read_only":true,"note":"Não foi possível gerar a auditoria de uso."}`
	}
	return string(raw)
}
