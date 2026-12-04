package transactions
import(
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "os/exec"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)
const ProbePath="/usr/lib/darfinos/privilege-probe"
// ProbeAuthorization is intentionally not connected to the normal application.
// The fixed, root-owned executable only inspects policy. No fallback to sudo,
// shell, text agent or arbitrary executable. A native agent owns all passwords.
func ProbeAuthorization(ctx context.Context)(packages.ConfigReport,error){
 if os.Geteuid()==0||!trusted(AgentPath)||!trusted(ProbePath){return packages.ConfigReport{},ErrUnavailable}
 ctx,cancel:=context.WithTimeout(ctx,2*time.Minute);defer cancel()
 cmd:=exec.CommandContext(ctx,AgentPath,"--disable-internal-agent",ProbePath,"--inspect")
 cmd.Dir="/";cmd.Stdin=nil
 // Discard external diagnostics; never capture passwords or config paths.
 cmd.Stderr=nil
 out:=&probeOutput{}
 cmd.Stdout=out
 if e:=cmd.Run();e!=nil{
  if ctx.Err()!=nil{return packages.ConfigReport{},ctx.Err()}
  var exit *exec.ExitError
  if errors.As(e,&exit)&&(exit.ExitCode()==126||exit.ExitCode()==127){return packages.ConfigReport{},ErrPermission}
  return packages.ConfigReport{},fmt.Errorf("diagnóstico autorizado falhou")
 }
 return parseProbe(out.data,out.overflow)
}
type probeOutput struct{data []byte;overflow bool}
func(b *probeOutput)Write(p []byte)(int,error){n:=len(p);left:=256*1024-len(b.data);if n>left{b.overflow=true};if left>0{b.data=append(b.data,p[:min(n,left)]...)};return n,nil}
func parseProbe(b []byte,overflow bool)(packages.ConfigReport,error){
 var r packages.ConfigReport
 if overflow||json.Unmarshal(b,&r)!=nil||r.Schema!=packages.Schema||r.ExecutionEnabled||!digest.MatchString(r.Snapshot)||!digest.MatchString(r.ConfigDigest){return packages.ConfigReport{},ErrReview}
 return r,nil
}
