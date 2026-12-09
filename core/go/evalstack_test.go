package core

import (
	"errors"
	"fmt"
	"math/bits"
	"strings"
	"testing"
)

// Pins for the nesting count (evalstack.go): what nests on the host's stack
// — a run inside a run, a sealed region, an argument group — is counted and
// refused past the limit with evaluation_limit, the refusal leaves as one
// unwrapped error, the count is back at zero whatever was refused, and the
// registries a call crosses count as one.

// nestReg is loopReg plus the words that re-enter the engine from a handler:
//
//	dive     runs itself in a nested run, for ever; hands the error back as is
//	divew    the same, and wraps the error as a body-running word does
//	diven    n diven — n nested runs, then 0
//	trapdive runs dive and swallows what comes back, as a trapping word does
//	fail     an ordinary error of its own
//	failw    runs fail in a nested run and wraps the error
//	limw     wraps an evaluation_limit that is not the count's
//	fsdive   divew behind a full-stack signature
//	one      1
func nestReg(t *testing.T) *Registry {
	t.Helper()
	r := loopReg(t)
	sub := func(reg *Registry, toks ...Value) ([]Value, error) { return RunPooledSub(reg, toks, false) }
	word := func(name string, impl func(args []Value, reg *Registry) ([]Value, error), args ...*Type) {
		r.RegisterNativeFunc(NativeFunc{Name: name, Signatures: []Signature{{
			Args: args,
			Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
				return impl(a, reg)
			}),
			Returns: []*Type{TAny}, BarrierPos: 0,
		}}})
	}
	word("dive", func(_ []Value, reg *Registry) ([]Value, error) { return sub(reg, NewWord("dive")) })
	word("divew", func(_ []Value, reg *Registry) ([]Value, error) {
		out, err := sub(reg, NewWord("divew"))
		if err != nil {
			return nil, fmt.Errorf("divew: body: %w", err)
		}
		return out, nil
	})
	word("diven", func(a []Value, reg *Registry) ([]Value, error) {
		n, _ := AsInteger(a[0])
		if n == 0 {
			return []Value{NewInteger(0)}, nil
		}
		return sub(reg, NewInteger(n-1), NewWord("diven"))
	}, TInteger)
	word("trapdive", func(_ []Value, reg *Registry) ([]Value, error) {
		if _, err := sub(reg, NewWord("dive")); err == nil {
			return nil, reg.BoruError("tl_error", "dive came back", "trapdive")
		}
		return []Value{NewString("trapped")}, nil
	})
	word("fail", func(_ []Value, reg *Registry) ([]Value, error) {
		return nil, reg.BoruError("tl_error", "plain failure", "fail")
	})
	word("failw", func(_ []Value, reg *Registry) ([]Value, error) {
		_, err := sub(reg, NewWord("fail"))
		return nil, fmt.Errorf("failw: body: %w", err)
	})
	word("limw", func(_ []Value, reg *Registry) ([]Value, error) {
		return nil, fmt.Errorf("limw: body: %w", reg.BoruError("evaluation_limit", "out of steps", "limw"))
	})
	word("one", func(_ []Value, _ *Registry) ([]Value, error) { return []Value{NewInteger(1)}, nil })
	r.RegisterNativeFunc(NativeFunc{Name: "fsdive", Signatures: []Signature{{
		Impl: Go(func(_ []Value, _ map[string]Value, stack []Value, reg *Registry) ([]Value, error) {
			if _, err := sub(reg, NewWord("divew")); err != nil {
				return nil, fmt.Errorf("fsdive: body: %w", err)
			}
			return stack, nil
		}, FullStack()),
		Returns: []*Type{TAny}, BarrierPos: 0,
	}}})
	if err := r.Err(); err != nil {
		t.Fatalf("registration: %v", err)
	}
	return r
}

// placed is the word w at row 3, column 5.
func placed(w string) Value { return at(NewWord(w), 3, 5) }

// wantRefusal asserts err is the count's refusal ITSELF — the error value, in
// no wrapping — and that the count holds nothing afterwards.
func wantRefusal(t *testing.T, r *Registry, err error) *BoruError {
	t.Helper()
	be, ok := err.(*BoruError)
	if !ok {
		t.Fatalf("err = %T %v, want the bare *BoruError", err, err)
	}
	if be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "nested too deeply") {
		t.Fatalf("err = [%s] %s, want evaluation_limit / nested too deeply", be.Code, be.Detail)
	}
	wantIdle(t, r)
	return be
}

