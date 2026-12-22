package shrink

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/stackform"
)

// nestedList is the integer 1 inside n lists, each holding the next.
func nestedList(n int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < n; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// TestLiteralComplexityCountsItsDepth: the cost walk prices a list nested
// to the bound in full, and stops at the bound for one nested past it or a
// flexible list that holds itself, where it recursed until the Go stack
// overflowed and ended the process (NUR535: `Test.check-prop` shrinking a
// failing input that holds itself).
func TestLiteralComplexityCountsItsDepth(t *testing.T) {
	// At the bound: every level read. Each list counts its one element,
	// and the integer 1 at the bottom counts 1.
	before := core.ValueDepthRefusals()
	if got, want := literalComplexity(nestedList(core.MaxValueDepth)), core.MaxValueDepth+1; got != want {
		t.Errorf("literalComplexity(list nested to the bound) = %d, want %d", got, want)
	}
	if core.ValueDepthRefusals() != before {
		t.Errorf("a list nested to the bound was refused")
	}

	// Past it: the walk stops at the bound, counted as a refusal. The list
	// at the bound counts its element without reading it.
	before = core.ValueDepthRefusals()
	if got, want := literalComplexity(nestedList(core.MaxValueDepth+1)), core.MaxValueDepth+1; got != want {
		t.Errorf("literalComplexity(list nested past the bound) = %d, want %d", got, want)
	}
	if core.ValueDepthRefusals() != before+1 {
		t.Errorf("a list nested past the bound was not refused once")
	}

	// A flexible list that holds itself, after an integer 7: each level
	// counts its two elements and the integer's 7, down to the bound.
	self := core.NewFlexList(nil)
	fd := self.Data().(*core.FlexListData)
	fd.Elems = append(fd.Elems, core.NewInteger(7), self)
	before = core.ValueDepthRefusals()
	got := literalComplexity(self)
	if core.ValueDepthRefusals() != before+1 {
		t.Errorf("a flexible list that holds itself was not refused once")
	}
	// The integer is a level below its list, as the list is, so the walk
	// reads MaxValueDepth levels in full (two elements, 7 for the integer)
	// and the level at the bound counts its two elements and reads neither.
	if want := core.MaxValueDepth*(2+7) + 2; got != want {
		t.Errorf("literalComplexity(flex list that holds itself) = %d, want %d", got, want)
	}

	// ShrinkCost over a push of it ends too.
	form := &stackform.StackForm{Ops: []stackform.Op{stackform.PushLit{V: self}}}
	if c := ShrinkCost(form, DefaultPolicy()); c != got+1 {
		t.Errorf("ShrinkCost([PushLit self]) = %d, want %d", c, got+1)
	}
}
