package native

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// Typed-container tag retention + write enforcement
// (design/TYPED-CONTAINER-TAG-RETENTION.0.md). A concrete {:T} map / [:T]
// list RETAINS its element constraint (Value.elem) while staying concrete,
// so a non-conforming write is a type_error at BOTH runtime and check, and
// a conforming write keeps the tag (so chained writes stay enforced).

func tcRun(t *testing.T, src string) ([]Value, error) {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	toks, perr := parser.Parse(src)
	if perr != nil {
		t.Fatalf("parse %q: %v", src, perr)
	}
	return NewTop(r).Run(toks)
}

func tcCheck(t *testing.T, src string) *Registry {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	r.Check.Mode = true
	toks, perr := parser.Parse(src)
	if perr != nil {
		t.Fatalf("parse %q: %v", src, perr)
	}
	if _, rerr := NewTop(r).Run(toks); rerr != nil {
		t.Fatalf("check run %q: %v", src, rerr)
	}
	return r
}

func tcHasTypeError(r *Registry, substr string) bool {
	for _, d := range r.Check.Diagnostics {
		if d.Code == "type_error" && strings.Contains(d.Detail, substr) {
			return true
		}
	}
	return false
}

// tcValue runs src (tcRun) and returns its final value.
func tcValue(t *testing.T, src string) Value {
	t.Helper()
	out, err := tcRun(t, src)
	if err != nil || len(out) == 0 {
		t.Fatalf("[%s] run: %v, %v", src, out, err)
	}
	return out[len(out)-1]
}

// --- R1: construction retains the exact element constraint ---

func TestTypedContainerRetainsElem(t *testing.T) {
	cases := []struct {
		src  string
		want *Type
	}{
		{`def m:{:Integer} {a:1} m`, TInteger},
		{`def m:{:Boolean} {a:true} m`, TBoolean},
		{`def m:{:String} {a:"x"} m`, TString},
		{`def xs:[:Integer] [1 2 3] xs`, TInteger},
	}
	for _, tc := range cases {
		out, err := tcRun(t, tc.src)
		if err != nil {
			t.Fatalf("[%s] run: %v", tc.src, err)
		}
		v := out[len(out)-1]
		if !core.IsConcrete(&v) {
			t.Errorf("[%s] retained value is not concrete", tc.src)
		}
		c, ok := v.ElemConstraint()
		if !ok {
			t.Fatalf("[%s] no element constraint retained", tc.src)
		}
		if !c.Equal(tc.want) {
			t.Errorf("[%s] elem = %s, want %s", tc.src, c.Parent().String(), tc.want.String())
		}
	}
}

// An untyped container carries NO tag — the negative case.
func TestUntypedContainerNoElem(t *testing.T) {
	for _, src := range []string{`{a:1}`, `[1 2 3]`, `def m:{:Any} {a:1} m`} {
		out, err := tcRun(t, src)
		if err != nil {
			t.Fatalf("[%s] run: %v", src, err)
		}
		if _, ok := out[len(out)-1].ElemConstraint(); ok {
			t.Errorf("[%s] unexpectedly carries an element tag", src)
		}
	}
}

// --- R2: runtime write enforcement ---

func TestTypedMapWriteRejectRuntime(t *testing.T) {
	for _, src := range []string{
		`def m:{:Integer} {a:1} (m set b/q "wrong")`,
		`def m:{:Integer} {a:1} (m set "b" "wrong")`,
		`def m:{:Integer} {a:1} (m set b/q 2.5)`, // Float rejected — exact element type
		`def m:{:String} {a:"x"} (m set b/q 9)`,
	} {
		_, err := tcRun(t, src)
		if err == nil {
			t.Errorf("[%s] expected a runtime type_error, got none", src)
			continue
		}
		if !strings.Contains(err.Error(), "does not conform to element type") {
			t.Errorf("[%s] wrong error: %v", src, err)
		}
	}
}

func TestTypedListWriteRejectRuntime(t *testing.T) {
	_, err := tcRun(t, `def xs:[:Integer] [1 2 3] (xs set 0 "wrong")`)
	if err == nil || !strings.Contains(err.Error(), "does not conform to element type Integer") {
		t.Fatalf("expected [:Integer] write reject, got %v", err)
	}
}

func TestTypedContainerWriteConformingRuntime(t *testing.T) {
	// Conforming writes succeed AND the result keeps the tag.
	out, err := tcRun(t, `def m:{:Integer} {a:1} (m set b/q 2)`)
	if err != nil {
		t.Fatalf("conforming write: %v", err)
	}
	res := out[len(out)-1]
	c, ok := res.ElemConstraint()
	if !ok || !c.Equal(TInteger) {
		t.Errorf("conforming set result lost its {:Integer} tag (ok=%v)", ok)
	}
	out2, err2 := tcRun(t, `def xs:[:Integer] [1 2 3] (xs set 0 9)`)
	if err2 != nil {
		t.Fatalf("conforming list write: %v", err2)
	}
	if c2, ok2 := out2[len(out2)-1].ElemConstraint(); !ok2 || !c2.Equal(TInteger) {
		t.Errorf("conforming list set result lost its [:Integer] tag")
	}
}