// wantIdle asserts the count holds nothing. A refusal the last run ended
// with is still the count's, until the next outermost run begins
// (TestRefusalOutlivesItsRunUntilTheNext).
func wantIdle(t *testing.T, r *Registry) {
	t.Helper()
	if stack, runs := r.EvalNesting(); stack != 0 || runs != 0 {
		t.Fatalf("after the run the count holds %d bytes in %d runs, want none", stack, runs)
	}
}

func TestEvalStackCountsAndRefuses(t *testing.T) {
	s := newEvalStack(10, 2)
	if !s.enter(4) || s.held != 4 {
		t.Fatalf("enter(4): held %d", s.held)
	}
	// A refused entry is not charged.
	if s.enter(7) || s.held != 4 {
		t.Fatalf("enter(7) past the limit: held %d, want it refused and 4", s.held)
	}
	// The limit itself fits.
	if !s.enter(6) || s.held != 10 {
		t.Fatalf("enter(6) to the limit: held %d", s.held)
	}
	s.leave(6)
	s.leave(4)
	if s.held != 0 {
		t.Fatalf("held %d after every leave", s.held)
	}

	// A run is counted and charged; the run past the count is neither.
	s = newEvalStack(3*runStackCost, 2)
	for run := 1; run <= 2; run++ {
		if !s.enterRun(true, nil) {
			t.Fatalf("run %d does not fit a count of two", run)
		}
	}
	if s.enterRun(true, nil) || s.runs != 2 || s.held != 2*runStackCost {
		t.Fatalf("a third run: runs %d held %d, want it refused and 2 / %d", s.runs, s.held, 2*runStackCost)
	}
	s.leaveRun()
	s.leaveRun()
	if s.runs != 0 || s.held != 0 {
		t.Fatalf("runs %d held %d after every leave", s.runs, s.held)
	}
	// A run the STACK has no room for is refused the same way.
	s = newEvalStack(runStackCost-1, 5)
	if s.enterRun(true, nil) || s.runs != 0 || s.held != 0 {
		t.Fatalf("a run past the stack limit: runs %d held %d, want it refused and none", s.runs, s.held)
	}
}

func TestEvalStackLimitFollowsTheHost(t *testing.T) {
	if got := evalStackLimitFor(64); got != 256<<20 {
		t.Errorf("64-bit limit = %d, want 256 MiB", got)
	}
	if got := evalStackLimitFor(32); got != 64<<20 {
		t.Errorf("32-bit limit = %d, want 64 MiB", got)
	}
	if DefaultEvalStackLimit != evalStackLimitFor(bits.UintSize) {
		t.Errorf("DefaultEvalStackLimit = %d, not this host's", DefaultEvalStackLimit)
	}
	// The run count must be reachable under either stack limit, or it is
	// not the limit a nested run meets first.
	if DefaultRunDepthLimit*runStackCost > evalStackLimitFor(64) {
		t.Errorf("the default run depth does not fit the 64-bit stack limit")
	}
}

