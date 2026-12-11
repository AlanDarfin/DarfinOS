package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

type darshReport struct {
	Distribution, Launcher string
	Mobile                 bool
	Eligible               bool
	Reason                 string
	Tools                  map[string]bool
	Profiles               []string
}

var darshTools = []string{"bash", "starship", "fzf", "zoxide", "eza", "bat", "fd", "rg", "yazi", "nvim", "glow", "lazygit", "obsidian", "flatpak", "chafa", "btop", "jq", "tldr", "tmux", "ncdu", "dive", "lazydocker"}

func darshEligible(p suite.Platform) bool {
	if p.Guest {
		return false
	}
	if p.Mobile {
		return p.Tools["pkg"]
	}
	return p.Tools["pacman"] && (p.ID == "arch" || p.ID == "cachyos" || p.ID == "artix" || p.ID == "omarchy")
}
func inspectDarsh(root string, p suite.Platform) darshReport {
	r := darshReport{Distribution: p.ID, Mobile: p.Mobile, Eligible: darshEligible(p), Tools: map[string]bool{}, Profiles: []string{"gruvbox", "minimal", "plain"}}
	if p.Mobile {
		r.Distribution = "termux (auxiliar)"
	}
	for _, name := range darshTools {
		_, e := exec.LookPath(name)
		r.Tools[name] = e == nil
	}
	if !r.Tools["bash"] {
		r.Eligible = false
		r.Reason = "Bash ausente"
	}
	if !darshEligible(p) {
		r.Reason = "Ambiente fora da política Darsh (host Arch-based ou Termux auxiliar)."
	}
	for _, name := range []string{"darsh.bash", "darsh-starship.toml"} {
		st, e := os.Stat(filepath.Join(root, "shell", name))
		if e != nil || !st.Mode().IsRegular() {
			r.Eligible = false
			r.Reason = "Perfil do snapshot ausente"
		}
	}
	home, e := os.UserHomeDir()
	if e == nil {
		r.Launcher, e = suite.DarshLauncherStatus(home)
	}
	if e != nil {
		r.Launcher = "inseguro ou indisponível"
	}
	return r
}
func darshStatus(root string) result {
	r := inspectDarsh(root, suite.Detect(context.Background()))
	var b strings.Builder
	fmt.Fprintf(&b, "Darsh · DarfinOS Shell\n\nAmbiente: %s\nLauncher: %s\n", r.Distribution, r.Launcher)
	if r.Eligible {
		b.WriteString("Sessão opt-in disponível (não altera login shell).\n")
	} else {
		b.WriteString(r.Reason + "\n")
	}
	b.WriteString("\nPERFIS\n  gruvbox   Starship e ferramentas opcionais\n  minimal   Bash leve, sem inicializadores externos\n  plain     ASCII e sem cor\n\nFERRAMENTAS\n")
	for _, name := range darshTools {
		status := "ausente (opcional)"
		if r.Tools[name] {
			status = "disponível"
		}
		fmt.Fprintf(&b, "  %-10s %s\n", name, status)
	}
	b.WriteString("\nNa interface: S abre o terminal embutido (Darsh gruvbox).\n\nCOMANDOS NO TERMINAL\n  darfinos darsh\n  darfinos darsh start --minimal\n  darfinos darsh start --plain\n  darfinos darsh install --confirm (host)\n  darfinos darsh uninstall --confirm\n\nO launcher é opcional. Nenhuma configuração Fish/Bash existente é alterada.")
	return result{text: b.String()}
}
func darshTTY(f *os.File) bool {
	var term syscall.Termios
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&term)))
	return e == 0
}
func darshEnv(env []string, profile, history string) []string {
	out := []string{}
	for _, entry := range env {
		k, _, _ := strings.Cut(entry, "=")
		switch k {
		case "BASH_ENV", "ENV", "PROMPT_COMMAND", "PS1", "PS2", "SHELLOPTS", "BASHOPTS", "HISTFILE", "HISTCONTROL", "HISTSIZE", "HISTFILESIZE", "DARSH_PROFILE", "DARSH_HISTORY", "DARSH_ACTIVE", "_DARSH_INITIALIZED":
			continue
		}
		if strings.HasPrefix(k, "BASH_FUNC_") {
			continue
		}
		out = append(out, entry)
	}
	return append(out, "DARSH_PROFILE="+profile, "DARSH_HISTORY="+history, "DARSH_ACTIVE=1")
}
func darshCLI(root string, args []string) int {
	if len(args) == 1 && args[0] == "help" {
		fmt.Println("darfinos darsh [start [--minimal|--plain] [--no-history]|status|install --confirm|uninstall --confirm]")
		return 0
	}
	r := inspectDarsh(root, suite.Detect(context.Background()))
	if len(args) == 1 && args[0] == "status" {
		if e := json.NewEncoder(os.Stdout).Encode(r); e != nil {
			return 1
		}
		return 0
	}
	fail := func(e error) int { fmt.Fprintln(os.Stderr, "Darsh:", e); return 2 }
	home, e := os.UserHomeDir()
	if e != nil {
		return fail(e)
	}
	if len(args) == 2 && (args[0] == "install" || args[0] == "uninstall") && args[1] == "--confirm" {
		if args[0] == "install" && (!r.Eligible || r.Mobile) {
			return fail(fmt.Errorf("launcher opcional somente em host Arch-based; use darfinos darsh no Termux"))
		}
		if e = suite.DarshManageLauncher(home, args[0] == "install"); e != nil {
			return fail(e)
		}
		fmt.Println("Launcher:", filepath.Join(home, ".local/bin/darsh"), "· shell de login e histórico preservados.")
		return 0
	}
	if !r.Eligible {
		return fail(fmt.Errorf("%s", r.Reason))
	}
	if len(args) > 0 {
		if args[0] != "start" {
			return fail(fmt.Errorf("use darfinos darsh help"))
		}
		args = args[1:]
	}
	profile := "gruvbox"
	noHistory := false
	for _, arg := range args {
		switch arg {
		case "--minimal":
			if profile != "gruvbox" {
				return fail(fmt.Errorf("perfil duplicado"))
			}
			profile = "minimal"
		case "--plain":
			if profile != "gruvbox" {
				return fail(fmt.Errorf("perfil duplicado"))
			}
			profile = "plain"
		case "--no-history":
			if noHistory {
				return fail(fmt.Errorf("opção duplicada"))
			}
			noHistory = true
		default:
			return fail(fmt.Errorf("opção desconhecida"))
		}
	}
	if !darshTTY(os.Stdin) || !darshTTY(os.Stdout) {
		return fail(fmt.Errorf("sessão exige terminal interativo"))
	}
	if os.Getenv("DARSH_ACTIVE") == "1" {
		return fail(fmt.Errorf("já está em uma sessão Darsh; use exit antes de iniciar outra"))
	}
	bash, e := exec.LookPath("bash")
	if e != nil {
		return fail(e)
	}
	history := ""
	if !noHistory {
		history, e = suite.DarshHistory(home, os.Getenv("XDG_STATE_HOME"))
		if e != nil {
			return fail(fmt.Errorf("histórico privado indisponível; use --no-history: %w", e))
		}
	}
	cmd := exec.Command(bash, "--noprofile", "--rcfile", filepath.Join(root, "shell/darsh.bash"), "-i")
	cmd.Env = darshEnv(os.Environ(), profile, history)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Preserve current directory and foreground terminal; never use chsh.
	if e = cmd.Run(); e != nil {
		if x, ok := e.(*exec.ExitError); ok && x.ExitCode() >= 0 {
			return x.ExitCode()
		}
		return fail(e)
	}
	return 0
}

