package packages
import (
 "context"
 "errors"
 "strings"
 "testing"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)
func fixture(t *testing.T)Service{
 t.Helper()
 return Service{
 Detect:func(context.Context)suite.Platform{return suite.Platform{ID:"arch",Arch:"amd64",Repositories:[]string{"core","extra"},Tools:map[string]bool{"pacman":true,"pacman-conf":true}}},
 Locked:func(string)(bool,error){return false,nil},
 Query:func(ctx context.Context,bin string,args ...string)(Output,error){
  if bin=="pacman-conf"{if len(args)==0{return Output{Stdout:"[options]\nsecret=hidden"},nil};return Output{Stdout:"/var/lib/pacman\n"},nil}
  switch args[0]{
  case "-Q":return Output{Stdout:"base 1-1\nold 1-1\n"},nil
  case "-Sl":return Output{Stdout:"core base 2-1 [installed: 1-1]\nextra demo 3-1\nextra dep 1-1\n"},nil
  case "-Su":
   if !strings.Contains(strings.Join(args," "),"--print")||strings.Contains(strings.Join(args," "),"--noconfirm"){t.Fatal(args)}
   rows:="core\tbase\t2-1\t\t\t\t\n"
   if args[len(args)-1]=="extra/demo"{rows+="extra\tdep\t1-1\t\t\t\t\nextra\tdemo\t3-1\tdep\told\t\t\n"}
   return Output{Stdout:rows},nil
  case "-R":return Output{Stdout:"old\t1-1\n"},nil
  default:t.Fatal("unexpected command",bin,args);return Output{},errors.New("unexpected")
  }
 }}
}
func TestCatalogOrigin(t *testing.T){s:=fixture(t);c,e:=s.Search(context.Background(),Install,"demo");if e!=nil||c.Total!=1||c.Entries[0].ID!="extra/demo"{t.Fatal(c,e)}}
func TestInstallIncludesUpgrade(t *testing.T){
 s:=fixture(t);p,e:=s.Preview(context.Background(),Install,[]string{"extra/demo"});if e!=nil||len(p.Changes)!=3||p.Executable||p.Denied==""||p.Token==""{t.Fatal(p,e)}
 if p.Changes[2].Conflicts!="old"||!p.Changes[2].Requested||p.Changes[0].Before!="1-1"{t.Fatal(p)}
 q,e:=s.Preview(context.Background(),Install,[]string{"extra/demo"});if e!=nil||q.Token!=p.Token{t.Fatal("unstable preview",e)}
}
func TestUpgradeAndRemove(t *testing.T){s:=fixture(t);p,e:=s.Preview(context.Background(),Upgrade,nil);if e!=nil||len(p.Changes)!=1{t.Fatal(p,e)};p,e=s.Preview(context.Background(),Remove,[]string{"old"});if e!=nil||p.Changes[0].Kind!="remove"{t.Fatal(p,e)}}
func TestRejectUnsafe(t *testing.T){
 s:=fixture(t);for _,ids:=range [][]string{{"--noconfirm"},{"extra/demo;id"},{"unknown/demo"},{"extra/demo","extra/demo"}}{if _,e:=s.Preview(context.Background(),Install,ids);e==nil{t.Fatal(ids)}}
 s.Locked=func(string)(bool,error){return true,nil};if _,e:=s.Search(context.Background(),Install,"");e==nil{t.Fatal("lock ignored")}
}
func TestDriftAndUnsupported(t *testing.T){
 s:=fixture(t);base:=s.Query;count:=0
 s.Query=func(ctx context.Context,n string,a ...string)(Output,error){if n=="pacman"&&a[0]=="-Q"{count++;if count>1{return Output{Stdout:"base 2-1\nold 1-1\n"},nil}};return base(ctx,n,a...)}
 if _,e:=s.Preview(context.Background(),Install,[]string{"extra/demo"});e==nil{t.Fatal("drift accepted")}
 for _, id := range []string{"artix", "cachyos", "omarchy", "fedora"} { s=fixture(t); s.Detect=func(context.Context)suite.Platform{return suite.Platform{ID:id}}; if _,e:=s.Search(context.Background(),Install,"");e==nil{t.Fatalf("unsupported distro accepted: %s",id)} }
}
func TestFailedResolution(t *testing.T){s:=fixture(t);base:=s.Query;s.Query=func(ctx context.Context,n string,a ...string)(Output,error){if n=="pacman"&&a[0]=="-Su"{return Output{Stderr:"conflict"},errors.New("exit 1")};return base(ctx,n,a...)};if _,e:=s.Preview(context.Background(),Install,[]string{"extra/demo"});e==nil{t.Fatal("failure swallowed")}}

func TestUnexpectedOriginAndProvider(t *testing.T){s:=fixture(t);q:=s.Query;s.Query=func(ctx context.Context,n string,a ...string)(Output,error){if n=="pacman"&&a[0]=="-Su"{return Output{Stdout:"unknown\tdemo\t3-1\t\t\t\t\n"},nil};return q(ctx,n,a...)};if _,e:=s.Preview(context.Background(),Install,[]string{"extra/demo"});e==nil{t.Fatal("unexpected origin accepted")}}
func TestConfigDrift(t *testing.T){s:=fixture(t);q:=s.Query;calls:=0;s.Query=func(ctx context.Context,n string,a ...string)(Output,error){if n=="pacman-conf"&&len(a)==0{calls++;if calls>1{return Output{Stdout:"changed config"},nil}};return q(ctx,n,a...)};if _,e:=s.Preview(context.Background(),Upgrade,nil);e==nil{t.Fatal("configuration drift accepted")}}

func TestExactNameLookupUsesSingleConsistentInventory(t *testing.T) {
	s := fixture(t)
	available, installed, err := s.Lookup(context.Background(), []string{"base", "demo", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if available["base"].ID != "core/base" || available["demo"].ID != "extra/demo" {
		t.Fatalf("exact lookup returned wrong origins: %#v", available)
	}
	if installed["base"] != "1-1" || installed["demo"] != "" {
		t.Fatalf("installed versions not preserved: %#v", installed)
	}
	if _, ok := available["missing"]; ok {
		t.Fatal("unknown package unexpectedly available")
	}
}
func TestExactNameLookupRejectsInvalidAndDuplicateNames(t *testing.T) {
	s := fixture(t)
	for _, names := range [][]string{{}, {"base", "base"}, {"../base"}} {
		if _, _, err := s.Lookup(context.Background(), names); err == nil {
			t.Fatalf("invalid lookup accepted: %#v", names)
		}
	}
}
