package suite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const notebookEntry = ".config/i3/config"
const notebookDir = ".config/darfinos/i3-notebook/"
const notebookTheme = ".themes/DarfinOS-Notebook/"
const notebookSVG = notebookTheme + "Kvantum/DarfinOS-Notebook.svg"

// Only these packaged targets can be written or restored. The desktop entry is
// published last and restored first. Global preferences are not in this list.
func notebookPaths() []string {
	out := []string{}
	for _, name := range []string{"session.sh", "desktop.py", "panel.py", "media.py", "windows.py", "switcher.py", "settings.py", "mouse.py", "flatpak.py", "tray.py", "rofi.rasi", "dunstrc", "status.toml", "polybar.ini", "wallpaper.svg", "fastfetch.jsonc", "logo.png", "appearance/gtk-3.0/settings.ini", "appearance/gtk-4.0/settings.ini", "appearance/Trolltech.conf", "appearance/Kvantum/kvantum.kvconfig", "appearance/kdeglobals", "appearance/share/color-schemes/DarfinOSNotebook.colors", "appearance/dolphinrc"} {
		out = append(out, notebookDir+name)
	}
	for _, name := range []string{"index.theme", "gtk-3.0/gtk.css", "gtk-2.0/gtkrc", "gtk-4.0/gtk.css", "Kvantum/DarfinOS-Notebook.kvconfig"} {
		out = append(out, notebookTheme+name)
	}
	return append(out, notebookSVG, notebookEntry)
}

type FileChange struct {
	Path, Before, After   string
	BeforeMode, AfterMode uint32
	Content               []byte `json:"-"`
}

func (s Service) notebookTarget(rel string) (string, error) {
	if !slices.Contains(notebookPaths(), rel) {
		return "", fmt.Errorf("destino Notebook não permitido: %q", rel)
	}
	_, e := s.profileTarget(ProfileID)
	if e != nil {
		return "", e
	}
	return filepath.Join(s.Home, filepath.FromSlash(rel)), nil
}

func (s Service) loadNotebook(ctx context.Context) (map[string][]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var response struct {
		Schema int
		Action string
		Files  map[string][]byte
	}
	raw, e := command(ctx, 4*maxConfig, "python3", "-B", filepath.Join(s.Root, "darfinos_native_bridge.py"), "--protocol", "1", "template.i3-notebook")
	if e != nil {
		return nil, e
	}
	if e = json.Unmarshal(raw, &response); e != nil || response.Schema != 1 || response.Action != "template.i3-notebook" {
		return nil, fmt.Errorf("resposta do renderizador Notebook inválida")
	}
	return response.Files, nil
}

func checkNotebook(ctx context.Context, files map[string][]byte) error {
	dir, e := os.MkdirTemp("", "darfinos-notebook-check-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "config")
	if e = os.WriteFile(path, files[notebookEntry], 0600); e != nil {
		return e
	}
	// Check the bundled i3 config without reading the caller's preferences include.
	prefs := filepath.Join(dir, notebookDir, "preferences.conf")
	if e = os.MkdirAll(filepath.Dir(prefs), 0700); e != nil {
		return e
	}
	if e = os.WriteFile(prefs, nil, 0600); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "i3", "-C", "-c", path)
	c.Env = append(os.Environ(), "HOME="+dir, "XDG_CONFIG_HOME="+filepath.Join(dir, ".config"))
	c.Stdout = &bounded{max: 8192}
	c.Stderr = &bounded{max: 8192}
	if e = c.Run(); e != nil {
		return fmt.Errorf("i3 rejeitou a configuração Notebook empacotada: %w", e)
	}
	return nil
}

func (s Service) notebookPlan(ctx context.Context, platform Platform) (Plan, error) {
	load, check := s.notebookLoad, s.notebookCheck
	if load == nil {
		load = s.loadNotebook
	}
	if check == nil {
		check = checkNotebook
	}
	target, e := s.notebookTarget(notebookEntry)
	if e != nil {
		return Plan{}, e
	}
	files, e := load(ctx)
	if e != nil {
		return Plan{}, e
	}
	for rel := range files {
		if !slices.Contains(notebookPaths(), rel) {
			return Plan{}, fmt.Errorf("arquivo Notebook inesperado: %q", rel)
		}
	}
	p := Plan{Schema: 1, Profile: NotebookProfileID, Action: NotebookActionID, Target: target, Origin: "presets locais i3 Notebook", Risk: "substitui arquivos locais do i3/tema; não recarrega a sessão", Recovery: "cópia de cada arquivo, reversão do conjunto pelo histórico", Platform: platform}
	for _, rel := range notebookPaths() {
		body, ok := files[rel]
		if !ok && rel == notebookSVG {
			continue
		}
		if !ok || len(body) == 0 || len(body) > maxConfig {
			return Plan{}, fmt.Errorf("recurso Notebook ausente ou inválido: %s", rel)
		}
		path, e := s.notebookTarget(rel)
		if e != nil {
			return Plan{}, e
		}
		old, exists, mode, e := readConfig(path)
		if e != nil {
			return Plan{}, fmt.Errorf("%s: %w", rel, e)
		}
		p.Files = append(p.Files, FileChange{Path: rel, Before: fingerprint(old, exists), After: hash(body), BeforeMode: mode, AfterMode: mode, Content: body})
	}
	if e = check(ctx, files); e != nil {
		return Plan{}, e
	}
	p.Token = seal(p)
	return p, nil
}

