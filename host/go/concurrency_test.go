package host_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// TestOneEnginePerGoroutine backs the package documentation's rule for
// concurrency: an Engine is one goroutine's at a time, and two engines
// share nothing a program can write, so a host gives each goroutine that
// runs programs an engine of its own. Each goroutine here builds its
// engine and does what a host does with one — declares a word, binds a
// value, checks and runs sources that define, call, import and fail.
// Under the race detector (the race gate runs this test) a write to state
// two engines share fails it.
func TestOneEnginePerGoroutine(t *testing.T) {
	const workers, rounds = 4, 30
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() { errs[w] = engineRounds(w, rounds) })
	}
	wg.Wait()
	for w, err := range errs {
		if err != nil {
			t.Errorf("goroutine %d: %v", w, err)
		}
	}
}

func engineRounds(w, rounds int) error {
	e, err := host.New(host.Options{Install: language, Check: true, Limits: host.Limits{Steps: 100000}})
	if err != nil {
		return err
	}
	err = e.Command("tag", host.Args(core.TString).Returns(core.TString), func(c *host.Call) error {
		s, err := core.AsString(c.Arg(0))
		c.Return(core.NewString(fmt.Sprintf("%s-%d", s, w)))
		return err
	})
	if err != nil {
		return err
	}
	ctx := context.Background()
	for round := range rounds {
		if err := e.Bind("round", core.NewInteger(int64(round))); err != nil {
			return err
		}
		src := fmt.Sprintf(`def f%d fn [[n:Integer] [Integer] [n add round]]  import module [export "M" {x: (tag "m")}]  (f%d %d) M.x`, round, round, w)
		out, err := e.Eval(ctx, src)
		if err != nil {
			return err
		}
		if got, want := render(out), fmt.Sprintf("%d 'm-%d'", w+round, w); got != want {
			return fmt.Errorf("round %d: %s, want %s", round, got, want)
		}
		if _, err := e.Eval(ctx, `nosuch`); err == nil {
			return fmt.Errorf("round %d: an undefined word ran", round)
		}
		if host.Quote("it's") != `"it's"` {
			return fmt.Errorf("round %d: Quote", round)
		}
	}
	return nil
}
