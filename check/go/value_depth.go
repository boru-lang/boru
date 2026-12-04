package check

import core "github.com/boru-lang/boru/core/go"

// The check pass's walks of a value count their depth.
//
// A value the pass reads is bounded by nothing it can see: a host hands it
// one, a fold (concreteEvalOnce, the kernel's constant folds) builds one by
// running part of the program for real, and a flex container can hold
// itself. Go code that recurses over a value holds a frame for every level,
// and a Go stack overflow is fatal — no recover() catches it, so it ends the
// host's process (NUR535). The kernel's rule is the rule here
// (core/go/value_depth.go, core/go/CLAUDE.md "Walking a value"): every
// recursive walk of a value counts its depth on core.ValueWalk, on the
// kernel's bound (core.MaxValueDepth) and its count of refusals
// (core.ValueDepthRefusals), and stops whole at the bound.
//
// The pass's walkers answer a yes or a no: is there a sentinel in this body,
// a carrier in this tree, a fixed value in this window, a decided
// refinement, a disjoint residual. For a value it could not read to its end
// each answers the careful way — the way that leaves the question to the
// run: a sentinel is there, a carrier is there, the token is not fixed, the
// refinement is undecided, the residual is not provably disjoint. A body's
// span ends at the last position read.
//
// The shape walks (store_shape.go) stop at their own, smaller cap
// (flexShapeMaxDepth).

// checkWalk is one walk's count in this package: the pass's recursive
// walkers of a value are its methods, so each continues the count of the
// walk that reached it, as the kernel's do (never a count started inside
// a walk).
type checkWalk struct{ core.ValueWalk }
