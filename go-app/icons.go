package main
import "strings"

// Font Awesome glyphs from the Nerd Fonts private-use area, including OpenMono
// Nerd Font. No emoji or embedded font; the terminal controls its own font.
type iconPair struct { nerd, ascii string }
var uiIcons=map[string]iconPair{
 "bolt":{"\uf0e7","*"}, "home":{"\uf015","H"}, "check":{"\uf00c","+"},
 "performance":{"\uf0e4","^"}, "search":{"\uf002","?"}, "package":{"\uf1b2","P"},
 "download":{"\uf019","v"}, "history":{"\uf017","~"}, "terminal":{"\uf120",">"},
 "mobile":{"\uf10b","M"}, "keyboard":{"\uf11c","K"}, "desktop":{"\uf108","D"},
 "settings":{"\uf013","S"}, "palette":{"\uf1fc","T"}, "restore":{"\uf0e2","R"},
 "tools":{"\uf0ad","W"}, "lock":{"\uf023","-"}, "warning":{"\uf071","!"},
 "unknown":{"\uf059","?"}, "partial":{"\uf042","~"}, "pending":{"\uf10c","o"},
 "error":{"\uf00d","x"}, "running":{"\uf021","~"}, "clipboard":{"\uf0ea","L"},
 "unchecked":{"\uf096","[ ]"}, "checked":{"\uf046","[x]"},
}
func (p uiPrefs) iconMode() string {
 if containsString(iconModes,p.Icons) { return p.Icons }
 return "nerd"
}
func (p uiPrefs) iconPrefix(name string) string {
 if p.iconMode()=="off" {return ""}
 pair,ok:=uiIcons[name];if !ok{return ""}
 if p.iconMode()=="ascii" {return pair.ascii+" "}
 return pair.nerd+" "
}
func (p uiPrefs) cursorPrefix(selected bool) string {
 if !selected {return "  "};if p.iconMode()=="nerd" {return "› "};return "> "
}
func (p uiPrefs) selectionMark(selected,blocked bool) string {
 if p.iconMode()!="nerd" { if blocked{return "[-]"};if selected{return "[x]"};return "[ ]" }
 if blocked{return uiIcons["lock"].nerd};if selected{return uiIcons["checked"].nerd};return uiIcons["unchecked"].nerd
}
func kindIcon(kind string) string {
 if strings.HasPrefix(kind,"section:"){return strings.TrimPrefix(kind,"section:")};switch kind {case "native-packages","native-removal":return "package";case "workspace-native","darsh-status","darsh-launcher":return "terminal";case "workspace-obsidian":return "clipboard";case "labs":return "tools";case "services":return "settings";case "indie":return "package";case "desktop":return "desktop";case "setup":return "settings";case "mobile":return "mobile";case "recommended":return "check";case "performance":return "performance";case "styles":return "palette";case "runs":return "history";case "repository":return "search";case "workspace":return "terminal";default:return "download"}
}
func routeIcon(r route) string {
 if r.file=="" { if len(r.args)>0{return kindIcon(r.args[0])};return "download" }
 if len(r.args)==0{return "tools"}
 switch r.args[0] {case "darsh":return "terminal";case "obsidian-status":return "clipboard";case "doctor":return "home";case "status":return "search";case "--local":return "terminal";case "mobile-features":return "mobile";case "mobile-config":return "keyboard";case "mobile-home":return "home";case "x11":return "desktop";case "menu":return "settings";case "style-history":return "restore";case "maintenance":return "tools";default:return "tools"}
}
func statusIcon(status string) string {
 switch status {case "installed":return "check";case "partial":return "partial";case "blocked":return "lock";case "unknown":return "unknown";default:return "pending"}
}
func runIcon(status string) string {
 switch status {case "DONE","ALREADY":return "check";case "FAIL":return "error";case "RUN":return "running";case "SKIP":return "lock";default:return "pending"}
}
