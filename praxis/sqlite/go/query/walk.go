package query

import core "github.com/boru-lang/boru/core/go"

// valueWalk is one walk's count in this package: the recursive walkers of
// a clause are its methods, so each continues the count of the walk that
// reached it, on the kernel's bound (core.MaxValueDepth), and stops whole
// at the bound (core/go/CLAUDE.md "Walking a value").
type valueWalk struct{ core.ValueWalk }

// refused is the walk's refusal for word as an error: nil while it has not
// stopped.
func (w *valueWalk) refused(word string) error { return w.Refused(word) }
