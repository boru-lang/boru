package timeutil

// await reads each branch to its end or refuses it (NUR535): the walks
// count their depth, and a value nested past core.MaxValueDepth is refused
// with the kernel's refusal, counted once. Before the count each recursed
// as deep as the value went, and one deep enough ran the Go stack out,
// which ends the process. Moved with the words from lang/go/native's
// value-depth suites.

import (
	"fmt"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// depthCallersList is the integer 1 inside levels lists.
func depthCallersList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// A body whose sub-program leaves a single Error value on the stack
// marks its branch as errored.
func TestRunParallelBranchSingleError(t *testing.T) {
	r := wordsRegistry(t)
	// A body whose sub-program leaves a single Error VALUE on the stack
	// (not a raised runtime error) marks the branch as errored.
	elem := core.NewList([]core.Value{core.NewError(fmt.Errorf("boom"))})
	res := runParallelBranch(r, elem)
	if !res.err {
		t.Error("a branch returning a single error value should be marked errored")
	}
}

// `await` reads each branch to its end or refuses it. Its walk stops at the
// bound and a word past the bound still runs, so a branch whose write sits
// beyond an over-deep list must not pass as reaching nothing: it would share
// the container with the other branches. At the bound the write is found.
func TestBranchSharingViolationDepth(t *testing.T) {
	r := wordsRegistry(t)
	r.Defs.Push("m", core.NewFlexMap(core.NewOrderedMap()))
	branch := func(levels int) core.Value {
		return core.NewList([]core.Value{depthCallersList(levels), core.NewWord("m"), core.NewWord("set")})
	}
	if _, _, err := branchSharingViolation(r, []core.Value{branch(core.MaxValueDepth + 1)}); !core.IsValueTooDeep(err) {
		t.Errorf("a branch past the bound: error %v, want the refusal", err)
	}
	if _, err := makeBranchForks(r, []core.Value{branch(core.MaxValueDepth + 1)}); !core.IsValueTooDeep(err) {
		t.Errorf("forks over a branch past the bound: error %v, want the refusal", err)
	}
	if name, kind, err := branchSharingViolation(r, []core.Value{branch(core.MaxValueDepth)}); err != nil || name != "m" || kind != "FlexMap" {
		t.Errorf("a branch at the bound = %q, %q, %v; want m, FlexMap", name, kind, err)
	}
}

// await reads a binding's value to its end or refuses: "nothing mutable" in
// the part it read would let a container below it be shared.
func TestAwaitSharingDepth(t *testing.T) {
	hidden := func(levels int) core.Value {
		v := core.NewFlexMap(core.NewOrderedMap())
		for i := 0; i < levels; i++ {
			v = core.NewList([]core.Value{v})
		}
		return v
	}
	if kind, err := sharedMutableKind(hidden(core.MaxValueDepth)); err != nil || kind != "FlexMap" {
		t.Errorf("a flex map at the bound = %q, %v; want FlexMap", kind, err)
	}
	if !refusedWith(func() error { _, err := sharedMutableKind(hidden(core.MaxValueDepth + 1)); return err }) {
		t.Error("a flex map past the bound: want the refusal, counted once")
	}
	// A flex map answers at its own level: one that holds itself is
	// declined before the walk goes into it.
	if kind, err := sharedMutableKind(core.NewList([]core.Value{selfMap()})); err != nil || kind != "FlexMap" {
		t.Errorf("a flex map that holds itself = %q, %v; want FlexMap", kind, err)
	}

	// A branch that names the binding.
	r := wordsRegistry(t)
	r.Defs.Push("deep", hidden(core.MaxValueDepth+1))
	branch := core.NewList([]core.Value{core.NewWord("deep"), core.NewWord("drop")})
	if _, err := makeBranchForks(r, []core.Value{branch}); !core.IsValueTooDeep(err) {
		t.Errorf("a branch that names a binding past the bound: %v; want the refusal", err)
	}
	// A branch whose reference goes opaque falls back to the whole scope.
	opaque := core.NewList([]core.Value{core.NewWord("nowhere"), core.NewWord("drop")})
	if _, _, err := branchSharingViolation(r, []core.Value{opaque}); !core.IsValueTooDeep(err) {
		t.Errorf("an opaque branch over a scope with a binding past the bound: %v; want the refusal", err)
	}
	r.Defs.Pop("deep")
	r.Defs.Push("deep", hidden(core.MaxValueDepth))
	if name, kind, err := branchSharingViolation(r, []core.Value{opaque}); err != nil || name != "deep" || kind != "FlexMap" {
		t.Errorf("an opaque branch over a binding at the bound = %q, %q, %v; want deep, FlexMap", name, kind, err)
	}
}
