package main

import (
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"

 "github.com/charmbracelet/lipgloss"
)

type uiPrefs struct { Theme string `json:"theme"`; Layout string `json:"layout"`; Icons string `json:"icons,omitempty"`; Background string `json:"background,omitempty"`; Art string `json:"art,omitempty"` }
type palette struct { accent,mutedColor,selection string; mono bool }
func paletteFor(theme string) palette {
 switch theme {
 case "breeze": return palette{"#3daee9","#a1a9b0","#31363b",false}
 case "gruvbox-light": return palette{"#9d0006","#665c54","#ebdbb2",false}
 case "mono": return palette{mono:true}
 case "darfinos": return palette{"#ffcb2e","#b0a99e","#40351d",false}
 default: return palette{"#fabd2f","#a89984","#3c3836",false}
 }
}
func (p palette) title() lipgloss.Style { s:=lipgloss.NewStyle().Bold(true); if !p.mono { s=s.Foreground(lipgloss.Color(p.accent)) }; return s }
func (p palette) muted() lipgloss.Style { s:=lipgloss.NewStyle(); if !p.mono { s=s.Foreground(lipgloss.Color(p.mutedColor)) }; return s }
func (p palette) selected() lipgloss.Style { s:=p.title(); if p.mono { return s.Reverse(true) }; return s.Background(lipgloss.Color(p.selection)) }
var themes=[]string{"gruvbox","darfinos","breeze","gruvbox-light","mono"}
var layouts=[]string{"auto","compact","standard"}
var iconModes=[]string{"nerd","ascii","off"}
func containsString(values []string,v string) bool { for _,s:=range values { if s==v { return true } }; return false }
func cycle(values []string,v string) string { for i,s:=range values { if s==v { return values[(i+1)%len(values)] } }; return values[0] }
func nextTheme(v string) string { return cycle(themes,v) }
func nextLayout(v string) string { return cycle(layouts,v) }
func (p uiPrefs) compact(w,h int) bool { return p.Layout=="compact" || w<55 || h<14 }
func prefsPath() (string,error) { dir,err:=os.UserConfigDir(); if err!=nil { return "",err }; return filepath.Join(dir,"darfinos-app","ui.json"),nil }
func loadPrefs() uiPrefs {
 p:=uiPrefs{Theme:"gruvbox",Layout:"auto",Icons:"nerd"}
 path,err:=prefsPath(); if err!=nil { return p }
 f,err:=os.Open(path); if err!=nil { return p }; defer f.Close()
 st,err:=f.Stat(); if err!=nil || !st.Mode().IsRegular() || st.Size()>4096 { return p }
 var saved uiPrefs
 if json.NewDecoder(f).Decode(&saved)==nil { if containsString(themes,saved.Theme) { p.Theme=saved.Theme }; if containsString(layouts,saved.Layout) { p.Layout=saved.Layout }; if containsString(iconModes,saved.Icons) { p.Icons=saved.Icons };if containsString([]string{"solid","terminal"},saved.Background){p.Background=saved.Background};if containsString([]string{"auto","off"},saved.Art){p.Art=saved.Art} }
 return p
}
func savePrefs(p uiPrefs) error {
 if p.Icons=="" { p.Icons="nerd" };if p.Background!=""&&!containsString([]string{"solid","terminal"},p.Background){return fmt.Errorf("fundo inválido")};if p.Art!=""&&!containsString([]string{"auto","off"},p.Art){return fmt.Errorf("arte inválida")}; if !containsString(themes,p.Theme) || !containsString(layouts,p.Layout) || !containsString(iconModes,p.Icons) { return fmt.Errorf("preferência inválida") }
 path,err:=prefsPath(); if err!=nil { return err }
 if err=os.MkdirAll(filepath.Dir(path),0700);err!=nil { return err }
 f,err:=os.CreateTemp(filepath.Dir(path),".ui-*"); if err!=nil { return err }
 defer os.Remove(f.Name())
 if err=json.NewEncoder(f).Encode(p);err!=nil { f.Close(); return err }
 if err=f.Sync();err!=nil { f.Close();return err }
 if err=f.Close();err!=nil { return err }
 return os.Rename(f.Name(),path)
}
func saveNotice(p uiPrefs) string { if err:=savePrefs(p);err!=nil { return "Preferência só nesta sessão: "+err.Error() }; return "Tema: "+p.Theme+" · Layout: "+p.Layout+" · Ícones: "+p.iconMode()+" · Fundo: "+defaultValue(p.Background,"solid")+" · Arte: "+defaultValue(p.Art,"auto") }
func defaultValue(v,d string)string{if v==""{return d};return v}
func uiCLI(args []string) int {
 p:=loadPrefs()
 if len(args)==0 { fmt.Printf("Tema: %s\nLayout: %s\nÍcones: %s\nFundo: %s\nArte: %s\n",p.Theme,p.Layout,p.iconMode(),defaultValue(p.Background,"solid"),defaultValue(p.Art,"auto")); return 0 }
 if len(args)!=2 { fmt.Fprintln(os.Stderr,"darfinos ui theme gruvbox|darfinos|breeze|gruvbox-light|mono; darfinos ui layout auto|compact|standard; darfinos ui icons nerd|ascii|off; darfinos ui background solid|terminal; darfinos ui art auto|off");return 2 }
 switch args[0] { case "theme": p.Theme=args[1]; case "layout": p.Layout=args[1]; case "background":p.Background=args[1];case "art":p.Art=args[1];case "icons": if !containsString(iconModes,args[1]) { fmt.Fprintln(os.Stderr,"Use nerd, ascii ou off."); return 2 }; p.Icons=args[1]; default: return 2 }
 if err:=savePrefs(p);err!=nil { fmt.Fprintln(os.Stderr,err);return 1 }; return 0
}
