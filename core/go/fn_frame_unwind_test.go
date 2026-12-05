package core

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Direct kernel pins for unwindLiveFrames / unwindFrameTail (fn_frame.go):
// a flow-control rewrite discarding a region must replay the cleanup
// marker of every frame still OPEN in it — the __DC truncation, the
// Args/FnBaseline pop, and the capture/param teardown — and must
// NOT touch completed frames, user-written undef tokens, or nested
// content below the frame's own paren depth. The language-level twins
// (break/continue through live frames) live in
// lang/go/native/args_inert_test.go; these tests pin the tape mechanics
// over hand-built frames, kernel-only.

// unwindFixture builds an engine whose tape holds one spliced frame in
// the canonical shape, with the frame's per-call state (args list,
// baseline, one param binding, one body-local def) LIVE on the registry,
// and the pointer parked inside the frame body.
func unwindFixture(t *testing.T) (*Engine, *Registry) {
	t.Helper()
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	e := New(r)

	// Simulate frame entry exactly as buildFnBodyHandler performs it.
	r.PushFnBaseline(r.Defs.Snapshot())
	if err := r.Args.Push(NewList([]Value{NewInteger(7)})); err != nil {
		t.Fatal(err)
	}
	InstallFrameBinding(r, "uwx", NewInteger(7))
	snap := r.Defs.Snapshot() // after param install: __DC truncates body-locals only
	r.Defs.Push("uwlocal", NewInteger(1))

	tokens := []Value{
		NewFrameOpenSpan(fnValueFrameMeta, 1),
		NewInteger(7), // the resolved unnamed arg
		NewWord("uwbody"),
	}
	tokens = AppendFrameTail(tokens, FrameTailSpec{
		Registry: r,
		Snapshot: snap,
		Names:    []string{"uwx"},
		Returns:  []*Type{TInteger},
		FuncName: "uw",
	})
	tokens = append(tokens, NewCloseParen())
	e.Tape = NewTape(tokens, 4)
	e.Pointer = 2 // parked at the body word: frame open stepped, tail not reached
	return e, r
}

func TestUnwindLiveFrameReplaysCleanupTail(t *testing.T) {
	e, r := unwindFixture(t)
	e.unwindLiveFrames(0, e.Tape.Len())

	if _, ok, _ := r.Args.Top(); ok {
		t.Error("per-call args list not popped by the unwind")
	}
	if r.Defs.Has("uwx") {
		t.Error("param binding not undef'd by the unwind")
	}
	if r.Defs.Has("uwlocal") {
		t.Error("body-local def not truncated by the unwind (__DC)")
	}
}

func TestUnwindSkipsCompletedFrame(t *testing.T) {
	// A frame whose close paren sits BELOW the pointer already ran its
	// tail; the unwind must not double-pop. Sentinel args entry stands in
	// for the enclosing call's state.
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	e := New(r)
	if err := r.Args.Push(NewList([]Value{NewInteger(1)})); err != nil {
		t.Fatal(err)
	}
	tokens := []Value{
		NewFrameOpenSpan(fnValueFrameMeta, 0),
		NewInteger(9),
		NewCloseParen(),
		NewInteger(9), // residual past the completed frame
	}
	e.Tape = NewTape(tokens, 4)
	e.Pointer = 3 // past the close: the frame is NOT live
	e.unwindLiveFrames(0, e.Tape.Len())
	if _, ok, _ := r.Args.Top(); !ok {
		t.Error("unwind popped state belonging to a COMPLETED frame")
	}
}

