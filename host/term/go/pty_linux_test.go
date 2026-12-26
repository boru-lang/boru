//go:build linux

package term

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// screen is a pseudo-terminal as its two ends: the terminal a program is
// at, and what stands for the keyboard and the screen. A test types on
// the one and reads what the other was sent to show.
type screen struct {
	t *testing.T
	// terminal is the end a program reads its keys from and draws on.
	terminal *os.File
	// keyboard is the other end: what is written to it is typed, and
	// what is read from it is what the program drew.
	keyboard *os.File

	mu sync.Mutex
	// shown is all that was drawn and not yet looked for, and all is all
	// that was ever drawn.
	shown, all strings.Builder
	// drawn is sent to when something more was drawn.
	drawn chan struct{}
	// prompts counts the prompts given out (prompt).
	prompts int
}

// prompt is a prompt no line was read at before. A test waits for it
// before it types: once it is drawn the editor has the terminal, and a
// key typed sooner would be the terminal's to deal with, which swallows a
// Ctrl-C. The prompt of an earlier line would not do: the editor draws a
// line's prompt again each time the line changes.
func (s *screen) prompt() string {
	s.prompts++
	return fmt.Sprintf("%d> ", s.prompts)
}

// control calls do with file's descriptor, and leaves the file as it is.
func control(t *testing.T, file *os.File, do func(fd int) error) {
	t.Helper()
	conn, err := file.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var failed error
	if err := conn.Control(func(fd uintptr) { failed = do(int(fd)) }); err != nil {
		t.Fatal(err)
	}
	if failed != nil {
		t.Fatal(failed)
	}
}

// ioctl asks the terminal on fd for request, with what arg points to.
func ioctl(fd int, request uintptr, arg unsafe.Pointer) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), request, uintptr(arg)); errno != 0 {
		return errno
	}
	return nil
}

// modes reads the terminal's modes on fd.
func modes(fd int) (syscall.Termios, error) {
	var state syscall.Termios
	err := ioctl(fd, syscall.TCGETS, unsafe.Pointer(&state))
	return state, err
}

// newScreen opens a pseudo-terminal, columns wide; with 0 columns it is
// left with the size a new one has, which is none.
func newScreen(t *testing.T, columns int) *screen {
	t.Helper()
	keyboard, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("a pseudo-terminal: %v", err)
	}
	t.Cleanup(func() { keyboard.Close() })
	var locked int32
	var number uint32
	control(t, keyboard, func(fd int) error {
		if err := ioctl(fd, syscall.TIOCSPTLCK, unsafe.Pointer(&locked)); err != nil {
			return err
		}
		return ioctl(fd, syscall.TIOCGPTN, unsafe.Pointer(&number))
	})
	terminal, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("the terminal's end: %v", err)
	}
	t.Cleanup(func() { terminal.Close() })
	s := &screen{t: t, terminal: terminal, keyboard: keyboard, drawn: make(chan struct{}, 1)}
	if columns > 0 {
		s.resize(columns)
	}
	go s.watch()
	return s
}

// watch takes what is drawn as it is drawn, as a terminal does: a
// program that draws on a terminal nothing reads from comes to a stop.
func (s *screen) watch() {
	buf := make([]byte, 4096)
	for {
		n, err := s.keyboard.Read(buf)
		s.mu.Lock()
		s.shown.Write(buf[:n])
		s.all.Write(buf[:n])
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

// seen is what was drawn and not yet looked for.
func (s *screen) seen() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shown.String()
}

// ever is all that was ever drawn.
func (s *screen) ever() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.all.String()
}

// press types keys.
func (s *screen) press(keys string) {
	s.t.Helper()
	if _, err := s.keyboard.WriteString(keys); err != nil {
		s.t.Fatalf("typing %q: %v", keys, err)
	}
}

// shows waits until text has been drawn, and forgets what was drawn up to
// its end, so that the next wait is for what comes after it.
func (s *screen) shows(text string) {
	s.t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		s.mu.Lock()
		_, after, found := strings.Cut(s.shown.String(), text)
		if found {
			s.shown.Reset()
			s.shown.WriteString(after)
		}
		s.mu.Unlock()
		if found {
			return
		}
		select {
		case <-s.drawn:
		case <-deadline:
			s.t.Fatalf("the screen never showed %q; it showed %q", text, s.seen())
		}
	}
}

// mark draws text, as a program at the terminal does, and waits for it
// to be shown: what was drawn before it has been shown by then.
func (s *screen) mark(text string) {
	s.t.Helper()
	if _, err := s.terminal.WriteString(text); err != nil {
		s.t.Fatalf("drawing %q: %v", text, err)
	}
	s.shows(text)
}

// resize gives the terminal columns.
func (s *screen) resize(columns int) {
	s.t.Helper()
	// The size a terminal is told: rows, columns, and two sizes in
	// pixels that nothing here reads (struct winsize).
	size := [4]uint16{24, uint16(columns)}
	control(s.t, s.keyboard, func(fd int) error {
		return ioctl(fd, syscall.TIOCSWINSZ, unsafe.Pointer(&size))
	})
}

// echo has the terminal echo what is typed, or not, as a program that
// asks for a password has it.
func (s *screen) echo(on bool) {
	s.t.Helper()
	control(s.t, s.terminal, func(fd int) error {
		state, err := modes(fd)
		if err != nil {
			return err
		}
		state.Lflag &^= syscall.ECHO
		if on {
			state.Lflag |= syscall.ECHO
		}
		return ioctl(fd, syscall.TCSETS, unsafe.Pointer(&state))
	})
}

// cooked reports whether the terminal is as a program expects it: it
// echoes what is typed, gives a line when it is entered, and sends an
// interrupt for Ctrl-C.
func (s *screen) cooked() bool {
	s.t.Helper()
	var state syscall.Termios
	control(s.t, s.terminal, func(fd int) (err error) {
		state, err = modes(fd)
		return err
	})
	const all = syscall.ECHO | syscall.ICANON | syscall.ISIG
	return state.Lflag&all == all
}
