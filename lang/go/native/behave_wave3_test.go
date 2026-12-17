package native

import (
	"strings"
	"testing"
)

// Wave-3 coverage for native_behave.go (the behave word, the sig
// validators, and the userBehavior capability wrapper). The program
// shapes mirror lang/go/test/behave.tsv, run here in the native package
// so the handlers count toward its self-coverage.

func w3Behave(t *testing.T, src string) (string, error) {
	t.Helper()
	return w3Run(t, w3TypeReg(), src)
}

func w3BehaveWant(t *testing.T, src, want string) {
	t.Helper()
	got, err := w3Behave(t, src)
	if err != nil {
		t.Fatalf("%q: unexpected error: %v", src, err)
	}
	if got != want {
		t.Errorf("%q = %q, want %q", src, got, want)
	}
}

func w3BehaveErr(t *testing.T, src, substr string) {
	t.Helper()
	_, err := w3Behave(t, src)
	if err == nil {
		t.Fatalf("%q: expected error containing %q, got none", src, substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Errorf("%q: error %q does not contain %q", src, err.Error(), substr)
	}
}

// ---- behave compare ----

func TestW3BehaveCompare(t *testing.T) {
	base := `def Person class {age:Integer}
behave compare/q (fn [[Person Person] [Integer] [(a 'age' get) (b 'age' get) sub]])
def alice (make Person {age:30})
def bob (make Person {age:25})
`
	w3BehaveWant(t, base+`alice bob lt`, `false`)
	w3BehaveWant(t, base+`bob alice lt`, `true`)
	w3BehaveWant(t, base+`alice alice lte`, `true`)
}

func TestW3BehaveCompareRejections(t *testing.T) {
	w3BehaveErr(t, `def P class {age:Integer} behave compare/q (fn [[P Integer] [Integer] [42]])`,
		"both params must be the same type")
	w3BehaveErr(t, `def P class {age:Integer} behave compare/q (fn [[P] [Integer] [42]])`,
		"must take 2 args")
	w3BehaveErr(t, `def P class {age:Integer} behave compare/q (fn [[P P] [String] ['x']])`,
		"return Integer")
	w3BehaveErr(t, `behave compare/q (fn [[Integer Integer] [Integer] [0]])`,
		"builtin")
	w3BehaveErr(t, `behave bogus/q (fn [[Integer Integer] [Integer] [0]])`,
		"unknown behavior")
	// A body error propagates through the Comparer.
	w3BehaveErr(t, `def F class {x:Integer}
behave compare/q (fn [[F F] [Integer] [quux]])
def v1 (make F {x:1}) def v2 (make F {x:2}) v1 v2 lt`, "quux")
	// A body whose runtime result is not an Integer is loud.
	w3BehaveErr(t, `def G class {x:Integer}
behave compare/q (fn [[G G] [Integer] [drop drop 'nope']])
def v1 (make G {x:1}) def v2 (make G {x:2}) v1 v2 lt`, "")
	// The fn arg must be a Function value: pure/go/behave_test.go calls
	// the handler directly, as dispatch gates non-functions away.
}

// ---- behave canon ----

func TestW3BehaveCanon(t *testing.T) {
	w3BehaveWant(t, `def Person class {name:String age:Integer}
behave canon/q (fn [[Person] [String] [(a 'name' get)]])
make Person {name:'Alice' age:30}`, `Alice`)
	// String-form behavior name takes the TString sig.
	w3BehaveWant(t, `def Q class {name:String}
behave "canon" (fn [[Q] [String] [(a 'name' get)]])
make Q {name:'Zed'}`, `Zed`)
	// All slots coexist: compare still works after canon installed.
	w3BehaveWant(t, `def Item class {n:Integer}
behave compare/q (fn [[Item Item] [Integer] [(a 'n' get) (b 'n' get) sub]])
behave canon/q (fn [[Item] [String] [(a 'n' get) ' (item)' add]])
def i1 (make Item {n:1}) def i9 (make Item {n:9})
i1 i9 lt`, `true`)
	// Match / Equal delegate through the wrapper after install.
	w3BehaveWant(t, `def R class {x:Integer}
behave canon/q (fn [[R] [String] ['r']])
def v (make R {x:1})
(v is R) (v eq v)`, `true true`)
}

func TestW3BehaveCanonRejections(t *testing.T) {
	w3BehaveErr(t, `def P class {name:String} behave canon/q (fn [[P P] [String] ['x']])`,
		"1 arg")
	w3BehaveErr(t, `def P class {name:String} behave canon/q (fn [[P] [Integer] [42]])`,
		"return String")
	// A canon body that errors at render time surfaces as an inline
	// canon-error marker, not a crash.
	got, err := w3Behave(t, `def P class {x:Integer}
behave canon/q (fn [[P] [String] [quux]])
make P {x:1}`)
	if err != nil {
		t.Fatalf("canon-error render: %v", err)
	}
	if !strings.Contains(got, "canon-error") {
		t.Errorf("canon body error should render inline, got %q", got)
	}
	// A canon body that returns a non-String at run time is the same shape.
	got, err = w3Behave(t, `def P2 class {x:Integer}
behave canon/q (fn [[P2] [String] [drop 42]])
make P2 {x:1}`)
	if err != nil {
		t.Fatalf("canon non-string render: %v", err)
	}
	if !strings.Contains(got, "canon-error") {
		t.Errorf("canon non-String body should render canon-error, got %q", got)
	}
}

// ---- behave nodify ----

func TestW3BehaveNodify(t *testing.T) {
	// The slot takes a function of one parameter. (No word of the
	// language reads the slot: its readers were boru:struct-util's
	// jsonify and nodify, which are gone.)
	w3BehaveErr(t, `def F class {x:Integer} behave nodify/q (fn [[F F] [Any] [42]])`,
		"1 arg")
}

// ---- behave unify ----

func TestW3BehaveUnify(t *testing.T) {
	w3BehaveWant(t, `def Item refine Integer
behave unify/q (fn [[a:Item b:Item] [Any] [a b add]])
def x:Item 3
def y:Item 4
x unify y`, `7 true`)
	// None signals unification failure.
	w3BehaveWant(t, `def Item refine Integer
behave unify/q (fn [[a:Item b:Item] [Any] [None]])
def x:Item 3
def y:Item 4
x unify y`, `'~unify-fail' false`)
	// Output-type validation: a value outside the target family is loud.
	got, err := w3Behave(t, `def Item refine Integer
behave unify/q (fn [[a:Item b:Item] [Any] ["bogus-string"]])
def x:Item 3
def y:Item 4
x unify y`)
	if err != nil {
		t.Fatalf("unify bogus output: %v", err)
	}
	if !strings.HasSuffix(got, `false`) {
		t.Errorf("unify with out-of-family body result should fail, got %q", got)
	}
	// A body error is a unify failure, not a crash.
	got, err = w3Behave(t, `def Item refine Integer
behave unify/q (fn [[a:Item b:Item] [Any] [quux]])
def x:Item 3
def y:Item 4
x unify y`)
	if err != nil {
		t.Fatalf("unify body error: %v", err)
	}
	if !strings.HasSuffix(got, `false`) {
		t.Errorf("unify with erroring body should fail, got %q", got)
	}
}

func TestW3BehaveUnifyRejections(t *testing.T) {
	w3BehaveErr(t, `def Item refine Integer behave unify/q (fn [[a:Item] [Item] [a]])`,
		"must take 2 args")
	w3BehaveErr(t, `def Item refine Integer def Other refine Integer behave unify/q (fn [[a:Item b:Other] [Item] [a]])`,
		"same type")
	w3BehaveErr(t, `def Item refine Integer behave unify/q (fn [[a:Item b:Item] [String] [a]])`,
		"return type must match")
}
