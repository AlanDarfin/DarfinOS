package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNotePreviewAndWrite(t *testing.T) {
	home := t.TempDir()
	vault := filepath.Join(home, "notes")
	if err := os.Mkdir(vault, 0o700); err != nil {
		t.Fatal(err)
	}
	p := PreviewNote(home, vault, "Minha nota", "# Titulo\n\nTexto\n")
	if !p.Allowed || p.Path != filepath.Join(vault, "Minha nota.md") {
		t.Fatalf("preview: %+v", p)
	}
	path, err := WriteNote(home, vault, "Minha nota", "# Titulo\n\nTexto\n")
	if err != nil || path != p.Path {
		t.Fatalf("write: %q %v", path, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "# Titulo\n\nTexto\n" {
		t.Fatalf("content: %q %v", raw, err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode: %v %v", st, err)
	}
	if again := PreviewNote(home, vault, "Minha nota", "x"); again.Allowed || !strings.Contains(again.Reason, "existe") {
		t.Fatalf("overwrite allowed: %+v", again)
	}
}

func TestNoteRejectsEscapesAndSymlinks(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "vault"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{outside, filepath.Join(home, "link"), home} {
		if p := PreviewNote(home, dir, "ok", "corpo"); p.Allowed {
			t.Fatalf("allowed unsafe dir %s: %+v", dir, p)
		}
	}
	for _, title := range []string{"../escape", "a/b", "", strings.Repeat("x", 100)} {
		if p := PreviewNote(home, filepath.Join(home, "vault"), title, "corpo"); p.Allowed {
			t.Fatalf("allowed unsafe title %q", title)
		}
	}
}
