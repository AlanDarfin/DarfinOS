package suite
import(
 "fmt"
 "path/filepath"
 "regexp"
)
var recordName=regexp.MustCompile(`^[a-f0-9]{32}-[a-z-]{1,24}\.json$`)
// StorePrivateRecord uses the descriptor-relative writer and private directory
// guard already used for the native preset. Each state event is immutable.
func StorePrivateRecord(dir,name string,body []byte)error{
 if !recordName.MatchString(name)||len(body)>16384{return fmt.Errorf("registro inválido")}
 lock,e:=acquireState(dir);if e!=nil{return e};defer lock.Close()
 return replaceFile(filepath.Join(dir,name),body,0600,"absent",false)
}
