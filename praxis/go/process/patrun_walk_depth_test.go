package process

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A Patrun's matcher renders the rules' values on the walk it is handed, as
// a `behave` wrapper's order does (pure/go/behave_test.go) — on the walk's
// count, where calling it would start a count of its own (NUR535); the
// programs that ended the process are rows of
// lang/spec/edge-containers-2.tsv.

// A Patrun's matcher renders each rule's value a level below the Patrun, as
// ValToString spells it, on the walk it is handed: from a walk with room it
// is the Patrun's text, and from one already at the bound the first value is
// past it — the walk is over, and the text is not the Patrun's.
func TestPatrunMatcherFormatsOnTheWalk(t *testing.T) {
	m := newPatrunMatcher(core.TAny)
	m.order = []string{"a", "b"}
	m.side["a"] = patrunRule{disp: "a=1", val: core.NewInteger(1)}
	m.side["b"] = patrunRule{disp: "b=2", val: core.NewString("x")}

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