func darshLauncherCatalog(root string) moduleCatalog {
	report := inspectDarsh(root, suite.Detect(context.Background()))
	return launcherCatalogFrom(report)
}
func launcherCatalogFrom(r darshReport) moduleCatalog {
	c := moduleCatalog{Schema: 1, Distribution: r.Distribution, Note: "Launcher opcional; não modifica Fish, Bash de login ou histórico."}
	for _, action := range []string{"install", "uninstall"} {
		title := "Instalar launcher Darsh"
		expected := "ausente"
		if action == "uninstall" {
			title = "Remover launcher Darsh"
			expected = "gerenciado"
		}
		blocked := ""
		if !r.Eligible || r.Mobile {
			blocked = "Requer host Arch-based compatível."
		} else if r.Launcher != expected {
			blocked = "Estado atual: " + r.Launcher + "; operação não necessária ou não gerenciada."
		}
		status := "unknown"
		if blocked != "" {
			status = "blocked"
		}
		c.Steps = append(c.Steps, moduleStep{ID: action, Title: title, Description: c.Note, Group: "Integração", Status: status, Blocked: blocked})
	}
	return c
}
func darshLauncherPlan(root string, ids []string) (modulePlan, error) {
	return launcherPlanFrom(root, ids, inspectDarsh(root, suite.Detect(context.Background())))
}
func launcherPlanFrom(root string, ids []string, r darshReport) (modulePlan, error) {
	if len(ids) != 1 {
		return modulePlan{}, fmt.Errorf("selecione uma ação")
	}
	for _, s := range launcherCatalogFrom(r).Steps {
		if ids[0] == s.ID {
			if s.Blocked != "" {
				return modulePlan{}, fmt.Errorf("%s", s.Blocked)
			}
			home, e := os.UserHomeDir()
			if e != nil {
				return modulePlan{}, e
			}
			target := filepath.Join(home, ".local/bin/darsh")
			p := modulePlan{Schema: 1, Distribution: r.Distribution, Requested: ids, Steps: []string{s.Title}, Warnings: map[string]string{s.Title: "Estado atual: " + r.Launcher}, Packages: map[string][]string{s.Title: {target}}, Note: "Somente o launcher gerenciado. Histórico, shell padrão e configurações existentes permanecem intactos."}
			raw, e := json.Marshal([]any{root, r.Launcher, p})
			if e != nil {
				return modulePlan{}, e
			}
			h := sha256.Sum256(raw)
			p.Token = hex.EncodeToString(h[:])
			return p, nil
		}
	}
	return modulePlan{}, fmt.Errorf("ação inválida")
}
func applyDarshLauncher(root string, p modulePlan) (string, error) {
	if os.Geteuid() == 0 {
		return "", fmt.Errorf("execute sem sudo")
	}
	checked, e := darshLauncherPlan(root, p.Requested)
	if e != nil {
		return "", e
	}
	if checked.Token != p.Token {
		return "", fmt.Errorf("estado mudou; revise novamente")
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return "", e
	}
	if e = suite.DarshManageLauncher(home, p.Requested[0] == "install"); e != nil {
		return "", e
	}
	return "Launcher atualizado. Nenhuma configuração do shell ou histórico foi alterada.", nil
}
