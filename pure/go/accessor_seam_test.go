package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Seam-9 coverage (W9_nativeC) for accessor.go: has/getr handler
// arms over map / resource-instance / non-instance containers, driven
// directly with crafted containers.

func TestW9HasNodeNonMapFalse(t *testing.T) {
	r := opsReg(t)
	// A list container with a non-integer key falls through to the map
	// lookup, where AsMap returns nil → false (144.2,144.40).
	out, err := hasNodeHandler([]core.Value{core.NewString("k"), core.NewList([]core.Value{core.NewInteger(1)})}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("hasNodeHandler: %v / %v", out, err)
	}
	if b, _ := core.AsBoolean(out[0]); b {
		t.Fatalf("hasNode over a list with a string key must be false")
	}
}

func TestW9HasObjectResourceAndNonInstance(t *testing.T) {
	r := opsReg(t)

	// Resource instance: the AsResourceInstance branch (157.58,160.3).
	out, err := hasObjectHandler([]core.Value{core.NewString("kind"), entityInst()}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("hasObject resource: %v / %v", out, err)
	}
	if b, _ := core.AsBoolean(out[0]); !b {
		t.Fatalf("hasObject must find 'kind' on the resource instance")
	}

	// A concrete non-instance value → AsClassInstance errors → false (162.16,164.3).
	out, _ = hasObjectHandler([]core.Value{core.NewString("k"), core.NewInteger(1)}, nil, nil, r)
	if b, _ := core.AsBoolean(out[0]); b {
		t.Fatalf("hasObject over an Integer must be false")
	}
}

func TestW9GetrObjectMutableMapArms(t *testing.T) {
	r := opsReg(t)
	m := core.NewOrderedMap()
	m.Set("k", core.NewInteger(7))
	container := core.NewMap(m)

	// present key → value (232.51 → 237.3,237.27).
	out, err := getrObjectHandler([]core.Value{core.NewString("k"), container}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("getrObject present: %v / %v", out, err)
	}
	// missing key → not_found (234.13,236.4).
	if _, err := getrObjectHandler([]core.Value{core.NewString("missing"), container}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "not found in object") {
		t.Fatalf("getrObject missing map key: %v", err)
	}
}

func TestW9GetrObjectResourceArms(t *testing.T) {
	r := opsReg(t)

	// present field on a resource instance (239.58 → 244.3,244.27).
	out, err := getrObjectHandler([]core.Value{core.NewString("kind"), entityInst()}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("getrObject resource present: %v / %v", out, err)
	}
	// missing field → not_found (241.10,243.4).
	if _, err := getrObjectHandler([]core.Value{core.NewString("nope"), entityInst()}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "not found in resource") {
		t.Fatalf("getrObject missing resource field: %v", err)
	}
}

// TestW9SrcOfNil covers the nil-registry guard of srcOf, the helper
// notFoundKeyError uses to fetch the source text for a key-miss excerpt.
// Every caller passes the live registry; nil yields the empty source.
func TestW9SrcOfNil(t *testing.T) {
	if got := srcOf(nil); got != "" {
		t.Fatalf("srcOf(nil) = %q, want empty", got)
	}
}

func TestW8HasObjectMapContainer(t *testing.T) {
	r := opsReg(t)
	m := core.NewOrderedMap()
	m.Set("k", core.NewInteger(1))
	// container is a concrete (mutable) map -> the AsMutableMap branch.
	out, err := hasObjectHandler([]core.Value{core.NewString("k"), core.NewMap(m)}, nil, nil, r)
	if err != nil {
		t.Fatalf("hasObject: %v", err)
	}
	if b, _ := core.AsBoolean(out[0]); !b {
		t.Error("hasObject should report the present key as found")
	}
	// Absent key on the same map path.
	out, _ = hasObjectHandler([]core.Value{core.NewString("missing"), core.NewMap(m)}, nil, nil, r)
	if b, _ := core.AsBoolean(out[0]); b {
		t.Error("hasObject should report an absent key as not found")
	}
}

func TestW3GetrCheckMode(t *testing.T) {
	// returnsGetrIndexChecked flags a provably out-of-range literal index.
	r := mirrorReg(t)
	if _, err := runSrc(t, r, `[10 20] getr 1`); err != nil {
		t.Fatalf("check run: %v", err)
	}
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("in-range getr should not diagnose: %+v", r.Check.Diagnostics)
	}
	out := returnsGetrIndexChecked(nil, r)
	if len(out) != 1 || !out[0].Parent().Equal(core.TAny) {
		t.Errorf("returnsGetrIndexChecked() = %v, want Any carrier", out)
	}
}

// has over a type literal answers false — it never raises — and the strict
// readers refuse one by name. A type literal never dispatches into these
// handlers (the signature match declines first), so the arms are reached
// by a direct call.
func TestAccessorsOverATypeLiteral(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    core.Handler
		lit  *core.Type
	}{
		{"has over a Map literal", hasNodeHandler, core.TMap},
		{"has over a Class literal", hasObjectHandler, core.TClass},
		{"has over a Store literal", hasStoreHandler, core.TStore},
	} {
		out, err := tc.h([]core.Value{core.NewAtom("a"), core.NewTypeLiteral(tc.lit)}, nil, nil, nil)
		if err != nil || core.Canon(out) != `false` {
			t.Errorf("%s = %v (%v), want false", tc.name, core.Canon(out), err)
		}
	}
	r := opsReg(t)
	if _, err := getrMapHandler([]core.Value{core.NewAtom("a"), core.NewTypeLiteral(core.TMap)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "type literal") {
		t.Errorf("getr over Map literal: got %v", err)
	}
	if _, err := getrObjectHandler([]core.Value{core.NewAtom("a"), core.NewTypeLiteral(core.TClass)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "type literal") {
		t.Errorf("getr over Class literal: got %v", err)
	}
}
