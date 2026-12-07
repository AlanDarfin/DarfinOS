package main

import (
	"context"
	"testing"

	"github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

func TestNativeServiceCatalogUsesReadOnlyInspector(t *testing.T) {
	p := suite.Platform{ID: "arch", Init: "systemd"}
	calls := 0
	c := buildServiceCatalog(context.Background(), p, func(_ context.Context, got suite.Platform, item serviceDefinition) string {
		calls++
		if got.ID != "arch" || item.systemdUnit == "" {
			t.Fatalf("unexpected inspector input: %+v %+v", got, item)
		}
		return "Ativo"
	})
	if c.Schema != 1 || c.Distribution != "arch" || len(c.Steps) != len(darfinOSServices) {
		t.Fatalf("invalid service catalog: %+v", c)
	}
	if calls != len(darfinOSServices) {
		t.Fatalf("expected one read-only inspection per service, got %d", calls)
	}
	for _, row := range c.Steps {
		if row.Status != "unknown" || row.Blocked != "" {
			t.Fatalf("service state must not be misrepresented as package installation: %+v", row)
		}
		if row.Description == "" || len(row.Packages) != 1 {
			t.Fatalf("incomplete service row: %+v", row)
		}
	}
	if c.Note == "" {
		t.Fatal("catalog must explain that it never mutates services")
	}
}

func TestNativeServiceCatalogBlocksGuestAndMobile(t *testing.T) {
	for _, p := range []suite.Platform{
		{ID: "arch", Init: "systemd", Guest: true},
		{ID: "termux", Init: "none", Mobile: true},
		{ID: "fedora", Init: "systemd"},
	} {
		calls := 0
		c := buildServiceCatalog(context.Background(), p, func(context.Context, suite.Platform, serviceDefinition) string {
			calls++
			return "Ativo"
		})
		if calls != 0 {
			t.Fatalf("unsupported host was inspected: %+v", p)
		}
		for _, row := range c.Steps {
			if row.Blocked == "" {
				t.Fatalf("unsupported environment must be blocked: %+v", row)
			}
		}
	}
}

func TestNativeServiceCatalogSupportsArtixOpenRCMetadata(t *testing.T) {
	p := suite.Platform{ID: "artix", Init: "openrc"}
	c := buildServiceCatalog(context.Background(), p, func(_ context.Context, got suite.Platform, item serviceDefinition) string {
		if got.Init != "openrc" || item.openRCName == "" {
			t.Fatalf("OpenRC service mapping missing: %+v", item)
		}
		return "Ativo"
	})
	if len(c.Steps) != len(darfinOSServices) || c.Steps[0].Group != "openrc" {
		t.Fatalf("unexpected OpenRC catalog: %+v", c)
	}
}
