package pure

import (
	core "github.com/boru-lang/boru/core/go"

	"strings"
	"testing"

	parser "github.com/boru-lang/boru/parser/go"
)

// Coverage for the error/edge arms of the array words (native_array.go):
// shape/reshape helpers, take/shed boundary maths, the reach-form lens error
// arms, and the inner/eachrank/foldaxis body-run failure arms. Handlers
// and their pure helpers are driven directly with crafted args.

func w9AddBody() core.Value { return w9List(core.NewWord("add")) }

// w9Reach parses a receiverless reach (`$.foo`) and returns the Reach value.
func w9Reach(t *testing.T) core.Value {
	t.Helper()
	toks, err := parser.Parse("$.foo")
	if err != nil {
		t.Fatalf("parse reach: %v", err)
	}
	for _, tk := range toks {
		if _, e := core.AsReach(&tk); e == nil {
			return tk
		}
	}
	t.Fatalf("no reach token in parse of $.foo")
	return core.Value{}
}

func TestW9ShapeHelpers(t *testing.T) {
	// computeShape: nil list, empty list, and a ragged sub-list.
	if s, err := computeShape(core.NewTypeLiteral(core.TList), "shape"); err != nil || s != nil {
		t.Fatalf("computeShape(nil list) = %v, want nil", s)
	}
	// An explicitly non-nil empty list (variadic w9List() would pass a nil
	// slice, which reads back as IsNil and hits the nil arm instead).
	if s, err := computeShape(core.NewList([]core.Value{}), "shape"); err != nil || len(s) != 1 || s[0] != 0 {
		t.Fatalf("computeShape(empty) = %v, want [0]", s)
	}
	ragged := w9List(w9List(core.NewInteger(1), core.NewInteger(2)), w9List(core.NewInteger(3)))
	if s, err := computeShape(ragged, "shape"); err != nil || len(s) != 1 || s[0] != 2 {
		t.Fatalf("computeShape(ragged) = %v, want [2]", s)
	}

	// flattenList: nil list and the nested-recursion branch.
	if f, err := flattenList(core.NewTypeLiteral(core.TList)); err != nil || f != nil {
		t.Fatalf("flattenList(nil) = %v, want nil", f)
	}
	if f, err := flattenList(w9List(w9List(core.NewInteger(1), core.NewInteger(2)))); err != nil || len(f) != 2 {
		t.Fatalf("flattenList(nested) len = %d, want 2", len(f))
	}

	// buildNested: rank-0 with one element unwraps; rank-0 with many wraps.
	if v := buildNested([]core.Value{core.NewInteger(5)}, nil); !v.Is(core.TInteger) {
		t.Fatalf("buildNested single = %v, want Integer", v)
	}
	if v := buildNested([]core.Value{core.NewInteger(1), core.NewInteger(2)}, nil); !v.Parent().ConformsTo(core.TList) {
		t.Fatalf("buildNested many = %v, want List", v)
	}

	// reshape with a zero dimension exercises the product=0 short-circuit.
	if _, err := reshapeHandler([]core.Value{w9List(core.NewInteger(0)), w9List()}, nil, nil, arrayReg(t)); err != nil {
		t.Fatalf("reshape [0] []: %v", err)
	}

	// listDepth breaks on an empty spine list.
	if d, err := listDepth(w9List()); err != nil || d != 1 {
		t.Fatalf("listDepth(empty) = %d, want 1", d)
	}

	// transposeListOfLists of no rows returns nil.
	if c := transposeListOfLists(core.NewReadList(nil)); c != nil {
		t.Fatalf("transpose(empty) = %v, want nil", c)
	}
}

