package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Core-suite pins for the DRIVEN loop protocol (loop.go): a native looping
// construct's iterations run on the tape as sealed regions, break/continue
// pass through the loop, a body error carries the driver's attribution,
// the driver's own errors end the loop at its word, and every exit — the
// move, a signal, a fault — leaves the context stack as it found it.

// tlDriver is a LoopDriver over a list of elements: one element per
// iteration, the body's top kept, the kept values listed at the end. The
// *At fields make a given iteration's Next or Collect fail, finishErr makes
// Finish fail.
type tlDriver struct {
	reg          *Registry
	body         Value
	elems        []Value
	kept         []Value
	in           [1]Value
	nextErrAt    int
	collectErrAt int
	finishErr    error
}

func (d *tlDriver) Next(it int) ([]Value, Value, bool, error) {
	if it == d.nextErrAt {
		return nil, Value{}, false, d.reg.BoruError("tl_error", "next failed", "tl")
	}
	if it >= len(d.elems) {
		return nil, Value{}, false, nil
	}
	d.in[0] = d.elems[it]
	return d.in[:], d.body, true, nil
}

func (d *tlDriver) Collect(it int, res []Value) error {
	if it == d.collectErrAt {
		return d.reg.BoruError("tl_error", "collect failed", "tl")
	}
	if len(res) == 0 {
		return d.reg.BoruError("tl_error", fmt.Sprintf("tl: element %d: no result", it), "tl")
	}
	d.kept = append(d.kept, res[len(res)-1])
	return nil
}

func (d *tlDriver) Finish() ([]Value, error) {
	if d.finishErr != nil {
		return nil, d.finishErr
	}
	return []Value{NewList(d.kept)}, nil
}

func (d *tlDriver) Describe() string { return fmt.Sprintf("tl %d/%d", len(d.kept)+1, len(d.elems)) }

func (d *tlDriver) WrapError(it int, err error) error {
	return Attribute(err, fmt.Sprintf("tl: element %d", it))
}

// loopReg is nurReg plus the driven-loop words: tl (the plain loop) and
// its failing variants, each `name [body] [data]`.
func loopReg(t *testing.T) *Registry {
	t.Helper()
	r := nurReg(t)
	word := func(name string, tweak func(*tlDriver)) {
		r.RegisterNativeFunc(NativeFunc{Name: name, Signatures: []Signature{{
			Args: []*Type{TList, TList}, NoEvalArgs: map[int]bool{0: true},
			Impl: Go(func(args []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
				lst, _ := AsList(args[1])
				d := &tlDriver{reg: reg, body: args[0], elems: lst.Slice(), nextErrAt: -1, collectErrAt: -1}
				if tweak != nil {
					tweak(d)
				}
				return StartLoop(reg, "tl", d)
			}),
			Returns: []*Type{TList}, BarrierPos: -1,
		}}})
	}
	word("tl", nil)
	r.RegisterNativeFunc(NativeFunc{Name: "tdrop", Signatures: []Signature{{
		Args:    []*Type{TAny},
		Impl:    Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) { return nil, nil }),
		Returns: []*Type{}, BarrierPos: 0,
	}}})
	word("tlnext0", func(d *tlDriver) { d.nextErrAt = 0 })
	word("tlnext1", func(d *tlDriver) { d.nextErrAt = 1 })
	word("tlcol1", func(d *tlDriver) { d.collectErrAt = 1 })
	word("tlfin", func(d *tlDriver) { d.finishErr = r.BoruError("tl_error", "finish failed", "tl") })
	if err := r.Err(); err != nil {
		t.Fatalf("registration: %v", err)
	}
	return r
}

func ints(ns ...int64) Value {
	vs := make([]Value, len(ns))
	for i, n := range ns {
		vs[i] = NewInteger(n)
	}
	return NewList(vs)
}

func words(ws ...string) Value {
	vs := make([]Value, len(ws))
	for i, w := range ws {
		vs[i] = NewWord(w)
	}
	return NewList(vs)
}

// tlCall is `name [body] data` at row 4.
func tlCall(name string, body, data Value) []Value {
	w := WithPosAt(NewWord(name), SrcPos{Row: 4, Col: 2})
	return []Value{w, body, data}
}

func TestDrivenLoopRunsOnTheTape(t *testing.T) {
	r := loopReg(t)
	e := NewTop(r)
	var notes []string
	e.SetTrace(func(_, _ int, _ []Value, note string) {
		if note != "" {
			notes = append(notes, note)
		}
	})
	depth := r.Contexts.Depth()
	out, err := e.Run(tlCall("tl", words("cdub"), ints(1, 2, 3)))
	if err != nil || renderAll(out) != "[2 4 6]" {
		t.Fatalf("Run = %s / %v, want [2 4 6]", renderAll(out), err)
	}
	if r.Contexts.Depth() != depth {
		t.Fatalf("context depth %d after the loop, want %d", r.Contexts.Depth(), depth)
	}
	joined := strings.Join(notes, "\n")
	for _, want := range []string{"loop tl 1/3", "loop next ", "tl 2/3", "tl 3/3", "loop done tl"} {
		if !strings.Contains(joined, want) {
			t.Errorf("trace notes lack %q:\n%s", want, joined)
		}
	}
	// The body's stack is SEALED to its inputs: a value beneath the loop
	// is not the body's to take.
	_, err = NewTop(r).Run(append([]Value{NewInteger(10)}, tlCall("tl", words("cadd"), ints(1))...))
	if err == nil || !strings.Contains(err.Error(), "tl: element 0:") {
		t.Fatalf("sealed region: err = %v, want the body's dispatch failure attributed to element 0", err)
	}
	// A Function-valued element is inert on placement: the body sees the
	// value, which is not applied.
	fnv := NewFunction(FnDefInfo{Name: "fv"})
	out, err = NewTop(r).Run(tlCall("tl", NewList([]Value{}), NewList([]Value{fnv})))
	if err != nil || len(out) != 1 {
		t.Fatalf("inert input: %s / %v", renderAll(out), err)
	}
	if lst, _ := AsList(out[0]); lst.Len() != 1 || !lst.Get(0).Parent().Equal(TFunction) {
		t.Fatalf("inert input: the element was not kept as the fn value: %s", renderAll(out))
	}
}

