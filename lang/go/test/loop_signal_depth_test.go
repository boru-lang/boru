package test

import (
	"testing"
	"time"

	"github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/lang/go/native"
)

// A break or a continue raised deep in a recursion is resolved in time
// linear in the depth. Two of its resolutions cost the square of the depth
// until 2026-12-09, and the survival lane's first runs found both, in
// programs it generated that ran for a minute or more or did not finish:
//
//   - A signal raised under argument groups nested deep — a function that
//     calls itself from an argument, `n add (f (n sub 1))` — abandons the
//     groups one at a time on its way out, and each abandon unwound frames
//     and driven loops from its group to the end of the tape, where every
//     level outside it still stood.
//   - A loop left by a signal at every level of a recursion through it
//     looked for its mark from the start of the tape, past every level
//     outside it.
//
// The kernel's tests pin each on its own (TestFlowOutOfDeepArgumentGroupsIsLinear,
// TestLoopSignalOutOfEveryLevelIsLinear); these run the shapes a program
// writes. The first three took 35 to 54 seconds each at these depths and
// take under one now; the closure's shape, run shallower for the memory its
// frames hold, took ten times as long as it does now.

// signalDepthLimit is how long each run here may take, four times as long
// under the race detector: the deepest took 15 seconds there, and under a
// second without it.
func signalDepthLimit() time.Duration {
	if raceDetector {
		return 80 * time.Second
	}
	return 20 * time.Second
}

func TestLoopSignalsFromDeepRecursionAreLinear(t *testing.T) {
	cases := []struct{ name, src, want string }{
		// The break at the bottom leaves 40,000 argument groups, each with
		// the frame of the call inside it, and the loop at the top takes it.
		{"a break out of argument groups",
			`def f fn [[n:Integer] [Any] [if (n gt 0) [n add (f (n sub 1))] [break]]] for 1 [f 40000] 'z'`, "'z'"},
		// Each level's loop is left by its own break once the call inside it
		// has returned.
		{"a while left by a break at every level",
			`def f fn [[n:Integer] [Any] [while [true] [if (n gt 0) [f (n sub 1) drop] end break] n]] f 20000`, "20000"},
		{"a for left by a continue at every level",
			`def f fn [[n:Integer] [Any] [for 1 [if (n gt 0) [f (n sub 1) drop] end continue] n]] f 20000`, "20000"},
		// The shape the lane wrote: each group holds a closure's frame and
		// the frame of the call that defined it, abandoned with the group.
		{"a closure's break out of argument groups",
			`def f fn [[n:Integer] [Any] [if (n gt 0) [def g (fn [[] [Any] [n add (f (n sub 1))]]) g] [break]]] for 1 [f 6000] 'z'`, "'z'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, err := lang.New(lang.Options{Tape: lang.TapeOptions{MaxGrows: 8}})
			if err != nil {
				t.Fatalf("lang.New: %v", err)
			}
			reg := a.NativeRegistry()
			args, baselines, contexts := reg.Args.Depth(), len(reg.FnBaselines), reg.Contexts.Depth()

			type result struct {
				out []native.Value
				err error
			}
			done := make(chan result, 1)
			start := time.Now()
			go func() {
				out, err := a.RunInterpValues(c.src)
				done <- result{out, err}
			}()
			var res result
			select {
			case res = <-done:
				t.Logf("ran in %s", time.Since(start))
			case <-time.After(signalDepthLimit()):
				t.Fatalf("took more than %s", signalDepthLimit())
			}
			if res.err != nil || rendered(res.out) != c.want {
				t.Fatalf("%s / %v, want %s", rendered(res.out), res.err, c.want)
			}

			// Every frame the signal left was unwound: no call's bindings
			// outlive it, and the per-call stacks are as they were.
			for _, name := range []string{"n", "g"} {
				if d := reg.Defs.Depth(name); d != 0 {
					t.Errorf("%d bindings of %s outlived their calls", d, name)
				}
			}
			if reg.Args.Depth() != args || len(reg.FnBaselines) != baselines || reg.Contexts.Depth() != contexts {
				t.Errorf("per-call stacks after the run: args %d, baselines %d, contexts %d; want %d, %d, %d",
					reg.Args.Depth(), len(reg.FnBaselines), reg.Contexts.Depth(), args, baselines, contexts)
			}
			if stack, runs := reg.EvalNesting(); stack != 0 || runs != 0 {
				t.Errorf("the nesting count holds %d bytes in %d runs after the run", stack, runs)
			}
		})
	}
}
