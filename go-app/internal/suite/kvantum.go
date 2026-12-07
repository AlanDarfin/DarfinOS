package suite

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

const (
	SonicKDEGlobals = ".config/kdeglobals"
	SonicKvantumSelector = ".config/Kvantum/kvantum.kvconfig"
	SonicKvantumConfig = ".config/Kvantum/DarfinOSGold/DarfinOSGold.kvconfig"
	SonicKvantumSVG = ".config/Kvantum/DarfinOSGold/DarfinOSGold.svg"
)

var hexAccent = regexp.MustCompile("^#[0-9a-fA-F]{6}$")

// RenderSonicKvantum builds the four-file SonicDE Kvantum profile without
// touching the filesystem. Existing user settings outside the managed keys
// are preserved; the upstream KvDark SVG is copied byte-for-byte.
func RenderSonicKvantum(accent string, kde, selector, baseConfig, baseSVG []byte) (map[string][]byte, error) {
	if !hexAccent.MatchString(accent) {
		return nil, fmt.Errorf("cor inválida: use #RRGGBB")
	}
	if len(baseConfig) == 0 || len(baseSVG) == 0 {
		return nil, fmt.Errorf("tema base KvDark ausente ou vazio")
	}
	if len(baseConfig) > maxConfig || len(baseSVG) > maxConfig*8 {
		return nil, fmt.Errorf("tema base KvDark excede o limite")
	}
	kdeOut, err := editFlatINI(kde, "KDE", "widgetStyle", "kvantum")
	if err != nil { return nil, err }
	selectorOut, err := editFlatINI(selector, "General", "theme", "DarfinOSGold")
	if err != nil { return nil, err }
	config := baseConfig
	for _, pair := range [][3]string{
		{"GeneralColors", "highlight.color", accent},
		{"GeneralColors", "link.color", accent},
		{"%General", "comment", "DarfinOSGold (based on KvDark by Tsu Jan)"},
	} {
		config, err = editFlatINI(config, pair[0], pair[1], pair[2])
		if err != nil { return nil, err }
	}
	return map[string][]byte{
		SonicKDEGlobals: kdeOut,
		SonicKvantumSelector: selectorOut,
		SonicKvantumConfig: config,
		SonicKvantumSVG: append([]byte(nil), baseSVG...),
	}, nil
}

// editFlatINI changes one key in one flat INI group and rejects ambiguous
// duplicate groups, nested groups and duplicate keys instead of guessing.
func editFlatINI(data []byte, group, key, value string) ([]byte, error) {
	text := string(data)
	lines := strings.SplitAfter(text, "\n")
	header := "[" + group + "]"
	headers := []int{}
	for i, line := range lines {
		if strings.TrimSpace(line) == header { headers = append(headers, i) }
		if strings.HasPrefix(strings.TrimSpace(line), header+"[") {
			return nil, fmt.Errorf("grupo protegido ou não plano: %s", group)
		}
	}
	if len(headers) > 1 { return nil, fmt.Errorf("grupo duplicado: %s", group) }
	if len(headers) == 0 {
		if text != "" && !strings.HasSuffix(text, "\n") { text += "\n" }
		return []byte(text + "\n" + header + "\n" + key + "=" + value + "\n"), nil
	}
	start := headers[0]+1
	end := len(lines)
	for i:=start;i<len(lines);i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") { end=i; break }
	}
	keyPrefix := regexp.MustCompile("^\\s*" + regexp.QuoteMeta(key) + "(?:\\s*=|\\[)")
	matches:=[]int{}
	for i:=start;i<end;i++ { if keyPrefix.MatchString(lines[i]) { matches=append(matches,i) } }
	if len(matches)>1 { return nil, fmt.Errorf("chave duplicada: %s/%s",group,key) }
	if len(matches)==1 {
		lines[matches[0]]=key+"="+value+"\n"
	} else {
		if end>0 && !strings.HasSuffix(lines[end-1],"\n") { lines[end-1]+="\n" }
		lines=append(lines,nil)
		copy(lines[end+1:],lines[end:])
		lines[end]=key+"="+value+"\n"
	}
	var out bytes.Buffer
	for _,line:=range lines { out.WriteString(line) }
	return out.Bytes(),nil
}
