package format

import (
	"strings"
	"testing"

	multisource "github.com/tabnas/multisource/go"

	core "github.com/boru-lang/boru/core/go"
)

func TestTextFormatDecode(t *testing.T) {
	f := &TextFormat{}
	result, err := f.Decode("hello world")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_as0, _ := core.AsString(result[0])
	if len(result) != 1 || _as0 != "hello world" {
		t.Errorf("got %v, want ['hello world']", result)
	}
}

func TestTextFormatEncode(t *testing.T) {
	f := &TextFormat{}
	s, err := f.Encode(core.NewString("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if s != "hello" {
		t.Errorf("got %q, want %q", s, "hello")
	}

	// Non-string uses String()
	s, err = f.Encode(core.NewInteger(42))
	if err != nil {
		t.Fatal(err)
	}
	if s != "42" {
		t.Errorf("got %q, want %q", s, "42")
	}
}

func TestJSONFormatDecode(t *testing.T) {
	f := &JSONFormat{}
	result, err := f.Decode(`{"x":1}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d", len(result))
	}
	if !result[0].Parent().Equal(core.TMap) {
		t.Errorf("expected map, got %s", result[0].Parent())
	}
}

func TestJSONFormatDecodeError(t *testing.T) {
	f := &JSONFormat{}
	_, err := f.Decode(`{invalid`)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestJSONFormatEncode(t *testing.T) {
	f := &JSONFormat{}
	s, err := f.Encode(core.NewInteger(42))
	if err != nil {
		t.Fatal(err)
	}
	if s != "42" {
		t.Errorf("got %q, want %q", s, "42")
	}
}

func TestJsonicFormatDecode(t *testing.T) {
	f := &JsonicFormat{}
	result, err := f.Decode(`{x:1}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 || !result[0].Parent().Equal(core.TMap) {
		t.Errorf("expected map, got %v", result)
	}
}

func TestJsonicFormatDecodeNull(t *testing.T) {
	f := &JsonicFormat{}
	result, err := f.Decode(`null`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 || !core.IsNoneShape(result[0]) {
		t.Errorf("expected none, got %v", result)
	}
}

func TestJsonicFormatDecodeError(t *testing.T) {
	f := &JsonicFormat{}
	_, err := f.Decode(`{{{`)
	if err == nil {
		t.Error("expected error for invalid jsonic")
	}
}

func TestJsonicFormatEncode(t *testing.T) {
	f := &JsonicFormat{}
	s, err := f.Encode(core.NewString("hi"))
	if err != nil {
		t.Fatal(err)
	}
	if s != `"hi"` {
		t.Errorf("got %q, want %q", s, `"hi"`)
	}
}

func TestLinesFormatDecode(t *testing.T) {
	f := &LinesFormat{}
	result, err := f.Decode("a\nb\nc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d", len(result))
	}
	_lst, _ := core.AsList(result[0])
	elems := _lst.Slice()
	if len(elems) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(elems))
	}
	_as3, _ := core.AsString(elems[0])
	_as2, _ := core.AsString(elems[1])
	_as1, _ := core.AsString(elems[2])
	if _as3 != "a" || _as2 != "b" || _as1 != "c" {
		t.Errorf("got %v", elems)
	}
}

func TestLinesFormatEncode(t *testing.T) {
	f := &LinesFormat{}
	list := core.NewList([]core.Value{core.NewString("x"), core.NewString("y")})
	s, err := f.Encode(list)
	if err != nil {
		t.Fatal(err)
	}
	if s != "x\ny" {
		t.Errorf("got %q, want %q", s, "x\ny")
	}
}

func TestLinesFormatEncodeNonString(t *testing.T) {
	f := &LinesFormat{}
	list := core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)})
	s, err := f.Encode(list)
	if err != nil {
		t.Fatal(err)
	}
	if s != "1\n2" {
		t.Errorf("got %q, want %q", s, "1\n2")
	}
}

