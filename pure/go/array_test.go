package pure

// The array words (array.go): iota, range, take, shed and reverse, the
// body words each, for-each, fold, scan, outer and inner over lists, and
// the array module's words, registered bare (arrayReg) — each pinned on
// its answers, its refusals and its check-mode ReturnsFn.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestIota(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{core.NewWord("iota"), core.NewInteger(5)})
	list, _ := core.AsList(result[0])
	if list.Len() != 5 {
		t.Fatalf("iota 5: length = %d, want 5", list.Len())
	}
	for i := 0; i < 5; i++ {
		_as0, _ := core.AsInteger(list.Get(i))
		if _as0 != int64(i) {
			_as1, _ := core.AsInteger(list.Get(i))
			t.Errorf("iota 5[%d] = %d, want %d", i, _as1, i)
		}
	}
}

func TestIotaZero(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{core.NewWord("iota"), core.NewInteger(0)})
	list, _ := core.AsList(result[0])
	if list.Len() != 0 {
		t.Errorf("iota 0: length = %d, want 0", list.Len())
	}
}

// --- range ---

// assertIntList checks that result[0] is a list of the wanted integers.
// assertIntList fails the test unless result's first value is the list of
// the integers want.
func assertIntList(t *testing.T, label string, result []core.Value, want []int64) {
	t.Helper()
	list, err := core.AsList(result[0])
	if err != nil {
		t.Fatalf("%s: result is not a list: %v", label, err)
	}
	if list.Len() != len(want) {
		t.Fatalf("%s: length = %d, want %d", label, list.Len(), len(want))
	}
	for i, w := range want {
		got, _ := core.AsInteger(list.Get(i))
		if got != w {
			t.Errorf("%s[%d] = %d, want %d", label, i, got, w)
		}
	}
}

func TestRangeStartStop(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{core.NewWord("range"), core.NewInteger(2), core.NewInteger(6)})
	assertIntList(t, "range 2 6", result, []int64{2, 3, 4, 5})
}

// range 0 n 1 must equal iota n.
func TestRangeMatchesIota(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{core.NewWord("range"), core.NewInteger(0), core.NewInteger(5), core.NewInteger(1)})
	assertIntList(t, "range 0 5 1", result, []int64{0, 1, 2, 3, 4})
}

func TestRangeStep(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{core.NewWord("range"), core.NewInteger(0), core.NewInteger(10), core.NewInteger(3)})
	assertIntList(t, "range 0 10 3", result, []int64{0, 3, 6, 9})
}

func TestRangeNegativeStep(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{core.NewWord("range"), core.NewInteger(5), core.NewInteger(0), core.NewInteger(-1)})
	assertIntList(t, "range 5 0 -1", result, []int64{5, 4, 3, 2, 1})
}

// An empty range (start already past stop in the step direction) yields [].
func TestRangeEmpty(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{core.NewWord("range"), core.NewInteger(5), core.NewInteger(5)})
	assertIntList(t, "range 5 5", result, []int64{})

	result = runBoru(t, r, []core.Value{core.NewWord("range"), core.NewInteger(0), core.NewInteger(10), core.NewInteger(-1)})
	assertIntList(t, "range 0 10 -1", result, []int64{})
}

// A zero step is rejected rather than looping forever.
func TestRangeZeroStepErrors(t *testing.T) {
	r := arrayReg(t)
	if err := runBoruError(t, r, []core.Value{core.NewWord("range"), core.NewInteger(0), core.NewInteger(10), core.NewInteger(0)}); err == nil {
		t.Fatalf("range 0 10 0: expected error, got none")
	}
}

// --- shape ---

func TestShapeFlat(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
		core.NewWord("shape"),
	})
	list, _ := core.AsList(result[0])
	_as2, _ := core.AsInteger(list.Get(0))
	if list.Len() != 1 || _as2 != 3 {
		t.Errorf("shape [1,2,3] = %v, want [3]", result[0])
	}
}

