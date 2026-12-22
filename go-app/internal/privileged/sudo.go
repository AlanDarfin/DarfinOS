// Package privileged implements an explicit, opt-in sudo route for real
// pacman operations. It is NOT enabled by default and is separate from the
// libalpm/Polkit transaction labs.
//
// The Go process never reads a password: authentication happens in the sudo
// prompt on the same PTY used by the child process. No shell is involved.
package privileged

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/install"
)

// OptInEnv must be set to "1" before any execution is possible.
const OptInEnv = "DARFINOS_ALLOW_SUDO"

// Confirmation is the exact token the user must type in the terminal.
const Confirmation = "EXECUTAR"

const (
	ModeInstall = "install"
	ModeUpgrade = "upgrade"
	ModeRemove  = "remove"
)

var targetPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+@-]{0,119}$`)

// Request is a validated description of one pacman operation.
type Request struct {
	Mode    string
	Targets []string
}

// Preview is what the user sees and approves before anything runs.
type Preview struct {
	Allowed  bool     `json:"allowed"`
	Reason   string   `json:"reason"`
	Command  []string `json:"command"`
	Risk     []string `json:"risk"`
	Recovery string   `json:"recovery"`
}

// Enabled reports whether the user explicitly opted in to sudo operations.
func Enabled() bool { return os.Getenv(OptInEnv) == "1" }

// Plan validates a request and builds the exact argv that will be executed.
// It never adds -y/--noconfirm, --nodeps, --force or recursive removal.
func Plan(req Request) Preview {
	if !Enabled() {
		return Preview{Reason: "Operações com sudo desligadas. Defina " + OptInEnv + "=1 para habilitar explicitamente."}
	}
	p := Preview{Risk: []string{
		"sudo executa com privilégios de root; um erro pode danificar o sistema.",
		"Pacman pode substituir ou remover pacotes conforme as dependências resolvidas.",
		"Não há rollback automático; use snapshot/backup antes de continuar.",
		"Nenhuma senha é lida pelo DarfinOS; a autenticação ocorre no prompt nativo do sudo.",
	}, Recovery: "Wave ao plano, ao log e ao journal do pacman; restauração completa depende do seu snapshot."}
	switch req.Mode {
	case ModeInstall:
		if len(req.Targets) == 0 {
			return Preview{Reason: "Instalação exige ao menos um pacote."}
		}
	case ModeUpgrade:
		if len(req.Targets) != 0 {
			return Preview{Reason: "Atualização integral não aceita pacotes."}
		}
	case ModeRemove:
		if len(req.Targets) == 0 {
			return Preview{Reason: "Remoção exige ao menos um pacote."}
		}
	default:
		return Preview{Reason: "Modo inválido: " + req.Mode}
	}
	seen := map[string]bool{}
	targets := append([]string(nil), req.Targets...)
	for _, name := range targets {
		if !targetPattern.MatchString(name) || seen[name] {
			return Preview{Reason: "Pacote inválido ou duplicado: " + name}
		}
		seen[name] = true
	}
	sort.Strings(targets)
	switch req.Mode {
	case ModeInstall:
		p.Command = append([]string{"sudo", "pacman", "-S", "--needed"}, targets...)
	case ModeUpgrade:
		p.Command = []string{"sudo", "pacman", "-Syu"}
	case ModeRemove:
		p.Command = append([]string{"sudo", "pacman", "-R"}, targets...)
	}
	p.Allowed = true
	return p
}

// Execute runs a previously planned request on a PTY. The caller must pass the
// exact Confirmation token after reading the preview. onLine receives child
// output; it is called from background goroutines and must be thread-safe.
func Execute(ctx context.Context, req Request, confirmation string, onLine func(string)) error {
	preview := Plan(req)
	if !preview.Allowed {
		return fmt.Errorf("%s", preview.Reason)
	}
	if confirmation != Confirmation {
		return fmt.Errorf("confirmação não corresponde a %q; nada foi executado", Confirmation)
	}
	session, err := install.Start("", nil, preview.Command, install.Callbacks{
		Output: func(p []byte) {
			if onLine == nil {
				return
			}
			for _, line := range strings.Split(strings.TrimRight(string(p), "\r\n"), "\n") {
				if line != "" {
					onLine(strings.TrimRight(line, "\r"))
				}
			}
		},
		Prompt: func() {
			if onLine != nil {
				onLine("[sudo] autenticação necessária no terminal (senha não lida pelo app)")
			}
		},
	})
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- session.Wait() }()
	cancelGroup := func() error {
		_ = session.Signal(os.Interrupt)
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			// Root pacman may hold db.lck and ignore SIGINT: escalate.
			session.Kill()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
			}
			return nil
		}
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		_ = cancelGroup()
		return ctx.Err()
	case <-time.After(Deadline):
		_ = cancelGroup()
		return fmt.Errorf("tempo limite de %s excedido", Deadline)
	}
}

// Deadline is the maximum wall-clock time for a privileged operation.
const Deadline = 15 * time.Minute
