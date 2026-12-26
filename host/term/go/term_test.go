//go:build linux

package term

import (
	"bytes"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestIsTerminal(t *testing.T) {
	s := newScreen(t, 80)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { null.Close() })
	closed := newScreen(t, 80).terminal
	closed.Close()

	for name, c := range map[string]struct {
		stream any
		want   bool
	}{
		"a terminal":               {s.terminal, true},
		"a pipe":                   {r, false},
		"a device that is not one": {null, false},
		"a terminal's closed file": {closed, false},
		"no file":                  {(*os.File)(nil), false},
		"a buffer":                 {&bytes.Buffer{}, false},
		"nothing":                  {nil, false},
	} {
		if got := IsTerminal(c.stream); got != c.want {
			t.Errorf("%s: IsTerminal is %v", name, got)
		}
	}
}

// Colour is for a terminal, unless the environment asks for none.
func TestColor(t *testing.T) {
	s := newScreen(t, 80)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })

	t.Setenv("NO_COLOR", "")
	if !Color(s.terminal) {
		t.Error("a terminal, and NO_COLOR empty: no colour")
	}
	if Color(w) {
		t.Error("a pipe: colour")
	}
	if Color(&bytes.Buffer{}) {
		t.Error("a buffer: colour")
	}
	for _, value := range []string{"1", "0", "false"} {
		t.Setenv("NO_COLOR", value)
		if Color(s.terminal) {
			t.Errorf("a terminal, and NO_COLOR=%s: colour", value)
		}
	}
}

// While Interrupts is in effect an interrupt calls what it was given, and
// the process goes on.
func TestInterrupts(t *testing.T) {
	var calls atomic.Int32
	stop := Interrupts(func() { calls.Add(1) })
	for want := int32(1); want <= 2; want++ {
		if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(10 * time.Second); calls.Load() < want; {
			if time.Now().After(deadline) {
				t.Fatalf("after %d interrupts the function was called %d times", want, calls.Load())
			}
			time.Sleep(time.Millisecond)
		}
	}
	stop()
	stop() // twice does nothing more
	if got := calls.Load(); got != 2 {
		t.Errorf("the function was called %d times, want 2", got)
	}
}
