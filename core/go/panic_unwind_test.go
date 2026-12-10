package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The panic path unwinds as the error path does (library manners,
// design/CLI-BASE-LAYER.0.md §6.5): a panic in a word's handler leaves the
// fn frames and loops it interrupted open on the tape, and every engine the
// panic passes through tears its own down before passing it on; the top
// engine contains it as an internal_error. Before, a session that survived
// the panic kept the function's parameter bound, and a context layer for
// each driven loop and literal the panic struck in. These are the panic
// twins of the error path's pins (TestRunErrorUnwindsLiveFrame,
// TestGroupErrorUnwindsFrameInside, TestNurRunFaultUnwindsLiveLoopIterator,
// TestSealedLiteralFaults).

// registerCpanic registers a 0-arg native whose handler panics: a host
// word with a bug.
func registerCpanic(r *Registry) {
	r.RegisterNativeFunc(NativeFunc{
		Name: "cpanic",
		Signatures: []Signature{{
			Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
				panic("cpanic boom")
			}),
			Returns: []*Type{}, BarrierPos: -1,
		}},
	})
}

// registerSubRun registers a 0-arg native that runs toks on a sub-engine of
// its own (New), as a word that runs a body does.
func registerSubRun(r *Registry, name string, toks []Value) {
	r.RegisterNativeFunc(NativeFunc{
		Name: name,
		Signatures: []Signature{{
			Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
				return New(reg).Run(toks)
			}),
			Returns: []*Type{}, BarrierPos: -1,
		}},
	})
}

// requireContainedPanic asserts err is the top engine's containment of
// cpanic's panic: an internal_error that keeps the panic's text.
func requireContainedPanic(t *testing.T, err error) {
	t.Helper()
	var be *BoruError
	if !errors.As(err, &be) || be.Code != "internal_error" || !strings.Contains(be.Detail, "cpanic boom") {
		t.Fatalf("want the panic contained as an internal_error, got %v", err)
	}
}

// requireSessionRuns asserts the registry still runs a program after the
// panic: the session survived it.
func requireSessionRuns(t *testing.T, r *Registry) {
	t.Helper()
	out, err := NewTop(r).Run([]Value{NewWord("cdub"), NewInteger(4)})
	if err != nil || len(out) != 1 || out[0].String() != "8" {
		t.Fatalf("the session must run on after the panic: cdub 4 = %v, %v", out, err)
	}
}

// TestRunPanicUnwindsLiveFrame: a panic inside a frame's body is contained
// by the top engine as an internal_error, and the frame open around it is
// torn down exactly once — the body-local defs, the per-call Args list and
// FnBaseline, the parameter — with the caller's own binding of the
// parameter's name intact.
func TestRunPanicUnwindsLiveFrame(t *testing.T) {
	r := covRegistry(t, registerCpanic)
	_, err := NewTop(r).Run(runErrorFrame(t, r, NewWord("cpanic")))
	requireContainedPanic(t, err)
	requireFrameTornDownOnce(t, r)
	requireSessionRuns(t, r)
}

// TestSubEnginePanicUnwindsAndPassesOn: an engine that does not contain a
// panic (New) still tears down the frames it holds open, then passes the
// panic on unchanged to whoever contains it.
func TestSubEnginePanicUnwindsAndPassesOn(t *testing.T) {
	r := covRegistry(t, registerCpanic)
	toks := runErrorFrame(t, r, NewWord("cpanic"))
	rec := func() (rec any) {
		defer func() { rec = recover() }()
		_, _ = New(r).Run(toks)
		return nil
	}()
	if rec != "cpanic boom" {
		t.Fatalf("want the panic passed on as it was raised, got %v", rec)
	}
	requireFrameTornDownOnce(t, r)
	requireSessionRuns(t, r)
}

