package pure

import (
	"fmt"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The type words past the depth bound (NUR535): is, teq, enum and the
// behave wrapper's unifier answer for a value at the bound and raise the
// refusal for one nested past it. Moved here with the words from
// lang/go/native's unify_depth_words_test.go and value_depth_*_test.go,
// which keep the programs.

// `is` decides membership by the unification, and then compares what the
// unification gave back with the value: a value handed back as it stands is
// a member with nothing to compare, and a comparison refused at the bound is
// the word's refusal.
func TestIsComparesWhatTheUnificationGaveBack(t *testing.T) {
	r := opsReg(t)
	l := depthList(core.MaxValueDepth + 1)
	is := func(a, b core.Value) ([]core.Value, error) { return isHandler([]core.Value{b, a}, nil, nil, r) }

	// The very list against itself: handed back unchanged.
	if out, err := is(l, l); !core.IsValueTooDeep(err) {
		t.Errorf("a list past the bound against itself is unified by a walk past it: %s", short(out, err))
	}
	shallow := core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)})
	if out, err := is(shallow, shallow); err != nil || len(out) != 1 || out[0].String() != "true" {
		t.Errorf("a list is itself: %s", short(out, err))
	}
	// Against a list type that reads one level the unification answers,
	// with a list of its own, and the comparison of the two is refused.
	anyList := core.NewTypedList(core.NewTypeLiteral(core.TAny))
	if _, err := core.UnifyExplainR(anyList, l, r); err != nil {
		t.Fatalf("[:Any] admits a list past the bound: %v", err)
	}
	if out, err := is(l, anyList); !core.IsValueTooDeep(err) {
		t.Errorf("the comparison past the bound is refused: %s", short(out, err))
	}
	at := depthList(core.MaxValueDepth)
	if out, err := is(at, anyList); err != nil || len(out) != 1 || out[0].String() != "true" {
		t.Errorf("at the bound the comparison is made: %s", short(out, err))
	}
}

// A `behave` slot leaves unification to the Behavior beneath it wherever no
// unify body runs, and says so (core.UnifyDelegating): the kernel's walk
// runs that rule as a step of its own, on its count.
func TestBehaveWrapperNamesItsUnifier(t *testing.T) {
	r := opsReg(t)
	// def S [:Integer]  behave size/q (fn [[xs:S] [Integer] [42]])
	st := defType(t, r, "S", "[:Integer]")
	sized := behaveOn(t, r, "size", fnOf(t, []*core.Type{st}, []*core.Type{core.TInteger}, "42"))
	// def U [:Integer]  behave unify/q (fn [[a:U b:U] [Any] [b]])
	ut := defType(t, r, "U", "[:Integer]")
	unifying := behaveOn(t, r, "unify", fnParams(t,
		[]core.FnParam{{Name: "a", Type: ut}, {Name: "b", Type: ut}}, []*core.Type{core.TAny}, "b"))

	if _, ok := sized.prev.(core.Unifier); !ok {
		t.Fatalf("S's body has no Unifier beneath the slot: %T", sized.prev)
	}
	if got := sized.DelegatesUnifyTo(); got != sized.prev {
		t.Errorf("S unifies by %T, want the Behavior it wraps (%T)", got, sized.prev)
	}
	// A unify body runs itself — until it unifies a value of its own type,
	// which is then the wrapped Behavior's to unify.
	if got := unifying.DelegatesUnifyTo(); got != nil {
		t.Errorf("U, with a unify body, unifies by %T; want its own body", got)
	}
	unifying.inUnify = true
	if got := unifying.DelegatesUnifyTo(); got != unifying.prev {
		t.Errorf("U inside its own unify body unifies by %T, want the wrapped Behavior", got)
	}
	unifying.inUnify = false
	// Wrapping no Unifier, there is none to name: a newtype matches by its
	// tag, and has no rule to run.
	// def N refine Integer  behave size/q (fn [[n:N] [Integer] [42]])
	nt := defType(t, r, "N", "refine Integer")
	if got := behaveOn(t, r, "size", fnOf(t, []*core.Type{nt}, []*core.Type{core.TInteger}, "42")).DelegatesUnifyTo(); got != nil {
		t.Errorf("a slot over a newtype names %T", got)
	}
	if got := (&userBehavior{typeName: "B"}).DelegatesUnifyTo(); got != nil {
		t.Errorf("a wrapper over nothing names %T", got)
	}
}

// short is what a test says of a run: its values and error, cut short — a
// value past the bound prints as the marker, but one at it prints whole.
func short(out []core.Value, err error) string {
	s := fmt.Sprint(out, " ", err)
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}

