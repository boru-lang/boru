package core

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// wantCancelled fails unless err is the run's `cancelled` error, and its
// Unwrap reaches want.
func wantCancelled(t *testing.T, err error, want error) {
	t.Helper()
	be, ok := err.(*BoruError)
	if !ok || be.Code != "cancelled" || !errors.Is(err, want) {
		t.Fatalf("err = %v, want the run's cancelled error reaching %v", err, want)
	}
}

// longRun is some ten seconds of steps: a body of rmSteps literals, tens of
// thousands of times.
const longRun = 62_000

// cancelAfter cancels the context after d, and records when.
func cancelAfter(d time.Duration, cancel context.CancelFunc, at *atomic.Int64) {
	time.Sleep(d)
	at.Store(time.Now().UnixNano())
	cancel()
}

// A host stops a run it gave a context: the run returns soon after the
// context is cancelled, however far it had to go (design/CLI-BASE-LAYER.0.md
// §11, `cancel`: a cancelled ten-second loop returns within 10 ms). Its
// steps are taken in bodies on engines of their own, and each is counted
// with the rest, so the look at the context comes every 1,024 of them
// wherever they are taken.
func TestRunContextStopsALongRun(t *testing.T) {
	r := meterReg(t, new(*runMeter))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var at atomic.Int64
	go cancelAfter(20*time.Millisecond, cancel, &at)
	_, err := NewTop(r).RunContext(ctx, times(longRun, "rmburn"))
	latency := time.Duration(time.Now().UnixNano() - at.Load())
	wantCancelled(t, err, context.Canceled)
	if be := err.(*BoruError); be.Detail != "the run was cancelled" || !strings.Contains(be.Hint, "RunContext") {
		t.Fatalf("detail %q, hint %q: want the cancellation named", be.Detail, be.Hint)
	}
	// 10 ms is the target; the bound here is loose, for a loaded machine.
	if latency > 200*time.Millisecond {
		t.Fatalf("the run returned %v after its context was cancelled", latency)
	}
	t.Logf("returned %v after the cancel", latency)
	if stack, runs := r.EvalNesting(); stack != 0 || runs != 0 || r.evalStack.meter.Load() != nil {
		t.Fatalf("the count and the meter are given back: %d bytes, %d runs, meter %v",
			stack, runs, r.evalStack.meter.Load())
	}
	// The registry runs again, under a context of its own.
	if _, err := NewTop(r).RunContext(context.Background(), times(3, "rmburn")); err != nil {
		t.Fatalf("a later run is not cancelled: %v", err)
	}
}

// A deadline ends a run as a cancel does, and the error says which it was.
func TestRunContextDeadline(t *testing.T) {
	r := meterReg(t, new(*runMeter))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := NewTop(r).RunContext(ctx, times(longRun, "rmburn"))
	wantCancelled(t, err, context.DeadlineExceeded)
	if errors.Is(err, context.Canceled) || err.(*BoruError).Detail != "the run passed its deadline" {
		t.Fatalf("err = %v: want the deadline named, and no cancel", err)
	}
}

// The cause a host gives the cancel is reached, beside the context's own
// error.
func TestRunContextCause(t *testing.T) {
	r := meterReg(t, new(*runMeter))
	ctx, cancel := context.WithCancelCause(context.Background())
	why := errors.New("the user pressed Ctrl-C")
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel(why)
	}()
	_, err := NewTop(r).RunContext(ctx, times(longRun, "rmburn"))
	wantCancelled(t, err, context.Canceled)
	if !errors.Is(err, why) {
		t.Fatalf("err = %v: want the cause reached", err)
	}
}

// A context already done runs nothing: not a step, and not an empty
// program either.
func TestRunContextAlreadyDone(t *testing.T) {
	var seen *runMeter
	r := meterReg(t, &seen)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewTop(r).RunContext(ctx, []Value{NewWord("rmprobe")})
	wantCancelled(t, err, context.Canceled)
	if seen != nil {
		t.Fatal("a run whose context is done took a step")
	}
	_, err = NewTop(r).RunContext(ctx, nil)
	wantCancelled(t, err, context.Canceled)
}

