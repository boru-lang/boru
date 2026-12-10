package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The arms of the storage and accessor words that the whole language
// reached before the words moved here (lang's corpus and tests ran them
// through import, def, class and the check pass), each pinned on pure
// alone: the reads over a module namespace and its descriptor, the Xml and
// class arms of get, getr and has, the writes that keep an element tag, the
// in-place deletes, and the check-mode mirrors of all of them.

// moduleOf is the descriptor of the file module m, which exports M and N.
func moduleOf() core.Value {
	return core.NewModuleInstance(core.ModuleDesc{
		Ref: "m", Kind: "file", File: "/src/m.boru", Folder: "/src",
		Exports: map[string]*core.OrderedMap{"N": nil, "M": nil},
	})
}

// nsOf is what import binds for the export M of moduleOf: a map of its
// one field, a=1, carrying the module-namespace facet.
func nsOf() core.Value {
	fields := core.NewOrderedMap()
	fields.Set("a", core.NewInteger(1))
	return core.WithModuleNS(core.NewMap(fields), "M", moduleOf())
}

// diagsOf is the details of the diagnostics with code on r.
func diagsOf(r *core.Registry, code string) []string {
	var out []string
	for _, d := range r.Check.Diagnostics {
		if d.Code == code {
			out = append(out, d.Detail)
		}
	}
	return out
}

// wantDiag fails t unless r holds exactly one diagnostic with code, and its
// detail contains detail.
func wantDiag(t *testing.T, r *core.Registry, code, detail string) {
	t.Helper()
	got := diagsOf(r, code)
	if len(got) != 1 || !strings.Contains(got[0], detail) {
		t.Errorf("%s diagnostics = %q; want one that says %q", code, got, detail)
	}
}

// runCases runs each source on r and wants its canonical result, or an
// error containing what follows "ERROR:".
func runCases(t *testing.T, r *core.Registry, cases [][2]string) {
	t.Helper()
	for _, c := range cases {
		got := evalOn(t, r, c[0])
		if frag, ok := strings.CutPrefix(c[1], "ERROR:"); ok {
			if !strings.HasPrefix(got, "ERROR:") || !strings.Contains(got, frag) {
				t.Errorf("%s = %s; want an error containing %q", c[0], got, frag)
			}
			continue
		}
		if got != c[1] {
			t.Errorf("%s = %s; want %s", c[0], got, c[1])
		}
	}
}

// TestReadsOverAModuleNamespace pins get, getr and has over what import
// binds: the exports read as a map's fields, the facet answers $name and
// $module, a missing export is the module's miss, and the descriptor
// $module names reads its five fields.
func TestReadsOverAModuleNamespace(t *testing.T) {
	r := opsReg(t)
	r.Defs.Push("m", nsOf())
	runCases(t, r, [][2]string{
		{"m get a/q", "1"},
		{"m get $name/q", "'M'"},
		{"m getr $name/q", "'M'"},
		{"m getr zz/q", `ERROR:export "zz" not found in module`},
		{"m has $name/q", "true"},
		{"m has $module/q", "true"},
		{"m has zz/q", "false"},
		{"(m get $module/q) get name/q", "'m'"},
		{"(m get $module/q) get file/q", "'/src/m.boru'"},
		{"(m get $module/q) get folder/q", "'/src'"},
		{"(m get $module/q) get exports/q", "['M' 'N']"},
		{"(m get $module/q) has kind/q", "true"},
		{"(m get $module/q) has zzz/q", "false"},
	})
}

