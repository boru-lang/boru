package pure

import (
	"testing"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// The check-mode models of the storage and accessor words — what a read
// or a write answers when the check pass runs it — on the receivers the
// language's own check pass handed them: a record schema, a typed carrier,
// a store or flex shape, a class carrier, a stored function, and the
// strict reads' guaranteed misses.

// wantDynamic fails t unless out is one dynamic carrier of a type that
// conforms to want.
func wantDynamic(t *testing.T, name string, out []core.Value, want *core.Type) {
	t.Helper()
	if len(out) != 1 || !core.IsDynamic(&out[0]) || !out[0].Parent().ConformsTo(want) {
		t.Errorf("%s = %v; want one dynamic %s", name, out, want)
	}
}

// wantStrict fails t unless out is one strict carrier of exactly want.
func wantStrict(t *testing.T, name string, out []core.Value, want *core.Type) {
	t.Helper()
	if len(out) != 1 || core.IsDynamic(&out[0]) || core.IsConcrete(&out[0]) || !out[0].Parent().Equal(want) {
		t.Errorf("%s = %v; want one strict carrier of %s", name, out, want)
	}
}

// deepListType is the type of a list of Integers nested n lists deep.
func deepListType(n int) core.Value {
	v := core.NewTypeLiteral(core.TInteger)
	for i := 0; i < n; i++ {
		v = core.NewTypedList(v)
	}
	return v
}

// classOf defines name on r as a class with the given fields, as name,
// type pairs.
func classOf(t *testing.T, r *core.Registry, name string, fields ...any) *core.Type {
	t.Helper()
	om := core.NewOrderedMap()
	for i := 0; i+1 < len(fields); i += 2 {
		om.Set(fields[i].(string), fields[i+1].(core.Value))
	}
	info := core.ClassTypeInfo{Fields: om, ID: r.GenerateObjectTypeID()}
	typ, err := r.DefineType(name, core.NewClassType(r.Types.MintType(info.ID, core.TClass), info))
	if err != nil {
		t.Fatalf("define %s: %v", name, err)
	}
	return typ
}

// TestGetReadModels pins get's read over each receiver the check pass
// hands it.
func TestGetReadModels(t *testing.T) {
	r := mirrorReg(t)
	key := func(k string) core.Value { return core.NewString(k) }
	ints := core.NewTypeLiteral(core.TInteger)

	// A computed key reads dynamic Any.
	wantDynamic(t, "a computed key", getNodeReturns([]core.Value{core.NewCarrier(core.TString), mapOf("a", core.NewInteger(1))}, r), core.TAny)

	// A record schema reads a field's declared type, and a field that is a
	// record itself reads as that record's schema, so a chained read
	// narrows too.
	inner := core.NewOrderedMap()
	inner.Set("m", core.NewTypeLiteral(core.TString))
	schema := core.NewOrderedMap()
	schema.Set("n", ints)
	schema.Set("fst", core.NewRecordType(inner))
	rec := core.NewRecordType(schema)
	wantDynamic(t, "a record's Integer field", getNodeReturns([]core.Value{key("n"), rec}, r), core.TInteger)
	nested := getNodeReturns([]core.Value{key("fst"), rec}, r)
	if len(nested) != 1 || !core.IsDynamic(&nested[0]) {
		t.Fatalf("a record's record field = %v; want one dynamic carrier", nested)
	}
	if rt, ok := nested[0].Data().(core.RecordTypeInfo); !ok || rt.Fields.Len() != 1 {
		t.Errorf("a record's record field reads %v; want the nested schema", nested[0].Data())
	}

	// A concrete map: a key it lacks reads as a strict None.
	wantStrict(t, "an absent key", getNodeReturns([]core.Value{key("zz"), mapOf("a", core.NewInteger(1))}, r), core.TNone)

	// A stored function value reads as itself, so the pass dispatches it as
	// the run does.
	fn := fnOf(t, types(core.TInteger), types(core.TInteger), "1")
	if out := getNodeReturns([]core.Value{key("f"), mapOf("f", fn)}, r); len(out) != 1 || out[0].String() != fn.String() {
		t.Errorf("a stored function = %v; want the function", out)
	}
	// A function-typed field with no definition behind it reads dynamic
	// Any (noted for the shaped-method window when it can be).
	wantDynamic(t, "a function-typed field", getNodeReturns([]core.Value{key("g"), mapOf("g", core.NewCarrier(core.TFunction))}, r), core.TAny)

	// A list field folds to the stored list, under an identity of its own.
	l := listOf(core.NewInteger(1), core.NewInteger(2))
	out := getNodeReturns([]core.Value{key("l"), mapOf("l", l)}, r)
	if len(out) != 1 || out[0].String() != "[1 2]" || core.IDOf(&out[0]) == core.IDOf(&l) {
		t.Errorf("a list field = %v; want the list under a fresh identity", out)
	}

	// A {:Integer} carrier reads its element's bound, dynamic.
	tm := TypedMapResidual(typedOver(mapOf("a", core.NewInteger(1)), ints))
	wantDynamic(t, "a {:Integer} carrier", getNodeReturns([]core.Value{key("a"), tm}, r), core.TNumber)
	// A [:Integer] carrier read by index too; a concrete list read past its
	// end reads as a strict None.
	tl := TypedListResidual(typedOver(listOf(core.NewInteger(1)), ints))
	wantDynamic(t, "a [:Integer] carrier", getIntKeyReturns([]core.Value{core.NewInteger(0), tl}, r), core.TNumber)
	wantStrict(t, "an index past the end", getIntKeyReturns([]core.Value{core.NewInteger(5), l}, r), core.TNone)

	// A {:Any} map has no element bound to narrow to.
	if _, ok := d2TypedContainerBound(core.NewTypedMap(core.NewTypeLiteral(core.TAny))); ok {
		t.Error("a {:Any} map gave an element bound")
	}

	// A quoted code element carries the stack effect of its analysed body.
	code := listOf(core.NewInteger(1), core.NewWord("add"), core.NewInteger(2))
	out = getIntKeyReturns([]core.Value{core.NewInteger(0), listOf(code)}, r)
	if len(out) != 1 {
		t.Fatalf("a quoted code element = %v; want one carrier", out)
	}
	if eff, ok := out[0].Data().(core.CodeEffectInfo); !ok || len(eff.Out) != 1 || !eff.Out[0].ConformsTo(core.TInteger) {
		t.Errorf("a quoted code element's effect = %v; want one Integer out", out[0].Data())
	}
}

// TestStoreAndFlexShapes pins the reads and writes over a shaped store and
// a shaped flex map: a key written through the shape reads back its bound,
// a deleted key widens to Any, and a key the shape never saw keeps the
// gradual Any.
func TestStoreAndFlexShapes(t *testing.T) {
	r := mirrorReg(t)
	key := func(k string) core.Value { return core.NewString(k) }

	// context in check mode is the live top layer's shape.
	shape := contextReturns(nil, r)
	if len(shape) != 1 {
		t.Fatalf("context = %v; want the layer's shape", shape)
	}
	if _, ok := check.StoreShapeOf(shape[0]); !ok {
		t.Fatalf("context = %v; want a store shape", shape[0])
	}
	sh := shape[0]
	if out := setStoreReturnsFn([]core.Value{key("k"), core.NewInteger(1), sh}, r); out != nil {
		t.Errorf("set into a store = %v; want nothing", out)
	}
	if out := getStoreReturnsFn([]core.Value{key("k"), sh}, r); len(out) != 1 || !out[0].Parent().ConformsTo(core.TInteger) {
		t.Errorf("get k after set k 1 = %v; want Integer", out)
	}
	wantDynamic(t, "a shaped read of k", getNodeReturns([]core.Value{key("k"), sh}, r), core.TInteger)
	wantDynamic(t, "a shaped read of a key never written", getNodeReturns([]core.Value{key("zz"), sh}, r), core.TAny)
	wantDynamic(t, "a shaped read with no registry", getNodeReturns([]core.Value{key("k"), sh}, nil), core.TAny)
	delStoreReturnsFn([]core.Value{key("k"), sh}, r)
	wantDynamic(t, "get k after del k", getStoreReturnsFn([]core.Value{key("k"), sh}, r), core.TAny)

	// A store with no shape reads the flat context record, and a key with
	// no record reads dynamic Any.
	plain := core.NewCarrier(core.TStore)
	wantDynamic(t, "an unrecorded key", getStoreReturnsFn([]core.Value{key("never"), plain}, r), core.TAny)
	r.Check.RecordContextSet("s", core.NewCarrier(core.TString))
	wantStrict(t, "a recorded key", getStoreReturnsFn([]core.Value{key("s"), plain}, r), core.TString)

	// set over a flex shape records the write and answers the receiver;
	// del widens the key; an unshaped flex map answers a fresh carrier.
	f := core.NewCarrier(core.TFlexMap)
	if out := setFlexMapReturns([]core.Value{key("b")}, r); len(out) != 1 || !out[0].Parent().Equal(core.TFlexMap) {
		t.Errorf("a short set = %v; want a FlexMap carrier", out)
	}
	if out := setFlexMapReturns([]core.Value{key("b"), core.NewInteger(2), f}, r); len(out) != 1 || !out[0].Parent().Equal(core.TFlexMap) {
		t.Errorf("set into an unshaped flex map = %v; want a FlexMap carrier", out)
	}
	out, err := runSrc(t, r, "flex {a:1} set b/q 2 get b/q")
	if err != nil {
		t.Fatal(err)
	}
	wantDynamic(t, "get b after set b 2 over a flex shape", out, core.TInteger)
	out, err = runSrc(t, r, "flex {a:1} del a/q get a/q")
	if err != nil {
		t.Fatal(err)
	}
	wantDynamic(t, "get a after del a over a flex shape", out, core.TAny)
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("the shaped reads and writes were flagged: %+v", r.Check.Diagnostics)
	}
}