func TestDrivenLoopEmptyAndNestedAndContext(t *testing.T) {
	r := loopReg(t)
	// No iteration: the driver's results are the handler's results.
	out, err := NewTop(r).Run(tlCall("tl", words("cdub"), ints()))
	if err != nil || renderAll(out) != "[]" {
		t.Fatalf("empty: %s / %v", renderAll(out), err)
	}
	// Nested loops: the inner loop's region is the outer body.
	inner := append([]Value{}, tlCall("tl", words("cdub"), ints(1, 2))...)
	out, err = NewTop(r).Run(tlCall("tl", NewList(inner), ints(0)))
	if err != nil || renderAll(out) != "[[2 4]]" {
		t.Fatalf("nested: %s / %v, want the inner loop's list as the one kept value", renderAll(out), err)
	}
	// Each iteration runs under its own context layer: a write inside the
	// body is the iteration's, and the layer is popped at the move.
	depth := r.Contexts.Depth()
	e := NewTop(r)
	var depthInBody int
	r.RegisterNativeFunc(NativeFunc{Name: "cdepth", Signatures: []Signature{{
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			depthInBody = reg.Contexts.Depth()
			return []Value{NewInteger(1)}, nil
		}),
		Returns: []*Type{TInteger}, BarrierPos: -1,
	}}})
	if _, err := e.Run(tlCall("tl", words("cdepth"), ints(1))); err != nil {
		t.Fatal(err)
	}
	// Run pushes one layer for the run, the iteration one more.
	if depthInBody != depth+2 || r.Contexts.Depth() != depth {
		t.Fatalf("context depth in body %d (want %d), after %d (want %d)", depthInBody, depth+2, r.Contexts.Depth(), depth)
	}
}

func TestDrivenLoopDriverErrorsEndTheLoopAtItsWord(t *testing.T) {
	r := loopReg(t)
	for _, c := range []struct{ word, detail string }{
		{"tlnext0", "next failed"},
		{"tlnext1", "next failed"},
		{"tlcol1", "collect failed"},
		{"tlfin", "finish failed"},
	} {
		depth := r.Contexts.Depth()
		_, err := NewTop(r).Run(tlCall(c.word, words("cdub"), ints(1, 2, 3)))
		var be *BoruError
		if !errors.As(err, &be) || be.Code != "tl_error" || be.Detail != c.detail {
			t.Fatalf("%s: err = %v, want tl_error %q", c.word, err, c.detail)
		}
		if strings.Contains(err.Error(), "tl: element") {
			t.Fatalf("%s: the driver's own error must not be attributed to a body: %v", c.word, err)
		}
		if be.Row != 4 {
			t.Fatalf("%s: positioned at row %d, want the word's row 4", c.word, be.Row)
		}
		if r.Contexts.Depth() != depth {
			t.Fatalf("%s: context depth %d after the error, want %d", c.word, r.Contexts.Depth(), depth)
		}
	}
	// A body that nets nothing is the construct's own error, at the word.
	_, err := NewTop(r).Run(tlCall("tl", words("tdrop"), ints(1)))
	var be *BoruError
	if !errors.As(err, &be) || be.Code != "tl_error" || be.Row != 4 {
		t.Fatalf("no result: err = %v", err)
	}
}

func TestDrivenLoopBodyFaultIsAttributedAndUnwound(t *testing.T) {
	r := loopReg(t)
	depth := r.Contexts.Depth()
	_, err := NewTop(r).Run(tlCall("tl", words("nosuch_word"), ints(1, 2)))
	if err == nil || !strings.HasPrefix(err.Error(), "tl: element 0: ") {
		t.Fatalf("err = %v, want `tl: element 0: …`", err)
	}
	var be *BoruError
	if !errors.As(err, &be) {
		t.Fatalf("the wrapped error must keep the BoruError: %v", err)
	}
	if r.Contexts.Depth() != depth {
		t.Fatalf("context depth %d after the fault, want %d", r.Contexts.Depth(), depth)
	}
	// Nested: innermost first, as each handler wrapped its sub-engine's error.
	inner := tlCall("tl", words("nosuch_word"), ints(5))
	_, err = NewTop(r).Run(tlCall("tl", NewList(inner), ints(1)))
	if err == nil || !strings.HasPrefix(err.Error(), "tl: element 0: tl: element 0: ") {
		t.Fatalf("nested err = %v", err)
	}
	if r.Contexts.Depth() != depth {
		t.Fatalf("nested: context depth %d, want %d", r.Contexts.Depth(), depth)
	}
}

// A fault raised under driven loops nested past the attribution's limit
// names the outermost of them and elides the rest: each loop the fault
// leaves is a level of one attribution (Attribute), not an error wrapping
// the text of every loop inside it.
func TestDrivenLoopFaultDeepKeepsTheOutermostLoops(t *testing.T) {
	r := loopReg(t)
	depth := r.Contexts.Depth()
	const loops = 3 * maxFaultPath
	toks := tlCall("tl", words("nosuch_word"), ints(1))
	for i := 1; i < loops; i++ {
		toks = tlCall("tl", NewList(toks), ints(1))
	}
	_, err := NewTop(r).Run(toks)
	if err == nil {
		t.Fatalf("no fault from %d nested loops", loops)
	}
	msg := err.Error()
	want := strings.Repeat("tl: element 0: ", maxFaultPath-1) + faultPathElided + ": "
	if !strings.HasPrefix(msg, want) || strings.Count(msg, "tl: element") != maxFaultPath-1 {
		t.Fatalf("%d nested loops: %q, want the outermost %d and an elision", loops, msg, maxFaultPath-1)
	}
	var be *BoruError
	if !errors.As(err, &be) || be.Code != "undefined_word" {
		t.Fatalf("the attributed fault lost its BoruError: %v", err)
	}
	if r.Contexts.Depth() != depth {
		t.Fatalf("context depth %d after the fault, want %d", r.Contexts.Depth(), depth)
	}
}

