package native

// A word that applies a function value — a callback, a hook, a handler, a
// predicate — chooses the signature it runs as a call would, and a test of
// a signature tried before the first that admits the arguments, refused
// past core.MaxValueDepth, is raised at the word (NUR535). Before, the
// refusal read as no, and a catch-all after the refused signature took the
// value: the program answered as if the value were not what the refused
// test was there to catch.
//
// Each case declares a predicate type, Deep, whose body canonicalizes x, a
// list nested to the depth the registry was built with. At the bound a
// member test of Deep admits every value; past it the test is refused. So
// one program answers at the bound by the signature over Deep, and past it
// raises evaluation_limit, where main answered by the catch-all.

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// cbDepthReg is a registry with x a list levels deep and Deep the predicate
// type over it.
func cbDepthReg(t *testing.T, levels int) *Registry {
	t.Helper()
	r := seam5Reg(t)
	r.Defs.Push("x", depthList(levels))
	if _, err := seam5Run(r, `def Deep fnpred v:Any [canon x drop v]`); err != nil {
		t.Fatalf("Deep: %v", err)
	}
	return r
}

// cbDepthCase is a program whose callback has a signature over Deep tried
// first, and what it answers at the bound.
type cbDepthCase struct {
	name, src, atBound string
}

// cbDepthRun runs each case at the bound, where it answers, and past it,
// where it raises the refusal.
func cbDepthRun(t *testing.T, cases []cbDepthCase) {
	t.Helper()
	for _, c := range cases {
		out, err := seam5Run(cbDepthReg(t, core.MaxValueDepth-1), c.src)
		if err != nil || len(out) == 0 || ValToString(out[len(out)-1]) != c.atBound {
			t.Errorf("%s at the bound: %v, %v; want %s", c.name, out, err, c.atBound)
		}
		if out, err := seam5Run(cbDepthReg(t, core.MaxValueDepth+1), c.src); !core.IsValueTooDeep(err) {
			t.Errorf("%s past the bound: %v, %v; want the refusal", c.name, out, err)
		}
	}
}

const (
	cbDepthPred  = `def k fn [[p:Deep] [Any] [false] [p:Any] [Any] [true]] `
	cbDepthPred2 = `def k fn [[a:Deep b:Any] [Any] [false] [a:Any b:Any] [Any] [true]] `
)

func TestCallbackSignatureRefusesPastBound(t *testing.T) {
	cbDepthRun(t, []cbDepthCase{
		// filter's Function form (runFilterCallback).
		{"filter", cbDepthPred + `filter k/v [1 2]`, "[]"},
		// A lambda over a map (mapBody.callLambda), at each construct.
		{"each over a map", cbDepthPred + `each k/v {a:1}`, "{a:false}"},
		{"for-each over a map", cbDepthPred + `for-each k/v {a:1} 5`, "5"},
		{"fold over a map", cbDepthPred2 + `fold k/v {a:1} 0`, "false"},
		{"scan over a map", cbDepthPred2 + `scan k/v {a:1 b:2}`, "{a:1 b:false}"},
		// walk's hook (callWalkHook).
		{"walk's hook", cbDepthPred + `walk {mode: "depth"} {a:1} k/v`, "{a:1}"},
	})
	// Called from Go, with no engine to place it, each construct hands the
	// refusal up as it is, at its own name: filter and the map constructs
	// wrapped it in an error of their own, which the engine does not place.
	r := cbDepthReg(t, core.MaxValueDepth+1)
	val := func(src string) Value {
		t.Helper()
		out, err := seam5Run(r, src)
		if err != nil || len(out) != 1 {
			t.Fatalf("%s: %v, %v", src, out, err)
		}
		return out[0]
	}
	k1 := val(`fn [[p:Deep] [Any] [false] [p:Any] [Any] [true]]`)
	k2 := val(`fn [[a:Deep b:Any] [Any] [false] [a:Any b:Any] [Any] [true]]`)
	m, l := val(`{a:1 b:2}`), val(`[1]`)
	// filter and the map forms are pure's (pure/go/filter.go, map_iter.go):
	// each is called through the handler its signature holds, as the engine
	// calls it.
	filter := goHandler(t, r, "filter", TFunction, TAny)
	each := goHandler(t, r, "each", TFunction, TMap)
	forEach := goHandler(t, r, "for-each", TFunction, TMap)
	fold := goHandler(t, r, "fold", TFunction, TMap, TAny)
	scan := goHandler(t, r, "scan", TFunction, TMap)
	for word, call := range map[string]func() ([]Value, error){
		"filter":   func() ([]Value, error) { return filter([]Value{k1, l}, nil, nil, r) },
		"each":     func() ([]Value, error) { return each([]Value{k1, m}, nil, nil, r) },
		"for-each": func() ([]Value, error) { return forEach([]Value{k1, m}, nil, nil, r) },
		"fold":     func() ([]Value, error) { return fold([]Value{k2, m, NewInteger(0)}, nil, nil, r) },
		"scan":     func() ([]Value, error) { return scan([]Value{k2, m}, nil, nil, r) },
	} {
		out, err := call()
		if be, asIs := err.(*core.BoruError); !asIs || !core.IsValueTooDeep(err) || be.Src != word {
			t.Errorf("%s from Go: %v, %v; want the refusal at %s, as it is", word, out, err, word)
		}
	}
}