func TestRegistryNestingLimits(t *testing.T) {
	// A registry that never saw NewRegistry counts all the same — and
	// reading its limits, or what it holds, makes nothing: a registry may be
	// read from several goroutines at once.
	bare := &Registry{}
	if bare.EvalStackLimit() != DefaultEvalStackLimit || bare.RunDepthLimit() != DefaultRunDepthLimit {
		t.Fatalf("a bare registry's limits = %d / %d, want the defaults", bare.EvalStackLimit(), bare.RunDepthLimit())
	}
	wantIdle(t, bare)
	if bare.evalStack != nil {
		t.Fatal("reading a registry's limits made its count")
	}
	// The first write does.
	bare.SetRunDepthLimit(4)
	if bare.evalStack == nil || bare.RunDepthLimit() != 4 || bare.EvalStackLimit() != DefaultEvalStackLimit {
		t.Fatalf("a bare registry after its first limit: %d / %d", bare.EvalStackLimit(), bare.RunDepthLimit())
	}

	// Forking writes nothing to the parent either: it is forked from two
	// goroutines at once (TestSkeletonForkConcurrent, under -race). The
	// fork of a registry that has not counted yet is under the defaults.
	unrun := nestReg(t)
	young := unrun.ForkConcurrent()
	if unrun.evalStack != nil {
		t.Fatal("ForkConcurrent made its parent's count")
	}
	if young.EvalStackLimit() != DefaultEvalStackLimit || young.RunDepthLimit() != DefaultRunDepthLimit {
		t.Fatalf("the fork of an unrun registry: limits %d / %d, want the defaults", young.EvalStackLimit(), young.RunDepthLimit())
	}

	r := nestReg(t)
	r.SetEvalStackLimit(123456)
	r.SetRunDepthLimit(77)
	if r.EvalStackLimit() != 123456 || r.RunDepthLimit() != 77 {
		t.Fatalf("limits read back %d / %d", r.EvalStackLimit(), r.RunDepthLimit())
	}

	// A registry nested under another counts where it counts: one count,
	// so one pair of limits, set through either.
	mod := nestReg(t)
	mod.NestUnder(r)
	if mod.nesting() != r.nesting() {
		t.Fatal("NestUnder: the two registries hold different counts")
	}
	mod.SetRunDepthLimit(5)
	if r.RunDepthLimit() != 5 {
		t.Fatalf("a limit set through the nested registry: the caller reads %d, want 5", r.RunDepthLimit())
	}
	// …and one that was not nested is untouched.
	other := nestReg(t)
	if other.RunDepthLimit() != DefaultRunDepthLimit || other.nesting() == r.nesting() {
		t.Fatal("an unrelated registry shares the count")
	}

	// A concurrent fork runs on its own goroutine: the parent's limits, a
	// count of its own.
	r.SetRunDepthLimit(9)
	fork := r.ForkConcurrent()
	if fork.EvalStackLimit() != 123456 || fork.RunDepthLimit() != 9 {
		t.Fatalf("a fork's limits = %d / %d, want the parent's 123456 / 9", fork.EvalStackLimit(), fork.RunDepthLimit())
	}
	if fork.nesting() == r.nesting() {
		t.Fatal("a fork shares its parent's count")
	}
	fork.SetRunDepthLimit(3)
	if r.RunDepthLimit() != 9 {
		t.Fatalf("a fork's limit reached the parent: %d", r.RunDepthLimit())
	}
}

func TestNestedRunIsRefusedAtTheLimit(t *testing.T) {
	r := nestReg(t)
	r.SetRunDepthLimit(8)

	// Unbounded: the ninth run is refused, and the refusal takes the
	// position of the first word on the way out that has one.
	_, err := NewTop(r).Run([]Value{placed("dive")})
	be := wantRefusal(t, r, err)
	if be.Row != 3 || be.Col != 5 {
		t.Errorf("refusal at %d:%d, want 3:5", be.Row, be.Col)
	}

	// Bounded: the limit counts the outermost run, so seven nested runs fit
	// under a limit of eight and eight do not.
	out, err := NewTop(r).Run([]Value{NewInteger(7), NewWord("diven")})
	if err != nil || renderAll(out) != "0" {
		t.Fatalf("seven nested runs under a limit of eight: %v / %v", renderAll(out), err)
	}
	wantIdle(t, r)
	_, err = NewTop(r).Run([]Value{NewInteger(8), NewWord("diven")})
	wantRefusal(t, r, err)

	// The limit is the host's to move.
	r.SetRunDepthLimit(9)
	if out, err = NewTop(r).Run([]Value{NewInteger(8), NewWord("diven")}); err != nil || renderAll(out) != "0" {
		t.Fatalf("eight nested runs under a limit of nine: %v / %v", renderAll(out), err)
	}
	// Below one, the first run is refused too.
	r.SetRunDepthLimit(0)
	_, err = NewTop(r).Run([]Value{NewInteger(1)})
	wantRefusal(t, r, err)
}

