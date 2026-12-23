package modules

import (
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// reportText runs src on a registry that has imported boru:report and
// answers the one String it leaves; anything else fails the test.
func reportText(t *testing.T, src string) string {
	t.Helper()
	out, err := runSrc(t, moduleRegistry(t, Report()), src)
	if err != nil || len(out) != 1 {
		t.Fatalf("%s = %v (%v), want one value", src, out, err)
	}
	s, err := out[0].AsConcreteString()
	if err != nil {
		t.Fatalf("%s = %v, want a String", src, out[0])
	}
	return s
}

// Report.value renders any value as its print form.
func TestReportValue(t *testing.T) {
	for src, want := range map[string]string{
		`42 Report.value`:               "42",
		`{name:"alice"} Report.value`:   `{"name": "alice"}`,
		`"text" Report.value`:           "text",
		`[1 [2 3]] Report.value`:        "[1, [2, 3]]",
		`Report.value {name:"bob"}`:     `{"name": "bob"}`,
		`Report.value (Report.value 7)`: "7",
	} {
		if got := reportText(t, src); got != want {
			t.Errorf("%s = %q, want %q", src, got, want)
		}
	}
}

// Report.record renders a map as key : value lines, the keys padded to
// the longest, in the map's order; an empty map has its own line, and
// anything that is not a map renders as its print form.
func TestReportRecord(t *testing.T) {
	for src, want := range map[string]string{
		`{name:"alice" age:30} Report.record`: "name : alice\nage  : 30",
		`{age:30} Report.record`:              "age : 30",
		`{} Report.record`:                    "(empty record)",
		`42 Report.record`:                    "42",
		`[1 2] Report.record`:                 "[1, 2]",
	} {
		if got := reportText(t, src); got != want {
			t.Errorf("%s = %q, want %q", src, got, want)
		}
	}
}

// Report.table renders a list of maps as a grid: a header of the keys in
// the order the rows first name them, a rule, and a row per map, each
// column as wide as its widest cell, a key a row lacks left blank. An
// empty list has its own line; a list whose rows are not all maps, and
// anything that is not a list, render as their print form.
func TestReportTable(t *testing.T) {
	for src, want := range map[string]string{
		`[{a:1 b:2} {a:3 b:4}] Report.table`: "a | b\n--+--\n1 | 2\n3 | 4",
		`[{a:1} {b:2}] Report.table`:         "a | b\n--+--\n1 |  \n  | 2",
		`[{a:12345}] Report.table`:           "a    \n-----\n12345",
		`[{name:"x"}] Report.table`:          "name\n----\nx   ",
		`[] Report.table`:                    "(empty table)",
		`[1 2 3] Report.table`:               "[1, 2, 3]",
		`[{a:1} 2] Report.table`:             `[{"a": 1}, 2]`,
		`42 Report.table`:                    "42",
		`{a:1} Report.table`:                 `{"a": 1}`,
	} {
		if got := reportText(t, src); got != want {
			t.Errorf("%s = %q, want %q", src, got, want)
		}
	}
}

// Report.list renders a list a line per element, each after its index in
// brackets, the indexes padded to the widest; an empty list has its own
// line, and anything that is not a list renders as its print form.
func TestReportList(t *testing.T) {
	for src, want := range map[string]string{
		`[10 20 30] Report.list`: "[0] 10\n[1] 20\n[2] 30",
		`[42] Report.list`:       "[0] 42",
		`[] Report.list`:         "(empty list)",
		`42 Report.list`:         "42",
		`{a:1} Report.list`:      `{"a": 1}`,
	} {
		if got := reportText(t, src); got != want {
			t.Errorf("%s = %q, want %q", src, got, want)
		}
	}
	elems := make([]core.Value, 11)
	lines := make([]string, 11)
	for i := range elems {
		elems[i] = core.NewInteger(int64(i))
		lines[i] = fmt.Sprintf("%-4s %d", fmt.Sprintf("[%d]", i), i)
	}
	if got, want := formatListValue(core.NewList(elems)), strings.Join(lines, "\n"); got != want {
		t.Errorf("eleven elements = %q, want %q", got, want)
	}
}

// Each renderer passes a value it cannot read as the shape it renders to
// FormatForPrint, and never reads a payload that is not there: a bare type
// literal (not concrete), a real Table (its rows are not a list's), a list
// or map whose payload the accessors decline, and a list whose row is one.
func TestReportFallbacks(t *testing.T) {
	litMap, litList := core.NewTypeLiteral(core.TMap), core.NewTypeLiteral(core.TList)
	rec := core.NewOrderedMap()
	rec.Set("a", core.NewTypeLiteral(core.TInteger))
	row := core.NewOrderedMap()
	row.Set("a", core.NewInteger(1))
	table := core.NewValueRaw(core.TList, core.TableData{
		Record: core.RecordTypeInfo{Fields: rec},
		Rows:   []core.Value{core.NewMap(row)},
	})
	extList := core.NewExtension(core.TList, "not a list")
	extMap := core.NewExtension(core.TMap, "not a map")
	rowOfExt := core.NewList([]core.Value{extMap})
	for _, c := range []struct {
		name   string
		render func(core.Value) string
		v      core.Value
	}{
		{"record of a Map type literal", formatRecord, litMap},
		{"record of a map the accessors decline", formatRecord, extMap},
		{"table of a List type literal", formatTableValue, litList},
		{"table of a Table", formatTableValue, table},
		{"table of a list the accessors decline", formatTableValue, extList},
		{"table of a list whose row the accessors decline", formatTableValue, rowOfExt},
		{"list of a List type literal", formatListValue, litList},
		{"list of a list the accessors decline", formatListValue, extList},
	} {
		if got, want := c.render(c.v), core.FormatForPrint(c.v); got != want {
			t.Errorf("%s = %q, want its print form %q", c.name, got, want)
		}
	}
}

// Each word renders whatever it is given: its one parameter is Any and its
// result a String, which the check pass reads.
func TestReportWordTypes(t *testing.T) {
	desc, err := Report().Resolve(testRegistry(t))
	if err != nil {
		t.Fatal(err)
	}
	om := desc.Exports["Report"]
	if got := strings.Join(om.Keys(), " "); got != "value record table list" {
		t.Fatalf("Report exports %s, want value record table list", got)
	}
	for _, key := range om.Keys() {
		v, _ := om.Get(key)
		fn, ok := core.FnDefCopy(v.Data())
		if !ok || len(fn.Signatures) != 1 {
			t.Fatalf("Report.%s: %v, want a function of one signature", key, v)
		}
		sig := fn.Signatures[0]
		if len(sig.Params) != 1 || sig.Params[0].Type != core.TAny || len(sig.Returns) != 1 || sig.Returns[0] != core.TString {
			t.Errorf("Report.%s: params %v, returns %v; want Any to String", key, sig.Params, sig.Returns)
		}
	}
}
