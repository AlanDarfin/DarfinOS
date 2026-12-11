package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoSonicPreviewIsReadOnly(t *testing.T) {
	home := t.TempDir()
	base := t.TempDir()
	config := "[%General]\ncomment=upstream\n\n[GeneralColors]\nhighlight.color=#c3c3c3\nlink.color=#2EB8E6\n"
	svg := "<svg><rect id='slider-normal' fill='#303641'/></svg>"
	files := map[string][]byte{
		filepath.Join(base, "KvDark.kvconfig"): []byte(config),
		filepath.Join(base, "KvDark.svg"):      []byte(svg),
	}
	read := func(path string) ([]byte, error) {
		if data, ok := files[path]; ok {
			return data, nil
		}
		return nil, os.ErrNotExist
	}
	plan, err := buildSonicPreviewPlan(home, base, []string{"sonicde-kvantum"}, read)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Token == "" || plan.Denied == "" || len(plan.Commands) != 0 {
		t.Fatalf("plan: %+v", plan)
	}
	if !strings.Contains(plan.Warnings["sonicde-kvantum"], ".config/Kvantum/DarfinOSGold/DarfinOSGold.svg") {
		t.Fatalf("missing file list: %+v", plan.Warnings)
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("preview wrote to HOME: %v %+v", err, entries)
	}
	if _, err := buildSonicPreviewPlan(home, base, []string{"gruvbox-dark"}, read); err == nil {
		t.Fatal("wrong profile accepted")
	}
}
