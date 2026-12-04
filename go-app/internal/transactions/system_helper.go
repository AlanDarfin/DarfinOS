package transactions

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "os/exec"
 "time"
)

const WorkerPolicyPath = "/usr/share/polkit-1/actions/org.darfinos.worker-capabilities.policy"
const WorkerProtocol = "DF-PROD-1"

// Capabilities is deliberately not a transaction protocol. It cannot authorize
// a subsequent operation and has no request data, paths or package arguments.
type Capabilities struct {
 Schema int
 Protocol string
 CallerUID uint32
 ExecutionEnabled bool
}
func DecodeCapabilities(raw []byte, overflow bool, uid uint32)(Capabilities,error){
 var c Capabilities
 if overflow||len(raw)==0||len(raw)>4096{return c,ErrReview}
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if err:=d.Decode(&c);err!=nil{return Capabilities{},ErrReview}
 var trailing any
 if d.Decode(&trailing)!=io.EOF||c.Schema!=Schema||c.Protocol!=WorkerProtocol||c.CallerUID!=uid||uid==0||c.ExecutionEnabled{return Capabilities{},ErrReview}
 return c,nil
}

// AuthorizeCapabilities launches a fixed system-installed executable via the
// external Polkit agent. No password is read or passed by DarfinOS. The only
// supported operation is inspection; even an authorized result cannot enable
// transaction execution. This is never invoked automatically by Inspect.
func AuthorizeCapabilities(ctx context.Context)(Capabilities,error){
 uid:=uint32(os.Geteuid())
 if uid==0||!trusted(AgentPath)||!trusted(WorkerPath)||!trustedFile(WorkerPolicyPath,false){return Capabilities{},ErrUnavailable}
 ctx,cancel:=context.WithTimeout(ctx,2*time.Minute);defer cancel()
 cmd:=exec.CommandContext(ctx,AgentPath,"--disable-internal-agent",WorkerPath,"--capabilities")
 cmd.Dir="/";cmd.Stdin=nil;cmd.Stderr=nil
 out:=&probeOutput{};cmd.Stdout=out
 if e:=cmd.Run();e!=nil{
  if ctx.Err()!=nil{return Capabilities{},ctx.Err()}
  var exit *exec.ExitError
  if errors.As(e,&exit)&&(exit.ExitCode()==126||exit.ExitCode()==127){return Capabilities{},ErrPermission}
  return Capabilities{},diagnostic("startup","start-failed")
 }
 return DecodeCapabilities(out.data,out.overflow,uid)
}
