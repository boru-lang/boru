package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// append over a WeakFlexList and a WeakFlexXml: the handlers' arms, the
// check-mode models' weak-domain mirror (WeakValueMirror) and the element
// tag a typed weak list enforces on a grow. lang's set over the weak
// containers is tested in lang/go/native/weak_flex_native_test.go.

// TestAppendWeakHandlersArms walks each arm of the two weak append
// handlers: a value the weak domain holds is appended, one it declines is
// a weak_value_error, and a receiver of the wrong kind is refused.
func TestAppendWeakHandlersArms(t *testing.T) {
	r := opsReg(t)
	w := core.NewWeakFlexList()
	out, err := appendWeakElemHandler([]core.Value{core.NewInteger(1), w}, nil, nil, r)
	if err != nil || !core.IsWeakFlexList(out[0]) {
		t.Fatalf("elem success: %v", err)
	}
	_, err = appendWeakElemHandler([]core.Value{core.NewList(nil), w}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "weak_value_error") {
		t.Fatalf("elem refusal: %v", err)
	}
	_, err = appendWeakElemHandler([]core.Value{core.NewInteger(1), core.NewTypeLiteral(core.TWeakFlexList)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "expected a WeakFlexList") {
		t.Fatalf("elem container: %v", err)
	}
	x := core.NewWeakFlexXml("t")
	out, err = appendWeakXmlChildHandler([]core.Value{core.NewString("hi"), x}, nil, nil, r)
	if err != nil || !core.IsWeakFlexXml(out[0]) {
		t.Fatalf("xml success: %v", err)
	}
	_, err = appendWeakXmlChildHandler([]core.Value{core.NewMap(core.NewOrderedMap()), x}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "weak_value_error") {
		t.Fatalf("xml refusal: %v", err)
	}
	_, err = appendWeakXmlChildHandler([]core.Value{core.NewString("hi"), core.NewTypeLiteral(core.TWeakFlexXml)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "expected a WeakFlexXml") {
		t.Fatalf("xml container: %v", err)
	}
}

// TestWeakAppendReturnsArityGuards pins the no-panic contract for the two
// models invoked with a mismatched argument slice (ADR-005): each falls
// back to a bare carrier of its declared return, and reports nothing.
func TestWeakAppendReturnsArityGuards(t *testing.T) {
	r := mirrorReg(t)
	for _, tc := range []struct {
		name string
		fn   func([]core.Value, *core.Registry) []core.Value
		want *core.Type
	}{
		{"append list", weakAppendListReturns, core.TWeakFlexList},
		{"append xml", weakAppendXmlReturns, core.TWeakFlexXml},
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

// weakDiags counts the weak_value_error diagnostics on r.
func weakDiags(r *core.Registry) int {
	n := 0
	for _, d := range r.Check.Diagnostics {
		if d.Code == "weak_value_error" {
			n++
		}
	}
	return n
}

// TestWeakValueMirrorBranches walks every arm of the check-time weak-domain
// mirror: inert outside check mode, silent on a dynamic value and on a
// handle the domain holds, and flagging a concrete value it declines, a
// bare type literal, and a None carrier (None has one inhabitant, so even
// its carrier is statically the none the runtime declines).
func TestWeakValueMirrorBranches(t *testing.T) {
	plain := opsReg(t)
	WeakValueMirror(plain, core.NewMap(core.NewOrderedMap()), "append", "WeakFlexList")
	if len(plain.Check.Diagnostics) != 0 {
		t.Fatalf("a registry outside check mode collected diagnostics: %+v", plain.Check.Diagnostics)
	}

	r := mirrorReg(t)
	wl := core.NewWeakFlexList()
	wx := core.NewWeakFlexXml("a")
	weakAppendListReturns([]core.Value{core.NewCarrier(core.TMap), wl}, r)
	weakAppendListReturns([]core.Value{core.NewFlexMap(core.NewOrderedMap()), wl}, r)
	if n := weakDiags(r); n != 0 {
		t.Fatalf("a dynamic value or a valid handle was flagged: %d", n)
	}
	// A concrete value each model's container declines (distinct values
	// keep the dedupe key distinct).
	weakAppendListReturns([]core.Value{core.NewMap(core.NewOrderedMap()), wl}, r)
	weakAppendXmlReturns([]core.Value{core.NewList([]core.Value{core.NewInteger(1)}), wx}, r)
	if n := weakDiags(r); n != 2 {
		t.Fatalf("refusals flagged = %d, want 2: %+v", n, r.Check.Diagnostics)
	}
	weakAppendListReturns([]core.Value{core.NewTypeLiteral(core.TInteger), wl}, r)
	if n := weakDiags(r); n != 3 {
		t.Fatalf("a type literal was not flagged: %d", n)
	}
	weakAppendListReturns([]core.Value{core.NewCarrier(core.TNone), wl}, r)
	if n := weakDiags(r); n != 4 {
		t.Fatalf("a None carrier was not flagged: %d", n)
	}
}

// TestWeakAppendEnforcesElemTag pins AdoptTyped's wiring in the weak list
// append: a tagged weak list refuses a value that does not conform with
// type_error, and takes one that does.
func TestWeakAppendEnforcesElemTag(t *testing.T) {
	r := opsReg(t)
	wl := core.NewWeakFlexList()
	wl.SetElemConstraint(core.NewTypeLiteral(core.TInteger))
	if _, err := appendWeakElemHandler([]core.Value{core.NewString("x"), wl}, nil, nil, r); err == nil || !strings.Contains(err.Error(), "type_error") {
		t.Fatalf("a value that does not conform was appended: %v", err)
	}
	if _, err := appendWeakElemHandler([]core.Value{core.NewInteger(1), wl}, nil, nil, r); err != nil {
		t.Fatalf("a value that conforms was refused: %v", err)
	}
}
