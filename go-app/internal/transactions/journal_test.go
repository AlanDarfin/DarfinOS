package transactions
import("os";"path/filepath";"strings";"testing")
func TestPrivateJournal(t *testing.T){
 t.Setenv("XDG_STATE_HOME",t.TempDir());j,e:=NewJournal();if e!=nil{t.Fatal(e)}
 id:=strings.Repeat("a",32)
 if e=j.Record(id,"prepared");e!=nil{t.Fatal(e)}
 p:=filepath.Join(j.Dir,id+"-prepared.json");st,e:=os.Stat(p);if e!=nil||st.Mode().Perm()!=0600{t.Fatal(st,e)}
 if e=j.Record(id,"prepared");e==nil{t.Fatal("rewrote event")}
 if e=j.Record("../bad","verified");e==nil{t.Fatal("traversal")}
 if e=j.Record(id,"secret");e==nil{t.Fatal("arbitrary state")}
 if e=j.Record(id,"committing");e!=nil{t.Fatal(e)}
 if e=j.Record(id,"verified");e!=nil{t.Fatal(e)}
}
