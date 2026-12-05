package suite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func notebookFixture(t *testing.T) (Service, map[string][]byte) {
	t.Helper()
	s := fixture(t)
	prev := s.Detect
	s.Detect = func(ctx context.Context) Platform {
		p := prev(ctx)
		for _, a := range Catalog() {
			if a.ID == NotebookActionID {
				for _, dep := range a.Dependencies {
					p.Tools[dep] = true
				}
			}
		}
		return p
	}
	files := map[string][]byte{}
	for _, rel := range notebookPaths() {
		if rel != notebookSVG {
			files[rel] = []byte("proposed " + rel + "\n")
		}
	}
	s.notebookLoad = func(context.Context) (map[string][]byte, error) { return files, nil }
	s.notebookCheck = func(context.Context, map[string][]byte) error { return nil }
	return s, files
}

func putNotebookFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(content), mode); e != nil {
		t.Fatal(e)
	}
}
func requireNotebookFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	b, exists, m, e := readConfig(path)
	if e != nil || !exists || string(b) != content || m != uint32(mode) {
		t.Fatalf("%s: exists=%t body=%q mode=%o error=%v", path, exists, b, m, e)
	}
}

func TestNotebookScopedApplyUndoAndPortable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("native runner requires regular user")
	}
	s, files := notebookFixture(t)
	ctx := context.Background()
	entry, _ := s.notebookTarget(notebookEntry)
	bar, _ := s.notebookTarget(notebookDir + "polybar.ini")
	preferences := filepath.Join(s.Home, notebookDir, "preferences.conf")
	global := filepath.Join(s.Home, ".config/Kvantum/kvantum.kvconfig")
	putNotebookFile(t, entry, "original i3", 0640)
	putNotebookFile(t, bar, "original bar", 0644)
	putNotebookFile(t, preferences, "user preferences", 0600)
	putNotebookFile(t, global, "global selector", 0600)
	portable, e := Portable(NotebookProfileID)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := EncodePortable(portable)
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := DecodePortable(raw)
	if e != nil {
		t.Fatal(e)
	}
	p, e := ReviewPortable(ctx, s, decoded)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Files) != len(files) || p.Files[len(p.Files)-1].Path != notebookEntry {
		t.Fatal("entry not last")
	}
	if _, e = os.Stat(s.State); !os.IsNotExist(e) {
		t.Fatal("review created state")
	}
	runner := func(Event) {}
	var writes []string
	s.notebookWrite = func(path string, b []byte, m uint32, fp string, rm bool) error {
		writes = append(writes, path)
		return replaceFile(path, b, m, fp, rm)
	}
	if e = s.Run(ctx, p, runner); e != nil {
		t.Fatal(e)
	}
	if writes[len(writes)-1] != entry {
		t.Fatal("entry applied before resources")
	}
	requireNotebookFile(t, entry, string(files[notebookEntry]), 0640)
	requireNotebookFile(t, bar, string(files[notebookDir+"polybar.ini"]), 0644)
	rows, e := s.History()
	if e != nil || len(rows) != 1 || rows[0].Status != "success" {
		t.Fatal(rows, e)
	}
	undo, e := s.UndoPlan(ctx, rows[0].ID)
	if e != nil || undo.Files[0].Path != notebookEntry {
		t.Fatal(undo.Profile, e)
	}
	writes = nil
	if e = s.Run(ctx, undo, runner); e != nil {
		t.Fatal(e)
	}
	if writes[0] != entry {
		t.Fatal("resources restored before entry")
	}
	requireNotebookFile(t, entry, "original i3", 0640)
	requireNotebookFile(t, bar, "original bar", 0644)
	requireNotebookFile(t, preferences, "user preferences", 0600)
	requireNotebookFile(t, global, "global selector", 0600)
	helper, _ := s.notebookTarget(notebookDir + "session.sh")
	if _, e = os.Stat(helper); !os.IsNotExist(e) {
		t.Fatal("undo did not remove new file")
	}
}

