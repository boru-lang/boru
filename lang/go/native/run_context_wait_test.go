package native

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// An interval's ticks are the work of the run that set it: once that run's
// context ends — here after the run itself is over, as a host's deferred
// cancel does — no callback takes another step, and the ticking ends.
func TestIntervalEndsWithTheRun(t *testing.T) {
	reg, _ := DefaultRegistry()
	registerIOWords(reg)
	var ticks atomic.Int32
	reg.Register("testtick", Signature{
		Args: []*Type{},
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			ticks.Add(1)
			return nil, nil
		}), BarrierPos: 0,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result, err := NewTop(reg).RunContext(ctx, []Value{
		NewWord("interval"), NewInteger(5), NewAtom("testtick"),
	})
	if err != nil {
		t.Fatalf("interval: %v", err)
	}
	ii, _ := result[0].Data().(*IntervalInfo)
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