// forAround wraps body tokens in a two-iteration `for` loop over i (the
// basic RunForLoop shape), the index installed for the first iteration.
func forAround(r *Registry, body ...Value) []Value {
	InstallDef(r, "i", NewInteger(0))
	cont := &Loop{Registry: r, Word: "for", Iter: 1, Count: 2, IterName: "i", Current: 0, End: 2, Step: 1,
		Body: append([]Value(nil), body...), IterDepth: r.Defs.Depth("i")}
	toks := []Value{NewMark("forL", body...)}
	toks = append(toks, body...)
	return append(toks, NewMoveCont("forL", "for loop", cont))
}

func TestDrivenLoopIsTransparentToBreakAndContinue(t *testing.T) {
	r := loopReg(t)
	depth := r.Contexts.Depth()
	// break inside the body breaks the ENCLOSING for, not the driven loop.
	out, err := NewTop(r).Run(forAround(r, tlCall("tl", words("nbrk"), ints(1, 2))...))
	if err != nil || renderAll(out) != "" {
		t.Fatalf("break: %s / %v, want nothing", renderAll(out), err)
	}
	if r.Contexts.Depth() != depth {
		t.Fatalf("break: context depth %d, want %d", r.Contexts.Depth(), depth)
	}
	// continue abandons the for's iteration, the driven loop with it.
	body := append(tlCall("tl", words("ncont"), ints(1, 2)), NewInteger(7))
	out, err = NewTop(r).Run(forAround(r, body...))
	if err != nil || renderAll(out) != "" {
		t.Fatalf("continue: %s / %v, want nothing", renderAll(out), err)
	}
	if r.Contexts.Depth() != depth {
		t.Fatalf("continue: context depth %d, want %d", r.Contexts.Depth(), depth)
	}
	// With no loop around it, the signal reaches the top as it did when
	// the handler returned nothing.
	wantFlowError(t, r, tlCall("tl", words("nbrk"), ints(1, 2)), "break")
	if r.Contexts.Depth() != depth {
		t.Fatalf("top: context depth %d, want %d", r.Contexts.Depth(), depth)
	}
	// A signal a residual literal lets out at the move (NUR358) passes
	// through the loop the same way.
	wantFlowError(t, r, tlCall("tl", NewList([]Value{NewEvalList([]Value{NewWord("nbrk")})}), ints(1)), "break")
	if r.Contexts.Depth() != depth {
		t.Fatalf("residual escape: context depth %d, want %d", r.Contexts.Depth(), depth)
	}
	// A loop inside a forward-collected paren group: the group is abandoned
	// whole, the loop with it (the collecting word then fails over nothing,
	// as it does for any signal escaping its group).
	group := []Value{NewWord("cneg"), NewOpenParen()}
	group = append(group, tlCall("tl", words("nbrk"), ints(1))...)
	group = append(group, NewCloseParen())
	if _, err := NewTop(r).Run(group); err == nil {
		t.Fatal("group: expected the collecting word's failure")
	}
	r.TakeFlow()
	if r.Contexts.Depth() != depth {
		t.Fatalf("group: context depth %d, want %d", r.Contexts.Depth(), depth)
	}
	// The tape-level abandonment clamps its bounds and skips a move that
	// is not a live driven loop's: a plain move, a loop whose mark was
	// never stepped.
	e := NewTop(r)
	stale := &Loop{Driver: &tlDriver{}}
	e.Tape = NewTape([]Value{NewMove("p", "plain"), NewMoveCont("never", "tl loop", stale)}, StackHeadroom)
	e.marks = map[string]bool{"x": true}
	e.abandonDrivenLoops(-5, 99)
	if len(e.marks) != 1 {
		t.Fatalf("abandon over no live loop touched the marks: %v", e.marks)
	}
}

func TestLoopAnnotations(t *testing.T) {
	var nilLoop *Loop
	if nilLoop.Describe() != "" {
		t.Fatal("nil loop describes as nothing")
	}
	counted := &Loop{Word: "for", Iter: 2, Count: 5, IterName: "i", Current: 1}
	if got := counted.Describe(); got != "for i=1 2/5" {
		t.Fatalf("counted: %q", got)
	}
	unknown := &Loop{IterName: "i", Current: 3, Count: -1}
	if got := unknown.Describe(); got != "for i=3" {
		t.Fatalf("unknown count: %q", got)
	}
	while := &Loop{WhileCond: []Value{}, Iter: 1}
	if got := while.Describe(); got != "while #1 cond" {
		t.Fatalf("while cond: %q", got)
	}
	while.WhileInBody = true
	if got := while.Describe(); got != "while #1 body" {
		t.Fatalf("while body: %q", got)
	}
	driven := &Loop{Driver: &tlDriver{elems: make([]Value, 3)}}
	if got := driven.Describe(); got != "tl 1/3" || driven.word() != "loop" {
		t.Fatalf("driven: %q / %q", got, driven.word())
	}
	// The renders carry the annotation.
	mark := NewLoopMark("m7", driven)
	if got := mark.String(); got != "mark(m7,tl 1/3)" {
		t.Fatalf("mark render: %q", got)
	}
	move := NewMoveCont("m7", "tl loop", driven)
	if got := move.String(); got != "move(m7,tl loop,tl 1/3)" {
		t.Fatalf("move render: %q", got)
	}
	if got := NewMove("m8", "plain").String(); got != "move(m8,plain)" {
		t.Fatalf("plain move render: %q", got)
	}
	// The body enters the region as the list's own elements, or as its
	// one token when it is not a list (a Function value).
	lp := &Loop{}
	if toks := lp.bodyTokens(words("cdub", "cadd")); len(toks) != 2 {
		t.Fatalf("list body tokens: %v", toks)
	}
	if toks := lp.bodyTokens(NewInteger(5)); len(toks) != 1 || toks[0].String() != "5" {
		t.Fatalf("one-token body: %v", toks)
	}
	// The region predicates.
	if openArgSpan(NewLoopOpen(driven, 2)) != 2 || openArgSpan(NewFrameOpenSpan(fnValueFrameMeta, 3)) != 3 || openArgSpan(NewOpenParen()) != 0 {
		t.Fatal("openArgSpan")
	}
	if IsLoopRegion(nil) || IsLoopRegion([]Value{NewInteger(1)}) || IsLoopRegion([]Value{NewMark("p")}) || !IsLoopRegion([]Value{mark}) {
		t.Fatal("IsLoopRegion")
	}
	// The sealing paren's payload is never type content.
	if (LoopOpenInfo{}).IsTypeContent(nil) {
		t.Fatal("LoopOpenInfo is not type content")
	}
}

