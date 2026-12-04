// Read-only Polkit boundary prototype. Not installed or shipped by DarfinOS.
// Accepts no user-controlled paths, commands, package IDs or config overrides.
package main
import(
 "context"
 "encoding/json"
 "fmt"
 "os"
 "strconv"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)
func main(){
 uid,e:=strconv.ParseUint(os.Getenv("PKEXEC_UID"),10,32)
 if os.Geteuid()!=0||e!=nil||uid==0||len(os.Args)!=2||os.Args[1]!="--inspect"{fmt.Fprintln(os.Stderr,"probe unavailable");os.Exit(2)}
 // No inherited user-controlled environment or working directory.
 os.Clearenv();os.Setenv("PATH","/usr/bin:/bin");os.Setenv("LC_ALL","C")
 if e=os.Chdir("/");e!=nil{os.Exit(2)}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 r,e:=packages.New().Config(ctx);if e!=nil{fmt.Fprintln(os.Stderr,"inspection unavailable");os.Exit(3)}
 if e=json.NewEncoder(os.Stdout).Encode(r);e!=nil{os.Exit(4)}
}
