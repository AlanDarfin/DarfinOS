package suite
import (
 "context"
 "errors"
 "os"
 "path/filepath"
 "testing"
)
func fixture(t *testing.T)Service{
 t.Helper();home:=t.TempDir();t.Setenv("XDG_CONFIG_HOME","")
 return Service{Home:home,State:filepath.Join(home,"state"),Detect:func(context.Context)Platform{return Platform{ID:"arch",Arch:"amd64",Repositories:[]string{"core","extra"},Tools:map[string]bool{"pacman":true,"i3":true,"i3status":true,"dmenu_run":true,"i3-sensible-terminal":true,"chezmoi":true}}},Template:func(context.Context)([]byte,error){return []byte("new config\n"),nil},Validate:func(context.Context,[]byte)error{return nil}}
}
func TestPreviewAndRestore(t *testing.T){
 if os.Geteuid()==0{t.Skip("real runner refuses root")}
 s:=fixture(t);ctx:=context.Background();target,_:=s.target()
 if e:=os.MkdirAll(filepath.Dir(target),0700);e!=nil{t.Fatal(e)}
 if e:=os.WriteFile(target,[]byte("old secret fixture"),0640);e!=nil{t.Fatal(e)}
 p,e:=s.Plan(ctx,ProfileID);if e!=nil{t.Fatal(e)};if _,e=os.Stat(s.State);!os.IsNotExist(e){t.Fatal("preview wrote state")}
 var events []Event;emit:=func(e Event){events=append(events,e)}
 if e=s.Run(ctx,p,emit);e!=nil{t.Fatal(e)}
 b,_:=os.ReadFile(target);if string(b)!="new config\n"{t.Fatal("not applied")}
 rows,e:=s.History();if e!=nil||len(rows)!=1||rows[0].Status!="success"{t.Fatal(rows,e)}
 raw,_:=os.ReadFile(filepath.Join(s.State,rows[0].ID,"record.json"));if string(raw)==""||contains(raw,[]byte("old secret fixture")){t.Fatal("secret in journal")}
 undo,e:=s.UndoPlan(ctx,rows[0].ID);if e!=nil{t.Fatal(e)};if e=s.Run(ctx,undo,emit);e!=nil{t.Fatal(e)}
 b,_=os.ReadFile(target);if string(b)!="old secret fixture"{t.Fatal("not restored")}
 if len(events)<6||!events[len(events)-1].Final{t.Fatal(events)}
}
func contains(b,x []byte)bool{for i:=0;i+len(x)<=len(b);i++{if string(b[i:i+len(x)])==string(x){return true}};return false}
func TestCancelledBeforeCommit(t *testing.T){
 if os.Geteuid()==0{t.Skip("real runner refuses root")}
 s:=fixture(t);p,e:=s.Plan(context.Background(),ProfileID);if e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 e=s.Run(ctx,p,func(v Event){if v.Progress==45{cancel()}})
 if !errors.Is(e,context.Canceled){t.Fatal(e)};if _,e=os.Stat(p.Target);!os.IsNotExist(e){t.Fatal("cancel changed target")}
}
func TestRejectDriftAndSymlink(t *testing.T){
 if os.Geteuid()==0{t.Skip("real runner refuses root")}
 s:=fixture(t);ctx:=context.Background();p,e:=s.Plan(ctx,ProfileID);if e!=nil{t.Fatal(e)}
 if e=os.MkdirAll(filepath.Dir(p.Target),0700);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(p.Target,[]byte("changed"),0600);e!=nil{t.Fatal(e)}
 if e=s.Run(ctx,p,func(Event){});e==nil{t.Fatal("drift accepted")}
 if e=os.Remove(p.Target);e!=nil{t.Fatal(e)};if e=os.Symlink("/etc/passwd",p.Target);e!=nil{t.Fatal(e)}
 if _,e=s.Plan(ctx,ProfileID);e==nil{t.Fatal("symlink accepted")}
}
func TestPolicy(t *testing.T){
 s:=fixture(t);p:=s.Detect(context.Background());for _,id:=range []string{"cachyos","omarchy","artix","termux","ubuntu"}{q:=p;q.ID=id;if q.Eligible()==nil{t.Fatal(id)}}
 p.Guest=true;if p.Eligible()==nil{t.Fatal("guest allowed")}
}
