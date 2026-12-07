package suite

import (
	"bytes"
	"strings"
	"testing"
)

func TestRenderSonicKvantumPreservesUnmanagedSettings(t *testing.T) {
	kde:=[]byte("[KDE]\nwidgetStyle=oxygen\nLookAndFeelPackage=keep-me\n[General]\nColorScheme=keep\n")
	selector:=[]byte("[General]\ntheme=KvDark\nother=preserve\n")
	base:=[]byte("[GeneralColors]\nhighlight.color=#ffffff\nlink.color=#ffffff\n[Other]\nuntouched=yes\n[%General]\ncomment=KvDark\n")
	svg:=[]byte("<svg><path fill=\"#303030\"/></svg>")
	got,err:=RenderSonicKvantum("#ffcb2e",kde,selector,base,svg)
	if err!=nil { t.Fatal(err) }
	if !bytes.Contains(got[SonicKDEGlobals],[]byte("widgetStyle=kvantum")) || !bytes.Contains(got[SonicKDEGlobals],[]byte("LookAndFeelPackage=keep-me")) || !bytes.Contains(got[SonicKDEGlobals],[]byte("ColorScheme=keep")) { t.Fatalf("KDE settings not preserved: %s",got[SonicKDEGlobals]) }
	if !bytes.Contains(got[SonicKvantumSelector],[]byte("theme=DarfinOSGold")) || !bytes.Contains(got[SonicKvantumSelector],[]byte("other=preserve")) { t.Fatalf("selector not preserved: %s",got[SonicKvantumSelector]) }
	if !bytes.Contains(got[SonicKvantumConfig],[]byte("highlight.color=#ffcb2e")) || !bytes.Contains(got[SonicKvantumConfig],[]byte("link.color=#ffcb2e")) || !bytes.Contains(got[SonicKvantumConfig],[]byte("untouched=yes")) { t.Fatalf("KvDark config wrong: %s",got[SonicKvantumConfig]) }
	if !bytes.Equal(got[SonicKvantumSVG],svg) { t.Fatal("upstream SVG should be copied unchanged") }
}

func TestRenderSonicKvantumRejectsAmbiguousINI(t *testing.T) {
	cases:=[]struct{name string; data []byte}{
		{"duplicate group",[]byte("[General]\ntheme=a\n[General]\ntheme=b\n")},
		{"nested group",[]byte("[General][KDE]\ntheme=a\n")},
		{"duplicate key",[]byte("[General]\ntheme=a\ntheme=b\n")},
	}
	for _,tc:=range cases { t.Run(tc.name,func(t *testing.T){
		_,err:=editFlatINI(tc.data,"General","theme","DarfinOSGold")
		if err==nil { t.Fatalf("accepted %s",tc.name) }
	}) }
}

func TestRenderSonicKvantumValidatesAccentAndBase(t *testing.T) {
	for _,accent:=range []string{"yellow","ffcb2e","#fff","#ffcb2e;exec"} {
		if _,err:=RenderSonicKvantum(accent,nil,nil,[]byte("x"),[]byte("x"));err==nil { t.Fatalf("accepted accent %q",accent) }
	}
	if _,err:=RenderSonicKvantum("#ffcb2e",nil,nil,nil,[]byte("svg"));err==nil { t.Fatal("accepted missing base config") }
	if _,err:=RenderSonicKvantum("#ffcb2e",nil,nil,[]byte("config"),nil);err==nil { t.Fatal("accepted missing base SVG") }
}

func TestEditFlatINIAddsGroupAndPreservesTrailingContent(t *testing.T) {
	got,err:=editFlatINI([]byte("; user comment"),"General","theme","DarfinOSGold")
	if err!=nil { t.Fatal(err) }
	if !strings.HasPrefix(string(got),"; user comment\n\n[General]\n") { t.Fatalf("unexpected output: %q",got) }
}
