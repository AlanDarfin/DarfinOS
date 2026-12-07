package main
import ("testing";"strings";"github.com/charmbracelet/lipgloss")
func TestArtSafe(t *testing.T){
 if safeArt("\x1b[38;5;220m▄\x1b[0m")==""{t.Fatal("valid SGR rejected")}
 for _,s:=range []string{"\x1b]52;c;AAAA\x07","\x1b[2J","a\r","\x00"}{if safeArt(s)!=""{t.Fatal("unsafe",s)}}
}
func TestArtResponsive(t *testing.T){
 m:=model{width:100,height:24,items:routes(false),art:"▄",prefs:uiPrefs{Theme:"gruvbox"}}
 if !m.showArt()||!strings.Contains(m.View(),"▄"){t.Fatal("banner missing")}
 for _,line:=range strings.Split(m.View(),"\n"){if lipgloss.Width(line)>m.width{t.Fatal("width",line)}}
 m.width=40;if m.showArt()||strings.Contains(m.View(),"▄"){t.Fatal("art in compact mode")}
}

func TestArtBackendStatusIsVisible(t *testing.T) {
	m := model{width: 100, height: 24, grouped: true, section: -1, items: sectionRoutes(false), prefs: uiPrefs{Theme: "gruvbox"}}
	next, _ := m.Update(artMsg{text: "▄", small: "▄", chafa: true})
	if !strings.Contains(next.(model).contextPane(32), "CHAFA") {
		t.Fatal("Chafa backend status should be visible in the context pane")
	}
	next, _ = m.Update(artMsg{text: "#", small: "#", chafa: false})
	if !strings.Contains(next.(model).contextPane(32), "ASCII") {
		t.Fatal("ASCII fallback status should be visible in the context pane")
	}
}

func TestMissingChafa(t *testing.T){t.Setenv("PATH",t.TempDir());msg:=loadArt(".")();if msg.(artMsg).text!=""{t.Fatal("expected no-art fallback")}}

func TestTermuxAlwaysUsesCompactBanner(t *testing.T) {
	m := model{
		width: 72, height: 20, mobile: true, grouped: true, section: -1,
		items: sectionRoutes(true), art: "LARGE-BANNER",
		smallArt: "compact-1\ncompact-2\ncompact-3\ncompact-4",
		prefs: uiPrefs{Theme: "gruvbox"},
	}
	if m.showArt() {
		t.Fatal("Termux must not render the desktop-sized banner")
	}
	if !m.showSmallArt() {
		t.Fatal("compact Termux banner should be visible")
	}
	view := m.View()
	if strings.Contains(view, "LARGE-BANNER") || !strings.Contains(view, "compact-1") {
		t.Fatalf("wrong banner variant: %q", view)
	}
	m.width, m.height = 32, 12
	if !m.showSmallArt() {
		t.Fatal("compact banner should fit a narrow, short mobile viewport")
	}
	m.height = 10
	if m.showSmallArt() {
		t.Fatal("banner should hide when the viewport is too short")
	}
}
