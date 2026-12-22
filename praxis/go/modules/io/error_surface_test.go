package io

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Seam-7 coverage for stream.go's edge arms (design/TEST-SEAMS.10.md).
// The Error words' arms are pure's (pure/go/raise_test.go), and so are
// the surface words' (pure/go/surface_test.go).

func TestB3IsStreamAtomNonAtom(t *testing.T) {
	// Non-atom value -> not a stream (AsConcreteAtom declines).
	if isStreamAtom(core.NewInteger(1)) {
		t.Fatal("integer must not be a stream atom")
	}
	// Positive pair: a stream-named atom is recognised.
	if !isStreamAtom(core.NewAtom("stdin")) {
		t.Fatal("stdin atom must be a stream atom")
	}
	if isStreamAtom(core.NewAtom("notastream")) {
		t.Fatal("unknown atom name must not be a stream atom")
	}
}