func TestTeqDepth(t *testing.T) {
	r := opsReg(t)
	union := func(v core.Value) core.Value {
		return core.NewDisjunct([]core.Value{v, core.NewTypeLiteral(core.TString)})
	}
	teq := func(a, b core.Value) ([]core.Value, error) { return teqHandler([]core.Value{a, b}, nil, nil, r) }
	deepOne, deepTwo := leafList(9000, core.NewInteger(1)), leafList(9000, core.NewInteger(2))
	if out, err := teq(union(deepOne), union(leafList(9000, core.NewInteger(1)))); err != nil || len(out) != 1 || !mustB(out[0]) {
		t.Errorf("teq of two equal unions 9,000 deep = %v, %v, want true", out, err)
	}
	if out, err := teq(union(deepOne), union(deepTwo)); err != nil || len(out) != 1 || mustB(out[0]) {
		t.Errorf("teq of two unions that differ at the bottom = %v, %v, want false", out, err)
	}
	past := leafList(core.MaxValueDepth+1, core.NewInteger(1))
	if !refusedWith(func() error { _, err := teq(union(past), union(past)); return err }) {
		t.Error("teq of two unions past the bound: want the refusal, counted once")
	}
	if !refusedWith(func() error { _, err := teq(union(selfMap()), union(selfMap())); return err }) {
		t.Error("teq of two unions holding a map that holds itself: want the refusal, counted once")
	}
	// A value that is not a type is not teq to anything, at any depth.
	if out, err := teq(past, past); err != nil || len(out) != 1 || mustB(out[0]) {
		t.Errorf("teq of two lists = %v, %v, want false", out, err)
	}
}

// `is Type`, a child-typed `enum` and `istype` answer with a type test of
// their argument (istype searches it for a type), so they answer for one
// at the bound and raise the walk's refusal for one nested past it, not a
// plain no (NUR535).
func TestTypeWordsThatWalkTheirArgument(t *testing.T) {
	r := opsReg(t)
	// shape is a record shape levels maps deep whose deepest field is a
	// type: the walk enters each map inside the outermost.
	shape := func(levels int) core.Value {
		v := core.NewTypeLiteral(core.TInteger)
		for i := 0; i < levels; i++ {
			m := core.NewOrderedMap()
			m.Set("k", v)
			v = core.NewMap(m)
		}
		return v
	}
	isType := func(v core.Value) ([]core.Value, error) {
		return isHandler([]core.Value{core.NewTypeLiteral(core.TType), v}, nil, nil, r)
	}
	if out, err := isType(shape(core.MaxValueDepth + 1)); err != nil || len(out) != 1 {
		t.Errorf("is Type at the bound: %v, %v; want true", out, err)
	} else if b, _ := core.AsBoolean(out[0]); !b {
		t.Errorf("is Type at the bound: %v; want true", out)
	}
	if out, err := isType(shape(core.MaxValueDepth + 2)); !core.IsValueTooDeep(err) {
		t.Errorf("is Type one past the bound: %v, %v; want the refusal", out, err)
	}

	// enum checks each element against the list's child type.
	enumOf := func(levels int) ([]core.Value, error) {
		list := core.NewTypedListWithElements(depthListTypeOf(levels), []core.Value{depthList(levels)})
		return enumHandler([]core.Value{list}, nil, nil, r)
	}
	if out, err := enumOf(core.MaxValueDepth); err != nil || len(out) != 1 {
		t.Errorf("enum at the bound: %v, %v; want the enum", short(out, err), err)
	}
	if out, err := enumOf(core.MaxValueDepth + 1); !core.IsValueTooDeep(err) {
		t.Errorf("enum one past the bound: %v; want the refusal", short(out, err))
	}

	istype := func(v core.Value) ([]core.Value, error) { return istypeHandler([]core.Value{v}, nil, nil, r) }
	if out, err := istype(depthList(core.MaxValueDepth)); err != nil || len(out) != 1 || mustB(out[0]) {
		t.Errorf("istype at the bound: %v, %v; want false", out, err)
	}
	if out, err := istype(depthList(core.MaxValueDepth + 1)); !core.IsValueTooDeep(err) {
		t.Errorf("istype one past the bound: %v, %v; want the refusal", out, err)
	}
}

func mustB(v core.Value) bool {
	b, _ := core.AsBoolean(v)
	return b
}

// depthListTypeOf is `[:[: … Integer]]`, levels typed lists deep.
func depthListTypeOf(levels int) core.Value {
	v := core.NewTypeLiteral(core.TInteger)
	for i := 0; i < levels; i++ {
		v = core.NewTypedList(v)
	}
	return v
}
