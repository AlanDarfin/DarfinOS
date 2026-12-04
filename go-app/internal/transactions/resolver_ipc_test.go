package transactions
import(
 "context"
 "encoding/json"
 "errors"
 "os"
 "os/exec"
 "strings"
 "testing"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)
func TestResolverRejectsMalformedRequest(t *testing.T){
 f:=ResolverRequest{Protocol:ResolverProtocol,Nonce:strings.Repeat("a",32),Request:Request{Schema:Schema,Mode:packages.Install,Snapshot:strings.Repeat("b",64),Targets:[]string{"fixture/darfinos-app-fixture"}}}
 data,_:=json.Marshal(f)
 if _,e:=DecodeResolverRequest(data);e!=nil{t.Fatal(e)}
 for _,raw:=range [][]byte{append(append([]byte(nil),data...),[]byte("{}")...),[]byte(strings.Repeat("x",ResolverLimit+1)),[]byte(strings.Replace(string(data),"\"DF3\"","\"DF2\"",1)),[]byte(strings.Replace(string(data),"\"Protocol\":","\"Other\":",1))}{if _,e:=DecodeResolverRequest(raw);e==nil{t.Fatal("accepted malformed request")}}
 f.Request.Targets=[]string{"extra/bash"};data,_=json.Marshal(f);if _,e:=DecodeResolverRequest(data);e==nil{t.Fatal("accepted host target")}
}
func TestResolverIPCRealLab(t *testing.T){
 bin,base,snapshot:=os.Getenv("DARFINOS_TEST_RESOLVER"),os.Getenv("DARFINOS_TEST_RESOLVER_ROOT"),os.Getenv("DARFINOS_TEST_RESOLVER_SNAPSHOT")
 if bin==""||base==""||snapshot==""{t.Skip("requires configured libalpm fixture")}
 if os.Geteuid()==0{t.Fatal("must run unprivileged")}
 w:=resolverProcess{start:func(ctx context.Context)*exec.Cmd{return exec.CommandContext(ctx,bin,base)}}
 j:=&journal{};r:=New(w,j)
 p:=packages.Plan{Schema:Schema,Mode:packages.Install,Targets:[]string{"fixture/darfinos-app-fixture"},Snapshot:snapshot}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 q,e:=r.Prepare(ctx,p);var challenge *ChoiceChallenge
 if q!=nil||!errors.As(e,&challenge){t.Fatal(q,e)}
 req:=challenge.Requirements();if len(req)!=1||len(req[0].Candidates)!=2{t.Fatal(req)}
 selection:=ProviderSelection{Dependency:req[0].Dependency,Repository:"fixture",Name:"darfinos-provider-b",Version:"1-1"}
 q,e=r.PrepareChosen(ctx,challenge,[]ProviderSelection{selection});var preview *ResolvedPreview
 if q!=nil||!errors.As(e,&preview){t.Fatal(q,e)}
 if len(preview.Plan.Changes)!=3||len(preview.Plan.Providers)!=1||preview.Plan.Providers[0]!=selection||len(j.states)!=0{t.Fatal(preview.Plan,j.states)}
 if _,e=r.PrepareChosen(ctx,challenge,[]ProviderSelection{selection});!errors.Is(e,ErrReview){t.Fatal("replayed choice",e)}
 p.Snapshot=strings.Repeat("0",64);if _,e=r.Prepare(ctx,p);e==nil{t.Fatal("stale snapshot accepted")}
}
func TestOldWireCannotIgnoreChoices(t *testing.T){
 w:=processWorker{start:func()*exec.Cmd{t.Fatal("legacy protocol launched");return nil}}
 _,e:=w.Prepare(context.Background(),Request{Schema:Schema,Mode:packages.Install,Snapshot:strings.Repeat("a",64),Targets:[]string{"fixture/darfinos-fixture"},Providers:[]ProviderSelection{{Dependency:"virtual",Repository:"fixture",Name:"provider",Version:"1-1"}}})
 if e==nil{t.Fatal("ignored provider choice")}
}