// TestModuleNamespaceLookups pins the helpers behind those reads on the
// values import never binds: a facet on a value that is not a map has no
// fields, and a value with no facet answers nothing.
func TestModuleNamespaceLookups(t *testing.T) {
	ns := nsOf()
	odd := core.WithModuleNS(core.NewInteger(1), "X", moduleOf())
	if ModuleNSFields(core.NewInteger(1)) != nil || ModuleNSFields(odd) != nil {
		t.Error("a value with no facet, or a facet on a non-map, has export fields")
	}
	if f := ModuleNSFields(ns); f == nil || f.Len() != 1 {
		t.Errorf("the namespace's fields = %v; want its one export", f)
	}
	if _, ok := ModuleExportGet(core.NewInteger(1), "a"); ok {
		t.Error("a value with no facet answered an export")
	}
	if _, ok := ModuleExportGet(odd, "a"); ok {
		t.Error("a facet on a non-map answered an export")
	}
	if v, ok := ModuleExportGet(ns, "$module"); !ok || !v.Parent().Equal(core.TModule) {
		t.Errorf("$module = %v, %v; want the Module descriptor", v, ok)
	}
	if v, ok := ModuleExportGet(ns, "a"); !ok || v.String() != "1" {
		t.Errorf("a = %v, %v; want the export 1", v, ok)
	}
}

// TestModuleNamespaceReadModels pins the check-mode reads over a
// namespace: an export reads as itself (a function export stays callable),
// and a missing export or a computed key reads as strict Any, which getr
// also flags as the miss it raises at run time.
func TestModuleNamespaceReadModels(t *testing.T) {
	r := mirrorReg(t)
	ns := nsOf()
	key := func(k string) core.Value { return core.NewString(k) }
	computed := core.NewCarrier(core.TString)

	strictAny := func(name string, out []core.Value, ok bool) {
		t.Helper()
		if !ok || len(out) != 1 || !out[0].Parent().Equal(core.TAny) || core.IsDynamic(&out[0]) {
			t.Errorf("%s = %v, %v; want one strict Any", name, out, ok)
		}
	}
	if out, ok := moduleNSGetReturns([]core.Value{key("a"), ns}); !ok || len(out) != 1 || out[0].String() != "1" {
		t.Errorf("get a = %v, %v; want the export", out, ok)
	}
	out, ok := moduleNSGetReturns([]core.Value{key("zz"), ns})
	strictAny("get zz", out, ok)
	out, ok = moduleNSGetReturns([]core.Value{computed, ns})
	strictAny("get of a computed key", out, ok)

	if out, ok := moduleNSGetrReturns([]core.Value{key("a"), ns}, r); !ok || len(out) != 1 || out[0].String() != "1" {
		t.Errorf("getr a = %v, %v; want the export", out, ok)
	}
	out, ok = moduleNSGetrReturns([]core.Value{computed, ns}, r)
	strictAny("getr of a computed key", out, ok)
	if len(r.Check.Diagnostics) != 0 {
		t.Errorf("a present export or a computed key was flagged: %+v", r.Check.Diagnostics)
	}
	out, ok = moduleNSGetrReturns([]core.Value{key("zz"), ns}, r)
	strictAny("getr zz", out, ok)
	wantDiag(t, r, "not_found", `getr: export "zz" not found in module`)

	// Outside check mode the read is the same and nothing is flagged.
	plain := opsReg(t)
	out, ok = moduleNSGetrReturns([]core.Value{key("zz"), ns}, plain)
	strictAny("getr zz outside check mode", out, ok)
	if len(plain.Check.Diagnostics) != 0 {
		t.Errorf("outside check mode a miss was flagged: %+v", plain.Check.Diagnostics)
	}

	// get and getr's read models over any container ask the namespace first.
	if out := getNodeReturns([]core.Value{key("a"), ns}, r); len(out) != 1 || out[0].String() != "1" {
		t.Errorf("getNodeReturns over the namespace = %v; want the export", out)
	}
	if out := getrNodeReturns([]core.Value{key("a"), ns}, r); len(out) != 1 || out[0].String() != "1" {
		t.Errorf("getrNodeReturns over the namespace = %v; want the export", out)
	}
}

