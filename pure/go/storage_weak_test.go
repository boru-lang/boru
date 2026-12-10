package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestSetWeakFlexMapHandlerArms(t *testing.T) {
	r := opsReg(t)
	w := core.NewWeakFlexMap()
	// Success: scalar stores strongly, node returns.
	out, err := setWeakFlexMapHandler([]core.Value{core.NewAtom("k"), core.NewInteger(1), w}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsWeakFlexMap(out[0]) {
		t.Fatalf("success arm: %v", err)
	}
	// Refusal: immutable map.
	_, err = setWeakFlexMapHandler([]core.Value{core.NewAtom("k"), core.NewMap(core.NewOrderedMap()), w}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "weak_value_error") {
		t.Fatalf("refusal arm: %v", err)
	}
	// Wrong container payload (a bare literal reaching the handler).
	_, err = setWeakFlexMapHandler([]core.Value{core.NewAtom("k"), core.NewInteger(1), core.NewTypeLiteral(core.TWeakFlexMap)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "expected a WeakFlexMap") {
		t.Fatalf("container arm: %v", err)
	}
}

func TestSetWeakFlexListHandlerArms(t *testing.T) {
	r := opsReg(t)
	w := core.NewWeakFlexList()
	wd, _ := core.AsWeakFlexList(w)
	if refusal := wd.Append(core.NewInteger(1)); refusal != nil {
		t.Fatal("fixture append refused")
	}
	// Success.
	out, err := setWeakFlexListHandler([]core.Value{core.NewInteger(0), core.NewInteger(9), w}, nil, nil, r)
	if err != nil || !core.IsWeakFlexList(out[0]) {
		t.Fatalf("success arm: %v", err)
	}
	// Bounds.
	_, err = setWeakFlexListHandler([]core.Value{core.NewInteger(5), core.NewInteger(9), w}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "out of bounds for WeakFlexList") {
		t.Fatalf("bounds arm: %v", err)
	}
	// Non-integer index (unreachable via the sig; the guard is direct).
	_, err = setWeakFlexListHandler([]core.Value{core.NewString("x"), core.NewInteger(9), w}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "concrete integer") {
		t.Fatalf("index arm: %v", err)
	}
	// Refusal at index.
	_, err = setWeakFlexListHandler([]core.Value{core.NewInteger(0), core.NewList(nil), w}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "weak_value_error") {
		t.Fatalf("refusal arm: %v", err)
	}
	// Wrong container.
	_, err = setWeakFlexListHandler([]core.Value{core.NewInteger(0), core.NewInteger(1), core.NewTypeLiteral(core.TWeakFlexList)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "expected a WeakFlexList") {
		t.Fatalf("container arm: %v", err)
	}
}

func TestSetWeakFlexXmlHandlerArms(t *testing.T) {
	r := opsReg(t)
	w := core.NewWeakFlexXml("a")
	out, err := setWeakFlexXmlHandler([]core.Value{core.NewAtom("k"), core.NewString("v"), w}, nil, nil, r)
	if err != nil || !core.IsWeakFlexXml(out[0]) {
		t.Fatalf("success arm: %v", err)
	}
	_, err = setWeakFlexXmlHandler([]core.Value{core.NewAtom("k"), core.NewString("v"), core.NewTypeLiteral(core.TWeakFlexXml)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "expected a WeakFlexXml") {
		t.Fatalf("container arm: %v", err)
	}
}

// TestWeakReturnsFnsArityGuards pins the no-panic contract for a
// ReturnsFn invoked with a mismatched arg slice (ADR-005): each falls
// back to a bare carrier of its declared return.
func TestWeakReturnsFnsArityGuards(t *testing.T) {
	r := mirrorReg(t)
	for _, tc := range []struct {
		name string
		fn   func([]core.Value, *core.Registry) []core.Value
		want *core.Type
	}{
		{"set map", weakSetMapReturns, core.TWeakFlexMap},
		{"set list", weakSetListReturns, core.TWeakFlexList},
	} {
		out := tc.fn(nil, r)
		if len(out) != 1 || !out[0].Parent().Equal(tc.want) {
			t.Errorf("%s: guard residual = %v, want one carrier of the declared weak type", tc.name, out)
		}
	}
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("guard arms emitted diagnostics: %+v", r.Check.Diagnostics)
	}
}

// TestSetWeakValueMirror walks every arm of the check-time weak-domain
// mirror through set's models: inert outside check mode, silent on dynamic
// values and valid handles, flagging on a concrete refusal, a bare type
// literal, and a None-typed carrier (single inhabitant — statically none).
// append's are TestWeakValueMirrorBranches (flex_weak_test.go).
func TestSetWeakValueMirror(t *testing.T) {
	// Outside check mode the mirror is inert.
	plain := opsReg(t)
	WeakValueMirror(plain, core.NewMap(core.NewOrderedMap()), "set", "WeakFlexMap")
	if len(plain.Check.Diagnostics) != 0 {
		t.Fatalf("non-check registry collected diagnostics: %+v", plain.Check.Diagnostics)
	}

	r := mirrorReg(t)
	wm := core.NewWeakFlexMap()
	wl := core.NewWeakFlexList()

	// Dynamic value: proves nothing, stays silent.
	weakSetMapReturns([]core.Value{core.NewAtom("k"), core.NewCarrier(core.TMap), wm}, r)
	if n := weakDiags(r); n != 0 {
		t.Fatalf("dynamic value flagged: %d", n)
	}
	// Valid handle: silent.
	flexOM := core.NewOrderedMap()
	weakSetMapReturns([]core.Value{core.NewAtom("k"), core.NewFlexMap(flexOM), wm}, r)
	if n := weakDiags(r); n != 0 {
		t.Fatalf("valid handle flagged: %d", n)
	}
	// Concrete refusal through each of set's ReturnsFns (distinct
	// containers keep the dedupe key distinct). append's are pure's
	// (pure/go/flex_weak_test.go).
	weakSetMapReturns([]core.Value{core.NewAtom("k"), core.NewMap(core.NewOrderedMap()), wm}, r)
	weakSetListReturns([]core.Value{core.NewInteger(0), core.NewList([]core.Value{core.NewInteger(1)}), wl}, r)
	if n := weakDiags(r); n != 2 {
		t.Fatalf("refusals flagged = %d, want 2: %+v", n, r.Check.Diagnostics)
	}
	// A bare type literal is statically refused too.
	weakSetMapReturns([]core.Value{core.NewAtom("k"), core.NewTypeLiteral(core.TInteger), wm}, r)
	if n := weakDiags(r); n != 3 {
		t.Fatalf("type literal not flagged: %d", n)
	}
	// A None-typed carrier is provably none (single inhabitant).
	weakSetMapReturns([]core.Value{core.NewAtom("k"), core.NewCarrier(core.TNone), wm}, r)
	if n := weakDiags(r); n != 4 {
		t.Fatalf("None carrier not flagged: %d", n)
	}
}

// TestWeakHandlersEnforceElemTag pins the runtime d2AdoptTyped wiring
// in the weak set handlers: a tagged weak container refuses a
// non-conforming write with type_error and accepts a conforming one.
// append's is pure's (pure/go/flex_weak_test.go).
func TestWeakHandlersEnforceElemTag(t *testing.T) {
	r := opsReg(t)
	intLit := core.NewTypeLiteral(core.TInteger)

	wm := core.NewWeakFlexMap()
	wm.SetElemConstraint(intLit)
	if _, err := setWeakFlexMapHandler([]core.Value{core.NewAtom("k"), core.NewString("x"), wm}, nil, nil, r); err == nil || !strings.Contains(err.Error(), "type_error") {
		t.Fatalf("map: non-conforming write accepted: %v", err)
	}
	if _, err := setWeakFlexMapHandler([]core.Value{core.NewAtom("k"), core.NewInteger(1), wm}, nil, nil, r); err != nil {
		t.Fatalf("map: conforming write refused: %v", err)
	}

	wl := core.NewWeakFlexList()
	wl.SetElemConstraint(intLit)
	wd, _ := core.AsWeakFlexList(wl)
	if refusal := wd.Append(core.NewInteger(1)); refusal != nil {
		t.Fatalf("seed the list: %v", refusal)
	}
	if _, err := setWeakFlexListHandler([]core.Value{core.NewInteger(0), core.NewString("x"), wl}, nil, nil, r); err == nil || !strings.Contains(err.Error(), "type_error") {
		t.Fatalf("list set: non-conforming write accepted: %v", err)
	}
	if _, err := setWeakFlexListHandler([]core.Value{core.NewInteger(0), core.NewInteger(2), wl}, nil, nil, r); err != nil {
		t.Fatalf("list set: conforming write refused: %v", err)
	}
}
