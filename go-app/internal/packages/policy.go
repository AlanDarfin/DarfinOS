package packages

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// resolvedPolicy is the unredacted input to the libalpm preparation lab.
// Keep it separate from ConfigReport, which is safe to show in the CLI.
type resolvedPolicy struct {
	RootDir, DBPath, GPGDir, LogFile, DownloadUser     string
	Architectures, CacheDirs, HookDirs                 []string
	HoldPackages                                       []string
	IgnorePackages, IgnoreGroups, NoUpgrade, NoExtract []string
	ParallelDownloads                                  uint
	CheckSpace, DisableDownloadTimeout                 bool
	DisableSandboxFilesystem, DisableSandboxSyscalls   bool
	Signature, LocalFileSignature, RemoteFileSignature signaturePolicy
	Repositories                                       []resolvedRepository
}

type resolvedRepository struct {
	Name                  string
	Servers, CacheServers []string
	Usage                 repositoryUsage
	Signature             signaturePolicy
}

type repositoryUsage struct {
	Sync, Search, Install, Upgrade bool
}

type signaturePolicy struct {
	Package, Database signatureRule
}

type signatureRule struct {
	Check, Optional, TrustAll bool
}

func (r signatureRule) requiredAndTrusted() bool {
	return r.Check && !r.Optional && !r.TrustAll
}

// applySignatureDirective applies the directives in their effective order.
// Unqualified directives affect both package and database signatures.
func (p *signaturePolicy) applySignatureDirective(directive string) bool {
	var rules []*signatureRule
	switch {
	case strings.HasPrefix(directive, "Package"):
		directive = strings.TrimPrefix(directive, "Package")
		rules = []*signatureRule{&p.Package}
	case strings.HasPrefix(directive, "Database"):
		directive = strings.TrimPrefix(directive, "Database")
		rules = []*signatureRule{&p.Database}
	default:
		rules = []*signatureRule{&p.Package, &p.Database}
	}
	for _, rule := range rules {
		switch directive {
		case "Never":
			rule.Check = false
		case "Optional":
			rule.Check, rule.Optional = true, true
		case "Required":
			rule.Check, rule.Optional = true, false
		case "TrustedOnly":
			rule.TrustAll = false
		case "TrustAll":
			rule.TrustAll = true
		default:
			return false
		}
	}
	return true
}

func compileSignature(values []string, inherited signaturePolicy) (signaturePolicy, error) {
	for _, directive := range words(values) {
		if !inherited.applySignatureDirective(directive) {
			return signaturePolicy{}, fmt.Errorf("diretiva de assinatura não reconhecida")
		}
	}
	return inherited, nil
}

func requiredSignature(values []string, inherited signaturePolicy) (signaturePolicy, error) {
	policy, err := compileSignature(values, inherited)
	if err != nil {
		return policy, err
	}
	if !policy.Package.requiredAndTrusted() {
		return signaturePolicy{}, fmt.Errorf("assinatura de pacote precisa ser obrigatória e confiável")
	}
	return policy, nil
}

func compileUsage(values []string) (repositoryUsage, error) {
	all := repositoryUsage{Sync: true, Search: true, Install: true, Upgrade: true}
	if len(values) == 0 {
		return all, nil
	}
	var usage repositoryUsage
	for _, value := range words(values) {
		switch value {
		case "All":
			usage = all
		case "Sync":
			usage.Sync = true
		case "Search":
			usage.Search = true
		case "Install":
			usage.Install = true
		case "Upgrade":
			usage.Upgrade = true
		default:
			return repositoryUsage{}, fmt.Errorf("Usage contém uma opção não reconhecida")
		}
	}
	if usage == (repositoryUsage{}) {
		return usage, fmt.Errorf("Usage sem opções")
	}
	return usage, nil
}