func TestW9TakeShedWhereUnique(t *testing.T) {
	r := arrayReg(t)
	list := w9List(core.NewInteger(1), core.NewInteger(2), core.NewInteger(3))

	// take negative with |n| > length clamps to the whole list.
	if _, err := takeHandler([]core.Value{core.NewInteger(-5), list}, nil, nil, r); err != nil {
		t.Fatalf("take -5: %v", err)
	}
	// shed positive with n > length clamps start to length (empty result).
	if _, err := shedHandler([]core.Value{core.NewInteger(5), list}, nil, nil, r); err != nil {
		t.Fatalf("shed 5: %v", err)
	}
	// shed negative with |n| > length clamps abs to length.
	if _, err := shedHandler([]core.Value{core.NewInteger(-5), list}, nil, nil, r); err != nil {
		t.Fatalf("shed -5: %v", err)
	}
	// where with no truthy element returns an empty (non-nil) list.
	out, err := whereHandler([]core.Value{w9List(core.NewBoolean(false), core.NewBoolean(false))}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("where all-false: out=%v err=%v", out, err)
	}
	// unique over an empty list returns an empty list.
	out, err = uniqueHandler([]core.Value{w9List()}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("unique empty: out=%v err=%v", out, err)
	}
}

func TestW9ListLengthMismatches(t *testing.T) {
	r := arrayReg(t)
	two := w9List(core.NewInteger(1), core.NewInteger(2))
	one := w9List(core.NewInteger(9))

	// sortby: non-concrete data list rejected.
	if _, err := sortbyHandler([]core.Value{two, core.NewTypeLiteral(core.TList)}, nil, nil, r); err == nil {
		t.Fatalf("sortby non-list data: expected error")
	}
	// group (two-arg): non-concrete values list rejected.
	if _, err := groupTwoHandler([]core.Value{two, core.NewTypeLiteral(core.TList)}, nil, nil, r); err == nil {
		t.Fatalf("group non-list values: expected error")
	}
	// group (two-arg): length mismatch.
	if _, err := groupTwoHandler([]core.Value{two, one}, nil, nil, r); err == nil {
		t.Fatalf("group length mismatch: expected error")
	}
	// replicate: length mismatch.
	if _, err := replicateHandler([]core.Value{two, one}, nil, nil, r); err == nil {
		t.Fatalf("replicate length mismatch: expected error")
	}
}

func TestW9ReachLensErrors(t *testing.T) {
	r := arrayReg(t)
	reach := w9Reach(t)
	scalars := w9List(core.NewInteger(1), core.NewInteger(2))

	// Applying `$.foo` to scalar elements errors (no dot on an Integer).
	if _, err := eachReachHandler([]core.Value{reach, scalars}, nil, nil, r); err == nil {
		t.Fatalf("each reach over scalars: expected error")
	}
	if _, err := sortbyReachHandler([]core.Value{reach, scalars}, nil, nil, r); err == nil {
		t.Fatalf("sortby reach over scalars: expected error")
	}
}

func TestW9InnerBodyFailures(t *testing.T) {
	r := arrayReg(t)
	drive := w9Driven(r)
	left1 := w9List(core.NewInteger(1), core.NewInteger(2))
	right1 := w9List(core.NewInteger(3), core.NewInteger(4))
	left2 := w9List(w9List(core.NewInteger(1), core.NewInteger(2)))
	right2 := w9List(w9List(core.NewInteger(3), core.NewInteger(4)), w9List(core.NewInteger(5), core.NewInteger(6)))

	// 1D: pair-op error, then agg-op error.
	if _, err := drive(innerHandler([]core.Value{w9ErrBody(), w9AddBody(), left1, right1}, nil, nil, r)); err == nil {
		t.Fatalf("inner 1D pair error: expected error")
	}
	if _, err := drive(innerHandler([]core.Value{w9AddBody(), w9ErrBody(), left1, right1}, nil, nil, r)); err == nil {
		t.Fatalf("inner 1D agg error: expected error")
	}

	// 2D: pair error, pair no-result, agg error, agg no-result.
	if _, err := drive(innerHandler([]core.Value{w9ErrBody(), w9AddBody(), left2, right2}, nil, nil, r)); err == nil {
		t.Fatalf("inner 2D pair error: expected error")
	}
	if _, err := drive(innerHandler([]core.Value{w9Drop2Body(), w9AddBody(), left2, right2}, nil, nil, r)); err == nil {
		t.Fatalf("inner 2D pair no-result: expected error")
	}
	if _, err := drive(innerHandler([]core.Value{w9AddBody(), w9ErrBody(), left2, right2}, nil, nil, r)); err == nil {
		t.Fatalf("inner 2D agg error: expected error")
	}
	if _, err := drive(innerHandler([]core.Value{w9AddBody(), w9Drop2Body(), left2, right2}, nil, nil, r)); err == nil {
		t.Fatalf("inner 2D agg no-result: expected error")
	}
}

