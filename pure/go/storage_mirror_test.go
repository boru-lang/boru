package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestClassSchemaOfGuards(t *testing.T) {
	r := mirrorReg(t)

	// A zero Value (nil Parent) resolves no schema.
	if _, ok := classSchemaOf(r, core.Value{}); ok {
		t.Error("nil-Parent receiver resolved a class schema")
	}
	// A receiver whose type name is bound to a NON-class body resolves
	// no schema (AsClassType declines).
	if _, ok := classSchemaOf(r, core.NewCarrier(core.TInteger)); ok {
		t.Error("non-class type binding resolved a class schema")
	}
}

func TestSetClassInstanceReturnsGuards(t *testing.T) {
	r := mirrorReg(t)

	// Short arg slice: no diagnostic, the declared no-residual model.
	if out := setClassInstanceReturns([]core.Value{core.NewAtom("x")}, r); len(out) != 0 {
		t.Errorf("short-args residual = %v, want empty", out)
	}
	// Non-concrete key: silent (a computed key proves nothing).
	if out := setClassInstanceReturns([]core.Value{core.NewCarrier(core.TAtom), core.NewInteger(1), core.NewCarrier(core.TClass)}, r); len(out) != 0 {
		t.Errorf("carrier-key residual = %v, want empty", out)
	}
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("guard arms emitted diagnostics: %+v", r.Check.Diagnostics)
	}
}

func TestSetListIndexReturnsGuards(t *testing.T) {
	r := mirrorReg(t)
	// Short arg slice: the List model without a bounds check.
	out := setListIndexReturns([]core.Value{core.NewInteger(0)}, r)
	if len(out) != 1 || !out[0].Parent().Equal(core.TList) {
		t.Errorf("short-args residual = %v, want one List carrier", out)
	}
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("short-args emitted diagnostics: %+v", r.Check.Diagnostics)
	}
}

func TestGetrObjectReturnsUnresolvableSchema(t *testing.T) {
	r := mirrorReg(t)
	// A COMPUTED key proves nothing — the guard arm returns the base
	// result with no miss claimed.
	if out := getrObjectReturns([]core.Value{core.NewCarrier(core.TAtom), core.NewCarrier(core.TClass)}, r); len(out) != 1 {
		t.Fatalf("computed-key residual = %v, want one value", out)
	}
	// A class-typed receiver whose type binding is gone: getObjectReturns'
	// result flows through unchanged and no miss is claimed.
	recv := core.NewCarrier(core.TClass)
	out := getrObjectReturns([]core.Value{core.NewAtom("zzz"), recv}, r)
	if len(out) != 1 {
		t.Fatalf("residual = %v, want one value", out)
	}
	for _, d := range r.Check.Diagnostics {
		if d.Code == "not_found" {
			t.Errorf("unresolvable schema wrongly claimed a static miss: %+v", d)
		}
	}
}

func TestGetrNodeReturnsGuards(t *testing.T) {
	r := mirrorReg(t)
	// A concrete map whose AsMap read succeeds and whose key is PRESENT:
	// no diagnostic, the field narrowing flows through.
	m := core.NewOrderedMap()
	m.Set("a", core.NewInteger(1))
	out := getrNodeReturns([]core.Value{core.NewString("a"), core.NewMap(m)}, r)
	if len(out) != 1 {
		t.Fatalf("residual = %v, want one value", out)
	}
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("present key emitted diagnostics: %+v", r.Check.Diagnostics)
	}
}

func TestGetrObjectReturnsNonClassBinding(t *testing.T) {
	// The receiver's type name resolves to a NON-class body (a refine
	// prefab): AsClassType declines and no static miss is claimed.
	r := mirrorReg(t)
	minted := r.Types.MintTypeWithBehavior("NotACls", core.TMap, nil)
	r.Defs.PushType("NotACls", minted, core.NewTypeLiteral(minted))
	out := getrObjectReturns([]core.Value{core.NewAtom("zzz"), core.NewCarrier(minted)}, r)
	if len(out) != 1 {
		t.Fatalf("residual = %v, want one value", out)
	}
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("non-class binding wrongly claimed a miss: %+v", r.Check.Diagnostics)
	}
}

