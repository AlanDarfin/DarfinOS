package suite
import("os";"path/filepath";"testing")
func TestDarshPrivateHistory(t *testing.T){
 home:=t.TempDir();state:=filepath.Join(home,"state")
 p,e:=DarshHistory(home,state);if e!=nil{t.Fatal(e)}
 info,e:=os.Stat(p);if e!=nil||info.Mode().Perm()!=0600{t.Fatal(info,e)}
 if e=os.WriteFile(p,[]byte("existing\n"),0600);e!=nil{t.Fatal(e)}
 if _,e=DarshHistory(home,state);e!=nil{t.Fatal(e)}
 b,_:=os.ReadFile(p);if string(b)!="existing\n"{t.Fatal("history overwritten")}
 if e=os.Remove(p);e!=nil{t.Fatal(e)}
 victim:=filepath.Join(home,".bash_history");if e=os.WriteFile(victim,[]byte("keep"),0600);e!=nil{t.Fatal(e)}
 if e=os.Symlink(victim,p);e!=nil{t.Fatal(e)}
 if _,e=DarshHistory(home,state);e==nil{t.Fatal("symlink followed")}
 b,_=os.ReadFile(victim);if string(b)!="keep"{t.Fatal("legacy history changed")}
 if e=os.Remove(p);e!=nil{t.Fatal(e)}
 if e=os.Link(victim,p);e!=nil{t.Fatal(e)}
 if _,e=DarshHistory(home,state);e==nil{t.Fatal("hardlink accepted")}
}
func TestDarshManagedLauncher(t *testing.T){
 home:=t.TempDir();p:=filepath.Join(home,".local/bin/darsh")
 if e:=DarshManageLauncher(home,true);e!=nil{t.Fatal(e)}
 if status,e:=DarshLauncherStatus(home);e!=nil||status!="gerenciado"{t.Fatal(status,e)}
 if e:=DarshManageLauncher(home,true);e!=nil{t.Fatal(e)}
 if e:=DarshManageLauncher(home,false);e!=nil{t.Fatal(e)}
 if _,e:=os.Stat(p);!os.IsNotExist(e){t.Fatal("launcher not removed")}
 if e:=os.WriteFile(p,[]byte("user owned"),0700);e!=nil{t.Fatal(e)}
 for _,install:=range []bool{true,false}{if e:=DarshManageLauncher(home,install);e==nil{t.Fatal("foreign launcher changed")}}
 body,_:=os.ReadFile(p);if string(body)!="user owned"{t.Fatal("foreign launcher overwritten")}
}
