package native

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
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
// the Go data voxgig struct and the serialisers take (valueToAny,
// valueToAnySer), and decoded data back to a value (anyToValue,
// jsonicToValue, tabnasAnyToValue, the reify hydration). A word whose
// answer is the conversion raises the refusal, `evaluation_limit`: every
// StructUtil word, jsonify, read and parse. The form with no error to
// return (ValueToAny) gives one marker for the whole value
// (core.ValueTooDeepText) and counts it, as the kernel's renderers do.

// valueWalk is one walk's count in this package: the recursive walkers of a
// value are its methods, so each continues the count of the walk that
// reached it (never a count started inside a walk).
type valueWalk struct{ core.ValueWalk }

// refused is the walk's refusal for word as an error: nil while it has not
// stopped, and the refusal it carried where a render it made stopped on one
// — a canon body the nesting count refused (core.ValueWalk.Refused, NUR551).
func (w *valueWalk) refused(word string) error { return w.Refused(word) }

// wordErr is err as word's error, wrapped with the word's name — except the
// refusal of a value past the bound, which goes up as it is: the engine
// reads a native's error as a boru error only when it is one unwrapped, and
// the refusal is evaluation_limit, not the word's own failure.
func wordErr(word string, err error) error {
	if core.IsValueTooDeep(err) {
		return err
	}
	return fmt.Errorf("%s: %w", word, err)
}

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