func TestUnwindNestedFramesPopLIFO(t *testing.T) {
	// Two live frames, inner inside outer: both tails replay, and the
	// depth gate keeps each tail owned by its own frame (the inner
	// frame's markers are depth 2 relative to the outer open).
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	e := New(r)

	// Outer frame entry.
	r.PushFnBaseline(r.Defs.Snapshot())
	if err := r.Args.Push(NewList([]Value{NewInteger(1)})); err != nil {
		t.Fatal(err)
	}
	InstallFrameBinding(r, "uwout", NewInteger(1))
	outerSnap := r.Defs.Snapshot()
	// Inner frame entry.
	r.PushFnBaseline(r.Defs.Snapshot())
	if err := r.Args.Push(NewList([]Value{NewInteger(2)})); err != nil {
		t.Fatal(err)
	}
	InstallFrameBinding(r, "uwin", NewInteger(2))
	innerSnap := r.Defs.Snapshot()

	inner := []Value{NewFrameOpenSpan(fnValueFrameMeta, 0), NewWord("uwibody")}
	inner = AppendFrameTail(inner, FrameTailSpec{
		Registry: r, Snapshot: innerSnap, Names: []string{"uwin"}, FuncName: "uwi",
	})
	inner = append(inner, NewCloseParen())

	tokens := []Value{NewFrameOpenSpan(fnValueFrameMeta, 0)}
	tokens = append(tokens, inner...)
	tokens = AppendFrameTail(tokens, FrameTailSpec{
		Registry: r, Snapshot: outerSnap, Names: []string{"uwout"}, FuncName: "uwo",
	})
	tokens = append(tokens, NewCloseParen())
	e.Tape = NewTape(tokens, 4)
	e.Pointer = 2 // inside the INNER frame's body: both frames live

	e.unwindLiveFrames(0, e.Tape.Len())
	if _, ok, _ := r.Args.Top(); ok {
		t.Error("nested unwind left a per-call args entry")
	}
	if r.Defs.Has("uwin") || r.Defs.Has("uwout") {
		t.Error("nested unwind left a param binding installed")
	}
}

func TestUnwindIgnoresUserUndefTokens(t *testing.T) {
	// A user-written `undef name` in the (skipped) body region carries no
	// ForceForward flag; the unwind must not execute it — only the
	// machine-generated tail pairs tear bindings down.
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	e := New(r)
	r.PushFnBaseline(r.Defs.Snapshot())
	if err := r.Args.Push(NewList(nil)); err != nil {
		t.Fatal(err)
	}
	r.Defs.Push("uwkeep", NewInteger(3))
	snap := r.Defs.Snapshot()

	tokens := []Value{
		NewFrameOpenSpan(fnValueFrameMeta, 0),
		NewWord("undef"), NewWord("uwkeep"), // USER tokens, not the tail's pairs
	}
	tokens = AppendFrameTail(tokens, FrameTailSpec{
		Registry: r, Snapshot: snap, Names: nil, FuncName: "uwu",
	})
	tokens = append(tokens, NewCloseParen())
	e.Tape = NewTape(tokens, 4)
	e.Pointer = 1

	e.unwindLiveFrames(0, e.Tape.Len())
	if !r.Defs.Has("uwkeep") {
		t.Error("unwind executed a USER undef token from the skipped body")
	}
	if _, ok, _ := r.Args.Top(); ok {
		t.Error("frame marker's Args pop not replayed")
	}
}

func TestUnwindClampsRegionAndHandlesOpenEndedFrame(t *testing.T) {
	// A frame whose close paren lies outside the discarded region (the
	// loop rewrite cuts mid-frame) is still live and still unwinds; the
	// region end is clamped to the tape.
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	e := New(r)
	r.PushFnBaseline(r.Defs.Snapshot())
	if err := r.Args.Push(NewList(nil)); err != nil {
		t.Fatal(err)
	}
	tokens := []Value{
		NewFrameOpenSpan(fnValueFrameMeta, 0),
		NewWord("uwbody"),
	}
	tokens = AppendFrameTail(tokens, FrameTailSpec{
		Registry: r, Snapshot: r.Defs.Snapshot(), Names: nil, FuncName: "uwc",
	})
	// Deliberately NO close paren: the frame extends past the region.
	e.Tape = NewTape(tokens, 4)
	e.Pointer = 1

	e.unwindLiveFrames(0, e.Tape.Len()+10) // over-long region clamps
	if _, ok, _ := r.Args.Top(); ok {
		t.Error("open-ended live frame's Args pop not replayed")
	}
}

