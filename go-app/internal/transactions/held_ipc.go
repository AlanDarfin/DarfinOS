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
type HeldReply struct {Protocol,Nonce,Snapshot,Kind,Digest string; Requirements []ProviderRequirement; Plan *Prepared}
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
 if w.start==nil{return nil,ErrUnavailable}
 nonce,e:=id();if e!=nil{return nil,e}
 f:=ResolverRequest{Protocol:HeldProtocol,Nonce:nonce,Request:clone(r)}
 raw,e:=json.Marshal(f);if e!=nil{return nil,e};if _,e=DecodeHeldRequest(raw);e!=nil{return nil,e}
 if e=ctx.Err();e!=nil{return nil,e}
 cmd:=w.start();if cmd==nil{return nil,ErrUnavailable};cmd.Stderr=io.Discard
 in,e:=cmd.StdinPipe();if e!=nil{return nil,e}
 out,e:=cmd.StdoutPipe();if e!=nil{in.Close();return nil,e}
 if e=cmd.Start();e!=nil{in.Close();out.Close();return nil,e}
 s:=&heldSession{processSession:&processSession{cmd:cmd,input:in,lines:bufio.NewScanner(out),nonce:nonce,phase:"preparing",done:make(chan struct{})}}
 s.lines.Buffer(make([]byte,4096),ResolverLimit)
 fail:=func(err error)(Session,error){if closeErr:=s.Close();closeErr!=nil{return s,errors.Join(err,closeErr)};return nil,err}
 if _,e=in.Write(append(raw,'\n'));e!=nil{return fail(e)}
 type response struct{f HeldReply;e error}
 got:=make(chan response,1);go func(){f,e:=s.reply();got<-response{f,e}}()
 select{
 case <-ctx.Done():
  _=in.Close()
  select{case <-got:return fail(ctx.Err());case <-time.After(10*time.Second):return s,ctx.Err()}
 case v:=<-got:
  if v.e!=nil{return fail(v.e)}
  f:=v.f
  if f.Snapshot!=r.Snapshot{return fail(ErrReview)}
  switch f.Kind{
  case "providers":
   if f.Plan!=nil||f.Digest!=""||len(f.Requirements)==0{return fail(ErrReview)}
   if e=s.Close();e!=nil{return s,e}
   return nil,&ProviderRequired{Snapshot:f.Snapshot,Requirements:f.Requirements}
  case "prepared":
   if f.Plan==nil||len(f.Requirements)!=0||validate(r,*f.Plan)!=nil||f.Digest!=HeldDigest(*f.Plan){return fail(ErrReview)}
   s.prepared=clone(*f.Plan);s.digest=f.Digest;s.phase="prepared";return s,nil
  default:return fail(ErrReview)
  }
 }
}
func(s *heldSession)Commit(ctx context.Context,emit func(Event))error{
 s.mu.Lock();defer s.mu.Unlock()
 if s.phase!="prepared"{return ErrReview};if e:=ctx.Err();e!=nil{return e}
 s.phase="committing"
 if e:=json.NewEncoder(s.input).Encode(HeldDecision{Protocol:HeldProtocol,Nonce:s.nonce,Digest:s.digest,Kind:"commit"});e!=nil{return e}
 f,e:=s.reply();if e!=nil{return e}
 if f.Kind!="verified"||f.Digest!=s.digest||f.Snapshot!=s.prepared.Snapshot||f.Plan!=nil||len(f.Requirements)!=0{return ErrReview}
 s.phase="verified";if emit!=nil{emit(Event{Schema:Schema,Kind:"progress",Progress:100})};return nil
}
func(s *heldSession)Verify(context.Context)error{
 s.mu.Lock();defer s.mu.Unlock()
 if s.phase!="verified"{return ErrReview};return nil
}
