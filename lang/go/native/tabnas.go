package native

import (
	"encoding/json"
	"fmt"

	parser "github.com/boru-lang/boru/parser/go"
	tabnascsv "github.com/tabnas/csv/go"
	tabnasfeed "github.com/tabnas/feed/go"
	tabnasini "github.com/tabnas/ini/go"
	tabnasjson "github.com/tabnas/json/go"
	tabnasjson5 "github.com/tabnas/json5/go"
	tabnasjsonc "github.com/tabnas/jsonc/go"
	tabnasjsonic "github.com/tabnas/jsonic/go"
	tabnasmarkdown "github.com/tabnas/markdown/go"
	tabnastoml "github.com/tabnas/toml/go"
	tabnasxml "github.com/tabnas/xml/go"
	tabnasyaml "github.com/tabnas/yaml/go"
	tabnaszon "github.com/tabnas/zon/go"
)

// The tabnas decoder core — the single source of truth for the tabnas
// parser family (github.com/tabnas/*). It is consumed by BOTH the `read`
// word (via DefaultFormats / TabnasFormat in format.go) and the `parse`
// word (the boru:parselang module builds its built-in kinds from
// TabnasKinds). It lives in native — below modules — because the import
// direction is eng < native < modules, so a modules-level definition
// could never be shared down into native's read pipeline.

// TabnasParser is the shape of a tabnas decoder: source text + the
// caller's `parse`/`read` opts → generic Go data (map[string]any / []any
// / scalars), or a parse error.
type TabnasParser func(src string, opts map[string]any) (any, error)

// TabnasKind describes one tabnas decoder: its parse fn, the Value
// converter (generic vs xml), and its declared output type. Both
// surfaces consume this descriptor — read wraps it as a TabnasFormat,
// parse wraps it as a ParseLang (the ParseLangSpec handler).
type TabnasKind struct {
	// Name is the format / parser-kind atom ("ini", "xml", …).
	Name string
	// Returns is the declared output type (TMap/TList/TXml/TAny).
	Returns *Type
	// Parse runs the decoder over the source string with the given opts.
	Parse TabnasParser
	// Convert maps the decoder's generic output to a boru Value —
	// pure.AnyToValueStrict for most kinds, tabnasXmlToValue for xml. Data
	// nested past core.MaxValueDepth is refused with `evaluation_limit`
	// (value_depth.go): a document is as deep as its text, and a parser
	// takes in more than the Go stack holds.
	Convert func(any) (Value, error)
}

// TabnasKinds returns the parser kinds backed by the tabnas parser family.
// The slice order is significant — boru:parselang's ParseLang.kinds is
// pinned to it (lang/spec/module-parselang.tsv §3), so new kinds append at
// the end rather than insert mid-list.
//
// Shapes: the JSON family (json / jsonic / json5 / jsonc) plus yaml / zon
// yield whatever their top level denotes (Map, List or scalar); csv yields
// a List of rows; ini / toml / xml / feed / markdown yield a Map (xml a
// dedicated Node/Xml value, markdown an mdast-adjacent AST document).
//
// Opts: the middle `parse <kind> <opts> <source>` map (and read's
// non-reserved options) is forwarded to the jsonic-plugin kinds (json5 /
// jsonc / csv / xml / markdown / feed), whose option model IS a generic
// map — e.g. `parse csv {field:{separation:';'}}`. The standalone-Parse
// kinds (json / jsonic / yaml / toml / zon / ini) take typed (not map)
// options upstream, so they ignore opts for now.
func TabnasKinds() []TabnasKind {
	// jsonicPlugin adapts a tabnas jsonic plugin (json5, csv, xml, …) — which
	// installs its grammar onto a parser instance from a map of options — into
	// a TabnasParser, merging the caller's opts over the kind's defaults.
	jsonicPlugin := func(defaults map[string]any, install func(*tabnasjsonic.Jsonic, map[string]any) error) TabnasParser {
		return func(src string, opts map[string]any) (any, error) {
			j := parser.SafeMake()
			if err := install(j, mergeOpts(defaults, opts)); err != nil { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
				return nil, err
			}
			return j.Parse(src)
		}
	}
	ignoreOpts := func(parse func(string) (any, error)) TabnasParser {
		return func(src string, _ map[string]any) (any, error) { return parse(src) }
	}
	defs := []struct {
		name    string
		returns *Type
		parse   TabnasParser
	}{
		// INI: [section] headers nest a Map; booleans decode to Booleans.
		{"ini", TMap, ignoreOpts(func(s string) (any, error) { return tabnasini.Parse(s) })},
		// JSON family — top level may be an object, array or scalar.
		{"json", TAny, ignoreOpts(func(s string) (any, error) { return tabnasjson.Parse(s) })},
		{"jsonic", TAny, ignoreOpts(func(s string) (any, error) { return parser.SafeParse(s) })},
		{"json5", TAny, jsonicPlugin(tabnasjson5.Defaults(), tabnasjson5.Json5)},
		{"jsonc", TAny, jsonicPlugin(nil, tabnasjsonc.Jsonc)},
		// CSV: a List of rows, each row a List of field strings.
		{"csv", TList, jsonicPlugin(nil, tabnascsv.Csv)},
		{"toml", TMap, ignoreOpts(func(s string) (any, error) { return tabnastoml.Parse(s) })},
		{"yaml", TAny, ignoreOpts(func(s string) (any, error) { return tabnasyaml.Parse(s) })},
		// XML: a Node/Xml element tree — the SAME value an embedded
		// `<tag>…</tag>` literal produces, so a parsed document and a
		// source literal are interchangeable. See design/XML-LITERAL.0.md §5.6.
		{"xml", TXml, jsonicPlugin(nil, tabnasxml.Xml)},
		{"zon", TAny, ignoreOpts(func(s string) (any, error) { return tabnaszon.Parse(s) })},
		// Markdown: the mdast-adjacent AST the plugin documents — a
		// `{type:'document' children:[…]}` Map whose nodes carry `type` plus
		// their own fields (`depth` on a heading, `value` on text, GFM
		// `table`/`tableRow`/`tableCell` with an `align` list). Walk it by
		// key, not by row index.
		{"markdown", TMap, func(s string, opts map[string]any) (any, error) {
			j := parser.SafeMake()
			if err := j.UseDefaults(tabnasmarkdown.Markdown, tabnasmarkdown.Defaults,
				mergeOpts(nil, opts)); err != nil { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
				return nil, err
			}
			return j.Parse(s)
		}},
		// Feed (RSS/Atom): normalised to a Map. The plugin returns a typed
		// AtomFeed struct, so a JSON round-trip flattens it to generic data.
		{"feed", TMap, func(s string, opts map[string]any) (any, error) {
			j := parser.SafeMake()
			if err := tabnasfeed.Feed(j, mergeOpts(tabnasfeed.Defaults, opts)); err != nil { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
				return nil, err
			}
			v, err := j.Parse(s)
			if err != nil {
				return nil, err
			}
			return jsonRoundTrip(v)
		}},
	}
	kinds := make([]TabnasKind, len(defs))
	for i, d := range defs {
		// XML decodes to a dedicated Node/Xml value (not a generic Map) so
		// `parse xml` and an embedded `<…>` literal yield the same shape;
		// every other kind uses the generic any→Value conversion.
		convert := tabnasConverter(d.name)
		kinds[i] = TabnasKind{
			Name:    d.name,
			Returns: d.returns,
			Parse:   d.parse,
			Convert: convert,
		}
	}
	return kinds
}

