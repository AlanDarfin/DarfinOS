//go:build linux && cgo && alpm_lab

package packages

import (
 "encoding/hex"
 "errors"
 "fmt"
 "path/filepath"
 "os"
)

// LabChoiceResult contains no executable session: preparePolicyLab always
// releases the transaction before returning. The snapshot binds the next
// preparation to the exact private database and effective policy.
type LabChoiceResult struct {
 Snapshot string
 Add, Remove []ProviderCandidate
 Requirements []ProviderRequirement
}
func labChoiceSnapshot(base string,policy resolvedPolicy)(string,error){
 if os.Geteuid()==0{return "",errors.New("laboratório exige usuário comum")}
 canonical,e:=filepath.EvalSymlinks(base);if _,inside:=labRelative("/tmp",base);e!=nil||!inside||canonical!=base{return "",errors.New("raiz privada inválida")}
 info,e:=privateLabInfo(base);if e!=nil||!info.IsDir()||info.Mode().Perm()&0077!=0{return "",errors.New("raiz privada inválida")}
 db,e:=labPath(base,policy.DBPath,true);if e!=nil{return "",e}
 h,e:=labDatabaseFingerprint(db);if e!=nil{return "",e}
 return hash([]any{filepath.Clean(base),policy,hex.EncodeToString(h[:])}),nil
}
func prepareChoiceLab(base string,policy resolvedPolicy,repository,target,expected string,selections []ProviderSelection)(LabChoiceResult,error){
 var empty LabChoiceResult
 if len(selections)>64||(len(selections)>0&&expected==""){return empty,errors.New("escolha exige snapshot anterior")}
 before,e:=labChoiceSnapshot(base,policy);if e!=nil{return empty,e}
 if expected!=""&&before!=expected{return empty,errors.New("snapshot de provedores mudou")}
 choices:=map[string]string{}
 for _,s:=range selections{
  if _,ok:=choices[s.Dependency];ok||s.Dependency==""||len(s.Dependency)>512||!token.MatchString(s.Repository)||!token.MatchString(s.Name)||!version.MatchString(s.Version){return empty,errors.New("escolha inválida")}
  choices[s.Dependency]=s.Repository+"/"+s.Name
 }
 resolved,e:=preparePolicyLab(base,policy,repository,target,choices);if e!=nil{return empty,e}
 after,e:=labChoiceSnapshot(base,policy);if e!=nil{return empty,e};if before!=after{return empty,errors.New("snapshot mudou durante preparação")}
 if len(resolved.ProviderRequirements)==0{
  for _,s:=range selections{
   found:=false
   for _,p:=range resolved.Add{if p.Repository==s.Repository&&p.Name==s.Name&&p.Version==s.Version{found=true;break}}
   if !found{return empty,fmt.Errorf("versão ou origem do provedor mudou")}
  }
 }
 return LabChoiceResult{Snapshot:before,Add:resolved.Add,Remove:resolved.Remove,Requirements:resolved.ProviderRequirements},nil
}