// TestDrivenLoopIterationBudget: every iteration runs on a step budget of its
// own and its steps are never charged to the run holding the loop — the
// sub-engine protocol's metering (the VM's enterBodyUnit resets per body the
// same way). A runaway INSIDE one iteration still trips the limit, attributed
// to the element.
func TestDrivenLoopIterationBudget(t *testing.T) {
	r := loopReg(t)
	body := words("cdub", "cdub", "cdub")
	data := ints(1, 2, 3, 4, 5, 6, 7, 8)
	// Eight iterations of ~8 steps each: far past a 24-step budget in total,
	// well within it each; the run's own tail still fits after the loop.
	prog := append(tlCall("tl", body, data), NewInteger(1), NewWord("cdub"), NewWord("cdub"), NewWord("cdub"))
	e := NewTop(r)
	defer e.StepBudget(24)()
	out, err := e.Run(prog)
	if err != nil || renderAll(out) != "[8 16 24 32 40 48 56 64] | 8" {
		t.Fatalf("budgeted loop = %s / %v", renderAll(out), err)
	}
	// A body that outruns the budget on its own is the element's fault.
	long := make([]string, 40)
	for i := range long {
		long[i] = "cdub"
	}
	e2 := NewTop(r)
	defer e2.StepBudget(24)()
	_, err = e2.Run(tlCall("tl", words(long...), ints(1)))
	if err == nil || !strings.HasPrefix(err.Error(), "tl: element 0: ") || !strings.Contains(err.Error(), "evaluation_limit") {
		t.Fatalf("runaway body: %v", err)
	}
	// Inside a forward-collected paren group — a budget scope of its own —
	// the iterations are metered the same way.
	group := []Value{NewWord("tl"), words("cdub"), NewOpenParen()}
	group = append(group, tlCall("tl", body, data)...)
	group = append(group, NewCloseParen())
	e4 := NewTop(r)
	defer e4.StepBudget(24)()
	out, err = e4.Run(group)
	if err != nil || renderAll(out) != "[16 32 48 64 80 96 112 128]" {
		t.Fatalf("budgeted loop in a group = %s / %v", renderAll(out), err)
	}
	// The run's OWN runaway after a loop still trips: the loop's steps are
	// uncharged, the tail's are not.
	tail := make([]Value, 0, 40)
	for i := 0; i < 30; i++ {
		tail = append(tail, NewWord("cdub"))
	}
	e3 := NewTop(r)
	defer e3.StepBudget(24)()
	_, err = e3.Run(append(append(tlCall("tl", body, ints(1)), NewInteger(1)), tail...))
	if err == nil || !strings.Contains(err.Error(), "evaluation_limit") || strings.Contains(err.Error(), "tl: element") {
		t.Fatalf("runaway tail: %v", err)
	}
}

// TestCallLoopPool: a call region's Loop — its driver, its tokens, its mark
// id — goes back to the registry's pool once the region has collapsed and
// is reused by the next call; an abandoned region's never returns; the pool
// is bounded.
func TestCallLoopPool(t *testing.T) {
	r := loopReg(t)
	r.RegisterNativeFunc(NativeFunc{Name: "tcall", Signatures: []Signature{{
		Args: []*Type{TList, TAny}, NoEvalArgs: map[int]bool{0: true},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return CallRegion(reg, "tcall", "tcall body", []Value{args[1]}, args[0])
		}),
		Returns: []*Type{TAny}, BarrierPos: -1,
	}}})
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	out, err := NewTop(r).Run(tlCall("tcall", words("cdub"), NewInteger(5)))
	if err != nil || renderAll(out) != "10" || len(r.callLoops) != 1 {
		t.Fatalf("after one call: %s / %v, pool %d (want 1)", renderAll(out), err, len(r.callLoops))
	}
	first := r.callLoops[0]
	id, _ := AsMark(&first.mark)
	// The next call reuses the Loop and its mark id; two live at once (a
	// call inside a call's body) take two.
	prog := tlCall("tcall", NewList(tlCall("tcall", words("cdub"), NewInteger(5))), NewInteger(0))
	out, err = NewTop(r).Run(prog)
	if err != nil || renderAll(out) != "0 | 10" || len(r.callLoops) != 2 || r.callLoops[1] != first {
		t.Fatalf("nested calls: %s / %v, pool %d (want 2, the first Loop back on top)", renderAll(out), err, len(r.callLoops))
	}
	if again, _ := AsMark(&first.mark); again.ID != id.ID {
		t.Fatalf("the reused Loop's mark id changed: %s -> %s", id.ID, again.ID)
	}
	// A region a fault abandons keeps its Loop out of the pool.
	if _, err := NewTop(r).Run(tlCall("tcall", words("nosuch"), NewInteger(1))); err == nil || len(r.callLoops) != 1 {
		t.Fatalf("abandoned region: err %v, pool %d (want 1)", err, len(r.callLoops))
	}
	// The pool is bounded.
	for i := 0; i < maxCallLoops+5; i++ {
		r.putCallLoop(&Loop{Registry: r, Driver: &callDriver{}})
	}
	if len(r.callLoops) != maxCallLoops {
		t.Fatalf("pool size %d, want the bound %d", len(r.callLoops), maxCallLoops)
	}
}

// tlRecorder is a StackForm-style Recorder (Engine.SetRecorder): it keeps
// every call and literal push the engine reports.
type tlRecorder struct {
	calls []string
	lits  int
}

