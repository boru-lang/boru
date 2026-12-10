package pure

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Coverage for the error/edge arms of the storage words (`set` / `get` /
// `context`) and their check-mode ReturnsFn narrowers in
// storage.go. The container handlers are driven directly with
// crafted args (wrong-type containers, type-literals) so each reject arm
// fires; the ReturnsFn narrowers are pure functions called directly with
// crafted carriers.

// w9XmlTaggedInt is a malformed value: an Integer payload tagged as Xml.
// AdoptIntoFlex routes it to the Xml branch, where FlexDeepCopy fails
// (xmlParts can't read an IntPayload) — exercising the adopt error arm.
func w9XmlTaggedInt() core.Value {
	v := core.NewInteger(7)
	v.SetParent(core.TXml)
	return v
}

func TestW9SetContainerRejects(t *testing.T) {
	r := opsReg(t)

	// setMapHandler: non-concrete map receiver.
	_, err := setMapHandler([]core.Value{core.NewString("k"), core.NewInteger(1), core.NewTypeLiteral(core.TMap)}, nil, nil, r)
	wantErrText(t, err, "")

	// setClassInstanceHandler: type literal receiver.
	_, err = setClassInstanceHandler([]core.Value{core.NewString("f"), core.NewInteger(1), core.NewTypeLiteral(core.TClass)}, nil, nil, r)
	wantErrText(t, err, "type literal")

	// setClassInstanceHandler: concrete non-class receiver.
	_, err = setClassInstanceHandler([]core.Value{core.NewString("f"), core.NewInteger(1), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "class instance")

	// setClassInstanceHandler: undeclared field on a nameless class → the
	// container-name fallback fires, then sealed_field.
	ct := &core.ClassTypeInfo{Name: "", Fields: core.NewOrderedMap()}
	inst := core.ClassInstanceInfo{TypeRef: ct, Fields: core.NewOrderedMap()}
	_, err = setClassInstanceHandler([]core.Value{core.NewString("undeclared"), core.NewInteger(1), core.NewClassInstance(core.TClass, inst)}, nil, nil, r)
	wantErrText(t, err, "is not a field")

	// setFlexMapHandler: non-FlexMap receiver, then adopt failure.
	_, err = setFlexMapHandler([]core.Value{core.NewString("k"), core.NewInteger(1), core.NewTypeLiteral(core.TFlexMap)}, nil, nil, r)
	wantErrText(t, err, "expected a FlexMap")
	fm := valueOf(t, opsReg(t), "flex {a:1}")
	_, err = setFlexMapHandler([]core.Value{core.NewString("k"), w9XmlTaggedInt(), fm}, nil, nil, r)
	wantErrText(t, err, "flex")

	// setFlexListHandler: non-FlexList receiver, then adopt failure.
	_, err = setFlexListHandler([]core.Value{core.NewInteger(0), core.NewInteger(1), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "expected a FlexList")
	fl := valueOf(t, opsReg(t), "flex [1 2 3]")
	_, err = setFlexListHandler([]core.Value{core.NewInteger(0), w9XmlTaggedInt(), fl}, nil, nil, r)
	wantErrText(t, err, "flex")

	// setFlexXmlHandler: non-FlexXml receiver, then a non-String value is
	// coerced to String (the val.Is(TString) arm).
	_, err = setFlexXmlHandler([]core.Value{core.NewString("a"), core.NewInteger(1), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "expected a FlexXml")
	fx := valueOf(t, opsReg(t), "flex <a>hi</a>")
	out, xerr := setFlexXmlHandler([]core.Value{core.NewString("count"), core.NewInteger(99), fx}, nil, nil, r)
	if xerr != nil {
		t.Fatalf("setFlexXml coerce: %v", xerr)
	}
	if len(out) != 1 {
		t.Fatalf("setFlexXml coerce: expected receiver back, got %v", out)
	}

	// setListHandler: non-integer index, then non-concrete list.
	_, err = setListHandler([]core.Value{core.NewTypeLiteral(core.TInteger), core.NewInteger(1), listOf(core.NewInteger(0))}, nil, nil, r)
	wantErrText(t, err, "concrete Integer index")
	_, err = setListHandler([]core.Value{core.NewInteger(0), core.NewInteger(1), core.NewTypeLiteral(core.TList)}, nil, nil, r)
	wantErrText(t, err, "")

	// setStoreHandler: non-Store receiver.
	_, err = setStoreHandler([]core.Value{core.NewString("k"), core.NewInteger(1), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "expected a Store")
}

func TestW9GetContainerRejects(t *testing.T) {
	r := opsReg(t)

	// getXmlHandler: non-Xml receiver, then an unknown key reads None.
	_, err := getXmlHandler([]core.Value{core.NewString("tag"), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "non-Xml")
	xml := valueOf(t, opsReg(t), "<a>hi</a>")
	out, xerr := getXmlHandler([]core.Value{core.NewString("bogus"), xml}, nil, nil, r)
	if xerr != nil || len(out) != 1 || !out[0].Is(core.TNone) {
		t.Fatalf("getXml unknown key: out=%v err=%v", out, xerr)
	}

	// getNodeHandler: type-literal receiver.
	_, err = getNodeHandler([]core.Value{core.NewString("a"), core.NewTypeLiteral(core.TMap)}, nil, nil, r)
	wantErrText(t, err, "type literal")

	// getObjectHandler: type-literal receiver.
	_, err = getObjectHandler([]core.Value{core.NewString("a"), core.NewTypeLiteral(core.TClass)}, nil, nil, r)
	wantErrText(t, err, "type literal")

	// getObjectHandler via the mutable-map branch: present key returns the
	// value, absent key reads None.
	m := mapOf("a", core.NewInteger(1))
	out, oerr := getObjectHandler([]core.Value{core.NewString("a"), m}, nil, nil, r)
	if oerr != nil || len(out) != 1 {
		t.Fatalf("getObject present: out=%v err=%v", out, oerr)
	}
	if n, _ := core.AsInteger(out[0]); n != 1 {
		t.Fatalf("getObject present: a = %d, want 1", n)
	}
	out, oerr = getObjectHandler([]core.Value{core.NewString("zzz"), m}, nil, nil, r)
	if oerr != nil || len(out) != 1 || !out[0].Is(core.TNone) {
		t.Fatalf("getObject absent: out=%v err=%v", out, oerr)
	}

	// getObjectHandler via the Resource branch: missing field reads None.
	ri := core.NewValueRaw(core.TResource, core.ResourceInstanceInfo{Fields: core.NewOrderedMap()})
	out, oerr = getObjectHandler([]core.Value{core.NewString("nope"), ri}, nil, nil, r)
	if oerr != nil || len(out) != 1 || !out[0].Is(core.TNone) {
		t.Fatalf("getObject resource absent: out=%v err=%v", out, oerr)
	}

	// getStoreHandler: non-Store receiver.
	_, err = getStoreHandler([]core.Value{core.NewString("k"), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "expected a Store")
}

func TestW9ContextArms(t *testing.T) {
	r := opsReg(t)
	for r.Contexts.Top() != nil {
		r.Contexts.Pop()
	}

	// contextHandler with no active context errors.
	_, err := contextHandler(nil, nil, nil, r)
	wantErrText(t, err, "no active context")

	// contextReturns with no context (and not compiling) yields a bare
	// Store carrier.
	out := contextReturns(nil, r)
	if len(out) != 1 || !out[0].Is(core.TStore) {
		t.Fatalf("contextReturns nil-context: %v", out)
	}

	// getStoreReturnsFn with too few args yields dynamic(Any).
	out = getStoreReturnsFn([]core.Value{core.NewString("k")}, r)
	if len(out) != 1 {
		t.Fatalf("getStoreReturnsFn short args: %v", out)
	}
}

func TestW9RecordSchemaFieldReturns(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("a", core.NewInteger(1))
	fields.Set("f", core.NewCarrier(core.TFunction))
	rt := core.RecordTypeInfo{Fields: fields}

	// Absent key → dynamic(Any).
	if out := recordSchemaFieldReturns(rt, core.NewString("z")); len(out) != 1 {
		t.Fatalf("absent key: %v", out)
	}
	// Function-typed field → dynamic(Any).
	if out := recordSchemaFieldReturns(rt, core.NewString("f")); len(out) != 1 {
		t.Fatalf("function field: %v", out)
	}
}

func TestW9GetNodeReturnsArms(t *testing.T) {
	r := opsReg(t)

	// Wrong arity → dynamic.
	if out := getNodeReturns([]core.Value{core.NewString("k")}, r); len(out) != 1 {
		t.Fatalf("arity: %v", out)
	}

	// Carrier of a minted record type → schema field lookup.
	recType := core.NewRecordType(func() *core.OrderedMap {
		om := core.NewOrderedMap()
		om.Set("a", core.NewInteger(1))
		return om
	}())
	carrier := core.NewCarrier(&recType)
	if out := getNodeReturns([]core.Value{core.NewString("a"), carrier}, r); len(out) != 1 {
		t.Fatalf("record carrier: %v", out)
	}

	// Concrete Options receiver conforms to Map but AsMap fails → dynamic.
	if out := getNodeReturns([]core.Value{core.NewString("k"), core.NewOptionsType(core.NewOrderedMap())}, r); len(out) != 1 {
		t.Fatalf("options: %v", out)
	}

	// Function-typed field with r==nil → dynamic (the non-noted arm).
	// A carrier of TFunction has Parent conforming to TFunction (a bare
	// type literal does not — its Parent is the meta-type).
	fnMap := mapOf("f", core.NewCarrier(core.TFunction))
	if out := getNodeReturns([]core.Value{core.NewString("f"), fnMap}, nil); len(out) != 1 {
		t.Fatalf("function field r==nil: %v", out)
	}
}

func TestW9GetIntKeyReturnsArms(t *testing.T) {
	r := opsReg(t)

	// Non-integer key over a concrete list → dynamic (AsInteger fails).
	if out := getIntKeyReturns([]core.Value{core.NewString("x"), listOf(core.NewInteger(1))}, r); len(out) != 1 {
		t.Fatalf("non-int key: %v", out)
	}

	// List-conforming but non-list payload (a TableType) → dynamic.
	tbl := core.NewTableType(core.RecordTypeInfo{Fields: core.NewOrderedMap()})
	if out := getIntKeyReturns([]core.Value{core.NewInteger(0), tbl}, r); len(out) != 1 {
		t.Fatalf("table-type: %v", out)
	}

	// Dispatch-bearing element (Function carrier) → dynamic.
	if out := getIntKeyReturns([]core.Value{core.NewInteger(0), listOf(core.NewCarrier(core.TFunction))}, r); len(out) != 1 {
		t.Fatalf("function element: %v", out)
	}
}

func TestW9GetObjectResourceReturnsArms(t *testing.T) {
	r := opsReg(t)

	// getObjectReturns guard: wrong arity.
	if out := getObjectReturns([]core.Value{core.NewString("k")}, r); len(out) != 1 {
		t.Fatalf("getObjectReturns arity: %v", out)
	}

	// getObjectReturns over a non-class type binding → dynamic (AsClassType
	// fails on the refine body).
	fooCarrier := core.NewCarrier(defType(t, r, "Foo", "refine Integer"))
	if out := getObjectReturns([]core.Value{core.NewString("x"), fooCarrier}, r); len(out) != 1 {
		t.Fatalf("non-class body: %v", out)
	}

	// getResourceReturns guard: wrong arity.
	if out := getResourceReturns([]core.Value{core.NewString("k")}, r); len(out) != 1 {
		t.Fatalf("getResourceReturns arity: %v", out)
	}

	// getResourceReturns: no resource type bound for the carrier's name.
	if out := getResourceReturns([]core.Value{core.NewString("x"), core.NewCarrier(core.TFloat)}, r); len(out) != 1 {
		t.Fatalf("no resource binding: %v", out)
	}

	// getResourceReturns: a resource type whose field is Function-typed →
	// dynamic. Bind the resource type under the carrier type's leaf name,
	// at the hidden key a Resource's schema is found by
	// (core.LookupResourceTypeByName).
	rr := opsReg(t)
	fom := core.NewOrderedMap()
	fom.Set("f", core.NewCarrier(core.TFunction))
	rr.Defs.Push(core.ResourceDefKey("Integer"), core.NewValueRaw(core.TResource, core.ResourceTypeInfo{Fields: fom}))
	if out := getResourceReturns([]core.Value{core.NewString("f"), core.NewCarrier(core.TInteger)}, rr); len(out) != 1 {
		t.Fatalf("resource function field: %v", out)
	}
	// A key not in the resource schema reads None.
	if out := getResourceReturns([]core.Value{core.NewString("missing"), core.NewCarrier(core.TInteger)}, rr); len(out) != 1 {
		t.Fatalf("resource absent field: %v", out)
	}
}

func TestDelContainerRejects(t *testing.T) {
	r := opsReg(t)

	// delMapHandler: non-concrete map receiver.
	_, err := delMapHandler([]core.Value{core.NewString("k"), core.NewTypeLiteral(core.TMap)}, nil, nil, r)
	wantErrText(t, err, "")

	// delFlexMapHandler: non-FlexMap receiver.
	_, err = delFlexMapHandler([]core.Value{core.NewString("k"), core.NewTypeLiteral(core.TFlexMap)}, nil, nil, r)
	wantErrText(t, err, "expected a FlexMap")
}

func TestW8SetFlexListNonIntIndex(t *testing.T) {
	r := opsReg(t)
	out, err := runSrc(t, r, `flex [1 2 3]`)
	if err != nil || len(out) != 1 {
		t.Fatalf("build flexlist: err=%v len=%d", err, len(out))
	}
	flexVal := out[0]
	// args: index, newVal, container. A non-integer index errors.
	_, herr := setFlexListHandler([]core.Value{core.NewString("notint"), core.NewInteger(9), flexVal}, nil, nil, r)
	if herr == nil {
		t.Fatal("set on a FlexList with a non-integer index must error")
	}
}

// The storage words' check-mode models answer with no registry: context's
// a Store carrier, del's over a FlexMap a FlexMap carrier — and over an
// unshaped receiver a fresh one.
func TestStorageReturnsWithoutARegistry(t *testing.T) {
	if out := contextReturns(nil, nil); len(out) != 1 || !out[0].Carrier() || !out[0].Parent().Equal(core.TStore) {
		t.Fatalf("contextReturns(nil) = %v, want a Store carrier", out)
	}
	if out := delFlexMapReturns(nil, nil); len(out) != 1 || !out[0].Carrier() || !out[0].Parent().Equal(core.TFlexMap) {
		t.Fatalf("delFlexMapReturns(nil) = %v, want a FlexMap carrier", out)
	}
	r := opsReg(t)
	if out := delFlexMapReturns([]core.Value{core.NewString("a"), core.NewCarrier(core.TFlexMap)}, r); len(out) != 1 || !out[0].Parent().Equal(core.TFlexMap) {
		t.Fatalf("delFlexMapReturns over an unshaped receiver = %v, want a fresh FlexMap carrier", out)
	}
}

// set copies the value it stores: into a flex container a plain value is
// copied in (core.AdoptIntoFlex), and into a plain one any flex inside is
// copied out (core.AdoptIntoNode). A value nested past the depth bound is
// refused there as every walk refuses it — evaluation_limit, naming set
// (CopyRefusal; lang/spec/edge-containers-2.tsv) — and one at the bound is
// stored. push and unshift, which copy the same way, are the list set's
// (TestTheListWritesRefuseAValuePastTheBound, in listops_test.go).
func TestSetRefusesAValuePastTheBound(t *testing.T) {
	r := opsReg(t)
	key, zero := core.NewString("k"), core.NewInteger(0)
	writes := []struct {
		name string
		run  func(v core.Value) ([]core.Value, error)
	}{
		{"set into a map", func(v core.Value) ([]core.Value, error) {
			return setMapHandler([]core.Value{key, v, core.NewMap(core.NewOrderedMap())}, nil, nil, r)
		}},
		{"set into a list", func(v core.Value) ([]core.Value, error) {
			return setListHandler([]core.Value{zero, v, core.NewList([]core.Value{zero})}, nil, nil, r)
		}},
		{"set into a flex map", func(v core.Value) ([]core.Value, error) {
			return setFlexMapHandler([]core.Value{key, v, core.NewFlexMap(core.NewOrderedMap())}, nil, nil, r)
		}},
		{"set into a flex list", func(v core.Value) ([]core.Value, error) {
			return setFlexListHandler([]core.Value{zero, v, core.NewFlexList([]core.Value{zero})}, nil, nil, r)
		}},
	}
	at, past := depthList(core.MaxValueDepth), depthList(core.MaxValueDepth+1)
	for _, w := range writes {
		if out, err := w.run(at); err != nil || len(out) != 1 {
			t.Errorf("%s at the bound: %v, %v; want the container", w.name, out, err)
		}
		out, err := w.run(past)
		var be *core.BoruError
		if !core.IsValueTooDeep(err) || !errors.As(err, &be) || be.Src != "set" {
			t.Errorf("%s one past the bound: %v, %v; want evaluation_limit naming set", w.name, out, err)
		}
	}
}
