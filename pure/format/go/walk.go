package format

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// The readers and the writers are walks: of a value, or of decoded Go data
// on its way to becoming one. A value is bounded by nothing where it is
// built — a flex container written into itself has no end — and a document
// is as deep as its text, which its parser takes in. Go code that recurses
// over either holds a frame for every level, and a Go stack overflow is
// fatal: no recover() catches it, so it ends the host's process (NUR535).
// The kernel's rule is the rule here (core/go/value_depth.go,
// core/go/CLAUDE.md "Walking a value"): every recursive walk counts its
// depth on core.ValueWalk, on the kernel's bound (core.MaxValueDepth) and
// its count of refusals (core.ValueDepthRefusals), and stops whole at the
// bound. A reader or a writer whose answer the walk is raises the refusal,
// `evaluation_limit`, and none of what it built.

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
func (w *valueWalk) textIn(v core.Value) string {
	if !w.Enter() {
		return ""
	}
	s := w.Text(v)
	w.Leave()
	return s
}

// fromDecoded is decoded Go data's conversion to a value
// (pure.AnyToValueOn) as a step of the walk: the data converts from the
// depth the walk has reached, and a conversion that met the bound stops the
// walk and gives the zero Value.
func (w *valueWalk) fromDecoded(v any) core.Value { return pure.AnyToValueOn(&w.ValueWalk, v) }