func TestW9EachRankFoldAxisArms(t *testing.T) {
	r := arrayReg(t)
	drive := w9Driven(r)

	// eachrank: non-integer rank rejected.
	if _, err := eachrankHandler([]core.Value{core.NewTypeLiteral(core.TInteger), w9AddBody(), w9List(core.NewInteger(1))}, nil, nil, r); err == nil {
		t.Fatalf("eachrank non-int rank: expected error")
	}
	// The walk runs on the tape (eachrankDriver): a body error at a leaf,
	// and a non-list cell where a list is expected — met lazily, after the
	// cell before it ran — both reach the run as the word's error.
	ar := arrayReg(t)
	if _, err := w3Run(t, ar, "eachrank 0 [nope_word_xyz] [5]"); err == nil || !strings.Contains(err.Error(), "eachrank: ") {
		t.Fatalf("eachrank body error: got %v", err)
	}
	if _, err := w3Run(t, ar, "eachrank 0 [dup] [[1] 2]"); err == nil || !strings.Contains(err.Error(), "rank exceeds nesting depth") {
		t.Fatalf("eachrank depth exceeds: got %v", err)
	}

	// foldaxis: non-integer axis rejected.
	if _, err := drive(foldaxisHandler([]core.Value{core.NewTypeLiteral(core.TInteger), w9AddBody(), w9List(w9List(core.NewInteger(1)))}, nil, nil, r)); err == nil {
		t.Fatalf("foldaxis non-int axis: expected error")
	}
	// foldaxis: a lane body that errors.
	matrix := w9List(w9List(core.NewInteger(1), core.NewInteger(2)), w9List(core.NewInteger(3), core.NewInteger(4)))
	if _, err := drive(foldaxisHandler([]core.Value{core.NewInteger(1), w9ErrBody(), matrix}, nil, nil, r)); err == nil {
		t.Fatalf("foldaxis lane error: expected error")
	}
}

func TestW9BodyAnalysisFailures(t *testing.T) {
	r := arrayReg(t)

	// analyseHigherOrderBodyVals records a diagnostic and returns nil when
	// the body's sub-engine run errors (here an undefined word — the
	// analyser is driven outside check mode so the error is not swallowed).
	base := len(r.Check.Diagnostics)
	if stk := analyseHigherOrderBodyVals(r, w9ErrBody(), core.NewCarrier(core.TInteger)); stk != nil {
		t.Fatalf("analyseHigherOrderBodyVals error body: got %v, want nil", stk)
	}
	if len(r.Check.Diagnostics) != base+1 {
		t.Fatalf("expected a body_error diagnostic, have %d", len(r.Check.Diagnostics))
	}

	// The fold / scan accumulator fixed points fall back to the bare
	// carrier when the body is not analysable.
	nonEmpty := w9List(core.NewInteger(1))
	if out := foldNoInitReturnsFn([]core.Value{w9ErrBody(), nonEmpty}, r); len(out) != 1 {
		t.Fatalf("foldNoInitReturnsFn fallback: %v", out)
	}
	if out := scanReturnsFn([]core.Value{w9ErrBody(), nonEmpty}, r); len(out) != 1 {
		t.Fatalf("scanReturnsFn fallback: %v", out)
	}
	// foldaxis's analysing ReturnsFn (NUR115) shares the fixed point and the
	// fallback: an unanalysable lane body answers the bare List carrier.
	if out := foldaxisReturnsFn([]core.Value{core.NewInteger(1), w9ErrBody(), w9List(w9List(core.NewInteger(1)))}, r); len(out) != 1 || !out[0].Parent().ConformsTo(core.TList) {
		t.Fatalf("foldaxisReturnsFn fallback: %v", out)
	}
}
