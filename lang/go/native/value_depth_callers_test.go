package native

// The language layer's callers of the kernel walks that count their depth
// (NUR535): the deep copy at a message `send` and the check pass's read of
// a flex member. Each takes the kernel's refusal of a value nested past
// core.MaxValueDepth as its own error, or — where it only models a read —
// falls back to the member's carrier. Before the count each of these
// recursed as deep as the value went, and one deep enough ran the Go stack
// out, which ends the process. (The captures of a macro built inside a fn
// are pure's: pure/go/macro_guards_test.go; `await`'s read of its branches
// is boru:time-util's: praxis/go/modules/timeutil/await_depth_test.go.)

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
