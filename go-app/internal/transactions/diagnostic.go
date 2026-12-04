package transactions
import("context";"errors";"fmt";"io";"os/exec")
type Diagnostic struct{Stage,Code string}
var diagnostics=map[string]string{
 "startup/root-forbidden":"laboratório exige usuário comum",
 "startup/start-failed":"não foi possível iniciar o worker",
 "startup/invalid-argument":"argumentos inválidos",
 "prepare/invalid-message":"mensagem inválida",
 "prepare/prepare-eof":"worker encerrou antes da revisão",
 "prepare/prepare-timeout":"prazo de preparação excedido",
 "prepare/prepare-cancelled":"preparação cancelada",
 "prepare/database-busy":"base de pacotes ocupada",
 "prepare/prepare-failed":"preparação não concluída",
 "review/invalid-message":"mensagem de revisão inválida",
 "review/review-expired":"revisão expirada",
 "review/review-changed":"inventário ou revisão mudou",
 "commit/commit-failed":"falha durante commit; verifique o estado",
 "commit/commit-unconfirmed":"resultado do commit não comprovado; verifique o estado",
 "verify/verify-failed":"verificação do resultado falhou",
 "release/release-failed":"liberação não comprovada; novas transações bloqueadas",
}
func validDiagnostic(d *Diagnostic)bool{return d!=nil&&diagnostics[d.Stage+"/"+d.Code]!=""}
func(d *Diagnostic)Error()string{if !validDiagnostic(d){return "diagnóstico inválido"};return fmt.Sprintf("[%s/%s] %s",d.Stage,d.Code,diagnostics[d.Stage+"/"+d.Code])}
func(d *Diagnostic)Is(target error)bool{switch d.Code{case "database-busy":return target==ErrBusy;case "invalid-message","invalid-argument","review-expired","review-changed":return target==ErrReview;case "prepare-timeout":return target==context.DeadlineExceeded;case "prepare-cancelled":return target==context.Canceled;case "prepare-eof":return target==io.ErrUnexpectedEOF};return false}
func diagnostic(stage,code string)*Diagnostic{return &Diagnostic{stage,code}}
func prepareContext(e error)*Diagnostic{if errors.Is(e,context.DeadlineExceeded){return diagnostic("prepare","prepare-timeout")};return diagnostic("prepare","prepare-cancelled")}
func startupExit(e error)*Diagnostic{var x *exec.ExitError;if errors.As(e,&x){switch x.ExitCode(){case 10:return diagnostic("startup","root-forbidden");case 11:return diagnostic("startup","invalid-argument")}};return nil}
func SafeDiagnostic(e error)string{if e==nil{return ""};var d *Diagnostic;if errors.As(e,&d)&&validDiagnostic(d){return d.Error()};for _,known:=range []error{ErrBusy,ErrPermission,ErrUnavailable,ErrReview,context.Canceled,context.DeadlineExceeded}{if errors.Is(e,known){return known.Error()}};return "Falha transacional; consulte o diagnóstico local."}
