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

func TestRealWorkerInstallUpgrade(t *testing.T){
 bin,root:=os.Getenv("DARFINOS_TEST_WORKER"),os.Getenv("DARFINOS_TEST_ROOT")
 if bin==""||root==""{t.Skip("requires disposable Arch worker laboratory")}
 if os.Geteuid()==0{t.Fatal("lab must run unprivileged")}
 t.Setenv("XDG_STATE_HOME",filepath.Join(root,"state"))
 j,e:=NewJournal();if e!=nil{t.Fatal(e)}
 r:=New(processWorker{start:func()*exec.Cmd{return exec.Command(bin,root)}},j)
 for _,mode:=range []packages.Mode{packages.Install,packages.Upgrade}{
  p:=packages.Plan{Schema:1,Mode:mode,Snapshot:strings.Repeat("b",64)}
  want,old:="1-1","";if mode==packages.Install{p.Targets=[]string{"fixture/darfinos-fixture"}}else{want,old="2-1","1-1"}
  ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second)
  q,e:=r.Prepare(ctx,p);if e!=nil{cancel();t.Fatal(e)}
  review:=q.Review()
  if len(review.Prepared.Changes)!=1||review.Prepared.Changes[0].Before!=old||review.Prepared.Changes[0].After!=want{_ = q.Cancel();cancel();t.Fatal(review)}
  out,e:=q.Apply(ctx,review.Token,nil);cancel();if e!=nil||!out.Verified{t.Fatal(mode,out,e)}
  data,e:=os.ReadFile(filepath.Join(root,"root","fixture.txt"));if e!=nil||string(data)!=want+"\n"{t.Fatal(mode,string(data),e)}
  if _,e=os.Stat(filepath.Join(root,"db","db.lck"));!os.IsNotExist(e){t.Fatal("lock retained",e)}
 }
}