// compilePolicy consumes the normalized output of pacman-conf. Include files,
// default paths and mirror variables have already been resolved by pacman.
func compilePolicy(sections map[string]*section, order []string) (resolvedPolicy, error) {
	var p resolvedPolicy
	options := sections["options"]
	if options == nil || len(order) < 2 {
		return p, fmt.Errorf("configuração efetiva precisa de opções e repositórios")
	}
	paths := map[string]*string{
		"RootDir": &p.RootDir, "DBPath": &p.DBPath, "GPGDir": &p.GPGDir, "LogFile": &p.LogFile,
	}
	flags := map[string]*bool{
		"CheckSpace": &p.CheckSpace, "DisableDownloadTimeout": &p.DisableDownloadTimeout,
		"DisableSandboxFilesystem": &p.DisableSandboxFilesystem, "DisableSandboxSyscalls": &p.DisableSandboxSyscalls,
	}
	p.ParallelDownloads = 1
	for _, key := range options.keys {
		values := options.values[key]
		if dest := paths[key]; dest != nil {
			if len(values) != 1 || !filepath.IsAbs(values[0]) {
				return p, fmt.Errorf("%s precisa de um caminho absoluto", key)
			}
			*dest = values[0]
			continue
		}
		if dest := flags[key]; dest != nil {
			if len(values) != 1 || values[0] != "" {
				return p, fmt.Errorf("%s precisa ser uma opção sem valor", key)
			}
			*dest = true
			continue
		}
		switch key {
		case "Architecture":
			p.Architectures = words(values)
			for _, arch := range p.Architectures {
				if arch == "auto" || !token.MatchString(arch) {
					return p, fmt.Errorf("Architecture precisa ser resolvida por pacman-conf")
				}
			}
		case "CacheDir":
			p.CacheDirs = values
		case "HookDir":
			p.HookDirs = values
		case "DownloadUser":
			if len(values) != 1 || !token.MatchString(values[0]) {
				return p, fmt.Errorf("DownloadUser inválido")
			}
			p.DownloadUser = values[0]
		case "HoldPkg":
			p.HoldPackages = words(values)
		case "IgnorePkg":
			p.IgnorePackages = words(values)
		case "IgnoreGroup":
			p.IgnoreGroups = words(values)
		case "NoUpgrade":
			p.NoUpgrade = words(values)
		case "NoExtract":
			p.NoExtract = words(values)
		case "ParallelDownloads":
			if len(values) != 1 {
				return p, fmt.Errorf("ParallelDownloads precisa de um valor")
			}
			count, err := strconv.ParseUint(values[0], 10, 32)
			if err != nil || count == 0 {
				return p, fmt.Errorf("ParallelDownloads inválido")
			}
			p.ParallelDownloads = uint(count)
		case "SigLevel", "LocalFileSigLevel", "RemoteFileSigLevel":
			// Signature policy is resolved below, after collecting all options.
		case "Color", "VerbosePkgLists", "ILoveCandy", "NoProgressBar", "CleanMethod":
			// These affect pacman's presentation or explicit cache cleaning.
		default:
			return p, fmt.Errorf("diretiva global fora do escopo de preparação: %s", key)
		}
	}
	for _, key := range []string{"RootDir", "DBPath", "GPGDir", "LogFile"} {
		if *paths[key] == "" {
			return p, fmt.Errorf("%s ausente na configuração efetiva", key)
		}
	}
	for _, dirs := range [][]string{p.CacheDirs, p.HookDirs} {
		if len(dirs) == 0 {
			return p, fmt.Errorf("CacheDir e HookDir precisam ser explícitos na configuração efetiva")
		}
		for _, dir := range dirs {
			if !filepath.IsAbs(dir) {
				return p, fmt.Errorf("CacheDir e HookDir precisam de caminhos absolutos")
			}
		}
	}
	var err error
	p.Signature, err = requiredSignature(options.values["SigLevel"], signaturePolicy{})
	if err != nil {
		return p, fmt.Errorf("SigLevel: %w", err)
	}
	p.LocalFileSignature, err = compileSignature(options.values["LocalFileSigLevel"], p.Signature)
	if err != nil {
		return p, fmt.Errorf("LocalFileSigLevel: %w", err)
	}
	p.RemoteFileSignature, err = compileSignature(options.values["RemoteFileSigLevel"], p.Signature)
	if err != nil {
		return p, fmt.Errorf("RemoteFileSigLevel: %w", err)
	}
	for _, name := range order[1:] {
		repo, err := compileRepository(name, sections[name], p.Signature)
		if err != nil {
			return p, fmt.Errorf("repositório %s: %w", name, err)
		}
		p.Repositories = append(p.Repositories, repo)
	}
	return p, nil
}

func compileRepository(name string, config *section, inherited signaturePolicy) (resolvedRepository, error) {
	repo := resolvedRepository{Name: name}
	for _, key := range config.keys {
		switch key {
		case "Server", "CacheServer", "Usage", "SigLevel":
		default:
			return repo, fmt.Errorf("diretiva fora do escopo de preparação: %s", key)
		}
	}
	repo.Servers = config.values["Server"]
	repo.CacheServers = config.values["CacheServer"]
	if len(repo.Servers) == 0 {
		return repo, fmt.Errorf("nenhum Server configurado")
	}
	for _, servers := range [][]string{repo.Servers, repo.CacheServers} {
		for _, server := range servers {
			if server == "" || strings.ContainsAny(server, "\x00\r\n") || strings.Contains(server, "$repo") || strings.Contains(server, "$arch") {
				return repo, fmt.Errorf("endereço de servidor inválido ou não resolvido")
			}
		}
	}
	var err error
	repo.Signature, err = requiredSignature(config.values["SigLevel"], inherited)
	if err != nil {
		return repo, fmt.Errorf("SigLevel: %w", err)
	}
	repo.Usage, err = compileUsage(config.values["Usage"])
	return repo, err
}
