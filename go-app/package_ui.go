package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/privileged"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/transactions"
	"os"
	"strings"
	"time"
)

func isPackageKind(k string) bool { return k == "native-packages" || k == "native-removal" }
func packageMode(k string) packages.Mode {
	if k == "native-removal" {
		return packages.Remove
	}
	return packages.Install
}
func nativePackageCatalog(kind, q string) catalogMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c, e := packages.New().Search(ctx, packageMode(kind), q)
	if e != nil {
		return catalogMsg{err: e}
	}
	out := moduleCatalog{Schema: c.Schema, Distribution: c.Distribution, Note: fmt.Sprintf("%d resultados · até %d por busca. Prévia somente leitura.", c.Total, packages.Limit)}
	for _, r := range c.Entries {
		status := "not_detected"
		if r.InstalledVersion != "" {
			status = "installed"
		}
		out.Steps = append(out.Steps, moduleStep{ID: r.ID, Title: r.Name + " · " + r.Repository, Group: r.Repository, Description: "Versão do índice: " + r.Version + "\nInstalado: " + r.InstalledVersion, Status: status, Packages: []string{r.ID}})
	}
	return catalogMsg{catalog: out}
}
func nativePackagePlan(kind string, ids []string) planMsg {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	mode := packageMode(kind)
	if kind == "native-packages" && len(ids) == 1 && ids[0] == "@upgrade" {
		mode = packages.Upgrade
		ids = nil
	}
	p, e := packages.New().Preview(ctx, mode, ids)
	if e != nil {
		return planMsg{err: e}
	}
	out := modulePlan{Native: &p, Schema: p.Schema, Distribution: p.Distribution, Requested: p.Targets, Token: p.Token, Denied: p.Denied, Packages: map[string][]string{}, Warnings: map[string]string{}, Note: "Execução: " + transactions.Inspect().Reason + "\nModo: " + string(p.Mode) + "\n" + p.Privilege + "\nRisco: " + p.Risk + "\nRecuperação: " + p.Recovery + "\n" + strings.Join(p.Warnings, "\n")}
	for _, r := range p.Changes {
		id := r.Repository + "/" + r.Name
		out.Steps = append(out.Steps, id)
		reason := "dependência ou atualização"
		if r.Requested {
			reason = "selecionado"
		}
		old, newv := r.Before, r.After
		if old == "" {
			old = "não instalado"
		}
		if newv == "" {
			newv = "remover"
		}
		out.Packages[id] = []string{r.Kind + " · " + reason, old + " → " + newv, "Dependências declaradas: " + r.Depends, "Conflitos declarados: " + r.Conflicts, "Substitui: " + r.Replaces, "Fornece: " + r.Provides}
		if !r.Requested && r.Before == "" {
			out.Added = append(out.Added, id)
		}
	}
	if len(out.Steps) == 0 {
		out.Steps = []string{"Nenhuma alteração prevista"}
	}
	return planMsg{plan: out}
}
func packagesCLI(args []string) int {
	if len(args) == 0 || args[0] == "help" {
		fmt.Println("darfinos packages readiness | authorize-capabilities | review-authorized TOKEN MODE [PACOTES...] | config | search [texto] | installed [texto] | plan install REPO/PACOTE... | plan upgrade | plan remove PACOTE... | sudo-plan install|upgrade|remove [PACOTES...] | sudo-apply install|upgrade|remove [PACOTES...]\n\nAVISO: sudo-plan/sudo-apply são experimentais e exigem " + privileged.OptInEnv + "=1. Nenhuma senha é lida pelo app; a autenticação aparece no prompt nativo do sudo.")
		return 0
	}
	s := packages.New()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var v any
	var e error
	switch args[0] {
	case "readiness":
		if len(args) != 1 {
			return 2
		}
		v = transactions.Inspect()
	case "authorize-capabilities":
		if len(args) != 1 {
			return 2
		}
		v, e = transactions.AuthorizeCapabilities(ctx)
	case "review-authorized":
		if len(args) < 3 {
			return 2
		}
		p, err := s.Preview(ctx, packages.Mode(args[2]), args[3:])
		if err != nil {
			e = err
			break
		}
		if args[1] != p.Token {
			e = transactions.ErrReview
			break
		}
		v, e = transactions.AuthorizeSystemReview(ctx, p)
	case "config":
		if len(args) != 1 {
			return 2
		}
		v, e = s.Config(ctx)
	case "search", "installed":
		mode := packages.Install
		if args[0] == "installed" {
			mode = packages.Remove
		}
		v, e = s.Search(ctx, mode, strings.Join(args[1:], " "))
	case "plan":
		if len(args) < 2 {
			return 2
		}
		v, e = s.Preview(ctx, packages.Mode(args[1]), args[2:])
	case "sudo-plan", "sudo-apply":
		if len(args) < 2 {
			return 2
		}
		req := privileged.Request{Mode: args[1], Targets: args[2:]}
		preview := privileged.Plan(req)
		if !preview.Allowed {
			fmt.Fprintln(os.Stderr, preview.Reason)
			return 2
		}
		if args[0] == "sudo-plan" {
			v = preview
			break
		}
		fmt.Fprintln(os.Stderr, "AVISO: operação privilegiada experimental; pode danificar o sistema e não tem rollback automático.")
		fmt.Fprintln(os.Stderr, "Comando exato:", strings.Join(preview.Command, " "))
		for _, risk := range preview.Risk {
			fmt.Fprintln(os.Stderr, " -", risk)
		}
		fmt.Fprintln(os.Stderr, "Recuperação:", preview.Recovery)
		fmt.Fprint(os.Stderr, "Digite "+privileged.Confirmation+" para prosseguir: ")
		answer, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
		if readErr != nil || strings.TrimSpace(answer) != privileged.Confirmation {
			fmt.Fprintln(os.Stderr, "Cancelado; nada foi executado.")
			return 2
		}
		sudoCtx, sudoCancel := context.WithTimeout(context.Background(), privileged.Deadline+time.Minute)
		defer sudoCancel()
		if e = privileged.Execute(sudoCtx, req, strings.TrimSpace(answer), func(line string) { fmt.Println(line) }); e != nil {
			fmt.Fprintln(os.Stderr, safeText(e.Error()))
			return 1
		}
		fmt.Fprintln(os.Stderr, "Concluído. Revise o log do pacman e o estado do sistema.")
		return 0
	default:
		fmt.Fprintln(os.Stderr, "Somente consulta e prévia; use sudo-plan/sudo-apply com "+privileged.OptInEnv+"=1 para execução experimental.")
		return 2
	}
	if e != nil {
		if args[0] == "review-authorized" || args[0] == "authorize-capabilities" {
			fmt.Fprintln(os.Stderr, transactions.SafeDiagnostic(e))
		} else {
			fmt.Fprintln(os.Stderr, safeText(e.Error()))
		}
		return 1
	}
	if e = json.NewEncoder(os.Stdout).Encode(v); e != nil {
		return 1
	}
	return 0
}
