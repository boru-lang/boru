package pure

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// filter's Function form and walk's hook choose the signature their
// callback runs as a call would, and a test of a signature tried before
// the first that admits the argument, refused past core.MaxValueDepth, is
// raised at the word as it is (NUR535). Read as no, the refusal would let
// a catch-all after the refused signature take the value: the program
// would answer as if the value were not what the refused test was there
// to catch.

// deepCallback is a registry holding Deep, a predicate type whose test
// compares x, a list nested levels deep, with itself — within the bound
// every value is a member, past it the test is refused — and a callback
// whose first signature is over Deep, answering false, and whose second
// takes any value, answering true.
func deepCallback(t *testing.T, levels int) (*core.Registry, core.Value) {
	t.Helper()
	r := opsReg(t)
	r.Defs.Push("x", depthList(levels))
	test := core.MarkPredicateFn(fnParams(t, []core.FnParam{{Name: "v", Type: core.TAny}}, types(core.TAny), "x deq x"))
	if err := core.InstallType(r, "Deep", test); err != nil {
		t.Fatal(err)
	}
	deep := r.LookupTypeName("Deep")
	if deep == nil {
		t.Fatal("Deep named no type")
	}
	sigOver := func(param *core.Type, body string) core.Signature {
		fn := fnParams(t, []core.FnParam{{Name: "p", Type: param}}, types(core.TAny), body)
		return fn.Data().(*core.FnDefInfo).Signatures[0]
	}
	return r, core.NewFunction(core.FnDefInfo{Signatures: []core.Signature{sigOver(deep, "false"), sigOver(core.TAny, "true")}})
}

func TestCallbackSignatureRefusedPastTheBound(t *testing.T) {
	words := []struct {
		name, atBound string
		run           func(r *core.Registry, cb core.Value) ([]core.Value, error)
	}{
		// At the bound the signature over Deep takes each pair: filter
		// keeps nothing.
		{"filter", "[]", func(r *core.Registry, cb core.Value) ([]core.Value, error) {
			return filterWith(t, r, cb, listOf(core.NewInteger(1), core.NewInteger(2)))
		}},
		// A hook's answer is not walk's: walk answers its data.
		{"walk", "{a:1}", func(r *core.Registry, cb core.Value) ([]core.Value, error) {
			return walkOver(r, "depth", mapOf("a", core.NewInteger(1)), cb)
		}},
	}
	for _, w := range words {
		r, cb := deepCallback(t, core.MaxValueDepth-1)
		if out, err := w.run(r, cb); err != nil || core.Canon(out) != w.atBound {
			t.Errorf("%s at the bound: %s, %v; want %s", w.name, core.Canon(out), err, w.atBound)
		}
		r, cb = deepCallback(t, core.MaxValueDepth+1)
		out, err := w.run(r, cb)
		be, asIs := err.(*core.BoruError)
		if !asIs || !core.IsValueTooDeep(err) || be.Src != w.name {
			t.Errorf("%s past the bound: %v, %v; want the refusal at %s, as it is", w.name, out, err, w.name)
		}
	}
}