// A context that ends after the run's last look at it still ends the run.
// A word cancels it, and the program goes on for a step — too few for the
// count to come round to a look — leaving 7: the run answers `cancelled`,
// not the 7, for the outermost run looks once more as it returns. A run
// nested in it does not look: the word's own body, run after the cancel,
// answers what it left, and the run it is nested in looks for it. Under a
// live context the program answers what it left.
func TestRunContextLooksAsItReturns(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var nestedOut []Value
	var nestedErr error
	r := covRegistry(t, func(r *Registry) {
		r.RegisterNativeFunc(NativeFunc{Name: "rmcancel", Signatures: []Signature{{
			Args: []*Type{},
			Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
				cancel()
				nestedOut, nestedErr = New(reg).Run([]Value{NewInteger(1)})
				return nil, nil
			}),
			Returns: []*Type{},
		}}})
	})
	live, stop := context.WithCancel(context.Background())
	defer stop()
	if out, err := NewTop(r).RunContext(live, []Value{NewInteger(7)}); err != nil || len(out) != 1 || out[0].String() != "7" {
		t.Fatalf("under a live context: %v / %v", out, err)
	}
	out, err := NewTop(r).RunContext(ctx, []Value{NewWord("rmcancel"), NewInteger(7)})
	wantCancelled(t, err, context.Canceled)
	if out != nil {
		t.Fatalf("a cancelled run answered %v", out)
	}
	if nestedErr != nil || len(nestedOut) != 1 || nestedOut[0].String() != "1" {
		t.Fatalf("the nested run answered %v / %v: want its own answer", nestedOut, nestedErr)
	}
}

// A trap does not go on past a cancel: the body it runs is stopped and its
// error swallowed, and the run's next step is refused. Nor does a value a
// trap leaves stand for the run's answer.
func TestRunContextTrapCannotGoOn(t *testing.T) {
	r := meterReg(t, new(*runMeter))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var at atomic.Int64
	go cancelAfter(20*time.Millisecond, cancel, &at)
	start := time.Now()
	_, err := NewTop(r).RunContext(ctx, times(longRun, "rmtrap"))
	wantCancelled(t, err, context.Canceled)
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("the trapped run went on for %v", d)
	}
}

// The context is the run's: a body on a fork of the registry — one that
// outlives its call and one nested in it — is stopped with the run.
func TestRunContextReachesForks(t *testing.T) {
	for _, word := range []string{"rmfork", "rmnest"} {
		t.Run(word, func(t *testing.T) {
			r := meterReg(t, new(*runMeter))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var at atomic.Int64
			go cancelAfter(20*time.Millisecond, cancel, &at)
			_, err := NewTop(r).RunContext(ctx, times(longRun, word))
			wantCancelled(t, err, context.Canceled)
		})
	}
}

// A step limit and a context bound a run together: whichever comes first
// ends it.
func TestRunContextWithAStepLimit(t *testing.T) {
	var seen *runMeter
	r := meterReg(t, &seen)
	r.SetRunStepLimit(2000)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := NewTop(r).RunContext(ctx, times(10, "rmburn"))
	wantRunLimit(t, err, 2000)

	r.SetRunStepLimit(5000)
	if _, err := NewTop(r).RunContext(ctx, append(times(3, "rmburn"), NewWord("rmprobe"))); err != nil {
		t.Fatalf("a run inside its limit, under a live context: %v", err)
	}
	if seen == nil || seen.limit != 5000 || seen.done == nil {
		t.Fatalf("meter %+v: want the limit and the context on one meter", seen)
	}
}

// A context that cannot end starts no meter: a run under it costs what one
// with no context does. One that can starts a meter bounded at no count.
func TestRunContextMeter(t *testing.T) {
	var seen *runMeter
	r := meterReg(t, &seen)
	if _, err := NewTop(r).RunContext(context.Background(), []Value{NewWord("rmprobe")}); err != nil {
		t.Fatal(err)
	}
	if seen != nil {
		t.Fatalf("meter %+v under a context that cannot end", seen)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := NewTop(r).RunContext(ctx, []Value{NewWord("rmprobe")}); err != nil {
		t.Fatal(err)
	}
	if seen == nil || seen.limit != unbounded || seen.done == nil {
		t.Fatalf("meter %+v: want one bounded at no count, with the context", seen)
	}
}

// A check pass the host runs charges no limit, but its context stops it.
func TestRunContextCheckPass(t *testing.T) {
	var seen *runMeter
	r := meterReg(t, &seen)
	r.SetRunStepLimit(100)
	end := r.Check.Begin()
	defer end()
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := NewTop(r).RunContext(ctx, append(times(2, "rmburn"), NewWord("rmprobe"))); err != nil {
		t.Fatalf("a check pass is charged no limit: %v", err)
	}
	if seen == nil || seen.limit != unbounded {
		t.Fatalf("meter %+v: want one bounded at no count", seen)
	}
	cancel()
	_, err := NewTop(r).RunContext(ctx, times(2, "rmburn"))
	wantCancelled(t, err, context.Canceled)
}

// Every other boru error has no cause: Unwrap reaches nothing.
func TestBoruErrorUnwrap(t *testing.T) {
	be := &BoruError{Code: "type_error"}
	if be.Unwrap() != nil || errors.Is(be, context.Canceled) {
		t.Fatalf("Unwrap = %v", be.Unwrap())
	}
}
