package transactions
import(
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "regexp"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)
type DiskJournal struct{Dir string}
var runID=regexp.MustCompile(`^[a-f0-9]{32}$`)
func NewJournal()(DiskJournal,error){
 state:=os.Getenv("XDG_STATE_HOME")
 if state==""{home,e:=os.UserHomeDir();if e!=nil{return DiskJournal{},e};state=filepath.Join(home,".local/state")}
 if !filepath.IsAbs(state){return DiskJournal{},fmt.Errorf("XDG_STATE_HOME inválido")}
 return DiskJournal{filepath.Join(state,"darfinos","transactions")},nil
}
func(j DiskJournal)Record(id,state string)error{
 if !runID.MatchString(id){return fmt.Errorf("ID de transação inválido")}
 switch state{case "prepared","cancelled","committing","uncertain","verified":default:return fmt.Errorf("estado inválido")}
 body,e:=json.Marshal(struct{Schema int; ID,State string; Time time.Time}{Schema,id,state,time.Now().UTC()});if e!=nil{return e}
 return suite.StorePrivateRecord(j.Dir,id+"-"+state+".json",body)
}
