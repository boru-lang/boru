package pure

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// Map overloads for the higher-order words each / for-each / fold (and the
// Function form of filter, in lang's filter.go), plus the keys / vals
// projections.
//
// A Map is iterated entry by entry in insertion order. Two body forms, mirrored
// across every word:
//
//   - quotation `[body]` — the entry's VALUE is pushed on the stack; the result
//     keeps the map shape (same keys). e.g. `{a:1 b:2} each [mul 10]`.
//   - lambda `(kv => …)` — the body is handed a KeyVal {k v i n} so it can use
//     the key/index/total; the result still keeps the map shape.
//     e.g. `{a:1 b:2} each (kv => [kv.v mul 10])`.
//
// each → Map (values transformed, keys kept); for-each → nothing;
// fold → the accumulator; filter → Map (entries kept by a Boolean predicate).
// To leave the map shape and get a List, use keys / vals (or StructUtil.items).

// mapBody is a prepared iteration body — either a quotation (token list) or a
// lambda (Function value) — ready to run once per map entry.
type mapBody struct {
	lambda bool
	fn     core.Value      // when lambda: the Function value
	fnDef  *core.FnDefInfo // when lambda: its definition (captures + defining registry)
	tokens []core.Value    // when quotation: the body tokens
	word   string          // the construct (each, for-each, fold, scan), where a lambda's refused match is raised
}

// newMapBody classifies the body arg: a (lambda) Function is handed a
// KeyVal; anything else must be a concrete quotation list (handed the
// value).
func newMapBody(reg *core.Registry, body core.Value, word string) (mapBody, error) {
	if body.Parent().ConformsTo(core.TFunction) {
		mb := mapBody{lambda: true, fn: body, word: word}
		if fd, ok := body.Data().(*core.FnDefInfo); ok {
			mb.fnDef = fd // read, never written: the payload itself
		}
		return mb, nil
	}
	if !core.IsConcrete(&body) {
		return mapBody{}, reg.BoruError(word+"_error", word+": body must be a quotation list or a lambda", word)
	}
	bl, _ := core.AsList(body)
	return mapBody{tokens: bl.Slice()}, nil
}

// quotation reports a token body: the construct's loop then runs on the
// tape (mapQuotDriver, core loop.go) with the entry's value as the
// region's inert input. A lambda keeps the Go loop below, where the
// callback seam hands it the KeyVal and applies the fn value's own return
// discipline.
func (mb mapBody) quotation() bool { return !mb.lambda }

// quotationBody is the quotation as the body value the loop region steps:
// a list whose BodyTokens are exactly mb.tokens — an EMPTY quotation
// included, which stays the identity on its inputs (RunQuotationBody's
// rule). newMapBody takes the tokens from Slice, which allocates even for
// an empty list, so they are never nil and the list never reads,
// nil-backed, as a one-token body.
func (mb mapBody) quotationBody() core.Value {
	return core.NewList(mb.tokens)
}

// value runs the body for one entry with no accumulator. ok=false when the body
// left the stack empty.
func (mb mapBody) value(reg *core.Registry, k string, v core.Value, i, n int64) (core.Value, bool, error) {
	if mb.lambda {
		return mb.callLambda(reg, []core.Value{core.NewKeyVal(k, v, i, n)})
	}
	return RunQuotationBody(reg, mb.tokens, []core.Value{v})
}

// noLambdaMatch is the map arm's lambda no-match: a BoruError, not a bare
// fmt.Errorf (NUR164).
func noLambdaMatch(reg *core.Registry, args []core.Value) error {
	return reg.BoruError("signature_error",
		fmt.Sprintf("no matching lambda signature for %d argument(s)", len(args)), "")
}

// fold runs the body for one entry with an accumulator. The quotation form
// pushes the accumulator first and the value on top (same stack order as list
// fold: a 2-arg word sees value=top, acc=deeper); the lambda receives
// (accumulator, KeyVal).
func (mb mapBody) fold(reg *core.Registry, acc core.Value, k string, v core.Value, i, n int64) (core.Value, bool, error) {
	if mb.lambda {
		return mb.callLambda(reg, []core.Value{acc, core.NewKeyVal(k, v, i, n)})
	}
	return RunQuotationBody(reg, mb.tokens, []core.Value{acc, v})
}

