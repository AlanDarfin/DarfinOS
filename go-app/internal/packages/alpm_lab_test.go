//go:build linux && cgo && alpm_lab

package packages

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestConfiguredALPMPreparation(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this laboratory as an unprivileged user")
	}
	const target = "darfinos-app-fixture"
	const dependency = "darfinos-virtual>=1"
	const providerA = "darfinos-provider-a"
	const providerB = "darfinos-provider-b"

	base, policy := newALPMFixture(t, "DatabaseOptional")
	expectedUsage := repositoryUsage{Sync: true, Search: true}
	expectedSignatures := signaturePolicy{Package: signatureRule{Check: true}, Database: signatureRule{Check: true, Optional: true}}
	if !slices.Equal(policy.Architectures, []string{"x86_64"}) ||
		!slices.Equal(policy.CacheDirs, []string{filepath.Join(base, "cache")}) ||
		!slices.Equal(policy.HookDirs, []string{filepath.Join(base, "hooks")}) ||
		!slices.Equal(policy.HoldPackages, []string{"darfinos-held"}) ||
		!slices.Equal(policy.IgnorePackages, []string{"darfinos-ignored"}) ||
		!policy.CheckSpace || policy.ParallelDownloads != 2 || policy.Signature != expectedSignatures ||
		policy.LocalFileSignature.Package != (signatureRule{Check: true, Optional: true}) {
		t.Fatal("compiled policy lost configured architecture, directories, or signature rules")
	}
	if len(policy.Repositories) != 2 || policy.Repositories[0].Name != "search-only" ||
		policy.Repositories[0].Usage != expectedUsage || policy.Repositories[1].Name != "fixture" ||
		policy.Repositories[1].Signature != expectedSignatures ||
		!slices.Equal(policy.Repositories[1].Servers, []string{"file://" + filepath.Join(base, "repos/fixture/x86_64")}) {
		t.Fatalf("compiled repository order, usage, signature rules, or included mirrors differ: %+v", policy.Repositories)
	}

	initial, err := preparePolicyLab(base, policy, "fixture", target, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(initial.Add) != 0 || len(initial.Remove) != 0 || len(initial.ProviderRequirements) != 1 {
		t.Fatalf("expected a provider choice without a final plan: %+v", initial)
	}
	choice := initial.ProviderRequirements[0]
	var candidates []string
	for _, candidate := range choice.Candidates {
		candidates = append(candidates, candidate.Repository+"/"+candidate.Name+"@"+candidate.Version)
	}
	slices.Sort(candidates)
	if choice.Dependency != dependency || !slices.Equal(candidates, []string{"fixture/" + providerA + "@1-1", "fixture/" + providerB + "@1-1"}) {
		t.Fatalf("unexpected provider choices: %+v", choice)
	}
	if _, err := preparePolicyLab(base, policy, "fixture", target, map[string]string{dependency: "fixture/darfinos-dependency"}); err == nil {
		t.Fatal("accepted a package outside the provider choices")
	}

	prepared, err := preparePolicyLab(base, policy, "fixture", target, map[string]string{dependency: "fixture/" + providerB})
	if err != nil {
		t.Fatal(err)
	}
	var additions []string
	for _, addition := range prepared.Add {
		additions = append(additions, addition.Repository+"/"+addition.Name+"@"+addition.Version)
	}
	slices.Sort(additions)
	if !slices.Equal(additions, []string{"fixture/" + target + "@1-1", "fixture/darfinos-dependency@1-1", "fixture/" + providerB + "@1-1"}) ||
		len(prepared.Remove) != 0 || len(prepared.ProviderRequirements) != 0 {
		t.Fatalf("unexpected final transaction: %+v", prepared)
	}

	if _, err := preparePolicyLab(base, policy, "search-only", "darfinos-search-fixture", nil); err == nil {
		t.Fatal("accepted an install target from a repository limited to sync and search")
	}
	if _, err := preparePolicyLab(base, policy, "fixture", "darfinos-wrong-arch", nil); err == nil {
		t.Fatal("accepted an installation plan for the wrong architecture")
	}
	if _, err := preparePolicyLab(base, policy, "fixture", "darfinos-mixed-arch", nil); err == nil {
		t.Fatal("accepted an installation plan with a dependency for the wrong architecture")
	}
	if _, err := preparePolicyLab(base, policy, "fixture", "darfinos-ignored", nil); err == nil {
		t.Fatal("accepted an explicit installation target listed in IgnorePkg")
	}
	t.Run("external root", func(t *testing.T) {
		externalPolicy := policy
		externalPolicy.RootDir = t.TempDir()
		if _, err := preparePolicyLab(base, externalPolicy, "fixture", target, nil); err == nil {
			t.Fatal("accepted a root outside the laboratory directory")
		}
	})
	t.Run("existing database lock", func(t *testing.T) {
		lockPath := filepath.Join(policy.DBPath, "db.lck")
		lock := []byte("other transaction\n")
		if err := os.WriteFile(lockPath, lock, 0600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Remove(lockPath); err != nil {
				t.Error(err)
			}
		})
		if _, err := preparePolicyLab(base, policy, "fixture", target, nil); err == nil {
			t.Fatal("accepted preparation with an existing database lock")
		}
		if data, err := os.ReadFile(lockPath); err != nil || !bytes.Equal(data, lock) {
			t.Fatalf("existing database lock changed: %q, %v", data, err)
		}
	})

	t.Run("required database signature", func(t *testing.T) {
		base, policy := newALPMFixture(t, "DatabaseRequired")
		if sig := policy.Repositories[1].Signature.Database; !sig.Check || sig.Optional || sig.TrustAll {
			t.Fatalf("did not compile required trusted database signature: %+v", sig)
		}
		if _, err := preparePolicyLab(base, policy, "fixture", target, nil); err == nil {
			t.Fatal("accepted an unsigned database where the repository requires a signature")
		}
	})
}

