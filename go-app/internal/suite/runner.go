package suite

import (
 "context"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "time"
)
type Event struct{ Kind, Message, RunID string; Progress int; Final bool }
type Engine interface{Plan(context.Context,string)(Plan,error);UndoPlan(context.Context,string)(Plan,error);Run(context.Context,Plan,func(Event)) error;History()([]Record,error)}
func (s Service) UndoPlan(ctx context.Context,id string)(Plan,error){
 r,e:=s.readRecord(id);if e!=nil{return Plan{},e}
 if r.Status!="success"&&r.Status!="committing"&&r.Status!="error"{return Plan{},fmt.Errorf("registro não permite recuperação")}
 platform:=s.Detect(ctx);if r.Profile==ProfileID||r.Profile==WorkstationProfileID{e=platform.appearanceEligibleFor(r.Profile)}else{e=platform.HostEligible()};if e!=nil{return Plan{},e}
 if r.Profile==NotebookProfileID{return s.notebookUndo(platform,r)}
 actions,ok:=Profile(r.Profile);if !ok{return Plan{},fmt.Errorf("perfil de recuperação desconhecido")}
 target,e:=s.profileTarget(r.Profile);if e!=nil||target!=r.Target{return Plan{},fmt.Errorf("alvo de recuperação incompatível")}
 current,exists,_,e:=readConfig(target);if e!=nil{return Plan{},e}
 if fingerprint(current,exists)!=r.After{return Plan{},fmt.Errorf("arquivo divergiu; não será sobrescrito")}
 var body []byte;if r.Before!="absent"{var present bool;body,present,_,e=readConfig(filepath.Join(s.State,id,"backup"));if e!=nil||!present||hash(body)!=r.Before{return Plan{},fmt.Errorf("backup ausente ou alterado")}}
 p:=Plan{Schema:1,Profile:r.Profile,Action:actions[0],Target:target,Origin:"backup privado "+id,Risk:"restaurar configuração anterior; não recarrega sessão",Recovery:"esta restauração também mantém backup",Before:r.After,After:r.Before,Platform:platform,Mode:r.Mode,Content:body,UndoID:id}
 p.Token=seal(p);return p,nil
}
func (s Service) Run(ctx context.Context,p Plan,emit func(Event))(err error){
 id:="";final:=func(kind,msg string){emit(Event{Kind:kind,Message:msg,RunID:id,Progress:100,Final:true})}
 defer func(){if err!=nil{kind:="error";msg:=err.Error();if errors.Is(err,context.Canceled){kind="cancelled";msg="Cancelado antes da escrita."}else if errors.Is(err,os.ErrPermission){kind="permission";msg="Sem permissão; verifique proprietário/permissões do HOME e XDG_STATE_HOME. Não use sudo."};final(kind,msg)}}()
 if e:=ctx.Err();e!=nil{return e}
 if os.Geteuid()==0{return fmt.Errorf("execute como usuário comum: %w",os.ErrPermission)}
 emit(Event{Kind:"step",Message:"Revalidando alvo e plano",Progress:10})
 var checked Plan
 if p.UndoID!=""{checked,err=s.UndoPlan(ctx,p.UndoID)}else{checked,err=s.Plan(ctx,p.Profile)}
 if err!=nil{return err};if p.Schema!=1||checked.Token!=p.Token||seal(p)!=p.Token{return fmt.Errorf("plano alterado; refaça a prévia")}
 if checked.Profile==NotebookProfileID{return s.runNotebook(ctx,checked,emit,&id)}
 if checked.Before==checked.After{final("success","Nada a mudar.");return nil}
 lock,e:=acquireState(s.State);if e!=nil{return e};defer lock.Close()
 old,exists,mode,e:=readConfig(checked.Target);if e!=nil{return e};if fingerprint(old,exists)!=checked.Before{return fmt.Errorf("arquivo mudou antes da escrita")};if checked.UndoID==""&&mode!=checked.Mode{return fmt.Errorf("permissões mudaram; refaça a prévia")}
 id=time.Now().UTC().Format("20060102T150405.000000000Z");dir:=filepath.Join(s.State,id);if e=os.Mkdir(dir,0700);e!=nil{return e}
 r:=Record{ID:id,Profile:checked.Profile,Target:checked.Target,Before:checked.Before,After:checked.After,Mode:mode,Status:"prepared",Started:time.Now().UTC(),UndoID:checked.UndoID,Events:[]Event{{Kind:"step",Message:"Plano revalidado",Progress:10},{Kind:"progress",Message:"Backup privado preparado",Progress:45}}}
 if exists{if e=atomicFile(filepath.Join(dir,"backup"),old,0600);e!=nil{return e}}
 if e=saveRecord(dir,r);e!=nil{return e}
 defer func(){if err!=nil{r.Status="error";if errors.Is(err,context.Canceled){r.Status="cancelled"};r.Detail="Operação não concluída; revise o estado e os hashes.";r.Events=append(r.Events,Event{Kind:r.Status,Message:r.Detail,Final:true});_ = saveRecord(dir,r)}}()
 emit(Event{Kind:"progress",Message:"Backup privado registrado; último ponto seguro de cancelamento",RunID:id,Progress:45})
 if e=ctx.Err();e!=nil{return e}
 current,present,_,e:=readConfig(checked.Target);if e!=nil{return e};if fingerprint(current,present)!=checked.Before{return fmt.Errorf("arquivo mudou durante revisão")}
 if e=ctx.Err();e!=nil{return e};r.Status="committing";r.Events=append(r.Events,Event{Kind:"step",Message:"Commit iniciado",Progress:65});if e=saveRecord(dir,r);e!=nil{return e}
 emit(Event{Kind:"step",Message:"Escrita atômica; cancelamento não interrompe commit",RunID:id,Progress:65})
 e=replaceFile(checked.Target,checked.Content,checked.Mode,checked.Before,checked.After=="absent");if e!=nil{return e}
 emit(Event{Kind:"progress",Message:"Verificando resultado",RunID:id,Progress:85})
 got,present,_,e:=readConfig(checked.Target);if e!=nil{return e};if fingerprint(got,present)!=checked.After{return fmt.Errorf("verificação falhou; use recuperação revisada se o hash permitir")}
 r.Status="success";r.Detail="Hash verificado; sessão não recarregada.";r.Events=append(r.Events,Event{Kind:"success",Message:r.Detail,Progress:100,Final:true});if e=saveRecord(dir,r);e!=nil{return e}
 final("success","Concluído e verificado. Nenhuma sessão foi recarregada.");return nil
}
