//go:build linux && cgo && alpm_lab

// This executable is a test-only read-only resolver, not a privileged worker.
package main
import (
 "encoding/json"
 "io"
 "os"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/transactions"
)
func run()int{
 if os.Geteuid()==0||len(os.Args)!=2{return 2}
 raw,e:=io.ReadAll(io.LimitReader(os.Stdin,transactions.ResolverLimit+1));if e!=nil{return 2}
 f,e:=transactions.DecodeResolverRequest(raw);if e!=nil{return 2}
 r:=f.Request
 result,e:=packages.ResolveConfiguredLab(os.Args[1],r.Snapshot,r.Providers);if e!=nil||result.Snapshot!=r.Snapshot{return 3}
 reply:=transactions.ResolverReply{Protocol:transactions.ResolverProtocol,Nonce:f.Nonce,Snapshot:result.Snapshot,Requirements:result.Requirements}
 if len(result.Requirements)==0{
  p:=transactions.Prepared{Schema:transactions.Schema,Mode:r.Mode,Snapshot:r.Snapshot,Complete:true,Providers:r.Providers,Notices:[]string{"Laboratório: lock liberado; nenhuma autorização de commit."}}
  for _,a:=range result.Add{p.Changes=append(p.Changes,transactions.Change{Name:a.Name,Repository:a.Repository,Before:result.Before[a.Name],After:a.Version})}
  for _,a:=range result.Remove{p.Changes=append(p.Changes,transactions.Change{Name:a.Name,Repository:a.Repository,Before:a.Version})}
  reply.Preview=&p
 }
 if e=json.NewEncoder(os.Stdout).Encode(reply);e!=nil{return 4};return 0
}
func main(){os.Exit(run())}