func (r *tlRecorder) OnPushLit(Value) { r.lits++ }
func (r *tlRecorder) OnCall(name string, arity, returns int) {
	r.calls = append(r.calls, fmt.Sprintf("%s/%d:%d", name, arity, returns))
}

// TestLoopRegionRecordsOnce: a StackForm recorder sees a driven loop's or a
// call region's dispatch once, at the loop's end, with the results that
// stand in its place — never the body's own dispatches, which a sub-engine
// ran unrecorded before — and a loop a signal abandons records with no
// result, as the handler returned none on an escape.
func TestLoopRegionRecordsOnce(t *testing.T) {
	r := loopReg(t)
	r.RegisterNativeFunc(NativeFunc{Name: "tcall", Signatures: []Signature{{
		Args: []*Type{TList, TAny}, NoEvalArgs: map[int]bool{0: true},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return CallRegion(reg, "tcall", "tcall body", []Value{args[1]}, args[0])
		}),
		Returns: []*Type{TAny}, BarrierPos: -1,
	}}})
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	run := func(prog []Value) (*tlRecorder, []Value, error) {
		rec := &tlRecorder{}
		e := NewTop(r)
		e.SetRecorder(rec)
		out, err := e.Run(prog)
		return rec, out, err
	}
	// A driven loop: one call, its one result, no body dispatch.
	rec, out, err := run(tlCall("tl", words("cdub"), ints(1, 2, 3)))
	if err != nil || renderAll(out) != "[2 4 6]" || strings.Join(rec.calls, " ") != "tl/2:1" {
		t.Fatalf("driven loop: %s / %v, calls %v (want tl/2:1 alone)", renderAll(out), err, rec.calls)
	}
	// A call region: likewise, with the block's residual count.
	rec, out, err = run(tlCall("tcall", words("cdub", "cdub"), NewInteger(5)))
	if err != nil || renderAll(out) != "20" || strings.Join(rec.calls, " ") != "tcall/2:1" {
		t.Fatalf("call region: %s / %v, calls %v (want tcall/2:1 alone)", renderAll(out), err, rec.calls)
	}
	// A break escaping the region records the call with no result.
	cont := &Loop{Registry: r, IterName: "tri", Current: 0, End: 3, Step: 1, Results: []Value{NewInteger(42)}}
	InstallDef(r, "tri", NewInteger(0))
	prog := []Value{NewMark("trL")}
	prog = append(prog, tlCall("tl", words("nbrk"), ints(1))...)
	prog = append(prog, NewMoveCont("trL", "for loop", cont))
	rec, out, err = run(prog)
	if err != nil || renderAll(out) != "42" || strings.Join(rec.calls, " ") != "tl/2:0" {
		t.Fatalf("escaped loop: %s / %v, calls %v (want tl/2:0)", renderAll(out), err, rec.calls)
	}
	// A driver's own error ends the loop with the recorder back in place.
	e := NewTop(r)
	rec = &tlRecorder{}
	e.SetRecorder(rec)
	if _, err := e.Run(tlCall("tlnext1", words("cdub"), ints(1, 2))); err == nil || e.recorder != rec || strings.Join(rec.calls, " ") != "tlnext1/2:0" {
		t.Fatalf("failed loop: err %v, recorder restored %v, calls %v", err, e.recorder == rec, rec.calls)
	}
}

// TestLoopRegionSealsTheStackView: inside a driven loop's body, a container
// literal's elements or a call region's block, the registry's data-stack
// view (CurrentStack — Debug.stack) holds the region's own values only, as
// the sub-engine's tape held them: the values beneath the call are sealed
// off by the region's paren.
func TestLoopRegionSealsTheStackView(t *testing.T) {
	r := loopReg(t)
	r.RegisterNativeFunc(NativeFunc{Name: "tstack", Signatures: []Signature{{
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			vals, _ := reg.CurrentStack()
			return []Value{NewList(append([]Value(nil), vals...))}, nil
		}),
		Returns: []*Type{TList}, BarrierPos: -1,
	}}})
	r.RegisterNativeFunc(NativeFunc{Name: "tcall", Signatures: []Signature{{
		Args: []*Type{TList, TAny}, NoEvalArgs: map[int]bool{0: true},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return CallRegion(reg, "tcall", "tcall body", []Value{args[1]}, args[0])
		}),
		Returns: []*Type{TAny}, BarrierPos: -1,
	}}})
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	beneath := []Value{NewInteger(10), NewInteger(20)}
	for name, prog := range map[string][]Value{
		"driven loop": append(append([]Value(nil), beneath...), tlCall("tl", words("tstack"), ints(1))...),
		"call region": append(append([]Value(nil), beneath...), tlCall("tcall", words("tstack"), NewInteger(1))...),
		"literal":     append(append([]Value(nil), beneath...), NewEvalList([]Value{NewInteger(1), NewWord("tstack")}), NewWord("nidl")),
	} {
		out, err := NewTop(r).Run(prog)
		// The view is the region's own values: the loop's element, the
		// block's input (kept beside the block's result), the literal's
		// elements — never the 10 and 20 beneath the call.
		want := "10 | 20 | [[1]]"
		switch name {
		case "call region":
			want = "10 | 20 | 1 | [1]"
		case "literal":
			want = "10 | 20 | [1 [1]]"
		}
		if err != nil || renderAll(out) != want {
			t.Errorf("%s: %s / %v, want %s (the values beneath the call sealed off)", name, renderAll(out), err, want)
		}
	}
	// Outside any region the view is the whole resolved stack.
	out, err := NewTop(r).Run([]Value{NewInteger(10), NewInteger(20), NewWord("tstack")})
	if err != nil || renderAll(out) != "10 | 20 | [10 20]" {
		t.Fatalf("top-level view: %s / %v", renderAll(out), err)
	}
}

// countedDepth is how many counted loops TestGroupBeforeCountedMoveIsLinear
// nests one inside the last.
const countedDepth = 190000

