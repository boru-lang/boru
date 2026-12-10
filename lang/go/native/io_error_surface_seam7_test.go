package native

import (
	"strings"
	"testing"
)

// Seam-7 coverage for io_stream.go and native_surface.go edge arms
// (design/TEST-SEAMS.10.md). The Error words' arms are pure's
// (pure/go/raise_test.go).

func TestB3IsStreamAtomNonAtom(t *testing.T) {
	// Non-atom value -> not a stream (AsConcreteAtom declines).
	if isStreamAtom(NewInteger(1)) {
		t.Fatal("integer must not be a stream atom")
	}
	// Positive pair: a stream-named atom is recognised.
	if !isStreamAtom(NewAtom("stdin")) {
		t.Fatal("stdin atom must be a stream atom")
	}
	if isStreamAtom(NewAtom("notastream")) {
		t.Fatal("unknown atom name must not be a stream atom")
	}
}

func TestB3SurfaceHandlerNonMap(t *testing.T) {
	r := seam5Reg(t)
	// surface with a non-concrete-map argument -> error.
	if _, err := surfaceHandler([]Value{NewTypeLiteral(TMap)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "concrete map") {
		t.Fatalf("surface: expected concrete-map error, got %v", err)
	}
}

func TestB3ExposesShapeNotFnUndefInfo(t *testing.T) {
	r := seam5Reg(t)
	// A surface whose required shape lacks an FnUndefInfo payload makes
	// exposesHandler report an unknown-shape gap. surfaceHandler itself
	// enforces fnsig shapes, so this defended-against state is built
	// directly (white-box) via SurfaceInfo.
	required := NewOrderedMap()
	required.Set("area", NewInteger(1))
	surf := NewSurfaceType(TSurface, &SurfaceInfo{Name: "S", Required: required, Conform: map[string]bool{}})
	_, err := exposesHandler([]Value{surf, NewTypeLiteral(TInteger)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "not statically known") {
		t.Fatalf("exposes: expected unknown-shape gap, got %v", err)
	}
}
