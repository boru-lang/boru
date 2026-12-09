package core

import (
	"context"
	"math/bits"
	"sync/atomic"
)

// Evaluation that nests holds the host's stack, and a level of it that is a
// run holds memory besides.
//
// The step loop is a loop: a function that calls itself runs as frames on
// the tape, and costs the Go stack nothing. Four constructs are evaluated
// by a Go call made from inside the Go call that is stepping whatever holds
// them, so each nests on the Go stack as deep as the program nests it:
//
//   - a nested RUN — a body a word runs for itself on a sub-engine: `do`, an
//     `error` handler, a `=>` callback, a predicate, a `behave` hook
//     (Engine.run);
//   - a sealed REGION — the elements of a list or map literal, a map member,
//     an interpolation hole, stepped where the literal stands (evalSealed);
//   - an argument GROUP — a paren group a waiting word evaluates
//     (evalParenGroupAt);
//   - a group's RE-RUN — at a group's close the tokens it holds are run
//     again once its waiting calls complete, and the close of a frame one
//     of them spliced is stepped from inside that close, re-running the
//     frame's tokens the same way (stepCloseParen): a body that is a
//     usurped call completing at its frame's end nests one a call.
//
// None of the limits a run already has sees that nesting. A step budget is a
// scope's own, and so is a sub-engine's tape: a function that calls itself
// inside `do` spends a few steps a level and fills no tape, and the Go stack
// grew to the runtime's ceiling. Passing that ceiling is a fatal error no
// recover catches — the process is gone, and the host with it (NUR528). One
// that calls itself through a `=>` callback went another way first: each
// level is an engine, and the process was out of memory with its stack a
// fraction full.
//
// So nesting is counted, twice over. The STACK the four constructs hold is
// estimated in bytes: each is charged, as it is entered, what one level of
// it was measured to hold. Bytes, because the stack is the thing that runs
// out, the constructs cost different amounts, and a program mixes them. And
// the RUNS in progress are counted as a number (DefaultRunDepthLimit),
// because the larger part of what a run holds is not on the stack at all.
// The entry that would pass either limit is refused with evaluation_limit,
// as any other bound is.
//
// The measure (linux/amd64, Go 1.27, bytes of Go stack for one more level):
//
//	nested run         2952–5512  (`do` 2968, an `error` handler 2952, a
//	                              `case` predicate 3592, a `behave` compare
//	                              hook 4328, a `filter` callback 4744, a `=>`
//	                              over a map 4776, a `walk` callback 5512)
//	sealed region      1288–3208  (an interpolation hole 1288, a list literal
//	                              2912, a map member 3208)
//	argument group     1960
//	group re-run        925
//
// The charges are those rounded up to a power of two. The stack limit is a
// quarter of the stack the Go runtime gives a goroutine — 1 GB where an int
// is 64 bits, 250 MB where it is 32 — and the runtime grows a stack by
// doubling, so the stack it can actually reach is the largest power of two
// under its ceiling: 512 MiB and 128 MiB. Half of that is left for what is
// not counted — the frames of a build the charges were not measured on, and
// Go code that recurses on its own account between two counted levels.
//
// The refusal is ONE error, and an ordinary one. It is raised under
// everything that nested, and every word on the way out would put its own
// name before it; the count knows its refusal again, and the engine hands it
// on as it was raised (refusalIn). A `do` on the way traps it as it traps
// any error — which bounds what a program holds, not how long it runs: a
// function that calls itself twice a level, each call under a trap, is
// refused at the bottom of every path and goes on to the next. That is a
// matter of steps: they are bounded a scope at a time, and, where the host
// bounds a run, for the whole run (runMeter), past which no trap goes on.
//
// What the count does NOT bound:
//
//   - A Go function that walks a VALUE recursively — printing it, comparing
//     it — holds a frame for every level the value nests, and no evaluation
//     is entered on the way down. A value nested deeply enough, or one that
//     holds itself, is its own way to the runtime's ceiling (NUR535).
//   - BREADTH. The count is of what is nested, one inside another, on one
//     stack. A word that waits for several bodies at once — `await` and its
//     branches — runs each on a goroutine and a count of its own, nested
//     in the waiting call's (ForkNested): every branch is within the
//     limit, and a function that awaits two calls to itself has 2^n of
//     them alive n levels down. How many are alive at once is not counted
//     here.
//
// A level that holds far more than a run has a bound of its own besides. A
// sandbox is a registry and a file import a module, each some tens of times
// an engine: they are runs, and counted, and a program that nested them
// without end was out of memory long before it was ten thousand deep
// (NUR536, NUR537). What a file is and what a policy allows are the
// language layer's to say; which imports and how many sandboxes are in
// progress ON THIS STACK is the count's to know, and it keeps both for that
// layer (nesting_levels.go).
const (
	rerunStackCost  = 1 << 10
	groupStackCost  = 2 << 10
	regionStackCost = 4 << 10
	runStackCost    = 8 << 10
)

