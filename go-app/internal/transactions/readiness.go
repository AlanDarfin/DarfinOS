package transactions
import(
 "os"
 "path/filepath"
 "syscall"
)
const WorkerPath="/usr/lib/darfinos/transaction-worker"
const AgentPath="/usr/bin/pkexec"
type Readiness struct {Schema int; AgentPresent,WorkerTrusted,ProbeTrusted,PolicyTrusted,ReviewPolicyTrusted,Enabled bool; Reason string}
// Preflight is inspection only. Never authenticate or launch an executable.
func Inspect()Readiness{
 r:=Readiness{Schema:Schema,AgentPresent:trusted(AgentPath),WorkerTrusted:trusted(WorkerPath),ProbeTrusted:trusted(ProbePath),PolicyTrusted:trustedFile(WorkerPolicyPath,false),ReviewPolicyTrusted:trustedFile(ReviewPolicyPath,false),Enabled:false,Reason:"Executor de produção não homologado; autenticação e commit desabilitados."}
 return r
}
func trusted(path string)bool{return trustedFile(path,true)}
func trustedFile(path string,executable bool)bool{
 if !filepath.IsAbs(path){return false}
 for p:=path;;p=filepath.Dir(p){
  st,e:=os.Lstat(p);if e!=nil||st.Mode()&os.ModeSymlink!=0||st.Mode().Perm()&0022!=0{return false}
  raw,ok:=st.Sys().(*syscall.Stat_t);if !ok||raw.Uid!=0{return false}
  if p==path{if !st.Mode().IsRegular()||(executable&&st.Mode().Perm()&0111==0){return false}}else if !st.IsDir(){return false}
  if p=="/"{return true}
 }
}
