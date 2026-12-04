package check

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// bodyTrapsErrors reads a body for a `do`. A body nested past the bound is
// read to the bound, and a `do` past it still runs, so a body the walk could
// not read to its end may trap: the answer is yes, as the kernel's
// yes-or-no body tests answer (NUR535).
func TestBodyTrapsErrorsDepth(t *testing.T) {
	deep := func(levels int, inner core.Value) core.Value {
		v := inner
		for i := 0; i < levels; i++ {
			v = core.NewList([]core.Value{v})
		}
		return v
	}
	if !bodyTrapsErrors([]core.Value{deep(core.MaxValueDepth+1, core.NewInteger(1))}) {
		t.Error("a body past the bound may trap")
	}
	if bodyTrapsErrors([]core.Value{deep(core.MaxValueDepth, core.NewInteger(1))}) {
		t.Error("a body at the bound with no do does not trap")
	}
	if !bodyTrapsErrors([]core.Value{deep(core.MaxValueDepth, core.NewWord("do"))}) {
		t.Error("a do at the bound traps")
	}
}
