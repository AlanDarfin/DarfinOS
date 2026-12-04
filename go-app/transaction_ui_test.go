package main
import(
 "context"
 "strings"
 "testing"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/transactions"
 tea "github.com/charmbracelet/bubbletea"
)
type panelWorker struct{session *panelSession;err error}
type panelSession struct{prepared transactions.Prepared;commits,closes int}
func(w panelWorker)Prepare(context.Context,transactions.Request)(transactions.Session,error){if w.err!=nil{return nil,w.err};return w.session,nil}
func(s *panelSession)Prepared()transactions.Prepared{return s.prepared}
func(s *panelSession)Commit(context.Context,func(transactions.Event))error{s.commits++;return nil}
func(s *panelSession)Verify(context.Context)error{return nil}
func(s *panelSession)Close()error{s.closes++;return nil}
type panelJournal struct{}
func(panelJournal)Record(string,string)error{return nil}
func panelFixture()(*panelSession,packages.Plan){
 p:=packages.Plan{Schema:1,Mode:packages.Remove,Targets:[]string{"fixture"},Snapshot:strings.Repeat("a",64)}
 return &panelSession{prepared:transactions.Prepared{Schema:1,Mode:p.Mode,Snapshot:p.Snapshot,Complete:true,Changes:[]transactions.Change{{Name:"fixture",Repository:"local",Before:"1-1"}}}},p
}
func TestSecondReview(t *testing.T){
 s,plan:=panelFixture();r:=transactions.New(panelWorker{session:s},panelJournal{})
 m:=newModules(".",36,10);m.kind="native-removal";m.busy=false;m.txRunner=r;m.plan=&modulePlan{Native:&plan,Denied:"preview"}
 m,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd==nil{t.Fatal("prepare missing")}
 m,_,_=m.update(cmd());if m.tx==nil||m.tx.phase!="review"||s.commits!=0{t.Fatal("missing second review")}
 if !strings.Contains(m.tx.body(),"local/fixture"){t.Fatal(m.tx.body())}
 m,cmd,_=m.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd!=nil||s.commits!=0{t.Fatal("enter committed")}
 m,_,_=m.update(tea.WindowSizeMsg{Width:12,Height:4})
 m,cmd,_=m.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'a'}});if cmd!=nil{t.Fatal("hidden confirmation")}
 m,_,_=m.update(tea.WindowSizeMsg{Width:36,Height:10})
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyEnd})
 m,cmd,_=m.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'a'}});if cmd==nil||m.tx.phase!="committing"{t.Fatal("missing commit")}
 m,quit,closed:=m.update(tea.KeyMsg{Type:tea.KeyEsc});if quit!=nil||closed{t.Fatal("exit during commit")}
 for cmd!=nil{m,cmd,_=m.update(cmd())}
 if m.tx.phase!="result"||s.commits!=1||s.closes!=1{t.Fatal(m.tx.view(),s)}
}
func TestSecondReviewCancel(t *testing.T){
 s,plan:=panelFixture();p,cmd:=beginTransaction(transactions.New(panelWorker{session:s},panelJournal{}),plan,40,12,uiPrefs{Theme:"mono",Icons:"ascii"})
 p,_,_=p.update(cmd());p,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEsc});p,_,_=p.update(cmd())
 if p.phase!="result"||s.commits!=0||s.closes!=1{t.Fatal(p.phase,s)}
}
func TestSecondReviewPermission(t *testing.T){
 _,plan:=panelFixture();p,cmd:=beginTransaction(transactions.New(panelWorker{err:transactions.ErrPermission},panelJournal{}),plan,40,12,uiPrefs{})
 p,_,_=p.update(cmd());if p.phase!="result"||!strings.Contains(p.notice,"autorização"){t.Fatal(p.notice)}
}
func TestProductionRemainsBlocked(t *testing.T){
 _,plan:=panelFixture();m:=newModules(".",40,12);m.kind="native-removal";m.busy=false;m.plan=&modulePlan{Native:&plan,Denied:"blocked"}
 next,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd!=nil||next.tx!=nil||next.notice!="blocked"{t.Fatal(next.notice)}
}

type panelChoiceWorker struct {s *panelSession}
func(w panelChoiceWorker)Prepare(_ context.Context,r transactions.Request)(transactions.Session,error){
 if len(r.Providers)==0{return nil,&transactions.ProviderRequired{Snapshot:r.Snapshot,Requirements:[]transactions.ProviderRequirement{{Dependency:"virtual>=1",Candidates:[]transactions.ProviderCandidate{{Repository:"extra",Name:"provider-a",Version:"1-1"},{Repository:"extra",Name:"provider-b",Version:"2-1"}}}}}}
 w.s.prepared.Providers=r.Providers
 for _,p:=range r.Providers{w.s.prepared.Changes=append(w.s.prepared.Changes,transactions.Change{Name:p.Name,Repository:p.Repository,After:p.Version})}
 return w.s,nil
}
func TestProviderPanel(t *testing.T){
 s,plan:=panelFixture();plan.Mode=packages.Install;plan.Targets=[]string{"extra/demo"};s.prepared.Mode=plan.Mode;s.prepared.Changes=[]transactions.Change{{Name:"demo",Repository:"extra",After:"1-1"}}
 p,cmd:=beginTransaction(transactions.New(panelChoiceWorker{s},panelJournal{}),plan,36,10,uiPrefs{})
 p,_,_=p.update(cmd());if p.phase!="providers"||s.commits!=0{t.Fatal(p.phase)}
 p,_,_=p.update(tea.KeyMsg{Type:tea.KeyDown});if !strings.Contains(p.body(),"provider-b"){t.Fatal(p.body())}
 p,_,_=p.update(tea.WindowSizeMsg{Width:12,Height:4});p,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd!=nil||len(p.choices)!=0{t.Fatal("hidden selection")}
 p,_,_=p.update(tea.WindowSizeMsg{Width:36,Height:10});p,_,_=p.update(tea.KeyMsg{Type:tea.KeyEnd})
 p,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd==nil||p.phase!="preparing"{t.Fatal(p.phase,p.notice)}
 p,_,_=p.update(cmd());if p.phase!="review"||!strings.Contains(p.body(),"provider-b")||s.commits!=0{t.Fatal(p.body())}
 p,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEsc});p,_,_=p.update(cmd());if s.commits!=0||s.closes!=1{t.Fatal(s)}
}

type previewPanelWorker struct{p transactions.Prepared}
func(w previewPanelWorker)Prepare(context.Context,transactions.Request)(transactions.Session,error){return nil,&transactions.ResolvedPreview{Plan:w.p}}
func TestResolvedPreviewCannotCommit(t *testing.T){
 s,plan:=panelFixture()
 p,cmd:=beginTransaction(transactions.New(previewPanelWorker{s.prepared},panelJournal{}),plan,36,10,uiPrefs{})
 p,_,_=p.update(cmd())
 if p.phase!="preview-only"||p.pending!=nil||!strings.Contains(p.body(),"PRÉVIA RESOLVIDA"){t.Fatal(p.phase,p.body())}
 p,_,_=p.update(tea.KeyMsg{Type:tea.KeyEnd})
 p,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'a'}})
 if cmd!=nil||p.phase!="preview-only"{t.Fatal("read-only preview offered commit")}
 _,_,closed:=p.update(tea.KeyMsg{Type:tea.KeyEsc});if !closed{t.Fatal("cannot leave preview")}
}