// DefaultEvalStackLimit is the stack, in bytes, the evaluations nested at
// one moment may be estimated to hold before the next is refused: 256 MiB
// where an int is 64 bits and 64 MiB where it is 32. At the charges above
// that is 65536 sealed regions, 131072 argument groups or 262144 re-runs on
// a 64-bit host —
// a function that calls itself from another word's argument (`n mul (fact (n
// sub 1))`) meets the tape's own ceiling first, as it did before the count —
// and a quarter of each on a 32-bit one.
var DefaultEvalStackLimit = evalStackLimitFor(bits.UintSize)

// evalStackLimitFor is DefaultEvalStackLimit for a host whose int has the
// given number of bits.
func evalStackLimitFor(intBits int) int {
	if intBits < 64 {
		return 64 << 20
	}
	return 256 << 20
}

// DefaultRunDepthLimit is the number of runs that may be in progress at
// once, the outermost among them. A nested run is counted twice over
// because it holds two things. Its stack is in the estimate above; but a
// run also holds an ENGINE — a tape, a context layer, its scratch — and
// that is the larger cost by far: measured at 36 KB of heap a level through
// `do` and 46 KB through a `filter` callback, where the stack is 3 to 5. A
// function that called itself through a `=>` callback ended the process the
// other way, out of memory at some gigabytes, long before its stack was
// full. Ten thousand is the depth the parser gives source nesting and the
// host bridge gives Go data, for the same reason: far past any program that
// means it, and reached in under a second with a few hundred megabytes.
const DefaultRunDepthLimit = 10000

// evalStack is the count: the stack estimated to be held now and the runs
// in progress, each with the limit it is refused at. It belongs to a
// GOROUTINE's stack, not to a registry: a registry holds it by pointer, and
// every registry whose evaluations run nested inside another's — a
// module's, entered from its importer through a function value — is made to
// hold the same one (Registry.NestUnder), so a recursion that crosses
// registries is counted as one. A concurrent fork runs on a goroutine of its
// own and takes a count of its own: a fresh one where it outlives the call
// that made it (ForkConcurrent), and one nested in its maker's for as long
// as the maker waits for it (ForkNested).
type evalStack struct {
	held, limit   int // estimated Go stack, bytes
	runs, maxRuns int
	// refused is the refusal the count last gave, from the run it was given
	// in until the count's next outermost run begins: what lets the way out
	// know it again (refusalIn), and code the last run handed it to
	// (NestingRefusal).
	refused *BoruError
	// imports are the file imports in progress, outermost first, and
	// sandboxes is how many sandboxes are, one inside another. The language
	// layer enters and leaves them and owns their limits
	// (nesting_levels.go).
	imports   []string
	sandboxes int
	// under is what this count's fork is nested in — what was in progress
	// on the stack of the goroutine that made the fork, for as long as that
	// goroutine waits for it (ForkNested). Nil for every other count.
	under *nestedUnder
	// maxSteps is the steps a run may take (Registry.SetRunStepLimit), 0
	// for no limit. meter counts the steps of the run in progress on the
	// count, nil between runs or with no limit; meterFixed marks a fork's
	// count, whose meter is its maker's run's and outlasts the fork's own
	// runs (run_meter.go). The meter is read from other goroutines — a
	// fork's engines charge it — so it is held atomically.
	maxSteps   int
	meter      atomic.Pointer[runMeter]
	meterFixed bool
}

