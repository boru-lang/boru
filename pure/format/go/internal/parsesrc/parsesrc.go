// Package parsesrc is the parse framework's source resolution, which the
// format family's two parse modules share: boru:parselang's parsers
// (package modules) and the parsers boru:parse builds from a grammar
// (package grammar). Each parser reads its source through it, so a
// parser resolves `parse <kind> {src:…}` alike whichever module made it,
// and neither package imports the other: a host that offers one links
// nothing of the other.
package parsesrc

import core "github.com/boru-lang/boru/core/go"

// Shell wraps handler in the framework's source resolution: the dispatch
// source slot is Any (a String, or a {src:…} Source map), resolved to a
// String (Resolve) before handler runs, so a handler reads args[0] as the
// source text.
func Shell(handler func(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error)) core.Handler {
	return func(args []core.Value, named map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
		src, err := Resolve(args[0], r)
		if err != nil {
			return nil, err
		}
		resolved := make([]core.Value, len(args))
		copy(resolved, args)
		resolved[0] = core.NewString(src)
		return handler(resolved, named, stack, r)
	}
}

// Resolve normalises a `parse` source argument to its String contents: a
// String passes through; a `{src:String}` map yields its src; a
// `{file:…}` map raises `parse_file_unsupported` (deferred in v1); anything
// else is refused with `parse_bad_source`.
func Resolve(v core.Value, r *core.Registry) (string, error) {
	if v.Parent().ConformsTo(core.TString) && core.IsConcrete(&v) {
		return v.AsConcreteString()
	}
	if v.Parent().Equal(core.TMap) && core.IsConcrete(&v) {
		m, _ := core.AsMap(v)
		if m == nil {
			return "", r.BoruError("parse_bad_source", "parse: source map is empty", "parse")
		}
		if _, ok := m.Get("file"); ok {
			return "", r.BoruErrorHint("parse_file_unsupported",
				"parse: {file:…} source is not yet supported", "parse",
				"use an inline string or {src:'…'} for now")
		}
		if s, ok := core.MapFieldString(m, "src"); ok {
			return s, nil
		}
		return "", r.BoruErrorHint("parse_bad_source",
			"parse: source map must have a 'src' String field", "parse",
			"write {src:'…'} or pass the source string directly")
	}
	return "", r.BoruErrorHint("parse_bad_source",
		"parse: source must be a String or a {src:…} map", "parse",
		"e.g. parse calc 'x + y'  or  parse calc {src:'x + y'}")
}
