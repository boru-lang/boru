package modules

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// buildReport builds the "boru:report" native module (Report namespace):
// pretty-printers for the kernel's value types — records and tables
// above all, but any value renders. Each word answers a String, so the
// caller composes it with print, an error message or more formatting; no
// word writes anywhere itself.
//
//	import "boru:report"
//	some-record Report.record print
//	some-table  Report.table  print
//	some-value  Report.value  print
func buildReport(parent *core.Registry) (core.ModuleDesc, error) {
	return pure.BuildNative(parent, "boru:report", "Report", reportNatives(), reportExportMap)
}

// reportExportMap exports each report word as a wrapper from Any to
// String: the word renders whatever it is given.
func reportExportMap(home *core.Registry) *core.OrderedMap {
	exports := core.NewOrderedMap()
	exports.Set("value", pure.WrapTyped("report-value", home, core.TString, core.TAny))
	exports.Set("record", pure.WrapTyped("report-record", home, core.TString, core.TAny))
	exports.Set("table", pure.WrapTyped("report-table", home, core.TString, core.TAny))
	exports.Set("list", pure.WrapTyped("report-list", home, core.TString, core.TAny))
	return exports
}

// reportNatives are the four report words, each from Any to the String
// its renderer makes.
func reportNatives() []core.NativeFunc {
	return []core.NativeFunc{
		reportNative("report-value", core.FormatForPrint),
		reportNative("report-record", formatRecord),
		reportNative("report-table", formatTableValue),
		reportNative("report-list", formatListValue),
	}
}

// reportNative is the word name that renders its one argument, of any
// type, as the String render makes of it.
func reportNative(name string, render func(core.Value) string) core.NativeFunc {
	return core.NativeFunc{
		Name: name,
		Signatures: []core.Signature{{
			Args: []*core.Type{core.TAny},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				return []core.Value{core.NewString(render(args[0]))}, nil
			}),
			Returns: []*core.Type{core.TString}, BarrierPos: -1,
		}},
	}
}

// formatRecord renders a Map as a vertical key:value block aligned on
// the colon. Falls back to FormatForPrint for non-Map values so the
// word is safe to call on heterogeneous inputs.
func formatRecord(v core.Value) string {
	if !core.IsConcrete(&v) {
		return core.FormatForPrint(v)
	}
	m, err := core.RequireConcreteMap(v, "Report.record")
	if err != nil {
		return core.FormatForPrint(v)
	}
	keys := m.Keys()
	if len(keys) == 0 {
		return "(empty record)"
	}
	maxKey := 0
	for _, k := range keys {
		if len(k) > maxKey {
			maxKey = len(k)
		}
	}
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('\n')
		}
		val, _ := m.Get(k)
		b.WriteString(core.PadRight(k, maxKey))
		b.WriteString(" : ")
		b.WriteString(core.FormatForPrint(val))
	}
	return b.String()
}

// formatTableValue renders a TableData with aligned columns and a
// header row. When v is a plain list of maps, the columns are derived
// from the union of keys (in first-seen order) and an ad-hoc table is
// rendered.
func formatTableValue(v core.Value) string {
	if !core.IsConcrete(&v) {
		return core.FormatForPrint(v)
	}
	if core.IsTableType(v) {
		return core.FormatForPrint(v)
	}
	if !v.Parent().Equal(core.TList) {
		return core.FormatForPrint(v)
	}
	rows, err := core.AsList(v)
	if err != nil {
		return core.FormatForPrint(v)
	}
	if rows.Len() == 0 {
		return "(empty table)"
	}
	cols := []string{}
	seen := map[string]bool{}
	for _, row := range rows.Elems() {
		if !row.Parent().Equal(core.TMap) || !core.IsConcrete(&row) {
			return core.FormatForPrint(v)
		}
		rm, _ := core.AsMap(row)
		if rm == nil {
			return core.FormatForPrint(v)
		}
		for _, k := range rm.Keys() {
			if !seen[k] {
				seen[k] = true
				cols = append(cols, k)
			}
		}
	}
	cells := make([][]string, rows.Len())
	for i, row := range rows.Elems() {
		cells[i] = make([]string, len(cols))
		rm, _ := core.AsMap(row)
		for j, c := range cols {
			if cv, ok := rm.Get(c); ok {
				cells[i][j] = core.FormatForPrint(cv)
			}
		}
	}
	widths := make([]int, len(cols))
	for j, c := range cols {
		widths[j] = len(c)
	}
	for _, r := range cells {
		for j, cell := range r {
			if len(cell) > widths[j] {
				widths[j] = len(cell)
			}
		}
	}
	var b strings.Builder
	for j, c := range cols {
		if j > 0 {
			b.WriteString(" | ")
		}
		b.WriteString(core.PadRight(c, widths[j]))
	}
	b.WriteByte('\n')
	for j := range cols {
		if j > 0 {
			b.WriteString("-+-")
		}
		b.WriteString(strings.Repeat("-", widths[j]))
	}
	b.WriteByte('\n')
	for i, r := range cells {
		if i > 0 {
			b.WriteByte('\n')
		}
		for j, cell := range r {
			if j > 0 {
				b.WriteString(" | ")
			}
			b.WriteString(core.PadRight(cell, widths[j]))
		}
	}
	return b.String()
}

// formatListValue renders a list one element per line, indexed.
// Falls back to FormatForPrint when v is not a concrete list.
func formatListValue(v core.Value) string {
	if !core.IsConcrete(&v) {
		return core.FormatForPrint(v)
	}
	if !v.Parent().Equal(core.TList) {
		return core.FormatForPrint(v)
	}
	rows, err := core.AsList(v)
	if err != nil {
		return core.FormatForPrint(v)
	}
	if rows.Len() == 0 {
		return "(empty list)"
	}
	idxWidth := len(fmt.Sprintf("%d", rows.Len()-1))
	var b strings.Builder
	for i, e := range rows.Elems() {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(core.PadRight(fmt.Sprintf("[%d]", i), idxWidth+2))
		b.WriteByte(' ')
		b.WriteString(core.FormatForPrint(e))
	}
	return b.String()
}