// newEvalStack returns an empty count under the given limits.
func newEvalStack(stackLimit, runLimit int) *evalStack {
	return &evalStack{limit: stackLimit, maxRuns: runLimit}
}

// enter charges cost for one more sealed region or argument group and
// reports whether it fits; a refused entry is not charged. Pair every true
// with a leave.
func (s *evalStack) enter(cost int) bool {
	if s.held+cost > s.limit {
		return false
	}
	s.held += cost
	return true
}

// leave gives back what the matching enter charged.
func (s *evalStack) leave(cost int) { s.held -= cost }

// enterRun counts one more run and charges its stack, and reports whether
// both fit; a refused run is neither counted nor charged. Pair every true
// with a leaveRun. An outermost run forgets the refusal an earlier one
// left: it has nothing left to travel through, and an error the program
// raises again is its own. It starts the run's meter, too, when metered —
// a run of the program, not a check pass the host runs — and a limit is
// set, or when ctx, the outermost run's context, can end (startMeter).
func (s *evalStack) enterRun(metered bool, ctx context.Context) bool {
	if s.runs+s.runsUnder() >= s.maxRuns || !s.enter(runStackCost) {
		return false
	}
	if s.runs == 0 {
		s.refused = nil
		s.startMeter(metered, ctx)
	}
	s.runs++
	return true
}

// leaveRun gives back what the matching enterRun took. The last run out
// keeps the refusal it ends with, for the code it hands the error to: a
// Behavior that ran a body as that run, and must tell the refusal from the
// body's own failure (NestingRefusal). It ends the run's meter.
func (s *evalStack) leaveRun() {
	s.runs--
	s.leave(runStackCost)
	if s.runs == 0 {
		s.endMeter()
	}
}

// refusalIn is the count's own refusal when err is it, or wraps it, and nil
// for every other error.
//
// A refusal is met at the bottom of everything that nested, and travels out
// through all of it. Each body-running word on the way attributes the error
// it is handed to itself — `filter: callback error: …`, `each: key "a": …` —
// which for an error of the body is the trail to it, and for this one is
// the same few words once a level: ten thousand of them before the message,
// and every wrapped error on the chain kept alive by the one around it,
// which measured in gigabytes. Nor do they say anything: the error is not
// about the element a body was given, it is about how deep the bodies go.
// So the engine a wrapped refusal comes back to takes the refusal out of
// its wrapping (execMatch) and attributes it to no loop (wrapLoopFault),
// and what leaves the run is the one error, with the position of the word
// that asked for the evaluation refused.
//
// It is known by identity, not by its code: an evaluation_limit of another
// origin — a run out of steps — is an ordinary error of its body.
func (s *evalStack) refusalIn(err error) *BoruError {
	for s.refused != nil && err != nil {
		if be, ok := err.(*BoruError); ok && be == s.refused {
			return be
		}
		w, ok := err.(interface{ Unwrap() error })
		if !ok {
			return nil
		}
		err = w.Unwrap()
	}
	return nil
}

// NestingRefusal is the refusal of r's nesting count when err is it, or
// wraps it, and nil for every other error — refusalIn, for code above this
// package that runs a body on r and must tell the count's refusal from the
// body's own failure: a Behavior that renders a value by running a body
// hands the refusal up, where it shows a failure as text (StrictFormatter,
// NUR551). It is known by identity, from the run that gave it until the
// count's next outermost run begins: the body may have been that outermost
// run — a value rendered from outside any run — and its refusal is still
// the count's when the body's run hands it back. It reads r and writes
// nothing; a nil registry, or one that has not counted, has no refusal.
func (r *Registry) NestingRefusal(err error) *BoruError {
	if r == nil || r.evalStack == nil {
		return nil
	}
	return r.evalStack.refusalIn(err)
}

