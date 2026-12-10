package pure

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Tests for the list words in list.go: slice, stack, size, flatten and
// join. filter's are in filter_test.go, and push, pop, unshift and
// shift's in listops_test.go. They run on opsReg, this package's sets and
// nothing else; the handler tests among them moved here from lang/go/native
// with the words.

// wantAnswers runs each source on r and wants its canonical answer, or,
// for a want that starts "ERROR:", an error that says the rest.
func wantAnswers(t *testing.T, r *core.Registry, cases [][2]string) {
	t.Helper()
	for _, c := range cases {
		got := evalOn(t, r, c[0])
		if want, isErr := strings.CutPrefix(c[1], "ERROR:"); isErr {
			if !strings.HasPrefix(got, "ERROR: ") || !strings.Contains(got, want) {
				t.Errorf("%s = %s, want an error that says %q", c[0], got, want)
			}
			continue
		}
		if got != c[1] {
			t.Errorf("%s = %s, want %s", c[0], got, c[1])
		}
	}
}

// elemsOf is the elements of the List v.
func elemsOf(t *testing.T, v core.Value) []core.Value {
	t.Helper()
	l, err := core.AsList(v)
	if err != nil {
		t.Fatalf("%s is not a list: %v", v.String(), err)
	}
	return l.Slice()
}

// wantCode wants err to be a BoruError with the code and the word given.
func wantCode(t *testing.T, label string, err error, code, word string) {
	t.Helper()
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != code || be.Src != word {
		t.Errorf("%s: %v; want %s naming %s", label, err, code, word)
	}
}

// ---- slice ----

// slice picks a part of a String by character and of a List by element. A
// negative start drops that many from the end, whatever end says (the rule
// slice has kept since it was voxgig/struct's Slice); a negative end counts
// back from the end; both are held to the value; and the arithmetic is the
// Integers' own, so a start or an end past a Go int is no different (on
// main, `slice 0 9223372036854775807 [1 2 3]` overflowed a float to []).
func TestSliceAnswers(t *testing.T) {
	wantAnswers(t, opsReg(t), [][2]string{
		{`slice [1 2 3]`, `[1 2 3]`},
		{`slice 1 [1 2 3]`, `[2 3]`},
		{`slice 1 3 [1 2 3 4]`, `[2 3]`},
		{`slice 0 -1 [1 2 3]`, `[1 2]`},
		{`slice -2 [1 2 3 4]`, `[1 2]`},
		{`slice -2 9 [1 2 3 4]`, `[1 2]`},
		{`slice -9 [1 2 3 4]`, `[]`},
		{`slice 2 1 [1 2 3]`, `[]`},
		{`slice 5 [1 2 3]`, `[]`},
		{`slice 0 9223372036854775807 [1 2 3]`, `[1 2 3]`},
		{`slice -9223372036854775808 [1 2]`, `[]`},
		{`slice 1 -9223372036854775808 [1 2]`, `[]`},
		{`slice 0 2 [1.5 true 'x']`, `[1.5 true]`},
		{`slice 1 (flex [1 2 3])`, `[2 3]`},
		{`slice 'héllo'`, `'héllo'`},
		{`slice 1 2 'héllo'`, `'é'`},
		{`slice 1 -1 'abcd'`, `'bc'`},
		{`slice -1 'abcd'`, `'abc'`},
		{`slice 3 9 'abc'`, `''`},
	})
}