func notebookBackup(dir string, index int) string {
	return filepath.Join(dir, fmt.Sprintf("file-%02d", index))
}
func fileMatches(body []byte, exists bool, mode uint32, hash string, wantMode uint32) bool {
	return fingerprint(body, exists) == hash && (!exists || mode == wantMode)
}
func changedFile(f FileChange) bool { return f.Before != f.After || f.BeforeMode != f.AfterMode }

func (s Service) notebookUndo(platform Platform, r Record) (Plan, error) {
	target, e := s.notebookTarget(notebookEntry)
	if e != nil || r.Target != target || len(r.Files) == 0 || len(r.Files) > len(notebookPaths()) {
		return Plan{}, fmt.Errorf("registro Notebook incompatível")
	}
	p := Plan{Schema: 1, Profile: NotebookProfileID, Action: NotebookActionID, Target: target, Origin: "backup privado " + r.ID, Risk: "restaura arquivos do conjunto, sem recarregar a sessão", Recovery: "os arquivos revertidos também recebem backup", Platform: platform, UndoID: r.ID}
	seen := map[string]bool{}
	for i := len(r.Files) - 1; i >= 0; i-- {
		f := r.Files[i]
		if seen[f.Path] {
			return Plan{}, fmt.Errorf("arquivo repetido no registro")
		}
		seen[f.Path] = true
		path, e := s.notebookTarget(f.Path)
		if e != nil {
			return Plan{}, e
		}
		cur, exists, mode, e := readConfig(path)
		if e != nil {
			return Plan{}, e
		}
		if fileMatches(cur, exists, mode, f.Before, f.BeforeMode) {
			continue
		}
		if !fileMatches(cur, exists, mode, f.After, f.AfterMode) {
			return Plan{}, fmt.Errorf("%s mudou depois da operação; nada será sobrescrito", f.Path)
		}
		var content []byte
		if f.Before != "absent" {
			var ok bool
			content, ok, _, e = readConfig(notebookBackup(filepath.Join(s.State, r.ID), i))
			if e != nil || !ok || hash(content) != f.Before || f.BeforeMode > 0777 {
				return Plan{}, fmt.Errorf("backup inválido: %s", f.Path)
			}
		}
		p.Files = append(p.Files, FileChange{Path: f.Path, Before: f.After, After: f.Before, BeforeMode: f.AfterMode, AfterMode: f.BeforeMode, Content: content})
	}
	// Repair/undo always restores i3's previous entry before removing its assets.
	// Reapplying an undo restores assets first (reverse of the stored sequence).
	p.Token = seal(p)
	return p, nil
}

