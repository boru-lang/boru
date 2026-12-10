package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Seam coverage for surface.go's edge arms (design/TEST-SEAMS.10.md),
// moved here from lang/go/native with the surface words.

func TestB3SurfaceHandlerNonMap(t *testing.T) {
	r := opsReg(t)
	// surface with a non-concrete-map argument -> error.
	if _, err := surfaceHandler([]core.Value{core.NewTypeLiteral(core.TMap)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "concrete map") {
		t.Fatalf("surface: expected concrete-map error, got %v", err)
	}
}

func TestB3ExposesShapeNotFnUndefInfo(t *testing.T) {
	r := opsReg(t)
	// A surface whose required shape lacks an FnUndefInfo payload makes
	// exposesHandler report an unknown-shape gap. surfaceHandler itself
	// enforces fnsig shapes, so this defended-against state is built
	// directly (white-box) via SurfaceInfo.
	required := core.NewOrderedMap()
	required.Set("area", core.NewInteger(1))
	surf := core.NewSurfaceType(core.TSurface, &core.SurfaceInfo{Name: "S", Required: required, Conform: map[string]bool{}})
	_, err := exposesHandler([]core.Value{surf, core.NewTypeLiteral(core.TInteger)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "not statically known") {
		t.Fatalf("exposes: expected unknown-shape gap, got %v", err)
	}
}