// TestClassReadModels pins get and getr's read over a class carrier: a
// declared field reads its type, an undeclared one reads None (and getr
// flags the miss it raises), a method field reads dynamic Any, and an
// anonymous fn-shape field notes its shape.
func TestClassReadModels(t *testing.T) {
	r := mirrorReg(t)
	key := func(k string) core.Value { return core.NewString(k) }
	shape := core.NewFnUndef(core.FnUndefInfo{Sigs: []core.FnSigSpec{{
		Params:  []core.FnParam{{Type: core.TInteger}},
		Returns: []*core.Type{core.TInteger},
	}}})
	d := core.NewCarrier(classOf(t, r, "D",
		"a", core.NewTypeLiteral(core.TInteger),
		"f", core.NewTypeLiteral(core.TFunction),
		"op", shape))

	wantStrict(t, "a declared field", getObjectReturns([]core.Value{key("a"), d}, r), core.TInteger)
	wantStrict(t, "an undeclared field", getObjectReturns([]core.Value{key("zz"), d}, r), core.TNone)
	wantDynamic(t, "a method field", getObjectReturns([]core.Value{key("f"), d}, r), core.TAny)
	op := getObjectReturns([]core.Value{key("op"), d}, r)
	if len(op) != 1 {
		t.Fatalf("an fn-shape field = %v; want one carrier", op)
	}
	if s, ok := r.Check.FnShapeOf(core.IDOf(&op[0])); !ok || s.Arity != 1 {
		t.Errorf("an fn-shape field's carrier noted %+v, %v; want the one-parameter shape", s, ok)
	}

	if len(r.Check.Diagnostics) != 0 {
		t.Fatalf("get's reads were flagged: %+v", r.Check.Diagnostics)
	}
	getrObjectReturns([]core.Value{key("a"), d}, r)
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("getr of a declared field was flagged: %+v", r.Check.Diagnostics)
	}
	getrObjectReturns([]core.Value{key("zz"), d}, r)
	wantDiag(t, r, "not_found", `getr: field "zz" not found in object`)

	// A resource's declared field reads its type.
	rr := opsReg(t)
	fields := core.NewOrderedMap()
	fields.Set("s", core.NewTypeLiteral(core.TString))
	rr.Defs.Push(core.ResourceDefKey("Integer"), core.NewValueRaw(core.TResource, core.ResourceTypeInfo{Fields: fields}))
	wantStrict(t, "a resource's String field", getResourceReturns([]core.Value{key("s"), core.NewCarrier(core.TInteger)}, rr), core.TString)
}

