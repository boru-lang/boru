package native

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// The language layer's walks of a value count their depth.
//
// A value is bounded by nothing where it is built. A loop wraps one a level
// deeper at every turn, a flex container written into itself has no end,
// and data read in is as deep as its text: a JSON file six megabytes long
// nests three million deep, and its parser takes it in. Go code that
// recurses over such a value — or over Go data on its way to becoming one —
// holds a frame for every level, and a Go stack overflow is fatal: no
// recover() catches it, so it ends the host's process (NUR535). The
// kernel's rule is the rule here (core/go/value_depth.go, core/go/CLAUDE.md
// "Walking a value"): every recursive walk counts its depth on
// core.ValueWalk, on the kernel's bound (core.MaxValueDepth) and its count
// of refusals (core.ValueDepthRefusals), and stops whole at the bound.
//
// The conversions between a value and Go data are such walks: a value to
// the Go data voxgig struct and the serialisers take (pure.ValueToAny,
// valueToAnySer), and decoded data back to a value (anyToValue,
// pure.JsonicToValue, pure.AnyToValue, the reify hydration). The ones a
// host's words share are pure's (pure/go/godata.go); this package's walks
// take them as steps (toAny, fromDecoded). A word whose answer is the
// conversion raises the refusal, `evaluation_limit`: every StructUtil word,
// jsonify, read and parse. The form with no error to return
// (pure.ValueToAny) gives one marker for the whole value
// (core.ValueTooDeepText) and counts it, as the kernel's renderers do.

// valueWalk is one walk's count in this package: the recursive walkers of a
// value are its methods, so each continues the count of the walk that
// reached it (never a count started inside a walk).
type valueWalk struct{ core.ValueWalk }

// refused is the walk's refusal for word as an error: nil while it has not
// stopped, and the refusal it carried where a render it made stopped on one
// — a canon body the nesting count refused (core.ValueWalk.Refused, NUR551).
func (w *valueWalk) refused(word string) error { return w.Refused(word) }

// textIn is the print of v, a value a level below the one the walk is at,
// as a step of the walk (core.ValueWalk.Text): "" — the walk over — past
// the bound.
func (w *valueWalk) textIn(v Value) string {
	if !w.Enter() {
		return ""
	}
	s := w.Text(v)
	w.Leave()
	return s
}

// toAny is v's conversion to Go data (pure.ValueToAnyOn) as a step of the
// walk: v converts from the depth the walk has reached, and a conversion
// that met the bound stops the walk and gives nil.
func (w *valueWalk) toAny(v Value) any { return pure.ValueToAnyOn(&w.ValueWalk, v) }

// toAnyIn is toAny over a value a level down.
func (w *valueWalk) toAnyIn(v Value) any {
	if !w.Enter() {
		return nil
	}
	defer w.Leave()
	return w.toAny(v)
}

// fromDecoded is decoded Go data's conversion to a value
// (pure.AnyToValueOn) as a step of the walk: the data converts from the
// depth the walk has reached, and a conversion that met the bound stops the
// walk and gives the zero Value.
func (w *valueWalk) fromDecoded(v any) Value { return pure.AnyToValueOn(&w.ValueWalk, v) }
