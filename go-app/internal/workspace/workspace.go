// Package workspace implements bounded, read-only local workspace inspection.
package workspace

import (
 "context"
 "errors"
 "fmt"
 "io"
 "os"
 "os/exec"
 "path/filepath"
 "sort"
 "strings"
 "time"
)

const maxVisited = 12000
const maxResults = 300
const maxDepth = 8

type Entry struct {
 Name string
 Path string
 Directory bool
 Project bool
 Symlink bool
}

type Listing struct {
 Directory string
 Query string
 Entries []Entry
 Truncated bool
 Skipped int
}

// List reads directory names only. Recursive search never follows symlinks,
// descends into hidden directories or reads file contents.
func List(ctx context.Context, dir, query string) (Listing, error) {
 abs, err := filepath.Abs(dir)
 if err != nil { return Listing{}, err }
 abs, err = filepath.EvalSymlinks(abs)
 if err != nil { return Listing{}, err }
 out := Listing{Directory: abs, Query: query, Entries: []Entry{}}
 needle := strings.ToLower(strings.TrimSpace(query))
 visited := 0
 var scan func(string, int) error
 scan = func(path string, depth int) error {
  f, err := os.Open(path)
  if err != nil { return err }
  defer f.Close()
  for {
   if err := ctx.Err(); err != nil { return err }
   batch, readErr := f.ReadDir(128)
   for _, de := range batch {
    if err := ctx.Err(); err != nil { return err }
    if visited >= maxVisited || len(out.Entries) >= maxResults { out.Truncated = true; return nil }
    visited++
    name := de.Name()
    if name == ".git" { continue }
    full := filepath.Join(path, name)
    entry := Entry{Name:name, Path:full, Directory:de.IsDir(), Symlink:de.Type()&os.ModeSymlink != 0}
    if entry.Directory {
     if info,e := os.Lstat(filepath.Join(full,".git")); e == nil { entry.Project = info.IsDir() || info.Mode().IsRegular() }
    }
    if needle == "" || strings.Contains(strings.ToLower(name),needle) {
     out.Entries = append(out.Entries,entry)
    }
    if needle != "" && entry.Directory && !entry.Symlink && !strings.HasPrefix(name,".") {
     if depth < maxDepth {
      if err := scan(full,depth+1); err != nil {
       if ctx.Err()!=nil {return ctx.Err()}
       out.Skipped++
      }
     } else { out.Truncated = true }
    }
    if visited >= maxVisited || len(out.Entries) >= maxResults { out.Truncated = true; return nil }
   }
   if errors.Is(readErr,io.EOF) { return nil }
   if readErr != nil { return readErr }
  }
 }
 if err := scan(abs,0); err != nil { return Listing{},err }
 sort.Slice(out.Entries,func(i,j int)bool{
  a,b:=out.Entries[i],out.Entries[j]
  if a.Directory!=b.Directory {return a.Directory}
  return a.Path<b.Path
 })
 return out,nil
}

type GitStatus struct {
 State string
 Root string
 Branch string
 Changes int
}
type boundedOutput struct { data []byte }
func (b *boundedOutput) Write(p []byte)(int,error){
 if len(b.data)+len(p)>1024*1024{return 0,fmt.Errorf("saída Git excede o limite")}
 b.data=append(b.data,p...)
 return len(p),nil
}

// Git only runs fixed inspection commands. Optional index writes and fsmonitor
// are disabled; inherited GIT_* variables must not redirect the repository.
func Git(ctx context.Context, dir string) GitStatus {
 bin,err:=exec.LookPath("git")
 if err!=nil{return GitStatus{State:"unavailable"}}
 ctx,cancel:=context.WithTimeout(ctx,3*time.Second);defer cancel()
 run:=func(args ...string)(string,error){
  fixed:=[]string{"--no-optional-locks","-c","core.fsmonitor=false","-c","core.untrackedCache=false"}
  cmd:=exec.CommandContext(ctx,bin,append(fixed,args...)...)
  cmd.Dir=dir
  env:=[]string{}
  for _,v:=range os.Environ(){if !strings.HasPrefix(v,"GIT_"){env=append(env,v)}}
  cmd.Env=append(env,"GIT_OPTIONAL_LOCKS=0","GIT_TERMINAL_PROMPT=0","LC_ALL=C")
  var output boundedOutput
  cmd.Stdout=&output
  err:=cmd.Run()
  return string(output.data),err
 }
 root,err:=run("rev-parse","--show-toplevel")
 if err!=nil{
  if ctx.Err()!=nil{return GitStatus{State:"timeout"}}
  // Do not conflate unsafe repository/configuration failures with absence.
  for p:=dir;;p=filepath.Dir(p){
   if _,e:=os.Lstat(filepath.Join(p,".git"));e==nil{return GitStatus{State:"error"}}
   if filepath.Dir(p)==p{break}
  }
  return GitStatus{State:"not-repository"}
 }
 status:=GitStatus{State:"ok",Root:strings.TrimSuffix(root,"\n")}
 branch,e:=run("rev-parse","--abbrev-ref","HEAD")
 if e!=nil {
  branch,e=run("symbolic-ref","--short","HEAD")
  if e!=nil{status.State="error";return status}
 }
 status.Branch=strings.TrimSpace(branch)
 raw,e:=run("status","--porcelain=v1","-z","--untracked-files=normal","--ignore-submodules=all","--no-renames")
 if e!=nil{status.State="error";if ctx.Err()!=nil{status.State="timeout"};return status}
 for _,record:=range strings.Split(raw,"\x00"){if record!=""{status.Changes++}}
 return status
}

type ObsidianStatus struct {
 Registered string
 Executable string
 Note string
}

// Obsidian detects executable registration without starting the desktop or
// claiming that a running instance supports the CLI.
func Obsidian(home string) ObsidianStatus {
 out:=ObsidianStatus{Note:"CLI requer Obsidian desktop em execução; disponibilidade da sessão não testada."}
 if filepath.IsAbs(home){
  p:=filepath.Join(home,".local/bin/obsidian")
  if st,e:=os.Stat(p);e==nil&&st.Mode().IsRegular()&&st.Mode().Perm()&0111!=0{out.Registered=p}
 }
 if p,e:=exec.LookPath("obsidian");e==nil{out.Executable=p}
 return out
}
