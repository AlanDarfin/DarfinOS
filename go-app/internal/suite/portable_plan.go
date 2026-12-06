package suite

import (
	"fmt"
	"sort"
	"strings"
)

// PortablePlan is a complete, read-only plan derived from a portable profile
// and the detected platform. It is never an authorization to execute anything.
type PortablePlan struct {
	Schema             int      `json:"schema"`
	Profile            string   `json:"profile"`
	Revision           int      `json:"revision"`
	Actions            []string `json:"actions"`
	Distribution       string   `json:"distribution"`
	PackageManager     string   `json:"package_manager"`
	TargetDistribution string   `json:"target_distribution"`
	InitSystems        []string `json:"init_systems"`
	RequiredPackages   []string `json:"required_packages"`
	Dependencies       []string `json:"dependencies"`
	Services           []string `json:"services"`
	Desktop            string   `json:"desktop"`
	ManagedFiles       []string `json:"managed_files"`
	Preferences        []string `json:"preferences"`
	PrerequisitesMet   bool     `json:"prerequisites_met"`
	Unmet              []string `json:"unmet"`
	Diff               []string `json:"diff"`
	Executable         bool     `json:"executable"`
	Risk               string   `json:"risk"`
	Recovery           string   `json:"recovery"`
	Note               string   `json:"note"`
}

func pickPortableTarget(targets []PortableTarget, distro string) (PortableTarget, bool) {
	var fallback *PortableTarget
	for i := range targets {
		t := targets[i]
		if t.Distribution == distro {
			return t, true
		}
		if t.Distribution == "*" || t.Distribution == "any" {
			fallback = &targets[i]
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return PortableTarget{}, false
}

func stringsContain(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func sortedCopy(values []string) []string {
	out := append([]string{}, values...)
	sort.Strings(out)
	return out
}

// PlanPortable builds a complete effective plan for one platform.
func PlanPortable(p PortableProfile, platform Platform) (PortablePlan, error) {
	target, ok := pickPortableTarget(p.Targets, platform.ID)
	if !ok {
		return PortablePlan{}, fmt.Errorf("nenhum alvo compatível com a distribuição %s", platform.ID)
	}
	unmet := []string{}
	if len(p.Compatible) > 0 && !stringsContain(p.Compatible, platform.ID) && !stringsContain(p.Compatible, "*") {
		unmet = append(unmet, "distribuição "+platform.ID+" não listada como compatível")
	}
	if target.PackageManager != "" && !platform.Tools[target.PackageManager] && target.PackageManager != platform.ID {
		unmet = append(unmet, "gerenciador de pacotes ausente: "+target.PackageManager)
	}
	if len(target.InitSystems) > 0 && !stringsContain(target.InitSystems, "any") {
		switch {
		case platform.Init == "":
			unmet = append(unmet, "init não detectado (requer "+strings.Join(target.InitSystems, ",")+")")
		case !stringsContain(target.InitSystems, platform.Init):
			unmet = append(unmet, "init "+platform.Init+" não suportado (requer "+strings.Join(target.InitSystems, ",")+")")
		}
	}
	for _, dependency := range sortedCopy(target.Dependencies) {
		if !platform.Tools[dependency] {
			unmet = append(unmet, "dependência ausente: "+dependency)
		}
	}

	diff := []string{}
	for _, name := range sortedCopy(target.RequiredPackages) {
		diff = append(diff, "+ pacote "+name)
	}
	for _, name := range sortedCopy(target.Dependencies) {
		diff = append(diff, "+ dependência "+name)
	}
	for _, name := range sortedCopy(target.Services) {
		diff = append(diff, "~ serviço "+name)
	}
	if p.Desktop != "" {
		diff = append(diff, "~ desktop "+p.Desktop)
	}
	for _, name := range sortedCopy(p.Files) {
		diff = append(diff, "~ arquivo "+name)
	}
	for _, name := range sortedCopy(p.Preferences) {
		diff = append(diff, "~ preferência "+name)
	}
	for _, name := range sortedCopy(p.Actions) {
		diff = append(diff, "~ ação nativa "+name)
	}

	return PortablePlan{
		Schema:             PortableSchema,
		Profile:            p.Profile,
		Revision:           p.Revision,
		Actions:            sortedCopy(p.Actions),
		Distribution:       platform.ID,
		PackageManager:     target.PackageManager,
		TargetDistribution: target.Distribution,
		InitSystems:        sortedCopy(target.InitSystems),
		RequiredPackages:   sortedCopy(target.RequiredPackages),
		Dependencies:       sortedCopy(target.Dependencies),
		Services:           sortedCopy(target.Services),
		Desktop:            p.Desktop,
		ManagedFiles:       sortedCopy(p.Files),
		Preferences:        sortedCopy(p.Preferences),
		PrerequisitesMet:   len(unmet) == 0,
		Unmet:              unmet,
		Diff:               diff,
		Executable:         false,
		Risk:               "Perfil declarativo; não instala pacotes nem altera serviços por si só. A aplicação depende da revisão e de um executor com opt-in explícito.",
		Recovery:           "Desfazer restaura apenas arquivos gerenciados e preferências suportadas; pacotes e serviços não são revertidos automaticamente.",
		Note:               "Plano completo somente leitura; dados resolvidos contra o catálogo local no destino.",
	}, nil
}