func TestRefusalLeavesUnwrapped(t *testing.T) {
	r := nestReg(t)
	r.SetRunDepthLimit(6)

	// Every level wrapped the error it was handed; what leaves is the
	// refusal, once.
	_, err := NewTop(r).Run([]Value{placed("divew")})
	be := wantRefusal(t, r, err)
	if be.Row != 3 || be.Col != 5 {
		t.Errorf("refusal at %d:%d, want 3:5", be.Row, be.Col)
	}
	if strings.Contains(err.Error(), "divew: body:") {
		t.Errorf("the refusal kept a wrapper's words: %v", err)
	}
	// The full-stack dispatch arm is the same door.
	_, err = NewTop(r).Run([]Value{placed("fsdive")})
	wantRefusal(t, r, err)

	// An ordinary error keeps the trail its wrappers gave it…
	_, err = NewTop(r).Run([]Value{placed("failw")})
	if err == nil || !strings.HasPrefix(err.Error(), "failw: body: ") {
		t.Fatalf("an ordinary error lost its attribution: %v", err)
	}
	// …also once a refusal was given, and trapped, earlier in the same run:
	// the refusal is known by identity, so neither the later error nor an
	// evaluation_limit of another origin is mistaken for it.
	for _, w := range []string{"failw", "limw"} {
		_, err = NewTop(r).Run([]Value{NewWord("trapdive"), NewWord("tdrop"), placed(w)})
		if err == nil || !strings.HasPrefix(err.Error(), w+": body: ") {
			t.Fatalf("%s after a trapped refusal: %v", w, err)
		}
		var inner *BoruError
		if !errors.As(err, &inner) || strings.Contains(inner.Detail, "nested too deeply") {
			t.Fatalf("%s after a trapped refusal came back as the refusal: %v", w, err)
		}
		wantIdle(t, r)
	}
	// A trapped refusal is an ordinary result: the run goes on.
	out, err := NewTop(r).Run([]Value{NewWord("trapdive")})
	if err != nil || renderAll(out) != "'trapped'" {
		t.Fatalf("trapdive: %v / %v", renderAll(out), err)
	}
	wantIdle(t, r)
}

// The count keeps the refusal its last run ended with, for the code that
// run hands the error to — a Behavior that ran a body as the outermost run,
// and must tell the refusal from the body's own failure (NestingRefusal,
// NUR551) — and the next outermost run forgets it: raised again, it is an
// ordinary error.
func TestRefusalOutlivesItsRunUntilTheNext(t *testing.T) {
	r := nestReg(t)
	r.SetRunDepthLimit(6)
	_, err := NewTop(r).Run([]Value{placed("divew")})
	be := wantRefusal(t, r, err)
	if got := r.NestingRefusal(err); got != be {
		t.Fatalf("after its run, NestingRefusal = %v; want the refusal", got)
	}
	if got := r.NestingRefusal(fmt.Errorf("host: %w", err)); got != be {
		t.Fatalf("wrapped, NestingRefusal = %v; want the refusal", got)
	}
	// An error of another origin is no refusal, an evaluation_limit among
	// them: the refusal is known by identity.
	for _, other := range []error{nil, errors.New("plain"), r.BoruError("evaluation_limit", "out of steps", "x"),
		fmt.Errorf("host: %w", r.BoruError("tl_error", "plain failure", "x"))} {
		if got := r.NestingRefusal(other); got != nil {
			t.Errorf("NestingRefusal(%v) = %v, want nil", other, got)
		}
	}
	// A nested run does not forget it…
	if _, err := NewTop(r).Run([]Value{NewInteger(2), NewWord("diven")}); err != nil {
		t.Fatalf("2 diven: %v", err)
	}
	// …but the next outermost run did.
	if got := r.NestingRefusal(err); got != nil {
		t.Errorf("after the next run, NestingRefusal = %v; want nil", got)
	}
	wantIdle(t, r)
	// A registry that has not counted, and no registry, have no refusal.
	if got := (&Registry{}).NestingRefusal(err); got != nil {
		t.Errorf("a registry that has not counted: %v, want nil", got)
	}
	var none *Registry
	if got := none.NestingRefusal(err); got != nil {
		t.Errorf("a nil registry: %v, want nil", got)
	}
}

