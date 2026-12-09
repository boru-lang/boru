package core_test

import (
	"context"
	"math"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// BenchmarkStepLoop is the price of a step: a run of 100,000 literals,
// each one step of the run loop and nothing else — with nothing to count
// (off), with the run's step count (on: Registry.SetRunStepLimit, NUR529),
// and with a context the host can cancel (ctx: Engine.RunContext), whose
// poll shares the count (design/CLI-BASE-LAYER.0.md §11). A literal is the
// cheapest step there is, so this is where a cost the count or the poll
// adds to every step shows most.
func BenchmarkStepLoop(b *testing.B) {
	prog := make([]core.Value, 100_000)
	for i := range prog {
		prog[i] = core.NewInteger(int64(i % 1000))
	}
	for _, mode := range []string{"off", "on", "ctx"} {
		b.Run(mode, func(b *testing.B) {
			r, err := core.NewRegistry()
			if err != nil {
				b.Fatal(err)
			}
			ctx := context.Background()
			switch mode {
			case "on":
				r.SetRunStepLimit(math.MaxInt32)
			case "ctx":
				c, cancel := context.WithCancel(ctx)
				defer cancel()
				ctx = c
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := core.NewTop(r).RunContext(ctx, prog); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