func TestSetClassInstanceReturnsNamelessSchema(t *testing.T) {
	// A class schema whose Name is empty falls back to the receiver's
	// type-node name in the sealed_field text — mirroring the runtime
	// handler's identical fallback.
	r := mirrorReg(t)
	minted := r.Types.MintTypeWithBehavior("AnonCls", core.TClass, nil)
	info := core.ClassTypeInfo{Fields: core.NewOrderedMap()}
	r.Defs.PushType("AnonCls", minted, core.NewClassType(minted, info))
	out := setClassInstanceReturns([]core.Value{core.NewAtom("zzz"), core.NewInteger(1), core.NewCarrier(minted)}, r)
	if len(out) != 0 {
		t.Fatalf("residual = %v, want empty", out)
	}
	found := false
	for _, d := range r.Check.Diagnostics {
		if d.Code == "sealed_field" && strings.Contains(d.Detail, "AnonCls") {
			found = true
		}
	}
	if !found {
		t.Errorf("nameless schema did not fall back to the type-node name: %+v", r.Check.Diagnostics)
	}
}

func TestGetNodeReturnsDynamicDisjunctSchema(t *testing.T) {
	r := mirrorReg(t)

	// A dynamic Record∪None receiver resolves a schema field GRADUALLY —
	// the model of a word that answers a record or none, as lang's stat
	// does.
	schema := core.NewOrderedMap()
	schema.Set("name", core.NewTypeLiteral(core.TString))
	schema.Set("size", core.NewTypeLiteral(core.TInteger))
	recv := core.NewDynamicCarrierValue(core.NewDisjunct([]core.Value{
		core.NewRecordType(schema), core.NewTypeLiteral(core.TNone),
	}))
	out := getNodeReturns([]core.Value{core.NewString("size"), recv}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TInteger) {
		t.Fatalf("schema field through the union = %v, want dynamic Integer", out)
	}
	// A field outside the schema keeps dynamic Any (an open map at run
	// time may carry it).
	out = getNodeReturns([]core.Value{core.NewString("bogus"), recv}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TAny) {
		t.Fatalf("unknown field through the union = %v, want dynamic Any", out)
	}
	// A dynamic union with NO record alternative (env's String∪None)
	// falls through unchanged.
	strUnion := core.NewDynamicCarrierValue(core.NewDisjunct([]core.Value{
		core.NewTypeLiteral(core.TString), core.NewTypeLiteral(core.TNone),
	}))
	out = getNodeReturns([]core.Value{core.NewString("size"), strUnion}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TAny) {
		t.Fatalf("recordless union = %v, want dynamic Any", out)
	}
	// A dynamic NON-disjunct receiver (plain dynamic Any) declines the
	// probe and keeps the fallback.
	out = getNodeReturns([]core.Value{core.NewString("size"), core.NewDynamicCarrier(core.TAny)}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TAny) {
		t.Fatalf("plain dynamic receiver = %v, want dynamic Any", out)
	}
}

// depthCallersFlexList is the integer 1 inside levels flex lists.
func depthCallersFlexList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewFlexList([]core.Value{v})
	}
	return v
}

// The check pass reads a flex member as an instance of its own — a copy.
// One nested past the bound has none, and the read is the member's carrier.
func TestGetNodeReturnsFlexMemberDepth(t *testing.T) {
	r := opsReg(t)

	over := depthCallersFlexList(core.MaxValueDepth + 1)
	out := getNodeReturns([]core.Value{core.NewString("f"), mapOf("f", over)}, r)
	if len(out) != 1 || core.IsConcrete(&out[0]) || !out[0].Parent().ConformsTo(core.TList) {
		t.Errorf("a flex member past the bound read as %.60v, want its carrier", out)
	}

	at := depthCallersFlexList(core.MaxValueDepth)
	out = getNodeReturns([]core.Value{core.NewString("f"), mapOf("f", at)}, r)
	if len(out) != 1 || !core.IsConcrete(&out[0]) || out[0].Data() == at.Data() {
		t.Errorf("a flex member at the bound read as %.60v, want a copy of its own", out)
	}
}

// getResourceReturns' decline arms: an instance whose type names no
// resource schema stays dynamic, and a schema field declared as a
// Function declines to a dynamic carrier (fn-valued reads are the
// method-shape path's concern).
func TestGetResourceReturnsDeclineArms(t *testing.T) {
	r := opsReg(t)
	// Miss: Integer names no resource schema.
	out := getResourceReturns([]core.Value{core.NewString("kind"), core.NewInteger(1)}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Fatalf("non-resource instance must stay dynamic, got %v", out)
	}
	// Function-typed schema field declines.
	ft := core.MintTestType("Ideal/FakeRes")
	fields := core.NewOrderedMap()
	fields.Set("run", core.NewTypeLiteral(core.TFunction))
	core.InstallDef(r, core.ResourceDefKey("FakeRes"),
		core.NewResourceType(ft, core.ResourceTypeInfo{Fields: fields, Name: "FakeRes"}))
	inst := core.NewValueRaw(ft, core.IntPayload{N: 1})
	out = getResourceReturns([]core.Value{core.NewString("run"), inst}, r)
	if len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Fatalf("a Function-typed field must decline to dynamic, got %v", out)
	}
	// Absent field: reads as None (the schema is closed).
	out = getResourceReturns([]core.Value{core.NewString("nope"), inst}, r)
	if len(out) != 1 || !out[0].Carrier() || !out[0].Parent().Equal(core.TNone) {
		t.Fatalf("an absent field must read as a None carrier, got %v", out)
	}
}