func TestRefusalIsNoLoopsFault(t *testing.T) {
	r := nestReg(t)
	r.SetRunDepthLimit(6)
	depth := r.Contexts.Depth()

	// A body's own error is attributed to the loop that ran it…
	_, err := NewTop(r).Run(tlCall("tl", words("fail"), ints(1, 2)))
	if err == nil || !strings.HasPrefix(err.Error(), "tl: element 0: ") {
		t.Fatalf("an ordinary body error: %v, want `tl: element 0: …`", err)
	}
	// …the refusal to none, however many loops it passes, and it stands
	// where the word that asked for the run stands, not at the loop.
	_, err = NewTop(r).Run(tlCall("tl", NewList([]Value{at(NewWord("dive"), 7, 3)}), ints(1, 2)))
	be := wantRefusal(t, r, err)
	if be.Row != 7 || be.Col != 3 {
		t.Errorf("refusal at %d:%d, want the body word's 7:3", be.Row, be.Col)
	}
	inner := tlCall("tl", words("divew"), ints(5))
	_, err = NewTop(r).Run(tlCall("tl", NewList(inner), ints(1)))
	wantRefusal(t, r, err)
	if r.Contexts.Depth() != depth {
		t.Fatalf("context depth %d after the refusals, want %d", r.Contexts.Depth(), depth)
	}
}

// pending is a list literal as the parser writes one: to be evaluated.
func pending(elems ...Value) Value {
	l := NewList(elems)
	SetEval(&l, true)
	return l
}

func TestSealedRegionIsCounted(t *testing.T) {
	r := nestReg(t)
	prog := func() []Value { return []Value{pending(NewWord("one"))} }
	nested := func() []Value { return []Value{pending(pending(NewWord("one")))} }

	// One region inside the run: the run and the region are what is held.
	r.SetEvalStackLimit(runStackCost + regionStackCost)
	out, err := NewTop(r).Run(prog())
	if err != nil || renderAll(out) != "[1]" {
		t.Fatalf("a literal under a limit that fits it: %v / %v", renderAll(out), err)
	}
	wantIdle(t, r)
	// A literal inside it is one region more than fits.
	_, err = NewTop(r).Run(nested())
	wantRefusal(t, r, err)

	// One byte less and the first region is refused — where its first
	// positioned token stands, or nowhere when the literal was built by a
	// host and has no position at all.
	r.SetEvalStackLimit(runStackCost + regionStackCost - 1)
	_, err = NewTop(r).Run(prog())
	if be := wantRefusal(t, r, err); be.Row != 0 {
		t.Errorf("a literal with no position: refusal at %d:%d", be.Row, be.Col)
	}
	_, err = NewTop(r).Run([]Value{pending(NewInteger(4), at(NewWord("one"), 6, 4))})
	if be := wantRefusal(t, r, err); be.Row != 6 || be.Col != 4 {
		t.Errorf("refusal at %d:%d, want the literal's 6:4", be.Row, be.Col)
	}

	// Room for two, and the nested literal evaluates.
	r.SetEvalStackLimit(runStackCost + 2*regionStackCost)
	out, err = NewTop(r).Run(nested())
	if err != nil || renderAll(out) != "[[1]]" {
		t.Fatalf("a nested literal under a limit that fits it: %v / %v", renderAll(out), err)
	}
	wantIdle(t, r)
}

func TestArgumentGroupIsCounted(t *testing.T) {
	r := nestReg(t)
	// cadd (cadd 1 2) 3 — the group is evaluated for the waiting cadd.
	prog := func() []Value {
		return []Value{
			NewWord("cadd"),
			WithPosAt(NewOpenParen(), SrcPos{Row: 2, Col: 9}), NewWord("cadd"), NewInteger(1), NewInteger(2), NewCloseParen(),
			NewInteger(3),
		}
	}
	r.SetEvalStackLimit(runStackCost + groupStackCost)
	out, err := NewTop(r).Run(prog())
	if err != nil || renderAll(out) != "6" {
		t.Fatalf("a group under a limit that fits it: %v / %v", renderAll(out), err)
	}
	wantIdle(t, r)

	r.SetEvalStackLimit(runStackCost + groupStackCost - 1)
	_, err = NewTop(r).Run(prog())
	be := wantRefusal(t, r, err)
	if be.Row != 2 || be.Col != 9 {
		t.Errorf("refusal at %d:%d, want the group's 2:9", be.Row, be.Col)
	}
	// The parser's parens have no position: the refusal then stands at the
	// word the group is an argument of.
	bare := prog()
	bare[0], bare[1] = at(NewWord("cadd"), 5, 1), NewOpenParen()
	_, err = NewTop(r).Run(bare)
	if be = wantRefusal(t, r, err); be.Row != 5 || be.Col != 1 {
		t.Errorf("refusal at %d:%d, want the waiting word's 5:1", be.Row, be.Col)
	}
}

