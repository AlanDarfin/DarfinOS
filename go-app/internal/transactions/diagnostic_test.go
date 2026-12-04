package transactions
import("context";"errors";"os/exec";"strings";"testing";"github.com/AlanDarfin/DarfinOS/go-app/internal/packages")
func TestDF4Diagnostics(t *testing.T){
 req:=Request{Schema:Schema,Mode:packages.Install,Targets:[]string{"fixture/darfinos-app-fixture"},Snapshot:strings.Repeat("a",64)}
 for _,tc:=range []struct{cmd func()*exec.Cmd;code string}{{func()*exec.Cmd{return exec.Command("/nonexistent-df4")},"start-failed"},{func()*exec.Cmd{return exec.Command("sh","-c","exit 10")},"root-forbidden"},{func()*exec.Cmd{return exec.Command("sh","-c","exit 11")},"invalid-argument"},{func()*exec.Cmd{return exec.Command("sh","-c","exit 0")},"prepare-eof"}}{
  _,e:=(heldWorker{start:tc.cmd}).Prepare(context.Background(),req);var d *Diagnostic;if !errors.As(e,&d)||d.Code!=tc.code{t.Fatal(tc.code,e)}
 }
 if strings.Contains(SafeDiagnostic(errors.New("secret stderr")),"secret"){t.Fatal("raw error leaked")}
 if !errors.Is(diagnostic("review","review-expired"),ErrReview){t.Fatal("lost review sentinel")}
 p,f,j:=fixture();f.commitErr=diagnostic("commit","commit-unconfirmed")
 q,e:=New(worker{f:f},j).Prepare(context.Background(),p);if e!=nil{t.Fatal(e)}
 out,e:=q.Apply(context.Background(),q.Review().Token,nil)
 var d *Diagnostic;if out.State!="uncertain"||!errors.As(e,&d)||d.Code!="commit-unconfirmed"||f.commits!=1{t.Fatal(out,e)}
}
