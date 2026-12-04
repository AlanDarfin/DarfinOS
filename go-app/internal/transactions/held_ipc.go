package transactions

import(
 "bufio"
 "context"
 "encoding/json"
 "errors"
 "io"
 "os/exec"
 "time"
)
// DF4 retains the native lock. It is only wired to the tagged laboratory.
const HeldProtocol="DF4"
type HeldReply struct {Protocol,Nonce,Snapshot,Kind,Digest string; Requirements []ProviderRequirement; Plan *Prepared; Diagnostic *Diagnostic `json:",omitempty"`}
type HeldDecision struct {Protocol,Nonce,Digest,Kind string}
func HeldDigest(p Prepared)string{return seal(Review{Prepared:p})}
func DecodeHeldRequest(data []byte)(ResolverRequest,error){
 var f ResolverRequest
 if e:=decodeResolver(data,&f);e!=nil||f.Protocol!=HeldProtocol{return f,ErrReview}
 f.Protocol=ResolverProtocol;b,e:=json.Marshal(f);if e!=nil{return f,e};f,e=DecodeResolverRequest(b);f.Protocol=HeldProtocol;return f,e
}
func DecodeHeldDecision(data []byte)(HeldDecision,error){
 var f HeldDecision
 if e:=decodeResolver(data,&f);e!=nil||f.Protocol!=HeldProtocol||!regexpNonce(f.Nonce)||!digest.MatchString(f.Digest)||f.Kind!="commit"{return f,ErrReview}
 return f,nil
}
type heldWorker struct{start func()*exec.Cmd}
type heldSession struct{*processSession; digest string}
func (s *heldSession) reply()(HeldReply,error){
 var f HeldReply
 if !s.lines.Scan(){if e:=s.lines.Err();e!=nil{return f,e};return f,io.ErrUnexpectedEOF}
 if e:=decodeResolver(s.lines.Bytes(),&f);e!=nil||f.Protocol!=HeldProtocol||f.Nonce!=s.nonce{return f,ErrReview}
 return f,nil
}
func(w heldWorker)Prepare(ctx context.Context,r Request)(Session,error){
 if w.start==nil{return nil,diagnostic("startup","start-failed")}
 nonce,e:=id();if e!=nil{return nil,e}
 f:=ResolverRequest{Protocol:HeldProtocol,Nonce:nonce,Request:clone(r)}
 raw,e:=json.Marshal(f);if e!=nil{return nil,e};if _,e=DecodeHeldRequest(raw);e!=nil{return nil,diagnostic("prepare","invalid-message")}
 if e=ctx.Err();e!=nil{return nil,prepareContext(e)}
 cmd:=w.start();if cmd==nil{return nil,diagnostic("startup","start-failed")};cmd.Stderr=io.Discard
 in,e:=cmd.StdinPipe();if e!=nil{return nil,diagnostic("startup","start-failed")}
 out,e:=cmd.StdoutPipe();if e!=nil{in.Close();return nil,diagnostic("startup","start-failed")}
 if e=cmd.Start();e!=nil{in.Close();out.Close();return nil,diagnostic("startup","start-failed")}
 s:=&heldSession{processSession:&processSession{cmd:cmd,input:in,lines:bufio.NewScanner(out),nonce:nonce,phase:"preparing",done:make(chan struct{})}}
 s.lines.Buffer(make([]byte,4096),ResolverLimit)
 fail:=func(err error)(Session,error){if closeErr:=s.Close();closeErr!=nil{return s,errors.Join(err,closeErr)};if d:=startupExit(s.waitErr);d!=nil{return nil,d};return nil,err}
 if _,e=in.Write(append(raw,'\n'));e!=nil{return fail(diagnostic("prepare","prepare-eof"))}
 type response struct{f HeldReply;e error}
 got:=make(chan response,1);go func(){f,e:=s.reply();got<-response{f,e}}()
 select{
 case <-ctx.Done():
  _=in.Close()
  select{case <-got:return fail(prepareContext(ctx.Err()));case <-time.After(10*time.Second):return s,prepareContext(ctx.Err())}
 case v:=<-got:
  if v.e!=nil{if errors.Is(v.e,ErrReview){return fail(diagnostic("prepare","invalid-message"))};return fail(diagnostic("prepare","prepare-eof"))}
  f:=v.f
  if f.Snapshot!=r.Snapshot{return fail(diagnostic("prepare","invalid-message"))}
  if f.Kind=="error"{if !validDiagnostic(f.Diagnostic)||f.Plan!=nil||len(f.Requirements)!=0||f.Digest!=""{return fail(diagnostic("prepare","invalid-message"))};return fail(f.Diagnostic)}
  if f.Diagnostic!=nil{return fail(diagnostic("prepare","invalid-message"))}
  switch f.Kind{
  case "providers":
   if f.Plan!=nil||f.Digest!=""||len(f.Requirements)==0{return fail(diagnostic("prepare","invalid-message"))}
   if e=s.Close();e!=nil{return s,e}
   return nil,&ProviderRequired{Snapshot:f.Snapshot,Requirements:f.Requirements}
  case "prepared":
   if f.Plan==nil||len(f.Requirements)!=0||validate(r,*f.Plan)!=nil||f.Digest!=HeldDigest(*f.Plan){return fail(diagnostic("prepare","invalid-message"))}
   s.prepared=clone(*f.Plan);s.digest=f.Digest;s.phase="prepared";return s,nil
  default:return fail(diagnostic("prepare","invalid-message"))
  }
 }
}
func(s *heldSession)Commit(ctx context.Context,emit func(Event))error{
 s.mu.Lock();defer s.mu.Unlock()
 if s.phase!="prepared"{return diagnostic("review","review-expired")};if e:=ctx.Err();e!=nil{return prepareContext(e)}
 s.phase="committing"
 if e:=json.NewEncoder(s.input).Encode(HeldDecision{Protocol:HeldProtocol,Nonce:s.nonce,Digest:s.digest,Kind:"commit"});e!=nil{return diagnostic("commit","commit-unconfirmed")}
 f,e:=s.reply();if e!=nil{return diagnostic("commit","commit-unconfirmed")}
 if f.Kind=="error"&&f.Snapshot==s.prepared.Snapshot&&f.Digest==s.digest&&f.Plan==nil&&len(f.Requirements)==0&&validDiagnostic(f.Diagnostic){return f.Diagnostic}
 if f.Kind!="verified"||f.Digest!=s.digest||f.Snapshot!=s.prepared.Snapshot||f.Plan!=nil||len(f.Requirements)!=0||f.Diagnostic!=nil{return diagnostic("commit","commit-unconfirmed")}
 s.phase="verified";if emit!=nil{emit(Event{Schema:Schema,Kind:"progress",Progress:100})};return nil
}
func(s *heldSession)Verify(context.Context)error{
 s.mu.Lock();defer s.mu.Unlock()
 if s.phase!="verified"{return diagnostic("verify","verify-failed")};return nil
}

// Never kill a worker or delete its lock. Startup rejections cannot hold a lock.
func(s *heldSession)Close()error{e:=s.processSession.Close();if e==nil||startupExit(e)!=nil{return nil};return diagnostic("release","release-failed")}