// A group's re-run at its close (stepCloseParen's implicit end) steps the
// close of a frame spliced inside the group from inside its own call, and
// that close re-runs the frame's tokens the same way: a usurped call that
// completes at its frame's end, in a body that is such a call, nests one
// re-run a call. Each is counted (rerunStackCost) and the one past the limit
// is refused. Uncounted, `def un fn [[Any][Any][ un/u not/uv ]]` called as
// `( un/u not/uv )` ran to the end of the Go stack once the tape's ceiling
// was raised past where it stopped the recursion first.
func TestGroupRerunIsCounted(t *testing.T) {
	const (
		u3  = "def u3 fn( _ Any Any [ ] ) ; "
		u2  = "def u2 fn( _ Any Any [ u3/u negq/uv ] ) ; "
		u1  = "def u1 fn( _ Any Any [ u2/u negq/uv ] ) ; "
		ans = "fn negq(Integer)" // u3 hands back what it was handed
	)
	// k usurped frames, each spliced inside the one before, are k re-runs:
	// they fit a limit with room for k, and the k-th is refused a byte under.
	for k, prog := range map[int]string{
		1: u3 + "( u3/u negq/uv )",
		2: u3 + u2 + "( u2/u negq/uv )",
		3: u3 + u2 + u1 + "( u1/u negq/uv )",
	} {
		r := coreSpecRegistry(t)
		r.SetEvalStackLimit(runStackCost + k*rerunStackCost)
		out, err := coreSpecRun(t, r, prog)
		if err != nil || renderAll(out) != ans {
			t.Fatalf("%d re-runs under a limit that fits them: %v / %v", k, renderAll(out), err)
		}
		wantIdle(t, r)
		r.SetEvalStackLimit(runStackCost + k*rerunStackCost - 1)
		_, err = coreSpecRun(t, r, prog)
		// The innermost frame waits for no call: the refusal has no word to
		// stand at, and the frame's close has no position of its own.
		if be := wantRefusal(t, r, err); be.Row != 0 {
			t.Errorf("%d re-runs: refusal at %d:%d, want none", k, be.Row, be.Col)
		}
	}

	// A function whose body is such a call nests without end: refused where
	// the limit falls, not at the tape's ceiling or the Go stack's.
	r := coreSpecRegistry(t)
	r.SetEvalStackLimit(runStackCost + 64*rerunStackCost)
	_, err := coreSpecRun(t, r, "def un fn( _ Any Any [ un/u negq/uv ] ) ; ( un/u negq/uv )")
	wantRefusal(t, r, err)

	// A refused close stands at the word of the call it would complete.
	r = coreSpecRegistry(t)
	install := func(name string, body ...Value) {
		InstallFnDef(r, name, FnDefInfo{Signatures: []Signature{{
			Params:     []FnParam{{Type: TAny}},
			Returns:    []*Type{TAny},
			Impl:       Boru(body),
			BarrierPos: 1,
		}}})
	}
	install("u3")
	install("u2", at(coreSpecToken("u3/u"), 7, 3), coreSpecToken("negq/uv"))
	install("u1", coreSpecToken("u2/u"), coreSpecToken("negq/uv"))
	prog := func(fn string) []Value {
		return []Value{NewOpenParen(), coreSpecToken(fn + "/u"), coreSpecToken("negq/uv"), NewCloseParen()}
	}
	// u2's frame is the first close re-run, and u3/u waits in it.
	r.SetEvalStackLimit(runStackCost)
	_, err = NewTop(r).Run(prog("u2"))
	if be := wantRefusal(t, r, err); be.Row != 7 || be.Col != 3 {
		t.Errorf("refusal at %d:%d, want the waiting call's 7:3", be.Row, be.Col)
	}
	// From u1, u2's frame is the second, and u2/u, waiting in u1's frame, has
	// no position: the refusal at u1's frame has none either.
	_, err = NewTop(r).Run(prog("u1"))
	if be := wantRefusal(t, r, err); be.Row != 0 {
		t.Errorf("refusal at %d:%d, want none", be.Row, be.Col)
	}
	r.SetEvalStackLimit(runStackCost + rerunStackCost)
	_, err = NewTop(r).Run(prog("u1"))
	if be := wantRefusal(t, r, err); be.Row != 7 || be.Col != 3 {
		t.Errorf("refusal at %d:%d, want the waiting call's 7:3", be.Row, be.Col)
	}
}