// tabnasConverter is kind name's Convert: XML to a Node/Xml element tree,
// every other kind the generic conversion. A document nested past
// core.MaxValueDepth is refused with `evaluation_limit`, the kind named.
func tabnasConverter(name string) func(any) (Value, error) {
	return func(v any) (Value, error) {
		w := &valueWalk{}
		var out Value
		if name == "xml" {
			out = w.fromXml(v)
		} else {
			out = w.fromDecoded(v)
		}
		if err := w.refused(name); err != nil {
			return Value{}, err
		}
		return out, nil
	}
}

// OptsToMap converts a parser/read options value (the middle `parse <kind>
// <opts> <source>` map, or read's non-reserved options, `{}` when none) to
// a generic map[string]any the tabnas plugins understand. A non-Map /
// empty / non-concrete value yields nil, so a kind's defaults pass through
// mergeOpts untouched. The word's answer depends on the options, so options
// nested past core.MaxValueDepth are refused with `evaluation_limit` for
// word, not dropped.
func OptsToMap(v Value, word string) (map[string]any, error) {
	if !v.Parent().ConformsTo(TMap) || !IsConcrete(&v) {
		return nil, nil
	}
	conv, err := valueToAnyStrict(v, word)
	if err != nil {
		return nil, err
	}
	m, ok := conv.(map[string]any)
	if !ok { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		return nil, nil
	}
	return m, nil
}

// mergeOpts returns a fresh map of base overlaid with over — the caller's
// `parse`/`read` opts win over a kind's defaults, leaving both inputs
// untouched. Either may be nil.
func mergeOpts(base, over map[string]any) map[string]any {
	if len(base) == 0 && len(over) == 0 {
		return nil
	}
	out := make(map[string]any, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

// jsonRoundTrip flattens an arbitrary Go value (e.g. a typed feed struct) to
// generic data — map[string]any / []any / scalars — via encoding/json, so the
// shared converter can handle it uniformly.
func jsonRoundTrip(v any) (any, error) {
	b, err := jsonMarshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// tabnasXmlToValue maps the tabnas XML decoder's output to a Node/Xml
// element value, the same shape an embedded `<tag>…</tag>` literal
// produces. The decoder yields `{name, localName, attributes, children}`
// where children interleaves text strings and nested element maps; this
// walks that tree into NewXmlElement(tag, attr, cren). A non-element top
// level (defensive) falls back to the generic conversion. A document
// nested past core.MaxValueDepth is refused.
func tabnasXmlToValue(v any) (Value, error) {
	w := &valueWalk{}
	out := w.fromXml(v)
	if err := w.refused("xml"); err != nil {
		return Value{}, err
	}
	return out, nil
}

// fromXml is tabnasXmlToValue on the walk w: a child element is a level
// below its parent.
func (w *valueWalk) fromXml(v any) Value {
	m, ok := v.(map[string]any)
	if !ok {
		return w.fromDecoded(v)
	}
	tag, _ := m["name"].(string)
	attr := NewOrderedMap()
	if am, ok := m["attributes"].(*tabnasjsonic.OrderedMap); ok {
		// In document order, as tabnas/xml hands them back: the order an
		// embedded `<tag …>` literal keeps (parser/go/xml_literal.go).
		for _, k := range am.Keys {
			attr.Set(k, NewString(fmt.Sprintf("%v", am.Vals[k])))
		}
	}
	var cren []Value
	if ch, ok := m["children"].([]any); ok {
		for _, c := range ch {
			switch cc := c.(type) {
			case string:
				cren = append(cren, NewString(cc))
			case map[string]any:
				if !w.Enter() {
					return Value{}
				}
				cren = append(cren, w.fromXml(cc))
				w.Leave()
			default:
				cren = append(cren, NewString(fmt.Sprintf("%v", cc)))
			}
		}
	}
	return NewXmlElement(tag, attr, cren)
}
