package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The surface words on pure's own registry: `surface` building a surface
// from a map of shapes, and `exposes` checking a type against one — each
// gap it reports, the two kinds of type it takes, and the conformance it
// records. `fnsig`, which spells a shape in boru, is the language layer's;
// a shape is built here as the value it evaluates to (core.NewFnUndef).

// floatShape is `fnsig [[Self] [Float]]`: an operation over the type that
// conforms, answering a Float.
func floatShape() core.Value {
	return core.NewFnUndef(core.FnUndefInfo{Sigs: []core.FnSigSpec{{
		Params:  []core.FnParam{{Type: core.TSelf}},
		Returns: []*core.Type{core.TFloat},
	}}})
}

// shapeSurface is `surface {op: fnsig [[Self] [Float]] …}` over ops.
func shapeSurface(t *testing.T, r *core.Registry, ops ...string) core.Value {
	t.Helper()
	om := core.NewOrderedMap()
	for _, op := range ops {
		om.Set(op, floatShape())
	}
	out, err := surfaceHandler([]core.Value{core.NewMap(om)}, nil, nil, r)
	if err != nil {
		t.Fatalf("surface %v: %v", ops, err)
	}
	return out[0]
}

// areaWord is a word `area` over one type, answering a Float.
func areaWord(over *core.Type) core.NativeFunc {
	return core.NativeFunc{
		Name: "area",
		Signatures: []core.Signature{{
			Args:    []*core.Type{over},
			Returns: []*core.Type{core.TFloat},
			Impl: core.Go(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
				return []core.Value{core.NewFloat(1)}, nil
			}),
			BarrierPos: -1,
		}},
	}
}

// TestSurfaceBuildsFromShapes pins `surface` over a map of shapes: a
// surface requiring each operation, in the map's order, that no type
// exposes yet.
func TestSurfaceBuildsFromShapes(t *testing.T) {
	r := opsReg(t)
	info, err := core.AsSurfaceType(shapeSurface(t, r, "area", "perimeter"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Required.Keys(); len(got) != 2 || got[0] != "area" || got[1] != "perimeter" {
		t.Errorf("the surface requires %v; want area, perimeter", got)
	}
	if len(info.Conform) != 0 {
		t.Errorf("a new surface is exposed by %v; want nothing", info.Conform)
	}
}

// TestExposesChecksEveryOperation pins exposes' verdicts on one type. A
// type with no word for an operation, or whose word has no signature over
// it, is refused, the gap spelled as the shape it needed; a type whose
// word fits is recorded as exposing the surface, and asking again checks
// nothing more.
func TestExposesChecksEveryOperation(t *testing.T) {
	r := opsReg(t)
	tT, tU := slotTypes(t, r)
	surf := shapeSurface(t, r, "area")
	exposes := func() error {
		t.Helper()
		_, err := exposesHandler([]core.Value{surf, valueOf(t, r, "T")}, nil, nil, r)
		return err
	}

	if err := exposes(); err == nil || !strings.Contains(err.Error(), "area: no such word — needs fn [[T] [Float]]") {
		t.Errorf("T with no area word: %v; want the gap with the shape it needs", err)
	}
	r.RegisterNativeFunc(areaWord(tU))
	if err := exposes(); err == nil || !strings.Contains(err.Error(), "area: no signature satisfies fn [[T] [Float]]") {
		t.Errorf("T with an area over U only: %v; want the unsatisfied shape", err)
	}

	r.RegisterNativeFunc(areaWord(tT))
	if err := exposes(); err != nil {
		t.Fatalf("T with an area over T: %v", err)
	}
	info, _ := core.AsSurfaceType(surf)
	if !info.Conform[core.IDOf(core.NodeOf(tT))] || len(info.Conform) != 1 {
		t.Errorf("the surface records %v; want T alone", info.Conform)
	}
	if err := exposes(); err != nil || len(info.Conform) != 1 {
		t.Errorf("asking again: %v, %d exposer(s); want nothing new", err, len(info.Conform))
	}
}

// TestExposesReadsItsSides pins what each side of exposes may be. The
// surface side is read through a name, and anything but a surface is
// refused. The type side is a class, read through its content to its
// node, or a refined type, which is its own node; a plain value is
// refused.
func TestExposesReadsItsSides(t *testing.T) {
	r := opsReg(t)
	r.RegisterNativeFunc(areaWord(core.TAny))
	defType(t, r, "T", "refine Integer")
	pType := defType(t, r, "P", "class {a:Integer}")
	if err := core.InstallType(r, "Shape", shapeSurface(t, r, "area")); err != nil {
		t.Fatal(err)
	}
	shape := valueOf(t, r, "Shape")
	exposes := func(surf, cand core.Value) error {
		_, err := exposesHandler([]core.Value{surf, cand}, nil, nil, r)
		return err
	}

	pContent, ok := core.TypeContentOf(valueOf(t, r, "P"))
	if !ok || !core.IsClassType(&pContent) {
		t.Fatalf("P's content is %v; want its class", pContent)
	}
	for name, cand := range map[string]core.Value{"P's class": pContent, "T": valueOf(t, r, "T")} {
		if err := exposes(shape, cand); err != nil {
			t.Errorf("%s exposes Shape: %v", name, err)
		}
	}
	body, _ := core.TypeContentOf(shape)
	info, _ := core.AsSurfaceType(body)
	if !info.Conform[core.IDOf(core.NodeOf(pType))] || len(info.Conform) != 2 {
		t.Errorf("Shape records %v; want P's node and T's", info.Conform)
	}

	if err := exposes(core.NewTypeLiteral(core.TInteger), valueOf(t, r, "T")); err == nil ||
		!strings.Contains(err.Error(), "right side must be a surface type, got Integer") {
		t.Errorf("an Integer as the surface: %v; want the refusal", err)
	}
	if err := exposes(shape, core.NewInteger(5)); err == nil ||
		!strings.Contains(err.Error(), "left side must be a named type (a class or refined type), got 5") {
		t.Errorf("a plain value as the type: %v; want the refusal", err)
	}
}

// TestRenderSpecOmitsUntypedPositions pins RenderSpec's spelling: each
// typed position by its type's name, and a position with no type left
// out rather than spelled as nothing.
func TestRenderSpecOmitsUntypedPositions(t *testing.T) {
	spec := core.FnSigSpec{
		Params:  []core.FnParam{{Type: core.TInteger}, {}, {Type: core.TString}},
		Returns: []*core.Type{nil, core.TFloat},
	}
	if got := RenderSpec(spec); got != "fn [[Integer String] [Float]]" {
		t.Errorf("RenderSpec = %q; want fn [[Integer String] [Float]]", got)
	}
	if got := RenderSpec(core.FnSigSpec{}); got != "fn [[] []]" {
		t.Errorf("RenderSpec of no positions = %q; want fn [[] []]", got)
	}
}
