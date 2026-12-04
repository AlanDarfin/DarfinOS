package transactions
import("bufio";"context";"encoding/json";"errors";"io";"os";"strings";"testing";"time";"github.com/AlanDarfin/DarfinOS/go-app/internal/packages")
type reviewFixture struct{p packages.Plan;calls int;drift bool}
func(f *reviewFixture)Config(context.Context)(packages.ConfigReport,error){f.calls++;snapshot:=f.p.Snapshot;if f.drift&&f.calls>1{snapshot=strings.Repeat("b",64)};return packages.ConfigReport{Schema:Schema,Snapshot:snapshot,ConfigDigest:strings.Repeat("c",64)},nil}
func(f *reviewFixture)Preview(context.Context,packages.Mode,[]string)(packages.Plan,error){return f.p,nil}
func TestSystemReviewSession(t *testing.T){
 for _,kind:=range []string{"confirm-review","commit","eof","drift","foreign-binding"}{t.Run(kind,func(t *testing.T){
  p,_,_:=fixture();p.Distribution="arch";p.Changes=[]packages.Change{{Name:"demo",Repository:"extra",After:"1-1"}}
  r,e:=newSystemRequest(p);if e!=nil{t.Fatal(e)}
  src:=&reviewFixture{p:p,drift:kind=="drift"}
  input,w:=io.Pipe();output,reply:=io.Pipe();defer w.Close();defer output.Close()
  ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
  done:=make(chan error,1);go func(){done<-ServeSystemReview(ctx,1000,src,input,reply);reply.Close()}()
  enc:=json.NewEncoder(w);dec:=json.NewDecoder(bufio.NewReader(output))
  if e=enc.Encode(r);e!=nil{t.Fatal(e)}
  var frame SystemReviewFrame;if e=dec.Decode(&frame);e!=nil||validateSystemFrame(frame,r,1000)!=nil||frame.Kind!="review"{t.Fatal(frame,e)}
  if kind=="eof"{w.Close();if e=<-done;e!=nil{t.Fatal(e)};return}
  decision:=SystemReviewDecision{ReviewProtocol,r.Nonce,kind,frame.Binding}
  if kind=="drift"||kind=="foreign-binding"{decision.Kind="confirm-review"}
  if kind=="foreign-binding"{decision.Binding=strings.Repeat("f",64)}
  if e=enc.Encode(decision);e!=nil{t.Fatal(e)}
  var final SystemReviewFrame;if e=dec.Decode(&final);e!=nil{t.Fatal(e)}
  if kind=="confirm-review"{if final.Kind!="verified-preview"||validateSystemFrame(final,r,1000)!=nil||final.Binding!=frame.Binding{t.Fatal(final)}}else if final.Kind!="error"||final.Diagnostic==nil{t.Fatal(final)}
  if e=<-done;e!=nil{t.Fatal(e)}
 })}
}
func TestSystemReviewRealLab(t *testing.T){
 mode:=os.Getenv("DARFINOS_TEST_SYSTEM_REVIEW");if mode==""{t.Skip("requires installed helper and isolated Polkit")}
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Minute);defer cancel()
 p,e:=packages.New().Preview(ctx,packages.Remove,[]string{"darfinos-system-helper-preview"});if e!=nil{t.Fatal(e)}
 f,e:=AuthorizeSystemReview(ctx,p)
 if mode=="denied"{if !errors.Is(e,ErrPermission){t.Fatal(e)};return}
 if e!=nil||f.Kind!="verified-preview"||f.ExecutionEnabled||Inspect().Enabled{t.Fatal(f,e)}
}
