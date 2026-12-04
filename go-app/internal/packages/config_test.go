package packages
import("encoding/json";"strings";"testing")
const resolved="[options]\nRootDir = /\nSigLevel = PackageRequired PackageTrustedOnly DatabaseOptional\n[core]\nServer = https://user:password@example.invalid/core\nUsage = All\n[extra]\nServer = https://example.invalid/extra\nSigLevel = PackageOptional\n"
func TestEffectivePolicy(t *testing.T){
 r,e:=inspectConfig(resolved,[]string{"core","extra"});if e!=nil{t.Fatal(e)}
 if r.ExecutionEnabled||len(r.Repositories)!=2||r.Repositories[0].ServerCount!=1{t.Fatal(r)}
 if !strings.Contains(strings.Join(r.Blockers," "),"extra"){t.Fatal(r.Blockers)}
 raw,_:=json.Marshal(r);for _,x:=range []string{"password","example.invalid","https://"}{if strings.Contains(string(raw),x){t.Fatal("secret exposed")}}
}
func TestConfigOrderAndUnknownSignature(t *testing.T){
 if _,e:=inspectConfig(resolved,[]string{"extra","core"});e==nil{t.Fatal("order")}
 for _,v:=range []string{"Never","Required TrustAll","PackageRequired secret","PackageOptional DatabaseRequired"}{if _,ok:=signature([]string{v});ok{t.Fatal(v)}}
 if _,ok:=signature([]string{"PackageRequired PackageTrustedOnly DatabaseOptional"});!ok{t.Fatal("valid policy")}
}
