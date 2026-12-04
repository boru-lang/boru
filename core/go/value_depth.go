package core

import (
	"errors"
	"strconv"
	"sync/atomic"
)

// The depth of a value, and the Go code that walks one.
//
// What nests is bounded where it is taken in or run: source by the parser,
// a host's data by the bridge (gobridge.go), evaluation by the nesting count
// (evalstack.go). A VALUE is bounded by neither. A program wraps one a level
// deeper at every turn of a loop (`def x [x]`), and a flex container is
// written in place, so it can be made to hold itself (`m set 'self' m`). The
// Go functions that walk a value — the renderers, deep equality, the total
// order, the copiers, the unifier, the conversions — hold a frame for every
// level, and nothing counted them: past a million levels, or at once for a
// value that holds itself, the Go stack ended. A stack overflow is fatal. No
// recover() catches it, so it ended the host's process (NUR535).
//
// So a walk counts its depth and stops at MaxValueDepth — the bound the
// parser sets on source and the bridge on Go data, far above any value a
// program means to build and far below the overflow. A value that holds
// itself is met the same way: it is one that never ends, and the walk stops
// where a value that deep would stop it.
//
// The walks that count are the ones in this package that a value is handed
// to as DATA: the renderers (Value.String, canon, print, the Go-payload
// printer, the trace's display), the equalities and the total order, the
// flex and node copiers, the deep clone and the copy of a default
// (CloneValue, FreshenDefault), ToNative, the type test — and the unifier,
// which walks a value against a type, or two of either, on one count
// (unifyChain, unify.go). So do the walks of what a program can hand a fn as
// code or as a pattern, both of which it can compute: a body's words and
// local defs (fn_capture.go) and a signature's record pattern
// (ResolveSigRecordFields, ResolveSigChildParam). So do the other recursive
// walkers in this package that three audits of its call graph found — the
// tests over a default or a const, the type-parameter substitution, a
// macro's binders and its expansion, a chain of macros each naming the
// next, the flattening of a union, a union's alternatives in dispatch, the
// stamp of a loaded program's atoms, the search for a position, the test of
// a predicate's body for purity — or they are bounded by what reaches them,
// and say so; a chain (a type's parents, a Behavior's wrappers, a
// placeholder's bounds, the call graph) is read by a loop. So do the check
// pass's walks, on the count this package exports for the code above it
// (ValueWalk). The walkers of the layers above do not count yet; NUR535
// lists them and stays open until they do.
//
// A walk reads a value once at each level. One that asks two questions of
// the same value, where the answer to one is to ask the other, reads it
// twice at every level, and a value n levels deep 2^n times: the test for
// an inert constant did, over a union nested in unions (constOrBodyIn).
//
// A walk that stops, stops WHOLE. Carrying on past the limit — one marker
// per refused value — would walk a value that holds itself twice
// (`m set 'a' m`, `m set 'b' m`) for 2^MaxValueDepth steps. What the caller
// gets is the refusal of the value it handed in:
//
//   - where there is an error to return, an `evaluation_limit` error
//     (ValueTooDeep): the Strict form of a renderer, a comparison, a copy;
//   - where there is none — Value.String, CanonValue, a comparison that
//     answers with an int — a defined answer that says nothing about the
//     value: one marker for the whole of it (valueTooDeepText), false for an
//     equality, and each such walk is counted (ValueDepthRefusals).
//
// A word whose answer would depend on the walk uses the form that returns
// the error. An answer made up at the limit is not the program's: the marker
// is one text for every value past the limit, so a string, a key or an
// identity built from it would be built from no value's own text. The
// forms with no error are for where the text is only shown — a result on a
// terminal, a value quoted in a message, a log line.
//
// What the bound costs. A walk to the bound holds MaxValueDepth frames of
// Go stack: measured (Go 1.27, amd64) the type test needs under 2 MB, the
// copiers and the bridge under 8 MB, and the renderers and deep equality of
// a map — the deepest frames — between 8 and 16 MB. Go grows a goroutine's
// stack to 1 GB on a 64-bit platform and 250 MB on a 32-bit one before it
// gives up, so the bound sits well inside both. A host that lowers that
// ceiling (debug.SetMaxStack) below 16 MB brings the overflow back for a
// value at the bound, and should leave it be.

// MaxValueDepth is the deepest a value may sit, counted in the containers
// it is inside, for the Go code that walks it: a value inside more than
// this many lists, maps, instances and elements is refused where a word
// would have to walk down to it.
const MaxValueDepth = 10000

// valueDepthRefusals counts the walks that stopped at MaxValueDepth.
var valueDepthRefusals atomic.Uint64

// ValueDepthRefusals is the number of walks, in this process, that met a
// value nested past MaxValueDepth and stopped. It only grows. A walk with an
// error to return has returned one; this is how the others can be seen — by
// a host that wants to know its programs build such values, and by the test
// that holds every word to raising rather than answering over one.
func ValueDepthRefusals() uint64 { return valueDepthRefusals.Load() }

// valueTooDeepDetail is the refusal in words. It names no cause: a value
// nests this deep when it is built or read in that deep — a document a
// decoder took in, data a loop wrapped a level at a time — as well as when
// a flex container is written into itself.
var valueTooDeepDetail = "the value nests deeper than " + strconv.Itoa(MaxValueDepth) + " levels"

// valueTooDeepText stands for a whole value in the output of a walk that has
// no error to return.
var valueTooDeepText = "<a value nested deeper than " + strconv.Itoa(MaxValueDepth) + " levels>"

// ValueTooDeepText is the marker a renderer with no error to return gives
// for a value nested past MaxValueDepth — the whole of its output for that
// value (Value.String, CanonValue, FormatForPrint).
func ValueTooDeepText() string { return valueTooDeepText }