func TestShapeNested(t *testing.T) {
	r := arrayReg(t)
	input := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewInteger(3), core.NewInteger(4)}),
		core.NewList([]core.Value{core.NewInteger(5), core.NewInteger(6)}),
	})
	result := runBoru(t, r, []core.Value{input, core.NewWord("shape")})
	list, _ := core.AsList(result[0])
	_as4, _ := core.AsInteger(list.Get(0))
	_as3, _ := core.AsInteger(list.Get(1))
	if list.Len() != 2 || _as4 != 3 || _as3 != 2 {
		t.Errorf("shape [[1,2],[3,4],[5,6]] = %v, want [3,2]", result[0])
	}
}

// --- rank ---

func TestRank(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		core.NewWord("rank"),
	})
	_as5, _ := core.AsInteger(result[0])
	if _as5 != 1 {
		_as6, _ := core.AsInteger(result[0])
		t.Errorf("rank [1,2] = %d, want 1", _as6)
	}

	input := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewInteger(3), core.NewInteger(4)}),
	})
	result = runBoru(t, r, []core.Value{input, core.NewWord("rank")})
	_as7, _ := core.AsInteger(result[0])
	if _as7 != 2 {
		_as8, _ := core.AsInteger(result[0])
		t.Errorf("rank [[1,2],[3,4]] = %d, want 2", _as8)
	}
}

// --- reshape ---

func TestReshape(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("reshape"),
		core.NewList([]core.Value{core.NewInteger(2), core.NewInteger(3)}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3), core.NewInteger(4), core.NewInteger(5), core.NewInteger(6)}),
	})
	outer, _ := core.AsList(result[0])
	if outer.Len() != 2 {
		t.Fatalf("reshape rows = %d, want 2", outer.Len())
	}
	row0, _ := core.AsList(outer.Get(0))
	_as12, _ := core.AsInteger(row0.Get(0))
	_as11, _ := core.AsInteger(row0.Get(2))
	if row0.Len() != 3 || _as12 != 1 || _as11 != 3 {
		t.Errorf("reshape row 0 = %v, want [1,2,3]", outer.Get(0))
	}
}

// --- flatten -1 (deep flatten, a core flatten depth) ---

func TestTranspose(t *testing.T) {
	r := arrayReg(t)
	input := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
		core.NewList([]core.Value{core.NewInteger(4), core.NewInteger(5), core.NewInteger(6)}),
	})
	result := runBoru(t, r, []core.Value{input, core.NewWord("transpose")})
	outer, _ := core.AsList(result[0])
	if outer.Len() != 3 {
		t.Fatalf("transpose rows = %d, want 3", outer.Len())
	}
	// First column: [1,4]
	col0, _ := core.AsList(outer.Get(0))
	_as16, _ := core.AsInteger(col0.Get(0))
	_as15, _ := core.AsInteger(col0.Get(1))
	if _as16 != 1 || _as15 != 4 {
		t.Errorf("transpose col 0 = %v, want [1,4]", outer.Get(0))
	}
}

// --- indices: list-membership lookup (boru:array-util) ---

// indices is an array word (ArrayUtil.indices), distinct from the
// string word indexof: for each needle, its index in the haystack, or
// -1 when absent. Forward form is `indices <needles> <haystack>` — the
// haystack (the larger reference collection) is the final argument.
func TestIndicesListLookup(t *testing.T) {
	r := arrayReg(t) // seeds ArrayModuleNatives as bare words
	result := runBoru(t, r, []core.Value{
		core.NewWord("indices"),
		core.NewList([]core.Value{core.NewInteger(20), core.NewInteger(99), core.NewInteger(10)}),
		core.NewList([]core.Value{core.NewInteger(10), core.NewInteger(20), core.NewInteger(30)}),
	})
	// 20→1, 99→absent→-1, 10→0.
	assertIntList(t, "indices [20,99,10] [10,20,30]", result, []int64{1, -1, 0})
}

func TestCompress(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("compress"),
		core.NewList([]core.Value{core.NewBoolean(true), core.NewBoolean(false), core.NewBoolean(true)}),
		core.NewList([]core.Value{core.NewInteger(10), core.NewInteger(20), core.NewInteger(30)}),
	})
	assertIntList(t, "compress [t,f,t] [10,20,30]", result, []int64{10, 30})
}