func newALPMFixture(t *testing.T, databaseSigLevel string) (string, resolvedPolicy) {
 return newALPMFixtureMode(t,databaseSigLevel,true)
}
func newALPMFixtureMode(t *testing.T,databaseSigLevel string,unchanged bool)(string,resolvedPolicy){
 t.Helper()
	base, err := os.MkdirTemp(t.TempDir(), "darfinos-alpm-")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"root", "db/local", "db/sync", "gpg", "cache", "hooks", "repos/search-only/x86_64", "repos/fixture/x86_64"} {
		if err := os.MkdirAll(filepath.Join(base, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(base, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	dbVersion, err := os.ReadFile("/var/lib/pacman/local/ALPM_DB_VERSION")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture("db/local/ALPM_DB_VERSION", dbVersion)
	writeFixture("mirrorlist", []byte("Server = file://"+base+"/repos/$repo/$arch\n"))
	config := fmt.Sprintf(`[options]
RootDir = %[1]s/root
DBPath = %[1]s/db
GPGDir = %[1]s/gpg
LogFile = %[1]s/pacman.log
CacheDir = %[1]s/cache
HookDir = %[1]s/hooks
Architecture = x86_64
SigLevel = Required DatabaseOptional
LocalFileSigLevel = Optional
CheckSpace
HoldPkg = darfinos-held
IgnorePkg = darfinos-ignored
ParallelDownloads = 2

[search-only]
Include = %[1]s/mirrorlist
Usage = Sync Search

[fixture]
Include = %[1]s/mirrorlist
SigLevel = %[2]s
Usage = All
`, base, databaseSigLevel)
	writeFixture("pacman.conf", []byte(config))
	writeFixture("db/sync/search-only.db", fixtureDatabase(t, []fixturePackage{
		{name: "darfinos-search-fixture"},
		{name: "darfinos-dependency"},
		{name: "darfinos-search-provider", provides: "darfinos-virtual=1"},
	}))
	writeFixture("db/sync/fixture.db", fixtureDatabase(t, []fixturePackage{
		{name: "darfinos-app-fixture", depends: "darfinos-dependency>=1\ndarfinos-virtual>=1"},
		{name: "darfinos-dependency"},
		{name: "darfinos-provider-a", provides: "darfinos-virtual=1"},
		{name: "darfinos-provider-b", provides: "darfinos-virtual=2"},
		{name: "darfinos-old-provider", provides: "darfinos-virtual=0"},
		{name: "darfinos-wrong-arch", arch: "aarch64"},
		{name: "darfinos-mixed-arch", depends: "darfinos-wrong-arch"},
		{name: "darfinos-ignored"},
	}))
	command := exec.Command("pacman-conf", "--config", filepath.Join(base, "pacman.conf"))
	command.Env = append(os.Environ(), "LC_ALL=C")
	raw, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("pacman-conf: %v\n%s", err, raw)
	}
	sections, order, err := parseConfig(string(raw))
	if err != nil {
		t.Fatalf("parse effective pacman.conf: %v\n%s", err, raw)
	}
	policy, err := compilePolicy(sections, order)
	if err != nil {
		t.Fatalf("compile effective pacman.conf: %v\n%s", err, raw)
	}
	before := fixtureDigest(t, base)
	t.Cleanup(func() {
		if unchanged {if after := fixtureDigest(t, base); after != before {
			t.Errorf("prepare changed the private root, fixture databases, or their configuration")
		}}
	})
	return base, policy
}

type fixturePackage struct {
	name, arch, depends, provides string
}

func fixtureDatabase(t *testing.T, packages []fixturePackage) []byte {
	t.Helper()
	var data bytes.Buffer
	compressed := gzip.NewWriter(&data)
	archive := tar.NewWriter(compressed)
	for _, pkg := range packages {
		arch := pkg.arch
		if arch == "" {
			arch = "any"
		}
		const version = "1-1"
		content := fmt.Sprintf(`%%NAME%%
%[1]s

%%VERSION%%
%[2]s

%%DESC%%
DarfinOS lab fixture

%%ARCH%%
%[3]s

%%FILENAME%%
%[1]s-%[2]s-%[3]s.pkg.tar.zst

%%CSIZE%%
128

%%ISIZE%%
128

`, pkg.name, version, arch)
		if pkg.depends != "" {
			content += "%DEPENDS%\n" + pkg.depends + "\n\n"
		}
		if pkg.provides != "" {
			content += "%PROVIDES%\n" + pkg.provides + "\n\n"
		}
		if err := archive.WriteHeader(&tar.Header{Name: pkg.name + "-" + version + "/desc", Mode: 0600, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func fixtureDigest(t *testing.T, base string) string {
	t.Helper()
	var entries strings.Builder
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			fmt.Fprintln(&entries, path)
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected file type in laboratory tree: %s", path)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&entries, "%s %x\n", path, sha256.Sum256(content))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(entries.String())))
}

func TestTypedProviderChoices(t *testing.T){
 base,policy:=newALPMFixture(t,"DatabaseOptional")
 initial,e:=prepareChoiceLab(base,policy,"fixture","darfinos-app-fixture","",nil)
 if e!=nil||len(initial.Requirements)!=1||initial.Snapshot==""{t.Fatal(initial,e)}
 sel:=ProviderSelection{Dependency:initial.Requirements[0].Dependency,Repository:"fixture",Name:"darfinos-provider-b",Version:"1-1"}
 if _,e=prepareChoiceLab(base,policy,"fixture","darfinos-app-fixture","",[]ProviderSelection{sel});e==nil{t.Fatal("accepted no snapshot")}
 bad:=sel;bad.Version="2-1"
 if _,e=prepareChoiceLab(base,policy,"fixture","darfinos-app-fixture",initial.Snapshot,[]ProviderSelection{bad});e==nil{t.Fatal("accepted wrong version")}
 if _,e=prepareChoiceLab(base,policy,"fixture","darfinos-app-fixture",strings.Repeat("a",64),[]ProviderSelection{sel});e==nil{t.Fatal("accepted stale snapshot")}
 final,e:=prepareChoiceLab(base,policy,"fixture","darfinos-app-fixture",initial.Snapshot,[]ProviderSelection{sel})
 if e!=nil||len(final.Add)!=3||len(final.Requirements)!=0{t.Fatal(final,e)}
}

func TestResolverTransportLab(t *testing.T){
 bin, testbin:=os.Getenv("DARFINOS_TEST_RESOLVER"),os.Getenv("DARFINOS_TEST_RESOLVER_TEST")
 if bin==""||testbin==""{t.Skip("requires DF3 subprocess binaries")}
 base,policy:=newALPMFixture(t,"DatabaseOptional")
 snapshot,e:=labChoiceSnapshot(base,policy);if e!=nil{t.Fatal(e)}
 cmd:=exec.Command(testbin,"-test.run","^TestResolverIPCRealLab$","-test.v")
 cmd.Env=append(os.Environ(),"DARFINOS_TEST_RESOLVER_ROOT="+base,"DARFINOS_TEST_RESOLVER_SNAPSHOT="+snapshot)
 out,e:=cmd.CombinedOutput();t.Log(string(out));if e!=nil{t.Fatal(e)}
 if !strings.Contains(string(out),"--- PASS: TestResolverIPCRealLab"){t.Fatal("subprocess integration did not run")}
}

func TestHeldTransactionLab(t *testing.T){
 bin,testbin:=os.Getenv("DARFINOS_TEST_HELD"),os.Getenv("DARFINOS_TEST_RESOLVER_TEST")
 if bin==""||testbin==""{t.Skip("requires DF4 subprocess")}
 base,policy:=newALPMFixtureMode(t,"DatabaseOptional",false)
 // All signing happens in a disposable keyring, never the user's or host's.
 gpg:=func(args ...string)[]byte{
  c:=exec.Command("gpg",append([]string{"--homedir",policy.GPGDir,"--batch","--yes","--pinentry-mode","loopback","--passphrase",""},args...)...)
  out,e:=c.CombinedOutput();if e!=nil{t.Fatalf("gpg: %v %s",e,out)};return out
 }
 gpg("--quick-generate-key","DarfinOS CI Fixture <fixture@example.invalid>","ed25519","sign","1d")
 t.Cleanup(func(){_ = exec.Command("gpgconf","--homedir",policy.GPGDir,"--kill","all").Run()})
 repo:=filepath.Join(base,"repos/fixture/x86_64")
 names:=[]string{"darfinos-app-fixture","darfinos-dependency","darfinos-provider-a","darfinos-provider-b"}
 var archives []string
 for _,name:=range names{
  path:=filepath.Join(repo,name+"-1-1-any.pkg.tar.gz")
  info:="pkgname = "+name+"\npkgver = 1-1\npkgdesc = Synthetic fixture\nbuilddate = 1\npackager = DarfinOS CI\nsize = 4\narch = any\n"
  switch name{case "darfinos-app-fixture":info+="depend = darfinos-dependency>=1\ndepend = darfinos-virtual>=1\n";case "darfinos-provider-a":info+="provides = darfinos-virtual=1\n";case "darfinos-provider-b":info+="provides = darfinos-virtual=2\n"}
  var data bytes.Buffer
  gz:=gzip.NewWriter(&data);tw:=tar.NewWriter(gz)
  for _,entry:=range []struct{name,content string}{{".PKGINFO",info},{name+".txt","test"}}{
   if e:=tw.WriteHeader(&tar.Header{Name:entry.name,Mode:0644,Size:int64(len(entry.content))});e!=nil{t.Fatal(e)}
   if _,e:=tw.Write([]byte(entry.content));e!=nil{t.Fatal(e)}
  }
  if e:=tw.Close();e!=nil{t.Fatal(e)};if e:=gz.Close();e!=nil{t.Fatal(e)}
  if e:=os.WriteFile(path,data.Bytes(),0600);e!=nil{t.Fatal(e)}
  gpg("--detach-sign",path)
  archives=append(archives,path)
 }
 // repo-add includes detached package signatures in the sync database.
 db:=filepath.Join(repo,"fixture.db.tar.gz")
 cmd:=exec.Command("repo-add",append([]string{db},archives...)...)
 cmd.Env=append(os.Environ(),"GNUPGHOME="+policy.GPGDir)
 if out,e:=cmd.CombinedOutput();e!=nil{t.Fatalf("repo-add: %v %s",e,out)}
 raw,e:=os.ReadFile(db);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(policy.DBPath,"sync/fixture.db"),raw,0600);e!=nil{t.Fatal(e)}
 // Keep the repository paths and signed archives in the private fixture.
 snapshot,e:=labChoiceSnapshot(base,policy);if e!=nil{t.Fatal(e)}
 child:=exec.Command(testbin,"-test.run","^TestHeldIPCRealLab$","-test.v")
 child.Env=append(os.Environ(),"DARFINOS_TEST_HELD_ROOT="+base,"DARFINOS_TEST_HELD_SNAPSHOT="+snapshot)
 out,e:=child.CombinedOutput();t.Log(string(out));if e!=nil{t.Fatal(e)}
 if !strings.Contains(string(out),"--- PASS: TestHeldIPCRealLab"){t.Fatal("held integration did not run")}
}
