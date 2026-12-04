package transactions

import (
 "context"
 "fmt"
 "regexp"
 "sort"
 "sync"
 "time"

 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)

// ProviderRequired is a worker response, not a prepared transaction. The
// worker must release its native lock before returning it. On retry the
// worker must recompute the snapshot and validate each exact version/origin.
type ProviderCandidate struct {Repository, Name, Version string}
type ProviderRequirement struct {Dependency string; Candidates []ProviderCandidate}
type ProviderSelection struct {Dependency, Repository, Name, Version string}
type ProviderRequired struct {Snapshot string; Requirements []ProviderRequirement}
func (*ProviderRequired) Error()string{return "escolha explícita de provedor necessária"}

type ChoiceChallenge struct{
 mu sync.Mutex
 owner *Runner
 req Request
 requirements []ProviderRequirement
 expires time.Time
 used bool
}
func (*ChoiceChallenge) Error()string{return "Selecione os provedores antes de preparar a transação."}
func(c *ChoiceChallenge) Requirements()[]ProviderRequirement{return clone(c.requirements)}
func(c *ChoiceChallenge) Expires()time.Time{return c.expires}
var depPattern=regexp.MustCompile(`^[A-Za-z0-9_@+.][A-Za-z0-9_@+.-]{0,127}([<>=]{1,2}[A-Za-z0-9_+.:~%-]{1,255})?$`)
func validRequirement(q ProviderRequirement)bool{
 if !depPattern.MatchString(q.Dependency)||len(q.Candidates)<2||len(q.Candidates)>64{return false}
 seen:=map[string]bool{}
 for _,c:=range q.Candidates{
  if !pkg.MatchString(c.Repository)||!pkg.MatchString(c.Name)||!ver.MatchString(c.Version){return false}
  key:=c.Repository+"/"+c.Name
  if seen[key]{return false};seen[key]=true
 }
 return true
}
func(r *Runner) challenge(req Request,needed *ProviderRequired)error{
 if needed==nil||needed.Snapshot!=req.Snapshot||req.Mode==packages.Remove||len(needed.Requirements)==0||len(needed.Requirements)+len(req.Providers)>64{return ErrReview}
 seen:=map[string]bool{}
 for _,c:=range req.Providers{seen[c.Dependency]=true}
 for _,q:=range needed.Requirements{if seen[q.Dependency]||!validRequirement(q){return ErrReview};seen[q.Dependency]=true}
 return &ChoiceChallenge{owner:r,req:clone(req),requirements:clone(needed.Requirements),expires:time.Now().Add(2*time.Minute)}
}
func(r *Runner) PrepareChosen(ctx context.Context,c *ChoiceChallenge,selected []ProviderSelection)(Pending,error){
 if c==nil||c.owner!=r{return nil,ErrReview}
 c.mu.Lock()
 if c.used||time.Now().After(c.expires)||len(selected)!=len(c.requirements){c.mu.Unlock();return nil,ErrReview}
 req:=clone(c.req)
 seen:=map[string]bool{}
 for _,s:=range selected{
  found:=false
  if seen[s.Dependency]{c.mu.Unlock();return nil,ErrReview}
  for _,q:=range c.requirements{if q.Dependency==s.Dependency{for _,candidate:=range q.Candidates{if candidate.Repository==s.Repository&&candidate.Name==s.Name&&candidate.Version==s.Version{found=true}}}}
  if !found{c.mu.Unlock();return nil,fmt.Errorf("provedor não pertence à revisão: %w",ErrReview)}
  seen[s.Dependency]=true;req.Providers=append(req.Providers,s)
 }
 c.used=true;c.mu.Unlock()
 return r.prepare(ctx,req)
}
func sameProviders(a,b []ProviderSelection)bool{
 if len(a)!=len(b){return false}
 a=append([]ProviderSelection(nil),a...);b=append([]ProviderSelection(nil),b...)
 sort.Slice(a,func(i,j int)bool{return a[i].Dependency<a[j].Dependency});sort.Slice(b,func(i,j int)bool{return b[i].Dependency<b[j].Dependency})
 for i:=range a{if a[i]!=b[i]{return false}}
 return true
}