// TestGroupBeforeCountedMoveIsLinear pins the cost of a close paren right
// before a counted loop's move. Only a driven loop seals its region, so that
// close ends a group of the loop's body; regionOpenFor took it for a
// region's close and looked for the region's open, which is never there,
// from the close to the start of the tape. `cdive n` is a group holding `for
// 1 [cdive (n-1)]` — the shape of a function that recurses through `for`
// from a group at the end of its body, the group standing for the call's
// frame — so the loops nest n deep, and at every level a group closes right
// before a loop's move twice: the argument group on the way down, the
// level's own group on the way back. That was 2n scans of up to 3n cells.
func TestGroupBeforeCountedMoveIsLinear(t *testing.T) {
	r := loopReg(t)
	r.RegisterNativeFunc(NativeFunc{Name: "cdive", Signatures: []Signature{{
		Args: []*Type{TInteger},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			n, _ := AsInteger(args[0])
			if n == 0 {
				return []Value{NewInteger(0)}, nil
			}
			body := NewList([]Value{NewWord("cdive"), NewOpenParen(), NewInteger(n - 1), NewCloseParen()})
			loop, err := coreSpecFor(reg, "for", 0, 1, 1, body)
			if err != nil {
				return nil, err
			}
			return append(append([]Value{NewOpenParen()}, loop...), NewCloseParen()), nil
		}),
		Returns: []*Type{TAny}, BarrierPos: 1,
	}}})
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	// Four cells a level stay on the tape: the group's parens, the loop's
	// mark and its move.
	r.TapeConfig = TapeConfig{MaxGrows: 8}

	type result struct {
		out []Value
		err error
	}
	done := make(chan result, 1)
	start := time.Now()
	go func() {
		out, err := NewTop(r).Run([]Value{NewWord("cdive"), NewOpenParen(), NewInteger(countedDepth), NewCloseParen()})
		done <- result{out, err}
	}()
	select {
	case res := <-done:
		t.Logf("ran %d nested counted loops in %s", countedDepth, time.Since(start))
		if res.err != nil || renderAll(res.out) != "0" {
			t.Fatalf("%d nested counted loops: %s / %v, want 0", countedDepth, renderAll(res.out), res.err)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("%d nested counted loops took more than 20s", countedDepth)
	}
	if d := r.Defs.Depth("i"); d != 0 {
		t.Errorf("%d of the loops' indexes outlived them", d)
	}
}

// runWithin runs prog on a top engine over r, failing the test when the run
// takes more than limit; what names the run in the log and the failure.
func runWithin(t *testing.T, r *Registry, prog []Value, limit time.Duration, what string) ([]Value, error) {
	t.Helper()
	type result struct {
		out []Value
		err error
	}
	done := make(chan result, 1)
	start := time.Now()
	go func() {
		out, err := NewTop(r).Run(prog)
		done <- result{out, err}
	}()
	select {
	case res := <-done:
		t.Logf("%s in %s", what, time.Since(start))
		return res.out, res.err
	case <-time.After(limit):
		t.Fatalf("%s took more than %s", what, limit)
		return nil, nil
	}
}

// flowDepth is how many argument groups TestFlowOutOfDeepArgumentGroupsIsLinear
// nests one inside the last: 40,000, or nine tenths of what the nesting
// count lets a program hold open (DefaultEvalStackLimit over
// groupStackCost) where that is fewer — it is 131,072 where an int is 64
// bits and 32,768 where it is 32.
var flowDepth = min(40000, DefaultEvalStackLimit/groupStackCost*9/10)

// flowPad is how many values each level of the dive writes after its
// argument group; the signal leaves them unstepped.
const flowPad = 8

// diveReg is loopReg plus `gwait`, which waits for one argument and answers
// it, and `gdive n`, which is `gwait (gdive (n-1))` and flowPad values, or the
// word signal when n is 0. The group gwait waits for holds the next level's
// call, so the levels nest one argument group inside the last, as a function
// that calls itself from an argument does (`n add (f (n sub 1))`).
func diveReg(t *testing.T, signal string) *Registry {
	t.Helper()
	r := loopReg(t)
	r.RegisterNativeFunc(NativeFunc{Name: "gwait", Signatures: []Signature{{
		Args: []*Type{TAny},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{args[0]}, nil
		}),
		Returns: []*Type{TAny}, BarrierPos: 1,
	}}})
	r.RegisterNativeFunc(NativeFunc{Name: "gdive", Signatures: []Signature{{
		Args: []*Type{TInteger},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			n, _ := AsInteger(args[0])
			if n == 0 {
				return []Value{NewWord(signal)}, nil
			}
			out := []Value{NewWord("gwait"), NewOpenParen(), NewWord("gdive"), NewOpenParen(), NewInteger(n - 1), NewCloseParen(), NewCloseParen()}
			for range flowPad {
				out = append(out, NewInteger(0))
			}
			return out, nil
		}),
		Returns: []*Type{TAny}, BarrierPos: 1,
	}}})
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	// Eleven cells a level stay on the tape: the level's call, its group's
	// parens and its values.
	r.TapeConfig = TapeConfig{MaxGrows: 8}
	return r
}