// StructUtil.walk's callbacks (makeWalkApply) are chosen as a call would
// choose them, and its wrapper of a callback's error hands the refusal up
// as it is.
func TestStructWalkCallbackRefusesPastBound(t *testing.T) {
	fnOf := func(r *Registry, src string) Value {
		t.Helper()
		out, err := seam5Run(r, src)
		if err != nil || len(out) != 1 {
			t.Fatalf("%s: %v, %v", src, out, err)
		}
		return out[0]
	}
	walks := map[string]func(r *Registry, cb Value) ([]Value, error){
		"before": func(r *Registry, cb Value) ([]Value, error) {
			return walkBeforeHandler([]Value{cb, depthMapOf(NewInteger(1))}, nil, nil, r)
		},
		"before and after": func(r *Registry, cb Value) ([]Value, error) {
			keep := fnOf(r, `fn [[p:Any] [Any] [p.value]]`)
			return walkBeforeAfterHandler([]Value{keep, cb, depthMapOf(NewInteger(1))}, nil, nil, r)
		},
	}
	const cb = `fn [[p:Deep] [Any] [false] [p:Any] [Any] [true]]`
	for name, walk := range walks {
		at := cbDepthReg(t, core.MaxValueDepth-1)
		if out, err := walk(at, fnOf(at, cb)); err != nil || len(out) != 1 || ValToString(out[0]) != "false" {
			t.Errorf("%s at the bound: %v, %v; want false", name, out, err)
		}
		past := cbDepthReg(t, core.MaxValueDepth+1)
		out, err := walk(past, fnOf(past, cb))
		if _, asIs := err.(*core.BoruError); !asIs || !core.IsValueTooDeep(err) {
			t.Errorf("%s past the bound: %v, %v; want the refusal, as it is", name, out, err)
		}
	}
}

// A callback's answer replaces the node it was handed, so the tree a walk
// builds can nest deeper than any answer did. A node past the bound has no
// value to hand the next callback, and the tree none to answer with: each
// is refused, as it is, where the next callback was handed the node's Go
// print, and an after callback that keeps its node answered that string.
func TestStructWalkResultRefusesPastBound(t *testing.T) {
	fnOf := func(r *Registry, src string) Value {
		t.Helper()
		out, err := seam5Run(r, src)
		if err != nil || len(out) != 1 {
			t.Fatalf("%s: %v, %v", src, out, err)
		}
		return out[0]
	}
	const deepen = `fn [[p:Any] [Any] [if (p.key eq "k") [y] [p.value]]]`
	walks := map[string]func(r *Registry) ([]Value, error){
		"before": func(r *Registry) ([]Value, error) {
			return walkBeforeHandler([]Value{fnOf(r, deepen), depthMapOf(NewInteger(1))}, nil, nil, r)
		},
		"before and after": func(r *Registry) ([]Value, error) {
			keep := fnOf(r, `fn [[p:Any] [Any] [p.value]]`)
			return walkBeforeAfterHandler([]Value{fnOf(r, deepen), keep, depthMapOf(NewInteger(1))}, nil, nil, r)
		},
	}
	for name, walk := range walks {
		// y at the bound less one: {k: y} is at the bound, and answered.
		at := seam5Reg(t)
		at.Defs.Push("y", depthList(core.MaxValueDepth-1))
		if out, err := walk(at); err != nil || len(out) != 1 || !out[0].Parent().ConformsTo(TMap) {
			t.Errorf("%s at the bound: %v, %v; want the map", name, out, err)
		}
		// y at the bound: an answer the callback may give, which makes the
		// tree one level deeper than the bound.
		past := seam5Reg(t)
		past.Defs.Push("y", depthList(core.MaxValueDepth))
		out, err := walk(past)
		if _, asIs := err.(*core.BoruError); !asIs || !core.IsValueTooDeep(err) {
			t.Errorf("%s past the bound: %v, %v; want the refusal, as it is", name, out, err)
		}
	}
}