func TestCompressMismatchErrors(t *testing.T) {
	r := arrayReg(t)
	err := runBoruError(t, r, []core.Value{
		core.NewWord("compress"),
		core.NewList([]core.Value{core.NewBoolean(true), core.NewBoolean(false)}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
	})
	if err == nil {
		t.Fatalf("compress length mismatch: expected error, got none")
	}
}

// --- eachrank ---

// eachrank 0 targets each scalar leaf; the body doubles it.
func TestEachrankScalar(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("eachrank"), core.NewInteger(0),
		core.NewList([]core.Value{core.NewWord("mul"), core.NewInteger(2)}),
		core.NewList([]core.Value{
			core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
			core.NewList([]core.Value{core.NewInteger(3), core.NewInteger(4)}),
		}),
	})
	// [[2,4],[6,8]]
	outer, _ := core.AsList(result[0])
	row0, _ := core.AsList(outer.Get(0))
	a, _ := core.AsInteger(row0.Get(0))
	b, _ := core.AsInteger(row0.Get(1))
	if a != 2 || b != 4 {
		t.Errorf("eachrank 0 [mul 2] row0 = %v, want [2,4]", outer.Get(0))
	}
}

func TestEachrankOverRankErrors(t *testing.T) {
	r := arrayReg(t)
	err := runBoruError(t, r, []core.Value{
		core.NewWord("eachrank"), core.NewInteger(5),
		core.NewList([]core.Value{core.NewWord("reverse")}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
	})
	if err == nil {
		t.Fatalf("eachrank rank exceeding data: expected error, got none")
	}
}

// --- foldaxis ---

func TestFoldaxisColumns(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("foldaxis"), core.NewInteger(0),
		core.NewList([]core.Value{core.NewWord("add")}),
		core.NewList([]core.Value{
			core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
			core.NewList([]core.Value{core.NewInteger(3), core.NewInteger(4)}),
		}),
	})
	assertIntList(t, "foldaxis 0 [add]", result, []int64{4, 6})
}

func TestFoldaxisRows(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("foldaxis"), core.NewInteger(1),
		core.NewList([]core.Value{core.NewWord("add")}),
		core.NewList([]core.Value{
			core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
			core.NewList([]core.Value{core.NewInteger(3), core.NewInteger(4)}),
		}),
	})
	assertIntList(t, "foldaxis 1 [add]", result, []int64{3, 7})
}

func TestFoldaxisBadAxisErrors(t *testing.T) {
	r := arrayReg(t)
	err := runBoruError(t, r, []core.Value{
		core.NewWord("foldaxis"), core.NewInteger(2),
		core.NewList([]core.Value{core.NewWord("add")}),
		core.NewList([]core.Value{core.NewList([]core.Value{core.NewInteger(1)})}),
	})
	if err == nil {
		t.Fatalf("foldaxis bad axis: expected error, got none")
	}
}

// --- reverse ---

func TestReverse(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
		core.NewWord("reverse"),
	})
	list, _ := core.AsList(result[0])
	_as19, _ := core.AsInteger(list.Get(0))
	_as18, _ := core.AsInteger(list.Get(1))
	_as17, _ := core.AsInteger(list.Get(2))
	if _as19 != 3 || _as18 != 2 || _as17 != 1 {
		t.Errorf("reverse [1,2,3] = %v, want [3,2,1]", result[0])
	}
}

// --- take ---

func TestTake(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("take"), core.NewInteger(2),
		core.NewList([]core.Value{core.NewInteger(10), core.NewInteger(20), core.NewInteger(30), core.NewInteger(40)}),
	})
	list, _ := core.AsList(result[0])
	_as21, _ := core.AsInteger(list.Get(0))
	_as20, _ := core.AsInteger(list.Get(1))
	if list.Len() != 2 || _as21 != 10 || _as20 != 20 {
		t.Errorf("take 2 = %v, want [10,20]", result[0])
	}
}

func TestTakeNegative(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("take"), core.NewInteger(-2),
		core.NewList([]core.Value{core.NewInteger(10), core.NewInteger(20), core.NewInteger(30), core.NewInteger(40)}),
	})
	list, _ := core.AsList(result[0])
	_as23, _ := core.AsInteger(list.Get(0))
	_as22, _ := core.AsInteger(list.Get(1))
	if list.Len() != 2 || _as23 != 30 || _as22 != 40 {
		t.Errorf("take -2 = %v, want [30,40]", result[0])
	}
}

// --- shed ---

