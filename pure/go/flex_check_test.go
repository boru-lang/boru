package pure

import (
	"strings"
	"testing"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// The models of the flex words (flex.go) in check mode and out of it —
// what flex and node answer for each family, the shape a concrete source
// mints, what append's list form records and reports — and append's
// runtime write rule over a typed FlexList. The words' other runtime arms
// are in flex_seam_test.go and flex_weak_test.go.

// TestFlexAndNodeModelsKeepTheFamily pins the answers flex's and node's
// models give outside check mode: each family maps to its twin — a list
// to a FlexList and back, an Xml to a FlexXml and back — and a list's
// element tag rides across, as the runtime copy keeps it.
func TestFlexAndNodeModelsKeepTheFamily(t *testing.T) {
	r := opsReg(t)
	ints := core.NewTypeLiteral(core.TInteger)
	for _, c := range []struct {
		name   string
		model  func([]core.Value, *core.Registry) []core.Value
		src    core.Value
		want   *core.Type
		tagged bool
	}{
		{"flex of a typed list", flexReturns, typedOver(core.NewList(nil), ints), core.TFlexList, true},
		{"flex of an Xml", flexReturns, core.NewCarrier(core.TXml), core.TFlexXml, false},
		{"node of a typed FlexList", nodeReturns, typedOver(core.NewFlexList(nil), ints), core.TList, true},
		{"node of a FlexXml", nodeReturns, core.NewCarrier(core.TFlexXml), core.TXml, false},
	} {
		out := c.model([]core.Value{c.src}, r)
		if len(out) != 1 || !out[0].Parent().Equal(c.want) {
			t.Errorf("%s = %v; want a %s carrier", c.name, out, c.want)
			continue
		}
		if e, ok := out[0].ElemConstraint(); ok != c.tagged || (ok && !core.ValuesEqual(e, ints)) {
			t.Errorf("%s: the element tag = %v, %v; want it tagged %v", c.name, e, ok, c.tagged)
		}
	}
}

// TestFlexModelMintsAShapeInCheckMode pins flex's model over a concrete
// source in check mode: a map mints the FlexMap's key shape and a list its
// element shape, so the words that read and write the result see its
// parts; flex of a shaped FlexMap answers a clone of the shape, since the
// runtime copy shares nothing with its source.
func TestFlexModelMintsAShapeInCheckMode(t *testing.T) {
	r := mirrorReg(t)
	om := core.NewOrderedMap()
	om.Set("a", core.NewInteger(1))
	m := flexReturns([]core.Value{core.NewMap(om)}, r)[0]
	ms, ok := check.StoreShapeOf(m)
	if !ok || !m.Parent().Equal(core.TFlexMap) {
		t.Fatalf("flex of {a:1} in check mode = %v; want a shaped FlexMap carrier", m)
	}
	c := flexReturns([]core.Value{m}, r)[0]
	cs, ok := check.StoreShapeOf(c)
	if !ok || cs == ms || !c.Parent().Equal(core.TFlexMap) {
		t.Fatalf("flex of a shaped FlexMap = %v; want a FlexMap carrier with its own shape", c)
	}
	cs.RecordKey("b", core.NewInteger(2))
	if _, has := ms.KeyTypes["b"]; has {
		t.Error("a key written through the copy's shape is seen through the source's")
	}
	l := flexReturns([]core.Value{core.NewList([]core.Value{core.NewInteger(1)})}, r)[0]
	if _, ok := check.FlexListShapeOf(l); !ok || !l.Parent().Equal(core.TFlexList) {
		t.Errorf("flex of [1] in check mode = %v; want a shaped FlexList carrier", l)
	}
}

// TestAppendListModelChecksEachElement pins the check-mode model of
// append's list form: each element of a concrete source is checked
// against a typed receiver's element type and joined into a shaped
// receiver's element bound; a computed source widens the bound to
// dynamic(Any), since the shape cannot see what it splices; and the answer
// keeps the receiver's tag.
func TestAppendListModelChecksEachElement(t *testing.T) {
	r := mirrorReg(t)
	if out := appendListReturns(nil, r); len(out) != 1 || !out[0].Parent().Equal(core.TFlexList) {
		t.Errorf("the model over no arguments = %v; want a FlexList carrier", out)
	}
	ones := core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)})
	shaped, _ := check.MintFlexListShapeCarrier(core.NewList(nil), 0)
	ss, ok := check.FlexListShapeOf(shaped)
	if !ok {
		t.Fatal("an empty list mints no FlexList shape")
	}
	appendListReturns([]core.Value{ones, shaped}, r)
	if v, hit := ss.LookupVals(); !hit || !v.Parent().ConformsTo(core.TInteger) {
		t.Errorf("the element join after appending [1 2] = %v, %v; want an Integer", v, hit)
	}
	computed, _ := check.MintFlexListShapeCarrier(core.NewList(nil), 0)
	cs, _ := check.FlexListShapeOf(computed)
	appendListReturns([]core.Value{core.NewCarrier(core.TList), computed}, r)
	if v, hit := cs.LookupVals(); !hit || !v.Parent().Equal(core.TAny) {
		t.Errorf("the element join after appending a computed list = %v, %v; want dynamic(Any)", v, hit)
	}

	ints := core.NewTypeLiteral(core.TInteger)
	typed := typedOver(core.NewFlexList(nil), ints)
	mixed := core.NewList([]core.Value{core.NewInteger(1), core.NewString("a")})
	out := appendListReturns([]core.Value{mixed, typed}, r)
	if e, ok := out[0].ElemConstraint(); !ok || !core.ValuesEqual(e, ints) {
		t.Errorf("the model over a typed FlexList = %v; want the tag kept", out)
	}
	if n := typeErrors(r); n != 1 {
		t.Errorf("an element that cannot conform: %d type errors, want one", n)
	}
}

// TestAppendEnforcesATypedFlexList pins append's runtime write rule over a
// [:Integer] FlexList: an element that does not conform is the type error,
// in the element form and in the list form, and the list is left as it
// was — the list form checks every element before it appends one.
func TestAppendEnforcesATypedFlexList(t *testing.T) {
	r := opsReg(t)
	fl := typedOver(core.NewFlexList(nil), core.NewTypeLiteral(core.TInteger))
	if _, err := appendElemHandler([]core.Value{core.NewString("a"), fl}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "does not conform to element type Integer") {
		t.Errorf("append \"a\" to a [:Integer] FlexList: %v, want the type error", err)
	}
	mixed := core.NewList([]core.Value{core.NewInteger(1), core.NewString("a")})
	if _, err := appendListHandler([]core.Value{mixed, fl}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "does not conform to element type Integer") {
		t.Errorf("append [1 \"a\"] to a [:Integer] FlexList: %v, want the type error", err)
	}
	if fd, err := core.AsFlexList(fl); err != nil || len(fd.Elems) != 0 {
		t.Errorf("the FlexList after the refusals = %v; want it empty", fl)
	}
	if out, err := appendElemHandler([]core.Value{core.NewInteger(7), fl}, nil, nil, r); err != nil || len(out) != 1 {
		t.Fatalf("append 7 to a [:Integer] FlexList = %v, %v", out, err)
	}
	if fd, _ := core.AsFlexList(fl); len(fd.Elems) != 1 || !core.ValuesEqual(fd.Elems[0], core.NewInteger(7)) {
		t.Errorf("the FlexList after append 7 = %v; want [7]", fl)
	}
}
