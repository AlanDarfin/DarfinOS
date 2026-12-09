package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// upgradeCLI previews the complete Arch upgrade by default. Applying it is
// deliberately opt-in and reuses the existing typed-confirmation privilege
// boundary instead of spawning an ad-hoc sudo pacman process.
func upgradeCLI(args []string) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "help") {
		fmt.Println("darfinos upgrade [--check|--plan|--apply]\n\nDefault: read-only preview of a full system upgrade.\n--apply: experimental privileged transaction; requires DARFINOS_ALLOW_SUDO=1 and typed EXECUTAR confirmation. This updates Arch packages, not the DarfinOS app.")
		return 0
	}
	apply := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && (args[0] == "--check" || args[0] == "--plan"):
	case len(args) == 1 && args[0] == "--apply":
		apply = true
	default:
		fmt.Fprintln(os.Stderr, "Uso: darfinos upgrade [--check|--plan|--apply]")
		return 2
	}
	if !apply {
		return packagesCLI([]string{"plan", "upgrade"})
	}
	if os.Getenv("DARFINOS_ALLOW_SUDO") != "1" {
		fmt.Fprintln(os.Stderr, "Execução privilegiada desativada. Revise primeiro com 'darfinos upgrade --plan'. Para habilitar a transação experimental, use DARFINOS_ALLOW_SUDO=1 darfinos upgrade --apply.")
		return 2
	}
	return packagesCLI([]string{"sudo-apply", "upgrade"})
}

// updateCLI updates only the DarfinOS application through the authenticated
// updater. It never invokes pacman or changes system packages.
func updateCLI(root string, args []string) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "help") {
		fmt.Println("darfinos update [check|install|rollback|pause|resume|bootstrap --preview]\n\nDefault: install an authenticated app update. 'check' is read-only. Bootstrap requires an explicit trust channel.")
		return 0
	}
	if len(args) == 0 {
		args = []string{"install"}
	}
	if len(args) > 0 {
		switch args[0] {
		case "--check":
			args[0] = "check"
		case "--install":
			args[0] = "install"
		}
	}
	switch args[0] {
	case "check", "install", "rollback", "pause", "resume":
		if len(args) != 1 {
			fmt.Fprintln(os.Stderr, "Ação não recebe argumentos extras.")
			return 2
		}
	case "bootstrap":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Bootstrap exige --preview, --key ou --directory explícito.")
			return 2
		}
	default:
		fmt.Fprintln(os.Stderr, "Uso: darfinos update [check|install|rollback|pause|resume|bootstrap --preview]")
		return 2
	}
	argv := append([]string{filepath.Join(root, "darfinos_update.py")}, args...)
	cmd := exec.Command("python3", argv...)
	cmd.Dir = root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() >= 0 {
			return exit.ExitCode()
		}
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func parseTopLevelCommand(args []string) (command string, rest []string) {
	if len(args) == 0 {
		return "", nil
	}
	return strings.TrimSpace(args[0]), args[1:]
}
