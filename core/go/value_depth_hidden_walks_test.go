package core

import (
	"reflect"
	"strconv"
	"testing"
)

// The walks the two audits of the call graph could not see: a closure that
// calls itself through a variable, and a search along a chain of calls. A
// third audit (2026-12-04) follows a call through a variable bound to a
// closure, and a function named as a value; these are what it found.

// --- ValueWalk: the kernel's count for the code above it -----------------------

// A ValueWalk goes MaxValueDepth levels down; the next is refused and
// counted, and the walk is over: every later Enter fails at once, and is not
// counted again. Leave ends a level, so a walk that came back up can go down
// again.
func TestValueWalk(t *testing.T) {
	var w ValueWalk
	for i := 0; i < 3; i++ {
		if !w.Enter() {
			t.Fatalf("level %d refused near the top", i+1)
		}
	}
	for i := 0; i < 3; i++ {
		w.Leave()
	}
	for i := 0; i < MaxValueDepth; i++ {
		if !w.Enter() {
			t.Fatalf("level %d refused: a walk that came back up goes down to the bound", i+1)
		}
	}
	if w.Over() {
		t.Fatal("a walk at the bound is not over")
	}
	before := ValueDepthRefusals()
	if w.Enter() {
		t.Fatal("a level past the bound must be refused")
	}
	if !w.Over() || ValueDepthRefusals() != before+1 {
		t.Fatalf("the refusal: over %v, counted %d", w.Over(), ValueDepthRefusals()-before)
	}
	w.Leave()
	if w.Enter() || ValueDepthRefusals() != before+1 {
		t.Fatal("a walk that is over refuses at once, and its refusal is counted once")
	}
}

// Text prints a value from the depth its walk has reached, so the two are
// held to one bound: from a walk k levels down, a value nested
// MaxValueDepth-k deep prints, and one a level deeper stops the walk —
// counted once — with no text — and from then on the walk renders nothing.
// The walk's own depth is not moved. ValToString and Canon are the same
// steps for ValToString's text and the canon.
func TestValueWalkText(t *testing.T) {
	nest := func(levels int) Value {
		v := NewInteger(1)
		for i := 0; i < levels; i++ {
			v = NewList([]Value{v})
		}
		return v
	}
	const k = 100
	for _, c := range []struct {
		name  string
		step  func(*ValueWalk, Value) string
		alone func(Value) string
	}{
		{"Text", (*ValueWalk).Text, Value.String},
		{"ValToString", (*ValueWalk).ValToString, ValToString},
		{"Canon", (*ValueWalk).Canon, CanonValue},
	} {
		var w ValueWalk
		for i := 0; i < k; i++ {
			w.Enter()
		}
		at := nest(MaxValueDepth - k)
		if got := c.step(&w, at); got != c.alone(at) || w.Over() {
			t.Fatalf("%s: a value that ends at the bound renders as it does alone: %d bytes, over %v", c.name, len(got), w.Over())
		}
		before := ValueDepthRefusals()
		if got := c.step(&w, nest(MaxValueDepth-k+1)); got != "" || !w.Over() {
			t.Fatalf("%s: a value a level past it: %d bytes, over %v; want no text and the walk over", c.name, len(got), w.Over())
		}
		if n := ValueDepthRefusals() - before; n != 1 {
			t.Fatalf("%s: the refusal is counted once, counted %d", c.name, n)
		}
		if got := c.step(&w, at); got != "" || ValueDepthRefusals()-before != 1 {
			t.Fatalf("%s: a walk that is over renders nothing, and counts nothing again: %d bytes", c.name, len(got))
		}
		for _, v := range []Value{NewString("x"), NewAtom("a")} {
			var fresh ValueWalk
			if got := c.step(&fresh, v); got != c.alone(v) || fresh.Over() {
				t.Fatalf("%s: a scalar's text: %q, over %v; want %q", c.name, got, fresh.Over(), c.alone(v))
			}
		}
	}
}

// ToNative converts a value from the depth its walk has reached, as Text
// prints one: from a walk k levels down, a value nested MaxValueDepth-k deep
// converts as it does alone, and one a level deeper stops the walk —
// counted once — with nothing; from then on the walk converts nothing.
func TestValueWalkToNative(t *testing.T) {
	nest := func(levels int) Value {
		v := NewInteger(1)
		for i := 0; i < levels; i++ {
			v = NewList([]Value{v})
		}
		return v
	}
	const k = 100
	var w ValueWalk
	for i := 0; i < k; i++ {
		w.Enter()
	}
	at := nest(MaxValueDepth - k)
	if got := w.ToNative(at); !reflect.DeepEqual(got, ToNative(at)) || w.Over() {
		t.Fatalf("a value that ends at the bound converts as it does alone; over %v", w.Over())
	}
	before := ValueDepthRefusals()
	if got := w.ToNative(nest(MaxValueDepth - k + 1)); got != nil || !w.Over() {
		t.Fatalf("a value a level past it: %T, over %v; want nil and the walk over", got, w.Over())
	}
	if n := ValueDepthRefusals() - before; n != 1 {
		t.Fatalf("the refusal is counted once, counted %d", n)
	}
	if got := w.ToNative(NewString("x")); got != nil || ValueDepthRefusals()-before != 1 {
		t.Fatalf("a walk that is over converts nothing, and counts nothing again: %v", got)
	}
	var fresh ValueWalk
	if got := fresh.ToNative(NewString("x")); got != "x" || fresh.Over() {
		t.Fatalf("a scalar converts as it does alone: %v, over %v", got, fresh.Over())
	}
}

