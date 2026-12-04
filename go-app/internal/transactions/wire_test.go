package transactions
import(
 "bufio"
 "context"
 "fmt"
 "os"
 "os/exec"
 "strings"
 "testing"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
)
func TestProtocolRejectsUnexpectedFrames(t *testing.T){
 for _,line:=range []string{"DF1\tPREPARED","DF2","DF2\t"+strings.Repeat("x",5000)}{
  s:=processSession{lines:bufio.NewScanner(strings.NewReader(line+"\n"))}
  s.lines.Buffer(make([]byte,1024),4096)
  if _,e:=s.read();e==nil{t.Fatal("accepted invalid frame")}
 }
}
func TestWorkerResponseHelper(t *testing.T){
 if os.Getenv("DARFINOS_WIRE_TEST")!="1"{return}
 scanner:=bufio.NewScanner(os.Stdin)
 if !scanner.Scan(){os.Exit(1)}
 f:=strings.Split(scanner.Text(),"\t")
 if len(f)!=6{os.Exit(1)}
 // Return a syntactically valid but incorrect session identifier.
 fmt.Printf("DF2\tPREPARED\t%s\t%s\tremove\t%s\tlocal\t1-1\t-\n",strings.Repeat("0",32),f[3],f[5])
 os.Exit(0)
}
func TestWorkerRejectsMismatchedNonce(t *testing.T){
 w:=processWorker{start:func()*exec.Cmd{c:=exec.Command(os.Args[0],"-test.run=^TestWorkerResponseHelper$");c.Env=append(os.Environ(),"DARFINOS_WIRE_TEST=1");return c}}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 s,e:=w.Prepare(ctx,Request{Schema:Schema,Mode:packages.Remove,Snapshot:strings.Repeat("a",64),Targets:[]string{"fixture"}})
 if e==nil||s!=nil{t.Fatal("accepted mismatched nonce",e)}
}
