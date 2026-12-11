package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
	"os"
)

func updaterArgs(args []string) []string {
	if len(args) == 0 {
		return []string{"install"}
	}
	return args
}

func legacyCLIAllowed(a []string) bool {
	if len(a) == 0 {
		return false
	}
	if a[0] == "doctor" {
		return len(a) == 1
	}
	if a[0] == "palette" {
		return len(a) == 2
	}
	if a[0] == "obsidian" {
		return len(a) == 2 && a[1] == "help"
	}
	if a[0] == "update" {
		return len(a) == 1 || len(a) == 2 && (a[1] == "check" || a[1] == "pause" || a[1] == "resume" || a[1] == "install" || a[1] == "rollback")
	}
	if len(a) < 2 {
		return false
	}
	if a[0] == "control" {
		return a[1] == "status" || a[1] == "maintenance" || a[1] == "style-history" || a[1] == "usage" || a[1] == "snapshot" || a[1] == "xfce-look"
	}
	if a[0] == "suite" {
		return len(a) == 2 && (a[1] == "doctor" || a[1] == "settings" || a[1] == "mobile-features") || len(a) >= 3 && (a[1] == "desktop" || a[1] == "setup" || a[1] == "mobile") && (a[2] == "list" || a[2] == "plan")
	}
	if a[0] == "indie" {
		return a[1] == "list" || a[1] == "plan"
	}
	if a[0] == "recommended" {
		return len(a) == 2 && a[1] == "--json"
	}
	if a[0] == "performance" {
		if a[1] == "list" || a[1] == "status" {
			return len(a) == 2
		}
		if a[1] == "plan" {
			return len(a) == 3
		}
		if a[1] == "game" {
			return len(a) >= 4 && a[2] == "--"
		}
		if a[1] == "energy" {
			return len(a) >= 5 && (a[2] == "performance" || a[2] == "power-saver") && a[3] == "--"
		}
	}
	return false
}
func nativeCLI(root string, s suite.Engine, args []string) int {
	printJSON := func(v any) { _ = json.NewEncoder(os.Stdout).Encode(v) }
	fail := func(e error) int { fmt.Fprintln(os.Stderr, e); return 1 }
	if len(args) == 0 || args[0] == "help" {
		fmt.Println("darfinos native list|platform|plan PERFIL|apply PERFIL TOKEN|history|undo-plan ID|undo ID TOKEN|portable-list|portable-plan PERFIL|export PERFIL [ARQUIVO]|review-profile ARQUIVO|apply-profile ARQUIVO TOKEN")
		return 0
	}
	preview := func(p suite.Plan) string {
		if p.Profile == suite.NotebookProfileID {
			return suite.NotebookPreview(p.Files)
		}
		return string(p.Content)
	}
	ctx := context.Background()
	switch args[0] {
	case "portable-list":
		if len(args) == 1 {
			printJSON(suite.PortableIDs())
			return 0
		}
	case "portable-plan":
		if len(args) != 2 {
			break
		}
		profile, e := suite.Portable(args[1])
		if e != nil {
			return fail(e)
		}
		plan, e := suite.PlanPortable(profile, suite.Detect(ctx))
		if e != nil {
			return fail(e)
		}
		printJSON(plan)
		return 0
	case "export":
		if len(args) != 2 && len(args) != 3 {
			break
		}
		p, e := suite.Portable(args[1])
		if e != nil {
			return fail(e)
		}
		if len(args) == 3 {
			if e = suite.WritePortable(args[2], p); e != nil {
				return fail(e)
			}
			fmt.Println(args[2])
			return 0
		}
		b, e := suite.EncodePortable(p)
		if e != nil {
			return fail(e)
		}
		if _, e = os.Stdout.Write(b); e != nil {
			return fail(e)
		}
		return 0
	case "review-profile", "apply-profile":
		apply := args[0] == "apply-profile"
		if (!apply && len(args) != 2) || (apply && len(args) != 3) {
			break
		}
		profile, e := suite.ReadPortable(args[1])
		if e != nil {
			return fail(e)
		}
		if _, native := suite.Profile(profile.Profile); !native {
			if apply {
				return fail(fmt.Errorf("este perfil oferece somente revisão; não há executor nativo habilitado"))
			}
			// Legacy profiles are metadata-only. Build the preview in Go
			// from schema v2 instead of calling the Python bridge.
			plan, e := suite.PlanPortable(profile, suite.Detect(ctx))
			if e != nil {
				return fail(e)
			}
			printJSON(plan)
			return 0
		}
		p, e := suite.ReviewPortable(ctx, s, profile)
		if e != nil {
			return fail(e)
		}
		if !apply {
			printJSON(struct {
				suite.Plan
				Preview string
			}{p, preview(p)})
			return 0
		}
		if p.Token != args[2] {
			return fail(fmt.Errorf("token divergente; revise novamente"))
		}
		if e = s.Run(ctx, p, func(e suite.Event) { printJSON(e) }); e != nil {
			return 1
		}
		return 0
	case "list":
		if len(args) == 1 {
			printJSON(suite.Catalog())
			return 0
		}
	case "platform":
		if len(args) == 1 {
			printJSON(suite.Detect(ctx))
			return 0
		}
	case "history":
		if len(args) == 1 {
			r, e := s.History()
			if e != nil {
				return fail(e)
			}
			printJSON(r)
			return 0
		}
	case "plan", "undo-plan", "apply", "undo":
		apply := args[0] == "apply" || args[0] == "undo"
		if len(args) != 2 && !(apply && len(args) == 3) {
			break
		}
		if apply && len(args) != 3 {
			break
		}
		var p suite.Plan
		var e error
		if args[0] == "undo" || args[0] == "undo-plan" {
			p, e = s.UndoPlan(ctx, args[1])
		} else {
			p, e = s.Plan(ctx, args[1])
		}
		if e != nil {
			return fail(e)
		}
		if !apply {
			printJSON(struct {
				suite.Plan
				Preview string
			}{p, preview(p)})
			return 0
		}
		if args[2] != p.Token {
			return fail(fmt.Errorf("token divergente; revise novamente"))
		}
		e = s.Run(ctx, p, func(e suite.Event) { printJSON(e) })
		if e != nil {
			return 1
		}
		return 0
	}
	fmt.Fprintln(os.Stderr, "Argumentos inválidos; use darfinos native help.")
	return 2
}