func TestLinesFormatEncodeNonList(t *testing.T) {
	f := &LinesFormat{}
	s, err := f.Encode(core.NewString("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if s != "'hello'" {
		t.Errorf("got %q, want %q", s, "'hello'")
	}
}

func TestDefaultFormats(t *testing.T) {
	fmts := DefaultFormats()
	for _, name := range []string{"text", "json", "jsonic", "lines", "csv", "tsv"} {
		if _, ok := fmts[name]; !ok {
			t.Errorf("missing format: %s", name)
		}
	}
}

func TestCSVFormatDecode(t *testing.T) {
	f := &CSVFormat{}
	result, err := f.Decode("name,age\nAlice,30\nBob,25")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d", len(result))
	}

	v := result[0]
	if !core.IsTableType(v) {
		t.Fatalf("expected table type, got %s", v)
	}

	_lst, _ := core.AsList(v)
	rows := _lst.Slice()
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}

	// Check first row
	r0, _ := core.AsMap(rows[0])
	nameVal, ok := r0.Get("name")
	if !ok {
		t.Fatal("expected 'name' key")
	}
	_as4, _ := core.AsString(nameVal)
	if _as4 != "Alice" {
		_as5, _ := core.AsString(nameVal)
		t.Errorf("name = %q, want %q", _as5, "Alice")
	}
	ageVal, ok := r0.Get("age")
	if !ok {
		t.Fatal("expected 'age' key")
	}
	_as6, _ := core.AsString(ageVal)
	if _as6 != "30" {
		_as7, _ := core.AsString(ageVal)
		t.Errorf("age = %q, want %q", _as7, "30")
	}

	// Check second row
	r1, _ := core.AsMap(rows[1])
	nameVal, _ = r1.Get("name")
	_as8, _ := core.AsString(nameVal)
	if _as8 != "Bob" {
		_as9, _ := core.AsString(nameVal)
		t.Errorf("name = %q, want %q", _as9, "Bob")
	}
}

func TestCSVFormatDecodeEmpty(t *testing.T) {
	f := &CSVFormat{}
	result, err := f.Decode("name,age\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d", len(result))
	}
	_lst, _ := core.AsList(result[0])
	rows := _lst.Slice()
	if len(rows) != 0 {
		t.Errorf("expected 0 rows, got %d", len(rows))
	}
}

func TestCSVFormatDecodeQuoted(t *testing.T) {
	f := &CSVFormat{}
	result, err := f.Decode("a,b\n\"hello, world\",2\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_lst, _ := core.AsList(result[0])
	rows := _lst.Slice()
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	m, _ := core.AsMap(rows[0])
	aVal, _ := m.Get("a")
	_as10, _ := core.AsString(aVal)
	if _as10 != "hello, world" {
		_as11, _ := core.AsString(aVal)
		t.Errorf("a = %q, want %q", _as11, "hello, world")
	}
}

func TestCSVFormatDecodeTableSchema(t *testing.T) {
	f := &CSVFormat{}
	result, err := f.Decode("x,y\n1,2")
	if err != nil {
		t.Fatal(err)
	}
	v := result[0]
	tt, _ := core.AsTableType(v)
	fields := tt.Record.Fields
	if fields.Len() != 2 {
		t.Errorf("expected 2 fields, got %d", fields.Len())
	}
	xType, ok := fields.Get("x")
	if !ok {
		t.Fatal("expected field 'x'")
	}
	if !(&xType).Equal(core.TString) {
		t.Errorf("expected string type for x, got %s", xType.String())
	}
}

func TestCSVFormatEncode(t *testing.T) {
	f := &CSVFormat{}
	// Create a table data value
	fields := core.NewOrderedMap()
	fields.Set("name", core.NewTypeLiteral(core.TString))
	fields.Set("age", core.NewTypeLiteral(core.TString))
	rec := core.RecordTypeInfo{Fields: fields}

	r0 := core.NewOrderedMap()
	r0.Set("age", core.NewString("30"))
	r0.Set("name", core.NewString("Alice"))
	r1 := core.NewOrderedMap()
	r1.Set("age", core.NewString("25"))
	r1.Set("name", core.NewString("Bob"))

	table := core.ValueOf(&core.Datum{Parent: core.TList, Data: core.TableData{
		Record: rec,
		Rows:   []core.Value{core.NewMap(r0), core.NewMap(r1)},
	}})

	s, err := f.Encode(table)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, "name") || !strings.Contains(s, "age") {
		t.Errorf("encoded CSV missing headers: %q", s)
	}
	if !strings.Contains(s, "Alice") || !strings.Contains(s, "Bob") {
		t.Errorf("encoded CSV missing data: %q", s)
	}
}

