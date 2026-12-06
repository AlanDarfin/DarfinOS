package suite

import (
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "regexp"
 "time"
)
type Record struct { ID, Profile, Target, Before, After, Status, Detail string; Mode uint32; Started time.Time; UndoID string; Events []Event; Files []FileChange `json:",omitempty"` }
var validID=regexp.MustCompile(`^[0-9]{8}T[0-9]{6}\.[0-9]{9}Z$`)
func (s Service) readRecord(id string)(Record,error){
 var r Record;if !validID.MatchString(id){return r,fmt.Errorf("ID inválido")}
 path:=filepath.Join(s.State,id,"record.json");b,_,_,e:=readConfig(path);if e!=nil{return r,e};e=json.Unmarshal(b,&r);if e!=nil||r.ID!=id{return r,fmt.Errorf("registro inválido")};return r,nil
}
func saveRecord(dir string,r Record)error{b,e:=json.MarshalIndent(r,"","  ");if e!=nil{return e};return atomicFile(filepath.Join(dir,"record.json"),b,0600)}
func (s Service) History()([]Record,error){
 entries,e:=os.ReadDir(s.State);if os.IsNotExist(e){return nil,nil};if e!=nil{return nil,e}
 var out []Record;for i:=len(entries)-1;i>=0&&len(out)<100;i--{if r,e:=s.readRecord(entries[i].Name());e==nil{out=append(out,r)}};return out,nil
}
