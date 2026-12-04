package transactions
import("context";"errors";"testing")
type choiceWorker struct{f *fake;calls int;drift bool}
func(w *choiceWorker)Prepare(_ context.Context,r Request)(Session,error){
 w.calls++
 if len(r.Providers)==0{return nil,&ProviderRequired{Snapshot:r.Snapshot,Requirements:[]ProviderRequirement{{Dependency:"virtual>=1",Candidates:[]ProviderCandidate{{Repository:"extra",Name:"provider-a",Version:"1-1"},{Repository:"extra",Name:"provider-b",Version:"2-1"}}}}}}
 w.f.p.Providers=append([]ProviderSelection(nil),r.Providers...)
 s:=r.Providers[0];if w.drift{s.Version="3-1"}
 w.f.p.Changes=append(w.f.p.Changes,Change{Name:s.Name,Repository:s.Repository,After:s.Version})
 return w.f,nil
}
func TestProviderChallenge(t *testing.T){
 p,f,j:=fixture();w:=&choiceWorker{f:f};r:=New(w,j);ctx:=context.Background()
 q,e:=r.Prepare(ctx,p);var c *ChoiceChallenge
 if q!=nil||!errors.As(e,&c)||f.commits!=0{t.Fatal(q,e)}
 if len(c.Requirements())!=1||len(j.states)!=0{t.Fatal("challenge created journal or lost requirements")}
 bad:=ProviderSelection{Dependency:"virtual>=1",Repository:"extra",Name:"provider-b",Version:"3-1"}
 if _,e=r.PrepareChosen(ctx,c,[]ProviderSelection{bad});!errors.Is(e,ErrReview){t.Fatal(e)}
 good:=ProviderSelection{Dependency:"virtual>=1",Repository:"extra",Name:"provider-b",Version:"2-1"}
 if _,e=New(w,j).PrepareChosen(ctx,c,[]ProviderSelection{good});!errors.Is(e,ErrReview){t.Fatal("foreign challenge",e)}
 q,e=r.PrepareChosen(ctx,c,[]ProviderSelection{good});if e!=nil{t.Fatal(e)}
 if len(q.Review().Prepared.Providers)!=1||q.Review().Prepared.Providers[0]!=good{t.Fatal(q.Review())}
 if _,e=r.PrepareChosen(ctx,c,[]ProviderSelection{good});!errors.Is(e,ErrReview){t.Fatal("replay",e)}
 if e=q.Cancel();e!=nil||f.commits!=0{t.Fatal(e)}
}
func TestProviderVersionDrift(t *testing.T){
 p,f,j:=fixture();r:=New(&choiceWorker{f:f,drift:true},j)
 _,e:=r.Prepare(context.Background(),p);var c *ChoiceChallenge;if !errors.As(e,&c){t.Fatal(e)}
 if _,e=r.PrepareChosen(context.Background(),c,[]ProviderSelection{{Dependency:"virtual>=1",Repository:"extra",Name:"provider-b",Version:"2-1"}});!errors.Is(e,ErrReview)||f.commits!=0||f.closes!=1{t.Fatal(e)}
}
