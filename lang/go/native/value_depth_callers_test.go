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

	// A list past the bound is refused by the test of what may be sent,
	// which reads the message's lists and maps to their end before the copy
	// at the boundary is made: nothing reaches the mailbox.
	if _, err := sendHandler([]Value{depthCallersList(core.MaxValueDepth + 1), NewPid(p)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("send of a list past the bound: error %v, want the refusal", err)
	}
	if _, err := sendHandler([]Value{depthCallersList(core.MaxValueDepth), NewPid(p)}, nil, nil, r); err != nil {
		t.Errorf("send of a list at the bound: %v", err)
	}

	// That test does not read an error's data, which the copy does: an
	// error carrying a list past the bound passes the test, and the copy at
	// the boundary refuses it.
	data := NewOrderedMap()
	data.Set("k", depthCallersList(core.MaxValueDepth+1))
	raised := core.NewError(&core.BoruError{Code: "c", Detail: "d", Data: data})
	if !refusedWith(func() error {
		_, err := sendHandler([]Value{raised, NewPid(p)}, nil, nil, r)
		return err
	}) {
		t.Error("send of an error carrying a list past the bound: want the copy's refusal, counted once")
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

// `await` reads each branch to its end or refuses it. Its walk stops at the
// bound and a word past the bound still runs, so a branch whose write sits
// beyond an over-deep list must not pass as reaching nothing: it would share
// the container with the other branches. At the bound the write is found.
func TestBranchSharingViolationDepth(t *testing.T) {
	r := seam5Reg(t)
	r.Defs.Push("m", NewFlexMap(NewOrderedMap()))
	branch := func(levels int) Value {
		return NewList([]Value{depthCallersList(levels), NewWord("m"), NewWord("set")})
	}
	if _, _, err := branchSharingViolation(r, []Value{branch(core.MaxValueDepth + 1)}); !core.IsValueTooDeep(err) {
		t.Errorf("a branch past the bound: error %v, want the refusal", err)
	}
	if _, err := makeBranchForks(r, []Value{branch(core.MaxValueDepth + 1)}); !core.IsValueTooDeep(err) {
		t.Errorf("forks over a branch past the bound: error %v, want the refusal", err)
	}
	if name, kind, err := branchSharingViolation(r, []Value{branch(core.MaxValueDepth)}); err != nil || name != "m" || kind != "FlexMap" {
		t.Errorf("a branch at the bound = %q, %q, %v; want m, FlexMap", name, kind, err)
	}
}
