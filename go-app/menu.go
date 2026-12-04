package main

import (
 "strings"
 "github.com/charmbracelet/lipgloss"
)

type menuSection struct {title,icon string;items []route}
func sections(mobile bool)[]menuSection{
 module:=func(title,kind string)route{return route{title,"",[]string{kind},false}}
 report:=func(title,file string,args ...string)route{return route{title,file,args,false}}
 if mobile{return []menuSection{
  {"Termux e dispositivos","mobile",[]route{module("Perfis e ferramentas","mobile"),report("Recursos do Termux","darfinos_suite.py","mobile-features"),report("Bateria","darfinos_suite.py","mobile-device","battery"),report("Volume","darfinos_suite.py","mobile-device","volume"),report("Wi-Fi","darfinos_suite.py","mobile-device","wifi"),report("PRoot · inventário","darfinos_suite.py","proot","list"),report("Configuração do teclado · prévia","darfinos_suite.py","mobile-config"),report("Acesso ao armazenamento · prévia","darfinos_suite.py","storage-access")}},
  {"Pacotes e aplicativos","package",[]route{module("Pacotes locais","repository"),module("Indie · aplicativos","indie"),module("Presets de instalação","presets-all"),module("Perfis salvos","profiles-saved")}},
  {"Terminal e workspace","terminal",[]route{module("Workspace local","workspace-native"),module("Ferramentas de bolso","workspace"),module("Darsh · shell","darsh-status")}},
  {"Diagnóstico e manutenção","tools",[]route{report("Diagnóstico","darfinos_control.py","status","--json"),report("Auditoria de uso","darfinos_control.py","usage"),report("Manutenção","darfinos_control.py","maintenance","--json"),module("Histórico de instalação","runs")}},
 }}
 return []menuSection{
  {"Instalação e presets","download",[]route{module("Presets completos","presets-all"),module("Perfis salvos","profiles-saved"),module("Seleção manual de módulos","legacy-catalog"),{"i3 compacto · aplicar / recuperar","",nil,false},module("Ambientes desktop","desktop"),module("Perfis de sistema","setup"),module("Configurações recomendadas","recommended"),module("Histórico de instalação","runs")}},
  {"Pacotes e aplicativos","package",[]route{module("Repositórios · instalar / atualizar (prévia)","native-packages"),module("Remover pacotes (prévia)","native-removal"),module("Indie · aplicativos e ferramentas","indie"),module("DarfinOS Labs","labs"),report("Auditoria de uso","darfinos_control.py","usage")}},
  {"Aparência e desempenho","palette",[]route{module("Temas do sistema","styles"),module("Histórico e recuperação de temas","style-undo"),report("Chicago95 · prévia","darfinos_control.py","xfce-look"),module("Perfis de desempenho","performance")}},
  {"Terminal e workspace","terminal",[]route{module("Workspace · arquivos e projetos","workspace-native"),module("Darsh · DarfinOS Shell","darsh-status"),module("Ferramentas do workspace","workspace"),module("Obsidian CLI","workspace-obsidian")}},
  {"Sistema e serviços","settings",[]route{report("Visão geral do sistema","darfinos_suite.py","doctor"),report("Configuração do sistema","darfinos_suite.py","settings"),module("Serviços · inventário","services"),report("Diagnóstico","darfinos_control.py","status","--json")}},
  {"Manutenção e recuperação","tools",[]route{report("Manutenção","darfinos_control.py","maintenance","--json"),report("Auditoria de uso","darfinos_control.py","usage"),module("Histórico de instalação","runs"),module("Recuperação de temas","style-undo"),module("Recuperação i3","native-history")}},
 }
}
func sectionRoutes(mobile bool)[]route{out:=[]route{};for _,s:=range sections(mobile){out=append(out,route{s.title,"",[]string{"section:"+s.icon},false})};return out}
func paintSurface(view string,w,h int,p uiPrefs)string{
 if w<1||h<1||p.Background=="terminal"||p.Theme=="mono"{return view}
 colors:=map[string][2]string{"gruvbox":{"#282828","#ebdbb2"},"darfinos":{"#191919","#f2e5c4"},"breeze":{"#232629","#eff0f1"},"gruvbox-light":{"#fbf1c7","#3c3836"}}
 pair,ok:=colors[p.Theme];if !ok{pair=colors["gruvbox"]}
 style:=lipgloss.NewStyle().Background(lipgloss.Color(pair[0])).Foreground(lipgloss.Color(pair[1])).Width(w).MaxWidth(w)
 lines:=strings.Split(view,"\n");if len(lines)>h{return view}
 for len(lines)<h{lines=append(lines,"")};for i,line:=range lines{lines[i]=style.Render(line)}
 // Do not insert extra rows before footer (mouse coordinates remain stable).
 return strings.Join(lines,"\n")
}
