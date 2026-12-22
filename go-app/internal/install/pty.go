// PTY support for the Go install runner. It keeps interactive prompts and
// sudo authentication on a real terminal while structured events travel on a
// dedicated file descriptor, exactly like the legacy Python runner.
package install

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Callbacks are invoked from background goroutines; implementations must be
// safe for concurrent use (a Bubble Tea program should send tea.Msg values).
type Callbacks struct {
	Event  func(string)
	Output func([]byte)
	Prompt func()
}

// Session owns a child attached to a PTY and to a dedicated event pipe.
type Session struct {
	cmd        *exec.Cmd
	master     *os.File
	eventRead  *os.File
	eventWrite *os.File
	wg         sync.WaitGroup
	closeOnce  sync.Once
}

var sudoPrompt = regexp.MustCompile(`(?i)(?:\[sudo\][^\r\n]*password|\[sudo\][^\r\n]*senha|senha para [^\r\n:]+:|password for [^\r\n:]+:)`)

// PromptDetector watches PTY output for a native sudo password request. Only
// terminal output is inspected: passwords are never read from the event FD.
type PromptDetector struct {
	tail string
	seen bool
}

// Write records a chunk of terminal output.
func (d *PromptDetector) Write(p []byte) {
	d.tail += string(p)
	if len(d.tail) > 512 {
		d.tail = d.tail[len(d.tail)-512:]
	}
	if !d.seen && sudoPrompt.MatchString(d.tail) {
		d.seen = true
	}
}

// Pending reports whether a sudo prompt was detected since the last Clear.
func (d *PromptDetector) Pending() bool { return d.seen }

// Clear acknowledges the prompt (after the answer was sent).
func (d *PromptDetector) Clear() { d.seen = false; d.tail = "" }

// openPTY creates a Linux PTY pair using the kernel's /dev/ptmx API.
func openPTY() (*os.File, *os.File, error) {
	masterFD, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	if err := unix.IoctlSetPointerInt(masterFD, unix.TIOCSPTLCK, 0); err != nil {
		unix.Close(masterFD)
		return nil, nil, err
	}
	number, err := unix.IoctlGetInt(masterFD, unix.TIOCGPTN)
	if err != nil {
		unix.Close(masterFD)
		return nil, nil, err
	}
	slaveFD, err := unix.Open("/dev/pts/"+strconv.Itoa(number), unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		unix.Close(masterFD)
		return nil, nil, err
	}
	return os.NewFile(uintptr(masterFD), "pty-master"), os.NewFile(uintptr(slaveFD), "pty-slave"), nil
}

// Start launches argv with stdin/stdout/stderr on a PTY and DARFINOS_EVENT_FD=3.
// A nonzero event FD is only passed to the child; it never reaches stdout or
// the log, so events cannot contaminate interactive prompts.
func Start(dir string, extraEnv []string, argv []string, cb Callbacks) (*Session, error) {
	if len(argv) == 0 {
		return nil, errors.New("comando vazio")
	}
	master, slave, err := openPTY()
	if err != nil {
		return nil, err
	}
	eventRead, eventWrite, err := os.Pipe()
	if err != nil {
		master.Close()
		slave.Close()
		return nil, err
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)
	cmd.Env = append(cmd.Env, "DARFINOS_EVENT_FD=3")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.ExtraFiles = []*os.File{eventWrite}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		master.Close()
		slave.Close()
		eventRead.Close()
		eventWrite.Close()
		return nil, err
	}
	slave.Close()
	eventWrite.Close()

	s := &Session{cmd: cmd, master: master, eventRead: eventRead, eventWrite: eventWrite}
	s.wg.Add(2)
	go func() {
		defer s.wg.Done()
		scanner := bufio.NewScanner(eventRead)
		scanner.Buffer(make([]byte, 4096), 1<<20)
		for scanner.Scan() {
			if cb.Event != nil {
				cb.Event(scanner.Text())
			}
		}
	}()
	go func() {
		defer s.wg.Done()
		detector := &PromptDetector{}
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			if n > 0 {
				detector.Write(buf[:n])
				if cb.Output != nil {
					cb.Output(append([]byte(nil), buf[:n]...))
				}
				if detector.Pending() && cb.Prompt != nil {
					cb.Prompt()
					detector.Clear()
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, os.ErrClosed) {
					// Linux reports EIO when the last slave descriptor closes.
					if errno, ok := err.(*os.PathError); !ok || errno.Err != syscall.EIO {
						if cb.Output != nil {
							cb.Output([]byte(fmt.Sprintf("PTY: %v\n", err)))
						}
					}
				}
				return
			}
		}
	}()
	return s, nil
}

// Resize updates the PTY window size so readline and full-screen programs can
// lay out correctly inside the host terminal.
func (s *Session) Resize(rows, cols int) error {
	if rows < 1 || cols < 1 {
		return nil
	}
	return unix.IoctlSetWinsize(int(s.master.Fd()), unix.TIOCSWINSZ,
		&unix.Winsize{Row: uint16(rows), Col: uint16(cols)})
}

// Feed writes bytes to the child's terminal stdin.
func (s *Session) Feed(p []byte) error {
	if s == nil || s.master == nil {
		return nil
	}
	_, err := s.master.Write(p)
	return err
}

// Signal sends a signal to the child's process group (sudo may spawn children).
func (s *Session) Signal(sig os.Signal) error {
	if s == nil || s.cmd.Process == nil {
		return errors.New("processo não iniciado")
	}
	sysSig, ok := sig.(syscall.Signal)
	if !ok {
		return fmt.Errorf("sinal inválido: %v", sig)
	}
	return syscall.Kill(-s.cmd.Process.Pid, sysSig)
}

// Close forces the PTY and event pipe closed, unblocking reader goroutines.
func (s *Session) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		if s.master != nil {
			_ = s.master.Close()
		}
		if s.eventRead != nil {
			_ = s.eventRead.Close()
		}
		if s.eventWrite != nil {
			_ = s.eventWrite.Close()
		}
	})
}

// Kill sends SIGKILL to the whole process group and closes the PTY. Used only
// after a graceful interrupt deadline expires.
func (s *Session) Kill() {
	if s == nil {
		return
	}
	_ = s.Signal(syscall.SIGKILL)
	s.Close()
}

// Wait reaps the direct child first, then briefly drains readers and forcibly
// closes the descriptors. Grandchildren inheriting the PTY or event FD cannot
// deadlock the UI by keeping the readers open forever.
func (s *Session) Wait() error {
	err := s.cmd.Wait()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(300 * time.Millisecond):
		s.Close()
		<-done
	}
	s.Close()
	return err
}
