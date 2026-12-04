package transactions
import("context";"encoding/json";"os";"strings";"testing";"github.com/AlanDarfin/DarfinOS/go-app/internal/packages")
func TestProbeResponse(t *testing.T){
 p:=packages.ConfigReport{Schema:1,Snapshot:strings.Repeat("a",64),ConfigDigest:strings.Repeat("b",64)}
 b,_:=json.Marshal(p);if _,e:=parseProbe(b,false);e!=nil{t.Fatal(e)}
 p.ExecutionEnabled=true;b,_=json.Marshal(p);if _,e:=parseProbe(b,false);e==nil{t.Fatal("unexpected execution flag")}
 if _,e:=parseProbe(b,true);e==nil{t.Fatal("overflow")}
}
func TestNativeAuthorizationLab(t *testing.T){
 if os.Getenv("DARFINOS_TEST_POLKIT")!="1"{t.Skip("requires isolated Polkit CI")}
 r,e:=ProbeAuthorization(context.Background());if e!=nil{t.Fatal(e)}
 if r.ExecutionEnabled||len(r.Repositories)==0{t.Fatal(r)}
}