func TestNotebookRollbackAfterRename(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("native runner requires regular user")
	}
	s, _ := notebookFixture(t)
	ctx := context.Background()
	entry, _ := s.notebookTarget(notebookEntry)
	first, _ := s.notebookTarget(notebookDir + "session.sh")
	second, _ := s.notebookTarget(notebookDir + "desktop.py")
	putNotebookFile(t, entry, "original i3", 0640)
	putNotebookFile(t, first, "original helper", 0644)
	p, e := s.Plan(ctx, NotebookProfileID)
	if e != nil {
		t.Fatal(e)
	}
	s.notebookWrite = func(path string, b []byte, m uint32, fp string, rm bool) error {
		if e := replaceFile(path, b, m, fp, rm); e != nil {
			return e
		}
		if path == second {
			return fmt.Errorf("simulated fsync failure after rename")
		}
		return nil
	}
	if e = s.Run(ctx, p, func(Event) {}); e == nil || !strings.Contains(e.Error(), "revertidas") {
		t.Fatal(e)
	}
	requireNotebookFile(t, entry, "original i3", 0640)
	requireNotebookFile(t, first, "original helper", 0644)
	if _, e = os.Stat(second); !os.IsNotExist(e) {
		t.Fatal("partial write was left behind")
	}
	rows, e := s.History()
	if e != nil || len(rows) != 1 || rows[0].Status != "rolled-back" {
		t.Fatal(rows, e)
	}
}

func TestNotebookRejectsUnsafeTargetsAndDrift(t *testing.T) {
	s, files := notebookFixture(t)
	ctx := context.Background()
	files[".config/Kvantum/kvantum.kvconfig"] = []byte("not allowed")
	if _, e := s.Plan(ctx, NotebookProfileID); e == nil {
		t.Fatal("accepted global file")
	}
	delete(files, ".config/Kvantum/kvantum.kvconfig")
	p, e := s.Plan(ctx, NotebookProfileID)
	if e != nil {
		t.Fatal(e)
	}
	bar, _ := s.notebookTarget(notebookDir + "polybar.ini")
	putNotebookFile(t, bar, "external change", 0600)
	if e = s.Run(ctx, p, func(Event) {}); e == nil {
		t.Fatal("accepted stale plan")
	}
	if e = os.Remove(bar); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(filepath.Join(s.Home, "other"), bar); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Plan(ctx, NotebookProfileID); e == nil {
		t.Fatal("accepted symlink")
	}
}

func TestNotebookJournalRecoversPartialCommitWithoutOverwritingDrift(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("native runner requires regular user")
	}
	s, _ := notebookFixture(t)
	ctx := context.Background()
	p, e := s.Plan(ctx, NotebookProfileID)
	if e != nil {
		t.Fatal(e)
	}
	const id = "20261205T121100.000000000Z"
	dir := filepath.Join(s.State, id)
	if e = os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e = saveRecord(dir, Record{ID: id, Profile: p.Profile, Target: p.Target, Status: "committing", Files: p.Files}); e != nil {
		t.Fatal(e)
	}
	f := p.Files[0]
	path, _ := s.notebookTarget(f.Path)
	putNotebookFile(t, path, "external content", 0600)
	if _, e = s.UndoPlan(ctx, id); e == nil {
		t.Fatal("overwrote external drift")
	}
	putNotebookFile(t, path, string(f.Content), 0600)
	undo, e := s.UndoPlan(ctx, id)
	if e != nil || len(undo.Files) != 1 {
		t.Fatal(len(undo.Files), e)
	}
	if e = s.Run(ctx, undo, func(Event) {}); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("partial journal was not recovered")
	}
}

func TestNotebookPackagedRendererMatchesTheNativeAllowlist(t *testing.T) {
	s, _ := notebookFixture(t)
	root, e := filepath.Abs(filepath.Join("..", "..", ".."))
	if e != nil {
		t.Fatal(e)
	}
	s.Root = root
	if _, e = os.Stat(filepath.Join(root, "darfinos_native_bridge.py")); e != nil {
		t.Fatal(e)
	}
	s.notebookLoad = nil
	s.notebookCheck = func(_ context.Context, files map[string][]byte) error {
		if !strings.Contains(string(files[notebookEntry]), "DarfinOS · i3 Notebook") || !strings.Contains(string(files[notebookDir+"polybar.ini"]), "height = 28px") {
			return fmt.Errorf("unexpected packaged presets")
		}
		return nil
	}
	p, e := s.Plan(context.Background(), NotebookProfileID)
	if e != nil || len(p.Files) < 30 {
		t.Fatal(len(p.Files), e)
	}
}
