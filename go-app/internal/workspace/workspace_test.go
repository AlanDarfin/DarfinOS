package workspace

import (
 "context"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
)

func TestListSearchAndProject(t *testing.T){
 root:=t.TempDir()
 project:=filepath.Join(root,"project")
 if e:=os.MkdirAll(filepath.Join(project,".git"),0700);e!=nil{t.Fatal(e)}
 if e:=os.WriteFile(filepath.Join(project,"chapter.md"),[]byte("untouched"),0600);e!=nil{t.Fatal(e)}
 outside:=t.TempDir()
 if e:=os.WriteFile(filepath.Join(outside,"chapter-secret.md"),nil,0600);e!=nil{t.Fatal(e)}
 if e:=os.Symlink(outside,filepath.Join(root,"link"));e!=nil{t.Fatal(e)}
 list,e:=List(context.Background(),root,"");if e!=nil{t.Fatal(e)}
 if len(list.Entries)!=2||!list.Entries[0].Project||!list.Entries[1].Symlink{t.Fatalf("%+v",list)}
 search,e:=List(context.Background(),root,"CHAPTER");if e!=nil{t.Fatal(e)}
 if len(search.Entries)!=1||search.Entries[0].Name!="chapter.md"{t.Fatalf("%+v",search)}
 body,e:=os.ReadFile(filepath.Join(project,"chapter.md"));if e!=nil||string(body)!="untouched"{t.Fatal("file changed",e)}
}
func TestGitReadOnly(t *testing.T){
 if _,e:=exec.LookPath("git");e!=nil{t.Skip("git absent")}
 root:=t.TempDir()
 run:=func(args ...string){c:=exec.Command("git",args...);c.Dir=root;if out,e:=c.CombinedOutput();e!=nil{t.Fatalf("%v: %s",e,out)}}
 run("init","-q")
 path:=filepath.Join(root,"chapter.md")
 if e:=os.WriteFile(path,[]byte("before"),0600);e!=nil{t.Fatal(e)}
 run("add","chapter.md")
 index:=filepath.Join(root,".git/index")
 before,e:=os.ReadFile(index);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(path,[]byte("after"),0600);e!=nil{t.Fatal(e)}
 lock:=index+".lock";if e=os.WriteFile(lock,[]byte("foreign"),0600);e!=nil{t.Fatal(e)}
 status:=Git(context.Background(),root)
 if status.State!="ok"||status.Changes!=1{t.Fatalf("%+v",status)}
 after,e:=os.ReadFile(index);if e!=nil||string(before)!=string(after){t.Fatal("index changed",e)}
 b,e:=os.ReadFile(lock);if e!=nil||string(b)!="foreign"{t.Fatal("foreign lock changed",e)}
}
func TestObsidianDetectionDoesNotExecute(t *testing.T){
 home:=t.TempDir();dir:=filepath.Join(home,".local/bin")
 if e:=os.MkdirAll(dir,0700);e!=nil{t.Fatal(e)}
 p:=filepath.Join(dir,"obsidian")
 if e:=os.WriteFile(p,[]byte("#!/bin/sh\nexit 99\n"),0700);e!=nil{t.Fatal(e)}
 if s:=Obsidian(home);s.Registered!=p{t.Fatalf("%+v",s)}
}
