package transactions

import (
 "bufio"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "os/exec"
 "sort"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)
const ReviewPolicyPath="/usr/share/polkit-1/actions/org.darfinos.transaction-review.policy"
const ReviewProtocol="DF-PROD-REVIEW-1"
const reviewTTL=60*time.Second
// Read-only session. No commit verb, reusable grant or native lock.
type SystemReviewRequest struct{Protocol,Nonce,Kind string;Request Request;PlanDigest string}
type SystemReviewFrame struct{
 Protocol,Nonce,Kind string
 CallerUID uint32
 Snapshot,ConfigDigest,PlanDigest,Binding string
 Expires time.Time
 ExecutionEnabled bool
 Diagnostic *Diagnostic
}
type SystemReviewDecision struct{Protocol,Nonce,Kind,Binding string}
type ReviewSource interface{
 Config(context.Context)(packages.ConfigReport,error)
 Preview(context.Context,packages.Mode,[]string)(packages.Plan,error)
}
func sealValue(v any)string{b,_:=json.Marshal(v);h:=sha256.Sum256(b);return hex.EncodeToString(h[:])}
func systemPlanDigest(p packages.Plan)string{
 changes:=append([]packages.Change(nil),p.Changes...)
 sort.Slice(changes,func(i,j int)bool{if changes[i].Name==changes[j].Name{return changes[i].Repository<changes[j].Repository};return changes[i].Name<changes[j].Name})
 targets:=append([]string(nil),p.Targets...);sort.Strings(targets)
 return sealValue(struct{Schema int;Mode packages.Mode;Distribution,Snapshot string;Targets []string;Changes []packages.Change}{p.Schema,p.Mode,p.Distribution,p.Snapshot,targets,changes})
}
func newSystemRequest(p packages.Plan)(SystemReviewRequest,error){
 r,e:=request(p);if e!=nil||p.Executable{return SystemReviewRequest{},ErrReview}
 nonce,e:=id();if e!=nil{return SystemReviewRequest{},e}
 return SystemReviewRequest{ReviewProtocol,nonce,"review",r,systemPlanDigest(p)},nil
}
func validateSystemRequest(f SystemReviewRequest)error{
 r:=f.Request
 checked,e:=request(packages.Plan{Schema:r.Schema,Mode:r.Mode,Targets:r.Targets,Snapshot:r.Snapshot})
 if e!=nil||f.Protocol!=ReviewProtocol||f.Kind!="review"||!regexpNonce(f.Nonce)||!digest.MatchString(f.PlanDigest)||len(r.Providers)!=0{return ErrReview}
 for i,t:=range checked.Targets{if t!=r.Targets[i]{return ErrReview}}
 return nil
}
func reviewBinding(f SystemReviewFrame)string{f.Binding="";f.Kind="review";return sealValue(f)}
func validateSystemFrame(f SystemReviewFrame,r SystemReviewRequest,uid uint32)error{
 if f.Protocol!=ReviewProtocol||f.Nonce!=r.Nonce||f.CallerUID!=uid||uid==0||f.ExecutionEnabled{return ErrReview}
 if f.Kind=="error"{if !validDiagnostic(f.Diagnostic){return ErrReview};return f.Diagnostic}
 if f.Diagnostic!=nil||f.Snapshot!=r.Request.Snapshot||f.PlanDigest!=r.PlanDigest||!digest.MatchString(f.ConfigDigest)||!digest.MatchString(f.Binding)||f.Binding!=reviewBinding(f){return ErrReview}
 return nil
}
func inspectSystemReview(ctx context.Context,src ReviewSource,r SystemReviewRequest)(string,error){
 c,e:=src.Config(ctx);if e!=nil{return "",diagnostic("prepare","prepare-failed")}
 if c.Schema!=packages.Schema||c.ExecutionEnabled||c.Snapshot!=r.Request.Snapshot||!digest.MatchString(c.ConfigDigest){return "",diagnostic("review","review-changed")}
 p,e:=src.Preview(ctx,r.Request.Mode,r.Request.Targets);if e!=nil{return "",diagnostic("prepare","prepare-failed")}
 if p.Executable||p.Snapshot!=c.Snapshot||systemPlanDigest(p)!=r.PlanDigest{return "",diagnostic("review","review-changed")}
 return c.ConfigDigest,nil
}
type frameRead struct{raw []byte;err error}
func readReviewLine(ctx context.Context,s *bufio.Scanner)([]byte,error){
 ch:=make(chan frameRead,1)
 go func(){if s.Scan(){ch<-frameRead{raw:append([]byte(nil),s.Bytes()...)};return};e:=s.Err();if e==nil{e=io.EOF};ch<-frameRead{err:e}}()
 select{case v:=<-ch:return v.raw,v.err;case <-ctx.Done():return nil,ctx.Err()}
}
// ServeSystemReview runs only fixed read-only inspection calls. No package
// mutation, lock deletion, or execution of caller-provided paths/commands.
func ServeSystemReview(ctx context.Context,uid uint32,src ReviewSource,in io.Reader,out io.Writer)error{
 if uid==0||src==nil{return ErrReview}
 scanner:=bufio.NewScanner(in);scanner.Buffer(make([]byte,4096),ResolverLimit)
 enc:=json.NewEncoder(out)
 first,cancel:=context.WithTimeout(ctx,15*time.Second)
 raw,e:=readReviewLine(first,scanner);cancel();if e!=nil{return e}
 var r SystemReviewRequest
 if decodeResolver(raw,&r)!=nil||validateSystemRequest(r)!=nil{return ErrReview}
 fail:=func(e error)error{var d *Diagnostic;if !errors.As(e,&d)||!validDiagnostic(d){d=diagnostic("prepare","prepare-failed")};return enc.Encode(SystemReviewFrame{Protocol:ReviewProtocol,Nonce:r.Nonce,Kind:"error",CallerUID:uid,Diagnostic:d})}
 cfg,e:=inspectSystemReview(ctx,src,r);if e!=nil{return fail(e)}
 f:=SystemReviewFrame{Protocol:ReviewProtocol,Nonce:r.Nonce,Kind:"review",CallerUID:uid,Snapshot:r.Request.Snapshot,ConfigDigest:cfg,PlanDigest:r.PlanDigest,Expires:time.Now().UTC().Add(reviewTTL)}
 f.Binding=reviewBinding(f)
 if e=enc.Encode(f);e!=nil{return e}
 deadline,stop:=context.WithDeadline(ctx,f.Expires);defer stop()
 raw,e=readReviewLine(deadline,scanner)
 if errors.Is(e,io.EOF){return nil}
 if errors.Is(e,context.DeadlineExceeded){return fail(diagnostic("review","review-expired"))}
 if e!=nil{return e}
 var decision SystemReviewDecision
 if decodeResolver(raw,&decision)!=nil||decision.Protocol!=ReviewProtocol||decision.Nonce!=r.Nonce||decision.Binding!=f.Binding||decision.Kind!="confirm-review"{return fail(diagnostic("review","invalid-message"))}
 if time.Now().After(f.Expires){return fail(diagnostic("review","review-expired"))}
 cfg,e=inspectSystemReview(deadline,src,r);if e!=nil{return fail(e)}
 if cfg!=f.ConfigDigest{return fail(diagnostic("review","review-changed"))}
 if deadline.Err()!=nil{return fail(diagnostic("review","review-expired"))}
 f.Kind="verified-preview";return enc.Encode(f)
}
// Explicitly verify an already reviewed local plan. Cancellation can terminate
// this process ONLY because it has no mutation path. Never reuse for commit.
func AuthorizeSystemReview(ctx context.Context,p packages.Plan)(SystemReviewFrame,error){
 uid:=uint32(os.Geteuid())
 if uid==0||!trusted(AgentPath)||!trusted(WorkerPath)||!trustedFile(ReviewPolicyPath,false){return SystemReviewFrame{},ErrUnavailable}
 r,e:=newSystemRequest(p);if e!=nil{return SystemReviewFrame{},e}
 ctx,cancel:=context.WithTimeout(ctx,3*time.Minute);defer cancel()
 cmd:=exec.CommandContext(ctx,AgentPath,"--disable-internal-agent",WorkerPath,"--review-transaction")
 cmd.Dir="/";cmd.Stderr=nil
 in,e:=cmd.StdinPipe();if e!=nil{return SystemReviewFrame{},diagnostic("startup","start-failed")}
 out,e:=cmd.StdoutPipe();if e!=nil{in.Close();return SystemReviewFrame{},diagnostic("startup","start-failed")}
 if e=cmd.Start();e!=nil{in.Close();out.Close();return SystemReviewFrame{},diagnostic("startup","start-failed")}
 waited:=false
 wait:=func()error{if waited{return nil};waited=true;_ = in.Close();return cmd.Wait()}
 defer func(){_ = in.Close();cancel();_ = wait()}()
 enc:=json.NewEncoder(in)
 if e=enc.Encode(r);e!=nil{return SystemReviewFrame{},diagnostic("prepare","prepare-eof")}
 scanner:=bufio.NewScanner(out);scanner.Buffer(make([]byte,4096),ResolverLimit)
 read:=func()(SystemReviewFrame,error){
  var f SystemReviewFrame
  raw,e:=readReviewLine(ctx,scanner)
  if e!=nil{
   if ctx.Err()!=nil{return f,prepareContext(ctx.Err())}
   if errors.Is(e,io.EOF){w:=wait();var x *exec.ExitError;if errors.As(w,&x)&&(x.ExitCode()==126||x.ExitCode()==127){return f,ErrPermission}}
   return f,diagnostic("prepare","prepare-eof")
  }
  if decodeResolver(raw,&f)!=nil{return f,ErrReview}
  return f,validateSystemFrame(f,r,uid)
 }
 first,e:=read();if e!=nil{return SystemReviewFrame{},e}
 if first.Kind!="review"||!first.Expires.After(time.Now())||first.Expires.After(time.Now().Add(reviewTTL+time.Second)){return SystemReviewFrame{},ErrReview}
 if e=enc.Encode(SystemReviewDecision{ReviewProtocol,r.Nonce,"confirm-review",first.Binding});e!=nil{return SystemReviewFrame{},diagnostic("prepare","prepare-eof")}
 final,e:=read();if e!=nil{return SystemReviewFrame{},e}
 if final.Kind!="verified-preview"||final.Binding!=first.Binding||time.Now().After(first.Expires){return SystemReviewFrame{},ErrReview}
 if e=wait();e!=nil{return SystemReviewFrame{},diagnostic("release","release-failed")}
 return final,nil
}