func TestSetResidualTypedCarrier(t *testing.T) {
	// childType extracts a carrier's ChildTypeInfo.Child (the read-narrowing
	// bound). NewCarrier(TList/TMap) sets Child=Any, so IsTypedList/IsTypedMap is
	// true even for a bare carrier — the DISTINCTION P2 makes is Child != Any.
	childType := func(v core.Value) core.Value {
		ci, err := core.AsChildType(v)
		if err != nil {
			t.Fatalf("residual has no ChildTypeInfo: %v", err)
		}
		return ci.Child
	}
	r := mirrorReg(t)
	// tagged is a value of elems with the element tag a typed binding gives
	// it (`def xs:[:Integer] [1 2 3]`).
	tagged := func(v core.Value) core.Value {
		v.SetElemConstraint(core.NewTypeLiteral(core.TInteger))
		return v
	}
	ints := func() []core.Value {
		return []core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)}
	}

	xs := tagged(core.NewList(ints()))
	lout := setListIndexReturns([]core.Value{core.NewInteger(0), core.NewInteger(9), xs}, r)
	// P2: the child narrows to the element type (read narrowing) ...
	if c := childType(lout[0]); !c.Equal(core.TInteger) {
		t.Errorf("typed-list set residual child = %v, want Integer", c.Parent())
	}
	// ... AND the elem pointer survives (chained-write enforcement, round-3 #3).
	if e, ok := lout[0].ElemConstraint(); !ok || !e.Equal(core.TInteger) {
		t.Errorf("typed-list set residual lost its elem pointer (chained writes would escape)")
	}

	m := tagged(mapOf("a", core.NewInteger(1)))
	mout := setMapTypedReturns([]core.Value{core.NewString("b"), core.NewInteger(2), m}, r)
	if c := childType(mout[0]); !c.Equal(core.TInteger) {
		t.Errorf("typed-map set residual child = %v, want Integer", c.Parent())
	}
	if e, ok := mout[0].ElemConstraint(); !ok || !e.Equal(core.TInteger) {
		t.Errorf("typed-map set residual lost its elem pointer")
	}

	// The negative: an untyped receiver keeps a bare Any-child carrier.
	u := core.NewList(ints())
	uout := setListIndexReturns([]core.Value{core.NewInteger(0), core.NewInteger(9), u}, r)
	if c := childType(uout[0]); !c.Parent().Equal(core.TAny) {
		t.Errorf("untyped-list set residual child = %v, want Any", c.Parent())
	}
	if _, ok := uout[0].ElemConstraint(); ok {
		t.Errorf("untyped-list set residual should carry no elem tag")
	}
}

// d2TypedContainerBound (Part B read narrowing) — its edge branches are not
// reachable through ordinary dispatch (the accessor callers gate on
// IsTypedMap/IsTypedList, and the disjunct-child read currently ends dynamic
// Any before reaching here), so pin them by direct call, the same discipline
// w3HandlerErr uses for dispatch-unreachable arms.
func TestD2TypedContainerBoundBranches(t *testing.T) {
	// Non-container → AsChildType errors → no bound.
	if _, ok := d2TypedContainerBound(core.NewInteger(5)); ok {
		t.Errorf("d2TypedContainerBound(Integer) should not produce a bound")
	}
	// Disjunct child → the bound preserves the disjunct verbatim.
	disj := core.NewDisjunct([]core.Value{core.NewTypeLiteral(core.TString), core.NewTypeLiteral(core.TInteger)})
	b, ok := d2TypedContainerBound(core.NewTypedMap(disj))
	if !ok || !core.IsDisjunct(&b) {
		t.Errorf("disjunct-typed-map bound = (%v, %v), want a disjunct carrier", b.Parent(), ok)
	}
	// Single-type child → a dynamic carrier. It binds child.Parent (the
	// element's SUPERTYPE — Integer→Number); the exact-type narrowing (R4) is
	// held back because it diverges the compiled/interpreted differential (see
	// d2TypedContainerBound). R2's write-check is exact regardless (it unifies
	// against the child value directly).
	b2, ok2 := d2TypedContainerBound(core.NewTypedMap(core.NewTypeLiteral(core.TInteger)))
	if !ok2 || core.IsConcrete(&b2) {
		t.Errorf("integer-typed-map bound = (%v, %v), want a dynamic carrier", b2.Parent(), ok2)
	}
}
