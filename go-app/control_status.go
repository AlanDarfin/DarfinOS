package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

// buildControlStatus is the Go-native, read-only equivalent of
// darfinos_control.system_status(). No sudo, no package changes.
func buildControlStatus(home string, look func(string) (string, error), run readOnlyRunner) map[string]any {
	p := suite.Detect(context.Background())
	tools := map[string]any{}
	for _, name := range []string{"pacman", "sudo", "curl", "topgrade", "arch-update", "flatpak", "git"} {
		_, err := look(name)
		tools[name] = err == nil
	}
	packages := 0
	installed := true
	if _, err := look("pacman"); err == nil {
		out, err := run("pacman", "-Qq")
		if err == nil {
			for _, line := range strings.Split(out, "\n") {
				if strings.TrimSpace(line) != "" {
					packages++
				}
			}
		} else {
			installed = false
		}
	} else {
		installed = false
	}
	filesystem := ""
	if _, err := look("findmnt"); err == nil {
		if out, err := run("findmnt", "-n", "-o", "FSTYPE", "/"); err == nil {
			filesystem = strings.TrimSpace(firstLine(out))
		}
	}
	freeGiB := freeSpaceGiB(home)
	profiles := []any{}
	if entries, err := listSelections(); err == nil {
		for _, entry := range entries {
			profiles = append(profiles, entry.Name)
		}
	}
	lastRun := map[string]any{}
	if names, err := readRuns(filepath.Join(home, ".local/state/darfinos-tui/runs")); err == nil && len(names) > 0 {
		if record, err := readRun(filepath.Join(home, ".local/state/darfinos-tui/runs"), names[0]); err == nil {
			lastRun["state"] = record.State
			if len(record.Selected) > 0 {
				lastRun["started_at"] = strings.TrimSuffix(names[0], ".json")
			}
		}
	}
	result := map[string]any{
		"arch":               p.ID == "arch" || p.ID == "cachyos" || p.ID == "omarchy" || p.ID == "artix",
		"platform":           "Linux",
		"root":               os.Geteuid() == 0,
		"tools":              tools,
		"packages_installed": packages,
		"filesystem":         filesystem,
		"free_home_gib":      freeGiB,
		"last_run":           lastRun,
		"profiles":           profiles,
	}
	if !installed {
		result["packages_installed"] = nil
	}
	return result
}

func freeSpaceGiB(home string) any {
	if home == "" {
		return nil
	}
	var st unix.Statfs_t
	if err := unix.Statfs(home, &st); err != nil {
		return nil
	}
	return float64(st.Bavail) * float64(st.Bsize) / (1024 * 1024 * 1024)
}
