package test

import (
	"strings"
	"testing"
)

// Generic-types core tests (design/legacy/GENERICS.10.ignore Phase 1) — the
// invariants the TSV battery can't reach: placeholder-binding
// hygiene across success and failure paths (plan decision D1), and
// nested-schema binding isolation.

// genSteps runs steps on a fresh registry and returns the final
// result, the registry, and any error.
func genSteps(t *testing.T, steps []string) error {
	t.Helper()
	_, err := runNativeSteps(t, nil, steps)
	return err
}

// TestGenBindingLifecycle pins D1: every placeholder binding `gen`
// pushes is popped again — after a successful schema def, after a
// failed constraint, and after an orphaned gen — so the parameter
// names never leak into the surrounding scope.
func TestGenBindingLifecycle(t *testing.T) {
	// Success path: T must be unbound after the def completes.
	err := genSteps(t, []string{
		`def Box gen [T] refine Record [value:T]`,
		`Box of [Integer]`,
		`T`, // would resolve if the placeholder leaked
	})
	if err == nil || !strings.Contains(err.Error(), "undefined word") {
		t.Errorf("success path: placeholder T leaked (err=%v)", err)
	}

	// Failure path: a failing gen entry pops what it pushed.
	err = genSteps(t, []string{
		`do [gen [T t] refine Record [x:T]]`, // lowercase t errors inside gen
		`T`,
	})
	if err == nil || !strings.Contains(err.Error(), "undefined word") {
		t.Errorf("failed-gen path: placeholder T leaked (err=%v)", err)
	}

	// Orphan path: a gen no constructor ever consumes errors loudly
	// at the top-level end-of-run drain (which also pops the
	// placeholder bindings). The drain is deliberately top-level-only
	// — sub-runs (do bodies, arg auto-evaluation) legitimately execute
	// while a spec is pending — so the orphan error surfaces at run
	// end, not inside the do.
	err = genSteps(t, []string{
		`do [gen [T]]`,
	})
	if err == nil || !strings.Contains(err.Error(), "gen_without_constructor") {
		t.Errorf("orphan path: want loud gen_without_constructor at run end, got %v", err)
	}
}

// TestGenNestedSchemaBindings pins binding isolation: a schema whose
// field carries an fnsig over the OUTER parameter must not pop the
// outer bindings when the inner constructor finishes — only the
// GenSpec-consuming constructor pops, and only its own names.
func TestGenNestedSchemaBindings(t *testing.T) {
	res, err := runNativeSteps(t, nil, []string{
		`def A gen [T] refine Record [f:(fnsig [[T] [T]]) x:T]`,
		`A of [Integer]`,
	})
	if err != nil {
		t.Fatalf("nested fnsig over outer parameter: %v", err)
	}
	if len(res) != 1 {
		t.Fatalf("want 1 result, got %d", len(res))
	}
	s := res[0].String()
	// Both the fn-shape field and the scalar field substituted.
	if !strings.Contains(s, "x:Integer") {
		t.Errorf("outer parameter did not substitute into x: %s", s)
	}
}

// TestGenFnCallBindingAlignment pins the Phase-4 per-call lifecycle:
// nested generic calls install their T bindings AFTER the body's def
// snapshot (InstallGenCallBindings) so the existing DefCleanup
// truncation tears them down in lockstep with params and locals —
// the inner call's binding must not survive into the outer body, and
// nothing leaks after the outermost call returns.
func TestGenFnCallBindingAlignment(t *testing.T) {
	res, err := runNativeSteps(t, nil, []string{
		`def Box gen [T] class {value:T}`,
		`def boxfirst gen [T] fn [[xs:[:T]] [Any] [make (Box of [T]) {value:(xs get 0)}]]`,
		// outerg calls boxfirst with a STRING list mid-body, then
		// resolves its own T again — the outer binding (Integer) must
		// still be in force after the inner call returns.
		`def outerg gen [T] fn [[x:T] [Any] [(boxfirst ["s"]) drop (typeof (make (Box of [T]) {value:x}))]]`,
		`outerg 7`,
	})
	if err != nil {
		t.Fatalf("nested generic calls: %v", err)
	}
	if len(res) != 1 || res[0].String() != "Box of [Integer]" {
		t.Errorf("outer T binding corrupted by inner call: got %v", res)
	}

	// After the calls, T is gone from the surrounding scope.
	err = genSteps(t, []string{
		`def Box gen [T] class {value:T}`,
		`def boxit gen [T] fn [[x:T] [Any] [make (Box of [T]) {value:x}]]`,
		`def b (boxit 42)`,
		`T`,
	})
	if err == nil || !strings.Contains(err.Error(), "undefined word") {
		t.Errorf("per-call T binding leaked past the call (err=%v)", err)
	}
}

