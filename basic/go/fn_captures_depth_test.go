package basic

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The captures of a fn or a lambda made inside a fn are part of what it is.
// A body is data a program can compute — `fn {} [Any] b`, `[] b afn` — and
// one that nests past core.MaxValueDepth has no captures the walk could
// finish: the construction is the kernel's evaluation_limit refusal
// (NUR535), where the walk read the body whole and one nested deep enough
// ran the Go stack out. At the bound it is built.

// depthBodyList is the integer 1 inside levels lists.
func depthBodyList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

func TestFnConstructCapturesDepth(t *testing.T) {
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	// Inside a fn: the baseline its captures are measured against.
	r.PushFnBaseline(map[string]int{})
	defer r.PopFnBaseline()

	triple := func(levels int) []core.Value {
		return []core.Value{
			core.NewList(nil),
			core.NewList([]core.Value{core.NewWord("Any")}),
			core.NewList([]core.Value{depthBodyList(levels)}),
		}
	}
	if _, err := FnConstruct(r, triple(core.MaxValueDepth+1), nil); !core.IsValueTooDeep(err) {
		t.Errorf("fn over a body past the bound: error %v, want the refusal", err)
	}
	if out, err := FnConstruct(r, triple(core.MaxValueDepth), nil); err != nil || len(out) != 1 {
		t.Errorf("fn over a body at the bound = %v, %v", out, err)
	}
}

func TestAfnCapturesDepth(t *testing.T) {
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	r.PushFnBaseline(map[string]int{})
	defer r.PopFnBaseline()

	// args[0] is the body, args[1] the input: `input afn body`.
	args := func(levels int) []core.Value {
		return []core.Value{core.NewList([]core.Value{depthBodyList(levels)}), core.NewList(nil)}
	}
	if _, err := AfnHandler(args(core.MaxValueDepth+1), nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("a lambda over a body past the bound: error %v, want the refusal", err)
	}
	if out, err := AfnHandler(args(core.MaxValueDepth), nil, nil, r); err != nil || len(out) != 1 {
		t.Errorf("a lambda over a body at the bound = %v, %v", out, err)
	}
}