// runErrorFrame builds a spliced frame in the canonical shape with its
// per-call state LIVE on r — exactly as buildFnBodyHandler installs it at
// dispatch — around the given body, beneath a CALLER binding of the
// param's own name, so a replay of the tail is measurable twice over:
// once tears the frame down, twice pops the caller's binding as well.
func runErrorFrame(t *testing.T, r *Registry, body ...Value) []Value {
	t.Helper()
	InstallFrameBinding(r, "uwx", NewInteger(1)) // the caller's own uwx
	r.PushFnBaseline(r.Defs.Snapshot())
	if err := r.Args.Push(NewList([]Value{NewInteger(7)})); err != nil {
		t.Fatal(err)
	}
	InstallFrameBinding(r, "uwx", NewInteger(7)) // the frame's param
	snap := r.Defs.Snapshot()
	r.Defs.Push("uwlocal", NewInteger(1)) // a body-local def
	tokens := []Value{NewFrameOpenSpan(fnValueFrameMeta, 1), NewInteger(7)}
	tokens = append(tokens, body...)
	tokens = AppendFrameTail(tokens, FrameTailSpec{
		Registry:     r,
		Snapshot:     snap,
		Names:        []string{"uwx"},
		Returns:      []*Type{TInteger},
		FuncName:     "uw",
		EvalResidual: true,
	})
	return append(tokens, NewCloseParen())
}

// requireFrameTornDownOnce asserts the frame runErrorFrame built is gone
// from the registry — the tail replayed — and the caller's binding beneath
// it is intact: the tail replayed exactly ONCE.
func requireFrameTornDownOnce(t *testing.T, r *Registry) {
	t.Helper()
	if d := r.Args.Depth(); d != 0 {
		t.Errorf("per-call args list not popped by the error unwind: depth %d", d)
	}
	if len(r.FnBaselines) != 0 {
		t.Errorf("fn baseline not popped by the error unwind: %d left", len(r.FnBaselines))
	}
	if r.Defs.Has("uwlocal") {
		t.Error("body-local def not truncated by the error unwind (__DC)")
	}
	v, ok := r.Defs.Top("uwx")
	if !ok {
		t.Fatal("the caller's own binding was popped: the frame tail replayed twice")
	}
	if n, _ := AsInteger(v); n != 1 {
		t.Errorf("the frame's param still shadows the caller's binding: uwx = %v", v)
	}
}

// TestRunErrorUnwindsLiveFrame pins the spliced frame's error-path
// contract (faultReturn, NUR201): an error raised inside a frame's body
// abandons the tape, and the frame still open on it is torn down as its
// cleanup tail would have — the body-local defs truncated, the per-call
// Args list and FnBaseline popped, the params undef'd — so a `do` trapping
// the error upstream resumes with none of the callee's state leaked into
// the caller's scope (`def t 0  def g fn [[][Integer][def t 9 raise 'x']]
// do [g]  t` read 9 on the interpreter for the compiled lane's 0).
func TestRunErrorUnwindsLiveFrame(t *testing.T) {
	r := covRegistry(t, registerCraise)
	e := NewTop(r)
	_, err := e.Run(runErrorFrame(t, r, NewWord("craise")))
	if err == nil || !strings.Contains(err.Error(), "craise boom") {
		t.Fatalf("want the body's error, got %v", err)
	}
	requireFrameTornDownOnce(t, r)
}