// unwrapped is err, or the count's refusal when err wraps it.
func (s *evalStack) unwrapped(err error) error {
	if refusal := s.refusalIn(err); refusal != nil {
		return refusal
	}
	return err
}

// nesting is r's count, made on first use under the default limits: a
// registry is not required to have come from NewRegistry. Making it is a
// WRITE to r, so this is for the goroutine that runs r — an evaluation, a
// setter. What only reads r asks nestingLimits.
func (r *Registry) nesting() *evalStack {
	if r.evalStack == nil {
		r.evalStack = newEvalStack(DefaultEvalStackLimit, DefaultRunDepthLimit)
	}
	return r.evalStack
}

// nestingLimits reads r's two limits and writes nothing: a registry that
// has not counted yet is under the defaults. ForkConcurrent reads the
// parent's limits through it, because a registry may be forked from several
// goroutines at once and a fork only reads its parent.
func (r *Registry) nestingLimits() (stack, runs int) {
	if s := r.evalStack; s != nil {
		return s.limit, s.maxRuns
	}
	return DefaultEvalStackLimit, DefaultRunDepthLimit
}

// EvalStackLimit is the limit r's nested evaluations are counted against,
// in bytes of estimated Go stack (DefaultEvalStackLimit unless a host set
// another).
func (r *Registry) EvalStackLimit() int {
	stack, _ := r.nestingLimits()
	return stack
}

// SetEvalStackLimit sets that limit. It is the count's, so it holds for
// every registry that nests under r or that r nests under.
func (r *Registry) SetEvalStackLimit(bytes int) { r.nesting().limit = bytes }

// RunDepthLimit is the number of runs r may have in progress at once, the
// outermost included (DefaultRunDepthLimit unless a host set another).
func (r *Registry) RunDepthLimit() int {
	_, runs := r.nestingLimits()
	return runs
}

// SetRunDepthLimit sets that number, for the count as SetEvalStackLimit
// does. Below 1 it refuses every run, the first included.
func (r *Registry) SetRunDepthLimit(runs int) { r.nesting().maxRuns = runs }

// EvalNesting reports what r's count holds now — the estimated stack in
// bytes and the runs in progress, those r is nested in among them where r
// is a fork its maker waits for. Both are zero between runs, whatever was
// refused on the way. Like the two limits, it is read without making the
// count.
func (r *Registry) EvalNesting() (stack, runs int) {
	if s := r.evalStack; s != nil {
		return s.held, s.runs + s.runsUnder()
	}
	return 0, 0
}

// NestUnder makes r count its nested evaluations where caller counts its
// own. It is for a registry whose code runs inside one of caller's handlers
// — on caller's goroutine, further down the same stack: the registry of a
// module caller imports, of a sandbox it runs. The limits that hold from
// then on are caller's. It is a no-op for two registries that already share
// a count, and must not be used to join two registries that run on
// different goroutines. (A module's registry is itself run from whichever
// goroutine calls into it, NUR538: the count follows the call, as the rest
// of that registry's state does.)
func (r *Registry) NestUnder(caller *Registry) {
	r.evalStack = caller.nesting()
}

// refuse is the error for an evaluation the count has no room for, recorded
// as the count's refusal while there is a run for it to travel out through.
// pos is where the refused evaluation stands when the engine knows it (a
// literal, a group); a nested run is refused before it has a program, and
// takes the position of the word that asked for it as the error passes that
// word's engine (stampErrPos).
func (s *evalStack) refuse(e *Engine, pos SrcPos) *BoruError {
	refusal := makeBoruErrorAt("evaluation_limit",
		"evaluation nested too deeply — a body, a literal or an argument group inside another, past what the host gives it (unbounded recursion?)",
		"", e.effectiveSource(),
		"check for a recursion that never ends; one that does end, but deeply, can loop instead, or make the call to itself the last step of its body",
		pos)
	if s.runs > 0 {
		s.refused = refusal
	}
	return refusal
}
