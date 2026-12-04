package native

import (
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The words whose answer IS a unification — unify, is, tand, tall, case, a
// typed def, make's field checks, set on a class field, a generic's bound —
// answer for a pair at the bound and raise the unifier's refusal for one
// nested past it: a verdict made up at the limit is not the program's
// (NUR535). The rows with a value that holds itself are
// lang/spec/edge-containers-2.tsv's. A TYPE nested past the bound is built
// in Go here: written in source it is a redefinition in a loop, which the
// check pass does not follow.

// depthListTypeOf is `[:[: … Integer]]`, levels typed lists deep.
func depthListTypeOf(levels int) Value {
	v := NewTypeLiteral(core.TInteger)
	for i := 0; i < levels; i++ {
		v = core.NewTypedList(v)
	}
	return v
}

// depthWordsReg is a registry with, for a pair of each shape a word below
// unifies, one at the bound for levels MaxValueDepth-1 and one past it for
// MaxValueDepth:
//
//   - T and T2, two list types whose bodies are levels typed lists deep, and
//     v, the integer 1 inside levels lists. A type's body is a level of its
//     own, so the innermost pair of v against T is levels+1 deep, and so is
//     that of u, a list type as deep as T's body, against T;
//   - w and w2, two list types levels+1 deep: an intersection reads a type's
//     content, not the type, so it is handed the content.
func depthWordsReg(t *testing.T, levels int) *Registry {
	t.Helper()
	r := w9Reg(t)
	for _, name := range []string{"T", "T2"} {
		if _, err := r.DefineType(name, depthListTypeOf(levels)); err != nil {
			t.Fatalf("define %s: %v", name, err)
		}
	}
	r.Defs.Push("v", depthList(levels))
	r.Defs.Push("u", depthListTypeOf(levels))
	r.Defs.Push("w", depthListTypeOf(levels+1))
	r.Defs.Push("w2", depthListTypeOf(levels+1))
	return r
}

// depthWordPrograms are the words over the pairs of depthWordsReg; each
// answers at the bound with one value or more. A list handed to `case` is
// code, run for its last value: `[v]` hands it v.
var depthWordPrograms = []struct{ name, src string }{
	{"is", `v is T`},
	{"unify", `v unify T`},
	{"tand", `w tand w2`},
	{"tall", `tall [w w2]`},
	{"typed def", `def y:T v y`},
	{"case", `case [v] [ T [ drop 1 ] [ drop 2 ] ]`},
	{"make record", `def R refine Record [a:T] make R [v]`},
	{"make class", `def S class {a:T} end make S {a:v}`},
	{"make table", `def Row (refine Record [{a:T}]) def Tb (refine Table Row) make Tb [[v]]`},
	{"make micron", `def Deepon refine Micron {foo:T} make Deepon {foo:v}`},
	{"set class field", `def S class {a:T} end def s (make S {a:[]}) s set a v end s`},
	{"generic bound", `def H gen [(U extends T)] class {x:U} end H of [u]`},
}

// short is what a test says of a run: its values and error, cut short — a
// value past the bound prints as the marker, but one at it prints whole.
func short(out []Value, err error) string {
	s := fmt.Sprint(out, " ", err)
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}

func TestUnifyWordsAtTheBound(t *testing.T) {
	for _, p := range depthWordPrograms {
		r := depthWordsReg(t, core.MaxValueDepth-1)
		out, err := w9Run(t, r, p.src)
		if err != nil || len(out) == 0 {
			t.Errorf("%s at the bound: %s", p.name, short(out, err))
		}
	}
	// The verdicts are the rules': a value of the type is a member, the
	// case runs the clause it matches, a value of another shape is not.
	r := depthWordsReg(t, core.MaxValueDepth-1)
	if out, err := w9Run(t, r, `(v is T) and ((case [v] [ T [ drop 1 ] [ drop 2 ] ]) eq 1)`); err != nil || len(out) != 1 || out[0].String() != "true" {
		t.Errorf("v is a T and the case takes T's clause: %s", short(out, err))
	}
	if out, err := w9Run(t, r, `([v] is T) or ((case [[v]] [ T [ drop 1 ] [ drop 2 ] ]) eq 1)`); err != nil || len(out) != 1 || out[0].String() != "false" {
		t.Errorf("a list one level deeper is not a T: %s", short(out, err))
	}
}

func TestUnifyWordsPastTheBoundRaise(t *testing.T) {
	for _, p := range depthWordPrograms {
		r := depthWordsReg(t, core.MaxValueDepth)
		out, err := w9Run(t, r, p.src)
		if !core.IsValueTooDeep(err) {
			t.Errorf("%s past the bound: want the refusal, got %s", p.name, short(out, err))
		}
	}
	// A word that reads one level answers as for any value.
	r := depthWordsReg(t, core.MaxValueDepth)
	if out, err := w9Run(t, r, `(v is List) and ((size v) eq 1)`); err != nil || len(out) != 1 || out[0].String() != "true" {
		t.Errorf("v is a list of one: %s", short(out, err))
	}
	// A typed def over the type's first level binds as before, and a clause
	// the value fails at the first level is passed over.
	if out, err := w9Run(t, r, `def y:List v (case [y] [ Integer [ drop 1 ] [ drop 2 ] ])`); err != nil || len(out) != 1 || out[0].String() != "2" {
		t.Errorf("a list past the bound is a List, and no Integer: %s", short(out, err))
	}
}

// `is` decides membership by the unification, and then compares what the
// unification gave back with the value: a value handed back as it stands is
// a member with nothing to compare, and a comparison refused at the bound is
// the word's refusal.
func TestIsComparesWhatTheUnificationGaveBack(t *testing.T) {
	r := w9Reg(t)
	l := depthList(core.MaxValueDepth + 1)
	is := func(a, b Value) ([]Value, error) { return isHandler([]Value{b, a}, nil, nil, r) }

	// The very list against itself: handed back unchanged.
	if out, err := is(l, l); !core.IsValueTooDeep(err) {
		t.Errorf("a list past the bound against itself is unified by a walk past it: %s", short(out, err))
	}
	shallow := NewList([]Value{NewInteger(1), NewInteger(2)})
	if out, err := is(shallow, shallow); err != nil || len(out) != 1 || out[0].String() != "true" {
		t.Errorf("a list is itself: %s", short(out, err))
	}
	// Against a list type that reads one level the unification answers,
	// with a list of its own, and the comparison of the two is refused.
	anyList := core.NewTypedList(NewTypeLiteral(core.TAny))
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
	r := w9Reg(t)
	if _, err := w9Run(t, r, `
def S [:Integer]
behave size/q (fn [[xs:S] [Integer] [42]])
def U [:Integer]
behave unify/q (fn [[a:U b:U] [Any] [b]])`); err != nil {
		t.Fatalf("installing the slots: %v", err)
	}
	sized := r.LookupTypeName("S").Behavior().(*userBehavior)
	unifying := r.LookupTypeName("U").Behavior().(*userBehavior)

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
	if _, err := w9Run(t, r, `def N refine Integer behave size/q (fn [[n:N] [Integer] [42]])`); err != nil {
		t.Fatalf("installing the newtype's slot: %v", err)
	}
	if got := r.LookupTypeName("N").Behavior().(*userBehavior).DelegatesUnifyTo(); got != nil {
		t.Errorf("a slot over a newtype names %T", got)
	}
	if got := (&userBehavior{typeName: "B"}).DelegatesUnifyTo(); got != nil {
		t.Errorf("a wrapper over nothing names %T", got)
	}
}

// A unify body that runs something refused at the bound refuses the
// unification that ran it; at the bound the body answers.
func TestBehaveUnifyBodyRefusalIsTheChains(t *testing.T) {
	const slot = `
def D (refine List)
behave unify/q (fn [[a:D b:D] [Any] [(canon [a b]) drop b]])
`
	for _, tc := range []struct {
		levels  int
		refused bool
	}{{core.MaxValueDepth - 1, false}, {core.MaxValueDepth, true}} {
		r := w9Reg(t)
		if _, err := w9Run(t, r, slot); err != nil {
			t.Fatalf("installing the slot: %v", err)
		}
		// canon [a b] is one level deeper than the value unified.
		r.Defs.Push("x", depthList(tc.levels))
		out, err := w9Run(t, r, `D unify x`)
		if tc.refused != core.IsValueTooDeep(err) {
			t.Errorf("levels %d: refused %v, got %s", tc.levels, tc.refused, short(out, err))
		}
		if !tc.refused && (len(out) != 2 || out[1].String() != "true") {
			t.Errorf("levels %d: the body answers: %s", tc.levels, short(out, err))
		}
	}
	// A body that fails for another reason is a failure, not a refusal.
	r := w9Reg(t)
	out, err := w9Run(t, r, `
def E (refine List)
behave unify/q (fn [[a:E b:E] [Any] [raise boom "no"]])
E unify [1]`)
	if err != nil || len(out) != 2 || out[1].String() != "false" || !strings.Contains(out[0].String(), "unify-fail") {
		t.Errorf("a failing body fails the unification: %s", short(out, err))
	}
}