func (mb mapBody) callLambda(reg *core.Registry, args []core.Value) (core.Value, bool, error) {
	sig, err := core.MatchFnSigStrict(mb.fn, args, mb.word)
	if err != nil {
		return core.Value{}, false, err
	}
	if sig == nil {
		return core.Value{}, false, noLambdaMatch(reg, args)
	}
	// InvokeCallbackFn, not reg.CallBoru: a lambda passed in from another module
	// runs on its DEFINING registry (design/FUNCTION-VALUE-SCOPE.0.md), and a
	// stamped body runs on the VM.
	res, err := core.InvokeCallbackFn(reg, mb.fnDef, sig, args)
	if err != nil {
		return core.Value{}, false, err
	}
	if len(res) == 0 {
		return core.Value{}, false, nil
	}
	return res[len(res)-1], true, nil
}

// RunQuotationBody places `pushed` (deepest first) as resolved inputs, then
// runs the body tokens on a pooled sub-engine, and returns the residual top
// of stack. lang's walk runs a hook's quotation body with it too.
func RunQuotationBody(reg *core.Registry, tokens []core.Value, pushed []core.Value) (core.Value, bool, error) {
	// An EMPTY quotation is the IDENTITY on its inputs — the engine would place
	// them and hand them straight back — so its residual IS `pushed` and there
	// is nothing to run. `walk`'s optional ascend slot reaches this whenever a
	// trailing value gets forward-collected into it (`walk {…} data (hook) acc`
	// binds `acc`, an empty flex list, as the ascend hook), and running that on
	// an engine once per visited node is an interpreter entry inside a compiled
	// program that buys nothing.
	res := pushed
	if len(tokens) > 0 {
		var err error
		if res, err = core.RunResolved(reg, pushed, tokens); err != nil {
			return core.Value{}, false, err
		}
	}
	if len(res) == 0 {
		return core.Value{}, false, nil
	}
	return res[len(res)-1], true, nil
}

// WordErr is err as word's error, wrapped with the word's name — except the
// refusal of a value past the bound, which goes up as it is: the engine
// reads a native's error as a boru error only when it is one unwrapped, and
// the refusal is evaluation_limit, not the word's own failure. The map forms
// here name the entry a body failed on with it, as lang's filter, walk and
// query words do.
func WordErr(word string, err error) error {
	if core.IsValueTooDeep(err) {
		return err
	}
	return core.Attribute(err, word)
}

// requireConcreteMap unwraps a concrete Map arg or returns a clear error.
//
// A CONCRETE value that is neither a Map nor the List the sibling handler
// takes (an Integer, a String) can only arrive on the compiled
// committed-overload path (CallableSpec.CrossCollectionTokenShape): the
// recorder committed this arm for a collection the check pass knew only as
// `Any` — a fn's declared `Any` result — and the runtime value matches no
// overload at all. The interpreter's dispatch raises signature_error for
// it, so this guard does too, with the dispatcher's own detail (NUR165;
// it used to raise each_error/fold_error/scan_error, an error-code
// divergence). A NON-concrete value (a Map type literal, a carrier) keeps
// the word's own error: the interpreter reaches that branch as well.
func requireConcreteMap(reg *core.Registry, v core.Value, word string) (core.ReadMap, error) {
	if core.IsConcrete(&v) && !v.Parent().ConformsTo(core.TMap) && !v.Parent().ConformsTo(core.TList) {
		return nil, reg.BoruError("signature_error", core.NoMatchDetail(word), word)
	}
	if !core.IsConcrete(&v) || !v.Parent().ConformsTo(core.TMap) {
		return nil, reg.BoruError(word+"_error", word+": expected a concrete map", word)
	}
	m, _ := core.AsMap(v)
	if m == nil {
		return nil, reg.BoruError(word+"_error", word+": expected a concrete map", word)
	}
	return m, nil
}

