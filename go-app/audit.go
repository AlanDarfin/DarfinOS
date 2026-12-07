package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	stepFuncRE   = regexp.MustCompile(`(?m)^step_([A-Za-z0-9_-]+)\(\)\s*\{`)
	installPkgRE = regexp.MustCompile(`(?m)^\s*install_pkgs\s+((?:[^\n]*\\\n)*[^\n#]+)`)
	pkgTokenRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+@/-]*$`)
)

// parseStepPackages extracts literal package names from each step_* function
// in the Bash source. It never executes the script and does not infer
// conditional installs.
func parseStepPackages(source string) map[string][]string {
	matches := stepFuncRE.FindAllStringSubmatchIndex(source, -1)
	out := map[string][]string{}
	for _, m := range matches {
		name := source[m[2]:m[3]]
		body := ""
		if next := stepFuncRE.FindStringIndex(source[m[1]:]); next != nil {
			body = source[m[1] : m[1]+next[0]]
		} else {
			body = source[m[1]:]
		}
		for _, call := range installPkgRE.FindAllStringSubmatch(body, -1) {
			clean := strings.ReplaceAll(call[1], "\\\n", " ")
			if i := strings.IndexAny(clean, "|&;"); i >= 0 {
				clean = clean[:i]
			}
			for _, token := range strings.Fields(clean) {
				token = strings.Trim(token, `"'`)
				if pkgTokenRE.MatchString(token) && !strings.Contains(token, "/") {
					out[name] = append(out[name], token)
				}
			}
		}
	}
	for name := range out {
		sort.Strings(out[name])
		out[name] = uniqueStrings(out[name])
	}
	return out
}

// buildSelectionAudit compares the static preview with a locally observed
// installed set. It explicitly does NOT claim a stage is complete.
func buildSelectionAudit(source string, ids []string, installed map[string]bool) (map[string]any, error) {
	if len(ids) == 0 || len(ids) != len(uniqueStrings(ids)) {
		return nil, fmt.Errorf("seleção vazia ou duplicada")
	}
	preview := parseStepPackages(source)
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	counts := map[string]any{"instalado": 0, "não detectado": 0, "indisponível": 0}
	steps := map[string]any{}
	total := 0
	names := append([]string(nil), ids...)
	sort.Strings(names)
	for _, step := range names {
		rows := []any{}
		for _, pkg := range preview[step] {
			status := "indisponível"
			if installed != nil {
				status = "não detectado"
				if installed[pkg] {
					status = "instalado"
				}
			}
			counts[status] = counts[status].(int) + 1
			rows = append(rows, map[string]any{"manager": "pacman", "name": pkg, "status": status})
			total++
		}
		steps[step] = rows
	}
	return map[string]any{
		"accuracy": "partial_static", "selected_steps": len(ids),
		"packages_previewed": total, "counts": counts, "steps": steps,
		"note": "Não detectado não significa que a etapa esteja pendente; lista parcial e condicional.",
	}, nil
}

// hostInstalledPackages reads the local pacman database; a failure yields nil,
// which the report renders as "indisponível" instead of "não detectado".
func hostInstalledPackages() map[string]bool {
	out, err := exec.Command("pacman", "-Qq").Output()
	if err != nil {
		return nil
	}
	result := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			result[name] = true
		}
	}
	return result
}

func auditScriptSource(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "DarfinOSInstallScript.sh"))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
