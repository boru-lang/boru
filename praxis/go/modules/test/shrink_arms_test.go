package test

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/stackform"
)

// Coverage the compiler lane's suites carried for the property shrinker
// (design/COMPILER-LANE-REMOVAL.0.md §4): its seam-driven error arms,
// restored over the interpreter-only shrinker signature. The registry the
// gen-program shrinker replays on is a parameter (seededRegistry), so a
// test passes one that fails.

// w9ParseTokens parses src into engine tokens for the shrink-helper bodies.
func w9ParseTokens(t *testing.T, src string) []core.Value {
	t.Helper()
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	return toks
}

// TestW9ShrinkFailingProgramArms drives shrinkFailingProgram's early error
// arms: the initial rand-instance failure, the empty-form guard and the
// per-candidate eval-registry failure.
func TestW9ShrinkFailingProgramArms(t *testing.T) {
	r := testRegistry(t)
	genBody := w9ParseTokens(t, "73")
	propBody := w9ParseTokens(t, "50 lt")

	// The initial seeded instance (boru:rand's Instance) fails: ok=false.
	origInst := seededRandInstance
	seededRandInstance = func(int64) (*core.OrderedMap, error) {
		return nil, errors.New("w9 inst boom")
	}
	if _, _, _, ok := shrinkFailingProgram(r, seeded, genBody, core.NewList(propBody), 1, 5); ok {
		t.Error("rand-instance failure should yield ok=false")
	}
	seededRandInstance = origInst

	// An empty gen body compiles to an empty StackForm: ok=false.
	if _, _, _, ok := shrinkFailingProgram(r, seeded, nil, core.NewList(propBody), 1, 5); ok {
		t.Error("empty gen body should yield ok=false")
	}

	// The per-candidate eval registry fails: every candidate is Invalid, no
	// improvement, ok=false (but the eval-registry arm ran).
	failing := func(int64) (*core.Registry, error) { return nil, errors.New("w9 reg boom") }
	if _, _, _, ok := shrinkFailingProgram(r, failing, genBody, core.NewList(propBody), 1, 5); ok {
		t.Error("eval-registry failure should yield ok=false")
	}
}

// TestW9ShrinkMaterialiseErrors drives shrinkFailingProgram's materialise
// error arms: the final eval-registry build and the final StackForm eval.
// Both are reached only after a SUCCESSFUL reduce, so a counting pass
// locates the materialise call and a second pass fails just it.
func TestW9ShrinkMaterialiseErrors(t *testing.T) {
	r := testRegistry(t)
	gen := w9ParseTokens(t, "73")
	prop := w9ParseTokens(t, "50 lt")
	const seed, maxSteps = int64(1), int64(200)

	// Fail the final (materialise) replay-registry build.
	regCalls := 0
	counting := func(s int64) (*core.Registry, error) { regCalls++; return seeded(s) }
	if _, _, _, ok := shrinkFailingProgram(r, counting, gen, core.NewList(prop), seed, maxSteps); !ok {
		t.Fatal("setup: expected a successful reduce that reaches materialise")
	}
	total := regCalls
	regCalls = 0
	failLast := func(s int64) (*core.Registry, error) {
		regCalls++
		if regCalls == total {
			return nil, errors.New("w9 materialise reg boom")
		}
		return seeded(s)
	}
	if _, _, _, ok := shrinkFailingProgram(r, failLast, gen, core.NewList(prop), seed, maxSteps); ok {
		t.Error("materialise registry failure should yield ok=false")
	}

	// Fail the final (materialise) StackForm eval call.
	origEval := stackformEval
	t.Cleanup(func() { stackformEval = origEval })
	evalCalls := 0
	stackformEval = func(reg *core.Registry, f *stackform.StackForm) ([]core.Value, error) {
		evalCalls++
		return origEval(reg, f)
	}
	if _, _, _, ok := shrinkFailingProgram(r, seeded, gen, core.NewList(prop), seed, maxSteps); !ok {
		stackformEval = origEval
		t.Fatal("setup: expected a successful reduce that reaches materialise")
	}
	totalE := evalCalls
	evalCalls = 0
	stackformEval = func(reg *core.Registry, f *stackform.StackForm) ([]core.Value, error) {
		evalCalls++
		if evalCalls == totalE {
			return nil, errors.New("w9 materialise eval boom")
		}
		return origEval(reg, f)
	}
	if _, _, _, ok := shrinkFailingProgram(r, seeded, gen, core.NewList(prop), seed, maxSteps); ok {
		t.Error("materialise eval failure should yield ok=false")
	}
}

// TestW9ShrinkFailingInputEvalError drives shrinkFailingInput's
// per-candidate StackForm-eval failure arm via the stackformEval seam.
func TestW9ShrinkFailingInputEvalError(t *testing.T) {
	r := testRegistry(t)
	propBody := w9ParseTokens(t, "50 lt")

	orig := stackformEval
	t.Cleanup(func() { stackformEval = orig })
	stackformEval = func(*core.Registry, *stackform.StackForm) ([]core.Value, error) {
		return nil, errors.New("w9 eval boom")
	}
	// A large integer generates shrink candidates; each candidate's eval
	// fails, so the reducer rejects them and the input stays unchanged.
	shrunk, _, _ := shrinkFailingInput(r, core.NewInteger(100), core.NewList(propBody), 5)
	if i, _ := shrunk.AsConcreteInteger(); i != 100 {
		t.Errorf("eval-failing shrink should leave the input at 100, got %d", i)
	}
	// Positive twin: with the real eval the input shrinks below 100.
	stackformEval = orig
	shrunk, _, _ = shrinkFailingInput(r, core.NewInteger(100), core.NewList(propBody), 50)
	if i, _ := shrunk.AsConcreteInteger(); i >= 100 {
		t.Errorf("a working eval should shrink the failing input, got %d", i)
	}
}

// A shrink candidate whose property answers something other than a Boolean
// is no counterexample: both reducers drop it, as they drop a candidate
// whose property raised. The property here fails (false) for every draw
// of the generator, from 10 up, and answers a String below 10, so each
// candidate below 10 — `r.int 0 0` from the program-level rewrites, 0 and
// 5 from the value-level ones — is dropped, and what is reported is a
// failing draw, never a value the property did not fail.
func TestCheckPropShrinkDropsANonBooleanAnswer(t *testing.T) {
	r := testRegistry(t)
	src := `Test.check-prop "small" [r.int 10 100] [if [lt 10] ['small'] [false]] 1 1 200`
	res := runTestBoru(t, r, src)
	m, err := core.AsMap(res[len(res)-1])
	if err != nil {
		t.Fatalf("result is not a map: %v", res)
	}
	field := func(k string) core.Value { v, _ := m.Get(k); return v }
	if ok, _ := addrOf(field("ok")).AsConcreteBoolean(); ok {
		t.Fatal("the property fails every draw from 10 up: want ok=false")
	}
	if e := field("error"); !core.IsNone(&e) {
		t.Fatalf("the failure is the property's false, not an error: %v", e)
	}
	shrunk, err := addrOf(field("shrunk-input")).AsConcreteInteger()
	if err != nil || shrunk < 10 {
		t.Fatalf("shrunk-input = %v (%v), want a failing draw, 10 or more", field("shrunk-input"), err)
	}
}
