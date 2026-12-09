package lang

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
)

// wantCancelled fails unless err is the `cancelled` error, and reaches want.
func wantCancelled(t *testing.T, err error, want error) {
	t.Helper()
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "cancelled" || !errors.Is(err, want) {
		t.Fatalf("err = %v, want cancelled, reaching %v", err, want)
	}
}

// Programs that run for seconds: a loop of loops, and a loop whose every
// turn is a callback — a body run on an engine of its own, of a few steps.
var longPrograms = map[string]string{
	"loops":     `for [0 100000] [ for [0 1000] [ 5 drop ] ] 7`,
	"callbacks": `for [0 1000] [ size (each [ ] (iota 100000)) drop ] 7`,
}

// A host stops a program it gave a context, wherever its steps are taken:
// within milliseconds of the cancel, with the error that says so.
func TestRunContextCancels(t *testing.T) {
	for name, src := range longPrograms {
		t.Run(name, func(t *testing.T) {
			b, err := New()
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cancelled := make(chan time.Time, 1)
			go func() {
				time.Sleep(50 * time.Millisecond)
				cancelled <- time.Now()
				cancel()
			}()
			out, err := b.RunContext(ctx, src)
			after := time.Since(<-cancelled)
			wantCancelled(t, err, context.Canceled)
			if out != nil {
				t.Fatalf("a cancelled run answered %v", out)
			}
			// 10 ms is the target; the bound here is loose, for a loaded machine.
			if after > 500*time.Millisecond {
				t.Fatalf("the run returned %v after its context was cancelled", after)
			}
			t.Logf("returned %v after the cancel", after)

			// The instance runs on, and keeps what it holds.
			if out, err := b.Run(`7`); err != nil || len(out) != 1 || out[0] != int64(7) {
				t.Fatalf("after the cancel: %v / %v", out, err)
			}
		})
	}
}

// A deadline ends a program as a cancel does.
func TestRunContextDeadline(t *testing.T) {
	b, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = b.RunContext(ctx, longPrograms["loops"])
	wantCancelled(t, err, context.DeadlineExceeded)
}

// A deadline that passes while a word waits — a wait that takes no step,
// so no look at the context comes in it — ends the program all the same:
// the run looks once more as it returns, and answers `cancelled`, not the 7
// it left.
func TestRunContextDeadlineInAWait(t *testing.T) {
	b, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	out, err := b.RunContext(ctx, `import "boru:time-util" TimeUtil.sleep 100 7`)
	wantCancelled(t, err, context.DeadlineExceeded)
	if out != nil {
		t.Fatalf("a run past its deadline answered %v", out)
	}
}

// A context already done runs nothing: the program's print never happens.
// A live one changes nothing.
func TestRunContextDone(t *testing.T) {
	var out bytes.Buffer
	b, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	b.SetOutput(&out)
	ctx, cancel := context.WithCancel(context.Background())
	if res, err := b.RunContext(ctx, `print 'hello' 7`); err != nil || len(res) != 1 || res[0] != int64(7) || out.String() != "hello\n" {
		t.Fatalf("under a live context: %v / %v / %q", res, err, out.String())
	}
	cancel()
	out.Reset()
	_, err = b.RunContext(ctx, `print 'hello' 7`)
	wantCancelled(t, err, context.Canceled)
	if out.Len() != 0 {
		t.Fatalf("a run whose context was done printed %q", out.String())
	}
}

// Programs that wait where they take no step: a sleep, a receive with
// nothing to receive (with a deadline and without), and a send into a full
// mailbox under "block", whose process never receives. Each would wait a
// minute.
var waitPrograms = map[string]string{
	"sleep":         `import "boru:time-util"  TimeUtil.sleep 60000  7`,
	"receive":       `receive [ {} [ 1 ] ]  7`,
	"receive after": `receive [ {} [ 1 ] after 60000 [ 2 ] ]  7`,
	"send": `import "boru:time-util"
		def p (spawn [ TimeUtil.sleep 60000 ] {mailbox: 1 overflow: "block"})
		send 1 p  send 2 p  7`,
}

// A program waiting where it takes no step is ended by its context too,
// as soon as one that steps.
func TestRunContextEndsWaits(t *testing.T) {
	for name, src := range waitPrograms {
		t.Run(name, func(t *testing.T) {
			b, err := New()
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cancelled := make(chan time.Time, 1)
			go func() {
				time.Sleep(50 * time.Millisecond)
				cancelled <- time.Now()
				cancel()
			}()
			out, err := b.RunContext(ctx, src)
			after := time.Since(<-cancelled)
			wantCancelled(t, err, context.Canceled)
			if out != nil {
				t.Fatalf("a cancelled run answered %v", out)
			}
			if after > 500*time.Millisecond {
				t.Fatalf("the run returned %v after its context was cancelled", after)
			}
			if out, err := b.Run(`7`); err != nil || len(out) != 1 || out[0] != int64(7) {
				t.Fatalf("after the cancel: %v / %v", out, err)
			}
		})
	}
}

// The waits go on as before under a context that lives: a sleep sleeps,
// and a receive takes what it was sent.
func TestRunContextWaitsLive(t *testing.T) {
	b, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := time.Now()
	out, err := b.RunContext(ctx, `import "boru:time-util"
		TimeUtil.sleep 20  send {n: 5} (self)  receive [ {n: Integer} [ n ] ]`)
	if err != nil || len(out) != 1 || out[0] != int64(5) {
		t.Fatalf("under a live context: %v / %v", out, err)
	}
	if d := time.Since(start); d < 20*time.Millisecond {
		t.Fatalf("the sleep took %v", d)
	}
}
