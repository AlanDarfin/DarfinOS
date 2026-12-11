package main
import ("testing";"strings";"unicode/utf8";tea "github.com/charmbracelet/bubbletea")
func TestReadableTermuxOverview(t *testing.T){
 raw:=`{"environment":{"distribution":"termux","init":"android","arch":"aarch64","guest":false},"checks":{"kernel":"6.6.118\n","disk":"Filesystem Size Used Avail Use% Mounted on\n/dev/block/dm-64 222G 108G 113G 49% /data/user/0\n","memory":"total used free shared buff/cache available\nMem: 7.5Gi 4.2Gi 301Mi 20Mi 3.2Gi 3.3Gi\nSwap: 8.0Gi 1.7Gi 6.3Gi\n"}}`
 s:=formatReport(route{args:[]string{"doctor"}},raw)
 for _,want:=range []string{"Termux (Android)","aarch64","Livre: 113G","RAM total: 7.5Gi","Disponível: 3.3Gi"}{if !strings.Contains(s,want){t.Fatal(want,s)}}
 if strings.Contains(s,`"environment"`)||strings.Contains(s,`\n`){t.Fatal("raw JSON",s)}
}
func TestReadableTermuxStatus(t *testing.T){
 s:=formatReport(route{args:[]string{"status"}},`{"distribution":"termux","platform":"Android","root":false,"package_manager":"pkg / dpkg","packages_installed":123,"free_home_gib":113.26,"last_run":{"state":"INCOMPLETE"},"tools":{"pacman":false,"pkg":true},"profiles":["preset-termux"]}`)
 for _,want:=range []string{"Termux (Android)","123","113.26 GiB","Incompleta","pkg: Sim","preset-termux"}{if !strings.Contains(s,want){t.Fatal(want,s)}}
 if strings.Contains(s,"pacman"){t.Fatal("host-only tool",s)}
}
func TestCompleteInstallerFirst(t *testing.T){
 r:=routes(false)[0];if r.interactive || r.file!="" || len(r.args)!=0{t.Fatal(r)}
 for _,r:=range routes(true){if r.file==""&&(len(r.args)==0||r.args[0]=="legacy-catalog"||r.args[0]=="desktop"||r.args[0]=="setup"){t.Fatal("host modules on Android",r)}}
}
func TestReportHeading(t *testing.T){
 m:=model{width:50,height:15,viewing:true,reportTitle:"Diagnóstico",output:"SISTEMA"}
 if !strings.Contains(m.View(),"Diagnóstico"){t.Fatal(m.View())}
 next,_:=m.Update(tea.KeyMsg{Type:tea.KeyEsc});if next.(model).viewing{t.Fatal("cannot return")}
}

func TestTrimReportPreservesUTF8Boundary(t *testing.T) {
	value := strings.Repeat("a", 1199) + "ç" + "fim"
	got := trimReport(value)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected truncation marker, got suffix %q", got[len(got)-min(8, len(got)):])
	}
	if !utf8.ValidString(got) {
		t.Fatal("trimReport returned malformed UTF-8")
	}
	if len(got) > 1203 {
		t.Fatalf("trimmed report exceeds byte budget with marker: %d", len(got))
	}
}
