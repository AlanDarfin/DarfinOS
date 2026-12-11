package main

import (
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)

func fixtureRepo() packages.Catalog {
	return packages.Catalog{Schema: 1, Distribution: "arch", Snapshot: "deadbeef",
		Entries: []packages.Entry{
			{ID: "core/git", Name: "git", Repository: "core", Version: "2.50", InstalledVersion: "2.49"},
			{ID: "extra/foo", Name: "foo", Repository: "extra", Version: "1.0"},
			{ID: "extra/bar", Name: "bar", Repository: "extra", Version: "2.0"},
		}, Total: 3}
}

func TestGoRepositoryCatalogAndPlan(t *testing.T) {
	c := buildRepositoryCatalog(fixtureRepo(), "")
	if len(c.Steps) != 3 || c.Steps[0].Group != "core" || c.Steps[1].Status != "not_detected" {
		t.Fatalf("catalog: %+v", c.Steps)
	}
	plan, err := buildRepositoryPlan(fixtureRepo(), []string{"extra/foo", "core/git"})
	if err != nil || plan.Token == "" || plan.Denied == "" || len(plan.Steps) != 2 {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	if _, err := buildRepositoryPlan(fixtureRepo(), []string{"missing"}); err == nil {
		t.Fatal("unknown accepted")
	}
	if _, err := buildRepositoryPlan(fixtureRepo(), []string{"extra/foo", "extra/foo"}); err == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestGoRepositoryCatalogBounded(t *testing.T) {
	catalog := fixtureRepo()
	for i := 0; i < 200; i++ {
		catalog.Entries = append(catalog.Entries, packages.Entry{ID: "extra/pkg", Name: "pkg"})
	}
	c := buildRepositoryCatalog(catalog, "")
	if len(c.Steps) != 160 {
		t.Fatalf("bounded rows: %d", len(c.Steps))
	}
}