// The three doors a call takes into ANOTHER registry (a module's, from its
// importer's): each makes the registry entered count where the caller
// counts, so the nesting on the two sides is one total under one limit.
// Each case nests n runs on the far side, under a limit set on the near
// one: a far side counting for itself would let all of them through.

// viaCall is the fn value `(x) → x diven`, homed in reg.
func divenFn(reg *Registry, name string) FnDefInfo {
	return FnDefInfo{
		Name:     name,
		Registry: reg,
		Signatures: []Signature{{
			Params:     []FnParam{{Name: "x", Type: TInteger}},
			Returns:    []*Type{TAny},
			Impl:       Boru(parenBody(NewWord("x"), NewWord("diven"))),
			BarrierPos: BarrierAllForward,
		}},
	}
}

func TestCountIsSharedAcrossRegistries(t *testing.T) {
	type door struct {
		name string
		// program is the near side's program for a far-side depth of n.
		program func(near, far *Registry, n int64) []Value
		// own is the runs the door itself holds beside the near side's top
		// run and the n the far side nests.
		own int
	}
	doors := []door{
		{
			// An unnamed fn value of another registry, applied: the engine's
			// own foreign branch (execFnDefSig).
			name: "a foreign fn value applied",
			program: func(_, far *Registry, n int64) []Value {
				return []Value{NewFunction(divenFn(far, "")), NewInteger(n)}
			},
			own: 1,
		},
		{
			// A named fn installed in another registry, dispatched from this
			// one: the installed handler's foreign arm (core_helpers.go).
			name: "a module fn dispatched by name",
			program: func(_, far *Registry, n int64) []Value {
				fd := divenFn(far, "fardive")
				InstallFnDef(far, "fardive", FnDefInfo{Signatures: fd.Signatures})
				fd.Module = "test:mod"
				return []Value{NewFunction(fd), NewInteger(n)}
			},
			own: 1,
		},
		{
			// A fn value handed to a native word, which calls it back: the
			// callback seam (InvokeCallbackFnAs).
			name: "a callback into its defining registry",
			program: func(near, far *Registry, n int64) []Value {
				fd := divenFn(far, "")
				near.RegisterNativeFunc(NativeFunc{Name: "callfar", Signatures: []Signature{{
					Args: []*Type{TInteger},
					Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
						return InvokeCallbackFn(reg, &fd, &fd.Signatures[0], a)
					}),
					Returns: []*Type{TAny}, BarrierPos: 0,
				}}})
				return []Value{NewInteger(n), NewWord("callfar")}
			},
			own: 1,
		},
	}
	const limit = 6
	for _, d := range doors {
		t.Run(d.name, func(t *testing.T) {
			near, far := nestReg(t), nestReg(t)
			near.SetRunDepthLimit(limit)
			fits := int64(limit - 1 - d.own) // the top run, the door, and n

			out, err := NewTop(near).Run(d.program(near, far, fits))
			if err != nil || renderAll(out) != "0" {
				t.Fatalf("%d runs on the far side under a limit of %d: %v / %v", fits, limit, renderAll(out), err)
			}
			if far.nesting() != near.nesting() {
				t.Fatal("the far registry still counts for itself")
			}
			wantIdle(t, near)

			_, err = NewTop(near).Run(d.program(near, far, fits+1))
			wantRefusal(t, near, err)
		})
	}

	// The callback seam with nowhere to cross: a fn at home joins nothing.
	home, other := nestReg(t), nestReg(t)
	fd := divenFn(home, "")
	if out, err := InvokeCallbackFn(home, &fd, &fd.Signatures[0], []Value{NewInteger(2)}); err != nil || renderAll(out) != "0" {
		t.Fatalf("a callback at home: %v / %v", renderAll(out), err)
	}
	if home.nesting() == other.nesting() {
		t.Fatal("an unrelated registry shares the count")
	}
}
