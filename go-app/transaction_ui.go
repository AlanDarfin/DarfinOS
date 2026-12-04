package main

import (
 "context"
 "errors"
 "fmt"
 "strings"
 "time"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/packages"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/transactions"
 tea "github.com/charmbracelet/bubbletea"
)

type transactionPrepared struct {pending transactions.Pending; err error}
type transactionFinished struct {out transactions.Outcome; err error}
type transactionCancelled struct {err error}
type transactionMessage struct {event *transactions.Event;finished *transactionFinished}
type transactionStream struct {msg transactionMessage; ch <-chan transactionMessage; closed bool}
type transactionPanel struct {
 width,height,offset int
 prefs uiPrefs
 phase,notice string
 pending transactions.Pending
 review transactions.Review
 cancelPrepare context.CancelFunc
 events []transactions.Event
 runner *transactions.Runner
 challenge *transactions.ChoiceChallenge
 requirements []transactions.ProviderRequirement
 choices []transactions.ProviderSelection
 candidate int
}
func beginTransaction(r *transactions.Runner,plan packages.Plan,w,h int,prefs uiPrefs)(transactionPanel,tea.Cmd){
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second)
 p:=transactionPanel{width:w,height:h,prefs:prefs,phase:"preparing",runner:r,notice:"Preparando transação; nenhum commit iniciado.",cancelPrepare:cancel}
 return p,func()tea.Msg{defer cancel();q,e:=r.Prepare(ctx,plan);return transactionPrepared{q,e}}
}
func readTransaction(ch <-chan transactionMessage)tea.Cmd{return func()tea.Msg{m,ok:=<-ch;return transactionStream{m,ch,!ok}}}
func (p transactionPanel) execute()tea.Cmd{
 q,token:=p.pending,p.review.Token
 return func()tea.Msg{
  ch:=make(chan transactionMessage,32)
  go func(){defer close(ch);out,e:=q.Apply(context.Background(),token,func(v transactions.Event){ch<-transactionMessage{event:&v}});ch<-transactionMessage{finished:&transactionFinished{out,e}}}()
  return readTransaction(ch)()
 }
}
func (p transactionPanel) page()int{return max(1,p.height-4)}
func (p transactionPanel) body()string{
 switch p.phase{
 case "providers":
  q:=p.requirements[len(p.choices)];var b strings.Builder
  fmt.Fprintf(&b,"ESCOLHA DE PROVEDOR %d/%d\nDependência: %s\nSelecione explicitamente a origem e versão.\n",len(p.choices)+1,len(p.requirements),q.Dependency)
  c:=q.Candidates[p.candidate];fmt.Fprintf(&b,"\nCandidato %d/%d\n> %s/%s\nVersão: %s\n",p.candidate+1,len(q.Candidates),c.Repository,c.Name,c.Version);return b.String()
 case "preparing":return "Aguardando preparação. Esc solicita cancelamento."
 case "review","preview-only":
  var b strings.Builder
  if p.phase=="preview-only"{fmt.Fprintf(&b,"PRÉVIA RESOLVIDA · %s\n%d alterações resolvidas\nSessão liberada; execução indisponível.\n",p.review.Prepared.Mode,len(p.review.Prepared.Changes))}else{fmt.Fprintf(&b,"REVISÃO FINAL · %s\nExpira: %s\n%d alterações resolvidas\n",p.review.Prepared.Mode,p.review.Expires.Local().Format("15:04:05"),len(p.review.Prepared.Changes))}
  for _,c:=range p.review.Prepared.Changes{old,next:=c.Before,c.After;if old==""{old="ausente"};if next==""{next="remover"};fmt.Fprintf(&b,"\n%s/%s\n  %s → %s\n",c.Repository,c.Name,old,next)}
  for _,s:=range p.review.Prepared.Providers{fmt.Fprintf(&b,"\nProvedor de %s:\n  %s/%s · %s\n",s.Dependency,s.Repository,s.Name,s.Version)}
  for _,n:=range p.review.Prepared.Notices{fmt.Fprintf(&b,"\nAviso: %s\n",n)}
  if p.phase=="preview-only"{b.WriteString("\nNenhum commit autorizado. Esc retorna.")}else{b.WriteString("\nSem rollback automático. Confirme somente se concordar com todas as alterações.")}
  return b.String()
 case "cancelling":return "Liberando sessão. Aguarde o encerramento."
 case "committing","result":
  var b strings.Builder
  for _,v:=range p.events{fmt.Fprintf(&b,"%d%% %s · %s\n",v.Progress,v.Kind,v.Message)}
  b.WriteString("\n"+p.notice);return b.String()
 }
 return ""
}
func (p transactionPanel) lines()[]string{return model{width:max(1,p.width),output:safeText(p.body())}.lines()}
func (p transactionPanel) bottom()int{return max(0,len(p.lines())-p.page())}
func (p transactionPanel) update(msg tea.Msg)(transactionPanel,tea.Cmd,bool){
 switch v:=msg.(type){
 case tea.WindowSizeMsg:p.width,p.height=v.Width,v.Height;p.offset=min(p.offset,p.bottom())
 case transactionPrepared:
  if p.cancelPrepare!=nil{p.cancelPrepare();p.cancelPrepare=nil}
  var preview *transactions.ResolvedPreview
  if errors.As(v.err,&preview)&&v.pending==nil&&p.phase!="cancelling"{p.review=transactions.Review{Prepared:preview.Plan};p.phase="preview-only";p.notice="Prévia somente leitura; execução indisponível.";p.offset=0;return p,nil,false}
  var challenge *transactions.ChoiceChallenge
  if errors.As(v.err,&challenge)&&p.phase!="cancelling"&&v.pending==nil{p.challenge=challenge;p.requirements=challenge.Requirements();p.choices=nil;p.candidate=0;p.offset=0;p.phase="providers";p.notice="Nenhum commit iniciado. Enter seleciona o provedor.";return p,nil,false}
  if v.err!=nil||v.pending==nil{p.phase="result";p.notice="Preparação não concluída; nenhuma execução iniciada.";if v.err!=nil{p.notice+=" "+transactions.SafeDiagnostic(v.err)};return p,nil,false}
  p.pending=v.pending
  if p.phase=="cancelling"{return p,func()tea.Msg{return transactionCancelled{v.pending.Cancel()}},false}
  p.review=v.pending.Review();p.phase="review";p.notice="Leia as alterações; A confirma ao final.";p.offset=0
 case transactionCancelled:
  p.pending=nil;p.phase="result";p.offset=0;p.notice="Cancelado antes do commit."
  if v.err!=nil{p.notice="Falha ao liberar sessão; novas transações podem estar bloqueadas."}
 case transactionStream:
  if v.closed{if p.phase=="committing"{p.phase="result";p.notice="Resultado não confirmado; consulte o histórico."};return p,nil,false}
  if v.msg.event!=nil{if len(p.events)>=128{p.events=p.events[1:]};p.events=append(p.events,*v.msg.event);p.offset=p.bottom()}
  if f:=v.msg.finished;f!=nil{p.phase="result";p.pending=nil;p.notice="Resultado: "+f.out.State;if f.err!=nil{p.notice+=" · "+transactions.SafeDiagnostic(f.err)};if f.out.Recovery!=""{p.notice+=" · "+f.out.Recovery};p.offset=p.bottom()}
  return p,readTransaction(v.ch),false
 case tea.MouseMsg:
  if v.Button==tea.MouseButtonWheelUp{p.offset=max(0,p.offset-3)}
  if v.Button==tea.MouseButtonWheelDown{p.offset=min(p.bottom(),p.offset+3)}
 case tea.KeyMsg:
  k:=v.String()
  if k=="esc"||k=="q"||k=="ctrl+c"{
   switch p.phase{
   case "preparing":if p.cancelPrepare!=nil{p.cancelPrepare()};p.phase="cancelling";return p,nil,false
   case "providers":p.phase="result";p.challenge=nil;p.notice="Escolha cancelada; nenhuma transação iniciada.";p.offset=0;return p,nil,false
   case "review":p.phase="cancelling";q:=p.pending;return p,func()tea.Msg{return transactionCancelled{q.Cancel()}},false
   case "result","preview-only":return p,nil,true
   default:p.notice="Operação ativa; não encerre durante o commit.";return p,nil,false
   }
  }
  if p.phase=="providers"&&p.width>=24&&p.height>=6{
   q:=p.requirements[len(p.choices)]
   switch k{case "up","k":p.candidate=max(0,p.candidate-1);p.offset=0;case "down","j":p.candidate=min(len(q.Candidates)-1,p.candidate+1);p.offset=0;case "pgup":p.offset=max(0,p.offset-p.page());case "pgdown":p.offset=min(p.bottom(),p.offset+p.page());case "end":p.offset=p.bottom();case "home":p.offset=0;case "enter":
    if p.offset<p.bottom(){p.notice="Leia o candidato até o final (End).";return p,nil,false}
    if time.Now().After(p.challenge.Expires()){p.phase="result";p.notice="Escolha expirada; refaça a prévia.";return p,nil,false}
    c:=q.Candidates[p.candidate];p.choices=append(p.choices,transactions.ProviderSelection{Dependency:q.Dependency,Repository:c.Repository,Name:c.Name,Version:c.Version});p.candidate=0;p.offset=0
    if len(p.choices)==len(p.requirements){ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);p.cancelPrepare=cancel;p.phase="preparing";p.notice="Revalidando provedores e inventário...";r,challenge,choices:=p.runner,p.challenge,append([]transactions.ProviderSelection(nil),p.choices...);return p,func()tea.Msg{defer cancel();q,e:=r.PrepareChosen(ctx,challenge,choices);return transactionPrepared{q,e}},false}
    return p,nil,false
   };return p,nil,false
  }
  switch k{case "up","k":p.offset=max(0,p.offset-1);case "down","j":p.offset=min(p.bottom(),p.offset+1);case "pgup":p.offset=max(0,p.offset-p.page());case "pgdown":p.offset=min(p.bottom(),p.offset+p.page());case "home":p.offset=0;case "end":p.offset=p.bottom()}
  if k=="a"&&p.phase=="review"&&p.pending!=nil&&p.width>=24&&p.height>=6{
   if p.offset<p.bottom(){p.notice="Leia até o final antes de confirmar.";return p,nil,false}
   if time.Now().After(p.review.Expires){p.phase="cancelling";q:=p.pending;return p,func()tea.Msg{return transactionCancelled{q.Cancel()}},false}
   p.phase="committing";p.offset=0;p.notice="Commit solicitado; não interrompa.";return p,p.execute(),false
  }
 }
 return p,nil,false
}
func (p transactionPanel) view()string{
 w:=max(1,p.width);pal:=paletteFor(p.prefs.Theme);var b strings.Builder
 b.WriteString(pal.title().Render(fit("DarfinOS | Transação",w))+"\n")
 if p.width<24||p.height<6{return b.String()+fit("Amplie o terminal",w)}
 lines:=p.lines();start:=min(p.offset,p.bottom());for _,line:=range lines[start:min(len(lines),start+p.page())]{b.WriteString(fit(line,w)+"\n")}
 b.WriteString(pal.muted().Render(fit(safeText(p.notice),w))+"\n")
 footer:="Esc cancelar · ↑↓ rolar";switch p.phase{case "providers":footer="↑↓ escolha · End · Enter · Esc";case "review":footer="A confirmar · End final · Esc";case "committing","cancelling":footer="Operação ativa · ↑↓ rolar";case "result","preview-only":footer="Esc voltar · ↑↓ rolar"}
 b.WriteString(pal.muted().Render(fit(footer,w)));return b.String()
}
