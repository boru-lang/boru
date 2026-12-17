package modules

import (
	"context"
	"errors"
	"math/big"
	"sync/atomic"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/itchyny/gojq"
	"github.com/ohler55/ojg/jp"
)

// The `jp` and `jq` mini-languages: query a document with JSONPath
// (github.com/ohler55/ojg) or a jq filter (github.com/itchyny/gojq). The
// document is the stack subject and may be any boru data shape — a Node (Map /
// List tree), an Object, an Array, a Table, or a Record — converted to generic
// data for the query engine and the matches converted back to boru values.
//
//	{store:{book:[{title:'A'} {title:'B'}]}} mini jp '$.store.book[*].title'  # → ['A' 'B']
//	{a:1 b:2} mini jq '.a + .b'                                              # → [3]
//
// Both return a LIST of results: JSONPath yields the matched nodes, jq yields
// its output stream (a single-output filter therefore returns a one-element
// list). Grab the first with `.0` / `get 0` when a scalar is wanted.

// docToAny converts a boru subject to the generic Go data (map[string]any /
// []any / scalars) the query engines operate on. Nodes (Map/List), Objects and
// Records go through the standard value→any path; Arrays, Tables and other
// Ideals are projected through their IdealConverter.
//
// It converts on the walk w: what a map, a list or an Ideal's projection
// holds is a level below it, and a value the standard path converts
// continues the walk (pure.ValueToAnyOn). A subject nested past
// core.MaxValueDepth, or one that holds itself, stops the walk, and the
// query word refuses it (NUR535).
func docToAny(w *core.ValueWalk, v core.Value) any {
	if !core.IsConcrete(&v) {
		return nil
	}
	switch {
	case v.Parent().ConformsTo(core.TMap):
		m, err := core.AsMap(v)
		if err != nil || m == nil { //covergate:allow module provably-invariant / grammar-defensive guard (§modules)
			return pure.ValueToAnyOn(w, v)
		}
		out := make(map[string]any, m.Len())
		for _, k := range m.Keys() {
			vv, _ := m.Get(k)
			out[k] = docToAnyIn(w, vv)
		}
		return out
	case v.Parent().ConformsTo(core.TList):
		// Plain List, or a Table (a TList value carrying TableData that AsList
		// can't read — project its rows via the Ideal converter).
		if lst, err := core.AsList(v); err == nil {
			return sliceToAny(w, lst.Elems())
		}
		return idealListToAny(w, v)
	case core.IsClassInstance(v):
		return pure.ValueToAnyOn(w, v) // already a recursive field map
	default:
		// Other Ideals (Store, …) project to a map; everything else (scalars)
		// falls through to the standard conversion.
		if mv, err := core.ConvertIdealToMap(v); err == nil {
			if m, e2 := core.AsMap(mv); e2 == nil && m != nil && m.Len() > 0 {
				out := make(map[string]any, m.Len())
				for _, k := range m.Keys() {
					vv, _ := m.Get(k)
					out[k] = docToAnyIn(w, vv)
				}
				return out
			}
		}
		return pure.ValueToAnyOn(w, v)
	}
}

// docToAnyIn is docToAny over a value a level down.
func docToAnyIn(w *core.ValueWalk, v core.Value) any {
	if !w.Enter() {
		return nil
	}
	defer w.Leave()
	return docToAny(w, v)
}

// idealListToAny projects an Ideal (Array, Table, …) to a []any via its
// IdealConverter list projection, on the walk w.
func idealListToAny(w *core.ValueWalk, v core.Value) any {
	lv, err := core.ConvertIdealToList(v)
	if err != nil {
		return pure.ValueToAnyOn(w, v)
	}
	lst, err := core.AsList(lv)
	if err != nil {
		return pure.ValueToAnyOn(w, v)
	}
	return sliceToAny(w, lst.Elems())
}

// sliceToAny converts the elements of a list, each a level below it on the
// walk w.
func sliceToAny(w *core.ValueWalk, elems []core.Value) []any {
	out := make([]any, len(elems))
	for i, e := range elems {
		out[i] = docToAnyIn(w, e)
	}
	return out
}

// queryResultToValue converts a jsonpath / jq output value back to a boru
// Value, reusing the shared any→Value conversion and handling gojq's big.Int.
// A jq filter can build data as deep as it likes: data nested past
// core.MaxValueDepth is refused (`evaluation_limit`), word naming the query.
func queryResultToValue(v any, word string) (core.Value, error) {
	if bi, ok := v.(*big.Int); ok {
		if bi.IsInt64() {
			return core.NewInteger(bi.Int64()), nil
		}
		f, _ := new(big.Float).SetInt(bi).Float64()
		return core.NewFloat(f), nil
	}
	return pure.AnyToValueStrict(v, word)
}