// TestRunErrorUnwindsFrameOnceAfterResidualError pins the other frame
// error site: the in-frame residual evaluation at the DefCleanup marker
// (a computing body's pending container) raising. The marker no longer
// replays the tail itself — the frame is still open on the tape, so the
// run's fault return replays it — and the tail runs exactly once: a
// second replay would pop the CALLER's args entry and its same-named
// binding.
func TestRunErrorUnwindsFrameOnceAfterResidualError(t *testing.T) {
	r := runReg(t)
	e := NewTop(r)
	_, err := e.Run(runErrorFrame(t, r, pendingList(NewWord("cfail"), NewInteger(1))))
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("want the residual's error, got %v", err)
	}
	requireFrameTornDownOnce(t, r)
}

// groupedErrorFrame is runErrorFrame's frame inside forward paren groups
// the native cdub waits for, depth deep: `cdub ( cdub ( frame ) )` for 2.
// Each group is stepped by evalParenGroupAt, from inside the dispatch of
// the cdub waiting for it.
func groupedErrorFrame(t *testing.T, r *Registry, depth int, body ...Value) []Value {
	t.Helper()
	toks := runErrorFrame(t, r, body...)
	for range depth {
		toks = append(append([]Value{NewWord("cdub"), NewOpenParen()}, toks...), NewCloseParen())
	}
	return toks
}

// TestGroupErrorUnwindsFrameInside pins NUR554: an error raised inside a
// frame a forward paren group's run spliced — the callee of `size (g)`, of
// `1 add (2 add (g))` — abandons the tape with that frame open on it, and
// the run's fault return tears it down as it tears down a frame the main
// loop stepped into. The group's run put the pointer back at the word
// waiting for the group, behind the frame, so the unwind passed the frame
// by: `def t 0  def g fn [[][Integer][def t 9 raise 'x']]  do [size (g)]
// t` read 9, and the next REPL line read the callee's bindings. The frame
// tears down once at every depth of group.
func TestGroupErrorUnwindsFrameInside(t *testing.T) {
	for _, depth := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("depth %d", depth), func(t *testing.T) {
			r := covRegistry(t, registerCraise)
			_, err := NewTop(r).Run(groupedErrorFrame(t, r, depth, NewWord("craise")))
			if err == nil || !strings.Contains(err.Error(), "craise boom") {
				t.Fatalf("want the body's error, got %v", err)
			}
			requireFrameTornDownOnce(t, r)
		})
	}
}

// TestSealedGroupErrorUnwindsFrameInside is NUR554 in a sealed region: the
// group stands in a list literal whose elements step on the run's tape
// (runSealed), and the region's fault return (failSealed) unwinds the
// frames open inside the region before its tokens leave the tape. The
// group's run put the pointer back behind the frame there too, and the
// frame left the tape with the region still holding its state.
func TestSealedGroupErrorUnwindsFrameInside(t *testing.T) {
	r := covRegistry(t, registerCraise)
	list := pendingList(groupedErrorFrame(t, r, 1, NewWord("craise"))...)
	_, err := NewTop(r).Run([]Value{NewWord("clen"), list})
	if err == nil || !strings.Contains(err.Error(), "craise boom") {
		t.Fatalf("want the body's error, got %v", err)
	}
	requireFrameTornDownOnce(t, r)
}

// TestGroupErrorAfterFrameClosedReplaysNoTail is the negative: a frame the
// group's run spliced and that CLOSED before the group raised ran its own
// tail, and the fault return leaves it alone — a second replay would pop
// the caller's args entry and its same-named binding.
func TestGroupErrorAfterFrameClosedReplaysNoTail(t *testing.T) {
	r := covRegistry(t, registerCraise)
	toks := groupedErrorFrame(t, r, 1)
	// The raise goes after the frame's close, inside the group: before the
	// group's own close.
	toks = append(append(toks[:len(toks)-1:len(toks)-1], NewWord("craise")), NewCloseParen())
	_, err := NewTop(r).Run(toks)
	if err == nil || !strings.Contains(err.Error(), "craise boom") {
		t.Fatalf("want the group's error, got %v", err)
	}
	requireFrameTornDownOnce(t, r)
}

