package transactions

import (
 "bufio"
 "context"
 "errors"
 "fmt"
 "io"
 "os/exec"
 "strings"
 "sync"
 "time"

 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)

// Private prototype transport. No production constructor, command dispatch,
// privilege escalation, or arbitrary executable path from user input.
// The laboratory uses an unprivileged, disposable-root worker.
type processWorker struct {start func() *exec.Cmd}
type processSession struct {
 mu sync.Mutex
 cmd *exec.Cmd
 input io.WriteCloser
 lines *bufio.Scanner
 prepared Prepared
 nonce string
 phase string
 done chan struct{}
 waitErr error
 closeErr error
}
func (w processWorker) Prepare(ctx context.Context,r Request)(Session,error){
 if w.start==nil||r.Schema!=Schema||len(r.Providers)!=0||!digest.MatchString(r.Snapshot){return nil,ErrUnavailable}
 target:="-"
 switch r.Mode{
 case packages.Remove:if len(r.Targets)!=1||!pkg.MatchString(r.Targets[0]){return nil,ErrReview};target=r.Targets[0]
 case packages.Install:if len(r.Targets)!=1||r.Targets[0]!="fixture/darfinos-fixture"{return nil,ErrUnavailable};target=r.Targets[0]
 case packages.Upgrade:if len(r.Targets)!=0{return nil,ErrReview}
 default:return nil,ErrUnavailable
 }
 if err:=ctx.Err();err!=nil{return nil,err}
 nonce,e:=id();if e!=nil{return nil,e}
 cmd:=w.start()
 if cmd==nil{return nil,ErrUnavailable}
 cmd.Stderr=io.Discard
 in,e:=cmd.StdinPipe();if e!=nil{return nil,e}
 out,e:=cmd.StdoutPipe();if e!=nil{in.Close();return nil,e}
 if e=cmd.Start();e!=nil{in.Close();out.Close();return nil,e}
 s:=&processSession{cmd:cmd,input:in,lines:bufio.NewScanner(out),nonce:nonce,phase:"preparing",done:make(chan struct{})}
 s.lines.Buffer(make([]byte,1024),4096)
 // Read one bounded response at a time. During preparation only, closing
 // stdin requests a graceful release; the lab worker has its own deadline.
 fail:=func(err error)(Session,error){if closeErr:=s.Close();closeErr!=nil{return s,errors.Join(err,closeErr)};return nil,err}
 if e=s.send("PREPARE",nonce,r.Snapshot,string(r.Mode),target);e!=nil{return fail(e)}
 type result struct{fields []string;err error}
 got:=make(chan result,1)
 go func(){f,e:=s.read();got<-result{f,e}}()
 select{
 case <-ctx.Done():
  _=in.Close()
  select{case <-got:case <-time.After(10*time.Second):return s,fmt.Errorf("worker não respondeu ao cancelamento: %w",ctx.Err())}
  return fail(ctx.Err())
 case v:=<-got:
  f:=v.fields
  if v.err!=nil{return fail(v.err)}
  if len(f)!=8||f[0]!="PREPARED"||f[1]!=nonce||f[2]!=r.Snapshot||f[3]!=string(r.Mode){return fail(ErrReview)}
  old,next:=f[6],f[7];if old=="-"{old=""};if next=="-"{next=""}
  if (old!=""&&!ver.MatchString(old))||(next!=""&&!ver.MatchString(next)){return fail(ErrReview)}
  if r.Mode==packages.Remove&&(f[4]!=target||f[5]!="local"||old==""||next!=""){return fail(ErrReview)}
  if r.Mode!=packages.Remove&&(f[4]!="darfinos-fixture"||f[5]!="fixture"||next==""||(r.Mode==packages.Upgrade&&old=="")||(r.Mode==packages.Install&&old!="")){return fail(ErrReview)}
  s.prepared=Prepared{Schema:Schema,Mode:r.Mode,Snapshot:r.Snapshot,Complete:true,Changes:[]Change{{Name:f[4],Repository:f[5],Before:old,After:next}}}
  s.phase="prepared"
  return s,nil
 }
}
func(s *processSession) send(fields ...string)error{
 _,e:=io.WriteString(s.input,strings.Join(append([]string{"DF2"},fields...),"\t")+"\n");return e
}
func(s *processSession) read()([]string,error){
 if !s.lines.Scan(){if e:=s.lines.Err();e!=nil{return nil,e};return nil,io.ErrUnexpectedEOF}
 f:=strings.Split(s.lines.Text(),"\t")
 if len(f)<2||f[0]!="DF2"{return nil,ErrReview}
 return f[1:],nil
}
func(s *processSession) Prepared()Prepared{return clone(s.prepared)}
func(s *processSession) Commit(ctx context.Context,emit func(Event))error{
 s.mu.Lock();defer s.mu.Unlock()
 if s.phase!="prepared"{return ErrReview}
 if e:=ctx.Err();e!=nil{return e}
 s.phase="committing"
 if e:=s.send("COMMIT",s.nonce);e!=nil{return e}
 f,e:=s.read();if e!=nil{return e}
 if len(f)!=2||f[0]!="COMMITTED"||f[1]!=s.nonce{return ErrReview}
 s.phase="committed"
 if emit!=nil{emit(Event{Schema:Schema,Kind:"progress",Progress:100})}
 return nil
}
func(s *processSession) Verify(context.Context)error{
 s.mu.Lock();defer s.mu.Unlock()
 if s.phase!="committed"{return ErrReview}
 if e:=s.send("VERIFY",s.nonce);e!=nil{return e}
 f,e:=s.read();if e!=nil{return e}
 if len(f)!=2||f[0]!="VERIFIED"||f[1]!=s.nonce{return ErrReview}
 s.phase="verified";return nil
}
func(s *processSession) Close()error{
 s.mu.Lock();defer s.mu.Unlock()
 if s.phase=="closed"{select{case <-s.done:return s.waitErr;default:return s.closeErr}}
 s.phase="closed"
 _=s.input.Close() // EOF releases prepared session; never kills worker.
 go func(){s.waitErr=s.cmd.Wait();close(s.done)}()
 select{case <-s.done:return s.waitErr;case <-time.After(10*time.Second):s.closeErr=fmt.Errorf("worker não encerrou; sessão incerta");return s.closeErr}
}
