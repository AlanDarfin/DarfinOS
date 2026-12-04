package suite

const ProfileID = "i3-compacto"
const ActionID = "desktop.i3.config"
type Action struct {
 ID, TitlePT, TitleEN, DescriptionPT, DescriptionEN, Example, Risk string
 Dependencies, Conflicts, Compatible []string
}
func Catalog() []Action {
 return []Action{{ID:ActionID,TitlePT:"Configuração i3 compacta",TitleEN:"Compact i3 configuration",DescriptionPT:"Aplica o preset existente de i3 sem instalar pacotes ou recarregar a sessão.",DescriptionEN:"Apply the existing i3 preset without installing packages or reloading the session.",Example:"darfinos native plan i3-compacto",Risk:"arquivo do usuário",Dependencies:[]string{"i3","i3status","dmenu_run","i3-sensible-terminal","chezmoi"},Conflicts:[]string{"dotfiles gerenciados por terceiros","configuração simbólica"},Compatible:[]string{"arch","cachyos"}}}
}
func Profile(id string) ([]string,bool) {if id==ProfileID{return []string{ActionID},true};return nil,false}
