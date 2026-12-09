package core_test

import (
	"math"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// BenchmarkStepLoop is the price of a step: a run of 100,000 literals,
// each one step of the run loop and nothing else, with the run's step
// count (Registry.SetRunStepLimit, NUR529) off and on. A literal is the
// cheapest step there is, so this is where a cost the count adds to every
// step shows most; the cancel poll is to share the count and this
// benchmark (design/CLI-BASE-LAYER.0.md §11).
func BenchmarkStepLoop(b *testing.B) {
	prog := make([]core.Value, 100_000)
	for i := range prog {
		prog[i] = core.NewInteger(int64(i % 1000))
	}
	for _, metered := range []bool{false, true} {
		name := "off"
		if metered {
			name = "on"
		}
		b.Run(name, func(b *testing.B) {
			r, err := core.NewRegistry()
			if err != nil {
				b.Fatal(err)
			}
			if metered {
				r.SetRunStepLimit(math.MaxInt32)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := core.NewTop(r).Run(prog); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