// TestPanicThroughSubEngineUnwindsEachTape: a panic passes through every
// engine between the handler and the top one, and each tears down the frame
// open on its own tape — the top engine's when the panic struck in a body a
// word ran on a sub-engine, and the sub-engine's when the frame was there.
func TestPanicThroughSubEngineUnwindsEachTape(t *testing.T) {
	t.Run("frame on the top engine", func(t *testing.T) {
		r := covRegistry(t, registerCpanic)
		registerSubRun(r, "csub", []Value{NewWord("cpanic")})
		_, err := NewTop(r).Run(runErrorFrame(t, r, NewWord("csub")))
		requireContainedPanic(t, err)
		requireFrameTornDownOnce(t, r)
		requireSessionRuns(t, r)
	})
	t.Run("frame on the sub-engine", func(t *testing.T) {
		r := covRegistry(t, registerCpanic)
		registerSubRun(r, "csub", runErrorFrame(t, r, NewWord("cpanic")))
		_, err := NewTop(r).Run([]Value{NewWord("csub")})
		requireContainedPanic(t, err)
		requireFrameTornDownOnce(t, r)
		requireSessionRuns(t, r)
	})
}

// TestGroupPanicUnwindsFrameInside is NUR554's panic twin: a panic inside a
// frame a forward paren group's run spliced tears that frame down once, at
// every depth of group.
func TestGroupPanicUnwindsFrameInside(t *testing.T) {
	for _, depth := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("depth %d", depth), func(t *testing.T) {
			r := covRegistry(t, registerCpanic)
			_, err := NewTop(r).Run(groupedErrorFrame(t, r, depth, NewWord("cpanic")))
			requireContainedPanic(t, err)
			requireFrameTornDownOnce(t, r)
		})
	}
}

// TestRunPanicUnwindsLiveLoopIterator is the loop twin: a panic inside a
// live `for` region uninstalls the loop's iterator, as a fault there does.
func TestRunPanicUnwindsLiveLoopIterator(t *testing.T) {
	r := covRegistry(t, registerCpanic)
	r.Defs.Push("i", NewInteger(0)) // the loop's installed index
	loop := &Loop{Registry: r, IterName: "i", Current: 0, End: 2, Step: 1, IterDepth: 1}
	_, err := NewTop(r).Run([]Value{
		NewMark("cp-live"), NewWord("cpanic"), NewMoveCont("cp-live", "for loop", loop),
	})
	requireContainedPanic(t, err)
	if d := r.Defs.Depth("i"); d != 0 {
		t.Fatalf("a live loop's iterator must be uninstalled on the panic: depth %d", d)
	}
}

// TestPanicPopsTheContextLayersItLeftOpen: a driven loop's iteration runs
// under a context layer of its own, and so does a literal's sealed region;
// a panic in the body abandons each as a fault does (TestSealedLiteralFaults),
// so the registry's context stack is left as the run found it. Before, every
// such panic left a layer behind, under every later run of the session.
func TestPanicPopsTheContextLayersItLeftOpen(t *testing.T) {
	for _, c := range []struct {
		name string
		prog []Value
	}{
		{"in a driven loop's body", tlCall("tl", words("cpanic"), ints(1, 2))},
		{"in a literal's region", []Value{NewEvalList([]Value{NewInteger(1), NewWord("cpanic")}), NewWord("nidl")}},
		{"in a driven loop inside a literal", []Value{NewEvalList(tlCall("tl", words("cpanic"), ints(1))), NewWord("nidl")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := loopReg(t)
			registerCpanic(r)
			depth := r.Contexts.Depth()
			_, err := NewTop(r).Run(c.prog)
			requireContainedPanic(t, err)
			if got := r.Contexts.Depth(); got != depth {
				t.Fatalf("context layers after the panic: %d, want %d", got, depth)
			}
		})
	}
}

// TestUnwindAfterPanicLetsAFaultGo: the teardown runs on a tape the panic
// may have left mid-edit; a fault in the teardown itself is let go, so the
// panic being carried on is the one reported.
func TestUnwindAfterPanicLetsAFaultGo(t *testing.T) {
	r := covRegistry(t, nil)
	e := New(r)
	e.Tape = nil // a teardown that cannot read the tape faults
	e.unwindAfterPanic()
}