func TestShed(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("shed"), core.NewInteger(1),
		core.NewList([]core.Value{core.NewInteger(10), core.NewInteger(20), core.NewInteger(30), core.NewInteger(40)}),
	})
	list, _ := core.AsList(result[0])
	_as24, _ := core.AsInteger(list.Get(0))
	if list.Len() != 3 || _as24 != 20 {
		t.Errorf("shed 1 = %v, want [20,30,40]", result[0])
	}
}

// --- where ---

func TestWhere(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewList([]core.Value{core.NewBoolean(true), core.NewBoolean(false), core.NewBoolean(true), core.NewBoolean(false), core.NewBoolean(true)}),
		core.NewWord("where"),
	})
	list, _ := core.AsList(result[0])
	_as27, _ := core.AsInteger(list.Get(0))
	_as26, _ := core.AsInteger(list.Get(1))
	_as25, _ := core.AsInteger(list.Get(2))
	if list.Len() != 3 || _as27 != 0 || _as26 != 2 || _as25 != 4 {
		t.Errorf("where = %v, want [0,2,4]", result[0])
	}
}

// --- unique ---

func TestUnique(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewList([]core.Value{core.NewInteger(3), core.NewInteger(1), core.NewInteger(4), core.NewInteger(1), core.NewInteger(5)}),
		core.NewWord("unique"),
	})
	list, _ := core.AsList(result[0])
	if list.Len() != 4 {
		t.Fatalf("unique length = %d, want 4", list.Len())
	}
	expected := []int64{3, 1, 4, 5}
	for i, want := range expected {
		_as28, _ := core.AsInteger(list.Get(i))
		if _as28 != want {
			_as29, _ := core.AsInteger(list.Get(i))
			t.Errorf("unique[%d] = %d, want %d", i, _as29, want)
		}
	}
}

// --- grade ---

func TestGrade(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewList([]core.Value{core.NewInteger(30), core.NewInteger(10), core.NewInteger(40), core.NewInteger(20)}),
		core.NewWord("grade"),
	})
	list, _ := core.AsList(result[0])
	// Sorted order: 10(1), 20(3), 30(0), 40(2)
	expected := []int64{1, 3, 0, 2}
	for i, want := range expected {
		_as30, _ := core.AsInteger(list.Get(i))
		if _as30 != want {
			_as31, _ := core.AsInteger(list.Get(i))
			t.Errorf("grade[%d] = %d, want %d", i, _as31, want)
		}
	}
}

// --- at ---

func TestAt(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("at"),
		core.NewList([]core.Value{core.NewInteger(2), core.NewInteger(0), core.NewInteger(1)}),
		core.NewList([]core.Value{core.NewString("a"), core.NewString("b"), core.NewString("c")}),
	})
	list, _ := core.AsList(result[0])
	_as34, _ := core.AsString(list.Get(0))
	_as33, _ := core.AsString(list.Get(1))
	_as32, _ := core.AsString(list.Get(2))
	if _as34 != "c" || _as33 != "a" || _as32 != "b" {
		t.Errorf("at [2,0,1] = %v, want [c,a,b]", result[0])
	}
}

// --- sortby ---

func TestSortby(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("sortby"),
		core.NewList([]core.Value{core.NewInteger(3), core.NewInteger(1), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewString("c"), core.NewString("a"), core.NewString("b")}),
	})
	list, _ := core.AsList(result[0])
	_as37, _ := core.AsString(list.Get(0))
	_as36, _ := core.AsString(list.Get(1))
	_as35, _ := core.AsString(list.Get(2))
	if _as37 != "a" || _as36 != "b" || _as35 != "c" {
		t.Errorf("sortby = %v, want [a,b,c]", result[0])
	}
}

// --- member ---

func TestMember(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("member"),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
		core.NewList([]core.Value{core.NewInteger(2), core.NewInteger(4), core.NewInteger(6)}),
	})
	list, _ := core.AsList(result[0])
	_as38, _ := core.AsBoolean(list.Get(1))
	if !_as38 {
		t.Error("member: 2 should be in [2,4,6]")
	}
	_as39, _ := core.AsBoolean(list.Get(0))
	if _as39 {
		t.Error("member: 1 should NOT be in [2,4,6]")
	}
}

// --- window ---

