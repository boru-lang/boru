package native

// The language layer's callers of the kernel walks that count their depth
// (NUR535): the deep copy at `StructUtil.clone`, at a message `send` and at
// the check pass's read of a flex member, and the captures of a macro built
// inside a fn. Each takes the kernel's refusal of a value nested past
// core.MaxValueDepth as its own error, or — where it only models a read —
// falls back to the member's carrier. Before the count each of these
// recursed as deep as the value went, and one deep enough ran the Go stack
// out, which ends the process.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// depthCallersList is the integer 1 inside levels lists.
func depthCallersList(levels int) Value {
	v := NewInteger(1)
	for i := 0; i < levels; i++ {
		v = NewList([]Value{v})
	}
	return v
}

// depthCallersFlexList is the integer 1 inside levels flex lists.
func depthCallersFlexList(levels int) Value {
	v := NewInteger(1)
	for i := 0; i < levels; i++ {
		v = NewFlexList([]Value{v})
	}
	return v
}

func TestCloneWordDepth(t *testing.T) {
	r := seam5Reg(t)
	if _, err := cloneHandler([]Value{depthCallersList(core.MaxValueDepth + 1)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("clone of a list past the bound: error %v, want the refusal", err)
	}
	out, err := cloneHandler([]Value{depthCallersList(core.MaxValueDepth)}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("clone of a list at the bound = %v, %v", out, err)
	}
}

func TestSendDepth(t *testing.T) {
	r := seam5Reg(t)
	rt := core.NewProcessRuntime()
	defer rt.Shutdown()
	p := core.NewProcess(rt, 4, core.OverflowFail)

	// A plain list is sendable: it is the copy at the boundary that has
	// nothing to finish past the bound, and nothing reaches the mailbox.
	if _, err := sendHandler([]Value{depthCallersList(core.MaxValueDepth + 1), NewPid(p)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("send of a list past the bound: error %v, want the refusal", err)
	}
	if _, err := sendHandler([]Value{depthCallersList(core.MaxValueDepth), NewPid(p)}, nil, nil, r); err != nil {
		t.Errorf("send of a list at the bound: %v", err)
	}
}

// A macro built inside a fn captures what its body names; a body a program
// computed that nests past the bound has no captures the walk could finish.
func TestMacroCapturesDepth(t *testing.T) {
	r := seam5Reg(t)
	r.PushFnBaseline(map[string]int{})
	defer r.PopFnBaseline()
	spec := func(levels int) Value {
		return NewList([]Value{
			NewList([]Value{NewWord("p")}),
			NewList([]Value{depthCallersList(levels)}),
		})
	}
	if _, err := macroHandler([]Value{spec(core.MaxValueDepth + 1)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("a macro whose body nests past the bound: error %v, want the refusal", err)
	}
	if out, err := macroHandler([]Value{spec(core.MaxValueDepth)}, nil, nil, r); err != nil || len(out) != 1 {
		t.Errorf("a macro whose body is at the bound = %v, %v", out, err)
	}
}

// The check pass reads a flex member as an instance of its own — a copy.
// One nested past the bound has none, and the read is the member's carrier.
func TestGetNodeReturnsFlexMemberDepth(t *testing.T) {
	r := w9Reg(t)

	over := depthCallersFlexList(core.MaxValueDepth + 1)
	out := getNodeReturns([]Value{NewString("f"), w9Map("f", over)}, r)
	if len(out) != 1 || IsConcrete(&out[0]) || !out[0].Parent().ConformsTo(TList) {
		t.Errorf("a flex member past the bound read as %.60v, want its carrier", out)
	}

	at := depthCallersFlexList(core.MaxValueDepth)
	out = getNodeReturns([]Value{NewString("f"), w9Map("f", at)}, r)
	if len(out) != 1 || !IsConcrete(&out[0]) || out[0].Data() == at.Data() {
		t.Errorf("a flex member at the bound read as %.60v, want a copy of its own", out)
	}
}
