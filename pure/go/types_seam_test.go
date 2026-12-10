package pure

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// W9_nativeB — coverage for native_type.go type-construction / algebra /
// membership arms (refine, is, base, tany/tall folds, makeOptionalType).
// See design/TEST-SEAMS.10.md.

// --- refinePlain: an Ideal with no Construct ---

func TestW9RefinePlainKindNotConstructable(t *testing.T) {
	r := opsReg(t)
	// The Resource Ideal has an Instantiate but no Construct, so `refine
	// Resource {…}` reaches the "cannot be constructed with refine" arm.
	// The Resource schema is the content layer's; this is one like it.
	res := core.NewResourceType(core.TResource, core.ResourceTypeInfo{
		Fields: core.NewOrderedMap(),
		ID:     core.BuiltinIDForPath("Ideal/Resource"),
		Name:   core.TResource.String(),
	})
	if _, err := refinePlain(res, core.NewMap(core.NewOrderedMap()), r); err == nil {
		t.Fatal("refine Resource must reject (kind not constructable)")
	}
}

// --- isHandler: a carrier `is Type` is false ---

func TestW9IsHandlerCarrierIsType(t *testing.T) {
	r := opsReg(t)
	// args[1] (the value side) is a carrier, args[0] (the type side) is the
	// Type literal → the `a.Carrier` short-circuit returns false.
	out, err := isHandler([]core.Value{core.NewTypeLiteral(core.TType), core.NewCarrier(core.TInteger)}, nil, nil, r)
	if err != nil {
		t.Fatalf("isHandler carrier is Type: %v", err)
	}
	if b, _ := core.AsBoolean(out[0]); b {
		t.Fatal("a carrier is not a Type")
	}
}

// --- makeOptionalType: a disjunct already carrying None is unchanged ---

func TestW9MakeOptionalTypeCollapsesToOne(t *testing.T) {
	// `Any | None` simplifies to a single alternative (Any absorbs None), so
	// makeOptionalType returns simplified[0] rather than a Disjunct.
	out, _ := makeOptionalType(core.NewTypeLiteral(core.TAny))
	if core.IsDisjunct(&out) {
		t.Fatalf("Any|None should collapse to one alt, got disjunct %s", out.String())
	}
	// Positive pair: a plain type gains a None alternative (a 2-alt disjunct).
	opt, _ := makeOptionalType(core.NewTypeLiteral(core.TInteger))
	if !core.IsDisjunct(&opt) {
		t.Fatalf("Integer should become Integer|None disjunct, got %s", opt.String())
	}
	// And an already-optional disjunct is returned unchanged (idempotent).
	already := core.NewDisjunct([]core.Value{core.NewTypeLiteral(core.TInteger), core.NewTypeLiteral(core.TNone)})
	if got, _ := makeOptionalType(already); !core.ValuesEqual(got, already) {
		t.Fatalf("already-optional type must be unchanged, got %s", got.String())
	}
}

// --- baseHandler: an unsupported type has no base value ---

func TestW9BaseHandlerUnsupportedType(t *testing.T) {
	// `base Function` — BaseValue has no zero for the Function type.
	if _, err := baseHandler([]core.Value{core.NewTypeLiteral(core.TFunction)}, nil, nil, nil); err == nil {
		t.Fatal("base of Function must error (no base value)")
	}
	// Positive pair: a supported type yields its zero.
	out, err := baseHandler([]core.Value{core.NewTypeLiteral(core.TInteger)}, nil, nil, nil)
	if err != nil {
		t.Fatalf("base Integer: %v", err)
	}
	if n, _ := core.AsInteger(out[0]); n != 0 {
		t.Fatalf("base Integer want 0, got %d", n)
	}
}

// --- typeAlgebraListFold: non-list-concrete arg, and handler yielding !=1 ---

func TestW9TypeAlgebraListFoldNonListConcrete(t *testing.T) {
	r := opsReg(t)
	fold := typeAlgebraListFold(tanyHandler)
	// A concrete Map is IsConcrete but AsList yields nil → dynamic fallback.
	out := fold([]core.Value{core.NewMap(core.NewOrderedMap())}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Fatalf("non-list concrete arg should fall back to a dynamic carrier, got %v", core.Canon(out))
	}
}

func TestW9TypeAlgebraListFoldHandlerBadArity(t *testing.T) {
	r := opsReg(t)
	var bad core.Handler = func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return []core.Value{core.NewInteger(1), core.NewInteger(2)}, nil // len != 1
	}
	fold := typeAlgebraListFold(bad)
	lst := core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)})
	out := fold([]core.Value{lst}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Fatalf("a handler returning !=1 value should fall back to a dynamic carrier, got %v", core.Canon(out))
	}
}
