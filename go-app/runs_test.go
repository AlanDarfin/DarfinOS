package main
import ("os";"path/filepath";"testing";"strings")
func TestReadRunJournal(t *testing.T){
 dir:=t.TempDir();name:="run-20261204T010000000000Z.json"
 if err:=os.WriteFile(filepath.Join(dir,name),[]byte(`{"schema":1,"state":"RUNNING","selected":["base","fonts"],"statuses":{"base":"DONE","fonts":"RUN"}}`),0600);err!=nil{t.Fatal(err)}
 names,err:=readRuns(dir);if err!=nil||len(names)!=1{t.Fatal(names,err)}
 r,err:=readRun(dir,name);if err!=nil{t.Fatal(err)}
 m:=runMonitor{width:40,height:10,record:r};if !strings.Contains(m.view(),"1/2"){t.Fatal(m.view())}
 if _,err:=readRun(dir,"../secret");err==nil{t.Fatal("traversal")}
}