// TestStrictReadMisses pins getr's mirrors of the misses it raises at run
// time: a key a concrete map lacks, a name read from a list, a field an Xml
// element never has, and a None parent. Outside check mode nothing is
// flagged.
func TestStrictReadMisses(t *testing.T) {
	key := func(k string) core.Value { return core.NewString(k) }
	m := mapOf("a", core.NewInteger(1))
	l := listOf(core.NewInteger(1), core.NewInteger(2))

	plain := opsReg(t)
	getrNodeReturns([]core.Value{key("zz"), m}, plain)
	getrNoneReturns([]core.Value{key("a"), core.NewCarrier(core.TNone)}, plain)
	getrXmlReturns([]core.Value{key("bogus"), core.NewCarrier(core.TXml)}, plain)
	if len(plain.Check.Diagnostics) != 0 {
		t.Errorf("outside check mode a miss was flagged: %+v", plain.Check.Diagnostics)
	}

	r := mirrorReg(t)
	getrNodeReturns([]core.Value{key("zz"), m}, r)
	wantDiag(t, r, "not_found", `getr: key "zz" not found in map`)
	getrNodeReturns([]core.Value{key("b"), l}, r)
	wantDiag(t, r, "getr_error", "getr: expected a map, got List")

	r = mirrorReg(t)
	if out := getrNoneReturns([]core.Value{key("a"), core.NewDynamicCarrier(core.TNone)}, r); len(out) != 0 || len(r.Check.Diagnostics) != 0 {
		t.Errorf("getr over a maybe-None = %v, %+v; want nothing and no flag", out, r.Check.Diagnostics)
	}
	getrNoneReturns([]core.Value{key("a"), core.NewCarrier(core.TNone)}, r)
	wantDiag(t, r, "not_found", "getr: parent is None")

	r = mirrorReg(t)
	x := core.NewCarrier(core.TXml)
	wantDynamic(t, "getr of a computed key over Xml", getrXmlReturns([]core.Value{core.NewCarrier(core.TString), x}, r), core.TAny)
	wantStrict(t, "getr tag", getrXmlReturns([]core.Value{key("tag"), x}, r), core.TString)
	wantStrict(t, "getr attr", getrXmlReturns([]core.Value{key("attr"), x}, r), core.TMap)
	wantStrict(t, "getr cren", getrXmlReturns([]core.Value{key("cren"), x}, r), core.TList)
	wantDynamic(t, "getr over the Xml type itself", getrXmlReturns([]core.Value{key("bogus"), core.NewTypeLiteral(core.TXml)}, r), core.TAny)
	if len(r.Check.Diagnostics) != 0 {
		t.Fatalf("a known field, or a read over the type itself, was flagged: %+v", r.Check.Diagnostics)
	}
	getrXmlReturns([]core.Value{key("bogus"), x}, r)
	wantDiag(t, r, "not_found", `getr: Xml has no field "bogus" (tag / attr / cren)`)
}