// ValueTooDeep is the refusal of a value nested past MaxValueDepth, as the
// error a walk returns: `evaluation_limit`, the code of every limit a run
// meets. word is the word that was walking, for the message.
func ValueTooDeep(word string) *BoruError {
	return &BoruError{
		Code:   "evaluation_limit",
		Detail: valueTooDeepDetail,
		Src:    word,
		Hint:   "a value nests this deep when it is built or read in this deep, or when a flex list or map is written into itself, which has no end; no word can print, compare or copy it",
	}
}

// IsValueTooDeep reports whether err is the refusal ValueTooDeep makes, or
// wraps it.
func IsValueTooDeep(err error) bool {
	var be *BoruError
	return errors.As(err, &be) && be.Code == "evaluation_limit" && be.Detail == valueTooDeepDetail
}

// depthWalk is one walk's count: the containers it is inside, and whether
// it has stopped. Every recursive walk of a value carries one, by pointer,
// from the value it was handed down to each value inside it:
//
//	if !w.enter() { return … }   // v is past the limit, or the walk is over
//	… walk what v holds …
//	w.leave()
//
// enter is taken for a value INSIDE another — the value a walk starts on is
// at depth 0 and is not counted. Once the limit is met the walk is over:
// every later enter fails at once, so the walk unwinds in the time it took
// to get there, whatever the value's shape.
type depthWalk struct {
	depth int
	over  bool
}

// enter counts one level down. It is false — and the walk is over — when
// that level is past MaxValueDepth, and false at once for a walk already
// over.
func (w *depthWalk) enter() bool {
	if w.over {
		return false
	}
	if w.depth >= MaxValueDepth {
		w.over = true
		valueDepthRefusals.Add(1)
		return false
	}
	w.depth++
	return true
}

// leave ends the level a successful enter began.
func (w *depthWalk) leave() { w.depth-- }

// stop ends the walk on a refusal another walk met and counted: a renderer
// the walk called for a key, which stopped at the limit itself.
func (w *depthWalk) stop() { w.over = true }

// refused is the walk's refusal as an error: nil while it has not stopped.
func (w *depthWalk) refused(word string) error {
	if w.over {
		return ValueTooDeep(word)
	}
	return nil
}

// ValueWalk is a walk's count for the code above this package — the check
// pass, the language layer — so that its recursive walkers of a value stop
// on the same bound as the kernel's, and are counted in ValueDepthRefusals
// the same way. The zero value is a walk at the value it starts on. Carry it
// by pointer from that value down to each value inside it:
//
//	if !w.Enter() { return … }   // past the limit, or the walk is over
//	… walk what v holds …
//	w.Leave()
//
// A walk that answers a yes or a no answers the careful way for a value it
// could not read to its end, as the kernel's do.
type ValueWalk struct{ w depthWalk }

// Enter counts one level down. It is false — and the walk is over — when
// that level is past MaxValueDepth, and false at once for a walk already
// over.
func (w *ValueWalk) Enter() bool { return w.w.enter() }

// Leave ends the level a successful Enter began.
func (w *ValueWalk) Leave() { w.w.leave() }

// Over reports whether the walk has stopped at MaxValueDepth.
func (w *ValueWalk) Over() bool { return w.w.over }

// Text is v's print (Value.String) as a step of the walk: rendered from the
// depth the walk has reached (renderWithin), so a walk that falls to a
// value's print — a conversion with no other spelling for it — holds the
// two to one bound, as the bridge's conversion does (toNativeText). A render
// that stopped at MaxValueDepth stops the walk with it, counted once, and
// the text is "". A walk that is over renders nothing, and the text is "".
func (w *ValueWalk) Text(v Value) string { return w.rendered((*render).strBody, v) }

// ValToString is ValToString(v) as a step of the walk, as Text is v's
// print: a scalar's own text, and any other value rendered as Text renders
// it.
func (w *ValueWalk) ValToString(v Value) string { return w.rendered((*render).textBody, v) }

// Canon is v's canonical text (CanonValue) as a step of the walk, as Text
// is v's print.
func (w *ValueWalk) Canon(v Value) string { return w.rendered((*render).canonBody, v) }

// ToNative is v as plain Go data (ToNative) as a step of the walk, as Text
// is v's print: converted from the depth the walk has reached, so a walk
// above this package that hands a value inside to the bridge holds one
// bound. A conversion that stopped at MaxValueDepth stops the walk with it,
// counted once, and gives nil; a walk that is over converts nothing.
func (w *ValueWalk) ToNative(v Value) any {
	if w.w.over {
		return nil
	}
	out := toNative(&w.w, v)
	if w.w.over {
		return nil
	}
	return out
}

// rendered is v as body renders it, from the depth the walk has reached.
func (w *ValueWalk) rendered(body func(*render, Value) string, v Value) string {
	if w.w.over {
		return ""
	}
	r := renderWithin(&w.w)
	s := body(&r, v)
	if r.over {
		w.w.stop()
		return ""
	}
	return s
}

// valueWalk is a ValueWalk at the depth w has reached, handed to a Behavior
// from outside the kernel that renders or orders what a value holds on w's
// count (WalkFormatter, WalkComparer, the Micron render bridge). carry
// brings back where it stopped.
func (w *depthWalk) valueWalk() ValueWalk { return ValueWalk{w: depthWalk{depth: w.depth}} }

// carry stops w where vw, a ValueWalk w handed out, stopped at the bound —
// the refusal counted once, by vw — and reports whether it did.
func (w *depthWalk) carry(vw *ValueWalk) bool {
	if vw.w.over {
		w.stop()
		return true
	}
	return false
}
