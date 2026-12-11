package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The macro words' guards a surface program cannot reach through signature
// dispatch, each with its positive twin.

// parse over a Function-family value with no FnDefInfo payload: under
// analysis a carrier degrades to dynamic(Any); a concrete one — only a
// crafted value — is refused.
func TestParseFnExpandRefusesACraftedFunction(t *testing.T) {
	r := opsReg(t)
	crafted := core.NewValueRaw(core.TFunction, core.IntPayload{N: 1})
	src := core.NewString("x")
	if _, err := parseFnExpand(crafted, []core.Value{crafted, src}, r); err == nil ||
		!strings.Contains(err.Error(), "not a usable function value") {
		t.Fatalf("a crafted fn value: %v, want the parse_error refusal", err)
	}
	defer r.Check.Begin()()
	out, err := parseFnExpand(core.NewCarrier(core.TFunction), []core.Value{core.NewCarrier(core.TFunction), src}, r)
	if err != nil || len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Fatalf("a fn carrier under analysis: %v / %v, want dynamic(Any)", out, err)
	}
}

// A macro built inside a fn captures what its body names; a body a program
// computed that nests past the bound has no captures the walk could finish.
func TestMacroCapturesDepth(t *testing.T) {
	r := opsReg(t)
	r.PushFnBaseline(map[string]int{})
	defer r.PopFnBaseline()
	spec := func(levels int) core.Value {
		return core.NewList([]core.Value{
			core.NewList([]core.Value{core.NewWord("p")}),
			core.NewList([]core.Value{depthList(levels)}),
		})
	}
	if _, err := macroHandler([]core.Value{spec(core.MaxValueDepth + 1)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("a macro whose body nests past the bound: error %v, want the refusal", err)
	}
	if out, err := macroHandler([]core.Value{spec(core.MaxValueDepth)}, nil, nil, r); err != nil || len(out) != 1 {
		t.Errorf("a macro whose body is at the bound = %v, %v", out, err)
	}
}
