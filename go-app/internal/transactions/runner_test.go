package transactions
import(
 "context"
 "errors"
 "strings"
 "testing"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)
type journal struct{states []string;fail bool}
func(j *journal)Record(id,state string)error{j.states=append(j.states,state);if j.fail{return errors.New("journal error")};return nil}
type fake struct{p Prepared;commits,closes int;commitErr,verifyErr,closeErr error;onCommit func(context.Context)}
func(f *fake)Prepared()Prepared{return f.p}
func(f *fake)Commit(ctx context.Context,emit func(Event))error{f.commits++;if f.onCommit!=nil{f.onCommit(ctx)};emit(Event{Kind:"progress",Message:"secret",Progress:50});return f.commitErr}
func(f *fake)Verify(context.Context)error{return f.verifyErr}
func(f *fake)Close()error{f.closes++;return f.closeErr}
type worker struct{f *fake;err error}
func(w worker)Prepare(context.Context,Request)(Session,error){if w.err!=nil{return nil,w.err};return w.f,nil}
func fixture() (packages.Plan,*fake,*journal){
 p:=packages.Plan{Schema:1,Mode:packages.Install,Targets:[]string{"extra/demo"},Snapshot:strings.Repeat("a",64)}
 return p,&fake{p:Prepared{Schema:1,Mode:p.Mode,Snapshot:p.Snapshot,Complete:true,Changes:[]Change{{Name:"demo",Repository:"extra",After:"1-1"}}}},&journal{}
}
func TestReviewCommit(t *testing.T){
 p,f,j:=fixture();r:=New(worker{f:f},j);q,e:=r.Prepare(context.Background(),p);if e!=nil{t.Fatal(e)}
 if _,e=r.Prepare(context.Background(),p);!errors.Is(e,ErrBusy){t.Fatal(e)}
 if _,e=q.Apply(context.Background(),"wrong",nil);!errors.Is(e,ErrReview)||f.commits!=0{t.Fatal(e)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 f.onCommit=func(c context.Context){cancel();if c.Err()!=nil||c.Done()!=nil{t.Fatal("commit cancellable")}}
 var events []Event
 out,e:=q.Apply(ctx,q.Review().Token,func(v Event){events=append(events,v)})
 if e!=nil||!out.Verified||f.commits!=1||f.closes!=1{t.Fatal(out,e,f)}
 for _,v:=range events{if strings.Contains(v.Message,"secret"){t.Fatal("worker data leaked")}}
 if _,e=q.Apply(ctx,q.Review().Token,nil);e==nil{t.Fatal("replay")}
}
func TestCancelAndPermission(t *testing.T){
 p,f,j:=fixture();r:=New(worker{f:f},j);q,e:=r.Prepare(context.Background(),p);if e!=nil{t.Fatal(e)}
 if e=q.Cancel();e!=nil||f.commits!=0||f.closes!=1{t.Fatal(e)}
 q,e=r.Prepare(context.Background(),p);if e!=nil{t.Fatal(e)};ctx,cancel:=context.WithCancel(context.Background());cancel()
 if _,e=q.Apply(ctx,q.Review().Token,nil);!errors.Is(e,context.Canceled)||f.commits!=0{t.Fatal(e)}
 if _,e=New(worker{err:ErrPermission},j).Prepare(context.Background(),p);!errors.Is(e,ErrPermission){t.Fatal(e)}
 if _,e=New(nil,j).Prepare(context.Background(),p);!errors.Is(e,ErrUnavailable){t.Fatal(e)}
}
func TestRejectDriftAndCommitFailure(t *testing.T){
 p,f,j:=fixture();r:=New(worker{f:f},j);q,e:=r.Prepare(context.Background(),p);if e!=nil{t.Fatal(e)}
 f.p.Changes[0].After="2-1";if _,e=q.Apply(context.Background(),q.Review().Token,nil);!errors.Is(e,ErrReview)||f.commits!=0{t.Fatal(e)}
 q,e=r.Prepare(context.Background(),p);if e!=nil{t.Fatal(e)}
 f.commitErr=errors.New("disk error");out,e:=q.Apply(context.Background(),q.Review().Token,nil);if e==nil||out.State!="uncertain"||out.Verified{t.Fatal(out,e)}
}
func TestExactRemoval(t *testing.T){
 p,f,j:=fixture();p.Mode=packages.Remove;p.Targets=[]string{"demo"};f.p.Mode=p.Mode;f.p.Changes=[]Change{{Name:"demo",Repository:"local",Before:"1-1"},{Name:"other",Repository:"local",Before:"1-1"}}
 if _,e:=New(worker{f:f},j).Prepare(context.Background(),p);!errors.Is(e,ErrReview){t.Fatal(e)}
}
func TestNoCommitWithoutJournal(t *testing.T){
 p,f,j:=fixture();q,e:=New(worker{f:f},j).Prepare(context.Background(),p);if e!=nil{t.Fatal(e)}
 j.fail=true;if _,e=q.Apply(context.Background(),q.Review().Token,nil);e==nil||f.commits!=0{t.Fatal(e)}
}

func TestCloseFailureBlocksRunner(t *testing.T){
 p,f,j:=fixture();r:=New(worker{f:f},j);q,e:=r.Prepare(context.Background(),p);if e!=nil{t.Fatal(e)}
 f.closeErr=errors.New("lock release failed");if e=q.Cancel();e==nil{t.Fatal("ignored close failure")}
 if _,e=r.Prepare(context.Background(),p);!errors.Is(e,ErrBusy){t.Fatal("new session after failed release",e)}
}
func TestConcurrentCancellationCannotInterruptCommit(t *testing.T){
 p,f,j:=fixture();r:=New(worker{f:f},j);q,e:=r.Prepare(context.Background(),p);if e!=nil{t.Fatal(e)}
 f.onCommit=func(context.Context){if e:=q.Cancel();!errors.Is(e,ErrBusy){t.Fatal("cancel during commit",e)}}
 if out,e:=q.Apply(context.Background(),q.Review().Token,nil);e!=nil||!out.Verified{t.Fatal(out,e)}
}
