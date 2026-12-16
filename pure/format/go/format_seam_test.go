package format

import (
	"errors"
	"strings"
	"testing"

	jsonic "github.com/tabnas/jsonic/go"

	core "github.com/boru-lang/boru/core/go"
)

// Wave-6 coverage for format.go: the decoders' error arms (a conversion
// refused past the bound, a CSV grammar installer that declines) and the
// delimited helpers (convertDelimitedRecords, delimitedCellValue).

// The JSON decoder hands up its conversion's error: a document nested past
// the bound parses, and the conversion to a value refuses it.
func TestJSONFormatDecodeConversionError(t *testing.T) {
	if _, err := (&JSONFormat{}).Decode(depthJSONText(core.MaxValueDepth)); err != nil {
		t.Fatalf("json at the bound: %v", err)
	}
	if _, err := (&JSONFormat{}).Decode(depthJSONText(core.MaxValueDepth + 1)); !core.IsValueTooDeep(err) {
		t.Fatalf("json nested past the bound: %v; want the refusal", err)
	}
}

// The jsonic decoder hands up its conversion's error the same way.
func TestJsonicFormatDecodeConversionError(t *testing.T) {
	if _, err := (&JsonicFormat{}).Decode(depthJSONText(core.MaxValueDepth)); err != nil {
		t.Fatalf("jsonic at the bound: %v", err)
	}
	if _, err := (&JsonicFormat{}).Decode(depthJSONText(core.MaxValueDepth + 1)); !core.IsValueTooDeep(err) {
		t.Fatalf("jsonic nested past the bound: %v; want the refusal", err)
	}
}

// An installer that declines is the CSV grammar's error, handed up.
func TestDecodeDelimitedConfigureError(t *testing.T) {
	declines := func(*jsonic.Jsonic, map[string]any) error {
		return errors.New("plugin declined")
	}
	if _, err := decodeDelimitedWith(declines, "a,b\n1,2", ","); err == nil ||
		!strings.Contains(err.Error(), "plugin declined") {
		t.Fatalf("expected configure error, got %v", err)
	}
}

func TestDecodeDelimitedParseError(t *testing.T) {
	if _, err := decodeDelimited("\"unclosed", ","); err == nil ||
		!strings.Contains(err.Error(), "csv:") {
		t.Fatalf("expected parse error, got %v", err)
	}
}

func TestConvertDelimitedRecordsShapeGuards(t *testing.T) {
	// Non-slice header row → empty list.
	v := convertDelimitedRecords([]any{"not-a-row"})
	if lst, _ := core.AsList(v); lst.Len() != 0 {
		t.Fatalf("non-slice header should yield empty list, got %v", v)
	}
	// Empty header row → empty list.
	v = convertDelimitedRecords([]any{[]any{}})
	if lst, _ := core.AsList(v); lst.Len() != 0 {
		t.Fatalf("empty header should yield empty list, got %v", v)
	}
	// A non-slice data row is skipped; a short row pads with "".
	v = convertDelimitedRecords([]any{
		[]any{"a", "b"},
		"stray",
		[]any{"only-a"},
	})
	lst, _ := core.AsList(v)
	if lst.Len() != 1 {
		t.Fatalf("expected one surviving row, got %d", lst.Len())
	}
	row, _ := core.AsMap(lst.Slice()[0])
	bVal, _ := row.Get("b")
	if s, _ := core.AsString(bVal); s != "" {
		t.Fatalf("short row must pad b with empty string, got %v", bVal)
	}
}

func TestDelimitedCellValueArms(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{"x", "'x'"},
		{2.0, "2"},
		{1.5, "1.5"},
		{true, "true"},
		{map[string]any{"k": "v"}, "'map[k:v]'"},
	}
	for _, tc := range cases {
		if got := delimitedCellValue(tc.in).String(); got != tc.want {
			t.Errorf("delimitedCellValue(%v) = %s, want %s", tc.in, got, tc.want)
		}
	}
}