// sliceRange's part [lo, hi) of a value of length n, over the corners of
// int64: nothing is narrowed, so nothing wraps.
func TestSliceRange(t *testing.T) {
	end := func(n int64) *int64 { return &n }
	text := func(e *int64) string {
		if e == nil {
			return "no end"
		}
		return fmt.Sprint(*e)
	}
	for _, c := range []struct {
		n, start int64
		end      *int64
		lo, hi   int64
	}{
		{4, 0, nil, 0, 4},
		{4, 1, end(3), 1, 3},
		{4, 1, end(-1), 1, 3},
		{4, -2, nil, 0, 2},
		{4, -2, end(9), 0, 2},
		{4, -9, nil, 0, 0},
		{3, 2, end(1), 0, 0},
		{3, 5, nil, 3, 3},
		{3, 0, end(math.MaxInt64), 0, 3},
		{3, math.MaxInt64, end(math.MaxInt64), 3, 3},
		{3, math.MinInt64, nil, 0, 0},
		{3, 1, end(math.MinInt64), 0, 0},
		{0, 0, nil, 0, 0},
	} {
		if lo, hi := sliceRange(c.n, c.start, c.end); lo != c.lo || hi != c.hi {
			t.Errorf("sliceRange(%d, %d, %s) = [%d, %d), want [%d, %d)", c.n, c.start, text(c.end), lo, hi, c.lo, c.hi)
		}
	}
}

