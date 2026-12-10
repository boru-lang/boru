package core

import "strings"

// listFormatBehavior renders a List value, dispatching on the
// internal payload sub-shape (TableTypeInfo, TableData,
// MaterializerPayload, ChildTypeInfo, plain ListPayload). Moved
// from Value.String at Step 10 — the kernel's render switch no
// longer carries TList sub-payload logic; the Behavior owns it.
type listFormatBehavior struct{}

func (listFormatBehavior) Match(v Value, t *Type) bool { return DefaultBehavior.Match(v, t) }
func (listFormatBehavior) matchesAsDefault()           {}
func (listFormatBehavior) Equal(a, b Value) bool       { return DefaultBehavior.Equal(a, b) }
func (listFormatBehavior) Format(v Value) string {
	var w render
	return w.end(w.strList(v))
}

// strList is the List renderer inside a walk.
func (w *render) strList(v Value) string {
	if tt, ok := v.Data().(TableTypeInfo); ok {
		return w.formatFieldBag("table", tt.Record.Fields)
	}
	if td, ok := v.Data().(TableData); ok {
		return w.formatTableDataAsList(td)
	}
	if mp, ok := v.Data().(MaterializerPayload); ok {
		td, err := mp.M.Materialize()
		if err != nil {
			return "query(error:" + err.Error() + ")"
		}
		return w.formatTableDataAsList(td)
	}
	if mz, ok := v.Data().(Materializer); ok {
		td, err := mz.Materialize()
		if err != nil {
			return "query(error:" + err.Error() + ")"
		}
		return w.formatTableDataAsList(td)
	}
	if ct, ok := v.Data().(ChildTypeInfo); ok {
		// Include any inline elements (`[:Integer 1 2 3]`) — dropping
		// them made String lossy where canon keeps them (found by the
		// TS parser stream-parity diff).
		parts := make([]string, 0, len(ct.Elements)+1)
		parts = append(parts, ":"+w.str(ct.Child))
		for _, e := range ct.Elements {
			parts = append(parts, w.str(e))
		}
		return "[" + strings.Join(parts, " ") + "]"
	}
	_lst, _ := AsList(v)
	elems := _lst.Elems()
	parts := make([]string, 0, len(elems))
	for i := 0; i < len(elems); i++ {
		// Display-only: collapse a parser-grouped dot chain
		// `( recv get k … )` back to `recv.k.…` for readable quoted code.
		if s, end, ok := resugarDotChain(elems, i); ok {
			parts = append(parts, s)
			i = end
			continue
		}
		parts = append(parts, w.str(elems[i]))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// formatTableDataAsList renders a table's rows after its schema — a table
// value, and a materialized query result, which renders as the table it
// yields.
func (w *render) formatTableDataAsList(td TableData) string {
	rowParts := make([]string, len(td.Rows))
	for i, row := range td.Rows {
		rowParts[i] = w.str(row)
	}
	return w.formatFieldBag("table", td.Record.Fields) + "[" + strings.Join(rowParts, " ") + "]"
}

// resugarDotChain recognises a parser-grouped dot-access run inside a
// quoted list — `( recv get k1 [get|getr k2]* )` where the receiver and
// every key is a bare Word — and renders it as `recv.k1.k2` (`!.` for
// getr). It returns the rendered string, the index of the run's closing
// paren, and whether a chain matched.
//
// Display-only: this is reached via Value.String (REPL / inspect output),
// NOT CanonValue — which has its own list rendering and doubles as the
// value-comparison key, so it is deliberately left untouched. Only the
// all-bare-Word shape is re-sugared; nested-group receivers (`(expr).k`)
// and computed `(expr)` keys (`m.(expr)`) render verbatim.
func resugarDotChain(elems []Value, i int) (string, int, bool) {
	if !IsOpenParen(&elems[i]) || i+1 >= len(elems) || !IsWord(&elems[i+1]) {
		return "", 0, false
	}
	recv, _ := AsWord(&elems[i+1])
	var b strings.Builder
	b.WriteString(recv.Name)
	j := i + 2
	for j+1 < len(elems) && IsWord(&elems[j]) {
		verb, _ := AsWord(&elems[j])
		if !IsGetWord(verb.Name) && !IsGetrWord(verb.Name) {
			break
		}
		if !IsWord(&elems[j+1]) {
			return "", 0, false // computed / non-word key — leave verbatim
		}
		key, _ := AsWord(&elems[j+1])
		if IsGetrWord(verb.Name) {
			b.WriteString("!.")
		} else {
			b.WriteString(".")
		}
		b.WriteString(key.Name)
		j += 2
	}
	if j == i+2 || j >= len(elems) || !IsCloseParen(&elems[j]) {
		return "", 0, false // no segment consumed, or no clean close
	}
	return b.String(), j, true
}

// joinEntries renders m's entries as "k:render(v)" joined by spaces —
// the ONE k:v body every field-bag and map render shares (Value.String
// for display, CanonValue for canon, class/resource instance field
// bags). Each key is spelled as canon spells it (canonKey): bare when it
// lexes back as itself, quoted otherwise, so the display of a key that
// holds a space or a control character reads back too (NUR531). Keys
// iterate in insertion order; commas are optional in boru source and
// the default render omits them.
func joinEntries(m ReadMap, render func(Value) string) string {
	parts := make([]string, 0, m.Len())
	for _, k := range m.Keys() {
		val, _ := m.Get(k)
		parts = append(parts, canonKey(k)+":"+render(val))
	}
	return strings.Join(parts, " ")
}

// formatFieldBag renders an OrderedMap of field name → value as
// `name{k:v …}` — the shared render shape of record / options /
// table-schema type values.
func (w *render) formatFieldBag(name string, fields *OrderedMap) string {
	return name + "{" + joinEntries(fields, w.str) + "}"
}

// mapFormatBehavior renders a Map value, dispatching on the
// internal payload sub-shape (ChildTypeInfo, RecordTypeInfo,
// OptionsTypeInfo, plain MapPayload). Moved from Value.String at
// Step 10.
type mapFormatBehavior struct{}

func (mapFormatBehavior) Match(v Value, t *Type) bool { return DefaultBehavior.Match(v, t) }
func (mapFormatBehavior) matchesAsDefault()           {}
func (mapFormatBehavior) Equal(a, b Value) bool       { return DefaultBehavior.Equal(a, b) }
func (mapFormatBehavior) Format(v Value) string {
	var w render
	return w.end(w.strMap(v))
}

// strMap is the Map renderer inside a walk.
func (w *render) strMap(v Value) string {
	if ct, ok := v.Data().(ChildTypeInfo); ok {
		// Include any inline entries (`{:Integer a:1}`) — the map twin
		// of the typed-list element render above.
		parts := make([]string, 0, len(ct.Entries)+1)
		parts = append(parts, ":"+w.str(ct.Child))
		for _, e := range ct.Entries {
			parts = append(parts, canonKey(e.Key)+":"+w.str(e.Value))
		}
		return "{" + strings.Join(parts, " ") + "}"
	}
	if rt, ok := v.Data().(RecordTypeInfo); ok {
		return w.formatFieldBag("record", rt.Fields)
	}
	if ot, ok := v.Data().(OptionsTypeInfo); ok {
		return w.formatFieldBag("options", ot.Fields)
	}
	m, _ := AsMap(v)
	if m == nil {
		return "{}"
	}
	// A module NAMESPACE (facet-carrying Map) renders compactly as its
	// export-key summary: the values are typically whole fn definitions
	// (and, transitively, other namespaces), so the plain k:v body would
	// spill entire module APIs into stack traces and REPL echoes.
	if ns := ModuleNSOf(v); ns != nil {
		return "Module(" + ns.Name + "){" + strings.Join(m.Keys(), " ") + "}"
	}
	return "{" + joinEntries(m, w.str) + "}"
}

func init() {
	TList.ensureTMeta().Behavior = listFormatBehavior{}
	TMap.ensureTMeta().Behavior = mapFormatBehavior{}
}