// TestFlowOutOfDeepArgumentGroupsIsLinear pins the cost of a break or a
// continue raised under argument groups nested deep. The signal abandons
// the groups one at a time on the way out, each as the run evaluating it
// sees the signal, and each abandon unwound the frames and abandoned the
// driven loops from its group to the END of the tape, where every level
// outside it still stood: n levels cost n²/2 levels' cells, twice over. A
// function that called itself from an argument and broke out of a loop at
// the bottom ran 30,000 levels in 87 seconds. An abandon discards the group,
// and only the group is its to unwind: a frame or a driven loop outside it
// is unwound by the resolver over the region of the loop that takes the
// signal, or by the run's exit when no loop does.
func TestFlowOutOfDeepArgumentGroupsIsLinear(t *testing.T) {
	dive := []Value{NewWord("gwait"), NewOpenParen(), NewWord("gdive"), NewOpenParen(), NewInteger(int64(flowDepth)), NewCloseParen(), NewCloseParen()}
	for _, signal := range []string{"nbrk", "ncont"} {
		r := diveReg(t, signal)
		loop, err := coreSpecFor(r, "for", 0, 1, 1, NewList(dive))
		if err != nil {
			t.Fatal(err)
		}
		what := fmt.Sprintf("%s out of %d argument groups", signal, flowDepth)
		out, err := runWithin(t, r, append([]Value{NewInteger(7)}, loop...), 20*time.Second, what)
		if err != nil || renderAll(out) != "7" {
			t.Fatalf("%s: %s / %v, want 7, the loop left with nothing", what, renderAll(out), err)
		}
		if d := r.Defs.Depth("i"); d != 0 {
			t.Errorf("%s: the loop's index outlived it (depth %d)", what, d)
		}
	}
	// With no counted loop to take it, the signal passes through a driven
	// loop at the top, which the run's exit abandons, and is raised there.
	r := diveReg(t, "nbrk")
	depth := r.Contexts.Depth()
	what := fmt.Sprintf("nbrk out of %d argument groups and a driven loop", flowDepth)
	_, err := runWithin(t, r, tlCall("tl", NewList(dive), ints(1)), 20*time.Second, what)
	if be, ok := err.(*BoruError); !ok || be.Code != "flow_error" || !strings.Contains(be.Detail, "break outside loop") {
		t.Fatalf("%s: %v, want flow_error break outside loop", what, err)
	}
	if r.Contexts.Depth() != depth {
		t.Errorf("%s: context depth %d, want %d (the driven loop's layer outlived it)", what, r.Contexts.Depth(), depth)
	}
}

// signalDepth is how many counted loops TestLoopSignalOutOfEveryLevelIsLinear
// nests one inside the last: fewer than countedDepth, as each level's loop
// is left by a signal that the race detector makes dear, and still hours of
// the scan from the start of the tape.
const signalDepth = 60000

// TestLoopSignalOutOfEveryLevelIsLinear pins the cost of a break or a
// continue that leaves a counted loop at every level of a recursion through
// it. `cleave n` is a group holding `for 1 [cleave (n-1) signal]`, so each
// loop is left by its own signal once the level inside it has returned — a
// function that loops until the call it makes comes back. The resolver finds
// the loop's move ahead of the signal and then the loop's mark, which it
// looked for from the start of the tape, past every level outside the loop,
// reading each cell as a mark and formatting an error for each that was
// not: n signals over up to 5n cells. It scans back from the move, as the
// move's own step does (markBefore).
//
// Run as a word's argument — `within (7 cleave (n))` — the whole recursion
// stands in the one group that `within` waits for, and the group's loop
// resolves every signal. It found the group's end by counting from the
// group's open, and read the depth back from there after each resolution:
// two passes over every level still on the tape, n times. It reads forward
// from the signal to the loop, and no further (loopInGroup).
func TestLoopSignalOutOfEveryLevelIsLinear(t *testing.T) {
	for _, c := range []struct {
		signal  string
		inGroup bool
	}{{"nbrk", false}, {"ncont", false}, {"nbrk", true}, {"ncont", true}} {
		signal := c.signal
		r := loopReg(t)
		r.RegisterNativeFunc(NativeFunc{Name: "within", Signatures: []Signature{{
			Args: []*Type{TInteger},
			Impl: Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
				return []Value{args[0]}, nil
			}),
			Returns: []*Type{TInteger}, BarrierPos: 1,
		}}})
		r.RegisterNativeFunc(NativeFunc{Name: "cleave", Signatures: []Signature{{
			Args: []*Type{TInteger},
			Impl: Go(func(args []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
				n, _ := AsInteger(args[0])
				if n == 0 {
					return []Value{NewInteger(0)}, nil
				}
				body := NewList([]Value{NewWord("cleave"), NewOpenParen(), NewInteger(n - 1), NewCloseParen(), NewWord(signal)})
				loop, err := coreSpecFor(reg, "for", 0, 1, 1, body)
				if err != nil {
					return nil, err
				}
				return append(append([]Value{NewOpenParen()}, loop...), NewCloseParen()), nil
			}),
			Returns: []*Type{TAny}, BarrierPos: 1,
		}}})
		if err := r.Err(); err != nil {
			t.Fatal(err)
		}
		// Five cells a level stay on the tape: the group's parens, the
		// loop's mark and its move, and the signal.
		r.TapeConfig = TapeConfig{MaxGrows: 8}
		what := fmt.Sprintf("%s out of %d nested counted loops", signal, signalDepth)
		prog := []Value{NewInteger(7), NewWord("cleave"), NewOpenParen(), NewInteger(signalDepth), NewCloseParen()}
		if c.inGroup {
			what += ", in a word's argument group"
			prog = append(append([]Value{NewWord("within"), NewOpenParen()}, prog...), NewCloseParen())
		}
		out, err := runWithin(t, r, prog, 20*time.Second, what)
		if err != nil || renderAll(out) != "7" {
			t.Fatalf("%s: %s / %v, want 7, every loop left with nothing", what, renderAll(out), err)
		}
		if d := r.Defs.Depth("i"); d != 0 {
			t.Errorf("%s: %d of the loops' indexes outlived them", what, d)
		}
	}
}

