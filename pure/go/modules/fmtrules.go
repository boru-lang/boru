package modules

import (
	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/pure/go/formatter"
)

// The declarative rule-table surface of boru:fmt — the completion of the
// Phase-3 "formatting rules expressed as boru" direction
// (design/legacy/fmt-module-and-xslt.0.ignore). The formatter's layout decisions live
// in a RULE TABLE (formatter.Rules); the Go emitter is the generic
// processor that interprets it, exactly as an XSLT processor interprets a
// stylesheet. Two words expose the split to boru:
//
//	Fmt.rules                     the canonical rule table, as boru data
//	Fmt.format-with <rules> <src> format src under a (partial) rule table
//
// A partial table overrides only the TOP-LEVEL keys it names; everything
// else keeps the canonical value. `Fmt.format-with {} src` therefore equals
// `Fmt.format src`, and `Fmt.format-with (Fmt.rules) src` proves the boru
// representation is authoritative (pinned by spec rows + Go tests). Two
// keys differ in their inner granularity: `attach` REPLACES the whole
// attachment policy (kinds absent from the map attach nothing — pinned by
// the `x ? y` detachment in TestFormatWithOverrides), while `templates`
// replaces PER KIND (a named kind's body replaces that kind's template;
// unnamed kinds keep their canonical bodies).
//
// Table shape (all keys optional):
//
//	{width: 72                    max line width
//	 indent: 2                    indent step
//	 fn-word: 'fn'                fn-definition trigger word
//	 statement-starts: ['def' …]  words opening a new group in bodies
//	 attach: {comma:'prev' …}     kind → 'prev' | 'next' | 'both' | 'none'
//	 attach-dot-suffix: true      a word ending '.' glues the next token
//	 templates: {list:['[' apply/q ']'] …}     per-kind template bodies
//	 strategies: ['comment-only' 'inline' …]}  statement templates, in order

// fmtRulesNative implements Fmt.rules: the canonical layout rule table as
// a boru Map — the stylesheet the default formatter interprets.
func fmtRulesNative() core.NativeFunc {
	return core.NativeFunc{
		Name: "rules",
		Signatures: []core.Signature{{
			Args:       []*core.Type{},
			Impl:       core.Go(fmtRulesHandler),
			Returns:    []*core.Type{core.TMap},
			BarrierPos: -1,
		}},
	}
}

func fmtRulesHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{rulesToValue(formatter.DefaultRules())}, nil
}

// fmtFormatWithNative implements Fmt.format-with: format boru source under
// a caller-supplied (partial) rule table.
func fmtFormatWithNative() core.NativeFunc {
	return core.NativeFunc{
		Name: "format-with",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TMap, core.TString},
			Impl:       core.Go(fmtFormatWithHandler),
			Returns:    []*core.Type{core.TString},
			BarrierPos: -1,
		}},
	}
}

func fmtFormatWithHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	ru, err := valueToRules(args[0])
	if err != nil {
		return nil, err
	}
	src, serr := args[1].AsConcreteString()
	if serr != nil {
		return nil, serr
	}
	return []core.Value{core.NewString(formatter.FormatRules(src, ru))}, nil
}