// eachMapHandler maps a body over a map's values, keeping the keys — `mapValues`.
// Backs the `[TList, TMap]` (quotation) and `[TFunction, TMap]` (lambda) sigs.
func eachMapHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	data, err := requireConcreteMap(reg, args[1], "each")
	if err != nil {
		return nil, err
	}
	mb, err := newMapBody(reg, args[0], "each")
	if err != nil {
		return nil, err
	}
	keys := data.Keys()
	if mb.quotation() {
		return core.StartLoop(reg, "each", &mapQuotDriver{reg: reg, kind: mapQuotEach, word: "each", body: mb.quotationBody(), data: data, keys: keys, out: core.NewOrderedMap()})
	}
	n := int64(len(keys))
	out := core.NewOrderedMap()
	for idx, k := range keys {
		v, _ := data.Get(k)
		res, ok, err := mb.value(reg, k, v, int64(idx), n)
		if err != nil {
			return nil, WordErr(fmt.Sprintf("each: key %q", k), err)
		}
		if !ok {
			return nil, reg.BoruError("each_error", fmt.Sprintf("each: key %q: body produced no result", k), "each")
		}
		out.Set(k, res)
	}
	return []core.Value{core.NewMap(out)}, nil
}

// forEachMapHandler runs the body once per entry for side effects, producing
// nothing. Backs the `[TList, TMap]` and `[TFunction, TMap]` sigs.
func forEachMapHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	data, err := requireConcreteMap(reg, args[1], "for-each")
	if err != nil {
		return nil, err
	}
	mb, err := newMapBody(reg, args[0], "for-each")
	if err != nil {
		return nil, err
	}
	keys := data.Keys()
	if mb.quotation() {
		return core.StartLoop(reg, "for-each", &mapQuotDriver{reg: reg, kind: mapQuotForEach, word: "for-each", body: mb.quotationBody(), data: data, keys: keys})
	}
	n := int64(len(keys))
	for idx, k := range keys {
		v, _ := data.Get(k)
		if _, _, err := mb.value(reg, k, v, int64(idx), n); err != nil {
			return nil, WordErr(fmt.Sprintf("for-each: key %q", k), err)
		}
	}
	return nil, nil
}

// foldMapInitHandler reduces a map's entries with an explicit seed —
// `init fold [body] {map}`. Backs `[TList, TMap, TAny]` / `[TFunction, TMap, TAny]`.
func foldMapInitHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	data, err := requireConcreteMap(reg, args[1], "fold")
	if err != nil {
		return nil, err
	}
	return doFoldMap(reg, args[0], args[2], data, 0)
}

// foldMapNoInitHandler reduces a map's entries, seeding from the first value —
// `fold [body] {map}`. Backs `[TList, TMap]` / `[TFunction, TMap]`.
func foldMapNoInitHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	data, err := requireConcreteMap(reg, args[1], "fold")
	if err != nil {
		return nil, err
	}
	keys := data.Keys()
	if len(keys) == 0 {
		return nil, reg.BoruError("fold_error", "fold: empty map with no initial value", "fold")
	}
	first, _ := data.Get(keys[0])
	return doFoldMap(reg, args[0], first, data, 1)
}

// doFoldMap threads the accumulator from `start` onward over the map's entries,
// passing each entry's original index/total to a lambda's KeyVal.
func doFoldMap(reg *core.Registry, body, acc core.Value, data core.ReadMap, start int) ([]core.Value, error) {
	mb, err := newMapBody(reg, body, "fold")
	if err != nil {
		return nil, err
	}
	keys := data.Keys()
	if mb.quotation() {
		return core.StartLoop(reg, "fold", &mapQuotDriver{reg: reg, kind: mapQuotFold, word: "fold", body: mb.quotationBody(), data: data, keys: keys, start: start, acc: acc})
	}
	n := int64(len(keys))
	for idx := start; idx < len(keys); idx++ {
		k := keys[idx]
		v, _ := data.Get(k)
		res, ok, err := mb.fold(reg, acc, k, v, int64(idx), n)
		if err != nil {
			return nil, WordErr(fmt.Sprintf("fold: key %q", k), err)
		}
		if !ok {
			return nil, reg.BoruError("fold_error", fmt.Sprintf("fold: key %q: body produced no result", k), "fold")
		}
		acc = res
	}
	return []core.Value{acc}, nil
}

