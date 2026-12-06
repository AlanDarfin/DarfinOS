package suite

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"
)

func (s Service) starshipTemplate(ctx context.Context) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	path := filepath.Join(s.Root, "themes", "gruvbox-dark", "gruvbox-starship.toml")
	raw, exists, _, e := readConfig(path)
	if e != nil || !exists || len(raw) == 0 || len(raw) > 32*1024 {
		return nil, fmt.Errorf("template Starship indisponível ou inválido")
	}
	placeholder := []byte("{{ .accent }}")
	if bytes.Count(raw, placeholder) != 1 {
		return nil, fmt.Errorf("template Starship não reconhecido")
	}
	return bytes.Replace(raw, placeholder, []byte("#689d6a"), 1), nil
}

func validateStarship(ctx context.Context, b []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Parse the built-in TOML without executing Starship or any prompt module.
	script := "import sys,tomllib\np = tomllib.load(sys.stdin.buffer)\nassert 'custom' not in p and 'shell' not in p and isinstance(p.get('format'),str)"
	c := exec.CommandContext(ctx, "python3", "-I", "-c", script)
	c.Stdin = bytes.NewReader(b)
	if e := c.Run(); e != nil {
		return fmt.Errorf("template Starship rejeitado pelo validador TOML: %w", e)
	}
	return nil
}
