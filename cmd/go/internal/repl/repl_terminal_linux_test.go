//go:build linux

// Tests of the REPL at a terminal: a pseudo-terminal stands for the
// keyboard and the screen, so the session reads with the terminal
// module's editor as it does for a user.

package repl

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The keys a test presses.
const (
	enter     = "\r"
	tab       = "\t"
	backspace = "\x7f"
	ctrlC     = "\x03"
	ctrlD     = "\x04"
)

// screen is a pseudo-terminal as its two ends: the terminal the session
// is at, and what stands for the keyboard and the screen. A test types on
// the one and reads what the other was sent to show.
type screen struct {
	t *testing.T
	// terminal is the end the session reads its keys from and draws on.
	terminal *os.File
	// keyboard is the other end: what is written to it is typed, and
	// what is read from it is what the session drew.
	keyboard *os.File

	mu sync.Mutex
	// shown is what was drawn and not yet looked for.
	shown strings.Builder
	// drawn is sent to when something more was drawn.
	drawn chan struct{}
}

// ioctl asks the terminal behind file for request, with what arg points
// to.
func ioctl(t *testing.T, file *os.File, request uintptr, arg unsafe.Pointer) {
	t.Helper()
	conn, err := file.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var errno syscall.Errno
	err = conn.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg))
	})
	if err != nil || errno != 0 {
		t.Fatalf("the pseudo-terminal: %v, %v", err, errno)
	}
}

// newScreen opens a pseudo-terminal and shows what is drawn on it.
func newScreen(t *testing.T) *screen {
	t.Helper()
	keyboard, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("a pseudo-terminal: %v", err)
	}
	t.Cleanup(func() { keyboard.Close() })
	var locked int32
	var number uint32
	ioctl(t, keyboard, syscall.TIOCSPTLCK, unsafe.Pointer(&locked))
	ioctl(t, keyboard, syscall.TIOCGPTN, unsafe.Pointer(&number))
	terminal, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("the terminal's end: %v", err)
	}
	t.Cleanup(func() { terminal.Close() })
	s := &screen{t: t, terminal: terminal, keyboard: keyboard, drawn: make(chan struct{}, 1)}
	go s.watch()
	return s
}

// watch takes what is drawn as it is drawn, as a terminal does: a
// session that draws on a terminal nothing reads from comes to a stop.
func (s *screen) watch() {
	buf := make([]byte, 4096)
	for {
		n, err := s.keyboard.Read(buf)
		s.mu.Lock()
		s.shown.Write(buf[:n])
		s.mu.Unlock()
		select {
		case s.drawn <- struct{}{}:
		default:
		}
		if err != nil {
			return
		}
	}
}

// press types keys.
func (s *screen) press(keys string) {
	s.t.Helper()
	if _, err := s.keyboard.WriteString(keys); err != nil {
		s.t.Fatalf("typing %q: %v", keys, err)
	}
}

// took looks for text in what was drawn and not yet looked for, and takes
// what was drawn up to its end.
func (s *screen) took(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.shown.String()
	at := strings.Index(all, text)
	if at < 0 {
		return false
	}
	s.shown.Reset()
	s.shown.WriteString(all[at+len(text):])
	return true
}

// shows waits for text to be drawn. What it finds is not found again: the
// next wait looks at what was drawn after it.
func (s *screen) shows(text string) {
	s.t.Helper()
	deadline := time.After(10 * time.Second)
	for !s.took(text) {
		select {
		case <-s.drawn:
		case <-deadline:
			s.mu.Lock()
			defer s.mu.Unlock()
			s.t.Fatalf("the screen did not show %q; since the last wait it showed %q", text, s.shown.String())
		}
	}
}

// atTerminal starts a session at the screen's terminal, whose history is
// kept under home, and answers a channel that is closed when the session
// has ended.
func atTerminal(t *testing.T, s *screen, home string) <-chan struct{} {
	t.Helper()
	orig := userHomeDir
	t.Cleanup(func() { userHomeDir = orig })
	userHomeDir = func() (string, error) { return home, nil }
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		Start(s.terminal, s.terminal, Options{Err: s.terminal})
	}()
	return ended
}

