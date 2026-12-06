package main
import("strings";"os/exec")
func dependencyReport()result{
 var b strings.Builder;b.WriteString("DEPENDÊNCIAS · consulta local\n\n")
 for _,row:=range [][3]string{{"python3","Backend atual","Obrigatório para funções legadas"},{"chafa","Arte do terminal","Opcional; fallback ASCII interno"},{"browsh","Navegador interativo no terminal","Opcional; requer Firefox"},{"firefox","Motor do Browsh","Necessário somente para Browsh"},{"eza","Listagem de arquivos","Opcional; aliases visuais no Darsh"},{"fzf","Busca interativa","Opcional; integração do Darsh"},{"chezmoi","Gerenciador de dotfiles","Opcional; temas internos independentes"},{"i3","Validação de preset i3","Apenas quando aplicar i3"},{"pacman","Consulta Arch","Necessário para pacotes Arch"},{"pkg","Consulta Termux","Apenas Termux"},{"git","Projetos no workspace","Opcional"},{"obsidian","Obsidian CLI","Opcional"}}{_,e:=exec.LookPath(row[0]);state:="disponível";if e!=nil{state="ausente"};b.WriteString(row[0]+" · "+state+"\n  "+row[1]+" · "+row[2]+"\n")}
 b.WriteString("\nNenhum pacote foi instalado ou alterado.")
 return result{text:b.String()}
}
