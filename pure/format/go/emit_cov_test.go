package format

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Coverage tests for emit.go: the format emitters (json/jsonic/yaml/
// csv/tsv/toml/ini/xml), the opts helpers, the kind registry, and the
// emit error plumbing. Unsupported shapes are pinned as rejections.

// covEmitMap builds a concrete map value preserving insertion order.
func covEmitMap(pairs ...any) core.Value {
	om := core.NewOrderedMap()
	for i := 0; i+1 < len(pairs); i += 2 {
		om.Set(pairs[i].(string), pairs[i+1].(core.Value))
	}
	return core.NewMap(om)
}

func TestOptBoolBranches(t *testing.T) {
	if optBool(nil, "pretty") {
		t.Error("nil opts must be false")
	}
	if optBool(map[string]any{}, "pretty") {
		t.Error("missing key must be false")
	}
	if optBool(map[string]any{"pretty": "yes"}, "pretty") {
		t.Error("non-bool value must be false")
	}
	if !optBool(map[string]any{"pretty": true}, "pretty") {
		t.Error("true must be true")
	}
}

func TestOptIndentBranches(t *testing.T) {
	cases := []struct {
		name string
		opts map[string]any
		want int
		on   bool
	}{
		{"int", map[string]any{"indent": int(3)}, 3, true},
		{"int64", map[string]any{"indent": int64(4)}, 4, true},
		{"float64", map[string]any{"indent": float64(5)}, 5, true},
		{"negative clamps", map[string]any{"indent": -2}, 0, true},
		{"pretty default", map[string]any{"pretty": true}, 2, true},
		{"nil off", nil, 0, false},
		{"wrong type off", map[string]any{"indent": "x"}, 0, false},
	}
	for _, c := range cases {
		got, on := optIndent(c.opts, 2)
		if got != c.want || on != c.on {
			t.Errorf("optIndent %s = (%d,%v), want (%d,%v)", c.name, got, on, c.want, c.on)
		}
	}
}

func TestOptSeparatorBranches(t *testing.T) {
	if got := optSeparator(nil, ","); got != "," {
		t.Errorf("nil opts = %q, want ,", got)
	}
	if got := optSeparator(map[string]any{"separation": ""}, ","); got != "," {
		t.Errorf("empty separation = %q, want default", got)
	}
	if got := optSeparator(map[string]any{"separation": ";"}, ","); got != ";" {
		t.Errorf("separation = %q, want ;", got)
	}
}

func TestEmitKindsOrderAndNames(t *testing.T) {
	kinds := EmitKinds()
	wantOrder := []string{"json", "jsonic", "yaml", "csv", "tsv", "toml", "ini", "xml"}
	if len(kinds) != len(wantOrder) {
		t.Fatalf("EmitKinds len = %d, want %d", len(kinds), len(wantOrder))
	}
	for i, k := range kinds {
		if k.Name != wantOrder[i] {
			t.Errorf("kind[%d] = %q, want %q", i, k.Name, wantOrder[i])
		}
	}
	names := EmitKindNames()
	if !strings.HasPrefix(names, "json, ") || !strings.HasSuffix(names, ", xml") {
		t.Errorf("EmitKindNames = %q", names)
	}
}

func TestEmitOptsSchemaKinds(t *testing.T) {
	for _, kind := range []string{"json", "jsonic", "yaml", "csv", "tsv", "toml", "ini", "xml"} {
		v, ok := EmitOptsSchema(kind)
		if !ok {
			t.Errorf("EmitOptsSchema(%s) ok = false", kind)
			continue
		}
		if !v.Parent().ConformsTo(core.TMap) {
			t.Errorf("EmitOptsSchema(%s) is not map-family: %s", kind, v.Parent())
		}
	}
	if _, ok := EmitOptsSchema("bogus"); ok {
		t.Error("EmitOptsSchema(bogus) ok = true, want false")
	}
	auto := EmitAutoOptsSchema()
	if !auto.Parent().ConformsTo(core.TMap) {
		t.Errorf("EmitAutoOptsSchema not map-family: %s", auto.Parent())
	}
}

func TestNaturalEmitKind(t *testing.T) {
	xml := core.NewXmlElement("t", nil, nil)
	tdVal := core.ValueOf(&core.Datum{Parent: core.TList, Data: covTableNameAge().td})

	cases := []struct {
		name string
		v    core.Value
		want string
		ok   bool
	}{
		{"xml", xml, "xml", true},
		{"table payload", tdVal, "csv", true},
		{"list", core.NewList([]core.Value{core.NewInteger(1)}), "json", true},
		{"map", covEmitMap("a", core.NewInteger(1)), "json", true},
		{"error ideal", core.NewError(errors.New("boom")), "json", true},
		{"string", core.NewString("s"), "json", true},
		{"integer", core.NewInteger(1), "json", true},
		{"float", core.NewFloat(1.5), "json", true},
		{"boolean", core.NewBoolean(true), "json", true},
		{"atom", core.NewAtom("a"), "json", true},
		{"none", core.ValueOf(&core.Datum{Parent: core.TNone}), "json", true},
		{"word has no natural kind", core.NewWord("w"), "", false},
	}
	for _, c := range cases {
		got, ok := NaturalEmitKind(c.v)
		if got != c.want || ok != c.ok {
			t.Errorf("NaturalEmitKind %s = (%q,%v), want (%q,%v)", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestEncodeJSONShapes(t *testing.T) {
	v := covEmitMap(
		"s", core.NewString("x"),
		"n", core.NewInteger(1),
		"f", core.NewFloat(2.5),
		"b", core.NewBoolean(true),
		"b2", core.NewBoolean(false),
		"none", core.ValueOf(&core.Datum{Parent: core.TNone}),
		"at", core.NewAtom("tom"),
		"lst", core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		"em", covEmitMap(),
		"el", core.NewList([]core.Value{}),
	)
	got, err := encodeJSON(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"s":"x","n":1,"f":2.5,"b":true,"b2":false,"none":null,"at":"tom","lst":[1,2],"em":{},"el":[]}`
	if got != want {
		t.Errorf("compact json = %q, want %q", got, want)
	}

	pretty, err := encodeJSON(v, map[string]any{"pretty": true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pretty, "\n  \"s\": \"x\",") || !strings.Contains(pretty, "\n  \"lst\": [\n    1,") {
		t.Errorf("pretty json shape wrong:\n%s", pretty)
	}
}

func TestEncodeJSONQuoting(t *testing.T) {
	got, err := encodeJSON(core.NewString("a\"b\\c\nd\re\tf\bg\fh\x01i"), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `"a\"b\\c\nd\re\tf\bg\fh\u0001i"`
	if got != want {
		t.Errorf("jsonQuote = %q, want %q", got, want)
	}
}

func TestEncodeJsonicBareKeys(t *testing.T) {
	v := covEmitMap("abc", core.NewInteger(1), "a b", core.NewInteger(2), "", core.NewInteger(3))
	got, err := encodeJsonic(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `{abc:1,"a b":2,"":3}`
	if got != want {
		t.Errorf("jsonic = %q, want %q", got, want)
	}
}

func TestEncodeJSONXmlLeaf(t *testing.T) {
	xml := core.NewXmlElement("tag", nil, nil)
	got, err := encodeJSON(xml, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, `"`) || !strings.Contains(got, "tag") {
		t.Errorf("xml-in-json = %q, want a quoted string containing the tag", got)
	}
}

func TestClassifyNodeCarriers(t *testing.T) {
	kind, entries := classifyNode(core.NewTypedList(core.NewTypeLiteral(core.TInteger)))
	if kind != emitList || len(entries) != 0 {
		t.Errorf("typed list carrier = (%v,%d entries), want (emitList,0)", kind, len(entries))
	}
	kind, entries = classifyNode(core.NewCarrier(core.TMap))
	if kind != emitMap || len(entries) != 0 {
		t.Errorf("map carrier = (%v,%d entries), want (emitMap,0)", kind, len(entries))
	}
	kind, _ = classifyNode(core.NewError(errors.New("x")))
	if kind != emitMap {
		t.Errorf("error ideal = %v, want emitMap", kind)
	}
	kind, _ = classifyNode(core.NewInteger(1))
	if kind != emitScalar {
		t.Errorf("integer = %v, want emitScalar", kind)
	}
}

func TestEncodeYAMLScalarTop(t *testing.T) {
	got, err := encodeYAML(core.NewInteger(5), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "5" {
		t.Errorf("yaml scalar = %q, want 5", got)
	}
}

func TestEncodeYAMLMapAndList(t *testing.T) {
	v := covEmitMap(
		"s", core.NewString("x"),
		"n", core.NewInteger(5),
		"none", core.ValueOf(&core.Datum{Parent: core.TNone}),
		"em", covEmitMap(),
		"el", core.NewList([]core.Value{}),
		"sub", covEmitMap("k", core.NewString("v")),
		"lst", core.NewList([]core.Value{core.NewInteger(1), core.NewString("two")}),
	)
	got, err := encodeYAML(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{
		"s: x", "n: 5", "none: null", "em: {}", "el: []",
		"sub:\n  k: v", "lst:\n  - 1\n  - two",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("yaml missing %q in:\n%s", frag, got)
		}
	}

	lst := core.NewList([]core.Value{
		core.NewInteger(1),
		covEmitMap("a", core.NewInteger(1)),
		core.NewList([]core.Value{}),
		covEmitMap(),
		core.NewList([]core.Value{core.NewInteger(9)}),
	})
	got, err = encodeYAML(lst, map[string]any{"indent": 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{"- 1", "a: 1", "- []", "- {}", "- 9"} {
		if !strings.Contains(got, frag) {
			t.Errorf("yaml list missing %q in:\n%s", frag, got)
		}
	}

	// Empty containers at the top render their empty forms.
	if got, err := encodeYAML(covEmitMap(), nil); err != nil || got != "{}" {
		t.Errorf("yaml empty map = (%q,%v), want ({},nil)", got, err)
	}
	if got, err := encodeYAML(core.NewList([]core.Value{}), nil); err != nil || got != "[]" {
		t.Errorf("yaml empty list = (%q,%v), want ([],nil)", got, err)
	}
}

func TestEncodeYAMLXmlLeaf(t *testing.T) {
	v := covEmitMap("x", core.NewXmlElement("tag", nil, nil))
	got, err := encodeYAML(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "x: ") || !strings.Contains(got, "tag") {
		t.Errorf("yaml xml leaf = %q", got)
	}
	// An Xml element inside a list is also a leaf.
	got, err = encodeYAML(core.NewList([]core.Value{core.NewXmlElement("tag", nil, nil)}), nil)
	if err != nil || !strings.Contains(got, "tag") {
		t.Errorf("yaml xml list leaf = (%q,%v)", got, err)
	}
}

func TestYamlScalarQuoting(t *testing.T) {
	cases := []struct {
		in     string
		quoted bool
	}{
		{"", true},
		{"true", true},
		{"no", true},
		{"~", true},
		{"123", true},
		{"1.5", true},
		{" lead", true},
		{"trail ", true},
		{"a:b", true},
		{"-x", true},
		{"?q", true},
		{"plain", false},
	}
	for _, c := range cases {
		got := yamlScalar(core.NewString(c.in))
		if c.quoted && !strings.HasPrefix(got, `"`) {
			t.Errorf("yamlScalar(%q) = %q, want quoted", c.in, got)
		}
		if !c.quoted && got != c.in {
			t.Errorf("yamlScalar(%q) = %q, want plain", c.in, got)
		}
	}
	// Non-string values fall back to String().
	if got := yamlScalar(core.NewInteger(5)); got != "5" {
		t.Errorf("yamlScalar(5) = %q, want 5", got)
	}
	// yamlLeaf falls back to a quoted String() for non-scalars.
	if got := new(valueWalk).yamlLeaf(core.NewWord("w")); got == "" {
		t.Error("yamlLeaf(word) must render something")
	}
}

func TestEncodeTabularTableAndOpts(t *testing.T) {
	tbl := covTableNameAge()
	tdVal := core.ValueOf(&core.Datum{Parent: core.TList, Data: tbl.td})

	kinds := EmitKinds()
	csv, err := kinds[3].Encode(tdVal, map[string]any{"separation": ";"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(csv, "name;age\n") || !strings.Contains(csv, "alice;30") {
		t.Errorf("csv = %q", csv)
	}
	tsv, err := kinds[4].Encode(tdVal, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tsv, "name\tage\n") {
		t.Errorf("tsv = %q", tsv)
	}

	// A Table with an empty schema renders empty.
	empty := core.TableData{Record: core.RecordTypeInfo{Fields: core.NewOrderedMap()}}
	got, err := encodeTabular(core.ValueOf(&core.Datum{Parent: core.TList, Data: empty}), ",", "csv")
	if err != nil || got != "" {
		t.Errorf("empty-schema table = (%q,%v), want empty", got, err)
	}
}

func TestEncodeTabularListShapes(t *testing.T) {
	// List of records: header from the first row, missing keys empty,
	// non-map rows skipped, cells quoted per RFC 4180.
	row1 := covEmitMap("a", core.NewString("x,y"), "b", core.NewString(`q"z`))
	row2 := covEmitMap("a", core.NewString("plain"))
	rows := core.NewList([]core.Value{row1, row2, core.NewInteger(7)})
	got, err := encodeTabular(rows, ",", "csv")
	if err != nil {
		t.Fatal(err)
	}
	want := "a,b\n\"x,y\",\"q\"\"z\"\nplain,\n"
	if got != want {
		t.Errorf("list-of-records = %q, want %q", got, want)
	}

	// List of lists: no header, non-list rows degrade to one cell.
	lol := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(1), core.NewString("a\nb")}),
		core.NewString("solo"),
	})
	got, err = encodeTabular(lol, ",", "csv")
	if err != nil {
		t.Fatal(err)
	}
	if got != "1,\"a\nb\"\nsolo\n" {
		t.Errorf("list-of-lists = %q", got)
	}

	// Empty list renders empty.
	got, err = encodeTabular(core.NewList([]core.Value{}), ",", "csv")
	if err != nil || got != "" {
		t.Errorf("empty list = (%q,%v)", got, err)
	}

	// Non-list shapes are rejected.
	_, err = encodeTabular(covEmitMap("a", core.NewInteger(1)), ",", "csv")
	if err == nil || EmitErrorCode(err) != "emit_unsupported" {
		t.Errorf("map: expected emit_unsupported, got %v", err)
	}
}

func TestEncodeTOMLShapes(t *testing.T) {
	v := covEmitMap(
		"i", core.NewInteger(1),
		"f", core.NewFloat(1.5),
		"b", core.NewBoolean(true),
		"s", core.NewString("x"),
		"arr", core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)}),
		"k y", core.NewString("q"),
		"tbl", covEmitMap(
			"a", core.NewInteger(1),
			"sub", covEmitMap("b2", core.NewInteger(2)),
		),
	)
	got, err := encodeTOML(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{
		"i = 1", "f = 1.5", "b = true", `s = "x"`,
		"arr = [1, 2]", `"k y" = "q"`, "[tbl]", "a = 1", "[tbl.sub]", "b2 = 2",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("toml missing %q in:\n%s", frag, got)
		}
	}
}

func TestEncodeTOMLRejections(t *testing.T) {
	// Top-level non-map.
	_, err := encodeTOML(core.NewList([]core.Value{core.NewInteger(1)}), nil)
	if err == nil || EmitErrorCode(err) != "emit_unsupported" {
		t.Errorf("list top: expected emit_unsupported, got %v", err)
	}
	// None has no TOML representation.
	_, err = encodeTOML(covEmitMap("n", core.ValueOf(&core.Datum{Parent: core.TNone})), nil)
	if err == nil {
		t.Error("None value: expected error, got nil")
	}
	// Arrays of tables are unsupported.
	_, err = encodeTOML(covEmitMap("arr", core.NewList([]core.Value{covEmitMap("a", core.NewInteger(1))})), nil)
	if err == nil {
		t.Error("array of tables: expected error, got nil")
	}
	// Nested lists inside arrays are also non-scalar.
	_, err = encodeTOML(covEmitMap("arr", core.NewList([]core.Value{core.NewList([]core.Value{core.NewInteger(1)})})), nil)
	if err == nil {
		t.Error("array of arrays: expected error, got nil")
	}
	// Errors propagate out of nested tables.
	_, err = encodeTOML(covEmitMap("t", covEmitMap("bad", core.ValueOf(&core.Datum{Parent: core.TNone}))), nil)
	if err == nil {
		t.Error("nested table with None: expected error, got nil")
	}
}

func TestTomlKeyForms(t *testing.T) {
	if got := tomlKey(""); got != `""` {
		t.Errorf("empty key = %q", got)
	}
	if got := tomlKey("a_-9Z"); got != "a_-9Z" {
		t.Errorf("bare key = %q", got)
	}
	if got := tomlKey("a.b"); got != `"a.b"` {
		t.Errorf("dotted key = %q", got)
	}
}

func TestEncodeINIShapes(t *testing.T) {
	v := covEmitMap(
		"x", core.NewInteger(1),
		"s", core.NewString("v"),
		"sec", covEmitMap("k", core.NewString("v2"), "n", core.NewInteger(2)),
		"sec2", covEmitMap("q", core.NewBoolean(true)),
	)
	got, err := encodeINI(v, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "x=1\ns=v\n\n[sec]\nk=v2\nn=2\n\n[sec2]\nq=true"
	if got != want {
		t.Errorf("ini = %q, want %q", got, want)
	}
}

func TestEncodeINIRejections(t *testing.T) {
	_, err := encodeINI(core.NewInteger(1), nil)
	if err == nil || EmitErrorCode(err) != "emit_unsupported" {
		t.Errorf("scalar top: expected emit_unsupported, got %v", err)
	}
	_, err = encodeINI(covEmitMap("l", core.NewList([]core.Value{core.NewInteger(1)})), nil)
	if err == nil {
		t.Error("list value: expected error, got nil")
	}
	_, err = encodeINI(covEmitMap("sec", covEmitMap("deep", covEmitMap("x", core.NewInteger(1)))), nil)
	if err == nil {
		t.Error("nested section: expected error, got nil")
	}
	// iniScalar falls back to String() for non-scalar-leaf shapes.
	none := core.ValueOf(&core.Datum{Parent: core.TNone})
	if got := new(valueWalk).iniScalar(none); got != none.String() {
		t.Errorf("iniScalar(None) = %q, want String() fallback %q", got, none.String())
	}
}

func TestEncodeXMLPrettyAndPlain(t *testing.T) {
	attrs := core.NewOrderedMap()
	attrs.Set("id", core.NewString(`a&b<c>"d`))
	xml := core.NewXmlElement("root", attrs, []core.Value{
		core.NewXmlElement("kid", nil, []core.Value{core.NewString("hi & <there>")}),
		core.NewString("   "),
		core.NewString("tail"),
		core.NewXmlElement("empty", nil, nil),
	})

	plain, err := encodeXML(xml, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plain != xml.String() {
		t.Errorf("plain xml must be String(): %q vs %q", plain, xml.String())
	}

	pretty, err := encodeXML(xml, map[string]any{"pretty": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{
		`id="a&amp;b&lt;c&gt;&quot;d"`,
		"<kid>hi &amp; &lt;there&gt;</kid>",
		"<empty/>",
		"tail",
		"</root>",
	} {
		if !strings.Contains(pretty, frag) {
			t.Errorf("pretty xml missing %q in:\n%s", frag, pretty)
		}
	}
	if strings.Contains(pretty, "   \n") {
		t.Errorf("whitespace-only text must be dropped:\n%s", pretty)
	}

	// All-text element stays inline.
	textOnly := core.NewXmlElement("p", nil, []core.Value{core.NewString("hello")})
	pretty, err = encodeXML(textOnly, map[string]any{"pretty": true})
	if err != nil || !strings.Contains(pretty, "<p>hello</p>") {
		t.Errorf("all-text pretty = (%q,%v)", pretty, err)
	}

	// A non-Xml top is rejected.
	_, err = encodeXML(core.NewInteger(1), nil)
	if err == nil || EmitErrorCode(err) != "emit_unsupported" {
		t.Errorf("non-xml: expected emit_unsupported, got %v", err)
	}
}

func TestXmlPrettyNonXmlFallback(t *testing.T) {
	// A non-Xml node renders as its escaped String() form on its own line.
	var sb strings.Builder
	v := core.NewString("x<y")
	new(valueWalk).xmlPretty(&sb, v, 2, 0)
	want := xmlText(v.String()) + "\n"
	if sb.String() != want {
		t.Errorf("fallback = %q, want %q", sb.String(), want)
	}
}

func TestEmitErrorCodePaths(t *testing.T) {
	err := emitUnsupported("toml", "detail")
	if err.Error() != "toml: detail" {
		t.Errorf("emitError message = %q", err.Error())
	}
	if EmitErrorCode(err) != "emit_unsupported" {
		t.Errorf("EmitErrorCode = %q, want emit_unsupported", EmitErrorCode(err))
	}
	if EmitErrorCode(errors.New("plain")) != "" {
		t.Error("plain error must map to empty code")
	}
}

func TestEmitEdgeBranches(t *testing.T) {
	// A Table-typed value (non-TableData payload) is list-like and its
	// natural kind is csv.
	tv := core.NewValueRaw(core.TTable, core.StrPayload{S: "x"})
	if kind, _ := classifyNode(tv); kind != emitList {
		t.Errorf("Table value classify = %v, want emitList", kind)
	}
	if got, ok := NaturalEmitKind(tv); !ok || got != "csv" {
		t.Errorf("NaturalEmitKind(Table) = (%q,%v), want csv", got, ok)
	}

	// A non-concrete list carrier still classifies as a list.
	if kind, entries := classifyNode(core.NewCarrier(core.TList)); kind != emitList || len(entries) != 0 {
		t.Errorf("list carrier classify = (%v,%d), want (emitList,0)", kind, len(entries))
	}

	// A Word leaf falls through to the quoted-String() arm of json.
	got, err := encodeJSON(core.NewWord("w"), nil)
	if err != nil || !strings.HasPrefix(got, `"`) {
		t.Errorf("json word leaf = (%q,%v), want quoted string", got, err)
	}

	// None inside a TOML array is a scalar with no TOML form.
	if _, err := encodeTOML(covEmitMap("arr", core.NewList([]core.Value{core.ValueOf(&core.Datum{Parent: core.TNone})})), nil); err == nil {
		t.Error("None in toml array: expected error, got nil")
	}

	// A non-string text child of an all-text XML element renders via
	// its String() form.
	pretty, err := encodeXML(
		core.NewXmlElement("p", nil, []core.Value{core.NewInteger(5)}),
		map[string]any{"pretty": true})
	if err != nil || !strings.Contains(pretty, "<p>5</p>") {
		t.Errorf("non-string text child = (%q,%v)", pretty, err)
	}
}

// covTable bundles a TableData fixture.
type covTable struct{ td core.TableData }

// covTableNameAge is a small people table: (name String, age Integer).
func covTableNameAge() covTable {
	fields := core.NewOrderedMap()
	fields.Set("name", core.NewTypeLiteral(core.TString))
	fields.Set("age", core.NewTypeLiteral(core.TInteger))
	rows := []core.Value{
		covEmitMap("name", core.NewString("alice"), "age", core.NewInteger(30)),
		covEmitMap("name", core.NewString("bob"), "age", core.NewInteger(20)),
		covEmitMap("name", core.NewString("carol"), "age", core.NewInteger(25)),
		covEmitMap("name", core.NewString("dave"), "age", core.NewInteger(20)),
	}
	return covTable{td: core.TableData{Record: core.RecordTypeInfo{Fields: fields}, Rows: rows}}
}

// TestEncodeJSONNamesItsWord: EncodeJSON writes what the json emit kind
// writes, and its refusal of a value nested past the bound names the word
// it was given.
func TestEncodeJSONNamesItsWord(t *testing.T) {
	v := covEmitMap("a", core.NewInteger(1))
	pretty := map[string]any{"pretty": true}
	got, err := EncodeJSON(v, pretty, "write")
	want, _ := encodeJSON(v, pretty)
	if err != nil || got != want {
		t.Errorf("EncodeJSON = %q, %v; want %q", got, err, want)
	}
	_, err = EncodeJSON(depthList(core.MaxValueDepth+1), nil, "write")
	var be *core.BoruError
	if !core.IsValueTooDeep(err) || !errors.As(err, &be) || be.Src != "write" {
		t.Errorf("EncodeJSON past the bound: %v; want the refusal naming write", err)
	}
}

// covFakeMat is a lazy table: it materializes to td, or fails with err.
type covFakeMat struct {
	td  core.TableData
	err error
}

func (m covFakeMat) Materialize() (core.TableData, error) { return m.td, m.err }
func (m covFakeMat) SourceRecord() core.RecordTypeInfo    { return m.td.Record }

// TestEncodeTabularMaterializer: a lazy table (core.Materializer) is
// materialized and written, whether a MaterializerPayload holds it or, the
// older form, an ExtensionPayload's body does; its failure is the
// encoder's, and a payload that holds no lazy table is unsupported.
func TestEncodeTabularMaterializer(t *testing.T) {
	td := covTableNameAge().td
	lazy := func(p core.Payload) core.Value { return core.NewValueRaw(core.TList, p) }
	for name, v := range map[string]core.Value{
		"a materializer payload": lazy(core.MaterializerPayload{M: covFakeMat{td: td}}),
		"an extension body":      lazy(core.ExtensionPayload{Body: covFakeMat{td: td}}),
	} {
		got, err := encodeTabular(v, ",", "csv")
		if err != nil || !strings.HasPrefix(got, "name,age\n") || !strings.Contains(got, "bob,20") {
			t.Errorf("%s: csv = %q, %v", name, got, err)
		}
	}
	failing := lazy(core.MaterializerPayload{M: covFakeMat{err: errors.New("no source")}})
	if _, err := encodeTabular(failing, ",", "csv"); err == nil || err.Error() != "encode: no source" {
		t.Errorf("a failing lazy table: %v; want the encode error", err)
	}
	for name, v := range map[string]core.Value{
		"no materializer":        lazy(core.MaterializerPayload{}),
		"an extension non-table": lazy(core.ExtensionPayload{Body: 42}),
	} {
		if _, err := encodeTabular(v, ",", "csv"); EmitErrorCode(err) != "emit_unsupported" {
			t.Errorf("%s: %v; want emit_unsupported", name, err)
		}
	}
}
