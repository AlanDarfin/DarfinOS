package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoThemePaletteFixedArgvAndParsing(t *testing.T) {
	home := t.TempDir()
	image := filepath.Join(home, "wall.png")
	if err := os.WriteFile(image, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	look := func(name string) (string, error) {
		if name != "matugen" {
			t.Fatalf("unexpected tool: %s", name)
		}
		return "/usr/bin/matugen", nil
	}
	var used []string
	run := func(ctx context.Context, argv []string) ([]byte, error) {
		used = append(used, argv...)
		if ctx.Err() != nil {
			t.Fatal("deadline")
		}
		return []byte(`{"colors":{"dark":{"primary":"#fabd2f","secondary":"#83a598","background":{"color":"#282828"},"on_background":"#ebdbb2"}}}`), nil
	}
	colors, err := buildThemePalette(image, look, run)
	if err != nil {
		t.Fatal(err)
	}
	if colors["primary"] != "#fabd2f" || colors["background"] != "#282828" || colors["on_background"] != "#ebdbb2" {
		t.Fatalf("colors: %+v", colors)
	}
	joined := strings.Join(used, " ")
	for _, want := range []string{"--config", "image", "--json", "hex", "--dry-run", "--source-color-index"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %q", want, joined)
		}
	}
	if strings.Contains(joined, ";") || strings.Contains(joined, "sh -c") {
		t.Fatal("shell interpolation")
	}
}

func TestGoThemePaletteRefusesMissingToolAndInvalidImage(t *testing.T) {
	home := t.TempDir()
	missing := func(string) (string, error) { return "", os.ErrNotExist }
	run := func(context.Context, []string) ([]byte, error) { t.Fatal("no process expected"); return nil, nil }
	if _, err := buildThemePalette(filepath.Join(home, "x.png"), missing, run); err == nil {
		t.Fatal("missing matugen accepted")
	}
	look := func(string) (string, error) { return "/usr/bin/matugen", nil }
	if _, err := buildThemePalette(filepath.Join(home, "absent.png"), look, run); err == nil {
		t.Fatal("absent image accepted")
	}
	link := filepath.Join(home, "link.png")
	if err := os.Symlink("/etc/passwd", link); err != nil {
		t.Fatal(err)
	}
	if _, err := buildThemePalette(link, look, run); err == nil {
		t.Fatal("symlink image accepted")
	}
	if _, err := buildThemePalette(filepath.Join(home, "ok.png"), look,
		func(context.Context, []string) ([]byte, error) { return []byte("not json"), nil }); err == nil {
		t.Fatal("invalid matugen output accepted")
	}
}
