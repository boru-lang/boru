package native

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A `behave` wrapper's order, as a walk asks for it: the program's own where
// a compare body is installed, and otherwise the Behavior beneath it's — on
// the walk's count where that order reads what the pair holds (a Micron
// kind's text), where calling it would start a count of its own (NUR535). A
// Patrun's matcher renders the rules' values on the walk it is handed, too;
// the programs that ended the process are rows of
// lang/spec/edge-containers-2.tsv.

// depthOrder is an order that reads nothing a value holds.
type depthOrder struct{}

func (depthOrder) Match(Value, *Type) bool         { return true }
func (depthOrder) Format(Value) string             { return "o" }
func (depthOrder) Equal(_, _ Value) bool           { return false }
func (depthOrder) Compare(_, _ Value) (int, error) { return 7, nil }

// depthWalkOrder is an order that reads what the pair holds, on the walk it
// is handed.
type depthWalkOrder struct{ depthOrder }

func (depthWalkOrder) CompareWalk(*core.ValueWalk, Value, Value) (int, error) { return 9, nil }

// With no compare body, a wrapped order that reads what the pair holds reads
// it on the walk; one that reads nothing is Compare's; a wrapper over no
// order has none. An installed compare body is the program's order, and runs
// as Compare runs it.
func TestBehaveWrapperCompareWalk(t *testing.T) {
	a, b := NewInteger(1), NewInteger(2)
	var w core.ValueWalk

	if n, err := (&userBehavior{typeName: "W", prev: depthWalkOrder{}}).CompareWalk(&w, a, b); err != nil || n != 9 {
		t.Errorf("over an order that reads what the pair holds = %d, %v; want its CompareWalk's 9", n, err)
	}
	if n, err := (&userBehavior{typeName: "P", prev: depthOrder{}}).CompareWalk(&w, a, b); err != nil || n != 7 {
		t.Errorf("over an order that reads nothing held = %d, %v; want its Compare's 7", n, err)
	}
	if _, err := (&userBehavior{typeName: "N"}).CompareWalk(&w, a, b); !errors.Is(err, core.ErrNoComparer) {
		t.Errorf("over no order: %v, want ErrNoComparer", err)
	}

	r := w9Reg(t)
	if _, err := w9Run(t, r, `
def C (refine Integer)
behave compare/q (fn [[a:C b:C] [Integer] [0 sub 3]])`); err != nil {
		t.Fatalf("installing the compare slot: %v", err)
	}
	c := r.LookupTypeName("C").Behavior().(*userBehavior)
	if n, err := c.CompareWalk(&w, a, b); err != nil || n != -1 {
		t.Errorf("with a compare body = %d, %v; want the body's order, -1", n, err)
	}
	if w.Over() {
		t.Error("no order read past the bound, and the walk is not over")
	}
}

// A Patrun's matcher renders each rule's value a level below the Patrun, as
// ValToString spells it, on the walk it is handed: from a walk with room it
// is the Patrun's text, and from one already at the bound the first value is
// past it — the walk is over, and the text is not the Patrun's.
func TestPatrunMatcherFormatsOnTheWalk(t *testing.T) {
	m := newPatrunMatcher(TAny)
	m.order = []string{"a", "b"}
	m.side["a"] = patrunRule{disp: "a=1", val: NewInteger(1)}
	m.side["b"] = patrunRule{disp: "b=2", val: NewString("x")}

	var w core.ValueWalk
	if got := m.FormatPatrun(&w); got != "Patrun(a=1 -> 1; b=2 -> x)" || w.Over() {
		t.Fatalf("FormatPatrun = %q (over %v), want Patrun(a=1 -> 1; b=2 -> x)", got, w.Over())
	}

	var deep core.ValueWalk
	for i := 0; i < core.MaxValueDepth; i++ {
		deep.Enter()
	}
	before := core.ValueDepthRefusals()
	if got := m.FormatPatrun(&deep); got != "" || !deep.Over() {
		t.Fatalf("from a walk at the bound = %q (over %v), want \"\" with the walk over", got, deep.Over())
	}
	if n := core.ValueDepthRefusals() - before; n != 1 {
		t.Fatalf("the refusal is counted once, counted %d", n)
	}
}