// TestHasOverEachContainer pins has over the containers whose arms the
// language reached: a list by index, an Xml element's three fields, a class
// instance's declared fields, and none.
func TestHasOverEachContainer(t *testing.T) {
	r := opsReg(t)
	defineClass(t, r, "C")
	runCases(t, r, [][2]string{
		{"[10 20] has 1", "true"},
		{"[10 20] has 2", "false"},
		{"[10 20] has (0 sub 1)", "false"},
		{"<a/> has tag/q", "true"},
		{"<a/> has attr/q", "true"},
		{"<a/> has cren/q", "true"},
		{"<a/> has nope/q", "false"},
		{"(make C {a:1}) has a/q", "true"},
		{"(make C {a:1}) has b/q", "false"},
		{"none has a/q", "false"},
	})
}

// TestReadsOverXmlClassAndList pins get and getr over an Xml element, a
// class instance and a list read by name: get reads none for what is not
// bound, where getr raises.
func TestReadsOverXmlClassAndList(t *testing.T) {
	r := opsReg(t)
	defineClass(t, r, "C")
	runCases(t, r, [][2]string{
		{`<a x="1">hi</a> get tag/q`, "'a'"},
		{`<a x="1">hi</a> get attr/q`, "{x:'1'}"},
		{`<a x="1">hi</a> get cren/q`, "['hi']"},
		{`<a x="1">hi</a> getr tag/q`, "'a'"},
		{`<a x="1">hi</a> getr attr/q`, "{x:'1'}"},
		{`<a x="1">hi</a> getr cren/q`, "['hi']"},
		{`<a/> getr nope/q`, `ERROR:getr: Xml has no field "nope" (tag / attr / cren)`},
		{"(make C {a:1}) get a/q", "1"},
		{"(make C {a:1}) get b/q", "None"},
		{"(make C {a:1}) getr a/q", "1"},
		{"(make C {a:1}) getr b/q", `ERROR:getr: field "b" not found in object`},
		{"[1 2] get b/q", "None"},
		{"[1 2] getr b/q", "ERROR:getr: expected a map, got List"},
	})
	// A resource instance's field reads as itself.
	out, err := getObjectHandler([]core.Value{core.NewString("kind"), entityInst()}, nil, nil, r)
	if err != nil || len(out) != 1 || out[0].String() != "'api'" {
		t.Errorf("get kind over a resource = %v, %v; want 'api'", out, err)
	}
}

// TestWritesKeepTheElementTag pins the writes into a container with an
// element tag: a conforming value is stored and the copy keeps the tag, a
// value that does not conform is refused, and the list form refuses an
// index past its end.
func TestWritesKeepTheElementTag(t *testing.T) {
	r := opsReg(t)
	ints := core.NewTypeLiteral(core.TInteger)
	str := core.NewString("x")
	tagged := func(name string, out []core.Value, err error, want string) {
		t.Helper()
		if err != nil || len(out) != 1 || out[0].String() != want {
			t.Errorf("%s = %v, %v; want %s", name, out, err, want)
			return
		}
		if _, ok := out[0].ElemConstraint(); !ok {
			t.Errorf("%s lost the element tag", name)
		}
	}

	tm := typedOver(mapOf("a", core.NewInteger(1)), ints)
	out, err := setMapHandler([]core.Value{core.NewString("b"), core.NewInteger(2), tm}, nil, nil, r)
	tagged("set b 2 in a {:Integer}", out, err, "{a:1 b:2}")
	_, err = setMapHandler([]core.Value{core.NewString("b"), str, tm}, nil, nil, r)
	refusal(t, err, "type_error")
	out, err = delMapHandler([]core.Value{core.NewString("a"), tm}, nil, nil, r)
	tagged("del a from a {:Integer}", out, err, "{}")

	tl := typedOver(listOf(core.NewInteger(1), core.NewInteger(2)), ints)
	out, err = setListHandler([]core.Value{core.NewInteger(0), core.NewInteger(9), tl}, nil, nil, r)
	tagged("set 0 9 in a [:Integer]", out, err, "[9 2]")
	_, err = setListHandler([]core.Value{core.NewInteger(0), str, tl}, nil, nil, r)
	refusal(t, err, "type_error")
	_, err = setListHandler([]core.Value{core.NewInteger(5), core.NewInteger(9), tl}, nil, nil, r)
	wantErrText(t, refusal(t, err, "index_out_of_range"), "index 5 out of range for list of length 2")

	tfm := typedOver(core.NewFlexMap(core.NewOrderedMap()), ints)
	_, err = setFlexMapHandler([]core.Value{core.NewString("k"), str, tfm}, nil, nil, r)
	refusal(t, err, "type_error")
	tfl := typedOver(core.NewFlexList([]core.Value{core.NewInteger(1)}), ints)
	_, err = setFlexListHandler([]core.Value{core.NewInteger(0), str, tfl}, nil, nil, r)
	refusal(t, err, "type_error")
}

