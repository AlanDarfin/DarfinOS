// The system worker is deliberately separate from all alpm_lab binaries.
// This first slice has no package mutation capability, even when authorized.
package main

import (
 "encoding/json"
 "os"
 "strconv"

 "github.com/AlanDarfin/DarfinOS/go-app/internal/transactions"
)
func run()int{
 uid,e:=strconv.ParseUint(os.Getenv("PKEXEC_UID"),10,32)
 if os.Geteuid()!=0||e!=nil||uid==0||len(os.Args)!=2||os.Args[1]!="--capabilities"{return 2}
 os.Clearenv()
 if os.Setenv("PATH","/usr/bin:/bin")!=nil||os.Setenv("LC_ALL","C")!=nil||os.Chdir("/")!=nil{return 3}
 if e:=json.NewEncoder(os.Stdout).Encode(transactions.Capabilities{Schema:transactions.Schema,Protocol:transactions.WorkerProtocol,CallerUID:uint32(uid),ExecutionEnabled:false});e!=nil{return 4}
 return 0
}
func main(){os.Exit(run())}
