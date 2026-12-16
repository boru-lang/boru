package format

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// TestTabnasKindsOrder pins the tabnas decoder family order. boru:parselang's
// ParseLang.kinds is derived from this slice and pinned by
// lang/spec/module-parselang.tsv §3, so a reorder is a breaking change.
func TestTabnasKindsOrder(t *testing.T) {
	want := []string{"ini", "json", "jsonic", "json5", "jsonc", "csv",
		"toml", "yaml", "xml", "zon", "markdown", "feed"}
	kinds := TabnasKinds()
	if len(kinds) != len(want) {
		t.Fatalf("TabnasKinds count = %d, want %d", len(kinds), len(want))
	}
	for i, w := range want {
		if kinds[i].Name != w {
			t.Errorf("TabnasKinds[%d] = %q, want %q", i, kinds[i].Name, w)
		}
		if kinds[i].Returns == nil {
			t.Errorf("TabnasKinds[%d] (%s) has nil Returns", i, w)
		}
		if kinds[i].Parse == nil || kinds[i].Convert == nil {
			t.Errorf("TabnasKinds[%d] (%s) has nil Parse/Convert", i, w)
		}
	}
}

// TestDefaultFormatsTabnasFamily asserts the parser family is folded into the
// read registry WITHOUT overriding read's own encodable decoders.
func TestDefaultFormatsTabnasFamily(t *testing.T) {
	m := DefaultFormats()
	// Parser-backed additions read otherwise lacked.
	for _, name := range []string{"ini", "json5", "jsonc", "toml", "yaml", "xml", "zon", "markdown", "feed"} {
		f, ok := m[name]
		if !ok {
			t.Errorf("DefaultFormats missing %q", name)
			continue
		}
		if _, isTab := f.(*TabnasFormat); !isTab {
			t.Errorf("%q = %T, want *TabnasFormat", name, f)
		}
	}
	// read keeps its own csv/json/jsonic — they must NOT be replaced.
	if _, ok := m["csv"].(*CSVFormat); !ok {
		t.Errorf("csv = %T, want *CSVFormat (read's table decoder must win)", m["csv"])
	}
	if _, ok := m["json"].(*JSONFormat); !ok {
		t.Errorf("json = %T, want *JSONFormat", m["json"])
	}
	if _, ok := m["jsonic"].(*JsonicFormat); !ok {
		t.Errorf("jsonic = %T, want *JsonicFormat", m["jsonic"])
	}
}

// TestTabnasFormatReadOnly: a parser-backed format decodes but its Encode
// raises the read-only sentinel.
func TestTabnasFormatReadOnly(t *testing.T) {
	var ini *TabnasFormat
	for _, k := range TabnasKinds() {
		if k.Name == "ini" {
			ini = &TabnasFormat{Kind: k}
		}
	}
	if ini == nil {
		t.Fatal("no ini kind")
	}
	vals, err := ini.Decode("a = 1")
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if len(vals) != 1 || !vals[0].Parent().Equal(core.TMap) {
		t.Fatalf("Decode = %v, want one Map", vals)
	}
	_, err = ini.Encode(core.NewString("x"))
	if !IsReadOnlyFormatErr(err) {
		t.Errorf("Encode err = %v, want read-only sentinel", err)
	}
	var f Format = ini
	if ro, ok := f.(ReadOnlyFormat); !ok || !ro.ReadOnly() {
		t.Error("a tabnas format must say it is read-only")
	}
	if _, ok := Format(&JSONFormat{}).(ReadOnlyFormat); ok {
		t.Error("the json format writes, and must not say it is read-only")
	}
	if IsReadOnlyFormatErr(errors.New("format is read-only")) {
		t.Error("only the read-only error is the read-only error, not its text")
	}
}

// TestTabnasFormatDecodeOpts: the opts-aware path forwards options to the
// decoder (csv field separation), and Decode == DecodeOpts(nil).
func TestTabnasFormatDecodeOpts(t *testing.T) {
	var csv *TabnasFormat
	for _, k := range TabnasKinds() {
		if k.Name == "csv" {
			csv = &TabnasFormat{Kind: k}
		}
	}
	if csv == nil {
		t.Fatal("no csv kind")
	}
	vals, err := csv.DecodeOpts("a;b\n1;2", map[string]any{"field": map[string]any{"separation": ";"}})
	if err != nil {
		t.Fatalf("DecodeOpts: %v", err)
	}
	// csv → a List of rows; with ';' separation, row 0 has two fields.
	if len(vals) != 1 || !vals[0].Parent().ConformsTo(core.TList) {
		t.Fatalf("DecodeOpts csv = %v, want a List", vals)
	}
	rows, err := core.AsMutableList(vals[0])
	if err != nil || len(rows) == 0 {
		t.Fatalf("csv rows = %v (err %v)", rows, err)
	}
	r0, err := core.AsMutableList(rows[0])
	if err != nil || len(r0) != 2 {
		t.Fatalf("row 0 = %v (err %v), want 2 fields from ';' separation", r0, err)
	}
}

// TestTabnasFormatNoPanic feeds type literals / nil opts through the decode
// and encode paths and asserts no panic occurs (Panic-Prevention discipline).
func TestTabnasFormatNoPanic(t *testing.T) {
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("panic: %v", rec)
		}
	}()
	for _, k := range TabnasKinds() {
		f := &TabnasFormat{Kind: k}
		_, _ = f.Decode("")                             // empty source
		_, _ = f.DecodeOpts("", nil)                    // nil opts
		_, _ = f.Encode(core.NewTypeLiteral(core.TMap)) // type literal to read-only encode
		_, _ = f.Encode(core.NewTypeLiteral(core.TList))
	}
	// OptsToMap must tolerate type-literal / non-map values.
	if m, _ := OptsToMap(core.NewTypeLiteral(core.TMap), "parse"); m != nil {
		t.Error("OptsToMap(type literal) should be nil")
	}
	if m, _ := OptsToMap(core.NewInteger(0), "parse"); m != nil {
		t.Error("OptsToMap(non-map) should be nil")
	}
}

// TestXmlAttributesInDocumentOrder: the xml kind's element carries its
// attributes in document order, as an embedded `<tag …>` literal does.
func TestXmlAttributesInDocumentOrder(t *testing.T) {
	var xml TabnasKind
	for _, k := range TabnasKinds() {
		if k.Name == "xml" {
			xml = k
		}
	}
	vals, err := (&TabnasFormat{Kind: xml}).Decode(`<a z="1" b="two"><c/></a>`)
	if err != nil || len(vals) != 1 {
		t.Fatalf("Decode = %v, %v", vals, err)
	}
	tag, attr, cren, ok := core.XmlParts(vals[0])
	if !ok || tag != "a" || len(cren) != 1 {
		t.Fatalf("element = %v; want <a> with one child", vals[0])
	}
	if keys := attr.Keys(); len(keys) != 2 || keys[0] != "z" || keys[1] != "b" {
		t.Errorf("attribute order = %v, want [z b]", keys)
	}
	if v, _ := attr.Get("b"); !v.Is(core.TString) {
		t.Errorf("attribute b = %v, want a String", v)
	}
	// An element with no attributes has none.
	vals, err = (&TabnasFormat{Kind: xml}).Decode(`<a/>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, attr, _, _ := core.XmlParts(vals[0]); attr.Len() != 0 {
		t.Errorf("<a/> attributes = %v, want none", attr.Keys())
	}
}
