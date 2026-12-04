package transactions
import("context";"encoding/json";"os";"testing")
func TestCapabilitiesRejectMutationAndForeignCaller(t *testing.T){
 c:=Capabilities{Schema:Schema,Protocol:WorkerProtocol,CallerUID:1000}
 encode:=func(c Capabilities)[]byte{b,e:=json.Marshal(c);if e!=nil{t.Fatal(e)};return b}
 if _,e:=DecodeCapabilities(encode(c),false,1000);e!=nil{t.Fatal(e)}
 if _,e:=DecodeCapabilities(encode(c),false,1001);e==nil{t.Fatal("foreign caller")}
 if _,e:=DecodeCapabilities(encode(c),true,1000);e==nil{t.Fatal("overflow")}
 c.ExecutionEnabled=true;if _,e:=DecodeCapabilities(encode(c),false,1000);e==nil{t.Fatal("execution allowed")}
 c.ExecutionEnabled=false
 if _,e:=DecodeCapabilities(append(encode(c),[]byte("{}")...),false,1000);e==nil{t.Fatal("trailing frame")}
 if Inspect().Enabled{t.Fatal("host execution enabled")}
}
func TestSystemHelperAuthorizationLab(t *testing.T){
 mode:=os.Getenv("DARFINOS_TEST_SYSTEM_HELPER")
 if mode==""{t.Skip("requires isolated Polkit package CI")}
 c,e:=AuthorizeCapabilities(context.Background())
 if mode=="denied"{if e!=ErrPermission{t.Fatal("expected authorization refusal",e)};return}
 if e!=nil||c.ExecutionEnabled||c.CallerUID!=uint32(os.Geteuid()){t.Fatal(c,e)}
 if Inspect().Enabled{t.Fatal("host execution enabled")}
}
