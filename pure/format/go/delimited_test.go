package format

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The delimited formats: decodeDelimited's table (the first row the
// header, every field a string), encodeDelimited's header and quoting, and
// the CSV and TSV formats' round trip.

func TestDecodeCSV(t *testing.T) {
	content := "name,age\nalice,30\nbob,25\n"
	result, err := decodeDelimited(content, ",")
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	if !core.IsTableType(result[0]) {
		t.Fatalf("expected table type, got %s", result[0])
	}
	td := result[0].Data().(core.TableData)
	if len(td.Rows) != 2 {
		t.Errorf("expected 2 rows, got %d", len(td.Rows))
	}
	if td.Record.Fields.Len() != 2 {
		t.Errorf("expected 2 columns, got %d", td.Record.Fields.Len())
	}
}

func TestDecodeTSV(t *testing.T) {
	content := "x\ty\n1\t2\n3\t4\n"
	result, err := decodeDelimited(content, "\t")
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
}

func TestDecodeEmpty(t *testing.T) {
	result, err := decodeDelimited("", ",")
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
}

func TestEncodeTableData(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("name", core.NewTypeLiteral(core.TString))
	fields.Set("age", core.NewTypeLiteral(core.TNumber))
	rec := core.RecordTypeInfo{Fields: fields}

	row := core.NewOrderedMap()
	row.Set("name", core.NewString("alice"))
	row.Set("age", core.NewInteger(30))
	td := core.TableData{Record: rec, Rows: []core.Value{core.NewMap(row)}}
	v := core.ValueOf(&core.Datum{Parent: core.TList, Data: td})

	encoded, err := encodeDelimited(v, ",")
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}
	if !strings.Contains(encoded, "name") || !strings.Contains(encoded, "alice") {
		t.Errorf("expected encoded CSV with 'name' and 'alice', got %q", encoded)
	}
}

func TestEncodeQuotedStrings(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("val", core.NewTypeLiteral(core.TString))
	rec := core.RecordTypeInfo{Fields: fields}

	row := core.NewOrderedMap()
	row.Set("val", core.NewString("has,comma"))
	td := core.TableData{Record: rec, Rows: []core.Value{core.NewMap(row)}}
	v := core.ValueOf(&core.Datum{Parent: core.TList, Data: td})

	encoded, err := encodeDelimited(v, ",")
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}
	if !strings.Contains(encoded, "\"has,comma\"") {
		t.Errorf("expected quoted value, got %q", encoded)
	}
}

func TestEncodeListOfMaps(t *testing.T) {
	m := core.NewOrderedMap()
	m.Set("x", core.NewInteger(1))
	list := core.NewList([]core.Value{core.NewMap(m)})

	encoded, err := encodeDelimited(list, ",")
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}
	if !strings.Contains(encoded, "x") {
		t.Errorf("expected 'x' header, got %q", encoded)
	}
}

func TestEncodeEmptyColumns(t *testing.T) {
	fields := core.NewOrderedMap()
	rec := core.RecordTypeInfo{Fields: fields}
	td := core.TableData{Record: rec, Rows: nil}
	v := core.ValueOf(&core.Datum{Parent: core.TList, Data: td})

	encoded, err := encodeDelimited(v, ",")
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}
	if encoded != "" {
		t.Errorf("expected empty string, got %q", encoded)
	}
}

func TestEncodeNonTable(t *testing.T) {
	v := core.NewString("hello")
	encoded, err := encodeDelimited(v, ",")
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}
	if encoded != "'hello'" {
		t.Errorf("expected 'hello', got %q", encoded)
	}
}

func TestExtraCSVDecodeEncode(t *testing.T) {
	// Test CSV decode directly
	f := &CSVFormat{}
	vals, err := f.Decode("name,score\nAlice,100\nBob,200")
	if err != nil {
		t.Fatalf("CSV decode: %v", err)
	}
	if len(vals) != 1 {
		t.Fatalf("CSV decode: got %d values, want 1", len(vals))
	}
	if !core.IsTableType(vals[0]) {
		t.Fatal("CSV decode: result should be a table type")
	}
	_lst, _ := core.AsList(vals[0])
	rows := _lst.Slice()
	if len(rows) != 2 {
		t.Fatalf("CSV decode: got %d rows, want 2", len(rows))
	}

	// Test CSV encode (roundtrip)
	out, err := f.Encode(vals[0])
	if err != nil {
		t.Fatalf("CSV encode: %v", err)
	}
	if !strings.Contains(out, "name,score") || !strings.Contains(out, "Alice") {
		t.Errorf("CSV encode: output = %q, missing expected content", out)
	}
}

