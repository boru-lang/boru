package timeutil

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
)

// An interval's ticks are the work of the run that set it: once that run's
// context ends — here after the run itself is over, as a host's deferred
// cancel does — no callback takes another step, and the ticking ends.
func TestIntervalEndsWithTheRun(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	var ticks atomic.Int32
	reg.Register("testtick", core.Signature{
		Args: []*core.Type{},
		Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			ticks.Add(1)
			return nil, nil
		}), BarrierPos: 0,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result, err := core.NewTop(reg).RunContext(ctx, []core.Value{
		core.NewWord("interval"), core.NewInteger(5), core.NewAtom("testtick"),
	})
	if err != nil {
		t.Fatalf("interval: %v", err)
	}
	ii, _ := result[0].Data().(*core.IntervalInfo)
	defer close(ii.Done)
	defer ii.Ticker.Stop()

	for deadline := time.Now().Add(5 * time.Second); ticks.Load() < 2; {
		if time.Now().After(deadline) {
			t.Fatalf("the interval ticked %d times in 5s", ticks.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	time.Sleep(20 * time.Millisecond) // a callback under way when the context ended runs out
	seen := ticks.Load()
	time.Sleep(100 * time.Millisecond)
	if n := ticks.Load(); n != seen {
		t.Fatalf("the interval ticked %d times after its run's context ended", n-seen)
	}
}

// A sleep takes no step, so it waits on the run's context as well: a run
// whose context ends mid-sleep ends then, cancelled, not when the sleep
// is over.
func TestSleepEndsWithTheRun(t *testing.T) {
	reg, _ := defaultRegistry()
	registerTimeWords(reg)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	out, err := core.NewTop(reg).RunContext(ctx, []core.Value{core.NewWord("sleep"), core.NewInteger(60000), core.NewInteger(7)})
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "cancelled" || !errors.Is(err, context.DeadlineExceeded) || out != nil {
		t.Fatalf("a sleep past the run's deadline: %v, %v; want cancelled, reaching the deadline", out, err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Fatalf("the sleep ended %v after the deadline, not with it", took)
	}
}
