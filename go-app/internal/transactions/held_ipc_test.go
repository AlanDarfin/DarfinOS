package transactions
import(
 "context"
 "encoding/json"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)
func TestHeldDecisionValidation(t *testing.T){
 d:=HeldDecision{Protocol:HeldProtocol,Nonce:strings.Repeat("a",32),Digest:strings.Repeat("b",64),Kind:"commit"}
 data,_:=json.Marshal(d);if _,e:=DecodeHeldDecision(data);e!=nil{t.Fatal(e)}
 d.Kind="apply";data,_=json.Marshal(d);if _,e:=DecodeHeldDecision(data);e==nil{t.Fatal("invalid decision")}
 d.Kind="commit";d.Digest="wrong";data,_=json.Marshal(d);if _,e:=DecodeHeldDecision(data);e==nil{t.Fatal("invalid digest")}
}
func TestHeldIPCRealLab(t *testing.T){
 bin,base,snapshot:=os.Getenv("DARFINOS_TEST_HELD"),os.Getenv("DARFINOS_TEST_HELD_ROOT"),os.Getenv("DARFINOS_TEST_HELD_SNAPSHOT")
 if bin==""||base==""||snapshot==""{t.Skip("requires signed isolated fixture")}
 if os.Geteuid()==0{t.Fatal("requires ordinary user")}
 w:=heldWorker{start:func()*exec.Cmd{return exec.Command(bin,base)}}
 j:=&journal{};r:=New(w,j)
 p:=packages.Plan{Schema:Schema,Mode:packages.Install,Targets:[]string{"fixture/darfinos-app-fixture"},Snapshot:snapshot}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 lock:=filepath.Join(base,"db","db.lck")
 selectProvider:=func()Pending{
  t.Helper();q,e:=r.Prepare(ctx,p);var c *ChoiceChallenge
  if q!=nil||!errors.As(e,&c){t.Fatal(q,e)}
  if _,e=os.Stat(lock);!os.IsNotExist(e){t.Fatal("question retained lock",e)}
  req:=c.Requirements();if len(req)!=1{t.Fatal(req)}
  q,e=r.PrepareChosen(ctx,c,[]ProviderSelection{{Dependency:req[0].Dependency,Repository:"fixture",Name:"darfinos-provider-b",Version:"1-1"}})
  if e!=nil{t.Fatal(e)}
  if len(q.Review().Prepared.Changes)!=3{t.Fatal(q.Review())}
  if _,e=os.Stat(lock);e!=nil{t.Fatal("review missing native lock",e)}
  return q
 }
 q:=selectProvider()
 if _,e:=r.Prepare(ctx,p);!errors.Is(e,ErrBusy){t.Fatal("concurrent prepare",e)}
 if _,e:=q.Apply(ctx,"wrong",nil);!errors.Is(e,ErrReview){t.Fatal(e)}
 if e:=q.Cancel();e!=nil{t.Fatal(e)}
 if _,e:=os.Stat(lock);!os.IsNotExist(e){t.Fatal("cancel retained lock",e)}
 if _,e:=os.Stat(filepath.Join(base,"root","darfinos-app-fixture.txt"));!os.IsNotExist(e){t.Fatal("cancel changed root",e)}
 q=selectProvider();rawSession:=q.(*pending).session.(*heldSession);if e:=rawSession.input.Close();e!=nil{t.Fatal(e)};if e:=q.Cancel();e!=nil{t.Fatal(e)}
 if _,e:=os.Stat(lock);!os.IsNotExist(e){t.Fatal("EOF retained lock",e)}
 if _,e:=os.Stat(filepath.Join(base,"root","darfinos-app-fixture.txt"));!os.IsNotExist(e){t.Fatal("EOF changed root",e)}
 q=selectProvider();q.(*pending).expire();if _,e:=os.Stat(lock);!os.IsNotExist(e){t.Fatal("expiry retained lock",e)}
 if _,e:=os.Stat(filepath.Join(base,"root","darfinos-app-fixture.txt"));!os.IsNotExist(e){t.Fatal("expiry changed root",e)}
 if e:=os.WriteFile(lock,[]byte("foreign"),0600);e!=nil{t.Fatal(e)}
 if _,e:=r.Prepare(ctx,p);!errors.Is(e,ErrBusy){t.Fatal("foreign lock diagnostic",e)}
 if b,e:=os.ReadFile(lock);e!=nil||string(b)!="foreign"{t.Fatal("foreign lock changed",e)}
 if e:=os.Remove(lock);e!=nil{t.Fatal(e)}
 q=selectProvider();out,e:=q.Apply(ctx,q.Review().Token,nil)
 if e!=nil||!out.Verified{t.Fatal(out,e)}
 if _,e=os.Stat(lock);!os.IsNotExist(e){t.Fatal("commit retained lock",e)}
 for _,name:=range []string{"darfinos-app-fixture","darfinos-dependency","darfinos-provider-b"}{
  data,e:=os.ReadFile(filepath.Join(base,"root",name+".txt"));if e!=nil||string(data)!="test"{t.Fatal(name,e)}
 }
 if _,e=os.Stat(filepath.Join(base,"root","darfinos-provider-a.txt"));!os.IsNotExist(e){t.Fatal("unselected provider installed")}
}