// TestSignalInAGroupIsTakenByTheGroupsLoop pins what a group's loop does
// with a signal that a loop inside the group takes: a break ends that loop
// and a continue starts its next round, each from inside a paren the round
// had opened, and the group goes on to its own close — which it knows by
// the parens still open, less the ones the signal left. The program is
// `gwith (9 for 3 [gtick (signal)]) tdrop`: a round ticks and raises the
// signal from a paren of its own, the group answers gwith the 9, and tdrop
// takes the 9 gwith answers. A count that kept the paren the signal left
// takes the group's close for that paren's, steps tdrop as one of the
// group's tokens, and leaves gwith nothing to take.
func TestSignalInAGroupIsTakenByTheGroupsLoop(t *testing.T) {
	for _, c := range []struct {
		signal string
		rounds int
	}{{"nbrk", 1}, {"ncont", 3}} {
		r := loopReg(t)
		rounds := 0
		r.RegisterNativeFunc(NativeFunc{Name: "gtick", Signatures: []Signature{{
			Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
				rounds++
				return nil, nil
			}),
			Returns: []*Type{}, BarrierPos: -1,
		}}})
		r.RegisterNativeFunc(NativeFunc{Name: "gwith", Signatures: []Signature{{
			Args: []*Type{TInteger},
			Impl: Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
				return []Value{args[0]}, nil
			}),
			Returns: []*Type{TInteger}, BarrierPos: 1,
		}}})
		if err := r.Err(); err != nil {
			t.Fatal(err)
		}
		loop, err := coreSpecFor(r, "for", 0, 3, 1, NewList([]Value{NewWord("gtick"), NewOpenParen(), NewWord(c.signal), NewCloseParen()}))
		if err != nil {
			t.Fatal(err)
		}
		prog := append([]Value{NewWord("gwith"), NewOpenParen(), NewInteger(9)}, loop...)
		prog = append(prog, NewCloseParen(), NewWord("tdrop"))
		out, err := NewTop(r).Run(prog)
		if err != nil || len(out) != 0 {
			t.Errorf("%s: Run = %s / %v, want nothing left: gwith answered the group's 9 and tdrop took it", c.signal, renderAll(out), err)
		}
		if rounds != c.rounds {
			t.Errorf("%s: the loop ran %d rounds, want %d", c.signal, rounds, c.rounds)
		}
		if r.FlowCtrl != FlowNone {
			t.Errorf("%s: the signal outlived the loop that took it (%v)", c.signal, r.FlowCtrl)
		}
		if d := r.Defs.Depth("i"); d != 0 {
			t.Errorf("%s: the loop's index outlived it (depth %d)", c.signal, d)
		}
	}
}

// TestLoopInGroupReadsForwardToTheLoop pins what the group's loop looks for
// when a signal is raised inside it (loopInGroup): the nearest counted
// loop ahead of the pointer whose mark is on the tape, before the close of
// the group itself — past a paren that opens and closes on the way, past a
// driven loop's move, which is no loop for a signal, and past a move whose
// mark is gone, which it forgets. Where the group closes first, or never
// closes, the answer is where the group ends.
func TestLoopInGroupReadsForwardToTheLoop(t *testing.T) {
	r := loopReg(t)
	counted := &Loop{Registry: r, IterName: "i"}
	driven := &Loop{Registry: r, Word: "tl", Count: 1, Driver: &tlDriver{reg: r}}
	e := New(r)

	// ( mark 1 ( 2 ) move-driven move-gone move ) — the pointer at the 1.
	e.Tape = NewTape([]Value{
		NewOpenParen(), NewMark("lgA"), NewInteger(1),
		NewOpenParen(), NewInteger(2), NewCloseParen(),
		NewMoveCont("lgD", "tl loop", driven), NewMoveCont("lgGone", "for loop", counted),
		NewMoveCont("lgA", "for loop", counted), NewCloseParen(),
	}, StackHeadroom)
	e.Pointer = 2
	e.marks = map[string]bool{"lgA": true, "lgD": true, "lgGone": true}
	markIdx, moveIdx, info, _ := e.loopInGroup(1)
	if markIdx != 1 || moveIdx != 8 || info.Cont != counted || info.To != "lgA" {
		t.Errorf("loopInGroup = mark %d, move %d (%q), want mark 1, move 8, the counted loop's", markIdx, moveIdx, info.To)
	}
	if e.marks["lgGone"] || !e.marks["lgD"] {
		t.Errorf("marks after the search = %v, want the move with no mark forgotten and the driven loop's kept", e.marks)
	}

	// ( 1 ) mark move — the group closes before the loop: not the group's.
	e.Tape = NewTape([]Value{
		NewOpenParen(), NewInteger(1), NewCloseParen(),
		NewMark("lgB"), NewMoveCont("lgB", "for loop", counted),
	}, StackHeadroom)
	e.Pointer = 1
	if _, moveIdx, _, end := e.loopInGroup(1); moveIdx != -1 || end != 3 {
		t.Errorf("loopInGroup of a group that closes first = move %d, end %d, want no loop and end 3", moveIdx, end)
	}

	// ( ( 1 — two parens deep, and the group never closes: it ends with
	// the tape.
	e.Tape = NewTape([]Value{NewOpenParen(), NewOpenParen(), NewInteger(1), NewCloseParen()}, StackHeadroom)
	e.Pointer = 2
	if _, moveIdx, _, end := e.loopInGroup(2); moveIdx != -1 || end != 4 {
		t.Errorf("loopInGroup of a group that never closes = move %d, end %d, want no loop and end 4", moveIdx, end)
	}
}

// TestRegionOpenForFindsOnlyASeal pins what regionOpenFor pairs a close
// before a loop's move with. A driven region's close takes the region's
// seal, past an open of the body's that has no close of its own (NUR387);
// a counted loop's close before its move takes nothing, and its group
// closes on the nearest open.
func TestRegionOpenForFindsOnlyASeal(t *testing.T) {
	r := loopReg(t)
	e := New(r)

	driven := &Loop{Registry: r, Word: "tl", Count: 1, Driver: &tlDriver{reg: r}}
	e.Tape = NewTape([]Value{
		NewLoopMark("rgD", driven), NewLoopOpen(driven, 0), NewInteger(1),
		NewOpenParen(), NewCloseParen(), NewMoveCont("rgD", "tl loop", driven),
	}, StackHeadroom)
	if got := e.regionOpenFor(4); got != 1 {
		t.Errorf("a driven region's close: regionOpenFor = %d, want 1, the seal", got)
	}
	// A close that no move follows is not a region's.
	if got := e.regionOpenFor(3); got != -1 {
		t.Errorf("a close the move does not follow: regionOpenFor = %d, want -1", got)
	}

	counted := &Loop{Registry: r, Word: "for", Count: 1}
	e.Tape = NewTape([]Value{
		NewMark("rgC"), NewOpenParen(), NewInteger(1), NewCloseParen(),
		NewMoveCont("rgC", "for loop", counted),
	}, StackHeadroom)
	if got := e.regionOpenFor(3); got != -1 {
		t.Errorf("a counted loop's close before its move: regionOpenFor = %d, want -1", got)
	}
}
