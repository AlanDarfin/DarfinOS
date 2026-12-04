//go:build linux && cgo && alpm_lab
package main
import(
 "bufio"
 "encoding/json"
 "os"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/transactions"
)
type readResult struct{data []byte;ok bool;err error}
func readLine(scanner *bufio.Scanner,timeout time.Duration)readResult{
 ch:=make(chan readResult,1)
 go func(){ok:=scanner.Scan();ch<-readResult{append([]byte(nil),scanner.Bytes()...),ok,scanner.Err()}}()
 select{case r:=<-ch:return r;case <-time.After(timeout):return readResult{err:os.ErrDeadlineExceeded}}
}
func run()int{
 if os.Geteuid()==0||len(os.Args)!=2{return 2}
 scanner:=bufio.NewScanner(os.Stdin);scanner.Buffer(make([]byte,4096),transactions.ResolverLimit)
 first:=readLine(scanner,45*time.Second);if !first.ok{return 2}
 f,e:=transactions.DecodeHeldRequest(first.data);if e!=nil{return 2}
 r:=f.Request
 enc:=json.NewEncoder(os.Stdout)
 digest:="";committed:=false
 result,e:=packages.HoldConfiguredLab(os.Args[1],r.Snapshot,r.Providers,func(result packages.LabChoiceResult,commit func()error)error{
  p:=transactions.Prepared{Schema:transactions.Schema,Mode:r.Mode,Snapshot:r.Snapshot,Complete:true,Providers:r.Providers,Notices:[]string{"Laboratório privado: assinaturas obrigatórias; lock ativo."}}
  for _,a:=range result.Add{p.Changes=append(p.Changes,transactions.Change{Name:a.Name,Repository:a.Repository,Before:result.Before[a.Name],After:a.Version})}
  for _,a:=range result.Remove{p.Changes=append(p.Changes,transactions.Change{Name:a.Name,Repository:a.Repository,Before:a.Version})}
  digest=transactions.HeldDigest(p)
  if e:=enc.Encode(transactions.HeldReply{Protocol:transactions.HeldProtocol,Nonce:f.Nonce,Snapshot:r.Snapshot,Kind:"prepared",Digest:digest,Plan:&p});e!=nil{return e}
  next:=readLine(scanner,130*time.Second);if !next.ok{if next.err==nil||next.err==os.ErrDeadlineExceeded{return nil};return next.err}
  decision,e:=transactions.DecodeHeldDecision(next.data);if e!=nil||decision.Nonce!=f.Nonce||decision.Digest!=digest{return transactions.ErrReview}
  if e=commit();e!=nil{return e};committed=true;return nil
 })
 if e!=nil{return 3}
 if len(result.Requirements)>0{
  if e=enc.Encode(transactions.HeldReply{Protocol:transactions.HeldProtocol,Nonce:f.Nonce,Snapshot:r.Snapshot,Kind:"providers",Requirements:result.Requirements});e!=nil{return 4}
 }else if committed{
  // Only acknowledge after verification and successful native lock release.
  if e=enc.Encode(transactions.HeldReply{Protocol:transactions.HeldProtocol,Nonce:f.Nonce,Snapshot:r.Snapshot,Kind:"verified",Digest:digest});e!=nil{return 4}
 }
 return 0
}
func main(){os.Exit(run())}
