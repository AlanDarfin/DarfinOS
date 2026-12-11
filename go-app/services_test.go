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

func TestNativeServiceCatalogBlocksOtherDistributions(t *testing.T) {
	for _, p := range []suite.Platform{{ID: "cachyos", Init: "systemd"}, {ID: "omarchy", Init: "systemd"}, {ID: "artix", Init: "openrc-init"}} {
		calls := 0
		c := buildServiceCatalog(context.Background(), p, func(context.Context, suite.Platform, serviceDefinition) string { calls++; return "Ativo" })
		if calls != 0 { t.Fatalf("non-Arch host inspected: %+v", p) }
		for _, row := range c.Steps {
			if row.Blocked == "" { t.Fatalf("non-Arch host exposed service inventory: %+v", row) }
		}
	}
}

func TestNativeServicePlanIsReadOnlyAndUsesFixedCommands(t *testing.T) {
	p := suite.Platform{ID: "arch", Init: "systemd"}
	plan := buildNativeServicePlan(context.Background(), p, []string{"networkmanager"}, func(context.Context, suite.Platform, serviceDefinition) string {
		return "Ativo"
	})
	if plan.err != nil {
		t.Fatal(plan.err)
	}
	got := plan.plan
	if got.Token == "" || got.Denied == "" {
		t.Fatalf("service plan must be reviewable but non-executable: %+v", got)
	}
	if len(got.Commands) != 2 || got.Commands[0] != "systemctl start NetworkManager.service" || got.Commands[1] != "systemctl stop NetworkManager.service" {
		t.Fatalf("unexpected fixed systemd commands: %#v", got.Commands)
	}
	if got.Warnings["networkmanager"] == "" || got.Packages["networkmanager"][0] != "networkmanager" {
		t.Fatalf("service context missing: %+v", got)
	}
}

func TestNativeServicePlanRejectsUnknownOrMultipleServices(t *testing.T) {
	p := suite.Platform{ID: "arch", Init: "systemd"}
	inspect := func(context.Context, suite.Platform, serviceDefinition) string { return "Ativo" }
	for _, ids := range [][]string{{}, {"nginx", "sshd"}, {"arbitrary-unit"}} {
		if got := buildNativeServicePlan(context.Background(), p, ids, inspect); got.err == nil {
			t.Fatalf("invalid service selection accepted: %#v", ids)
		}
	}
}

func TestNativeServicePlanDoesNotAuthorizeUnsupportedHost(t *testing.T) {
	p := suite.Platform{ID: "fedora", Init: "systemd"}
	got := buildNativeServicePlan(context.Background(), p, []string{"sshd"}, func(context.Context, suite.Platform, serviceDefinition) string {
		return "Ativo"
	})
	if got.err != nil || got.plan.Denied == "" {
		t.Fatalf("unsupported host must remain blocked: %+v", got)
	}
}
