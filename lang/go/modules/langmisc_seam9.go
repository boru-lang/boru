package modules

import (
	randmod "github.com/boru-lang/boru/praxis/go/modules/rand"
	"github.com/boru-lang/boru/praxis/go/stackform"
)

// Test seams for wave-9 coverage (design/TEST-SEAMS.10.md). Each var defaults
// to the real implementation and is swapped only by *_seam9_test.go (with a
// t.Cleanup restore, never in parallel) to drive an otherwise-unreachable
// error arm — the PBT shrink machinery's rand-instance / registry builders and
// StackForm evaluator whose failures never occur on well-formed input. (The
// boru:test body's parse and run arms are praxis/go/bodymod's, tested there.)
// W9-prefixed to avoid collision with the shared seams.go and the other
// coverage agents' identifiers.
var (
	// w9BuildSeededRandInstance seams boru:rand's seeded instance
	// (randmod.Instance) for the PBT per-iteration and gen-program-shrink
	// rand-map builders (runCheckProp, shrinkFailingProgram). The builder only
	// fails on an internal registry-construction error the built-in rand
	// natives never produce.
	w9BuildSeededRandInstance = randmod.Instance

	// w9BuildSeededRandRegistry seams BuildSeededRandRegistry (rand_host.go)
	// for the gen-program shrinker's per-candidate eval registry
	// (shrinkFailingProgram).
	w9BuildSeededRandRegistry = BuildSeededRandRegistry

	// w9StackformEval seams stackform.Eval for the shrinker's candidate /
	// materialise evaluations (test.go:932 / 976 / 1026 / 1062). A
	// PushLit-shaped form never fails to evaluate.
	w9StackformEval = stackform.Eval
)
