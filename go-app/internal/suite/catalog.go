package suite

const ProfileID = "i3-compacto"
const ActionID = "desktop.i3.config"
const StarshipProfileID = "terminal-gruvbox"
const StarshipActionID = "terminal.starship.config"
const NotebookProfileID = "i3-notebook"
const NotebookActionID = "desktop.i3.notebook"
const WorkstationProfileID = "workstation-1995"
const WorkstationActionID = "desktop.windowmaker.style"
type Action struct {
 ID, TitlePT, TitleEN, DescriptionPT, DescriptionEN, Example, Risk string
 Dependencies, Conflicts, Compatible []string
}
func Catalog() []Action {
 return []Action{{ID:ActionID,TitlePT:"Configuração i3 compacta",TitleEN:"Compact i3 configuration",DescriptionPT:"Aplica o preset existente de i3 sem instalar pacotes ou recarregar a sessão.",DescriptionEN:"Apply the existing i3 preset without installing packages or reloading the session.",Example:"darfinos native plan i3-compacto",Risk:"arquivo do usuário",Dependencies:[]string{"i3","i3status","dmenu_run","i3-sensible-terminal"},Conflicts:[]string{"dotfiles gerenciados por terceiros","configuração simbólica"},Compatible:[]string{"arch","cachyos"}},
 {ID:StarshipActionID,TitlePT:"Terminal Gruvbox · Starship",TitleEN:"Gruvbox terminal · Starship",
  DescriptionPT:"Configura o prompt Starship sem editar Fish, Bash ou o shell padrão.",
  DescriptionEN:"Configure the Starship prompt without editing Fish, Bash, or the login shell.",
  Example:"darfinos native plan terminal-gruvbox",Risk:"arquivo do usuário",
  Dependencies:[]string{"starship","python3"},Conflicts:[]string{"dotfiles gerenciados por terceiros","STARSHIP_CONFIG personalizado"},
  Compatible:[]string{"arch","cachyos"}},
 {ID:NotebookActionID,TitlePT:"i3 Notebook · 720p",TitleEN:"i3 Notebook · 720p",
  DescriptionPT:"Prepara i3, Polybar e os arquivos do tema local do preset.",
  DescriptionEN:"Prepare i3, Polybar and the preset’s local theme files.",
  Example:"darfinos native plan i3-notebook",Risk:"grupo de arquivos do usuário",
  Dependencies:[]string{"i3","polybar","polybar-msg","rofi","dunst","xterm","python3","i3status-rs","xdotool","feh"},
  Conflicts:[]string{"configuração simbólica","XDG_CONFIG_HOME personalizado"},Compatible:[]string{"arch","cachyos"}},
 {ID:WorkstationActionID,TitlePT:"Workstation 1995 · Window Maker",TitleEN:"Workstation 1995 · Window Maker",
  DescriptionPT:"Aplica somente o arquivo de estilo do Window Maker; não altera tema GTK, Qt ou painel.",
  DescriptionEN:"Apply only the Window Maker style file; do not change GTK, Qt, or panel settings.",
  Example:"darfinos native plan workstation-1995",Risk:"arquivo do usuário",
  Dependencies:[]string{"wmaker"},Conflicts:[]string{"dotfiles gerenciados por terceiros","arquivo de estilo simbólico"},
  Compatible:[]string{"arch","cachyos"}}}
}
func Profile(id string) ([]string,bool) {switch id{case ProfileID:return []string{ActionID},true;case StarshipProfileID:return []string{StarshipActionID},true;case NotebookProfileID:return []string{NotebookActionID},true;case WorkstationProfileID:return []string{WorkstationActionID},true};return nil,false}