func TestWindow(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("window"), core.NewInteger(2),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3), core.NewInteger(4)}),
	})
	list, _ := core.AsList(result[0])
	if list.Len() != 3 {
		t.Fatalf("window 2: length = %d, want 3", list.Len())
	}
	w0, _ := core.AsList(list.Get(0))
	_as41, _ := core.AsInteger(w0.Get(0))
	_as40, _ := core.AsInteger(w0.Get(1))
	if _as41 != 1 || _as40 != 2 {
		t.Errorf("window[0] = %v, want [1,2]", list.Get(0))
	}
}

// --- pairs ---

func TestPairs(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3), core.NewInteger(4)}),
		core.NewWord("pairs"),
	})
	list, _ := core.AsList(result[0])
	if list.Len() != 3 {
		t.Fatalf("pairs: length = %d, want 3", list.Len())
	}
}

// --- replicate ---

func TestReplicate(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("replicate"),
		core.NewList([]core.Value{core.NewInteger(2), core.NewInteger(0), core.NewInteger(3)}),
		core.NewList([]core.Value{core.NewInteger(10), core.NewInteger(20), core.NewInteger(30)}),
	})
	list, _ := core.AsList(result[0])
	// [10,10,30,30,30]
	if list.Len() != 5 {
		t.Fatalf("replicate length = %d, want 5", list.Len())
	}
	expected := []int64{10, 10, 30, 30, 30}
	for i, want := range expected {
		_as42, _ := core.AsInteger(list.Get(i))
		if _as42 != want {
			_as43, _ := core.AsInteger(list.Get(i))
			t.Errorf("replicate[%d] = %d, want %d", i, _as43, want)
		}
	}
}

// --- group ---

// Keys are Strings only (NUR030): an Atom key is declined, which is what
// keeps the record's collision case — the type literal `Integer` and the
// atom `Integer/q`, both rendering "Integer" — from re-opening.
func TestGroupTwoArgs(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("group"),
		core.NewList([]core.Value{core.NewString("a"), core.NewString("b"), core.NewString("a")}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
	})
	m, _ := core.AsMap(result[0])
	aVal, ok := m.Get("a")
	if !ok {
		t.Fatal("group: key 'a' not found")
	}
	aList, _ := core.AsList(aVal)
	_as45, _ := core.AsInteger(aList.Get(0))
	_as44, _ := core.AsInteger(aList.Get(1))
	if aList.Len() != 2 || _as45 != 1 || _as44 != 3 {
		t.Errorf("group a = %v, want [1,3]", aVal)
	}
}

// --- each (higher-order) ---

func TestEach(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("each"),
		core.NewList([]core.Value{core.NewWord("mul"), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
	})
	list, _ := core.AsList(result[0])
	expected := []int64{2, 4, 6}
	for i, want := range expected {
		_as46, _ := core.AsInteger(list.Get(i))
		if _as46 != want {
			_as47, _ := core.AsInteger(list.Get(i))
			t.Errorf("each[%d] = %d, want %d", i, _as47, want)
		}
	}
}

// --- for-each (§7.4): side-effecting iteration that discards results ---

// for-each runs the body once per element for its side effects and
// produces nothing, leaving the stack clean.
func TestForEachProducesNothing(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
		core.NewWord("for-each"),
		core.NewList([]core.Value{core.NewWord("drop")}),
	})
	if len(result) != 0 {
		t.Errorf("for-each should leave the stack empty, got %v", result)
	}
}

// for-each tolerates a body that leaves the stack empty (a None-producing
// / purely-mutating body) — the case where `each` errors. This is the
// §7.4 sentinel-free mutating loop.
func TestForEachAllowsEmptyBody(t *testing.T) {
	r := arrayReg(t)
	// Body `drop` consumes the element and pushes nothing.
	result := runBoru(t, r, []core.Value{
		core.NewList([]core.Value{core.NewInteger(10), core.NewInteger(20)}),
		core.NewWord("for-each"),
		core.NewList([]core.Value{core.NewWord("drop")}),
	})
	if len(result) != 0 {
		t.Fatalf("for-each empty body: expected clean stack, got %v", result)
	}
}

