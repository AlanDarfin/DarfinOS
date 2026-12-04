// Package transactions defines the privileged-worker boundary. The production
// worker is intentionally not wired until platform and privilege review.
package transactions

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "regexp"
 "sort"
 "sync"
 "time"

 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)
const Schema=1
var (
 ErrBusy=errors.New("outra transação DarfinOS está ativa")
 ErrPermission=errors.New("autorização nativa recusada ou indisponível")
 ErrUnavailable=errors.New("worker privilegiado não homologado")
 ErrReview=errors.New("revisão ausente, divergente ou expirada")
)
type Change struct {Name,Repository,Before,After string}
type Prepared struct {
 Schema int
 Mode packages.Mode
 Snapshot string
 Changes []Change
 Notices []string
 Providers []ProviderSelection
 // Complete means the worker resolved additions, removals and provider choices
 // under its native database lock. It does not mean commit will succeed.
 Complete bool
}
type Request struct {Schema int;Mode packages.Mode; Targets []string;Snapshot string;Providers []ProviderSelection}
type Review struct {ID,Token string;Prepared Prepared;Expires time.Time}
type Event struct {Schema int;Kind,Message string;Progress int;Final bool}
type Outcome struct {State string;Verified bool;Recovery string}
type Worker interface {
 // Authenticate through an approved external native agent, never via TUI stdin.
 Prepare(context.Context,Request)(Session,error)
}
type Session interface {
 // Holds the native transaction lock until Close. No mutations before Commit.
 Prepared() Prepared
 Commit(context.Context,func(Event)) error
 Verify(context.Context) error
 Close() error
}
type Journal interface {Record(id,state string) error}
type Runner struct {
 mu sync.Mutex
 worker Worker
 journal Journal
 active bool
}
func New(w Worker,j Journal)*Runner{return &Runner{worker:w,journal:j}}
type pending struct {mu sync.Mutex;runner *Runner;session Session;review Review;closed bool;timer *time.Timer}
type Pending interface {
 Review() Review
 Apply(context.Context,string,func(Event))(Outcome,error)
 Cancel() error
}
var pkg=regexp.MustCompile(`^[A-Za-z0-9_@+.][A-Za-z0-9_@+.-]{0,127}$`)
var ver=regexp.MustCompile(`^[A-Za-z0-9_+.:~%-][A-Za-z0-9_+.:~%-]{0,255}$`)
var digest=regexp.MustCompile(`^[a-f0-9]{64}$`)
func id() (string,error){var b [16]byte;_,e:=rand.Read(b[:]);return hex.EncodeToString(b[:]),e}
func clone[T any](v T) T {b,_:=json.Marshal(v);var x T;_ = json.Unmarshal(b,&x);return x}
func seal(r Review)string{r.Token="";b,_:=json.Marshal(r);h:=sha256.Sum256(b);return hex.EncodeToString(h[:])}
func request(p packages.Plan)(Request,error){
 // The previous-stage token is never an authorization token. The worker
 // receives identifiers only, not argv, file paths, or metadata commands.
 r:=Request{Schema:Schema,Mode:p.Mode,Targets:append([]string(nil),p.Targets...),Snapshot:p.Snapshot}
 if p.Schema!=Schema||!digest.MatchString(r.Snapshot)||len(r.Targets)>packages.Limit{return r,ErrReview}
 if r.Mode!=packages.Install&&r.Mode!=packages.Upgrade&&r.Mode!=packages.Remove{return r,ErrReview}
 if (r.Mode==packages.Upgrade)!=(len(r.Targets)==0){return r,ErrReview}
 sort.Strings(r.Targets)
 for i,t:=range r.Targets{
  if i>0&&r.Targets[i-1]==t{return r,ErrReview}
  if r.Mode==packages.Remove{if !pkg.MatchString(t){return r,ErrReview};continue}
  parts:=splitID(t);if len(parts)!=2||!pkg.MatchString(parts[0])||!pkg.MatchString(parts[1]){return r,ErrReview}
 }
 return r,nil
}
func splitID(s string)[]string{for i:=range s{if s[i]=='/'{return []string{s[:i],s[i+1:]}}};return nil}
func validate(r Request,p Prepared)error{
 if p.Schema!=Schema||!p.Complete||p.Mode!=r.Mode||p.Snapshot!=r.Snapshot||len(p.Changes)>20000||len(p.Notices)>128{return ErrReview}
 if !sameProviders(r.Providers,p.Providers){return ErrReview}
 seen:=map[string]bool{}
 for _,c:=range p.Changes{
  if !pkg.MatchString(c.Name)||!pkg.MatchString(c.Repository)||seen[c.Name]||(c.Before==""&&c.After=="")||(c.Before!=""&&!ver.MatchString(c.Before))||(c.After!=""&&!ver.MatchString(c.After)){return ErrReview}
  seen[c.Name]=true
 }
 for _,selection:=range r.Providers{found:=false;for _,c:=range p.Changes{if c.Name==selection.Name&&c.Repository==selection.Repository&&c.After==selection.Version{found=true;break}};if !found{return ErrReview}}
 for _,n:=range p.Notices{if len(n)>4096{return ErrReview}}
 if r.Mode==packages.Remove{
  // No cascades or unexpected additions. Exact removal set only.
  if len(p.Changes)!=len(r.Targets){return ErrReview}
  for _,c:=range p.Changes{if !seen[c.Name]||c.Before==""||c.After!=""||c.Repository!="local"{return ErrReview}}
  for _,t:=range r.Targets{if !seen[t]{return ErrReview}}
 }
 return nil
}
func (r *Runner) release(){r.mu.Lock();r.active=false;r.mu.Unlock()}
func (r *Runner) Prepare(ctx context.Context,p packages.Plan)(Pending,error){
 req,e:=request(p);if e!=nil{return nil,e}
 return r.prepare(ctx,req)
}
func (r *Runner) prepare(ctx context.Context,req Request)(Pending,error){
 var e error
 if r.worker==nil||r.journal==nil{return nil,ErrUnavailable}
 r.mu.Lock();if r.active{r.mu.Unlock();return nil,ErrBusy};r.active=true;r.mu.Unlock()
 session,e:=r.worker.Prepare(ctx,clone(req));if e!=nil{
  if session!=nil{if closeErr:=session.Close();closeErr!=nil{return nil,errors.Join(e,closeErr)}}
  r.release()
  if ctx.Err()!=nil{var d *Diagnostic;if errors.As(e,&d){return nil,e};return nil,ctx.Err()}
  var preview *ResolvedPreview
  if errors.As(e,&preview){if session!=nil||preview==nil||validate(req,preview.Plan)!=nil{return nil,ErrReview};return nil,&ResolvedPreview{Plan:clone(preview.Plan)}}
  var needed *ProviderRequired
  if errors.As(e,&needed){return nil,r.challenge(req,needed)}
  return nil,e
 }
 if session==nil{r.release();return nil,ErrUnavailable}
 fail:=func(e error)(Pending,error){if closeErr:=session.Close();closeErr!=nil{return nil,errors.Join(e,closeErr)};r.release();return nil,e}
 if e=ctx.Err();e!=nil{return fail(e)}
 prepared:=clone(session.Prepared());if e=validate(req,prepared);e!=nil{return fail(e)}
 rid,e:=id();if e!=nil{return fail(e)}
 review:=Review{ID:rid,Prepared:prepared,Expires:time.Now().UTC().Add(2*time.Minute)}
 review.Token=seal(review)
 if e=r.journal.Record(rid,"prepared");e!=nil{return fail(e)}
 q:=&pending{runner:r,session:session,review:review}
 // Abandoned review releases its native lock; timer never interrupts commit.
 q.timer=time.AfterFunc(time.Until(review.Expires),func(){q.expire()})
 return q,nil
}
func (p *pending)Review()Review{return clone(p.review)}
func (p *pending) finish()error{p.closed=true;if p.timer!=nil{p.timer.Stop()};if e:=p.session.Close();e!=nil{return fmt.Errorf("sessão não liberada; novas transações bloqueadas: %w",e)};p.runner.release();return nil}
func (p *pending) expire(){p.mu.Lock();defer p.mu.Unlock();if !p.closed{_ = p.runner.journal.Record(p.review.ID,"cancelled");_ = p.finish()}}
func (p *pending) Cancel()error{
 if !p.mu.TryLock(){return ErrBusy};defer p.mu.Unlock()
 if p.closed{return nil}
 e:=p.runner.journal.Record(p.review.ID,"cancelled");return errors.Join(e,p.finish())
}
func (p *pending) Apply(ctx context.Context,token string,emit func(Event))(out Outcome,err error){
 p.mu.Lock();defer p.mu.Unlock()
 if p.closed{if time.Now().After(p.review.Expires){return Outcome{State:"review-required"},diagnostic("review","review-expired")};return Outcome{State:"closed"},ErrReview}
 if time.Now().After(p.review.Expires){_ = p.runner.journal.Record(p.review.ID,"cancelled");return Outcome{State:"review-required"},errors.Join(diagnostic("review","review-expired"),p.finish())};if token!=p.review.Token{return Outcome{State:"review-required"},ErrReview}
 if e:=ctx.Err();e!=nil{_ = p.runner.journal.Record(p.review.ID,"cancelled");return Outcome{State:"cancelled"},errors.Join(e,p.finish())}
 if p.timer!=nil{p.timer.Stop()}
 defer func(){if releaseErr:=p.finish();releaseErr!=nil{err=errors.Join(err,diagnostic("release","release-failed"));if out.Verified{out.State="release-error";out.Recovery="Resultado verificado, mas liberação não comprovada; não repita a operação."}}}()
 if seal(p.review)!=token||seal(Review{ID:p.review.ID,Prepared:clone(p.session.Prepared()),Expires:p.review.Expires})!=token{_ = p.runner.journal.Record(p.review.ID,"cancelled");return Outcome{State:"review-required"},ErrReview}
 if e:=p.runner.journal.Record(p.review.ID,"committing");e!=nil{return Outcome{State:"not-started"},e}
 // Cancellation is observed only before the commit boundary. Do not propagate
 // caller cancellation, deadline or signal to a transaction in commit.
 if e:=ctx.Err();e!=nil{_ = p.runner.journal.Record(p.review.ID,"cancelled");return Outcome{State:"cancelled"},e}
 publish:=func(kind,msg string,progress int,final bool){if emit!=nil{emit(Event{Schema:Schema,Kind:kind,Message:msg,Progress:progress,Final:final})}}
 publish("step","Commit iniciado; não interrompa a transação.",0,false)
 commitCtx:=context.WithoutCancel(ctx)
 // Worker text may contain paths, secrets or control sequences. Only fixed
 // event classes and numeric progress cross this boundary.
 e:=p.session.Commit(commitCtx,func(v Event){if v.Kind=="progress"&&v.Progress>=0&&v.Progress<=100{publish("progress","Transação em andamento",v.Progress,false)}})
 recovery:="Verifique o estado do Pacman, logs e recuperação da distribuição; sem rollback automático."
 if e!=nil{var d *Diagnostic;if errors.As(e,&d)&&validDiagnostic(d)&&d.Stage=="review"{_ = p.runner.journal.Record(p.review.ID,"cancelled");return Outcome{State:"review-required"},d};_ = p.runner.journal.Record(p.review.ID,"uncertain");publish("error",recovery,100,true);if errors.As(e,&d)&&validDiagnostic(d){return Outcome{State:"uncertain",Recovery:recovery},d};return Outcome{State:"uncertain",Recovery:recovery},diagnostic("commit","commit-failed")}
 publish("step","Verificando resultado",100,false)
 if e=p.session.Verify(commitCtx);e!=nil{_ = p.runner.journal.Record(p.review.ID,"uncertain");publish("error",recovery,100,true);return Outcome{State:"uncertain",Recovery:recovery},diagnostic("verify","verify-failed")}
 if e=p.runner.journal.Record(p.review.ID,"verified");e!=nil{publish("warning","Commit verificado, mas histórico incompleto.",100,true);return Outcome{State:"history-error",Verified:true},e}
 publish("success","Transação verificada",100,true);return Outcome{State:"verified",Verified:true},nil
}