// TestRemovalAndWriteMirrors pins the check-mode mirrors of the writes the
// run refuses — del of a class field or a list element, a set the class
// schema rejects — and the residual a del from a {:T} map answers.
func TestRemovalAndWriteMirrors(t *testing.T) {
	key := func(k string) core.Value { return core.NewString(k) }
	r := mirrorReg(t)
	c := core.NewCarrier(classOf(t, r, "C", "a", core.NewTypeLiteral(core.TInteger)))

	delClassInstanceReturns([]core.Value{key("a"), c}, r)
	wantDiag(t, r, "type_error", "del: C fields are sealed")
	r = mirrorReg(t)
	delListReturns([]core.Value{core.NewInteger(0), listOf(core.NewInteger(1))}, r)
	wantDiag(t, r, "type_error", "del: cannot remove an element of a List by index")

	r = mirrorReg(t)
	c = core.NewCarrier(classOf(t, r, "C", "a", core.NewTypeLiteral(core.TInteger)))
	// A receiver with no class schema, and a conforming value, say nothing.
	setClassInstanceReturns([]core.Value{key("a"), core.NewInteger(1), core.NewCarrier(core.TFloat)}, r)
	setClassInstanceReturns([]core.Value{key("a"), core.NewInteger(1), c}, r)
	if len(r.Check.Diagnostics) != 0 {
		t.Fatalf("a write the run accepts was flagged: %+v", r.Check.Diagnostics)
	}
	setClassInstanceReturns([]core.Value{key("a"), core.NewString("x"), c}, r)
	wantDiag(t, r, "type_error", `set: field "a"`)

	ints := core.NewTypeLiteral(core.TInteger)
	tm := typedOver(mapOf("a", core.NewInteger(1)), ints)
	out := delMapTypedReturns([]core.Value{key("a"), tm}, r)
	if len(out) != 1 || !out[0].Parent().ConformsTo(core.TMap) {
		t.Fatalf("del from a {:Integer} = %v; want a Map carrier", out)
	}
	if _, ok := out[0].ElemConstraint(); !ok {
		t.Error("del from a {:Integer} lost the element tag")
	}
	if out := delMapTypedReturns([]core.Value{key("a")}, r); len(out) != 1 || !out[0].Parent().Equal(core.TMap) {
		t.Errorf("a short del = %v; want a Map carrier", out)
	}
	if out := TypedMapResidual(core.NewCarrier(core.TMap)); !out.Parent().Equal(core.TMap) {
		t.Errorf("the residual of an untagged map = %v; want a Map carrier", out)
	} else if _, ok := out.ElemConstraint(); ok {
		t.Error("the residual of an untagged map carries a tag")
	}
}