// rulesToValue renders a formatter.Rules table as the boru Map shape
// documented above. It is the write side of the authority round-trip:
// valueToRules(rulesToValue(r)) must reproduce r's behaviour exactly for
// any r whose attach lists are duplicate-free (duplicate kinds in a
// Go-built list carry no extra meaning — the sets are what the processor
// reads — and the canonical table has none).
func rulesToValue(ru formatter.Rules) core.Value {
	m := core.NewOrderedMap()
	m.Set("width", core.NewInteger(int64(ru.Width)))
	m.Set("indent", core.NewInteger(int64(ru.Indent)))
	m.Set("fn-word", core.NewString(ru.FnWord))

	starts := make([]core.Value, len(ru.StmtStartWords))
	for i, w := range ru.StmtStartWords {
		starts[i] = core.NewString(w)
	}
	m.Set("statement-starts", core.NewList(starts))

	// attach classes: prev-only → 'prev', next-only → 'next', both → 'both'.
	// The class is derived from SET membership (the processor reads the
	// lists as sets), so a kind duplicated in a Go-built list renders the
	// same as if listed once.
	prev := map[formatter.NodeKind]bool{}
	for _, k := range ru.AttachPrev {
		prev[k] = true
	}
	next := map[formatter.NodeKind]bool{}
	for _, k := range ru.AttachNext {
		next[k] = true
	}
	attach := core.NewOrderedMap()
	for _, k := range ru.AttachPrev {
		cls := "prev"
		if next[k] {
			cls = "both"
		}
		attach.Set(formatter.NodeKindName(k), core.NewString(cls))
	}
	for _, k := range ru.AttachNext {
		if !prev[k] {
			attach.Set(formatter.NodeKindName(k), core.NewString("next"))
		}
	}
	m.Set("attach", core.NewMap(attach))
	m.Set("attach-dot-suffix", core.NewBoolean(ru.AttachDotSuffix))

	m.Set("templates", templatesToValue(ru))

	strategies := make([]core.Value, len(ru.Strategies))
	for i, s := range ru.Strategies {
		strategies[i] = core.NewString(s)
	}
	m.Set("strategies", core.NewList(strategies))
	return core.NewMap(m)
}

// templatesToValue renders the per-kind template bodies — the compiled
// glyph/op state back in the stylesheet's `templates` shape (literals as
// Strings, recursion ops as Atoms), so the round-trip through
// valueToRules reproduces the table exactly.
func templatesToValue(ru formatter.Rules) core.Value {
	t := core.NewOrderedMap()
	body := func(parts ...core.Value) core.Value {
		if parts == nil {
			// An empty template body (newline) must still be a CONCRETE
			// list — NewList(nil) reads back as non-concrete.
			parts = []core.Value{}
		}
		return core.NewList(parts)
	}
	op := func(name string) core.Value { return core.NewAtom(name) }
	lit := func(s string) core.Value { return core.NewString(s) }
	container := func(open, opName, close string) core.Value {
		var parts []core.Value
		if open != "" {
			parts = append(parts, lit(open))
		}
		parts = append(parts, op(opName))
		if close != "" {
			parts = append(parts, lit(close))
		}
		return core.NewList(parts)
	}

	t.Set("root", body(op("statements")))
	for _, name := range []string{"word", "string", "number", "comment"} {
		t.Set(name, body(op("text")))
	}
	for _, kind := range []formatter.NodeKind{
		formatter.NdComma, formatter.NdColon, formatter.NdSemicolon,
		formatter.NdDot, formatter.NdQuestion, formatter.NdBang,
		formatter.NdPipe, formatter.NdNewline,
	} {
		g := ru.Glyphs[kind]
		if g == "" {
			t.Set(formatter.NodeKindName(kind), body())
		} else {
			t.Set(formatter.NodeKindName(kind), body(lit(g)))
		}
	}
	t.Set("list", container(ru.ListOpen, "apply", ru.ListClose))
	t.Set("map", container(ru.MapOpen, "entries", ru.MapClose))
	t.Set("paren", container(ru.ParenOpen, "apply", ru.ParenClose))
	return core.NewMap(t)
}

// valueToRules reads a (partial) boru rule table into a formatter.Rules,
// starting from the canonical (stylesheet-defined) table so omitted keys
// keep their standard values. The reading and validation live beside the
// stylesheet loader in the formatter package (formatter.MergeRulesValue) —
// one reader for both the embedded fmt-rules.boru and this runtime path.
func valueToRules(v core.Value) (formatter.Rules, error) {
	return formatter.MergeRulesValue(formatter.DefaultRules(), v)
}
