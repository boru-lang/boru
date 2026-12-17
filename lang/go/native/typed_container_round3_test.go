package native

import (
	"strings"
	"testing"
)

// Codex round-3 fixes (design/TYPED-CONTAINER-TAG-RETENTION.0.md):
//
//	#1 param-boundary retag — a {:T}/[:T] argument binds TAGGED, so a write
//	   inside the fn body is enforced at runtime (compiled AND interpreted).
//	#2 inject re-tags its rebuilt container against the data template's {:T}.
//	#3 a flex chained-check residual retains the tag (a second write is caught).
//	#4 the copy / reorder stdlib ops (reverse / take / shed / unique / sort /
//	   sortby / slice / filter) retain the source element tag so a downstream
//	   write stays enforced and a downstream read narrows.

// --- #1: param-body write enforcement ---

// A write into a {:T}/[:T] PARAM is enforced at runtime, because the param now
// binds the argument tagged (RetagTypedContainerParam). Both a plain and a flex
// argument are tagged.
func TestParamBodyWriteEnforcedRuntime(t *testing.T) {
	for _, src := range []string{
		`def p fn [[m:{:Integer}] [Map] [(m set b/q "wrong")]] def t:{:Integer} {a:1} (p t)`,
		`def p fn [[xs:[:Integer]] [List] [(xs set 0 "wrong")]] def t:[:Integer] [1 2 3] (p t)`,
		// a flex argument is tagged too — the body write still rejects
		`def p fn [[m:{:Integer}] [Map] [(m set b/q "wrong")]] def t:{:Integer} (flex {a:1}) (p t)`,
	} {
		_, err := tcRun(t, src)
		if err == nil || !strings.Contains(err.Error(), "does not conform to element type") {
			t.Errorf("[%s] expected a param-body write reject, got %v", src, err)
		}
	}
}

// A conforming param-body write succeeds; an UNTYPED param arg is unenforced.
func TestParamBodyWriteEnforcedRuntimeNegatives(t *testing.T) {
	if _, err := tcRun(t, `def p fn [[m:{:Integer}] [Map] [(m set b/q 2)]] def t:{:Integer} {a:1} (p t)`); err != nil {
		t.Errorf("conforming param-body write should succeed: %v", err)
	}
	if _, err := tcRun(t, `def p fn [[m:Map] [Map] [(m set b/q "ok")]] def t {a:1} (p t)`); err != nil {
		t.Errorf("untyped param-body write should succeed: %v", err)
	}
}

// --- #4: copy / reorder ops retain the tag (core words, full run) ---

func TestListCopyRetainsTagRejectsBadWrite(t *testing.T) {
	for _, src := range []string{
		`def xs:[:Integer] [1 2 3] def ys (reverse xs) (ys set 0 "bad")`,
		`def xs:[:Integer] [1 2 3] def ys (take 2 xs) (ys set 0 "bad")`,
		`def xs:[:Integer] [1 2 3] def ys (shed 1 xs) (ys set 0 "bad")`,
		`def xs:[:Integer] [3 1 2] def ys (sort xs) (ys set 0 "bad")`,
		`def xs:[:Integer] [1 2 3] def ys (slice 0 2 xs) (ys set 0 "bad")`,
		`def xs:[:Integer] [1 2 3] def ys (filter [0 gt] xs) (ys set 0 "bad")`,
		// a {:T} map reordered by sort / filtered stays {:T}
		`def m:{:Integer} {a:3 b:1} def n (sort m) (n set a/q "bad")`,
		`def m:{:Integer} {a:3 b:1} def n (filter [0 gt] m) (n set a/q "bad")`,
	} {
		_, err := tcRun(t, src)
		if err == nil || !strings.Contains(err.Error(), "does not conform to element type") {
			t.Errorf("[%s] expected an element-type reject, got %v", src, err)
		}
	}
}

func TestListCopyRetainsTagPositive(t *testing.T) {
	for _, src := range []string{
		`def xs:[:Integer] [1 2 3] def ys (reverse xs) ys`,
		`def xs:[:Integer] [1 2 3] def ys (take 2 xs) ys`,
		`def xs:[:Integer] [1 2 3] def ys (shed 1 xs) ys`,
		`def xs:[:Integer] [3 1 2] def ys (sort xs) ys`,
		`def xs:[:Integer] [1 2 3] def ys (slice 0 2 xs) ys`,
		`def xs:[:Integer] [1 2 3] def ys (filter [0 gt] xs) ys`,
		`def m:{:Integer} {a:3 b:1} def n (sort m) n`,
		`def m:{:Integer} {a:3 b:1} def n (filter [0 gt] m) n`,
	} {
		out, err := tcRun(t, src)
		if err != nil {
			t.Fatalf("[%s] run: %v", src, err)
		}
		c, ok := out[len(out)-1].ElemConstraint()
		if !ok || !c.Equal(TInteger) {
			t.Errorf("[%s] copy dropped the element tag (ok=%v)", src, ok)
		}
	}
}

// The negative: an UNTYPED list/map copy carries no tag — the retention is
// scoped to genuinely-typed sources, so untyped flows stay byte-identical.
func TestUntypedCopyNoTag(t *testing.T) {
	for _, src := range []string{
		`def xs [1 2 3] def ys (reverse xs) ys`,
		`def xs [1 2 3] def ys (sort xs) ys`,
		`def xs [1 2 3] def ys (filter [0 gt] xs) ys`,
		`def m {a:3 b:1} def n (sort m) n`,
	} {
		out, err := tcRun(t, src)
		if err != nil {
			t.Fatalf("[%s] run: %v", src, err)
		}
		if _, ok := out[len(out)-1].ElemConstraint(); ok {
			t.Errorf("[%s] untyped copy unexpectedly carries a tag", src)
		}
	}
}

// --- #2 module-scoped op (inject): a direct handler call, since the test
// registry has no module resolver ---

// In check mode, a flex {:T}/[:T] container's set residual keeps the element
// tag, so a SECOND write chained on the residual is still flagged — the checker
// mirrors the runtime.
func TestFlexChainedResidualCheck(t *testing.T) {
	r := tcCheck(t, `def xs:[:Integer] (flex [1]) ((xs set 0 2) set 0 "bad")`)
	if !tcHasTypeError(r, "does not conform to element type Integer") {
		t.Errorf("flex chained residual write should be flagged: %+v", r.Check.Diagnostics)
	}
	// A conforming chained write stays silent.
	r2 := tcCheck(t, `def xs:[:Integer] (flex [1]) ((xs set 0 2) set 0 3)`)
	if tcHasTypeError(r2, "does not conform") {
		t.Errorf("conforming flex chained write should be silent: %+v", r2.Check.Diagnostics)
	}
}