// TestModuleWrapperSigBodyPairing pins the execFnDefLiteral
// sub-registry fix: a module-preamble fn with two SAME-ARITY
// The declared returns are [String] because the bodies return strings.
// They read [Boolean] until NUR069 made the CallBoru path enforce a
// declared return, which surfaced the mismatch — the fixture had been
// lying about its own contract, and nothing asked.
//
// overloads must run the body belonging to the signature
// matchSignature selected — the old arity-only pick ran the FIRST
// 3-arg body with the OTHER sig's args (surfaced by Phase 8's
// generic-plus-catch-all apply-op shape).
func TestModuleWrapperSigBodyPairing(t *testing.T) {
	res, err := runNativeSteps(t, nil, []string{
		`import module [
		   def Comparable surface {cmp: (fnsig [[Self Self] [Integer]])}
		   Integer exposes Comparable
		   def aop gen [(T extends Comparable)] fn [[rhs:T op:String lhs:T] [String] ["bounded"] [rhs:Any op:String lhs:Any] [String] ["catchall"]]
		   export "M" {aop: aop/v}
		 ]`,
		`[(M.aop 3 "x" 5) (M.aop {a:1} "x" 5)]`,
	})
	if err != nil {
		t.Fatalf("module two-overload dispatch: %v", err)
	}
	if len(res) != 1 || res[0].String() != `['bounded' 'catchall']` {
		t.Errorf("sig/body pairing: got %v, want ['bounded' 'catchall']", res)
	}
}

// TestGenMemoIdentity pins D4: repeated instantiation with the same
// canonical args yields the same body value (teq via the spec rows;
// here the Go-side identity of the memoised instantiation).
func TestGenMemoIdentity(t *testing.T) {
	res, err := runNativeSteps(t, nil, []string{
		`def Box gen [T] refine Record [value:T]`,
		`(Box of [Integer]) teq (Box of [Integer])`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].String() != "true" {
		t.Errorf("memo identity: got %v", res)
	}
}

// TestGenRefusesABoundThatReachesItsParameter pins NUR498's refusal
// through the `gen` word. A parameter asks its bound whether it admits
// a value; a bound that is the parameter, a union with it or a
// complement of it asked the parameter back about the same value, and
// that walk overflowed the Go stack — it ended the process, so no test
// could hold the old behaviour. `gen` refuses such a bound where it is
// declared, pops the placeholders it pushed, and leaves the next `gen`
// as it was. The other half: a bound that holds its parameter inside a
// container is declared, instantiated and asked as before.
func TestGenRefusesABoundThatReachesItsParameter(t *testing.T) {
	for _, tc := range []struct{ bound, detail string }{
		{`T`, `gen: parameter T: its bound T reaches T itself`},
		{`(T tor Integer)`, `gen: parameter T: its bound Integer tor T reaches T itself`},
		{`(tnot T)`, `gen: parameter T: its bound tnot T reaches T itself`},
		{`(tany [T Integer String])`, `reaches T itself`},
		{`(def Looped (T tor Integer) Looped)`, `gen: parameter T: its bound Looped reaches T itself`},
		{`(refine T)`, `gen: parameter T: its bound is a type under T`},
		{`(def Under (refine T) end Under)`, `gen: parameter T: its bound Under is a type under T`},
		// A parameter declared inside this one's entry may name this one in
		// its own bound: the reach goes through that bound.
		{`(def Inner gen [(U extends (T tor Integer))] refine Record [{u:(def LeakU U end U)}] end LeakU)`,
			`gen: parameter T: its bound U reaches T itself`},
	} {
		err := genSteps(t, []string{`def B gen [(T extends ` + tc.bound + `)] refine Record [{a:T}]`})
		if err == nil || !strings.Contains(err.Error(), "[boru/bound_cycle]") || !strings.Contains(err.Error(), tc.detail) {
			t.Errorf("(T extends %s): want bound_cycle %q, got %v", tc.bound, tc.detail, err)
		}
	}

	// The refusal is an ordinary error: `do` traps it, the placeholder is
	// popped, the schema was never bound, and a later `gen` is unharmed.
	res, err := runNativeSteps(t, nil, []string{
		`def trapped (do [def B gen [(T extends (T tor Integer))] refine Record [{a:T}]])`,
		`def C gen [(T extends ([:T] tor Integer))] refine Record [{a:T}]`,
		`[(trapped dot code) (make (C of [Integer]) {a:5})]`,
	})
	if err != nil {
		t.Fatalf("after a trapped refusal: %v", err)
	}
	if len(res) != 1 || res[0].String() != `[bound_cycle {a:5}]` {
		t.Errorf("after a trapped refusal: got %v, want [bound_cycle {a:5}]", res)
	}
	for _, name := range []string{`T`, `B`} {
		err = genSteps(t, []string{
			`do [def B gen [(T extends (T tor Integer))] refine Record [{a:T}]]`,
			name,
		})
		if err == nil || !strings.Contains(err.Error(), "undefined word") {
			t.Errorf("a refused gen left %s bound (err=%v)", name, err)
		}
	}

	// Not refused: the parameter inside a container, and a union whose
	// alternative is a NEWTYPE of the parameter — a newtype is asked by
	// its tag, so it asks nothing back.
	res, err = runNativeSteps(t, nil, []string{
		`def f gen [(T extends ([:T] tor Integer))] fn [[x:T] [Any] [x]]`,
		`def g gen [(T extends ((refine T) tor Integer))] fn [[x:T] [Any] [x]]`,
		`[(f 5) (f [[]]) (g 5) (do [f 'x'] dot code) (do [g 'x'] dot code)]`,
	})
	if err != nil {
		t.Fatalf("a bound that holds its parameter: %v", err)
	}
	if len(res) != 1 || res[0].String() != `[5 [[]] 5 signature_error signature_error]` {
		t.Errorf("a bound that holds its parameter: got %v", res)
	}
}