// scanMapHandler is the running (prefix) fold over a map's values: the first
// value seeds the accumulator and is the first output, then each later entry's
// body result becomes that key's output. Keeps the map shape (keys preserved).
// Backs the `[TList, TMap]` (quotation) and `[TFunction, TMap]` (lambda) sigs.
func scanMapHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	data, err := requireConcreteMap(reg, args[1], "scan")
	if err != nil {
		return nil, err
	}
	mb, err := newMapBody(reg, args[0], "scan")
	if err != nil {
		return nil, err
	}
	keys := data.Keys()
	out := core.NewOrderedMap()
	if len(keys) == 0 {
		return []core.Value{core.NewMap(out)}, nil
	}
	n := int64(len(keys))
	acc, _ := data.Get(keys[0])
	out.Set(keys[0], acc) // first value seeds and is the first output
	if mb.quotation() {
		return core.StartLoop(reg, "scan", &mapQuotDriver{reg: reg, kind: mapQuotScan, word: "scan", body: mb.quotationBody(), data: data, keys: keys, start: 1, acc: acc, out: out})
	}
	for idx := 1; idx < len(keys); idx++ {
		k := keys[idx]
		v, _ := data.Get(k)
		res, ok, err := mb.fold(reg, acc, k, v, int64(idx), n)
		if err != nil {
			return nil, WordErr(fmt.Sprintf("scan: key %q", k), err)
		}
		if !ok {
			return nil, reg.BoruError("scan_error", fmt.Sprintf("scan: key %q: body produced no result", k), "scan")
		}
		acc = res
		out.Set(k, acc)
	}
	return []core.Value{core.NewMap(out)}, nil
}

// keysHandler returns a map's keys as a list, in insertion order.
func keysHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	data, err := requireConcreteMap(reg, args[0], "keys")
	if err != nil {
		return nil, err
	}
	ks := data.Keys()
	out := make([]core.Value, len(ks))
	for i, k := range ks {
		out[i] = core.NewString(k)
	}
	return []core.Value{core.NewList(out)}, nil
}

// valsHandler returns a map's values as a list, in insertion order.
func valsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	data, err := requireConcreteMap(reg, args[0], "vals")
	if err != nil {
		return nil, err
	}
	ks := data.Keys()
	out := make([]core.Value, len(ks))
	for i, k := range ks {
		v, _ := data.Get(k)
		out[i] = v
	}
	// #5 (Codex round 5): a {:T} map's values are all element-typed, so the
	// values-list projection is [:T] — retain the tag (elem is container-kind
	// agnostic). keys stays untagged (keys are always String).
	return []core.Value{RetainElem(core.NewList(out), args[0])}, nil
}

// valsReturns is the check-mode mirror: a `{:T}` map projects to a `[:T]` list,
// so a read from `(vals m)` narrows and a write into it stays enforced.
func valsReturns(args []core.Value, _ *core.Registry) []core.Value {
	res := core.NewCarrier(core.TList)
	if len(args) == 1 {
		res = TypedListResidual(args[0])
	}
	return []core.Value{res}
}

// mapNatives are the standalone map-projection words. The each / for-each /
// fold Map overloads live on those words' own signatures (array.go); the
// filter Function-over-map path lives in lang's filter.go.
var mapNatives = []core.NativeFunc{
	{
		Name: "keys",
		Signatures: []core.Signature{
			{Args: []*core.Type{core.TMap}, Impl: core.Go(keysHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
		},
	},
	{
		Name: "vals",
		Signatures: []core.Signature{
			{Args: []*core.Type{core.TMap}, Impl: core.Go(valsHandler), Returns: []*core.Type{core.TList}, ReturnsFn: valsReturns, BarrierPos: -1},
		},
	},
}