// A service handler is applied over [req state prior], then over
// [req state]. A refused test of the first is raised: the second may be
// the catch-all it was there to keep the request from.
func TestServiceHandlerSignatureRefusesPastBound(t *testing.T) {
	svc := func(handler string) string {
		return `def svc (service {}) add {op:"x"} (` + handler + `) svc call {op:"x"} svc`
	}
	cbDepthRun(t, []cbDepthCase{
		{"the layering arity", svc(`fn [[req:Deep state:Any prior:Any] [Any] [false] [req:Any state:Any prior:Any] [Any] [true]]`), "false"},
		{"the plain arity", svc(`fn [[req:Deep state:Any] [Any] [false] [req:Any state:Any] [Any] [true]]`), "false"},
		{"no fall to the plain arity", svc(`fn [[req:Deep state:Any prior:Any] [Any] [false] [req:Any state:Any] [Any] [true]]`), "false"},
	})
}

// is answers a predicate's membership: one that could not be read to its
// end — the predicate type's body, or a test of a signature its
// application tried first — is refused, not answered false.
func TestIsPredicateRefusesPastBound(t *testing.T) {
	cbDepthRun(t, []cbDepthCase{
		{"a predicate type", `1 is Deep`, "true"},
		{"a string under a predicate type", `'a' is Deep`, "true"},
		{"a predicate type's signature", `def Deep2 fnpred [[v:Deep] [v] [v:Any] [None]] 1 is Deep2`, "true"},
		{"a predicate function's signature", `def pf fnpred [[v:Deep] [v] [v:Any] [None]] 1 is pf/v`, "true"},
		// The dispatch over a predicate type applies the predicate: its
		// refused signature is the dispatch's refusal.
		{"a parameter typed by a predicate", `def Deep2 fnpred [[v:Deep] [v] [v:Any] [None]] ` +
			`def g fn [[p:Deep2] [Any] [false] [p:Any] [Any] [true]] g 1`, "false"},
	})
	// Any other failure of a predicate function is no member, as before.
	r := cbDepthReg(t, core.MaxValueDepth+1)
	out, err := seam5Run(r, `def bad fnpred v:Any [nosuchword] 1 is bad/v`)
	if err != nil || len(out) != 1 || ValToString(out[0]) != "false" {
		t.Errorf("a predicate that fails: %v, %v; want false", out, err)
	}
}

// A mounted filesystem's handler is chosen as a call would choose it, and
// its refused test is the operation's error.
func TestMountHandlerSignatureRefusesPastBound(t *testing.T) {
	handler := func(r *Registry) *boruFileOps {
		t.Helper()
		out, err := seam5Run(r, `fn [[p:Deep] [String] ['deny'] [p:Any] [String] ['allow']]`)
		if err != nil || len(out) != 1 {
			t.Fatalf("handler: %v, %v", out, err)
		}
		om := NewOrderedMap()
		om.Set("read", out[0])
		return &boruFileOps{r: r, handlers: om}
	}
	path := []Value{NewPathonFromString("x")}
	res, err := handler(cbDepthReg(t, core.MaxValueDepth-1)).call("read", path)
	if s, sErr := res.AsConcreteString(); err != nil || sErr != nil || s != "deny" {
		t.Errorf("at the bound: %v, %v; want deny", res, err)
	}
	if res, err := handler(cbDepthReg(t, core.MaxValueDepth+1)).call("read", path); !core.IsValueTooDeep(err) {
		t.Errorf("past the bound: %v, %v; want the refusal", res, err)
	}
}

// goHandler is the Go handler of word's signature over exactly args, as r
// holds it: a word another module defines is called from Go as the engine
// calls it.
func goHandler(t *testing.T, r *Registry, word string, args ...*Type) core.Handler {
	t.Helper()
	fn := r.Lookup(word)
	if fn == nil {
		t.Fatalf("%s: no such word", word)
	}
	for i := range fn.Signatures {
		got := fn.Signatures[i].ArgTypes()
		if len(got) != len(args) {
			continue
		}
		same := true
		for j := range got {
			same = same && got[j] == args[j]
		}
		if g, ok := fn.Signatures[i].Impl.(*core.GoImpl); ok && same {
			return g.Handler
		}
	}
	t.Fatalf("%s: no Go signature over %v", word, args)
	return nil
}