// TestGroupErrorFaultNoteAtRaise pins where the fault note stands for an
// error inside a group: at the token that raised, as it stands for an
// error on the main loop — the debugger's pause-before-unwind shows the
// raise's row — and not at the word waiting for the group.
func TestGroupErrorFaultNoteAtRaise(t *testing.T) {
	r := covRegistry(t, registerCraise)
	var at string
	r.SetDebugTrace(func(_, pointer int, snap []Value, note string) {
		if strings.HasPrefix(note, "fault: ") && at == "" && pointer >= 0 && pointer < len(snap) {
			at = snap[pointer].String()
		}
	})
	_, err := NewTop(r).Run([]Value{NewWord("cdub"), NewOpenParen(), NewWord("craise"), NewCloseParen()})
	if err == nil || !strings.Contains(err.Error(), "craise boom") {
		t.Fatalf("want the group's error, got %v", err)
	}
	if at != "word(craise)" {
		t.Errorf("the fault note stands at %q, want the raising word craise", at)
	}
}

// unwindDepthFrames is how many frames TestUnwindManyNestedFramesIsLinear
// nests: more than the nesting count lets a program hold open at once on a
// 64-bit host (DefaultEvalStackLimit over rerunStackCost, 262,144), so a
// refusal the count gives unwinds within it.
const unwindDepthFrames = 300000

// TestUnwindManyNestedFramesIsLinear pins the unwind's cost: frames nested n
// deep on one tape unwind in one pass over it. A function whose body is a
// usurped call completing at its frame's end nests a frame inside the last
// one at every call (stepCloseParen's re-run), and the nesting count refuses
// the call past its limit with every frame still open. The unwind scanned
// from each frame's open to its close, and again to replay its tail, through
// every frame inside it: n² in all, and the refusal of 262,144 frames
// unwound for hours where the count stopped the recursion in a second. Every
// frame's tail replays once, and the caller's state beneath them stays.
func TestUnwindManyNestedFramesIsLinear(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	e := New(r)
	// The caller's own per-call state, beneath every frame.
	r.PushFnBaseline(r.Defs.Snapshot())
	if err := r.Args.Push(NewList(nil)); err != nil {
		t.Fatal(err)
	}
	n := unwindDepthFrames
	tokens := make([]Value, 0, 3*n+1)
	tails := make([][]Value, n)
	for i := range n {
		r.PushFnBaseline(r.Defs.Snapshot())
		if err := r.Args.Push(NewList(nil)); err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, NewFrameOpenSpan(fnValueFrameMeta, 0))
		tails[i] = AppendFrameTail(nil, FrameTailSpec{Registry: r, Snapshot: r.Defs.Snapshot(), FuncName: "uwn"})
	}
	tokens = append(tokens, NewWord("uwbody"))
	for i := n - 1; i >= 0; i-- {
		tokens = append(tokens, tails[i]...)
		tokens = append(tokens, NewCloseParen())
	}
	e.Tape = NewTape(tokens, 4)
	e.Pointer = n // at the body word: every frame open, no tail reached

	done := make(chan struct{})
	start := time.Now()
	go func() {
		e.unwindLiveFrames(0, e.Tape.Len())
		close(done)
	}()
	select {
	case <-done:
		t.Logf("unwound %d nested frames in %s", n, time.Since(start))
	case <-time.After(20 * time.Second):
		t.Fatalf("unwinding %d nested frames took more than 20s", n)
	}
	if d := r.Args.Depth(); d != 1 {
		t.Errorf("args depth after the unwind = %d, want 1, the caller's", d)
	}
	if len(r.FnBaselines) != 1 {
		t.Errorf("fn baselines after the unwind = %d, want 1, the caller's", len(r.FnBaselines))
	}
}