func (s Service) runNotebook(ctx context.Context, p Plan, emit func(Event), id *string) (err error) {
	if !slices.ContainsFunc(p.Files, changedFile) {
		emit(Event{Kind: "success", Message: "Nada a mudar.", Progress: 100, Final: true})
		return nil
	}
	lock, e := acquireState(s.State)
	if e != nil {
		return e
	}
	defer lock.Close()
	var old [][]byte
	var changes []FileChange
	for _, f := range p.Files {
		path, e := s.notebookTarget(f.Path)
		if e != nil {
			return e
		}
		b, ok, mode, e := readConfig(path)
		if e != nil {
			return e
		}
		if !fileMatches(b, ok, mode, f.Before, f.BeforeMode) {
			return fmt.Errorf("%s mudou antes da escrita", f.Path)
		}
		if changedFile(f) {
			changes = append(changes, f)
			old = append(old, b)
		}
	}
	if len(changes) == 0 {
		emit(Event{Kind: "success", Message: "Nada a mudar.", Progress: 100, Final: true})
		return nil
	}
	*id = time.Now().UTC().Format("20060102T150405.000000000Z")
	dir := filepath.Join(s.State, *id)
	if e = os.Mkdir(dir, 0700); e != nil {
		return e
	}
	for i, f := range changes {
		if f.Before != "absent" {
			if e = atomicFile(notebookBackup(dir, i), old[i], 0600); e != nil {
				return e
			}
		}
	}
	r := Record{ID: *id, Profile: p.Profile, Target: p.Target, Status: "prepared", Started: time.Now().UTC(), UndoID: p.UndoID, Files: changes}
	if e = saveRecord(dir, r); e != nil {
		return e
	}
	update := func(status, detail string) error {
		r.Status = status
		r.Detail = detail
		r.Events = append(r.Events, Event{Kind: status, Message: detail, RunID: *id})
		return saveRecord(dir, r)
	}
	emit(Event{Kind: "progress", Message: "Backups do conjunto registrados; último ponto seguro de cancelamento", RunID: *id, Progress: 45})
	if e = ctx.Err(); e != nil {
		_ = update("cancelled", "Nenhum arquivo de configuração alterado.")
		return e
	}
	if e = update("committing", "Escrita dos arquivos iniciada."); e != nil {
		return e
	}
	emit(Event{Kind: "step", Message: "Aplicando o conjunto; cancelamento não interrompe a escrita", RunID: *id, Progress: 65})
	write := s.notebookWrite
	if write == nil {
		write = replaceFile
	}
	applied := 0
	defer func() {
		if err == nil {
			return
		}
		var failures []error
		for i := applied - 1; i >= 0; i-- {
			f := changes[i]
			path, _ := s.notebookTarget(f.Path)
			b, ok, mode, e := readConfig(path)
			if e == nil && fileMatches(b, ok, mode, f.Before, f.BeforeMode) {
				continue
			}
			if e == nil && !fileMatches(b, ok, mode, f.After, f.AfterMode) {
				e = fmt.Errorf("estado divergiu")
			}
			if e == nil {
				e = replaceFile(path, old[i], f.BeforeMode, f.After, f.Before == "absent")
			}
			if e != nil {
				failures = append(failures, fmt.Errorf("%s: %w", f.Path, e))
				// Preserve ordering if the desktop entry could not be restored, or
				// if a failed undo cannot restore a prerequisite before the entry.
				break
			}
		}
		if len(failures) > 0 {
			_ = update("error", "Reversão incompleta; as cópias foram preservadas.")
			err = fmt.Errorf("%v; reversão incompleta; registro %s: %w", err, *id, errors.Join(failures...))
		} else {
			_ = update("rolled-back", "Nenhuma alteração do conjunto permaneceu nos arquivos.")
			err = fmt.Errorf("%v; alterações do conjunto revertidas (registro %s)", err, *id)
		}
	}()
	for i, f := range changes {
		path, _ := s.notebookTarget(f.Path)
		b, ok, mode, e := readConfig(path)
		if e != nil {
			return e
		}
		if !fileMatches(b, ok, mode, f.Before, f.BeforeMode) {
			return fmt.Errorf("%s mudou durante a aplicação", f.Path)
		}
		applied = i + 1 // replaceFile can fail after rename/unlink (e.g. directory fsync).
		if e = write(path, f.Content, f.AfterMode, f.Before, f.After == "absent"); e != nil {
			return fmt.Errorf("%s: %w", f.Path, e)
		}
	}
	emit(Event{Kind: "progress", Message: "Verificando arquivos do conjunto", RunID: *id, Progress: 85})
	for _, f := range changes {
		path, _ := s.notebookTarget(f.Path)
		b, ok, mode, e := readConfig(path)
		if e != nil {
			return e
		}
		if !fileMatches(b, ok, mode, f.After, f.AfterMode) {
			return fmt.Errorf("verificação falhou: %s", f.Path)
		}
	}
	if e = update("success", "Arquivos verificados; sessão não recarregada."); e != nil {
		return e
	}
	emit(Event{Kind: "success", Message: "i3 Notebook verificado. A sessão atual não foi recarregada.", RunID: *id, Progress: 100, Final: true})
	return nil
}

// NotebookPreview lists every approved file and the exact before/after hashes.
// Do not dump shell escape sequences, binary assets or backup contents here.
func NotebookPreview(files []FileChange) string {
	var b strings.Builder
	if len(files) == 0 {
		return "Nenhum arquivo precisa ser restaurado."
	}
	for _, f := range files {
		state := "substituir"
		switch {
		case !changedFile(f):
			state = "manter"
		case f.After == "absent":
			state = "remover"
		case f.Before == "absent":
			state = "criar"
		}
		fmt.Fprintf(&b, "%s · %s\nAntes: %s (%04o)\nDepois: %s (%04o)\n", state, f.Path, f.Before, f.BeforeMode, f.After, f.AfterMode)
	}
	return strings.TrimSpace(b.String())
}