// TestSlicePreservesElementTypes guards against the stringification
// regression: slicing a value list must return elements of their original
// type, not their String() form.
func TestSlicePreservesElementTypes(t *testing.T) {
	data := listOf(core.NewInteger(3), core.NewInteger(1), core.NewInteger(2))
	result, err := sliceStartEndHandler([]core.Value{core.NewInteger(0), core.NewInteger(2), data}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := elemsOf(t, result[0])
	if len(got) != 2 {
		t.Fatalf("expected 2 elements, got %d", len(got))
	}
	for i, elem := range got {
		if !elem.Parent().ConformsTo(core.TInteger) {
			t.Errorf("element %d: expected Integer, got %s (%q)", i, elem.Parent().String(), elem.String())
		}
	}
	// Mixed scalar types round-trip unchanged.
	mixed := listOf(core.NewBoolean(true), core.NewString("x"), core.NewFloat(1.5))
	mres, err := sliceAllHandler([]core.Value{mixed}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ml := elemsOf(t, mres[0])
	if len(ml) != 3 || !ml[0].Parent().ConformsTo(core.TBoolean) ||
		!ml[1].Parent().ConformsTo(core.TString) || !ml[2].Parent().ConformsTo(core.TFloat) {
		t.Errorf("mixed slice did not preserve types: %v", ml)
	}
	// From a start: the rest, as they are.
	sres, err := sliceStartHandler([]core.Value{core.NewInteger(1), mixed}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sl := elemsOf(t, sres[0]); len(sl) != 2 || !sl[1].Parent().ConformsTo(core.TFloat) {
		t.Errorf("slice 1 of the mixed list = %v", sl)
	}
	// Negative/contrast: a string slice still yields a string (not a list).
	sres, err = sliceStartEndHandler([]core.Value{core.NewInteger(1), core.NewInteger(3), core.NewString("hello")}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !sres[0].Parent().ConformsTo(core.TString) {
		t.Errorf("string slice should stay a string, got %s", sres[0].Parent().String())
	}
}

// A slice of a list tagged [:T] keeps the tag, at run time and in check
// mode's residual; an untagged list's residual is the bare List carrier.
func TestSliceKeepsTheElementTag(t *testing.T) {
	ints := core.NewTypeLiteral(core.TInteger)
	tagged := typedOver(listOf(core.NewInteger(1), core.NewInteger(2)), ints)
	out, err := sliceStartHandler([]core.Value{core.NewInteger(1), tagged}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if elem, ok := out[0].ElemConstraint(); !ok || !core.ValuesEqual(elem, ints) {
		t.Errorf("slice 1 of a [:Integer] list = %v; want the tag kept", out[0])
	}

	r := opsReg(t)
	for i, fn := range []func([]core.Value, *core.Registry) []core.Value{sliceListReturns(0), sliceListReturns(1), sliceListReturns(2)} {
		args := make([]core.Value, i+1)
		for j := range args {
			args[j] = core.NewInteger(0)
		}
		args[i] = tagged
		res := fn(args, r)
		if elem, ok := res[0].ElemConstraint(); len(res) != 1 || !ok || !core.ValuesEqual(elem, ints) {
			t.Errorf("sliceListReturns(%d) over a [:Integer] list = %v; want the tag kept", i, res)
		}
		args[i] = listOf(core.NewInteger(1))
		if res := fn(args, r); len(res) != 1 || !res[0].Parent().Equal(core.TList) || core.IsConcrete(&res[0]) {
			t.Errorf("sliceListReturns(%d) over an untagged list = %v; want the List carrier", i, res)
		}
		// Short of its data operand, the carrier.
		if res := fn(args[:i], r); len(res) != 1 || !res[0].Parent().Equal(core.TList) {
			t.Errorf("sliceListReturns(%d) over %d operand(s) = %v; want the List carrier", i, i, res)
		}
	}
}

// ---- stack ----

// stack copies the top values of the stack into a list, which it puts on
// top: the stack below stays as it was. Its count is the value on top
// (stack takes no operand written after it), and is tested as the Integer
// it is: 2^32 + 1 is out of range here as everywhere (on a 32-bit
// platform, narrowing it to an int once made it 1).
func TestStackCollects(t *testing.T) {
	wantAnswers(t, opsReg(t), [][2]string{
		{`1 2 3 2 stack`, `1 2 3 [2 3]`},
		{`1 0 stack`, `1 []`},
		{`1 1 stack`, `1 [1]`},
		{`1 -1 stack`, `ERROR:stack: count -1 out of range (stack depth 1)`},
		{`1 2 stack`, `ERROR:stack: count 2 out of range (stack depth 1)`},
		{`1 4294967297 stack`, `ERROR:stack: count 4294967297 out of range (stack depth 1)`},
	})
	if _, err := stackCollectHandler([]core.Value{core.NewInteger(4294967297)}, nil, []core.Value{core.NewInteger(1)}, nil); err == nil {
		t.Error("stack 4294967297 over one value: want the out-of-range refusal")
	}
}

// In check mode, stack leaves the stack as it is and adds a list whose
// element type joins every value on it: the count is not known.
func TestStackCheckModel(t *testing.T) {
	r := opsReg(t)
	elemOf := func(out []core.Value) *core.Type {
		t.Helper()
		info, ok := out[len(out)-1].Data().(core.ChildTypeInfo)
		if !ok {
			t.Fatalf("the model's last value %v is not a typed list", out[len(out)-1])
		}
		return info.Child.Parent()
	}
	if out := stackCollectCheckFullStackFn(nil, nil, r); len(out) != 1 || !elemOf(out).Equal(core.TAny) {
		t.Errorf("over an empty stack: %v; want one list of Any", out)
	}
	ints := []core.Value{core.NewInteger(1), core.NewInteger(2)}
	if out := stackCollectCheckFullStackFn(nil, ints, r); len(out) != 3 || !elemOf(out).Equal(core.TInteger) {
		t.Errorf("over two Integers: %v; want them and a list of Integer", out)
	}
	mixed := []core.Value{core.NewInteger(1), core.NewString("a")}
	out := stackCollectCheckFullStackFn(nil, mixed, r)
	if want := core.CommonAncestorType(core.TInteger, core.TString); len(out) != 3 || !elemOf(out).Equal(want) {
		t.Errorf("over an Integer and a String: %v; want a list of %s", out, want)
	}
}

// ---- size ----

func TestSizeHandler(t *testing.T) {
	tests := []struct {
		name string
		val  core.Value
		want int64
	}{
		{"list", listOf(core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)), 3},
		{"map", mapOf("a", core.NewInteger(1), "b", core.NewInteger(2)), 2},
		{"string", core.NewString("hello"), 5},
		{"decimal_floors", core.NewFloat(7.9), 7},
		{"integer_magnitude", core.NewInteger(42), 42},
		{"boolean_true", core.NewBoolean(true), 1},
		{"boolean_false", core.NewBoolean(false), 0},
		{"atom_name_length", core.NewAtom("hello"), 5},
		{"path_segment_count", core.NewPathon([]string{"a", "b", "c"}, false), 3},
		{"none_is_zero", core.NewTypeLiteral(core.TNone), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := sizeHandler([]core.Value{tt.val}, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := core.AsInteger(result[0]); got != tt.want {
				t.Errorf("size(%s) = %d, want %d", tt.val, got, tt.want)
			}
		})
	}
}

// sizeReturns folds size over a concrete list or map to its count; any
// other receiver keeps the Integer carrier.
func TestSizeReturns(t *testing.T) {
	r := opsReg(t)
	if out := sizeReturns([]core.Value{listOf(core.NewInteger(1), core.NewInteger(2), core.NewInteger(3))}, r); core.Canon(out) != `3` {
		t.Errorf("sizeReturns list = %q", core.Canon(out))
	}
	if out := sizeReturns([]core.Value{mapOf("a", core.NewInteger(1))}, r); core.Canon(out) != `1` {
		t.Errorf("sizeReturns map = %q", core.Canon(out))
	}
	for name, args := range map[string][]core.Value{
		"a string":          {core.NewString("abc")},
		"a type literal":    {core.NewTypeLiteral(core.TList)},
		"no operand":        nil,
		"a typed empty map": {core.NewTypedMap(core.NewTypeLiteral(core.TString))},
	} {
		if out := sizeReturns(args, r); len(out) != 1 || core.IsConcrete(&out[0]) || !out[0].Parent().Equal(core.TInteger) {
			t.Errorf("sizeReturns over %s = %v; want the Integer carrier", name, out)
		}
	}
}

// TestBehaveSizeCheckerDoesNotFold pins the checker half (PR #325 review,
// Codex P1): sizeReturns folds a concrete container to its physical element
// count, which is only faithful when the kernel Sizer owns the dispatch. A
// `behave size` on a List refinement answers with its own body at runtime,
// so the static fold must yield to a carrier.
func TestBehaveSizeCheckerDoesNotFold(t *testing.T) {
	r := opsReg(t)
	bagType := defType(t, r, "Bag", "refine List")
	behaveOn(t, r, "size", fnOf(t, []*core.Type{bagType}, []*core.Type{core.TInteger}, "99"))
	bag := listOf(core.NewInteger(1), core.NewInteger(2), core.NewInteger(3))
	bag.SetParent(bagType)

	out := sizeReturns([]core.Value{bag}, r)
	if len(out) != 1 {
		t.Fatalf("sizeReturns = %v, want one value", out)
	}
	if core.IsConcrete(&out[0]) {
		t.Errorf("the fold fired despite the size body: %s — runtime answers 99, "+
			"a folded 3 makes the checker model a size the runtime never reports",
			out[0].String())
	}

	// Both negatives: a plain list still folds (the fold is the point), and
	// a refinement WITHOUT a size body folds too — its Sizer owner is still
	// the kernel List node.
	out = sizeReturns([]core.Value{listOf(core.NewInteger(1), core.NewInteger(2))}, r)
	if n, err := core.AsInteger(out[0]); err != nil || n != 2 {
		t.Errorf("plain-list fold regressed: %v (%v)", out[0].String(), err)
	}
	sack := listOf(core.NewInteger(1), core.NewInteger(2))
	sack.SetParent(defType(t, r, "Sack", "refine List"))
	out = sizeReturns([]core.Value{sack}, r)
	if n, err := core.AsInteger(out[0]); err != nil || n != 2 {
		t.Errorf("a body-less refinement must keep the fold: %v (%v)", out[0].String(), err)
	}
}

// ---- flatten ----

// flatten splices the lists inside a list into it, a level at a time, and
// keeps every other element as the value it is. Before, flatten went
// through Go data and back: an atom came back a String, a map with its
// keys sorted, an XML element or a reach as its text, an Integer past 2^53
// rounded, and none as the None type.
func TestFlattenAnswers(t *testing.T) {
	wantAnswers(t, opsReg(t), [][2]string{
		{`flatten [[1 2] [3 [4]]]`, `[1 2 3 [4]]`},
		{`flatten 0 [[1]]`, `[[1]]`},
		{`flatten 2 [[[[1]]]]`, `[[1]]`},
		{`flatten -1 [[1 [2 [3]]]]`, `[1 2 3]`},
		{`flatten -5 [[[[1]]]]`, `[1]`},
		{`flatten [:Integer]`, `[]`},
		{`flatten [(flex [1 2]) 3]`, `[1 2 3]`},
		{`flatten [1.5 [2.5]]`, `[1.5 2.5]`},
		{`flatten [a/q [b/q]]`, `[a/q b/q]`},
		{`flatten [{b:1 a:2}]`, `[{b:1 a:2}]`},
		{`flatten [9007199254740993 [9007199254740993]]`, `[9007199254740993 9007199254740993]`},
		{`flatten [[none] [true]]`, `[none true]`},
		{`flatten [<a>x</a> [<b/>]]`, `[<a>x</a> <b/>]`},
		{`flatten [$.a [$.b]]`, `[$.a $.b]`},
	})
}

// A flex element flatten keeps is its plain snapshot, as push keeps one:
// the answer holds no flex node, and a write through the flex list after
// does not reach it.
func TestFlattenSnapshotsFlex(t *testing.T) {
	r := opsReg(t)
	inner := core.NewFlexList([]core.Value{core.NewInteger(1)})
	out, err := flattenDepthHandler([]core.Value{core.NewInteger(0), listOf(inner)}, nil, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	kept := elemsOf(t, out[0])
	if len(kept) != 1 {
		t.Fatalf("flatten 0 [flex [1]] = %v", kept)
	}
	if _, err := core.AsFlexList(kept[0]); err == nil {
		t.Errorf("flatten kept the flex list itself: %v", kept[0])
	}
	fd, _ := core.AsFlexList(inner)
	fd.Elems = append(fd.Elems, core.NewInteger(2))
	if n := len(elemsOf(t, kept[0])); n != 1 {
		t.Errorf("a write after reached the kept snapshot: %d elements", n)
	}
}

// flatten counts the lists it splices as the levels of a walk, the list's
// own first: `flatten -1` over a list at the bound answers, and over one a
// level past it — or a flex list that holds itself — is refused, counted
// once, as every walk refuses one. An element it keeps is copied as push
// copies its operand: one at the bound is kept, one past it refused.
func TestFlattenDepth(t *testing.T) {
	r := opsReg(t)
	bound := core.MaxValueDepth
	run := func(depth int64, v core.Value) func() error {
		return func() error {
			_, err := flattenDepthHandler([]core.Value{core.NewInteger(depth), v}, nil, nil, r)
			return err
		}
	}
	out, err := flattenDepthHandler([]core.Value{core.NewInteger(-1), depthList(bound)}, nil, nil, r)
	if err != nil || core.Canon(out) != `[1]` {
		t.Errorf("flatten -1 over a list at the bound = %v, %v; want [1]", out, err)
	}
	if err := run(0, listOf(depthList(bound)))(); err != nil {
		t.Errorf("flatten 0 keeping an element at the bound: %v", err)
	}
	for name, refusal := range map[string]func() error{
		"flatten -1 over a list past the bound":           run(-1, depthList(bound+1)),
		"flatten -1 over a flex list that holds itself":   run(-1, listOf(selfList())),
		"flatten 1 keeping a flex list that holds itself": run(1, listOf(selfList())),
		"flatten 0 keeping an element past the bound":     run(0, listOf(depthList(bound+1))),
	} {
		if !refusedWith(refusal) {
			t.Errorf("%s: want the refusal, counted once", name)
		}
		wantCode(t, name, refusal(), "evaluation_limit", "flatten")
	}
}

// flatten's depth is a concrete Integer: anything else is flatten's own
// refusal.
func TestFlattenDepthBadDepth(t *testing.T) {
	r := opsReg(t)
	// AsConcreteInteger error arm: a bare Integer type literal has no data.
	_, err := flattenDepthHandler([]core.Value{core.NewTypeLiteral(core.TInteger), listOf(core.NewInteger(1))}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "flatten: depth") {
		t.Fatalf("flattenDepth: expected depth error, got %v", err)
	}
	wantCode(t, "a depth that is no Integer", err, "flatten_error", "flatten")
}

// ---- join ----

// join joins the texts of a list's elements, a comma between them unless a
// separator is given. A String gives its own text and an Atom its name; a
// number, a Boolean, none, a List and a Map give none. A one-character
// separator merges the parts where they meet: each part's trailing run of
// it, and each but the first part's leading run, is dropped, and a run
// inside a part is made one (before, a run between two runs was left: `join
// 'x' ['axxbxxc']` was 'axbxxc', and a '$' separator's merge text was read
// as a group reference: `join '$' ['a$$b' 'c']` was 'a${2}$c').
func TestJoinAnswers(t *testing.T) {
	wantAnswers(t, opsReg(t), [][2]string{
		{`join ['a' 'b' 'c']`, `'a,b,c'`},
		{`join '-' ['a' 'b']`, `'a-b'`},
		{`join '' ['a' 'b']`, `'ab'`},
		{`join ', ' ['a' 'b']`, `'a, b'`},
		{`join 'é' ['a' 'b']`, `'aéb'`},
		{`join [:String]`, `''`},
		{`join '-' [:String]`, `''`},
		{`join (flex ['a' 'b'])`, `'a,b'`},
		{`join ['a' 1 'b']`, `'a,b'`},
		{`join [1 2 3]`, `''`},
		{`join [a/q b/q]`, `'a,b'`},
		{`join [true none 1.5]`, `''`},
		{`join [['a'] {a:1}]`, `''`},
		{`join ['a' '']`, `'a'`},
		{`join [Integer]`, `''`},
		{`join '/' ['a/' '/b']`, `'a/b'`},
		{`join '/' ['/a' 'b/']`, `'/a/b'`},
		{`join '/' ['//a//b//' '//c//']`, `'//a/b/c'`},
		{`join '/' ['/' '/']`, `''`},
		{`join 'x' ['axxbxxc']`, `'axbxc'`},
		{`join '$' ['a$$b' 'c']`, `'a$b$c'`},
		{`join 'a' ['a' 'b']`, `'b'`},
		{`join '--' ['a--' '--b']`, `'a------b'`},
	})
}

// The handlers' arms: the separator must be a concrete String, and the
// list a List — a typed empty one joins to the empty string.
func TestJoinHandlers(t *testing.T) {
	r := opsReg(t)
	lst := listOf(core.NewString("a"), core.NewString("b"))
	out, err := joinDefaultHandler([]core.Value{lst}, nil, nil, r)
	if err != nil || core.Canon(out) != `'a,b'` {
		t.Fatalf("joinDefaultHandler = %v, %v; want 'a,b'", out, err)
	}
	out, err = joinSepHandler([]core.Value{core.NewString("-"), lst}, nil, nil, r)
	if err != nil || core.Canon(out) != `'a-b'` {
		t.Fatalf("joinSepHandler = %v, %v; want 'a-b'", out, err)
	}
	_, err = joinSepHandler([]core.Value{core.NewInteger(1), lst}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "join: separator:") {
		t.Errorf("a separator that is no String: %v", err)
	}
	wantCode(t, "a separator that is no String", err, "join_error", "join")
	for _, notList := range []core.Value{core.NewInteger(7), mapOf("a", core.NewString("x"))} {
		_, err := joinDefaultHandler([]core.Value{notList}, nil, nil, r)
		if want := "join: expected list, got the type " + notList.Parent().Name(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("join of %s: %v; want %q", notList, err, want)
		}
		wantCode(t, "join of a value that is no List", err, "join_error", "join")
	}
	out, err = joinSepHandler([]core.Value{core.NewString("-"), core.NewTypedList(core.NewTypeLiteral(core.TString))}, nil, nil, r)
	if err != nil || core.Canon(out) != `''` {
		t.Errorf("join of a typed empty list = %v, %v; want ''", out, err)
	}
}

// The text join takes from a value with no data of its own to read is its
// print: a function, Bytes, a typed empty map, an XML element, a Float
// whose payload no concrete read takes (a dependent scalar's, `Float gt
// 1.5`). A class instance gives none.
func TestJoinTexts(t *testing.T) {
	r := opsReg(t)
	odd := core.NewDepScalar(core.DepGT, core.NewFloat(1.5))
	for _, v := range []core.Value{
		fnOf(t, []*core.Type{core.TAny}, []*core.Type{core.TAny}, "1"),
		NewBytes([]byte("hi")),
		core.NewTypedMap(core.NewTypeLiteral(core.TString)),
		core.NewXmlElement("a", nil, nil),
		odd,
	} {
		out, err := join(r, listOf(v, core.NewString("z")), "|")
		if want := v.String() + "|z"; err != nil || len(out) != 1 || mustText(out[0]) != want {
			t.Errorf("join of %s: %v, %v; want %q", v.Parent().Name(), out, err, want)
		}
	}
	if out, err := join(r, listOf(entityInst(), core.NewString("z")), "|"); err != nil || mustText(out[0]) != "z" {
		t.Errorf("join of an instance: %v, %v; want z", out, err)
	}
}

// mustText is the String v's text, or "" when v is none.
func mustText(v core.Value) string {
	s, _ := core.AsString(v)
	return s
}

// join reads into an element only for its print: a list nested past the
// bound gives no text and is not read, while an element's print is a walk
// from the element down — of one at the bound it is the text, of one
// nested past it the refusal, counted once.
func TestJoinDepth(t *testing.T) {
	r := opsReg(t)
	bound := core.MaxValueDepth
	if out, err := joinDefaultHandler([]core.Value{depthList(bound + 1)}, nil, nil, r); err != nil || core.Canon(out) != `''` {
		t.Errorf("join of a list past the bound = %v, %v; want ''", out, err)
	}
	text := core.NewString("t")
	if _, err := joinDefaultHandler([]core.Value{listOf(xmlAround(bound, text))}, nil, nil, r); err != nil {
		t.Errorf("join of an element at the bound: %v", err)
	}
	past := func() error {
		_, err := joinDefaultHandler([]core.Value{listOf(xmlAround(bound+1, text))}, nil, nil, r)
		return err
	}
	if !refusedWith(past) {
		t.Error("join of an element past the bound: want the refusal, counted once")
	}
	var be *core.BoruError
	if err := past(); !errors.As(err, &be) || be.Src != "join" {
		t.Errorf("the refusal names %v; want join", err)
	}
}

// mergeReference is mergePart's rule as join first had it, in regular
// expressions: the trailing run of c dropped, the leading run dropped
// unless first, and each other run made one c.
func mergeReference(s string, c byte, first bool) string {
	run := regexp.QuoteMeta(string(c)) + "+"
	s = regexp.MustCompile(run+"$").ReplaceAllLiteralString(s, "")
	lead := regexp.MustCompile("^" + run).FindString(s)
	s = s[len(lead):]
	if !first {
		lead = ""
	}
	return lead + regexp.MustCompile(run).ReplaceAllLiteralString(s, string(c))
}

// mergePart agrees with the reference over every string of up to seven
// characters made of the separator and two others, first or not.
func TestMergePart(t *testing.T) {
	const c = '/'
	alphabet := []byte{c, 'a', 'b'}
	var each func(prefix []byte, n int)
	each = func(prefix []byte, n int) {
		s := string(prefix)
		for _, first := range []bool{true, false} {
			if got, want := mergePart(s, c, first), mergeReference(s, c, first); got != want {
				t.Errorf("mergePart(%q, first=%v) = %q, want %q", s, first, got, want)
			}
		}
		if n == 0 {
			return
		}
		for _, b := range alphabet {
			each(append(prefix, b), n-1)
		}
	}
	each(nil, 7)
}
