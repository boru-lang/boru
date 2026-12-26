package core

import "testing"

// sinkUn is a call that completes late: `un` takes one unnamed argument
// and its body is `sink 0`. Usurped and handed a function (`un/u
// negq/uv`), its call completes where the input, or the group it stands
// in, ends.
const sinkUn = "def un fn( _ Any Any [ sink 0 ] ) ; "

// sinkRegistry is the corpus registry and two words, over a tape of 8,192
// cells. `sink n` never returns: it answers a group holding a counted loop
// of one round whose body is `sink (n+1) after breakq` — the next level's
// call and then, were that call to return, `after` and a break out of the
// loop. `after` counts its runs in *ran. A level's call is the one edit
// that makes the tape longer, so it is the call the tape's ceiling
// refuses. The tape is small because a group's re-run at its close looks
// for the close again after every word it steps (findCloseParenAfter):
// time quadratic in the depth, whether or not the tape runs out.
func sinkRegistry(t *testing.T, ran *int) *Registry {
	t.Helper()
	r := coreSpecRegistry(t)
	r.Register("after", Signature{
		Returns: []*Type{},
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			*ran++
			return nil, nil
		}),
		BarrierPos: 0,
	})
	r.Register("sink", Signature{
		Params: []FnParam{{Name: "n", Type: TInteger}},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			n, _ := AsInteger(a[0])
			body := NewList([]Value{NewWord("sink"), NewOpenParen(), NewInteger(n + 1), NewCloseParen(), NewWord("after"), NewWord("breakq")})
			loop, err := coreSpecFor(reg, "forq", 0, 1, 1, body)
			if err != nil {
				return nil, err
			}
			return append(append([]Value{NewOpenParen()}, loop...), NewCloseParen()), nil
		}),
		BarrierPos: 1,
	})
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	r.TapeConfig = TapeConfig{InitialSize: 1 << 10, MaxGrows: 3, GrowthFactor: 2}
	return r
}

// TestTapeSpentEndsEveryStepLoop pins where a run ends once its tape has
// run out: at the step that ran it out, on whichever loop was stepping.
// The tape drops the edit its ceiling refuses, so the call that edit was
// did not happen, and what stands after it on the tape is the rest of
// every level already open. The main loop and a sealed region's refused
// the next step; the three loops that step tokens off the main loop did
// not, and stepped that rest: each level's `after`, and each level's break
// out of its loop, which then counted the whole group it stands in over
// for the loop — a recursion run out inside an argument group ended
// tape_exhausted only after work quadratic in its depth: 201 seconds
// under the survival lane's tape ceiling, where the refusal takes a
// second and a half (NUR571). No call of `sink` returns, so
// `after` runs only when the engine steps on past a call that did not
// happen: its count is the words a program ran after its run had failed.
func TestTapeSpentEndsEveryStepLoop(t *testing.T) {
	for _, c := range []struct{ loop, prog string }{
		{"the main loop", "sink 0"},
		{"a sealed literal's loop", "[ sink 0 ]"},
		// The recursion stands in the group a word waits for, and the
		// group's own loop steps it (evalParenGroupAt).
		{"an argument group's loop", "negq ( sink 0 )"},
		// The usurped call completes at the end of the input, and the body
		// it splices is stepped there (resolveOrphanedForwards).
		{"the steps after a call completed at the end of the input", sinkUn + "un/u negq/uv"},
		// In a group it completes at the group's close, which steps the
		// body (stepCloseParen).
		{"a group's re-run at its close", sinkUn + "( un/u negq/uv )"},
	} {
		ran := 0
		if got := evalCoreSpec(t, sinkRegistry(t, &ran), "run "+c.prog); got != "ERROR:tape_exhausted" {
			t.Errorf("a recursion that runs the tape out on %s: %s, want ERROR:tape_exhausted", c.loop, got)
		}
		if ran != 0 {
			t.Errorf("a recursion that runs the tape out on %s: %d words ran after a call that never returned", c.loop, ran)
		}
	}
}

// An argument group's loop asks once more as it ends. The step that ran
// the tape out may be the last the loop takes — the group's own close, or
// the step the run's count ends on — and then no next step asks: the
// group would answer its caller as evaluated, and the word waiting for it
// would run on what the tape dropped. Here the tape has run out and the
// run's count is spent, so the loop takes no step at all, and the refusal
// is the tape's, not the count's.
func TestTapeSpentAtAnArgumentGroupsEnd(t *testing.T) {
	e := NewTop(covRegistry(t, nil))
	e.Tape = NewTapeWith([]Value{NewOpenParen(), NewInteger(1), NewCloseParen()},
		TapeConfig{InitialSize: 3, MaxGrows: 1, GrowthFactor: 1.01}, nil)
	e.Tape.Insert(3, NewInteger(9))
	if !e.Tape.Exhausted() {
		t.Fatal("an insert past the ceiling runs the tape out")
	}
	e.meter = &runMeter{limit: 3}
	e.meter.used.Store(3)
	if be, ok := e.evalParenGroupAt(0).(*BoruError); !ok || be.Code != "tape_exhausted" {
		t.Fatalf("err = %v, want tape_exhausted", be)
	}
}