// A chained write is enforced because the inner set's result keeps the tag.
func TestTypedMapChainedWriteRejectRuntime(t *testing.T) {
	_, err := tcRun(t, `def m:{:Integer} {a:1} ((m set b/q 2) set c/q "x")`)
	if err == nil || !strings.Contains(err.Error(), "does not conform to element type Integer") {
		t.Fatalf("expected chained write reject, got %v", err)
	}
}

// An untyped map is unchanged — heterogeneous writes are accepted.
func TestUntypedMapWriteAllowedRuntime(t *testing.T) {
	out, err := tcRun(t, `def m {a:1} (m set b/q "wrong")`)
	if err != nil {
		t.Fatalf("untyped write should succeed: %v", err)
	}
	if _, ok := out[len(out)-1].ElemConstraint(); ok {
		t.Errorf("untyped map write produced a tagged result")
	}
}

// --- R2: check-mode enforcement (the RuntimeMirror) ---

func TestTypedMapWriteRejectCheck(t *testing.T) {
	r := tcCheck(t, `def m:{:Integer} {a:1} (m set b/q "wrong")`)
	if !tcHasTypeError(r, "does not conform to element type Integer") {
		t.Errorf("expected a check type_error, got %+v", r.Check.Diagnostics)
	}
}

func TestTypedListWriteRejectCheck(t *testing.T) {
	r := tcCheck(t, `def xs:[:Integer] [1 2 3] (xs set 0 "wrong")`)
	if !tcHasTypeError(r, "does not conform to element type Integer") {
		t.Errorf("expected a check type_error for [:T], got %+v", r.Check.Diagnostics)
	}
}

// A non-conforming BODY value fails construction outright — the unify origin's
// error path (the tag is never minted on a rejected container).
func TestTypedContainerConstructionRejects(t *testing.T) {
	for _, src := range []string{
		`def m:{:Integer} {a:"s"}`,  // map element mismatch
		`def xs:[:Integer] [1 "s"]`, // list element mismatch
	} {
		_, err := tcRun(t, src)
		if err == nil || !strings.Contains(err.Error(), "does not unify with declared type") {
			t.Errorf("[%s] expected construction type error, got %v", src, err)
		}
	}
}

// A write INSIDE a fn body is enforced at runtime but the checker stays
// conservative (atUncaughtTopLevel is false) — no check diagnostic here.
func TestTypedContainerWriteBodyCheckConservative(t *testing.T) {
	r := tcCheck(t, `def probe fn [[m:{:Integer}] [Map] [(m set b/q "wrong")]] def t:{:Integer} {a:1} (probe t)`)
	if tcHasTypeError(r, "does not conform to element type") {
		t.Errorf("body write should be check-conservative, got %+v", r.Check.Diagnostics)
	}
}

// --- R3: chained writes ---

// The set residual retains the element tag, so a CHAINED / BOUND write is
// caught in check mode too (mirrors the runtime — Codex review #2).
func TestChainedWriteCheckMode(t *testing.T) {
	r := tcCheck(t, `def m:{:Integer} {a:1} ((m set b/q 2) set c/q "wrong")`)
	if !tcHasTypeError(r, "does not conform to element type Integer") {
		t.Errorf("chained check-mode write should be flagged: %+v", r.Check.Diagnostics)
	}
	r2 := tcCheck(t, `def m:{:Integer} {a:1} def m2 (m set b/q 2) (m2 set c/q "wrong")`)
	if !tcHasTypeError(r2, "does not conform to element type Integer") {
		t.Errorf("bound-then-write check should be flagged: %+v", r2.Check.Diagnostics)
	}
	// A conforming chained write stays silent.
	r3 := tcCheck(t, `def m:{:Integer} {a:1} ((m set b/q 2) set c/q 3)`)
	if tcHasTypeError(r3, "does not conform") {
		t.Errorf("conforming chained write should be silent: %+v", r3.Check.Diagnostics)
	}
}

// A conforming write is silent; an untyped map write is silent.
func TestTypedContainerWriteCheckNegatives(t *testing.T) {
	for _, src := range []string{
		`def m:{:Integer} {a:1} (m set b/q 2)`, // conforming
		`def m {a:1} (m set b/q "wrong")`,      // untyped
		// non-concrete written value (a gradual fn result) — can't be
		// statically judged, so the check stays silent (runtime re-checks).
		`def f fn [[] [Any] [1]] def m:{:Integer} {a:1} (m set b/q (f))`,
	} {
		r := tcCheck(t, src)
		if tcHasTypeError(r, "does not conform to element type") {
			t.Errorf("[%s] unexpected check type_error: %+v", src, r.Check.Diagnostics)
		}
	}
}
