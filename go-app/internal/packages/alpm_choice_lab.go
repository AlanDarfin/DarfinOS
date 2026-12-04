//go:build linux && cgo && alpm_lab

package packages

import (
 "encoding/hex"
 "errors"
 "fmt"
 "path/filepath"
 "os"
 "os/exec"
 "context"
 "time"
)

// LabChoiceResult contains no executable session: preparePolicyLab always
// releases the transaction before returning. The snapshot binds the next
// preparation to the exact private database and effective policy.
type LabFailure struct{Stage,Code string}
func(e *LabFailure)Error()string{return e.Stage+"/"+e.Code}

type LabChoiceResult struct {
 Snapshot string
 Add, Remove []ProviderCandidate
 Requirements []ProviderRequirement
 Before map[string]string
}
func privateChoiceBase(base string)error{
 if os.Geteuid()==0{return errors.New("laboratório exige usuário comum")}
 canonical,e:=filepath.EvalSymlinks(base);if _,inside:=labRelative("/tmp",base);e!=nil||!inside||canonical!=base{return errors.New("raiz privada inválida")}
 info,e:=privateLabInfo(base);if e!=nil||!info.IsDir()||info.Mode().Perm()&0077!=0{return errors.New("raiz privada inválida")}
 return nil
}
func labChoiceSnapshot(base string,policy resolvedPolicy)(string,error){
 if e:=privateChoiceBase(base);e!=nil{return "",e}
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
 return LabChoiceResult{Snapshot:before,Add:resolved.Add,Remove:resolved.Remove,Requirements:resolved.ProviderRequirements,Before:resolved.Before},nil
}

// ResolveConfiguredLab is built only with alpm_lab and never linked into the
// normal binary. The caller supplies a disposable root, not a host config.
// The only supported operation is preparation of the synthetic fixture.
func readLabPolicy(base string)(resolvedPolicy,error){
 if e:=privateChoiceBase(base);e!=nil{return resolvedPolicy{},e}
 if _,e:=labPath(base,filepath.Join(base,"pacman.conf"),false);e!=nil{return resolvedPolicy{},e}
 if _,e:=privateLabInfo(filepath.Join(base,"pacman.conf"));e!=nil{return resolvedPolicy{},e}
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,"/usr/bin/pacman-conf","--config",filepath.Join(base,"pacman.conf"))
 cmd.Env=[]string{"PATH=/usr/bin:/bin","LC_ALL=C"}
 out:=&capBuffer{cap:maxOutput};cmd.Stdout=out
 if e:=cmd.Run();e!=nil||out.overflow{return resolvedPolicy{},errors.New("configuração de laboratório indisponível")}
 sections,order,e:=parseConfig(out.buf.String());if e!=nil{return resolvedPolicy{},e}
 policy,e:=compilePolicy(sections,order);if e!=nil{return resolvedPolicy{},e}
 return policy,nil
}

func ResolveConfiguredLab(base,expected string,selections []ProviderSelection)(LabChoiceResult,error){
 policy,e:=readLabPolicy(base);if e!=nil{return LabChoiceResult{},e}
 return prepareChoiceLab(base,policy,"fixture","darfinos-app-fixture",expected,selections)
}
// HoldConfiguredLab keeps the actual libalpm transaction alive while review
// runs. The callback may commit only the fixed signed synthetic fixture.
func HoldConfiguredLab(base,expected string,selections []ProviderSelection,review func(LabChoiceResult,func()error)error)(LabChoiceResult,error){
 var empty LabChoiceResult
 if review==nil||expected==""||len(selections)>64{return empty,errors.New("revisão inválida")}
 policy,e:=readLabPolicy(base);if e!=nil{return empty,e}
 before,e:=labChoiceSnapshot(base,policy);if e!=nil||before!=expected{return empty,errors.New("snapshot mudou")}
 choices:=map[string]string{}
 for _,s:=range selections{
  if _,ok:=choices[s.Dependency];ok||s.Dependency==""||len(s.Dependency)>512||!token.MatchString(s.Repository)||!token.MatchString(s.Name)||!version.MatchString(s.Version){return empty,errors.New("escolha inválida")}
  choices[s.Dependency]=s.Repository+"/"+s.Name
 }
 toResult:=func(r labPreparation)LabChoiceResult{return LabChoiceResult{Snapshot:before,Add:r.Add,Remove:r.Remove,Requirements:r.ProviderRequirements,Before:r.Before}}
 resolved,e:=preparePolicyLabReview(base,policy,"fixture","darfinos-app-fixture",choices,func(r labPreparation,commit func()error)error{
  current,e:=labChoiceSnapshot(base,policy);if e!=nil||current!=expected{return errors.New("snapshot mudou sob lock")}
  for _,s:=range selections{found:=false;for _,p:=range r.Add{if p.Repository==s.Repository&&p.Name==s.Name&&p.Version==s.Version{found=true;break}};if !found{return errors.New("versão do provedor mudou")}}
  return review(toResult(r),func()error{
   currentPolicy,e:=readLabPolicy(base);if e!=nil{return e}
   snapshot,e:=labChoiceSnapshot(base,currentPolicy);if e!=nil||snapshot!=expected{return &LabFailure{Stage:"review",Code:"review-changed"}}
   return commit()
  })
 })
 if e!=nil{return empty,e};return toResult(resolved),nil
}
