package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode/utf8"
)

var noteTitle = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _-]{0,79}$`)

// NotePreview describes a single controlled note write. Nothing is written
// until WriteNote is called with the same preview.
type NotePreview struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Bytes   int    `json:"bytes"`
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
}

// PreviewNote validates a destination under HOME and returns the exact file
// that would be created. Existing files are never overwritten.
func PreviewNote(home, dir, title, body string) NotePreview {
	p := NotePreview{Title: title, Bytes: len(body)}
	absHome, err := filepath.Abs(home)
	if err != nil {
		p.Reason = "HOME inválido"
		return p
	}
	if !noteTitle.MatchString(title) {
		p.Reason = "Título inválido (use letras, números, _, - e espaço)"
		return p
	}
	if len(body) > 16*1024 || !utf8.ValidString(body) || strings.ContainsRune(body, 0) {
		p.Reason = "Conteúdo inválido ou acima de 16 KiB"
		return p
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		p.Reason = "Diretório inválido"
		return p
	}
	rel, err := filepath.Rel(absHome, absDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || rel == "." {
		p.Reason = "O destino precisa estar dentro do HOME, mas não no HOME raiz"
		return p
	}
	if strings.Split(rel, string(os.PathSeparator))[0] == ".git" {
		p.Reason = "Diretório .git não é permitido"
		return p
	}
	current := absHome
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		current = filepath.Join(current, part)
		if st, err := os.Lstat(current); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			p.Reason = "Caminho com link simbólico ou diretório ausente"
			return p
		}
	}
	target := filepath.Join(absDir, title+".md")
	if _, err := os.Lstat(target); err == nil || !errors.Is(err, os.ErrNotExist) {
		p.Reason = "Arquivo já existe; nenhuma substituição é feita"
		return p
	}
	p.Path, p.Allowed = target, true
	return p
}

// WriteNote performs the previewed write with O_EXCL and private permissions.
func WriteNote(home, dir, title, body string) (string, error) {
	p := PreviewNote(home, dir, title, body)
	if !p.Allowed {
		return "", fmt.Errorf("%s", p.Reason)
	}
	f, err := os.OpenFile(p.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err = f.WriteString(body); err != nil {
		_ = os.Remove(p.Path)
		return "", err
	}
	return p.Path, nil
}
