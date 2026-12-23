package sdk

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	udk "github.com/voxgig/udk/go"
)

// Seam-7 coverage for sdk_helper.go (design/TEST-SEAMS.10.md).

// b3ReadMap builds a ReadMap from alternating key/value pairs.
func b3ReadMap(t *testing.T, kv ...any) core.ReadMap {
	t.Helper()
	om := core.NewOrderedMap()
	for i := 0; i+1 < len(kv); i += 2 {
		om.Set(kv[i].(string), kv[i+1].(core.Value))
	}
	m, err := core.AsMap(core.NewMap(om))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestB3GetSDKFieldErrors(t *testing.T) {
	r := seam5Reg(t)
	// spec present but not a string.
	if _, _, err := getSDK(b3ReadMap(t, "spec", core.NewInteger(1)), "op", r); err == nil ||
		!strings.Contains(err.Error(), "op: spec:") {
		t.Fatalf("getSDK spec: expected string error, got %v", err)
	}
	// entity present but not a string.
	if _, _, err := getSDK(b3ReadMap(t, "spec", core.NewString("s"), "entity", core.NewInteger(1)), "op", r); err == nil ||
		!strings.Contains(err.Error(), "op: entity:") {
		t.Fatalf("getSDK entity: expected string error, got %v", err)
	}
}

func TestB3GetSDKManagerArms(t *testing.T) {
	// No manager configured (default r.Manager == nil).
	r := seam5Reg(t)
	if _, _, err := getSDK(b3ReadMap(t, "spec", core.NewString("nospec")), "op", r); err == nil ||
		!strings.Contains(err.Error(), "no manager configured") {
		t.Fatalf("getSDK: expected no-manager error, got %v", err)
	}
	// Manager configured -> getSDK makes an SDK bound to the run, in the
	// name of the word asking, and caches it (sdk_bound.go).
	// Its files hold no model: an absent model is an empty one
	// (readSDKModel).
	r2 := seam5Reg(t)
	praxis.SetHostFileOps(r2, capabilities.NewMem())
	r2.Manager = udk.NewUniversalManager(map[string]any{})
	sdk, ent, err := getSDK(b3ReadMap(t, "spec", core.NewString("spec.json"), "entity", core.NewString("thing")), "op", r2)
	if err != nil || sdk == nil || ent != "thing" {
		t.Fatalf("getSDK with manager: unexpected sdk=%v ent=%q err=%v", sdk, ent, err)
	}
	if bound, ok := r2.SDKCache["spec"].(*boundSDK); !ok || bound != sdk || bound.call.word != "op" {
		t.Fatalf("expected a bound SDK for op cached under stripped spec name, got %v", r2.SDKCache["spec"])
	}
}

func TestB3EntityToAPIMapGuards(t *testing.T) {
	// Non-concrete value -> empty map.
	if m := entityToAPIMap(core.NewTypeLiteral(core.TMap)); m.Len() != 0 {
		t.Fatalf("entityToAPIMap(non-concrete): expected empty, got %d keys", m.Len())
	}
	// Concrete but not a Resource/Entity instance -> empty map.
	if m := entityToAPIMap(core.NewMap(core.NewOrderedMap())); m.Len() != 0 {
		t.Fatalf("entityToAPIMap(non-resource): expected empty, got %d keys", m.Len())
	}
}

func TestB3ConvertResultItemEntity(t *testing.T) {
	// item implementing udk.Entity -> unwrapped via Data().
	v, err := convertResultItem(&fakeUDKEntity6{}, "op")
	if err != nil {
		t.Fatalf("convertResultItem(entity): unexpected error %v", err)
	}
	// fakeUDKEntity6.Data returns nil -> None value.
	if !core.IsNoneShape(v) {
		t.Fatalf("expected None from nil entity data, got %v", v)
	}
}

func TestB3MergeAPIOptionsExistingField(t *testing.T) {
	// base already carries a "query" map: its entries copy through.
	inner := core.NewOrderedMap()
	inner.Set("existing", core.NewInteger(1))
	base := b3ReadMap(t, "kind", core.NewString("api"), "query", core.NewMap(inner))
	opts := b3ReadMap(t, "added", core.NewInteger(2))
	merged := mergeAPIOptions(base, opts, "query")
	qv, ok := merged.Get("query")
	if !ok {
		t.Fatal("merged missing query field")
	}
	qm, _ := core.AsMap(qv)
	if _, ok := qm.Get("existing"); !ok {
		t.Fatalf("expected existing query key preserved")
	}
	if _, ok := qm.Get("added"); !ok {
		t.Fatalf("expected added opts key merged")
	}
}

// apiDescriptorMirror is prepare/direct's check-mode guaranteed-error
// mirror. The corpus drives the flagged shape (a descriptor with no
// spec:); these cover the silent arms — a valid descriptor, and an
// operand that clears the deep-concrete gate but is not a readable map,
// where the compile failure belongs to dispatch rather than the mirror.
func TestAPIDescriptorMirrorArms(t *testing.T) {
	rf := apiDescriptorMirror("prepare")

	// The flagged shape, with the runtime's own detail.
	r := mirrorReg(t)
	om := core.NewOrderedMap()
	om.Set("kind", core.NewString("api"))
	if out := rf([]core.Value{core.NewMap(om)}, r); len(out) != 1 {
		t.Fatalf("residual = %v, want one value", out)
	}
	if len(r.Check.Diagnostics) != 1 ||
		!strings.Contains(r.Check.Diagnostics[0].Detail, `missing required "spec" field`) {
		t.Fatalf("a spec-less descriptor must flag, got %+v", r.Check.Diagnostics)
	}

	// A complete descriptor is silent — validation passes and nothing
	// beyond the pure prefix runs (no SDK is built during analysis).
	r2 := mirrorReg(t)
	ok := core.NewOrderedMap()
	ok.Set("kind", core.NewString("api"))
	ok.Set("spec", core.NewString("petstore.json"))
	rf([]core.Value{core.NewMap(ok)}, r2)
	if len(r2.Check.Diagnostics) != 0 {
		t.Fatalf("a complete descriptor must stay silent, got %+v", r2.Check.Diagnostics)
	}

	// A non-map operand clears the gate (a scalar has no interior to
	// disprove) but is not readable as a descriptor: the mirror declines.
	r3 := mirrorReg(t)
	rf([]core.Value{core.NewInteger(1)}, r3)
	if len(r3.Check.Diagnostics) != 0 {
		t.Fatalf("a non-map operand must be left to dispatch, got %+v", r3.Check.Diagnostics)
	}
}
