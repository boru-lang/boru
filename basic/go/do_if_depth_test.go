package basic

import (
	"runtime/debug"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// `do` over a map evaluates the code lists it holds a member at a time, a
// member a level below its map. A map a program computed can nest past
// core.MaxValueDepth, and `do`'s answer is the walk: a map nested past the
// bound is refused with `evaluation_limit`, counted once (NUR535); one whose
// deepest member sits at the bound is evaluated.
func TestDoEvalMapValueDepth(t *testing.T) {
	r := newTestRegistry(t)
	nest := func(levels int) Value {
		v := NewInteger(1)
		for i := 0; i < levels; i++ {
			v = mapOf("k", v)
		}
		return v
	}
	at := nest(core.MaxValueDepth)
	if out, err := DoEvalMapValue(r, at); err != nil || !core.DeepEqual(out, at) {
		t.Errorf("do over a map at the bound: %v; want the map", err)
	}
	before := core.ValueDepthRefusals()
	if _, err := DoEvalMapValue(r, nest(core.MaxValueDepth+1)); !core.IsValueTooDeep(err) {
		t.Errorf("do over a map one past the bound: %v; want the refusal", err)
	}
	if n := core.ValueDepthRefusals() - before; n != 1 {
		t.Errorf("the refusal is counted once, counted %d", n)
	}
}

// A clause list is read by a loop. `if (range 0 12000000)` held a Go frame
// for each of its six million clauses and ran the Go stack out, which ends
// the process (NUR535). Here the Go stack is held to 4 MB and the list is
// long enough that a frame per clause would need far more; the loop needs
// one frame.
func TestIfClauseListIsALoop(t *testing.T) {
	const clauses = 200000
	elems := make([]Value, 0, 2*clauses+1)
	for i := 0; i < clauses; i++ {
		elems = append(elems, NewBoolean(false), NewInteger(int64(i)))
	}
	elems = append(elems, NewString("else"))

	old := debug.SetMaxStack(4 << 20)
	none := ifClause(elems, SrcPos{})
	elems[2*(clauses-1)] = NewBoolean(true)
	last := ifClause(elems, SrcPos{})
	debug.SetMaxStack(old)

	if s, _ := AsString(none[0]); len(none) != 1 || s != "else" {
		t.Errorf("no clause holds: %v; want the else", none)
	}
	if n, _ := AsInteger(last[0]); len(last) != 1 || n != clauses-1 {
		t.Errorf("the last clause holds: %v; want its body", last)
	}
}

// A clause whose condition is code is decided when it runs: its tokens are
// a mark, the condition and a move whose else is the next clause's tokens,
// and the last clause's else is the list's else.
func TestIfClauseCodeConditionsChain(t *testing.T) {
	cond := NewList([]Value{NewBoolean(true)})
	toks := ifClause([]Value{cond, NewInteger(1), cond, NewInteger(2), NewString("else")}, SrcPos{})
	elseOf := func(toks []Value) []Value {
		t.Helper()
		if len(toks) != 3 || !core.IsMark(&toks[0]) {
			t.Fatalf("a clause's tokens: %v; want mark, condition, move", toks)
		}
		mv, err := AsMove(&toks[2])
		if err != nil || mv.IfCont == nil || len(mv.IfCont.Then) != 1 {
			t.Fatalf("a clause's move: %v", err)
		}
		return mv.IfCont.Else
	}
	tail := elseOf(elseOf(toks))
	if s, _ := AsString(tail[0]); len(tail) != 1 || s != "else" {
		t.Errorf("the last clause's else: %v; want the list's else", tail)
	}
}
