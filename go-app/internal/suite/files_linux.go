package suite

import (
 "crypto/rand"
 "encoding/hex"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "strings"
 "syscall"
)
func closeFD(fd int){_ = syscall.Close(fd)}
// Walk each directory using NOFOLLOW; bind subsequent operations to directory FDs.
// This confines writes to the opened directory even if an ancestor is renamed.
func openDirectory(path string,create bool)(int,error){
 if !filepath.IsAbs(path){return -1,fmt.Errorf("caminho não absoluto")}
 fd,e:=syscall.Open("/",syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC,0);if e!=nil{return -1,e}
 for _,part:=range strings.Split(strings.TrimPrefix(filepath.Clean(path),"/"),"/"){
  if part==""{continue}
  next,e:=syscall.Openat(fd,part,syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0)
  if os.IsNotExist(e)&&create{
   if e=syscall.Mkdirat(fd,part,0700);e!=nil&&!os.IsExist(e){closeFD(fd);return -1,e}
   next,e=syscall.Openat(fd,part,syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0)
  }
  closeFD(fd);if e!=nil{return -1,e};fd=next
 }
 return fd,nil
}
func readAt(fd int,name string)([]byte,bool,uint32,error){
 x,e:=syscall.Openat(fd,name,syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC,0)
 if os.IsNotExist(e){return nil,false,0600,nil};if e!=nil{return nil,false,0,e}
 f:=os.NewFile(uintptr(x),name);defer f.Close()
 st,e:=f.Stat();if e!=nil{return nil,false,0,e};if !st.Mode().IsRegular()||st.Size()>maxConfig{return nil,false,0,fmt.Errorf("arquivo não regular ou acima do limite")}
 body,e:=io.ReadAll(io.LimitReader(f,maxConfig+1));if len(body)>maxConfig{return nil,false,0,fmt.Errorf("arquivo acima do limite")};return body,true,uint32(st.Mode().Perm()),e
}
func atomicFile(path string,body []byte,mode uint32)error{return replaceFile(path,body,mode,"",false)}
func replaceFile(path string,body []byte,mode uint32,expected string,remove bool)error{
 fd,e:=openDirectory(filepath.Dir(path),!remove);if e!=nil{return e};defer closeFD(fd);name:=filepath.Base(path)
 check:=func()error{old,exists,_,e:=readAt(fd,name);if e!=nil{return e};if expected!=""&&fingerprint(old,exists)!=expected{return fmt.Errorf("arquivo mudou antes do commit")};return nil}
 if e=check();e!=nil{return e}
 if remove{if e=syscall.Unlinkat(fd,name);e!=nil{return e};return syscall.Fsync(fd)}
 var random [16]byte;if _,e=rand.Read(random[:]);e!=nil{return e};temp:=".darfinos-"+hex.EncodeToString(random[:])
 x,e:=syscall.Openat(fd,temp,syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0600);if e!=nil{return e}
 defer syscall.Unlinkat(fd,temp)
 f:=os.NewFile(uintptr(x),temp);defer f.Close()
 if e=f.Chmod(os.FileMode(mode));e!=nil{return e};if _,e=f.Write(body);e!=nil{return e};if e=f.Sync();e!=nil{return e};if e=f.Close();e!=nil{return e}
 if e=check();e!=nil{return e};if e=syscall.Renameat(fd,temp,fd,name);e!=nil{return e};return syscall.Fsync(fd)
}
func acquireState(path string)(*os.File,error){
 fd,e:=openDirectory(path,true);if e!=nil{return nil,e};defer closeFD(fd)
 var st syscall.Stat_t;if e=syscall.Fstat(fd,&st);e!=nil{return nil,e}
 if st.Uid!=uint32(os.Geteuid())||st.Mode&0077!=0{return nil,fmt.Errorf("diretório de estado deve ser privado (0700) e pertencer ao usuário")}
 x,e:=syscall.Openat(fd,"write.lock",syscall.O_RDWR|syscall.O_CREAT|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC,0600);if e!=nil{return nil,e}
 f:=os.NewFile(uintptr(x),"write.lock");info,e:=f.Stat();if e!=nil||!info.Mode().IsRegular(){f.Close();return nil,fmt.Errorf("lock inválido")}
 if e=syscall.Flock(x,syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();return nil,fmt.Errorf("outra escrita DarfinOS em curso: %w",e)};return f,nil
}
