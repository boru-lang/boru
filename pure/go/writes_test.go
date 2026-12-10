package pure

import (
	"strings"
	"testing"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// The write rules of a typed or weak container (writes.go), driven
// directly: what a write adopts, what check mode reports, and what a
// FlexList's shape records. The words that use them are tested through
// them in flex_seam_test.go and flex_weak_test.go, set and del in the
// storage tests (storage_*_test.go), and lang's list mutators in
// lang/go/native.

// typedOver is src under the element type elem, as a typed declaration
// leaves it.
func typedOver(src, elem core.Value) core.Value {
	return core.MintElemTyped(&src, &elem)
}

// typeErrors counts the type_error diagnostics on r.
func typeErrors(r *core.Registry) int {
	n := 0
	for _, d := range r.Check.Diagnostics {
		if d.Code == "type_error" {
			n++
		}
	}
	return n
}

// TestAdoptTypedEnforcesTheElementType pins what a write into a container
// adopts: a container with no element type takes the value as it is; a
// typed one takes a value that conforms, refuses one that does not with
// the type error, and refuses a pair nested past the depth bound as that,
// not as a type error.
func TestAdoptTypedEnforcesTheElementType(t *testing.T) {
	r := opsReg(t)
	ints := typedOver(core.NewList(nil), core.NewTypeLiteral(core.TInteger))
	s := core.NewString("a")
	if out, err := AdoptTyped(r, core.NewList(nil), s, "push"); err != nil || !core.ValuesEqual(out, s) {
		t.Errorf("a write into an untyped list = %v, %v; want the value as it is", out, err)
	}
	if out, err := AdoptTyped(r, ints, core.NewInteger(1), "push"); err != nil || !core.ValuesEqual(out, core.NewInteger(1)) {
		t.Errorf("a conforming write = %v, %v; want the value as it is", out, err)
	}
	if _, err := AdoptTyped(r, ints, s, "push"); err == nil || core.IsValueTooDeep(err) ||
		!strings.Contains(err.Error(), "does not conform to element type Integer") {
		t.Errorf("a write that does not conform: %v, want the type error", err)
	}
	deep := typedOver(core.NewList(nil), depthList(core.MaxValueDepth+1))
	if !refusedWith(func() error { _, err := AdoptTyped(r, deep, depthList(core.MaxValueDepth+1), "push"); return err }) {
		t.Error("a write past the bound: want the refusal, counted once")
	}
	atBound := typedOver(core.NewList(nil), depthList(core.MaxValueDepth))
	if _, err := AdoptTyped(r, atBound, depthList(core.MaxValueDepth), "push"); err != nil {
		t.Errorf("a write at the bound: %v", err)
	}
}

// TestAdoptTypedTagsANestedContainer pins the re-tag of a container written
// into a container of containers ({:{:Integer}}): a plain map is stored
// tagged, so a later write into it is enforced too, and a flex map is
// tagged in place — the container holds it by reference, so a change made
// through the flex map is seen through the container.
func TestAdoptTypedTagsANestedContainer(t *testing.T) {
	r := opsReg(t)
	intLit := core.NewTypeLiteral(core.TInteger)
	outer := typedOver(core.NewFlexMap(core.NewOrderedMap()), core.NewTypedMap(intLit))

	plain := core.NewOrderedMap()
	plain.Set("y", core.NewInteger(2))
	out, err := AdoptTyped(r, outer, core.NewMap(plain), "set")
	if err != nil {
		t.Fatalf("a plain map written into {:{:Integer}}: %v", err)
	}
	if e, ok := out.ElemConstraint(); !ok || !core.ValuesEqual(e, intLit) {
		t.Errorf("the stored map = %v; want it tagged {:Integer}", out)
	}

	om := core.NewOrderedMap()
	om.Set("x", core.NewInteger(1))
	child := core.NewFlexMap(om)
	out, err = AdoptTyped(r, outer, child, "set")
	if err != nil || !core.IsFlexMap(out) {
		t.Fatalf("a flex map written into {:{:Integer}} = %v, %v; want the flex map", out, err)
	}
	if e, ok := out.ElemConstraint(); !ok || !core.ValuesEqual(e, intLit) {
		t.Errorf("the stored flex map = %v; want it tagged {:Integer}", out)
	}
	om.Set("y", core.NewInteger(2))
	if m, err := core.AsMap(out); err != nil {
		t.Errorf("the stored flex map is not a map: %v", err)
	} else if _, has := m.Get("y"); !has {
		t.Errorf("a change through the flex map is not seen through the stored one: %v", out)
	}

	bad := core.NewOrderedMap()
	bad.Set("x", core.NewString("bad"))
	if _, err := AdoptTyped(r, outer, core.NewFlexMap(bad), "set"); err == nil ||
		!strings.Contains(err.Error(), "does not conform to element type") {
		t.Errorf("a flex map that does not conform: %v, want the type error", err)
	}
}

// TestCheckTypedWriteReportsAWriteThatCannotConform pins the check-mode
// twin of the write rule: on the top-level straight line, a concrete value
// that cannot conform to a typed receiver's element type is the type_error
// the run raises. Outside check mode, into an untyped receiver, for a value
// that conforms and for a computed one it reports nothing.
func TestCheckTypedWriteReportsAWriteThatCannotConform(t *testing.T) {
	ints := typedOver(core.NewList(nil), core.NewTypeLiteral(core.TInteger))
	plain := opsReg(t)
	CheckTypedWrite(plain, ints, core.NewString("a"), "push", core.SrcPos{})
	if n := typeErrors(plain); n != 0 {
		t.Fatalf("outside check mode: %d type errors, want none", n)
	}
	r := mirrorReg(t)
	CheckTypedWrite(r, core.NewList(nil), core.NewString("a"), "push", core.SrcPos{})
	CheckTypedWrite(r, ints, core.NewInteger(1), "push", core.SrcPos{})
	CheckTypedWrite(r, ints, core.NewCarrier(core.TString), "push", core.SrcPos{})
	if n := typeErrors(r); n != 0 {
		t.Fatalf("an untyped receiver, a conforming and a computed value: %d type errors, want none: %+v", n, r.Check.Diagnostics)
	}
	CheckTypedWrite(r, ints, core.NewString("a"), "push", core.SrcPos{})
	if n := typeErrors(r); n != 1 {
		t.Fatalf("a concrete value that cannot conform: %d type errors, want one", n)
	}
	if d := r.Check.Diagnostics[len(r.Check.Diagnostics)-1]; d.Word != "push" ||
		!strings.Contains(d.Detail, "does not conform to element type Integer") {
		t.Errorf("the diagnostic = %+v; want push's type error", d)
	}
}

// TestFlexGrowReturnsRecordsTheElementShape pins the check-mode model of
// a FlexList's grow words (push, unshift, append's element form): it
// answers the receiver's carrier with its element tag, reports a write
// into a typed receiver that cannot conform, and joins the value into a
// shaped receiver's element bound (FlexListShapeWrite), which an unshaped
// receiver has none of.
func TestFlexGrowReturnsRecordsTheElementShape(t *testing.T) {
	r := mirrorReg(t)
	push := FlexGrowReturns("push")
	if out := push(nil, r); len(out) != 1 || !out[0].Parent().Equal(core.TFlexList) {
		t.Errorf("push's model over no arguments = %v; want a FlexList carrier", out)
	}

	shaped, ok := check.MintFlexListShapeCarrier(core.NewList(nil), 0)
	if !ok {
		t.Fatal("an empty list mints no FlexList shape")
	}
	ss, _ := check.FlexListShapeOf(shaped)
	push([]core.Value{core.NewInteger(1), shaped}, r)
	if v, hit := ss.LookupVals(); !hit || !v.Parent().ConformsTo(core.TInteger) {
		t.Errorf("the element join after pushing 1 = %v, %v; want an Integer", v, hit)
	}
	bare := core.NewCarrier(core.TFlexList)
	FlexListShapeWrite(bare, core.NewInteger(1))

	ints := typedOver(core.NewFlexList(nil), core.NewTypeLiteral(core.TInteger))
	out := push([]core.Value{core.NewString("a"), ints}, r)
	if e, ok := out[0].ElemConstraint(); !ok || !core.ValuesEqual(e, core.NewTypeLiteral(core.TInteger)) {
		t.Errorf("push's model over a typed list = %v; want the tag kept", out)
	}
	if n := typeErrors(r); n != 1 {
		t.Errorf("a push that cannot conform: %d type errors, want one", n)
	}
}
