package timeutil

import (
	core "github.com/boru-lang/boru/core/go"

	"testing"
)

// Wave-7 coverage for await.go (the branch-error and
// multi-value awaitFull arms) — design/TEST-SEAMS.10.md.

func TestRunParallelBranchError(t *testing.T) {
	r := wordsRegistry(t)
	// A list branch whose body raises produces an error result.
	pr := runParallelBranch(r, core.NewList([]core.Value{core.NewWord("zzz_undef_word_xyz")}))
	if !pr.err {
		t.Fatal("runParallelBranch of erroring body should set err=true")
	}
	// Positive pair: a non-list element passes through.
	pr = runParallelBranch(r, core.NewInteger(5))
	if pr.err || len(pr.values) != 1 {
		t.Fatalf("runParallelBranch(5) = %+v", pr)
	}
	// A plain fn VALUE element carrying no compiled ref (an fn stored in a
	// def'd parallels list) is not a compiled-branch carrier: it passes
	// through as-is, exactly like any other non-list element.
	fnVal := core.ValueOf(&core.Datum{Parent: core.TFunction, Data: &core.FnDefInfo{
		Signatures: []core.Signature{{Impl: &core.BoruImpl{Body: []core.Value{core.NewInteger(1)}}}},
	}})
	pr = runParallelBranch(r, fnVal)
	if pr.err || len(pr.values) != 1 || !pr.values[0].Parent().Equal(core.TFunction) {
		t.Fatalf("runParallelBranch(plain fn) = %+v, want the fn value passed through", pr)
	}
}

func TestAwaitFullMultiValueBranch(t *testing.T) {
	r := wordsRegistry(t)
	// A branch whose body leaves two values on the stack takes awaitFull's
	// "wrap in a List" arm; a scalar branch takes the single-value arm.
	elems := []core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		core.NewInteger(9),
	}
	out, err := awaitFull(r, elems)
	if err != nil || len(out) != 1 {
		t.Fatalf("awaitFull = %v / %v", out, err)
	}
	rl, aerr := core.AsList(out[0])
	if aerr != nil || rl.Len() != 2 {
		t.Fatalf("awaitFull result should have 2 status maps, got %v", out[0])
	}
}
