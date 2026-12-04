package transactions

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "os/exec"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)

// DF3 is strictly preparation-only. No commit message exists in this
// protocol. It deliberately does not replace the DF2 commit laboratory.
const ResolverProtocol = "DF3"
const ResolverLimit = 1024*1024
type ResolverRequest struct {Protocol, Nonce string; Request Request}
type ResolverReply struct {Protocol, Nonce, Snapshot string; Requirements []ProviderRequirement; Preview *Prepared}
type ResolvedPreview struct {Plan Prepared}
func (*ResolvedPreview) Error()string{return "Prévia resolvida; nenhuma sessão de commit está ativa."}

type resolverBuffer struct{buf bytes.Buffer;overflow bool}
func(b *resolverBuffer)Write(p []byte)(int,error){
 n:=len(p);left:=ResolverLimit-b.buf.Len()
 if n>left{b.overflow=true};if left>0{_,_=b.buf.Write(p[:min(n,left)])};return n,nil
}
func decodeResolver(data []byte,dest any)error{
 if len(data)==0||len(data)>ResolverLimit{return ErrReview}
 d:=json.NewDecoder(bytes.NewReader(data));d.DisallowUnknownFields()
 if e:=d.Decode(dest);e!=nil{return ErrReview}
 var trailing any;if e:=d.Decode(&trailing);e!=io.EOF{return ErrReview}
 return nil
}
func DecodeResolverRequest(data []byte)(ResolverRequest,error){
 var f ResolverRequest
 if e:=decodeResolver(data,&f);e!=nil{return f,e}
 r:=f.Request
 if f.Protocol!=ResolverProtocol||!regexpNonce(f.Nonce)||r.Schema!=Schema||!digest.MatchString(r.Snapshot)||r.Mode!=packages.Install||len(r.Targets)!=1||r.Targets[0]!="fixture/darfinos-app-fixture"||len(r.Providers)>64{return f,ErrReview}
 seen:=map[string]bool{}
 for _,s:=range r.Providers{if !depPattern.MatchString(s.Dependency)||seen[s.Dependency]||!pkg.MatchString(s.Repository)||!pkg.MatchString(s.Name)||!ver.MatchString(s.Version){return f,ErrReview};seen[s.Dependency]=true}
 return f,nil
}
func regexpNonce(s string)bool{if len(s)!=32{return false};for _,c:=range s{if !((c>='0'&&c<='9')||(c>='a'&&c<='f')){return false}};return true}

type resolverProcess struct{start func(context.Context)*exec.Cmd}
func(w resolverProcess)Prepare(ctx context.Context,r Request)(Session,error){
 if w.start==nil{return nil,ErrUnavailable}
 nonce,e:=id();if e!=nil{return nil,e}
 frame:=ResolverRequest{ResolverProtocol,nonce,clone(r)}
 data,e:=json.Marshal(frame);if e!=nil{return nil,e}
 if _,e=DecodeResolverRequest(data);e!=nil{return nil,e}
 ctx,cancel:=context.WithTimeout(ctx,40*time.Second);defer cancel()
 cmd:=w.start(ctx);if cmd==nil{return nil,ErrUnavailable}
 cmd.Stdin=bytes.NewReader(data);cmd.Stderr=io.Discard
 out:=&resolverBuffer{};cmd.Stdout=out
 if e=cmd.Run();e!=nil{if ctx.Err()!=nil{return nil,ctx.Err()};return nil,errors.New("resolvedor de laboratório não concluiu a preparação")}
 if ctx.Err()!=nil{return nil,ctx.Err()}
 if out.overflow{return nil,ErrReview}
 var reply ResolverReply
 if e=decodeResolver(out.buf.Bytes(),&reply);e!=nil{return nil,e}
 if reply.Protocol!=ResolverProtocol||reply.Nonce!=nonce||reply.Snapshot!=r.Snapshot{return nil,ErrReview}
 if len(reply.Requirements)>0{
  if reply.Preview!=nil{return nil,ErrReview}
  return nil,&ProviderRequired{Snapshot:reply.Snapshot,Requirements:reply.Requirements}
 }
 if reply.Preview==nil||validate(r,*reply.Preview)!=nil{return nil,ErrReview}
 return nil,&ResolvedPreview{Plan:*reply.Preview}
}
