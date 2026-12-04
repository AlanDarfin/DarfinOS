package suite

import (
 "fmt"
 "os"
 "path/filepath"
 "syscall"
)
// DarshHistory prepares only Darsh's private state. It never falls back to
// .bash_history or follows a history symlink.
func DarshHistory(home,state string)(string,error){
 if state==""{state=filepath.Join(home,".local/state")}
 if !filepath.IsAbs(home)||!filepath.IsAbs(state){return "",fmt.Errorf("HOME ou XDG_STATE_HOME inválido")}
 dir:=filepath.Join(state,"darfinos-darsh")
 lock,e:=acquireState(dir);if e!=nil{return "",e};defer lock.Close()
 fd,e:=openDirectory(dir,false);if e!=nil{return "",e};defer closeFD(fd)
 x,e:=syscall.Openat(fd,"history",syscall.O_WRONLY|syscall.O_CREAT|syscall.O_APPEND|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC,0600)
 if e!=nil{return "",e};defer closeFD(x)
 var st syscall.Stat_t
 if e=syscall.Fstat(x,&st);e!=nil{return "",e}
 if st.Mode&syscall.S_IFMT!=syscall.S_IFREG||st.Uid!=uint32(os.Geteuid())||st.Nlink!=1||st.Mode&0077!=0{return "",fmt.Errorf("histórico Darsh inseguro")}
 return filepath.Join(dir,"history"),nil
}
const darshLauncher="#!/bin/sh\n# DarfinOS managed Darsh launcher v1\nexec darfinos darsh \"$@\"\n"
func DarshLauncherStatus(home string)(string,error){
 if !filepath.IsAbs(home){return "",fmt.Errorf("HOME inválido")}
 body,exists,_,e:=readConfig(filepath.Join(home,".local/bin/darsh"));if e!=nil{return "inseguro",e}
 if !exists{return "ausente",nil};if string(body)!=darshLauncher{return "externo; preservado",nil};return "gerenciado",nil
}
func DarshManageLauncher(home string,install bool)error{
 status,e:=DarshLauncherStatus(home);if e!=nil{return e}
 target:=filepath.Join(home,".local/bin/darsh")
 if status=="externo; preservado"{return fmt.Errorf("launcher preexistente não pertence ao DarfinOS")}
 if install{
  if status=="gerenciado"{return nil}
  return replaceFile(target,[]byte(darshLauncher),0700,"absent",false)
 }
 if status=="ausente"{return nil}
 return replaceFile(target,nil,0600,hash([]byte(darshLauncher)),true)
}