// queryDoc is the subject as the query engines take it: a subject nested
// past core.MaxValueDepth, or one that holds itself, is refused.
func queryDoc(v core.Value, word string) (any, error) {
	var w core.ValueWalk
	doc := docToAny(&w, v)
	if w.Over() {
		return nil, core.ValueTooDeep(word)
	}
	return doc, nil
}

// miniJsonPathHandler implements `jp`: run a JSONPath query (args[0]) over the
// stack subject (args[2]) and return the matched nodes as a List.
func miniJsonPathHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	src, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("mini_error", "jp: src: "+err.Error(), "lang_jp")
	}
	expr, perr := jp.ParseString(src)
	if perr != nil {
		return nil, r.BoruErrorHint("mini_parse_error", "jp: "+perr.Error(), "lang_jp",
			"write a JSONPath like $.store.book[*].title")
	}
	doc, err := queryDoc(args[2], "lang_jp")
	if err != nil {
		return nil, err
	}
	matches := expr.Get(doc)
	out := make([]core.Value, len(matches))
	for i, m := range matches {
		if out[i], err = queryResultToValue(m, "lang_jp"); err != nil { //covergate:allow a jp match is a node of the subject, which docToAny accepted within core.MaxValueDepth, or a scalar a path function computed; the strict conversion's only error is the depth refusal, so converting a match back cannot fail (§modules)
			return nil, err
		}
	}
	return []core.Value{core.NewList(out)}, nil
}

// jqRunCtx is the run's context as a jq filter is given it. gojq looks at
// its context's Done channel before each instruction it runs, a select
// that does not wait. Here Done answers no channel until the run's context
// has ended (Registry.OnRunEnd sets ended), so a look is a select on a nil
// channel, which costs about half what one on the context's own channel
// does: a filter's instructions take about a third longer under a context
// that can end, where they took three fifths longer. Once ended is set,
// Done answers the context's channel, which is closed, and gojq stops with
// the context's error.
type jqRunCtx struct {
	context.Context
	ended atomic.Bool
}

func (c *jqRunCtx) Done() <-chan struct{} {
	if c.ended.Load() {
		return c.Context.Done()
	}
	return nil
}

// jqHandler implements `jq`: run a jq filter (args[0]) over the stack
// subject (args[2]) and return its output stream as a List. The filter is
// compiled with the build's options (jq.go), so the functions that read the
// machine answer with the host's, and one the host withholds raises an
// error the kind answers as capability_not_installed, unless the filter
// catches it. The filter runs under the run's context (jqRunCtx), so a
// host's cancel or deadline ends a filter that does not end of itself, and
// the run is then `cancelled`. Under a context that cannot end, gojq is
// given context.Background(), and looks at nothing.
func (ml *miniLang) jqHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	src, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("mini_error", "jq: src: "+err.Error(), "lang_jq")
	}
	query, perr := gojq.Parse(src)
	if perr != nil {
		return nil, r.BoruErrorHint("mini_parse_error", "jq: "+perr.Error(), "lang_jq",
			"write a jq filter like .store.book[].title")
	}
	var out []core.Value
	doc, err := queryDoc(args[2], "lang_jq")
	if err != nil {
		return nil, err
	}
	ctx := r.RunContext()
	if ctx.Done() != nil {
		jc := &jqRunCtx{Context: ctx}
		over := r.OnRunEnd(func() { jc.ended.Store(true) })
		defer over()
		ctx = jc
	}
	iter := ml.jq.run(ctx, query, doc)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if e, ok := v.(error); ok {
			// gojq answers the context's error once the run's context
			// ends: the run's `cancelled` error, as a word that waits
			// returns it.
			if cerr := r.RunCancelled(); cerr != nil {
				return nil, cerr
			}
			var withheld *jqWithheld
			if errors.As(e, &withheld) {
				return nil, r.BoruErrorHint("capability_not_installed", "jq: "+e.Error(), "lang_jq", withheld.hint())
			}
			return nil, r.BoruErrorHint("mini_eval_error", "jq: "+e.Error(), "lang_jq",
				"check the filter and that it matches the document shape")
		}
		rv, rErr := queryResultToValue(v, "lang_jq")
		if rErr != nil {
			return nil, rErr
		}
		out = append(out, rv)
	}
	return []core.Value{core.NewList(out)}, nil
}