// left waits for a session to end, and for its editor to be closed:
// nothing of the editor's library is left running.
func left(t *testing.T, ended <-chan struct{}) {
	t.Helper()
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the session did not end")
	}
	for closed := time.Now(); editing(); time.Sleep(time.Millisecond) {
		if time.Since(closed) > 5*time.Second {
			t.Fatal("the editor is still running after the session has ended")
		}
	}
}

// editing reports whether the editor's library has a goroutine running.
func editing() bool {
	stacks := make([]byte, 1<<20)
	stacks = stacks[:runtime.Stack(stacks, true)]
	return bytes.Contains(stacks, []byte("github.com/chzyer/readline."))
}

// At a terminal the lines are read by the terminal module's editor. The
// prompts are drawn, a line is changed before it is entered, Tab completes
// a meta-command and a name a line defined, an error is in colour, an
// interrupt ends the line that is running and the prompt comes back,
// Ctrl-C gives up a line being typed, Ctrl-D leaves, and what was entered
// is in the history file, which only its owner reads.
//
// A test types a control key only once the prompt of its line is drawn:
// until then the terminal is not the editor's, and the key would be the
// terminal's to deal with. It waits for what the line before it wrote
// first, since the editor draws a prompt again as its line changes.
func TestReplAtATerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	s := newScreen(t)
	home := t.TempDir()
	ended := atTerminal(t, s, home)

	s.shows(PROMPT)
	s.press("1 add 3" + backspace + "2" + enter)
	s.shows("3\r\n")

	s.shows(PROMPT)
	s.press("/sta" + tab)
	s.shows("/stack")
	s.press(enter)
	s.shows("  [0] 3\r\n")

	s.shows(PROMPT)
	s.press("def zapple 5" + enter)
	s.shows(PROMPT)
	s.press("zap" + tab)
	s.shows("zapple")
	s.press(enter)
	s.shows("5\r\n")

	s.shows(PROMPT)
	s.press("[1" + enter)
	s.shows(CONTINUE_PROMPT)
	s.press("2]" + enter)
	s.shows("[1 2]\r\n")

	s.shows(PROMPT)
	s.press("nope" + enter)
	s.shows("  error: \x1b[1m\x1b[31m[boru/undefined_word]")

	// The interrupt is the signal a terminal sends its program for Ctrl-C
	// while a line runs. This terminal is not the test's own, so the test
	// sends it. Sent before the line has begun to run it does nothing, so
	// it is sent until the line has ended.
	s.shows(PROMPT)
	s.press("while [true] []" + enter)
	for sent := time.Now(); !s.took("[boru/cancelled]"); time.Sleep(10 * time.Millisecond) {
		if time.Since(sent) > 10*time.Second {
			t.Fatal("the interrupt did not end the line")
		}
		if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
			t.Fatal(err)
		}
	}

	s.shows(PROMPT)
	s.press("1 add 2" + enter)
	s.shows("3\r\n")

	s.shows(PROMPT)
	s.press("given up" + ctrlC)
	s.shows("^C")

	s.shows(PROMPT)
	s.press(ctrlD)
	left(t, ended)

	history := filepath.Join(home, ".boru_history")
	want := "1 add 2\n/stack\ndef zapple 5\nzapple\n[1\n2]\nnope\nwhile [true] []\n1 add 2\n"
	if kept, err := os.ReadFile(history); err != nil || string(kept) != want {
		t.Errorf("the history file holds %q (%v), want %q", kept, err, want)
	}
	if info, err := os.Stat(history); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the history file: %v, %v; want it for its owner alone", info, err)
	}
}

// A history file that cannot be opened does not end the session: it says
// so once, and goes on with a history it keeps for as long as it lasts.
// The word `exit` leaves it.
func TestReplAtATerminalWithNoHistoryFile(t *testing.T) {
	s := newScreen(t)
	// The home is a file, so no file can be made under it.
	home := filepath.Join(t.TempDir(), "home")
	if err := os.WriteFile(home, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ended := atTerminal(t, s, home)

	s.shows("  history not kept: term: the history file: open ")
	s.shows("not a directory\r\n")
	s.shows(PROMPT)
	s.press("1 add 2" + enter)
	s.shows("3\r\n")
	s.shows(PROMPT)
	s.press("exit" + enter)
	left(t, ended)
}