func TestCSVFormatEncodeQuoted(t *testing.T) {
	f := &CSVFormat{}
	fields := core.NewOrderedMap()
	fields.Set("a", core.NewTypeLiteral(core.TString))
	rec := core.RecordTypeInfo{Fields: fields}

	r0 := core.NewOrderedMap()
	r0.Set("a", core.NewString("hello, world"))
	table := core.ValueOf(&core.Datum{Parent: core.TList, Data: core.TableData{
		Record: rec,
		Rows:   []core.Value{core.NewMap(r0)},
	}})
	s, err := f.Encode(table)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, `"hello, world"`) {
		t.Errorf("expected quoted field in: %q", s)
	}
}

func TestTSVFormatDecode(t *testing.T) {
	f := &TSVFormat{}
	result, err := f.Decode("name\tage\nAlice\t30\nBob\t25")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 value, got %d", len(result))
	}

	v := result[0]
	if !core.IsTableType(v) {
		t.Fatalf("expected table type, got %s", v)
	}

	_lst, _ := core.AsList(v)
	rows := _lst.Slice()
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}

	r0, _ := core.AsMap(rows[0])
	nameVal, _ := r0.Get("name")
	_as12, _ := core.AsString(nameVal)
	if _as12 != "Alice" {
		_as13, _ := core.AsString(nameVal)
		t.Errorf("name = %q, want %q", _as13, "Alice")
	}
}

func TestTSVFormatEncode(t *testing.T) {
	f := &TSVFormat{}
	fields := core.NewOrderedMap()
	fields.Set("a", core.NewTypeLiteral(core.TString))
	fields.Set("b", core.NewTypeLiteral(core.TString))
	rec := core.RecordTypeInfo{Fields: fields}

	r0 := core.NewOrderedMap()
	r0.Set("a", core.NewString("x"))
	r0.Set("b", core.NewString("y"))
	table := core.ValueOf(&core.Datum{Parent: core.TList, Data: core.TableData{
		Record: rec,
		Rows:   []core.Value{core.NewMap(r0)},
	}})
	s, err := f.Encode(table)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, "a\tb") {
		t.Errorf("expected tab-separated headers in: %q", s)
	}
	if !strings.Contains(s, "x\ty") {
		t.Errorf("expected tab-separated data in: %q", s)
	}
}

