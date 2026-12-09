package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// parseUpgradeArgs keeps the default read-only and rejects arbitrary pacman
// flags. Applying an upgrade always passes through the existing guarded
// transaction executor and its typed confirmation.
func parseUpgradeArgs(args []string) (apply, help bool, err error) {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "help") {
		return false, true, nil
	}
	switch {
	case len(args) == 0:
	case len(args) == 1 && (args[0] == "--check" || args[0] == "--plan"):
	case len(args) == 1 && args[0] == "--apply":
		apply = true
	default:
		err = fmt.Errorf("uso: darfinos upgrade [--check|--plan|--apply]")
	}
	return apply, false, err
}

func upgradeCLI(args []string) int {
	apply, help, err := parseUpgradeArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if help {
		fmt.Println("darfinos upgrade [--check|--plan|--apply]\n\nPadrão: prévia somente leitura da atualização completa do Arch.\n--apply: transação privilegiada experimental; exige DARFINOS_ALLOW_SUDO=1 e confirmação digitada EXECUTAR. Atualiza pacotes do Arch, não o app DarfinOS.")
		return 0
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

// normalizeUpdateArgs maps short flags to the authenticated updater actions.
// Bootstrap is deliberately explicit and must select a trust source.
func normalizeUpdateArgs(args []string) ([]string, error) {
	if len(args) == 0 {
		return []string{"install"}, nil
	}
	out := append([]string(nil), args...)
	switch out[0] {
	case "--check":
		out[0] = "check"
	case "--install":
		out[0] = "install"
	}
	switch out[0] {
	case "check", "install", "rollback", "pause", "resume":
		if len(out) != 1 {
			return nil, fmt.Errorf("a ação %q não recebe argumentos extras", out[0])
		}
	case "bootstrap":
		if len(out) < 2 {
			return nil, fmt.Errorf("bootstrap exige --preview, --key ou --directory explícito")
		}
		switch out[1] {
		case "--preview", "--key", "--directory":
		default:
			return nil, fmt.Errorf("bootstrap exige uma fonte de confiança explícita")
		}
	default:
		return nil, fmt.Errorf("uso: darfinos update [check|install|rollback|pause|resume|bootstrap --preview]")
	}
	return out, nil
}

// updateCLI updates only the DarfinOS application through the authenticated
// updater. It never invokes pacman or changes system packages.
func updateCLI(root string, args []string) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "help") {
		fmt.Println("darfinos update [check|install|rollback|pause|resume|bootstrap --preview]\n\nPadrão: instala uma atualização autenticada do app. 'check' é somente leitura. Bootstrap exige uma fonte de confiança explícita.")
		return 0
	}
	normalized, err := normalizeUpdateArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	argv := append([]string{filepath.Join(root, "darfinos_update.py")}, normalized...)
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
