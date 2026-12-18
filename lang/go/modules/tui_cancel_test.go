package modules

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/tuikit"
)

// A terminal's waits end with the run's context: a read of the next event,
// with a deadline and without, an app waiting for its next message, and an
// app served to the network waiting for its first viewer. None takes a step
// while it waits, and no event comes, and no viewer.
func TestTuiWaitsEndWithTheRun(t *testing.T) {
	app := `{update: ([s:Map e:Map] => [s])  view: ([s:Map] => [Tui.spacer])}`
	for name, src := range map[string]string{
		"read-event":        `Tui.read-event (Tui.open {})`,
		"read-event within": `Tui.read-event (Tui.open {}) {within: 60000}`,
		"run":               `Tui.run ` + app,
		"serve":             `Tui.serve {tcp: 0  token: "t"} ` + app,
	} {
		t.Run(name, func(t *testing.T) {
			reg := trcRegWithBackend(t, tuikit.NewVirtualBackend(4, 2))
			if _, err := runTuiStepsOn(t, reg, []string{`import "boru:tui"`}); err != nil {
				t.Fatal(err)
			}
			prog, err := parser.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cancelled := make(chan time.Time, 1)
			go func() {
				time.Sleep(50 * time.Millisecond)
				cancelled <- time.Now()
				cancel()
			}()
			_, err = native.NewTop(reg).RunContext(ctx, prog)
			after := time.Since(<-cancelled)
			var be *core.BoruError
			if !errors.As(err, &be) || be.Code != "cancelled" || !errors.Is(err, context.Canceled) {
				t.Fatalf("err = %v, want cancelled", err)
			}
			if after > 500*time.Millisecond {
				t.Fatalf("the wait ended %v after the cancel", after)
			}
		})
	}
}

// A client that connects to a served app and never sends its attach does
// not hold the run past its end: the end closes its connection mid-
// handshake, and Tui.serve answers `cancelled` at once, not when the
// handshake's ten seconds run out.
func TestTuiServeEndsMidHandshake(t *testing.T) {
	old := tuiServeBound
	t.Cleanup(func() { tuiServeBound = old })
	clients := make(chan net.Conn, 1)
	tuiServeBound = func(a net.Addr) {
		conn, err := net.Dial("tcp", a.String())
		if err != nil {
			t.Error(err)
		}
		clients <- conn
	}
	reg := trcRegWithBackend(t, tuikit.NewVirtualBackend(4, 2))
	if _, err := runTuiStepsOn(t, reg, []string{`import "boru:tui"`}); err != nil {
		t.Fatal(err)
	}
	prog, err := parser.Parse(`Tui.serve {tcp: 0  token: "t"} {update: ([s:Map e:Map] => [s])  view: ([s:Map] => [Tui.spacer])}`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelled := make(chan time.Time, 1)
	silent := make(chan net.Conn, 1)
	go func() {
		conn := <-clients
		time.Sleep(50 * time.Millisecond) // the acceptor is in the handshake
		cancelled <- time.Now()
		cancel()
		silent <- conn
	}()
	_, err = native.NewTop(reg).RunContext(ctx, prog)
	after := time.Since(<-cancelled)
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "cancelled" {
		t.Fatalf("err = %v, want cancelled", err)
	}
	if after > 500*time.Millisecond {
		t.Fatalf("the wait ended %v after the cancel", after)
	}
	conn := <-silent
	if conn == nil {
		t.FailNow()
	}
	defer conn.Close()
	// Closed: EOF, or a reset when the acceptor had not yet taken it from
	// the listener's queue. Only the read deadline means it was left open.
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.Copy(io.Discard, conn); errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("the connection in its handshake was not closed")
	}
}

// The acceptor's handshake belongs to the session: goodbye closes the
// connection in its handshake, and a handshake that starts once the
// session is over has its connection closed at once.
func TestTuiHubHandshakeEndsWithTheSession(t *testing.T) {
	for _, late := range []bool{false, true} {
		hub := newTuiViewerHub(1, false)
		server, client := net.Pipe()
		if late {
			hub.goodbye()
			hub.startHandshake(server)
		} else {
			hub.startHandshake(server)
			hub.goodbye()
		}
		_ = client.SetReadDeadline(time.Now().Add(time.Second))
		if _, err := client.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
			t.Fatalf("late %v: the connection was not closed: %v", late, err)
		}
	}
}