// --- a predicate's body, read for purity -----------------------------------------

// A predicate's body is read for purity a list at a time. A body whose word
// sits at the bound is read to its end, and the parameter alone is pure. One
// list more is refused and counted, and the body is not pure: the pass keeps
// its optimism for a body it could not read to its end.
func TestPredicateBodyPureDepth(t *testing.T) {
	r := newTestRegistry(t)
	sig := func(levels int) *FnSig {
		return &FnSig{Params: []FnParam{{Name: "n", Type: TInteger}}, Impl: Boru(depthBody(levels, NewWord("n")))}
	}
	if !predicateBodyPure(r, sig(MaxValueDepth)) {
		t.Error("a body read to its end that names only its parameter is pure")
	}
	before := ValueDepthRefusals()
	if predicateBodyPure(r, sig(MaxValueDepth+1)) {
		t.Error("a body nested past the bound is not pure")
	}
	cycRefusalCounted(t, "predicateBodyPure", before)
}

// --- a chain of macros, read for the frame state ---------------------------------

// A macro's payload is read a level below the word that names it. A chain of
// macros, each naming the next, that ends at the bound is read to its end,
// and the last payload holds no word that needs the frame state. One macro
// more is refused and counted, and the body keeps the frame state. Each
// macro has a name of its own, so the guard against a macro that names
// itself does not stop the chain.
func TestBodyNeedsFrameStateMacroChainDepth(t *testing.T) {
	r := newTestRegistry(t)
	chain := func(prefix string, n int) []Value {
		for i := n - 1; i >= 0; i-- {
			payload := NewList([]Value{NewInteger(1)})
			if i < n-1 {
				payload = NewList([]Value{NewWord(prefix + strconv.Itoa(i+1))})
			}
			r.Defs.Push(prefix+strconv.Itoa(i), NewSplice(payload))
		}
		return []Value{NewWord(prefix + "0")}
	}
	if bodyNeedsFrameState(r, chain("fsa", MaxValueDepth)) {
		t.Error("a chain of macros read to its end needs no frame state")
	}
	before := ValueDepthRefusals()
	if !bodyNeedsFrameState(r, chain("fsb", MaxValueDepth+1)) {
		t.Error("a chain of macros past the bound keeps the frame state")
	}
	cycRefusalCounted(t, "bodyNeedsFrameState", before)
}

// --- a type body, read once -------------------------------------------------------

// A union nested in unions is read once at every level. Over a carrier,
// each level used to be read twice — as a type body, then as a const that is
// a type body — so the no for a union nested 64 deep took 2^64 reads; it
// takes 64 now, and the no at the bound takes MaxValueDepth. A union over a
// type at the bound is a const; one union more is refused and counted.
func TestInertConstReadsATypeBodyOnce(t *testing.T) {
	union := func(levels int, leaf Value) Value {
		return depthNest(levels, leaf, func(v Value) Value { return NewDisjunct([]Value{v}) })
	}
	for _, levels := range []int{64, MaxValueDepth} {
		v := union(levels, NewCarrier(TInteger))
		if IsInertConst(&v) {
			t.Errorf("a union over a carrier, %d deep, is not a const", levels)
		}
	}
	v := union(MaxValueDepth, NewTypeLiteral(TString))
	if !IsInertConst(&v) {
		t.Error("a union over a type, read to its end, is a const")
	}
	before := ValueDepthRefusals()
	v = union(MaxValueDepth+1, NewTypeLiteral(TString))
	if IsInertConst(&v) {
		t.Error("a union nested past the bound is not a const")
	}
	cycRefusalCounted(t, "IsInertConst", before)
}

// --- a chain of calls, searched by a loop --------------------------------------

// The search of the call graph is a loop over a worklist: along a chain of
// calls three times the bound long, the end is reached from the start, and a
// name outside the chain, or behind the start, is not.
func TestCallReachesAlongALongChain(t *testing.T) {
	c := &CheckState{FnCallGraph: map[string]map[string]bool{}}
	n := 3 * MaxValueDepth
	name := func(i int) string { return "f" + strconv.Itoa(i) }
	for i := 0; i < n; i++ {
		c.FnCallGraph[name(i)] = map[string]bool{name(i + 1): true}
	}
	if !c.callReaches(name(0), name(n)) {
		t.Error("the end of the chain is reached from its start")
	}
	if c.callReaches(name(0), "g") || c.callReaches(name(n), name(0)) {
		t.Error("a name outside the chain, or behind its start, is not reached")
	}
	// A fn reaches itself only through a recursion edge, never trivially.
	c.FnCallGraph = map[string]map[string]bool{"a": {"b": true}, "b": {"a": true}, "c": {"b": true}}
	if !c.callReaches("a", "a") || c.callReaches("c", "c") {
		t.Error("a reaches itself through b; c is reached by nothing")
	}
}