func TestExtraTSVDecodeEncode(t *testing.T) {
	// Test TSV decode directly
	f := &TSVFormat{}
	vals, err := f.Decode("col1\tcol2\nval1\tval2\nval3\tval4")
	if err != nil {
		t.Fatalf("TSV decode: %v", err)
	}
	if len(vals) != 1 {
		t.Fatalf("TSV decode: got %d values, want 1", len(vals))
	}
	_lst, _ := core.AsList(vals[0])
	rows := _lst.Slice()
	if len(rows) != 2 {
		t.Fatalf("TSV decode: got %d rows, want 2", len(rows))
	}

	// Test TSV encode (roundtrip)
	out, err := f.Encode(vals[0])
	if err != nil {
		t.Fatalf("TSV encode: %v", err)
	}
	if !strings.Contains(out, "col1\tcol2") {
		t.Errorf("TSV encode: output = %q, missing header", out)
	}
}

func TestExtraCSVDecodeEmpty(t *testing.T) {
	f := &CSVFormat{}
	vals, err := f.Decode("")
	if err != nil {
		t.Fatalf("CSV decode empty: %v", err)
	}
	if len(vals) != 1 {
		t.Fatalf("CSV decode empty: got %d values, want 1", len(vals))
	}
}

func TestExtraCSVEncodeListOfMaps(t *testing.T) {
	// Encode a plain list of maps (not TableData) via encodeDelimited
	f := &CSVFormat{}
	om1 := core.NewOrderedMap()
	om1.Set("x", core.NewString("a"))
	om1.Set("y", core.NewString("b"))
	om2 := core.NewOrderedMap()
	om2.Set("x", core.NewString("c"))
	om2.Set("y", core.NewString("d"))
	v := core.NewList([]core.Value{core.NewMap(om1), core.NewMap(om2)})
	out, err := f.Encode(v)
	if err != nil {
		t.Fatalf("CSV encode list of maps: %v", err)
	}
	if !strings.Contains(out, "x,y") {
		t.Errorf("CSV encode: output = %q, missing header", out)
	}
	if !strings.Contains(out, "a,b") {
		t.Errorf("CSV encode: output = %q, missing row data", out)
	}
}

func TestExtraCSVEncodeNonTable(t *testing.T) {
	// Encode a non-table value (scalar) should return String()
	f := &CSVFormat{}
	out, err := f.Encode(core.NewInteger(42))
	if err != nil {
		t.Fatalf("CSV encode scalar: %v", err)
	}
	if out != "42" {
		t.Errorf("CSV encode scalar: got %q, want '42'", out)
	}
}

func TestExtraCSVEncodeQuoting(t *testing.T) {
	// String values containing commas should be quoted
	f := &CSVFormat{}
	om := core.NewOrderedMap()
	om.Set("val", core.NewString("hello,world"))
	v := core.NewList([]core.Value{core.NewMap(om)})
	out, err := f.Encode(v)
	if err != nil {
		t.Fatalf("CSV encode quoting: %v", err)
	}
	if !strings.Contains(out, `"hello,world"`) {
		t.Errorf("CSV encode quoting: got %q, want quoted value", out)
	}
}

func TestExtraCSVEncodeEmptyColumns(t *testing.T) {
	// Empty list should produce empty string
	f := &CSVFormat{}
	v := core.NewList([]core.Value{})
	out, err := f.Encode(v)
	if err != nil {
		t.Fatalf("CSV encode empty: %v", err)
	}
	if out != "" {
		t.Errorf("CSV encode empty: got %q, want empty", out)
	}
}

func TestExtraCSVEncodeNonStringValues(t *testing.T) {
	// Non-string values in map rows should use .String()
	f := &CSVFormat{}
	om := core.NewOrderedMap()
	om.Set("num", core.NewInteger(99))
	om.Set("flag", core.NewBoolean(true))
	v := core.NewList([]core.Value{core.NewMap(om)})
	out, err := f.Encode(v)
	if err != nil {
		t.Fatalf("CSV encode non-string: %v", err)
	}
	if !strings.Contains(out, "99") || !strings.Contains(out, "true") {
		t.Errorf("CSV encode non-string: got %q", out)
	}
}
