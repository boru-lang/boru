package test

import (
	randmod "github.com/boru-lang/boru/praxis/go/modules/rand"
	"github.com/boru-lang/boru/praxis/go/stackform"
)

// Test seams (design/TEST-SEAMS.10.md). Each var defaults to the real
// implementation and is swapped only by this package's tests (with a
// t.Cleanup restore, never in parallel) to drive an error arm well-formed
// input never reaches. The registry the gen-program shrinker replays on
// needs none: it is a parameter (seededRegistry), which a test passes.
var (
	// seededRandInstance seams boru:rand's seeded instance
	// (randmod.Instance) for the property runner's per-iteration rand map
	// and the gen-program shrinker's (runCheckProp, shrinkFailingProgram).
	// It fails only on an internal registry-construction error the
	// built-in rand natives never produce.
	seededRandInstance = randmod.Instance

	// stackformEval seams stackform.Eval for the shrinkers' candidate and
	// materialising evaluations (shrinkFailingProgram,
	// shrinkFailingInput). A PushLit-shaped form never fails to evaluate.
	stackformEval = stackform.Eval
)
