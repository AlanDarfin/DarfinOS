package install

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("DARFINOS_PTY_HELPER") == "1" {
		helper()
		return
	}
	os.Exit(m.Run())
}

// helper runs as a child process with a PTY on stdio and fd 3 for events.
func helper() {
	fd := os.Getenv("DARFINOS_EVENT_FD")
	if fd == "" {
		fmt.Fprintln(os.Stderr, "event fd ausente")
		os.Exit(2)
	}
	events := os.NewFile(3, "events")
	fmt.Fprintln(events, "STEP_START:base")
	fmt.Fprintln(events, "PKG:pacman:git curl")
	fmt.Fprintln(events, "PROMPT_CONFIRM:n:Continuar?")
	fmt.Fprint(os.Stdout, "[sudo] password for user: ")
	buf := make([]byte, 64)
	n, err := os.Stdin.Read(buf)
	if err != nil {
		fmt.Fprintln(os.Stderr, "stdin:", err)
		os.Exit(3)
	}
	fmt.Fprintln(os.Stdout, "eco:"+strings.TrimSpace(string(buf[:n])))
}

func TestPTYSessionKeepsEventsSeparate(t *testing.T) {
	if _, err := os.Stat("/dev/ptmx"); err != nil {
		t.Skip("PTY indisponível neste ambiente")
	}
	var mu sync.Mutex
	events := []string{}
	output := strings.Builder{}
	prompts := 0
	done := make(chan struct{})
	cb := Callbacks{
		Event: func(line string) {
			mu.Lock()
			events = append(events, line)
			mu.Unlock()
		},
		Output: func(p []byte) {
			mu.Lock()
			output.Write(p)
			mu.Unlock()
		},
		Prompt: func() {
			mu.Lock()
			prompts++
			mu.Unlock()
		},
	}
	session, err := Start(t.TempDir(), []string{"DARFINOS_PTY_HELPER=1"},
		[]string{os.Args[0], "-test.run=TestPTYSessionKeepsEventsSeparate"}, cb)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = session.Wait()
		close(done)
	}()
	time.Sleep(120 * time.Millisecond)
	if err := session.Feed([]byte("resposta\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("child did not exit")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(events) != 3 || events[0] != "STEP_START:base" || events[1] != "PKG:pacman:git curl" || events[2] != "PROMPT_CONFIRM:n:Continuar?" {
		t.Fatalf("events: %q", events)
	}
	if prompts < 1 {
		t.Fatalf("sudo prompt not detected; output: %q", output.String())
	}
	if !strings.Contains(output.String(), "eco:resposta") {
		t.Fatalf("terminal echo missing: %q", output.String())
	}
	for _, line := range events {
		if strings.Contains(strings.ToLower(line), "password") || strings.Contains(line, "resposta") {
			t.Fatalf("password leaked into event stream: %q", line)
		}
	}
}

func TestPromptDetector(t *testing.T) {
	d := &PromptDetector{}
	for _, chunk := range []string{"instalando", "[sudo] password for user: "} {
		d.Write([]byte(chunk))
	}
	if !d.Pending() {
		t.Fatal("sudo prompt not detected")
	}
	d.Clear()
	if d.Pending() {
		t.Fatal("prompt not cleared")
	}
	d.Write([]byte("senha para root: "))
	if !d.Pending() {
		t.Fatal("portuguese sudo prompt not detected")
	}
}