// TestMergeReTagging pins the re-tag a merge applies to its rebuilt result:
// the operand with a tag is the one whose tag applies, a map or list result
// is checked against it and tagged, anything else passes through, and an
// entry that does not conform, or one nested past the bound, is refused.
func TestMergeReTagging(t *testing.T) {
	r := opsReg(t)
	ints := core.NewTypeLiteral(core.TInteger)
	plain := mapOf("a", core.NewInteger(1))
	tagged := typedOver(mapOf("a", core.NewInteger(1)), ints)

	if got := TypedMergeOperand(tagged, plain); got.String() != tagged.String() {
		t.Errorf("TypedMergeOperand(tagged, plain) = %v; want the tagged operand", got)
	}
	if got := TypedMergeOperand(plain, tagged); got.String() != tagged.String() {
		t.Errorf("TypedMergeOperand(plain, tagged) = %v; want the tagged operand", got)
	}
	if neither := TypedMergeOperand(plain, plain); neither.String() != plain.String() {
		t.Errorf("TypedMergeOperand(plain, plain) = %v; want the second operand", neither)
	} else if _, ok := neither.ElemConstraint(); ok {
		t.Error("two untagged operands gave a tag")
	}

	same := func(name string, got core.Value, err error, want core.Value) {
		t.Helper()
		if err != nil || got.String() != want.String() {
			t.Errorf("%s = %v, %v; want %v unchanged", name, got, err, want)
		}
	}
	got, err := ReTagContainer(r, plain, mapOf("b", core.NewString("x")), "merge")
	same("an untagged operand", got, err, mapOf("b", core.NewString("x")))
	got, err = ReTagContainer(r, tagged, core.NewInteger(7), "merge")
	same("a scalar result", got, err, core.NewInteger(7))

	for name, result := range map[string]core.Value{
		"a map result":  mapOf("a", core.NewInteger(1), "b", core.NewInteger(2)),
		"a list result": listOf(core.NewInteger(1), core.NewInteger(2)),
	} {
		got, err := ReTagContainer(r, tagged, result, "merge")
		if err != nil || got.String() != result.String() {
			t.Errorf("%s = %v, %v; want %v", name, got, err, result)
		}
	}
	_, err = ReTagContainer(r, tagged, mapOf("b", core.NewString("x")), "merge")
	wantErrText(t, refusal(t, err, "type_error"), "merge: a merged value does not conform to element type Integer")

	// An element type the check walks into: a list type nested past the
	// bound, held against a list as deep.
	deep := typedOver(mapOf(), deepListType(core.MaxValueDepth+1))
	_, err = ReTagContainer(r, deep, mapOf("k", depthList(core.MaxValueDepth+1)), "merge")
	if be := refusal(t, err, "evaluation_limit"); be.Src != "merge" {
		t.Errorf("the refusal names %q; want merge", be.Src)
	}
}