// TestDeletesInPlace pins del over the containers it changes in place: a
// flex map, a weak flex map and a weak flex element lose the key, and the
// receiver comes back for chaining.
func TestDeletesInPlace(t *testing.T) {
	r := opsReg(t)
	runCases(t, r, [][2]string{
		{"flex {a:1 b:2} del a/q has a/q", "false"},
		{"flex {a:1 b:2} del a/q has b/q", "true"},
		{"make WeakFlexMap {a:1 b:2} has a/q", "true"},
		{"make WeakFlexMap {a:1 b:2} del a/q has a/q", "false"},
		{"make WeakFlexMap {a:1 b:2} del a/q has b/q", "true"},
	})

	wx := core.NewWeakFlexXml("a")
	wd, err := core.AsWeakFlexXml(wx)
	if err != nil {
		t.Fatal(err)
	}
	wd.SetAttr("x", core.NewString("1"))
	wd.SetAttr("y", core.NewString("2"))
	out, err := delWeakFlexXmlHandler([]core.Value{core.NewString("x"), wx}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("del x from a weak element = %v, %v; want the element", out, err)
	}
	if got := strings.Join(wd.Attr.Keys(), " "); got != "y" {
		t.Errorf("after del x the attributes are %q; want y", got)
	}
}

// TestSetIntoAClassInstance pins the sealed write: a declared field takes a
// conforming value in place, refuses one that does not conform, and
// refuses a value nested past the bound with the limit, not as a field
// that does not match.
func TestSetIntoAClassInstance(t *testing.T) {
	r := opsReg(t)
	defineClass(t, r, "C")
	inst := valueOf(t, r, "make C {a:1}")
	if out, err := setClassInstanceHandler([]core.Value{core.NewString("a"), core.NewInteger(2), inst}, nil, nil, r); err != nil || len(out) != 0 {
		t.Fatalf("set a 2 = %v, %v; want nothing", out, err)
	}
	if out, err := getObjectHandler([]core.Value{core.NewString("a"), inst}, nil, nil, r); err != nil || len(out) != 1 || out[0].String() != "2" {
		t.Errorf("a after set a 2 = %v, %v; want 2", out, err)
	}
	_, err := setClassInstanceHandler([]core.Value{core.NewString("a"), core.NewString("x"), inst}, nil, nil, r)
	wantErrText(t, refusal(t, err, "type_error"), `set: field "a"`)

	// A field whose type is a list type nested past the bound.
	fields := core.NewOrderedMap()
	fields.Set("l", deepListType(core.MaxValueDepth+1))
	info := core.ClassTypeInfo{Fields: fields, ID: r.GenerateObjectTypeID()}
	held := core.NewClassInstance(core.TClass, core.ClassInstanceInfo{TypeRef: &info, Fields: core.NewOrderedMap()})
	_, err = setClassInstanceHandler([]core.Value{core.NewString("l"), depthList(core.MaxValueDepth + 1), held}, nil, nil, r)
	if !core.IsValueTooDeep(err) {
		t.Errorf("set of a value past the bound into a deep field = %v; want the limit", err)
	}
}

// TestSetFlexXmlRefusesAnInvalidName pins the attribute write's refusal of
// a name no element can carry.
func TestSetFlexXmlRefusesAnInvalidName(t *testing.T) {
	r := opsReg(t)
	runCases(t, r, [][2]string{
		{`flex <a/> set "1bad" "v"`, "ERROR:1bad is not a valid XML attribute name"},
	})
}