// Contrast: `each` with the same empty-producing body must still error,
// pinning the behavioural difference between each and for-each.
func TestEachStillRequiresResult(t *testing.T) {
	r := arrayReg(t)
	_, err := core.New(r).Run([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1)}),
		core.NewWord("each"),
		core.NewList([]core.Value{core.NewWord("drop")}),
	})
	if err == nil || !strings.Contains(err.Error(), "body produced no result") {
		t.Fatalf("each with empty body should error, got %v", err)
	}
}

// for-each surfaces an error raised inside the body.
func TestForEachPropagatesBodyError(t *testing.T) {
	r := arrayReg(t)
	_, err := core.New(r).Run([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		core.NewWord("for-each"),
		core.NewList([]core.Value{core.NewWord("definitely-undefined-word")}),
	})
	if err == nil {
		t.Fatal("expected for-each to propagate the body's undefined-word error")
	}
}

// --- fold ---

func TestFoldSum(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("fold"),
		core.NewList([]core.Value{core.NewWord("add")}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3), core.NewInteger(4)}),
	})
	_as48, _ := core.AsInteger(result[0])
	if _as48 != 10 {
		t.Errorf("fold [add] = %v, want 10", result[0])
	}
}

func TestFoldProduct(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("fold"),
		core.NewList([]core.Value{core.NewWord("mul")}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3), core.NewInteger(4)}),
	})
	_as49, _ := core.AsInteger(result[0])
	if _as49 != 24 {
		t.Errorf("fold [mul] = %v, want 24", result[0])
	}
}

// --- scan ---

func TestScan(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("scan"),
		core.NewList([]core.Value{core.NewWord("add")}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3), core.NewInteger(4)}),
	})
	list, _ := core.AsList(result[0])
	expected := []int64{1, 3, 6, 10}
	for i, want := range expected {
		_as50, _ := core.AsInteger(list.Get(i))
		if _as50 != want {
			_as51, _ := core.AsInteger(list.Get(i))
			t.Errorf("scan[%d] = %d, want %d", i, _as51, want)
		}
	}
}

// --- outer ---

func TestOuterMul(t *testing.T) {
	r := arrayReg(t)
	result := runBoru(t, r, []core.Value{
		core.NewWord("outer"),
		core.NewList([]core.Value{core.NewWord("mul")}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}),
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3), core.NewInteger(4)}),
	})
	// [[1,2,3,4],[2,4,6,8],[3,6,9,12]]
	outer, _ := core.AsList(result[0])
	if outer.Len() != 3 {
		t.Fatalf("outer rows = %d, want 3", outer.Len())
	}
	row0, _ := core.AsList(outer.Get(0))
	_as52, _ := core.AsInteger(row0.Get(3))
	if _as52 != 4 {
		_as53, _ := core.AsInteger(row0.Get(3))
		t.Errorf("outer[0][3] = %d, want 4", _as53)
	}
	row2, _ := core.AsList(outer.Get(2))
	_as54, _ := core.AsInteger(row2.Get(2))
	if _as54 != 9 {
		_as55, _ := core.AsInteger(row2.Get(2))
		t.Errorf("outer[2][2] = %d, want 9", _as55)
	}
}

// --- inner (matrix multiply) ---

func TestInnerMatMul(t *testing.T) {
	r := arrayReg(t)
	left := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		core.NewList([]core.Value{core.NewInteger(3), core.NewInteger(4)}),
	})
	right := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(5), core.NewInteger(6)}),
		core.NewList([]core.Value{core.NewInteger(7), core.NewInteger(8)}),
	})
	result := runBoru(t, r, []core.Value{
		core.NewWord("inner"),
		core.NewList([]core.Value{core.NewWord("mul")}),
		core.NewList([]core.Value{core.NewWord("add")}),
		left, right,
	})
	// [[1*5+2*7, 1*6+2*8], [3*5+4*7, 3*6+4*8]] = [[19,22],[43,50]]
	outer, _ := core.AsList(result[0])
	r0, _ := core.AsList(outer.Get(0))
	r1, _ := core.AsList(outer.Get(1))
	_as57, _ := core.AsInteger(r0.Get(0))
	_as56, _ := core.AsInteger(r0.Get(1))
	if _as57 != 19 || _as56 != 22 {
		_as59, _ := core.AsInteger(r0.Get(0))
		_as58, _ := core.AsInteger(r0.Get(1))
		t.Errorf("inner row 0 = [%d,%d], want [19,22]", _as59, _as58)
	}
	_as61, _ := core.AsInteger(r1.Get(0))
	_as60, _ := core.AsInteger(r1.Get(1))
	if _as61 != 43 || _as60 != 50 {
		_as63, _ := core.AsInteger(r1.Get(0))
		_as62, _ := core.AsInteger(r1.Get(1))
		t.Errorf("inner row 1 = [%d,%d], want [43,50]", _as63, _as62)
	}
}

