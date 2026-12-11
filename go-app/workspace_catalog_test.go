package main

import (
	"os"
	"strings"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestGoWorkspaceCatalogAndPlan(t *testing.T) {
	look := func(name string) (string, error) {
		if name == "firefox" || name == "gitui" {
			return "/usr/bin/" + name, nil
		}
		return "", os.ErrNotExist
	}
	p := suite.Platform{ID: "arch"}
	c := buildWorkspaceCatalog(p, look)
	if c.Schema != 1 || len(c.Steps) != len(workspaceTools) {
		t.Fatalf("catalog: %+v", c.Steps)
	}
	found := map[string]moduleStep{}
	for _, row := range c.Steps {
		found[row.ID] = row
	}
	if found["gitui"].Status != "available" || found["lnav"].Status != "missing" {
		t.Fatalf("statuses: %+v", found)
	}
	if !strings.Contains(found["browsh"].Warning, "Firefox") {
		t.Fatalf("browsh warning: %+v", found["browsh"])
	}
	plan, err := buildWorkspacePlan([]string{"gitui"}, p, look)
	if err != nil || plan.Token == "" || plan.Denied == "" || len(plan.Commands) != 1 {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	if _, err := buildWorkspacePlan([]string{"lnav"}, p, look); err == nil {
		t.Fatal("missing tool accepted")
	}
	if _, err := buildWorkspacePlan([]string{"gitui", "jless"}, p, look); err == nil {
		t.Fatal("multiple tools accepted")
	}
}

func TestGoWorkspaceCatalogOutsideArch(t *testing.T) {
	look := func(string) (string, error) { return "", nil }
	c := buildWorkspaceCatalog(suite.Platform{ID: "arch", Guest: true}, look)
	if len(c.Steps) != len(workspaceTools) || c.Steps[0].Blocked == "" && c.Steps[0].Status == "available" {
		// The registry remains visible; availability still reflects local tools.
		t.Fatalf("catalog: %+v", c.Steps)
	}
}
