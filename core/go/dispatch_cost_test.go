package core_test

import (
	"math"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
)

// echoProgram is `echo 1 ;` n times, with a registry whose `echo` answers
// its one argument. Each statement leaves its 1 on the stack, so the last
// call is made over n-1 values below it.
func echoProgram(tb testing.TB, n int) (*core.Registry, []core.Value) {
	tb.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		tb.Fatal(err)
	}
	r.RegisterNativeFunc(core.NativeFunc{Name: "echo", Signatures: []core.Signature{{
		Args: []*core.Type{core.TAny}, Returns: []*core.Type{core.TAny}, BarrierPos: -1,
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			return []core.Value{args[0]}, nil
		}),
	}}})
	prog := make([]core.Value, 0, 3*n)
	for range n {
		prog = append(prog, core.NewWord("echo"), core.NewInteger(1), core.NewEnd())
	}
	return r, prog
}

// dispatchCalls is the calls one measurement times, whatever the size of
// the program: enough that the span is long against the clock. A Windows
// program's clock moves at the system's clock ticks and not between them
// (the Go runtime reads the interrupt time there, nanotime1), so a span
// shorter than a tick reads as nothing, or as whatever the clock moved by
// meanwhile. One run of a thousand calls read 0s in two of the daily
// build's Windows runs and 372µs in a third, where sixteen thousand calls
// cost between 1.3µs and 1.7µs each, and the ratio below came out +Inf and
// 4.4.
const dispatchCalls = 64_000

// echoPerCall answers the time a call takes in echoProgram(n): programs of
// n calls, dispatchCalls calls between them, built beforehand and timed as
// one span.
func echoPerCall(t *testing.T, n int) time.Duration {
	t.Helper()
	type program struct {
		r    *core.Registry
		prog []core.Value
	}
	programs := make([]program, dispatchCalls/n)
	for i := range programs {
		programs[i].r, programs[i].prog = echoProgram(t, n)
	}
	start := time.Now()
	for _, p := range programs {
		out, err := core.NewTop(p.r).Run(p.prog)
		if err != nil || len(out) != n {
			t.Fatalf("echo × %d: %d values, %v", n, len(out), err)
		}
		if v, _ := out[n-1].AsConcreteInteger(); v != 1 {
			t.Fatalf("echo × %d: the last call answered %s", n, out[n-1].String())
		}
	}
	return time.Since(start) / dispatchCalls
}

// A call costs the same whatever the stack below it holds: its match reads
// the top of the resolved stack only, as deep as the word's widest
// signature. Before, every call read the whole stack, and `echo 1 ;`
// sixteen thousand times was quadratic — about 50 µs a call at a thousand
// calls, 625 to 740 at sixteen thousand (design/CLI-BASE-LAYER.0.md §7).
// The ceiling is the ratio between the two, which a flat cost keeps near
// 1, and a generous bound on the call itself. Each is the best of three
// measurements, taken in turn so that what else the machine is doing
// falls on both.
func TestDispatchCostIsFlatInStackDepth(t *testing.T) {
	// Wall-clock assertion — meaningless under the race detector, which
	// inflates CPU ~5-10x. The race lane runs -short (Makefile test-race).
	if testing.Short() {
		t.Skip("perf timing assertion; skipped under -short (race lane)")
	}
	shallow, deep := time.Duration(math.MaxInt64), time.Duration(math.MaxInt64)
	for range 3 {
		shallow = min(shallow, echoPerCall(t, 1_000))
		deep = min(deep, echoPerCall(t, 16_000))
	}
	t.Logf("per call: %v at 1,000 calls, %v at 16,000", shallow, deep)
	if deep > 3*shallow {
		t.Errorf("a call over 16,000 values costs %v, %.1f× one over 1,000 (%v): the match reads below the top of the stack",
			deep, float64(deep)/float64(shallow), shallow)
	}
	if deep > 200*time.Microsecond {
		t.Errorf("a call over 16,000 values costs %v, want under 200µs", deep)
	}
}

// BenchmarkDispatchOverADeepStack is the plan's dispatch benchmark: `echo
// 1 ;` sixteen thousand times, its cost reported per call (§7 targets
// under 12 µs).
func BenchmarkDispatchOverADeepStack(b *testing.B) {
	const n = 16_000
	b.ReportAllocs()
	var elapsed time.Duration
	for range b.N {
		r, prog := echoProgram(b, n)
		start := time.Now()
		if _, err := core.NewTop(r).Run(prog); err != nil {
			b.Fatal(err)
		}
		elapsed += time.Since(start)
	}
	b.ReportMetric(float64(elapsed.Nanoseconds())/float64(b.N*n), "ns/call")
}
