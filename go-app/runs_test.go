package main

import (
	"github.com/AlanDarfin/DarfinOS/go-app/internal/install"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadRunJournal(t *testing.T) {
	dir := t.TempDir()
	name := "run-20261204T010000000000Z.json"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"schema":1,"state":"RUNNING","selected":["base","fonts"],"statuses":{"base":"DONE","fonts":"RUN"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	names, err := readRuns(dir)
	if err != nil || len(names) != 1 {
		t.Fatal(names, err)
	}
	r, err := readRun(dir, name)
	if err != nil {
		t.Fatal(err)
	}
	m := runMonitor{width: 40, height: 10, record: r}
	if !strings.Contains(m.view(), "1/2") {
		t.Fatal(m.view())
	}
	if _, err := readRun(dir, "../secret"); err == nil {
		t.Fatal("traversal")
	}
}

func TestRunMonitorConsumesLiveContract(t *testing.T) {
	m := newRunMonitor(48, 14, uiPrefs{})
	feed := func(line string) {
		e, ok := install.Parse(line)
		if !ok {
			return // unknown lines must be ignored, not treated as failures
		}
		next, _, exit := m.update(installEventMsg{id: m.id, event: e})
		if exit {
			t.Fatal("unexpected exit")
		}
		m = next
	}
	for _, line := range []string{"STEP_START:base", "STEP_ALREADY:i3", "PKG:pacman:git curl", "PROMPT_CONFIRM:n:Continuar?", "STEP_DONE:base", "estranho"} {
		feed(line)
	}
	view := m.view()
	if !m.live || !strings.Contains(view, "AO VIVO") || !strings.Contains(view, "ALREADY i3") || !strings.Contains(view, "Continuar?") || !strings.Contains(view, "2 pacotes") {
		t.Fatalf("live view:\n%s", view)
	}
	if m.liveState.Statuses["base"] != "DONE" || m.liveState.Done() != 2 || m.liveState.Failed() != 0 {
		t.Fatalf("state: %+v", m.liveState)
	}
	// Journal snapshots must not overwrite a live run.
	snapshot := runSnapshot{id: m.id, names: []string{"run-x"}, record: runRecord{State: "RUNNING", Selected: []string{"old"}, Statuses: map[string]string{"old": "RUN"}}}
	next, _, _ := m.update(snapshot)
	m = next
	if !strings.Contains(m.view(), "ALREADY i3") {
		t.Fatalf("journal overwrote live view:\n%s", m.view())
	}
}
