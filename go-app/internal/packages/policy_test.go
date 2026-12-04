package packages

import (
	"slices"
	"strings"
	"testing"
)

const labConfig = `[options]
RootDir = /lab/root
DBPath = /lab/db
GPGDir = /lab/gpg
LogFile = /lab/pacman.log
CacheDir = /lab/cache with spaces
HookDir = /lab/hooks
Architecture = x86_64
HoldPkg = held
IgnorePkg = pinned
IgnoreGroup = pinned-group
NoUpgrade = etc/fixture.conf
NoExtract = usr/share/fixture/*
NoExtract = !usr/share/fixture/keep
SigLevel = PackageRequired
SigLevel = DatabaseOptional
LocalFileSigLevel = PackageOptional
[extra]
Server = file:///lab/mirror-a
Server = file:///lab/mirror-b
CacheServer = file:///lab/mirror-cache
Usage = Sync
Usage = Search
[core]
Server = file:///lab/mirror-c
SigLevel = DatabaseRequired
`

func TestCompileResolvedPolicy(t *testing.T) {
	sections, order, err := parseConfig(labConfig)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := compilePolicy(sections, order)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(policy.CacheDirs, []string{"/lab/cache with spaces"}) ||
		!slices.Equal(policy.HoldPackages, []string{"held"}) ||
		!slices.Equal(policy.IgnorePackages, []string{"pinned"}) ||
		!slices.Equal(policy.IgnoreGroups, []string{"pinned-group"}) ||
		!slices.Equal(policy.NoUpgrade, []string{"etc/fixture.conf"}) ||
		!slices.Equal(policy.NoExtract, []string{"usr/share/fixture/*", "!usr/share/fixture/keep"}) {
		t.Fatal("effective paths or package policy lost")
	}
	if !policy.Signature.Package.requiredAndTrusted() || !policy.Signature.Database.Optional ||
		!policy.LocalFileSignature.Package.Optional || policy.RemoteFileSignature != policy.Signature {
		t.Fatal("incorrect global or archive signature policy")
	}
	extra, core := policy.Repositories[0], policy.Repositories[1]
	if extra.Name != "extra" || core.Name != "core" || extra.Usage != (repositoryUsage{Sync: true, Search: true}) ||
		!core.Usage.Install || !core.Signature.Database.requiredAndTrusted() || extra.Signature != policy.Signature ||
		!slices.Equal(extra.Servers, []string{"file:///lab/mirror-a", "file:///lab/mirror-b"}) ||
		!slices.Equal(extra.CacheServers, []string{"file:///lab/mirror-cache"}) {
		t.Fatal("repository order or effective policy lost")
	}
}

func TestCompileResolvedPolicyRejectsUnsupportedInput(t *testing.T) {
	for _, tc := range []struct{ name, match, replace string }{
		{"unsafe global package signature", "PackageRequired", "PackageOptional"},
		{"unsafe repository package signature", "SigLevel = DatabaseRequired", "SigLevel = PackageTrustAll"},
		{"unknown usage", "Usage = Search", "Usage = Find"},
		{"unresolved architecture", "Architecture = x86_64", "Architecture = auto"},
		{"relative database", "DBPath = /lab/db", "DBPath = lab/db"},
		{"duplicate root", "RootDir = /lab/root", "RootDir = /lab/root\nRootDir = /other"},
		{"external downloader", "Architecture = x86_64", "Architecture = x86_64\nXferCommand = sensitive-value"},
		{"unknown repository key", "Usage = Search", "OtherKey = sensitive-value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := strings.Replace(labConfig, tc.match, tc.replace, 1)
			sections, order, err := parseConfig(config)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := compilePolicy(sections, order); err == nil || strings.Contains(err.Error(), "sensitive-value") {
				t.Fatalf("expected redacted rejection, got %v", err)
			}
		})
	}
}
