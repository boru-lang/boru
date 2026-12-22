package process

// `send` reads a message on the kernel walks that count their depth
// (NUR535): its test of what may be sent reads the message's lists and maps
// to their end, and the deep copy at the boundary reads the rest. Each
// takes the kernel's refusal of a value nested past core.MaxValueDepth as
// its own error. Before the count each recursed as deep as the value went,
// and one deep enough ran the Go stack out, which ends the process. (The
// captures of a macro built inside a fn are pure's:
// pure/go/macro_guards_test.go; `await`'s read of its branches is
// boru:time-util's: praxis/go/modules/timeutil/await_depth_test.go.)

import (
	"testing"

	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
)

func TestSendDepth(t *testing.T) {
	r := seam5Reg(t)
	rt := core.NewProcessRuntime()
	defer rt.Shutdown()
	p := core.NewProcess(rt, 4, core.OverflowFail)

	// A list past the bound is refused by the test of what may be sent,
	// which reads the message's lists and maps to their end before the copy
	// at the boundary is made: nothing reaches the mailbox.
	if _, err := sendHandler([]core.Value{depthList(core.MaxValueDepth + 1), content.NewPid(p)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("send of a list past the bound: error %v, want the refusal", err)
	}
	if _, err := sendHandler([]core.Value{depthList(core.MaxValueDepth), content.NewPid(p)}, nil, nil, r); err != nil {
		t.Errorf("send of a list at the bound: %v", err)
	}

	// That test does not read an error's data, which the copy does: an
	// error carrying a list past the bound passes the test, and the copy at
	// the boundary refuses it.
	data := core.NewOrderedMap()
	data.Set("k", depthList(core.MaxValueDepth+1))
	raised := core.NewError(&core.BoruError{Code: "c", Detail: "d", Data: data})
	if !refusedWith(func() error {
		_, err := sendHandler([]core.Value{raised, content.NewPid(p)}, nil, nil, r)
		return err
	}) {
		t.Error("send of an error carrying a list past the bound: want the copy's refusal, counted once")
	}
}

// send's test of a message reads a flex map as a plain map (the copy at the
// boundary makes it safe), so a flex map that holds itself had no end: it
// is refused.
func TestSendSelfHoldingMap(t *testing.T) {
	r := seam5Reg(t)
	rt := core.NewProcessRuntime()
	defer rt.Shutdown()
	p := core.NewProcess(rt, 4, core.OverflowFail)
	if !refusedWith(func() error {
		_, err := sendHandler([]core.Value{selfMap(), content.NewPid(p)}, nil, nil, r)
		return err
	}) {
		t.Error("send of a flex map that holds itself: want the refusal, counted once")
	}
	if bad, err := sendableViolation(depthList(core.MaxValueDepth)); err != nil || bad != "" {
		t.Errorf("a plain list at the bound = %q, %v; want sendable", bad, err)
	}
}
