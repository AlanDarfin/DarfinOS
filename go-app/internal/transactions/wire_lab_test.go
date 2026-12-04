package transactions
import(
 "context"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)
// Executed only by the dedicated Arch laboratory workflow.
func TestRealWorkerLab(t *testing.T){
 bin,root:=os.Getenv("DARFINOS_TEST_WORKER"),os.Getenv("DARFINOS_TEST_ROOT")
 if bin==""||root==""{t.Skip("requires disposable Arch worker laboratory")}
 if os.Geteuid()==0{t.Fatal("lab must run unprivileged")}
 t.Setenv("XDG_STATE_HOME",filepath.Join(root,"state"))
 j,e:=NewJournal();if e!=nil{t.Fatal(e)}
 w:=processWorker{start:func()*exec.Cmd{return exec.Command(bin,root)}}
 r:=New(w,j)
 p:=packages.Plan{Schema:1,Mode:packages.Remove,Targets:[]string{"darfinos-fixture"},Snapshot:strings.Repeat("a",64)}
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 // Simulate a client losing its connection before commit. EOF releases lock.
 req,e:=request(p);if e!=nil{t.Fatal(e)}
 session,e:=w.Prepare(ctx,req);if e!=nil{t.Fatal(e)}
 if e=session.Close();e!=nil{t.Fatal(e)}
 if _,e=os.Stat(filepath.Join(root,"db","db.lck"));!os.IsNotExist(e){t.Fatal("disconnect left lock",e)}
 if _,e=os.Stat(filepath.Join(root,"root","fixture.txt"));e!=nil{t.Fatal("disconnect modified fixture",e)}
 q,e:=r.Prepare(ctx,p);if e!=nil{t.Fatal(e)}
 if _,e=os.Stat(filepath.Join(root,"db","db.lck"));e!=nil{t.Fatal("missing native lock",e)}
 if _,e=os.Stat(filepath.Join(root,"root","fixture.txt"));e!=nil{t.Fatal(e)}
 if e=q.Cancel();e!=nil{t.Fatal(e)}
 if _,e=os.Stat(filepath.Join(root,"db","db.lck"));!os.IsNotExist(e){t.Fatal("lock retained",e)}
 if _,e=os.Stat(filepath.Join(root,"root","fixture.txt"));e!=nil{t.Fatal("cancel removed file",e)}
 q,e=r.Prepare(ctx,p);if e!=nil{t.Fatal(e)}
 if _,e=q.Apply(ctx,"invalid",nil);e==nil{t.Fatal("accepted invalid token")}
 if _,e=os.Stat(filepath.Join(root,"root","fixture.txt"));e!=nil{t.Fatal("invalid token removed file",e)}
 out,e:=q.Apply(ctx,q.Review().Token,nil);if e!=nil||!out.Verified{t.Fatal(out,e)}
 if _,e=os.Stat(filepath.Join(root,"root","fixture.txt"));!os.IsNotExist(e){t.Fatal("file not removed",e)}
 if _,e=os.Stat(filepath.Join(root,"db","db.lck"));!os.IsNotExist(e){t.Fatal("lock retained",e)}
 if _,e=r.Prepare(ctx,p);e==nil{t.Fatal("removed package prepared again")}
 if _,e=os.Stat(filepath.Join(root,"db","db.lck"));!os.IsNotExist(e){t.Fatal("failed prepare left lock",e)}
}