func TestJsonicFormatWithoutResolverNoMultisource(t *testing.T) {
	// Without a resolver, the jsonic format should work as before
	// (no multisource, just plain jsonic parsing).
	f := &JsonicFormat{}
	result, err := f.Decode(`{a:1, b:2}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 || !result[0].Parent().Equal(core.TMap) {
		t.Errorf("expected map, got %v", result)
	}
}

func TestJsonicFormatMultisourceNotUsedForJSON(t *testing.T) {
	// JSONFormat must NOT use multisource — it's strict JSON only.
	f := &JSONFormat{}
	// This is valid JSON with an @ in a key — should parse as-is.
	result, err := f.Decode(`{"@ref": "value"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m, _ := core.AsMap(result[0])
	v, ok := m.Get("@ref")
	if !ok {
		t.Fatal("expected key '@ref' in JSON output")
	}
	_as19, _ := core.AsString(v)
	if _as19 != "value" {
		_as20, _ := core.AsString(v)
		t.Errorf("got %q, want %q", _as20, "value")
	}
}

func TestJsonicFormatMultisourceNotUsedForText(t *testing.T) {
	// TextFormat must NOT use multisource.
	f := &TextFormat{}
	result, err := f.Decode(`@"somefile.jsonic"`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Text format returns raw string, no resolution.
	_as21, _ := core.AsString(result[0])
	if _as21 != `@"somefile.jsonic"` {
		_as22, _ := core.AsString(result[0])
		t.Errorf("text format should return raw content, got %q", _as22)
	}
}

func TestJsonicFormatDecodeNil(t *testing.T) {
	f := &JsonicFormat{}
	vals, err := f.Decode("")
	if err != nil {
		t.Fatal(err)
	}
	if len(vals) != 1 {
		t.Fatalf("expected 1 value, got %d", len(vals))
	}
}

func TestLinesFormatEncodeNonListCov(t *testing.T) {
	f := &LinesFormat{}
	out, err := f.Encode(core.NewString("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if out != "'hello'" {
		t.Errorf("expected string repr, got %q", out)
	}
}

func TestLinesFormatEncodeList(t *testing.T) {
	f := &LinesFormat{}
	elems := []core.Value{core.NewString("line1"), core.NewInteger(42)}
	out, err := f.Encode(core.NewList(elems))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "line1") || !strings.Contains(out, "42") {
		t.Errorf("expected lines, got %q", out)
	}
}

func TestLinesFormatDecodeCov(t *testing.T) {
	f := &LinesFormat{}
	vals, err := f.Decode("line1\nline2\nline3")
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(vals[0])
	list := _lst.Slice()
	if len(list) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(list))
	}
}

func TestEncodeDelimitedEmptyColumns(t *testing.T) {
	td := core.TableData{
		Record: core.RecordTypeInfo{Fields: core.NewOrderedMap()},
		Rows:   []core.Value{},
	}
	out, err := encodeDelimited(core.ValueOf(&core.Datum{Parent: core.TList, Data: td}), ",")
	if err != nil {
		t.Fatal(err)
	}
	if out != "" {
		t.Errorf("expected empty, got %q", out)
	}
}

// TestDefaultExtensions: every built-in extension names a built-in format,
// several extensions may share one, and an extension absent from the map
// is not there (it decodes as plain text).
func TestDefaultExtensions(t *testing.T) {
	exts, fmts := DefaultExtensions(), DefaultFormats()
	for ext, name := range exts {
		if _, ok := fmts[name]; !ok {
			t.Errorf("extension %q names %q, which is not a built-in format", ext, name)
		}
		if ext != strings.ToLower(ext) || strings.HasPrefix(ext, ".") {
			t.Errorf("extension %q: want lowercase with no leading dot", ext)
		}
	}
	for ext, want := range map[string]string{"yml": "yaml", "cfg": "ini", "md": "markdown", "atom": "feed", "txt": "text"} {
		if got := exts[ext]; got != want {
			t.Errorf("extension %q = %q, want %q", ext, got, want)
		}
	}
	if _, ok := exts["png"]; ok {
		t.Error("png must not name a format")
	}
	// Each call is a fresh map: a host's change to one is not another's.
	exts["csv"] = "text"
	if DefaultExtensions()["csv"] != "csv" {
		t.Error("DefaultExtensions must answer a fresh map")
	}
}

// TestJsonicFormatResolver: with the host's resolver set, an @"path"
// reference reads what the resolver hands back and merges it; a reference
// the resolver cannot find is an error, not an empty merge.
func TestJsonicFormatResolver(t *testing.T) {
	f := &JsonicFormat{Resolver: multisource.MakeMemResolver(map[string]string{
		"part.jsonic": `{x:1}`,
	})}
	got, err := f.Decode(`{@"part.jsonic", y:2}`)
	if err != nil || len(got) != 1 {
		t.Fatalf("Decode = %v, %v", got, err)
	}
	m, _ := core.AsMap(got[0])
	for key, want := range map[string]int64{"x": 1, "y": 2} {
		v, ok := m.Get(key)
		if n, _ := core.AsInteger(v); !ok || n != want {
			t.Errorf("%s = %v, want %d", key, v, want)
		}
	}
	if _, err := f.Decode(`{@"missing.jsonic"}`); err == nil {
		t.Error("a reference the resolver cannot find must be an error")
	}
}
