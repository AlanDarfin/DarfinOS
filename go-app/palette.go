package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

var paletteHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// buildThemePalette is the Go-native equivalent of theme_palette(). It invokes
// matugen (lab_matugen) with a fixed argv and a private temporary config; no
// Python, no shell and no other executable is accepted from the UI.
func buildThemePalette(image string, look func(string) (string, error), run func(ctx context.Context, argv []string) ([]byte, error)) (map[string]any, error) {
	tool, err := look("matugen")
	if err != nil {
		return nil, fmt.Errorf("instale lab_matugen para gerar a paleta")
	}
	abs, err := filepath.Abs(image)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("informe um arquivo de imagem regular")
	}
	tmp, err := os.MkdirTemp("", "darfinos-matugen-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	config := filepath.Join(tmp, "config.toml")
	if err := os.WriteFile(config, []byte("[config]\n[templates]\n"), 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	raw, err := run(ctx, []string{tool, "--config", config, "image", abs,
		"--json", "hex", "--dry-run", "--source-color-index", "0"})
	if err != nil {
		return nil, fmt.Errorf("matugen não conseguiu ler a imagem: %v", err)
	}
	var payload struct {
		Colors map[string]json.RawMessage `json:"colors"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("resposta matugen inválida: %v", err)
	}
	dark := payload.Colors["dark"]
	colors := map[string]any{}
	darkPayload := payload.Colors
	if len(dark) > 0 && dark[0] == '{' {
		var nested map[string]json.RawMessage
		if json.Unmarshal(dark, &nested) == nil {
			darkPayload = nested
		}
	}
	for _, key := range []string{"primary", "secondary", "background", "on_background"} {
		value := paletteColor(darkPayload[key])
		if value != "" {
			colors[key] = value
		}
	}
	if colors["primary"] == nil {
		return nil, fmt.Errorf("matugen não retornou uma cor de destaque válida")
	}
	return colors, nil
}

func paletteColor(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		if paletteHex.MatchString(text) {
			return text
		}
		return ""
	}
	var nested map[string]json.RawMessage
	if json.Unmarshal(raw, &nested) != nil {
		return ""
	}
	for _, key := range []string{"color", "hex", "dark", "light"} {
		if value := paletteColor(nested[key]); value != "" {
			return value
		}
	}
	return ""
}

func hostPalette(image string) (map[string]any, error) {
	return buildThemePalette(image, exec.LookPath,
		func(ctx context.Context, argv []string) ([]byte, error) {
			return exec.CommandContext(ctx, argv[0], argv[1:]...).Output()
		})
}