// --- composition: fold [add] each [dup mul] iota 5 => sum of squares 0+1+4+9+16=30 ---

func TestCompositionSumOfSquares(t *testing.T) {
	r := arrayReg(t)
	// (each [dup mul] (iota 5)) produces [0,1,4,9,16]
	// fold [add] over that produces 30
	result := runBoru(t, r, []core.Value{
		core.NewWord("fold"),
		core.NewList([]core.Value{core.NewWord("add")}),
		core.NewOpenParen(),
		core.NewWord("each"),
		core.NewList([]core.Value{core.NewWord("dup"), core.NewWord("mul")}),
		core.NewOpenParen(), core.NewWord("iota"), core.NewInteger(5), core.NewCloseParen(),
		core.NewCloseParen(),
	})
	_as64, _ := core.AsInteger(result[0])
	if _as64 != 30 {
		t.Errorf("sum of squares = %v, want 30", result[0])
	}
}

// reshape and iota must bound their allocation against user-supplied
// dimensions: a huge dimension, an overflowing shape product, or a huge
// iota count must return an error rather than reach the panicking
// make([]Value, …) path. Drive the handlers directly so we observe the
// returned error. See ADR-005.
// intList is the list of the integers ns.
func intList(ns ...int64) core.Value {
	elems := make([]core.Value, len(ns))
	for i, n := range ns {
		elems[i] = core.NewInteger(n)
	}
	return core.NewList(elems)
}

func TestReshapeBounds(t *testing.T) {
	r := arrayReg(t)
	bad := [][2]core.Value{
		{intList(4611686018427387904, 4), intList()}, // product overflows to 0
		{intList(99999999, 2), intList()},            // single dim over the cap
		{intList(-1, 2), intList(1, 2)},              // negative dim
	}
	for _, c := range bad {
		if _, err := reshapeHandler([]core.Value{c[0], c[1]}, nil, nil, r); err == nil {
			t.Errorf("reshape(%v, %v): expected error, got nil", c[0], c[1])
		}
	}
	// A valid reshape still works.
	out, err := reshapeHandler([]core.Value{intList(2, 3), intList(1, 2, 3, 4, 5, 6)}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Errorf("valid reshape = (%v, %v), want one result", out, err)
	}
}

func TestIotaBounds(t *testing.T) {
	r := arrayReg(t)
	if _, err := iotaHandler([]core.Value{core.NewInteger(999999999)}, nil, nil, r); err == nil {
		t.Error("iota over cap: expected error, got nil")
	}
	if _, err := iotaHandler([]core.Value{core.NewInteger(-1)}, nil, nil, r); err == nil {
		t.Error("iota negative: expected error, got nil")
	}
	if out, err := iotaHandler([]core.Value{core.NewInteger(5)}, nil, nil, r); err != nil || len(out) != 1 {
		t.Errorf("iota 5 = (%v, %v), want one list", out, err)
	}
}

// TestArrayReturnsFnsGuardShortWindow pins NUR332's guard on the array
// words' ReturnsFns the failed-dispatch recovery reached over a window
// shorter than their signature: `fold`, `outer` and `inner` stranded with
// too few operands panicked the check pass. The check pass no longer hands
// a short window to a ReturnsFn; each also refuses to index one, and
// answers the dynamic Any.
func TestArrayReturnsFnsGuardShortWindow(t *testing.T) {
	guardsShortWindow(t, arrayReg(t), []shortWindow{
		{"fold (seeded)", foldWithInitReturnsFn, 3, 1},
		{"fold", foldNoInitReturnsFn, 2, 1},
		{"outer", outerReturnsFn, 3, 1},
		{"inner", innerReturnsFn, 4, 1},
	})
}
