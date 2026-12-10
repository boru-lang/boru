package pure

import (
	"fmt"
	"sort"
	"strings"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// arrayNatives (core) and ArrayModuleNatives (the boru:array module)
// are both derived from allArrayNatives below. The split follows one
// rule: words that take a quoted code body, the basic constructors,
// and everyday slicing stay in core; the specialised APL-style data
// vocabulary (shape/structure, selection/ordering, membership/
// grouping, neighborhoods) lives in the module and is reached via
// dot-access (ArrayUtil.shape, ArrayUtil.where, …).
//
//	core   — iota, range, each, fold, scan, outer, inner,
//	         take, shed, reverse
//	module — shape, rank, reshape, transpose, where, unique, indices,
//	         grade, at, sortby, member, group, replicate, expand,
//	         compress, eachrank, foldaxis, window, pairs
//
// Per ADR-001 (no module export shadows a core word — see ADR.md in
// the repo root), deep flatten is NOT an array-module word: it is
// `flatten -1` (a depth on the core flatten word, the list set's: list.go). The
// list-membership lookup IS an array-module word, `indices` (for each
// needle, its index in the haystack, -1 when absent) — a distinct name,
// not a shadow of the string word indexof (string-only, lang's
// native_string.go). transpose has no core counterpart, so it keeps its
// plain name.
//
// The helpers (computeShape, flattenList, buildNested,
// transposeListOfLists, doFold, analyseHigherOrderBody) live alongside
// their handlers below.
var allArrayNatives = []core.NativeFunc{
	// ---- core ----
	{
		Name: "iota",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TInteger},
			Impl:      core.Go(iotaHandler),
			ReturnsFn: returnsIotaLen, BarrierPos: -1,
		}},
	},
	{
		// range is iota's start/stop/step cousin: an arithmetic
		// sequence generator. The 3-arg sig is listed first so
		// `range start stop step` forward-collects all three; the
		// 2-arg sig (step defaults to 1) handles `range start stop`.
		Name: "range",

		Signatures: []core.Signature{
			{
				Args:      []*core.Type{core.TInteger, core.TInteger, core.TInteger},
				Impl:      core.Go(rangeThreeHandler),
				ReturnsFn: returnsCarrierTypedListInteger, BarrierPos: -1,
			},
			{
				Args:      []*core.Type{core.TInteger, core.TInteger},
				Impl:      core.Go(rangeTwoHandler),
				ReturnsFn: returnsCarrierTypedListInteger, BarrierPos: -1,
			},
		},
	},
	{
		Name: "shape",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList},
			Impl:      core.Go(shapeHandler),
			ReturnsFn: returnsCarrierTypedListInteger, BarrierPos: -1,
		}},
	},
	{
		Name: "rank",

		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TList},
			Impl:    core.Go(rankHandler),
			Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
		}},
	},
	{
		Name: "reshape",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList, core.TList},
			Impl:      core.Go(reshapeHandler),
			ReturnsFn: check.ReturnsPreserveListAt(1), BarrierPos: -1,
		}},
	},
	{
		// transpose has no core-word counterpart, so it keeps its plain
		// name (no "arr-" prefix needed). Deep flatten and list indexof,
		// by contrast, are now overloads of the core flatten/indexof
		// words rather than separate array words — see flatten in list.go
		// and lang's native_string.go.
		Name: "transpose",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList},
			Impl:      core.Go(arrTransposeHandler),
			ReturnsFn: check.ReturnsPreserveListAt(0), BarrierPos: -1,
		}},
	},
	{
		Name: "reverse",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList},
			Impl:      core.Go(reverseHandler),
			ReturnsFn: check.ReturnsPreserveListAt(0), BarrierPos: -1,
		}},
	},
	{
		Name: "take",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TInteger, core.TList},
			Impl:      core.Go(takeHandler),
			ReturnsFn: check.ReturnsPreserveListAt(1), BarrierPos: -1,
		}},
	},
	{
		Name: "shed",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TInteger, core.TList},
			Impl:      core.Go(shedHandler),
			ReturnsFn: check.ReturnsPreserveListAt(1), BarrierPos: -1,
		}},
	},
	{
		Name: "where",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList},
			Impl:      core.Go(whereHandler),
			ReturnsFn: returnsCarrierTypedListInteger, BarrierPos: -1,
		}},
	},
	{
		Name: "unique",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList},
			Impl:      core.Go(uniqueHandler),
			ReturnsFn: check.ReturnsPreserveListAt(0), BarrierPos: -1,
		}},
	},
	{
		Name: "indices",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList, core.TList},
			Impl:      core.Go(indicesHandler),
			ReturnsFn: returnsCarrierTypedListInteger, BarrierPos: -1,
		}},
	},
	{
		Name: "grade",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList},
			Impl:      core.Go(gradeHandler),
			ReturnsFn: returnsCarrierTypedListInteger, BarrierPos: -1,
		}},
	},
	{
		Name: "at",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList, core.TList},
			Impl:      core.Go(atHandler),
			ReturnsFn: returnsAtChecked, BarrierPos: -1,
		}},
	},
	{
		// insert-at: copy-returning single-element insertion. Sig order is
		// [index, element, list] — subject last, like set — so the forward
		// form reads `insert-at 1 99 [1 2 3]` and the pipeline form
		// `[1 2 3] insert-at 1 99`. The HAMT feasibility study (voxgig DX
		// report, Theme H) asked for this as a cleaner primitive than the
		// take/concat/shed composition.
		Name: "insert-at",

		Signatures: []core.Signature{{
			Args: []*core.Type{core.TInteger, core.TAny, core.TList},
			Impl: core.Go(insertAtHandler),
			// Pure copy-returning edit: a top-level call over concrete
			// literals with a provably out-of-range index flags at check
			// time with the runtime's own index_out_of_range text.
			ReturnsFn: check.DryPassReturns(insertAtHandler, core.TList),
			Returns:   []*core.Type{core.TList}, BarrierPos: -1,
		}},
	},
	{
		// remove-at: copy-returning single-element removal. Sig order is
		// [index, list]: forward `remove-at 1 [1 2 3]`, pipeline
		// `[1 2 3] remove-at 1`.
		Name: "remove-at",

		Signatures: []core.Signature{{
			Args: []*core.Type{core.TInteger, core.TList},
			Impl: core.Go(removeAtHandler),
			// Pure copy-returning edit (see insert-at): the dry pass flags
			// a provably out-of-range concrete index; the base ReturnsFn
			// keeps its element-preserving residual model.
			ReturnsFn: check.DryPassWrap(removeAtHandler, check.ReturnsPreserveListAt(1)), BarrierPos: -1,
		}},
	},
	{
		Name: "sortby",

		Signatures: []core.Signature{
			{
				Args:      []*core.Type{core.TList, core.TList},
				Impl:      core.Go(sortbyHandler),
				ReturnsFn: check.ReturnsPreserveListAt(1), BarrierPos: -1,
			},
			// Lens form: `sortby $.age people` derives the sort key from each
			// element via the reach, then sorts the data by those keys.
			{
				Args:      []*core.Type{core.TReach, core.TList},
				Impl:      core.Go(sortbyReachHandler),
				ReturnsFn: check.ReturnsPreserveListAt(1), BarrierPos: -1,
			},
		},
	},
	{
		Name: "member",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList, core.TList},
			Impl:      core.Go(memberHandler),
			ReturnsFn: returnsCarrierTypedListBoolean, BarrierPos: -1,
		}},
	},
	{
		Name: "group",

		Signatures: []core.Signature{
			{
				Args:    []*core.Type{core.TList, core.TList},
				Impl:    core.Go(groupTwoHandler),
				Returns: []*core.Type{core.TMap}, BarrierPos: -1,
			},
			{
				Args:    []*core.Type{core.TList},
				Impl:    core.Go(groupOneHandler),
				Returns: []*core.Type{core.TMap}, BarrierPos: -1,
			},
		},
	},
	{
		Name: "replicate",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList, core.TList},
			Impl:      core.Go(replicateHandler),
			ReturnsFn: check.ReturnsPreserveListAt(1), BarrierPos: -1,
		}},
	},
	{
		Name: "expand",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList, core.TList},
			Impl:      core.Go(expandHandler),
			ReturnsFn: check.ReturnsPreserveListAt(1), BarrierPos: -1,
		}},
	},
	{
		Name: "window",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TInteger, core.TList},
			Impl:      core.Go(windowHandler),
			ReturnsFn: windowReturnsFn, BarrierPos: -1,
		}},
	},
	{
		Name: "pairs",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList},
			Impl:      core.Go(pairsHandler),
			ReturnsFn: pairsReturnsFn, BarrierPos: -1,
		}},
	},

	// ---- higher-order ----
	{
		Name: "each",

		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TList, core.TList},
				NoEvalArgs: map[int]bool{0: true},
				Impl:       core.Go(eachHandler),
				ReturnsFn:  eachReturnsFn, BarrierPos: -1,
			},
			// Lens form: `each $.name people` plucks the reach from every
			// element (the receiverless Reach acts as an arity-1 accessor fn).
			{
				Args:    []*core.Type{core.TReach, core.TList},
				Impl:    core.Go(eachReachHandler),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			},
			// LIST Function form (NUR086's fix, 2026-08-24): the same
			// handler, the same element — a Function value reaches the
			// callback exactly where a quotation body would, so
			// `each dbl/v [1 2 3]` is `each [dbl] [1 2 3]` without the
			// wrapper. The callback receives the ELEMENT: a per-container
			// form hands the container's natural unit (element for a list,
			// KeyVal for a map). `filter`'s single cross-container form is
			// the documented exception — it hands a position descriptor.
			{Args: []*core.Type{core.TFunction, core.TList}, Impl: core.Go(eachHandler), ReturnsFn: eachReturnsFn, BarrierPos: -1},
			// Map forms — iterate entries in key order, keeping the map shape
			// (mapValues). Quotation pushes the value; a lambda receives a
			// KeyVal {k v i n}. See map_iter.go.
			{Args: []*core.Type{core.TList, core.TMap}, NoEvalArgs: map[int]bool{0: true}, Impl: core.Go(eachMapHandler), Returns: []*core.Type{core.TMap}, BarrierPos: -1},
			{Args: []*core.Type{core.TFunction, core.TMap}, Impl: core.Go(eachMapHandler), Returns: []*core.Type{core.TMap}, BarrierPos: -1},
		},
	},
	{
		// `data for-each [body]` — like `each` but discards every body
		// result and produces nothing. The body may push a value or leave
		// the stack empty (a None-producing / purely-mutating body is
		// fine), so index-less mutating loops no longer need to push a
		// throwaway sentinel just to satisfy each's "body produced a
		// result" rule. See §7.4 in the DX report.
		Name: "for-each",

		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TList, core.TList},
				NoEvalArgs: map[int]bool{0: true},
				Impl:       core.Go(forEachHandler),
				ReturnsFn:  forEachReturnsFn, BarrierPos: -1,
			},
			// LIST Function form (NUR086's fix, 2026-08-24): the same
			// handler, the same element — a Function value reaches the
			// callback exactly where a quotation body would, so
			// `each dbl/v [1 2 3]` is `each [dbl] [1 2 3]` without the
			// wrapper. The callback receives the ELEMENT: a per-container
			// form hands the container's natural unit (element for a list,
			// KeyVal for a map). `filter`'s single cross-container form is
			// the documented exception — it hands a position descriptor.
			{Args: []*core.Type{core.TFunction, core.TList}, Impl: core.Go(forEachHandler), ReturnsFn: forEachReturnsFn, BarrierPos: -1},
			// Map forms — iterate entries for side effects, produce nothing.
			{Args: []*core.Type{core.TList, core.TMap}, NoEvalArgs: map[int]bool{0: true}, Impl: core.Go(forEachMapHandler), Returns: []*core.Type{}, BarrierPos: -1},
			{Args: []*core.Type{core.TFunction, core.TMap}, Impl: core.Go(forEachMapHandler), Returns: []*core.Type{}, BarrierPos: -1},
		},
	},
	{
		Name: "fold",

		Signatures: []core.Signature{
			{
				// With initial value: init fold body data → result.
				// Sig is body-first (matching each/scan) so the infix form
				// `init fold body data` collects body+data forward and
				// init from the stack.
				Args:       []*core.Type{core.TList, core.TList, core.TAny},
				NoEvalArgs: map[int]bool{0: true},
				Impl:       core.Go(foldWithInitHandler),
				ReturnsFn:  foldWithInitReturnsFn, BarrierPos: -1,
			},
			{
				// Without initial: body data → result (uses first element as init)
				Args:       []*core.Type{core.TList, core.TList},
				NoEvalArgs: map[int]bool{0: true},
				Impl:       core.Go(foldNoInitHandler),
				ReturnsFn:  foldNoInitReturnsFn, BarrierPos: -1,
			},
			// LIST Function form (NUR086's fix, 2026-08-24): the same
			// handler, the same element — a Function value reaches the
			// callback exactly where a quotation body would, so
			// `each dbl/v [1 2 3]` is `each [dbl] [1 2 3]` without the
			// wrapper. The callback receives the ELEMENT: a per-container
			// form hands the container's natural unit (element for a list,
			// KeyVal for a map). `filter`'s single cross-container form is
			// the documented exception — it hands a position descriptor.
			{Args: []*core.Type{core.TFunction, core.TList, core.TAny}, Impl: core.Go(foldWithInitHandler), ReturnsFn: foldWithInitReturnsFn, BarrierPos: -1},
			{Args: []*core.Type{core.TFunction, core.TList}, Impl: core.Go(foldNoInitHandler), ReturnsFn: foldNoInitReturnsFn, BarrierPos: -1},
			// Map forms — reduce entries (quotation: acc beneath, value on top;
			// lambda: (acc, KeyVal)). Seeded explicitly, or by the first value.
			// The accumulator-type inference is collection-agnostic
			// (DataListElemTypeFromValue reads a map's common value type), so the
			// list ReturnsFns narrow the map forms too — `fold [add] {map} 0`
			// checks as Integer, not Any.
			{Args: []*core.Type{core.TList, core.TMap, core.TAny}, NoEvalArgs: map[int]bool{0: true}, Impl: core.Go(foldMapInitHandler), ReturnsFn: foldWithInitReturnsFn, BarrierPos: -1},
			{Args: []*core.Type{core.TList, core.TMap}, NoEvalArgs: map[int]bool{0: true}, Impl: core.Go(foldMapNoInitHandler), ReturnsFn: foldNoInitReturnsFn, BarrierPos: -1},
			{Args: []*core.Type{core.TFunction, core.TMap, core.TAny}, Impl: core.Go(foldMapInitHandler), ReturnsFn: foldWithInitReturnsFn, BarrierPos: -1},
			{Args: []*core.Type{core.TFunction, core.TMap}, Impl: core.Go(foldMapNoInitHandler), ReturnsFn: foldNoInitReturnsFn, BarrierPos: -1},
		},
	},
	{
		Name: "scan",

		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TList, core.TList},
				NoEvalArgs: map[int]bool{0: true},
				Impl:       core.Go(scanHandler),
				ReturnsFn:  scanReturnsFn, BarrierPos: -1,
			},
			// LIST Function form (NUR086's fix, 2026-08-24): the same
			// handler, the same element — a Function value reaches the
			// callback exactly where a quotation body would, so
			// `each dbl/v [1 2 3]` is `each [dbl] [1 2 3]` without the
			// wrapper. The callback receives the ELEMENT: a per-container
			// form hands the container's natural unit (element for a list,
			// KeyVal for a map). `filter`'s single cross-container form is
			// the documented exception — it hands a position descriptor.
			{Args: []*core.Type{core.TFunction, core.TList}, Impl: core.Go(scanHandler), ReturnsFn: scanReturnsFn, BarrierPos: -1},
			// Map forms — running fold over a map's values (the first value
			// seeds), keeping the map shape. Quotation: acc beneath, value on
			// top; lambda: (acc, KeyVal).
			{Args: []*core.Type{core.TList, core.TMap}, NoEvalArgs: map[int]bool{0: true}, Impl: core.Go(scanMapHandler), Returns: []*core.Type{core.TMap}, BarrierPos: -1},
			{Args: []*core.Type{core.TFunction, core.TMap}, Impl: core.Go(scanMapHandler), Returns: []*core.Type{core.TMap}, BarrierPos: -1},
		},
	},
	{
		Name: "outer",

		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList, core.TList, core.TList},
			NoEvalArgs: map[int]bool{0: true},
			Impl:       core.Go(outerHandler),
			ReturnsFn:  outerReturnsFn, BarrierPos: -1,
		}},
	},
	{
		Name: "inner",

		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList, core.TList, core.TList, core.TList},
			NoEvalArgs: map[int]bool{0: true, 1: true},
			Impl:       core.Go(innerHandler),
			ReturnsFn:  innerReturnsFn, BarrierPos: -1,
		}},
	},
	{
		// compress: mask-based selection. No code body, so it is a
		// boru:array module word like where/replicate.
		Name: "compress",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TList, core.TList},
			Impl:      core.Go(compressHandler),
			ReturnsFn: check.ReturnsPreserveListAt(1), BarrierPos: -1,
		}},
	},
	{
		// eachrank: depth-targeted map — specialised APL/J vocabulary, so
		// it lives in the boru:array module. The quoted body is captured
		// via NoEvalArgs.
		Name: "eachrank",

		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TInteger, core.TList, core.TList},
			NoEvalArgs: map[int]bool{1: true},
			Impl:       core.Go(eachrankHandler),
			ReturnsFn:  check.ReturnsPreserveListAt(2), BarrierPos: -1,
		}},
	},
	{
		// foldaxis: axis reduction — specialised APL/J vocabulary, so it
		// lives in the boru:array module. The quoted body is captured via
		// NoEvalArgs.
		Name: "foldaxis",

		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TInteger, core.TList, core.TList},
			NoEvalArgs: map[int]bool{1: true},
			Impl:       core.Go(foldaxisHandler),
			ReturnsFn:  foldaxisReturnsFn, BarrierPos: -1,
		}},
	},
}

// arrayCoreNames is the set of array words that remain built-in. The
// rest of allArrayNatives moves to the boru:array module. See the
// allArrayNatives comment for the rationale behind the split.
var arrayCoreNames = map[string]bool{
	"iota": true, "range": true,
	"each": true, "for-each": true, "fold": true, "scan": true, "outer": true, "inner": true,
	"take": true, "shed": true, "reverse": true,
}

// arrayNatives are the array words InstallArray installs on a registry.
// ArrayModuleNatives are the specialised words a host registers into a
// module's own registry instead — lang's boru:array module does — so they
// are not on the global registry, as boru:math keeps sin and cos off it.
var arrayNatives, ArrayModuleNatives = splitArrayNatives()

// splitArrayNatives parts allArrayNatives by arrayCoreNames: the global
// words, then the module's, each in table order.
func splitArrayNatives() (global, module []core.NativeFunc) {
	for _, n := range allArrayNatives {
		if arrayCoreNames[n.Name] {
			global = append(global, n)
		} else {
			module = append(module, n)
		}
	}
	return global, module
}

// ---- shared arg guards ----

// arrayWordErrCode derives an array word's pinned error code:
// "<word>_error" with hyphens underscored (insert-at → insert_at_error).
func arrayWordErrCode(word string) string {
	return strings.ReplaceAll(word, "-", "_") + "_error"
}

// requireListArg guards the recurring concrete-list-arg pattern shared by
// the array handlers: when v is a type literal or carrier it raises the
// word's own pinned error — code "<word>_error", detail
// "<word>: expected <what>" — then unwraps the list. The codes and details
// are pinned by the langspec ERROR rows, so this reproduces the historical
// hand-rolled format exactly; it deliberately does NOT delegate to eng's
// RequireConcreteList, whose message format differs.
func requireListArg(r *core.Registry, v core.Value, word, what string) (core.ReadList, error) {
	if !core.IsConcrete(&v) {
		return core.ReadList{}, r.BoruError(arrayWordErrCode(word), word+": expected "+what, word)
	}
	list, _ := core.AsList(v)
	return list, nil
}

// requireConcreteArgs is the multi-value variant of requireListArg for the
// handlers that guard several args behind one combined error (e.g. each's
// "each: expected concrete lists" over body and data). Same pinned
// code/detail format; no unwrapping.
func requireConcreteArgs(r *core.Registry, word, what string, vals ...core.Value) error {
	for _, v := range vals {
		if !core.IsConcrete(&v) {
			return r.BoruError(arrayWordErrCode(word), word+": expected "+what, word)
		}
	}
	return nil
}

// ---- shared ReturnsFn helpers ----

func returnsCarrierTypedListInteger(_ []core.Value, _ *core.Registry) []core.Value {
	return []core.Value{core.NewCarrierTypedList(core.TInteger)}
}

// returnsIotaLen returns a length-refined integer-list carrier: iota's
// result length is exactly its non-negative count argument, so a
// downstream static index check can reason about an `iota n` list (a
// computed list whose length would otherwise be unknown). Falls back to
// an unrefined carrier when the count isn't a concrete integer, or is
// one iota refuses — negative, or past the cap — for which there is no
// list to have a length. The count is tested as the Integer it is: made
// an int first, a count past 2^31 would wrap where an int has 32 bits,
// and `iota 4294967296` would check as a list of length 0.
func returnsIotaLen(args []core.Value, _ *core.Registry) []core.Value {
	if len(args) >= 1 {
		if n, err := args[0].AsConcreteInteger(); err == nil && n >= 0 && n <= maxArrayElems {
			return []core.Value{check.NewCarrierTypedListLen(core.TInteger, int(n))}
		}
	}
	return []core.Value{core.NewCarrierTypedList(core.TInteger)}
}

// returnsAtChecked runs the check-mode index-bounds check for `at` (the
// list of indices against the data list) and then delegates to the
// element-type-preserving return shape.
func returnsAtChecked(args []core.Value, r *core.Registry) []core.Value {
	if len(args) >= 2 {
		check.CheckAtIndices(r, args[0], args[1], "at")
	}
	return check.ReturnsPreserveListAt(1)(args, r)
}

func returnsCarrierTypedListBoolean(_ []core.Value, _ *core.Registry) []core.Value {
	return []core.Value{core.NewCarrierTypedList(core.TBoolean)}
}

// ---- iota ----

// iotaHandler tests its count as the Integer it is, like every array
// word that takes a count, an index or a dimension: made an int first, a
// count past 2^31 would wrap where an int has 32 bits, and `iota
// 4294967296` would answer [] where it is past the cap.
func iotaHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	n, _ := args[0].AsConcreteInteger()
	if n < 0 {
		return nil, r.BoruError("iota_error", fmt.Sprintf("iota: negative count %d", n), "iota")
	}
	if n > maxArrayElems {
		return nil, r.BoruError("iota_error", fmt.Sprintf("iota: count %d exceeds the cap of %d", n, maxArrayElems), "iota")
	}
	elems := make([]core.Value, n)
	for i := range elems {
		elems[i] = core.NewInteger(int64(i))
	}
	return []core.Value{core.NewList(elems)}, nil
}

// ---- range ----

func rangeThreeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	start, _ := args[0].AsConcreteInteger()
	stop, _ := args[1].AsConcreteInteger()
	step, _ := args[2].AsConcreteInteger()
	return buildRange(start, stop, step, r)
}

func rangeTwoHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	start, _ := args[0].AsConcreteInteger()
	stop, _ := args[1].AsConcreteInteger()
	return buildRange(start, stop, 1, r)
}

// buildRange produces the arithmetic sequence [start, start+step, ...)
// stopping before stop. A positive step counts up, a negative step
// counts down; a zero step is an error. The half-open convention makes
// `range 0 n 1` equal to `iota n`, and an empty range (start already
// past stop in the step direction) yields [].
func buildRange(start, stop, step int64, r *core.Registry) ([]core.Value, error) {
	if step == 0 {
		return nil, r.BoruError("range_error", "range: step must be non-zero", "range")
	}
	elems := []core.Value{}
	if step > 0 {
		for i := start; i < stop; i += step {
			elems = append(elems, core.NewInteger(i))
		}
	} else {
		for i := start; i > stop; i += step {
			elems = append(elems, core.NewInteger(i))
		}
	}
	return []core.Value{core.NewList(elems)}, nil
}

// ---- shape ----

func shapeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if _, err := requireListArg(r, args[0], "shape", "concrete list"); err != nil {
		return nil, err
	}
	dims, err := computeShape(args[0], "shape")
	if err != nil {
		return nil, err
	}
	elems := make([]core.Value, len(dims))
	for i, d := range dims {
		elems[i] = core.NewInteger(int64(d))
	}
	return []core.Value{core.NewList(elems)}, nil
}

// computeShape is v's shape, read down its first-element spine: the
// length of each level, for as long as every list at that level is as long
// as the first. Each level is the first element of the one above, so the
// spine is read by a loop; and each step down is a level of the value, so
// the loop counts it (core/go/value_depth.go). A list nested past the
// bound — or a flex list that holds itself first, which has no end — is
// refused with word's evaluation_limit: the shape is the walk.
func computeShape(v core.Value, word string) ([]int, error) {
	var w valueWalk
	var dims []int
	for {
		list, _ := core.AsList(v)
		if list.IsNil() {
			return dims, nil
		}
		dims = append(dims, list.Len())
		if list.Len() == 0 {
			return dims, nil
		}
		first := list.Get(0)
		if !first.Parent().ConformsTo(core.TList) || !core.IsConcrete(&first) {
			return dims, nil
		}
		_lst, _ := core.AsList(first)
		firstLen := _lst.Len()
		for i := 1; i < list.Len(); i++ {
			sub := list.Get(i)
			_subLst, _ := core.AsList(sub)
			if !sub.Parent().ConformsTo(core.TList) || !core.IsConcrete(&sub) || _subLst.Len() != firstLen {
				return dims, nil
			}
		}
		if !w.Enter() {
			return nil, w.refused(word)
		}
		v = first
	}
}

// ---- rank ----

func rankHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if _, err := requireListArg(r, args[0], "rank", "concrete list"); err != nil {
		return nil, err
	}
	dims, err := computeShape(args[0], "rank")
	if err != nil {
		return nil, err
	}
	return []core.Value{core.NewInteger(int64(len(dims)))}, nil
}

// ---- reshape ----

// maxArrayElems caps a single dimension and the total element count a
// reshape (and iota) will allocate, bounding the memory one call can
// demand and keeping a crafted shape out of the panicking allocation
// path. ~16M Value entries.
const maxArrayElems = 1 << 24

func reshapeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	shapeList, err := requireListArg(r, args[0], "reshape", "concrete shape list")
	if err != nil {
		return nil, err
	}
	if _, err := requireListArg(r, args[1], "reshape", "concrete data list"); err != nil {
		return nil, err
	}
	dims := make([]int, shapeList.Len())
	for i := 0; i < shapeList.Len(); i++ {
		// The dimension is tested as the Integer it is: made an int first,
		// one past 2^31 would wrap where an int has 32 bits — 2^62 to 0,
		// which passes both tests.
		d, _ := core.AsInteger(shapeList.Get(i))
		if d < 0 {
			return nil, r.BoruError("reshape_error", fmt.Sprintf("reshape: negative dimension %d", d), "reshape")
		}
		// Bound each dimension. Without this, a single huge dim (e.g. 2^62)
		// drives buildNested's make([]Value, dims[0]) into a panicking /
		// OOMing allocation even when the overall product passes the
		// length check (e.g. [2^62, 0] over empty data). See ADR-005.
		if d > maxArrayElems {
			return nil, r.BoruError("reshape_error", fmt.Sprintf("reshape: dimension %d exceeds the cap of %d", d, maxArrayElems), "reshape")
		}
		dims[i] = int(d)
	}
	flat, err := flattenList(args[1])
	if err != nil {
		return nil, err
	}
	// Compute the product with overflow detection: int64 wraparound used
	// to let a crafted shape (whose product overflows to len(flat)) pass
	// the check and then panic in buildNested's allocation.
	product := 1
	for _, d := range dims {
		if d == 0 {
			product = 0
			break
		}
		if product > maxArrayElems/d {
			return nil, fmt.Errorf("reshape: shape product exceeds the cap of %d", maxArrayElems)
		}
		product *= d
	}
	if product != len(flat) {
		return nil, fmt.Errorf("reshape: shape product %d does not match data length %d", product, len(flat))
	}
	result := buildNested(flat, dims)
	return []core.Value{result}, nil
}

// flattenList is v's leaves in order — the elements of v and of every list
// nested in it — read on a count (core/go/value_depth.go): data nested past
// the bound, or a flex list that holds itself, is refused with reshape's
// evaluation_limit.
func flattenList(v core.Value) ([]core.Value, error) {
	var w valueWalk
	flat := w.flattenInto(nil, v)
	if err := w.refused("reshape"); err != nil {
		return nil, err
	}
	return flat, nil
}

// flattenInto appends the leaves of the list v to out, and stops whole at
// the bound.
func (w *valueWalk) flattenInto(out []core.Value, v core.Value) []core.Value {
	list, _ := core.AsList(v)
	for i := 0; i < list.Len(); i++ {
		elem := list.Get(i)
		if !elem.Parent().ConformsTo(core.TList) || elem.Data() == nil {
			out = append(out, elem)
			continue
		}
		if !w.Enter() {
			return out
		}
		out = w.flattenInto(out, elem)
		w.Leave()
	}
	return out
}

// buildNested shapes flat, whose length is the product of dims, into lists
// nested len(dims) deep. It builds from the innermost level out, one level
// at a time: the shape is data, as long as a program makes it, so it is
// read by a loop, and a value built that deep is a value like any other
// (one no walk can read to its end). reshapeHandler has bounded every
// count of lists the loop makes: the product of the dimensions above a
// level is at most maxArrayElems, and 0 below a zero dimension.
func buildNested(flat []core.Value, dims []int) core.Value {
	if len(dims) == 0 {
		if len(flat) == 1 {
			return flat[0]
		}
		return core.NewList(flat)
	}
	// lists[k] is the number of lists at level k: the product of the
	// dimensions above it.
	lists := make([]int, len(dims))
	n := 1
	for k, d := range dims {
		lists[k] = n
		n *= d
	}
	level := flat
	for k := len(dims) - 1; k >= 0; k-- {
		d := dims[k]
		up := make([]core.Value, lists[k])
		for i := range up {
			up[i] = core.NewList(level[i*d : (i+1)*d : (i+1)*d])
		}
		level = up
	}
	return level[0]
}

// ---- transpose ----

func arrTransposeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	outer, err := requireListArg(r, args[0], "transpose", "concrete list")
	if err != nil {
		return nil, err
	}
	if outer.Len() == 0 {
		return []core.Value{core.NewList(nil)}, nil
	}
	first := outer.Get(0)
	if !first.Parent().ConformsTo(core.TList) || !core.IsConcrete(&first) {
		return nil, r.BoruError("transpose_error", "transpose: expected rank-2 list", "transpose")
	}
	_lst, _ := core.AsList(first)
	cols := _lst.Len()
	for i := 1; i < outer.Len(); i++ {
		sub := outer.Get(i)
		_subLst, _ := core.AsList(sub)
		if !sub.Parent().ConformsTo(core.TList) || !core.IsConcrete(&sub) || _subLst.Len() != cols {
			return nil, r.BoruError("transpose_error", "transpose: expected rectangular rank-2 list", "transpose")
		}
	}
	rows := outer.Len()
	result := make([]core.Value, cols)
	for c := 0; c < cols; c++ {
		row := make([]core.Value, rows)
		for r := 0; r < rows; r++ {
			_rowLst, _ := core.AsList(outer.Get(r))
			row[r] = _rowLst.Get(c)
		}
		result[c] = core.NewList(row)
	}
	return []core.Value{core.NewList(result)}, nil
}

// ---- reverse ----

func reverseHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list, err := requireListArg(r, args[0], "reverse", "concrete list")
	if err != nil {
		return nil, err
	}
	n := list.Len()
	elems := make([]core.Value, n)
	for i := 0; i < n; i++ {
		elems[i] = list.Get(n - 1 - i)
	}
	// #4 (round 3): reverse is a pure reorder — retain the source [:T] tag so
	// downstream reads narrow and downstream writes stay enforced.
	return []core.Value{RetainElem(core.NewList(elems), args[0])}, nil
}

// ---- take ----

func takeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list, err := requireListArg(r, args[1], "take", "concrete list")
	if err != nil {
		return nil, err
	}
	// The count is clamped to the list as the Integer it is. Made an int
	// first, a count past 2^31 would wrap where an int has 32 bits. And a
	// negative count is added to the length, not negated: the least
	// Integer has no negation, and negating it made an allocation of
	// negative length.
	n, _ := args[0].AsConcreteInteger()
	length := int64(list.Len())
	var from, to int64
	if n >= 0 {
		to = min(n, length)
	} else {
		from = max(length+n, 0)
		to = length
	}
	start, end := int(from), int(to)
	elems := make([]core.Value, end-start)
	for i := start; i < end; i++ {
		elems[i-start] = list.Get(i)
	}
	// #4 (round 3): take selects a contiguous subset — element types are
	// preserved, so retain the source list's [:T] tag.
	return []core.Value{RetainElem(core.NewList(elems), args[1])}, nil
}

// ---- shed ----

func shedHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list, err := requireListArg(r, args[1], "shed", "concrete list")
	if err != nil {
		return nil, err
	}
	// The count is clamped to the list as the Integer it is, as take's is.
	n, _ := args[0].AsConcreteInteger()
	length := int64(list.Len())
	var from, to int64
	if n >= 0 {
		from = min(n, length)
		to = length
	} else {
		to = max(length+n, 0)
	}
	start, end := int(from), int(to)
	elems := make([]core.Value, end-start)
	for i := start; i < end; i++ {
		elems[i-start] = list.Get(i)
	}
	// #4 (round 3): shed drops a prefix/suffix — the remaining elements keep
	// their type, so retain the source list's [:T] tag.
	return []core.Value{RetainElem(core.NewList(elems), args[1])}, nil
}

// ---- where ----

func whereHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list, err := requireListArg(r, args[0], "where", "concrete list")
	if err != nil {
		return nil, err
	}
	var result []core.Value
	for i := 0; i < list.Len(); i++ {
		elem := list.Get(i)
		if core.CoerceBoolean(elem) {
			result = append(result, core.NewInteger(int64(i)))
		}
	}
	if result == nil {
		result = []core.Value{}
	}
	return []core.Value{core.NewList(result)}, nil
}

// ---- unique ----

func uniqueHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list, err := requireListArg(r, args[0], "unique", "concrete list")
	if err != nil {
		return nil, err
	}
	// Dedup by deq — the language's VALUE equality (scalars by value,
	// where eq and deq coincide; Nodes/Ideals by deep value, where eq is
	// reference identity). Keying on the rendered form was a THIRD
	// equality notion agreeing with neither: `unique [1 1.0]` kept both
	// (deq-equal, renders differ) while `unique [["a"] ["a"]]` merged
	// values eq distinguishes (NUR015). The DeqIndex holds the kept
	// elements so the dup probe stays near-linear.
	var result []core.Value
	var kept core.DeqIndex
	for i := 0; i < list.Len(); i++ {
		elem := list.Get(i)
		at, err := kept.FirstMatchStrict(elem)
		if err != nil {
			return nil, err
		}
		if at < 0 {
			kept.Add(elem)
			result = append(result, elem)
		}
	}
	if result == nil {
		result = []core.Value{}
	}
	// #4 (round 3): unique is a dedup subset — elements are unchanged, so
	// retain the source list's [:T] tag.
	return []core.Value{RetainElem(core.NewList(result), args[0])}, nil
}

// ---- grade ----

func gradeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list, err := requireListArg(r, args[0], "grade", "concrete list")
	if err != nil {
		return nil, err
	}
	n := list.Len()
	indices := make([]int, n)
	for i := 0; i < n; i++ {
		indices[i] = i
	}
	// Stable, like every sorting word (NUR016): equal-comparing elements
	// grade in input order, so `grade` agrees with `sort`'s tie handling.
	var order SortOrder
	sort.SliceStable(indices, func(a, b int) bool {
		return order.Less(list.Get(indices[a]), list.Get(indices[b]))
	})
	if refused := order.Err(); refused != nil {
		return nil, refused
	}
	elems := make([]core.Value, n)
	for i, idx := range indices {
		elems[i] = core.NewInteger(int64(idx))
	}
	return []core.Value{core.NewList(elems)}, nil
}

// ---- at ----

func atHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	indices, err := requireListArg(r, args[0], "at", "concrete indices list")
	if err != nil {
		return nil, err
	}
	data, err := requireListArg(r, args[1], "at", "concrete data list")
	if err != nil {
		return nil, err
	}
	dataLen := data.Len()
	result := make([]core.Value, indices.Len())
	for i := 0; i < indices.Len(); i++ {
		// The index is tested as the Integer it is: made an int first, one
		// past 2^31 would wrap where an int has 32 bits, into the list.
		idx, _ := core.AsInteger(indices.Get(i))
		if idx < 0 || idx >= int64(dataLen) {
			return nil, r.BoruError("at_error", fmt.Sprintf("at: index %d out of bounds (length %d)", idx, dataLen), "at")
		}
		result[i] = data.Get(int(idx))
	}
	// #4: `at` gathers a subset of the data list's elements — retain its [:T] tag.
	return []core.Value{RetainElem(core.NewList(result), args[1])}, nil
}

// ---- insert-at / remove-at ----

// insertAtHandler returns a new list with the element (args[1]) inserted
// at index args[0] of the list args[2]. Index 0..len is valid — index ==
// len appends. An out-of-range index is a loud error: these are edits,
// not lookups, so the silent None-for-missing convention of `get` does
// not apply.
func insertAtHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	pos, err := args[0].AsConcreteInteger()
	if err != nil {
		return nil, r.BoruError("insert_at_error", "insert-at: expected a concrete Integer index", "insert-at")
	}
	data, err := requireListArg(r, args[2], "insert-at", "a concrete data list")
	if err != nil {
		return nil, err
	}
	// The index is tested as the Integer it is, as at's is.
	n := data.Len()
	if pos < 0 || pos > int64(n) {
		return nil, r.BoruError("index_out_of_range", fmt.Sprintf("insert-at: index %d out of range for list of length %d (valid: 0..%d)", pos, n, n), "insert-at")
	}
	idx := int(pos)
	// insert-at adds args[1] as a NEW element — enforce it against the data's
	// [:T] element type (like push/set), storing the recursively-retagged value,
	// and retain the tag on the result copy (#4, Codex round 4).
	tagged, terr := AdoptTyped(r, args[2], args[1], "insert-at")
	if terr != nil {
		return nil, terr
	}
	result := make([]core.Value, 0, n+1)
	for i := 0; i < idx; i++ {
		result = append(result, data.Get(i))
	}
	result = append(result, tagged)
	for i := idx; i < n; i++ {
		result = append(result, data.Get(i))
	}
	return []core.Value{RetainElem(core.NewList(result), args[2])}, nil
}

// removeAtHandler returns a new list with the element at index args[0]
// of the list args[1] removed. Valid indices are 0..len-1; out of range
// is a loud error (same rationale as insert-at).
func removeAtHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	pos, err := args[0].AsConcreteInteger()
	if err != nil {
		return nil, r.BoruError("remove_at_error", "remove-at: expected a concrete Integer index", "remove-at")
	}
	data, err := requireListArg(r, args[1], "remove-at", "a concrete data list")
	if err != nil {
		return nil, err
	}
	n := data.Len()
	if n == 0 {
		return nil, r.BoruError("index_out_of_range", "remove-at: cannot remove from an empty list", "remove-at")
	}
	// The index is tested as the Integer it is, as at's is.
	if pos < 0 || pos >= int64(n) {
		return nil, r.BoruError("index_out_of_range", fmt.Sprintf("remove-at: index %d out of range for list of length %d (valid: 0..%d)", pos, n, n-1), "remove-at")
	}
	idx := int(pos)
	result := make([]core.Value, 0, n-1)
	for i := 0; i < n; i++ {
		if i == idx {
			continue
		}
		result = append(result, data.Get(i))
	}
	// #4 (Codex round 4): remove-at is a subset — retain the source [:T] tag.
	return []core.Value{RetainElem(core.NewList(result), args[1])}, nil
}

// ---- sortby ----

func sortbyHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	keys, err := requireListArg(r, args[0], "sortby", "concrete keys list")
	if err != nil {
		return nil, err
	}
	data, err := requireListArg(r, args[1], "sortby", "concrete data list")
	if err != nil {
		return nil, err
	}
	if keys.Len() != data.Len() {
		return nil, fmt.Errorf("sortby: keys length %d does not match data length %d", keys.Len(), data.Len())
	}
	n := keys.Len()
	indices := make([]int, n)
	for i := 0; i < n; i++ {
		indices[i] = i
	}
	// Stable, like the reach-form sortby and sort itself (NUR016):
	// equal keys keep their data elements in input order.
	var order SortOrder
	sort.SliceStable(indices, func(a, b int) bool {
		return order.Less(keys.Get(indices[a]), keys.Get(indices[b]))
	})
	if refused := order.Err(); refused != nil {
		return nil, refused
	}
	result := make([]core.Value, n)
	for i, idx := range indices {
		result[i] = data.Get(idx)
	}
	// #4 (round 3): sortby reorders the data list — retain its [:T] tag.
	return []core.Value{RetainElem(core.NewList(result), args[1])}, nil
}

// ---- member ----

func memberHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	needles, err := requireListArg(r, args[0], "member", "concrete needles list")
	if err != nil {
		return nil, err
	}
	haystack, err := requireListArg(r, args[1], "member", "concrete haystack list")
	if err != nil {
		return nil, err
	}
	// Membership is deq — the value equality (NUR015; it was keyed on
	// the rendered form). The haystack is indexed once so each needle
	// probes only its own deq bucket.
	var idx core.DeqIndex
	for j := 0; j < haystack.Len(); j++ {
		idx.Add(haystack.Get(j))
	}
	result := make([]core.Value, needles.Len())
	for i := 0; i < needles.Len(); i++ {
		at, err := idx.FirstMatchStrict(needles.Get(i))
		if err != nil {
			return nil, err
		}
		result[i] = core.NewBoolean(at >= 0)
	}
	return []core.Value{core.NewList(result)}, nil
}

// ---- indices ----

// indicesHandler backs ArrayUtil.indices (boru:array-util): for each
// needle in the first list, its index in the second (haystack) list, or
// -1 when absent. Vectorised lookup — returns a list of indices, one per
// needle. The first match wins for duplicate haystack entries.
func indicesHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	needles, err := requireListArg(r, args[0], "indices", "concrete needles list")
	if err != nil {
		return nil, err
	}
	haystack, err := requireListArg(r, args[1], "indices", "concrete haystack list")
	if err != nil {
		return nil, err
	}
	// Lookup is deq — the value equality (NUR015); first match wins.
	// DeqIndex.FirstMatch returns the earliest insertion position, so
	// indexing the haystack once preserves the first-match rule.
	var idx core.DeqIndex
	for j := 0; j < haystack.Len(); j++ {
		idx.Add(haystack.Get(j))
	}
	result := make([]core.Value, needles.Len())
	for i := 0; i < needles.Len(); i++ {
		at, err := idx.FirstMatchStrict(needles.Get(i))
		if err != nil {
			return nil, err
		}
		result[i] = core.NewInteger(int64(at))
	}
	return []core.Value{core.NewList(result)}, nil
}

// ---- group ----

// deqGrouper accumulates grouping classes for the group word over
// STRING keys only (NUR030, resolved 2026-08-15).
//
// The history is worth keeping, because the current shape is the answer
// to it. Grouping was once keyed on the rendered form — a third equality
// notion alongside eq and deq (NUR015) — and was then moved to deq
// classes with the output map's keys still taken from each class's FIRST
// occurrence's render. That left a lossy step: a Map key IS a string, so
// two deq-DISTINCT keys that rendered identically shared one entry
// (`group [Integer Integer/q]` → `{Integer:[0 1]}`), and the same fold
// silently absorbed the NON-REFLEXIVE keys — `nan`, and everything
// reaching DeepEqual's fall-through (NUR031).
//
// Restricting the key domain removes the step rather than judging it
// benign: a String key IS its render, so no two distinct keys can
// collide and the divergence cannot arise. The map key is the string's
// CONTENT (AsString), not `Value.String()` — a refined String
// (`def S (refine String)`) renders with its quotes, so keying on the
// render would reintroduce a spelling the content never had.
//
// Two costs are deliberate, and the compile failure below is what makes them
// visible rather than surprising:
//
//   - the 1-arg form loses generality — `group [1 2 3]` now needs a
//     conversion first;
//   - NaN totality changes character — `nan` cannot be a key at all, so
//     a non-reflexive key is FORBIDDEN rather than folded.
type deqGrouper struct {
	reps    core.DeqIndex  // class representatives, in creation order
	rkIndex map[string]int // key content → class position
	repKeys []string
	groups  [][]core.Value
}

// groupKeyContent returns key's string content, or an error naming the
// String requirement. A bare `signature_error` would leave a user
// guessing which argument was wrong and why, so the message says the
// word, the offending type and the fix.
func groupKeyContent(r *core.Registry, key core.Value) (string, error) {
	if !key.Parent().ConformsTo(core.TString) {
		return "", r.BoruError(
			arrayWordErrCode("group"),
			"group: grouping keys must be Strings; got "+core.TypeNameOf(key)+
				" — convert the key first (a Map key is a string, so a"+
				" non-String key would have to be rendered, and two"+
				" distinct keys can render alike)",
			"group",
		)
	}
	s, _ := core.AsString(key)
	return s, nil
}

func (g *deqGrouper) add(r *core.Registry, key, v core.Value) error {
	content, err := groupKeyContent(r, key)
	if err != nil {
		return err
	}
	// Two Strings with the same content are deq-equal (a refined String
	// is deq to its plain twin), so content identity IS class identity
	// and one map lookup decides membership. The DeqIndex is still the
	// class-representative store, keeping creation order stable.
	if ri, ok := g.rkIndex[content]; ok {
		g.groups[ri] = append(g.groups[ri], v)
		return nil
	}
	if g.rkIndex == nil {
		g.rkIndex = map[string]int{}
	}
	g.rkIndex[content] = g.reps.Add(key)
	g.repKeys = append(g.repKeys, content)
	g.groups = append(g.groups, []core.Value{v})
	return nil
}

func (g *deqGrouper) toMap() core.Value {
	om := core.NewOrderedMap()
	for ri := range g.repKeys {
		om.Set(g.repKeys[ri], core.NewList(g.groups[ri]))
	}
	return core.NewMap(om)
}

func groupTwoHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	keys, err := requireListArg(r, args[0], "group", "concrete keys list")
	if err != nil {
		return nil, err
	}
	values, err := requireListArg(r, args[1], "group", "concrete values list")
	if err != nil {
		return nil, err
	}
	if keys.Len() != values.Len() {
		return nil, fmt.Errorf("group: keys length %d does not match values length %d", keys.Len(), values.Len())
	}
	var g deqGrouper
	for i := 0; i < keys.Len(); i++ {
		if err := g.add(r, keys.Get(i), values.Get(i)); err != nil {
			return nil, err
		}
	}
	return []core.Value{g.toMap()}, nil
}

func groupOneHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list, err := requireListArg(r, args[0], "group", "concrete list")
	if err != nil {
		return nil, err
	}
	var g deqGrouper
	for i := 0; i < list.Len(); i++ {
		if err := g.add(r, list.Get(i), core.NewInteger(int64(i))); err != nil {
			return nil, err
		}
	}
	return []core.Value{g.toMap()}, nil
}

// ---- replicate ----

func replicateHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	counts, err := requireListArg(r, args[0], "replicate", "concrete counts list")
	if err != nil {
		return nil, err
	}
	data, err := requireListArg(r, args[1], "replicate", "concrete data list")
	if err != nil {
		return nil, err
	}
	if counts.Len() != data.Len() {
		return nil, fmt.Errorf("replicate: counts length %d does not match data length %d", counts.Len(), data.Len())
	}
	var result []core.Value
	for i := 0; i < counts.Len(); i++ {
		// The count is tested and counted as the Integer it is: made an
		// int first, one past 2^31 would wrap where an int has 32 bits —
		// 2^32 to no copies at all.
		c, _ := core.AsInteger(counts.Get(i))
		if c < 0 {
			return nil, r.BoruError("replicate_error", fmt.Sprintf("replicate: negative count %d at index %d", c, i), "replicate")
		}
		elem := data.Get(i)
		for j := int64(0); j < c; j++ {
			result = append(result, elem)
		}
	}
	if result == nil {
		result = []core.Value{}
	}
	// #4: replicate repeats each source element — all elements come from the
	// data list unchanged, so retain its [:T] tag.
	return []core.Value{RetainElem(core.NewList(result), args[1])}, nil
}

// ---- expand ----

func expandHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	mask, err := requireListArg(r, args[0], "expand", "concrete mask list")
	if err != nil {
		return nil, err
	}
	data, err := requireListArg(r, args[1], "expand", "concrete data list")
	if err != nil {
		return nil, err
	}
	result := make([]core.Value, mask.Len())
	dataIdx := 0
	for i := 0; i < mask.Len(); i++ {
		if core.CoerceBoolean(mask.Get(i)) {
			if dataIdx >= data.Len() {
				return nil, r.BoruError("expand_error", "expand: not enough data elements for mask", "expand")
			}
			result[i] = data.Get(dataIdx)
			dataIdx++
		} else {
			result[i] = core.NewInteger(0)
		}
	}
	return []core.Value{core.NewList(result)}, nil
}

// ---- window ----

func windowHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list, err := requireListArg(r, args[1], "window", "concrete list")
	if err != nil {
		return nil, err
	}
	// The size is tested as the Integer it is: made an int first, one
	// past 2^31 would wrap where an int has 32 bits — 2^32 to 0, refused,
	// and 2^32+1 to 1, which every list has windows of.
	n, _ := args[0].AsConcreteInteger()
	length := list.Len()
	if n <= 0 {
		return nil, r.BoruError("window_error", fmt.Sprintf("window: size must be positive, got %d", n), "window")
	}
	if n > int64(length) {
		return []core.Value{core.NewList([]core.Value{})}, nil
	}
	size := int(n)
	windows := make([]core.Value, length-size+1)
	for i := 0; i <= length-size; i++ {
		win := make([]core.Value, size)
		for j := 0; j < size; j++ {
			win[j] = list.Get(i + j)
		}
		windows[i] = core.NewList(win)
	}
	return []core.Value{core.NewList(windows)}, nil
}

// window yields a TList<TList<sameElem>>: wrap the source-data
// element carrier twice.
func windowReturnsFn(args []core.Value, _ *core.Registry) []core.Value {
	inner := core.CarrierTypedListOf(check.ElementCarrierOf(args[1]))
	return []core.Value{core.NewCarrierTypedListValue(inner)}
}

// ---- pairs ----

func pairsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list, err := requireListArg(r, args[0], "pairs", "concrete list")
	if err != nil {
		return nil, err
	}
	length := list.Len()
	if length < 2 {
		return []core.Value{core.NewList([]core.Value{})}, nil
	}
	result := make([]core.Value, length-1)
	for i := 0; i < length-1; i++ {
		pair := []core.Value{list.Get(i), list.Get(i + 1)}
		result[i] = core.NewList(pair)
	}
	return []core.Value{core.NewList(result)}, nil
}

// pairs yields TList<TList<sameElem>> (2-tuples).
func pairsReturnsFn(args []core.Value, _ *core.Registry) []core.Value {
	inner := core.CarrierTypedListOf(check.ElementCarrierOf(args[0]))
	return []core.Value{core.NewCarrierTypedListValue(inner)}
}

// ---- each ----

func eachHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	if err := requireConcreteArgs(reg, "each", "concrete lists", args[0], args[1]); err != nil {
		return nil, err
	}
	dataList, _ := core.AsList(args[1])
	// The loop runs ON THE TAPE (core loop.go): one sealed region per
	// element, the body's top as the element's answer, break/continue
	// passing through to the enclosing loop, a body error attributed
	// `each: element N:`.
	return core.StartLoop(reg, "each", newEachListDriver(reg, "each", args[0], dataList, true))
}

// eachReachHandler is the lens form of each: it applies a receiverless Reach
// (args[0]) to every element of the data list (args[1]) — `each $.name people`
// → the list of names. The reach acts as an arity-1 accessor function.
func eachReachHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	info, err := core.AsReach(&args[0])
	if err != nil {
		return nil, fmt.Errorf("each: %w", err)
	}
	data, err := requireListArg(reg, args[1], "each", "a concrete data list")
	if err != nil {
		return nil, err
	}
	results := make([]core.Value, data.Len())
	for i := 0; i < data.Len(); i++ {
		v, err := core.ApplyReach(reg, info, data.Get(i))
		if err != nil {
			return nil, core.Attribute(err, fmt.Sprintf("each: element %d", i))
		}
		results[i] = v
	}
	return []core.Value{core.NewList(results)}, nil
}

// sortbyReachHandler is the lens form of sortby: it derives a sort key from
// each element via the Reach (args[0]), then returns the data list (args[1])
// sorted by those keys — `sortby $.age people`.
func sortbyReachHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	info, err := core.AsReach(&args[0])
	if err != nil {
		return nil, fmt.Errorf("sortby: %w", err)
	}
	data, err := requireListArg(r, args[1], "sortby", "a concrete data list")
	if err != nil {
		return nil, err
	}
	n := data.Len()
	keys := make([]core.Value, n)
	for i := 0; i < n; i++ {
		k, err := core.ApplyReach(r, info, data.Get(i))
		if err != nil {
			return nil, core.Attribute(err, fmt.Sprintf("sortby: element %d", i))
		}
		keys[i] = k
	}
	indices := make([]int, n)
	for i := range indices {
		indices[i] = i
	}
	var order SortOrder
	sort.SliceStable(indices, func(a, b int) bool {
		return order.Less(keys[indices[a]], keys[indices[b]])
	})
	if refused := order.Err(); refused != nil {
		return nil, refused
	}
	result := make([]core.Value, n)
	for i, idx := range indices {
		result[i] = data.Get(idx)
	}
	// #4 (round 3): sortby (reach form) reorders the data list — retain its [:T] tag.
	return []core.Value{RetainElem(core.NewList(result), args[1])}, nil
}

// forEachHandler runs the body once per data element for its side effects,
// discarding each body result and producing nothing. Unlike eachHandler
// it does NOT error when the body leaves the stack empty.
func forEachHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	if err := requireConcreteArgs(reg, "for-each", "concrete lists", args[0], args[1]); err != nil {
		return nil, err
	}
	dataList, _ := core.AsList(args[1])
	return core.StartLoop(reg, "for-each", newEachListDriver(reg, "for-each", args[0], dataList, false))
}

// forEachReturnsFn runs the body once in check mode (for its diagnostics)
// and reports that for-each produces nothing.
func forEachReturnsFn(args []core.Value, r *core.Registry) []core.Value {
	analyseHigherOrderBodyVals(r, args[0], check.ElementCarrierFromValue(args[1]))
	return nil
}

// each returns a list whose element type is whatever the body's
// top-of-stack produces. Pass the concrete data list's element
// carrier into the body so diagnostics fire against realistic types.
func eachReturnsFn(args []core.Value, r *core.Registry) []core.Value {
	// A fn VALUE callback (`each mk/v xs`, the list Function form) types the
	// result by the fn's ONE declared return: a declared-Function factory
	// makes `[:Function]`, so a member read of the result is a fn-typed lead
	// the paren-bounded apply admits (`(fs.2 10)` — the container-member
	// calls, 2026-09-22). An anonymous lambda's placeholder Any, an Any
	// return and a multi-return fn keep the untyped list, as does a fn-typed
	// CARRIER callback (the body analysis below finds no list body).
	if fd, ok := args[0].Data().(*core.FnDefInfo); ok && !fd.Anonymous {
		if sig, has := fd.FirstOwnSig(); has && len(sig.Returns) == 1 && sig.Returns[0] != nil && !sig.Returns[0].Equal(core.TAny) {
			return []core.Value{core.NewCarrierTypedList(sig.Returns[0])}
		}
	}
	stk := analyseHigherOrderBodyVals(r, args[0], check.ElementCarrierFromValue(args[1]))
	if len(stk) == 0 {
		return []core.Value{core.NewCarrier(core.TList)}
	}
	return []core.Value{core.CarrierTypedListOf(stk[len(stk)-1])}
}

// analyseHigherOrderBody runs a literal code-body list through a
// sub-engine in check mode, prepending the given element carrier
// type(s) so body words see realistic input carriers. Returns the
// residual carrier stack, or nil if the body is not concrete. The
// primary purpose is side-effect: any diagnostics the body produces
// (type mismatches, undefined words) are accumulated on the registry.
func analyseHigherOrderBody(r *core.Registry, body core.Value, elems ...*core.Type) []core.Value {
	vals := make([]core.Value, len(elems))
	for i, t := range elems {
		// An UNTYPED element (TAny — an untyped list like `Test.results end`'s
		// declared `[List]`) rides as a DYNAMIC carrier so a body access (`get`,
		// a field read) matches optimistically rather than failing no_signature
		// against the bare Any root. A known element type stays strict.
		vals[i] = check.NewElementCarrier(t)
	}
	return analyseHigherOrderBodyVals(r, body, vals...)
}

// AnalyseMultiRunBody is analyseHigherOrderBodyVals for a word outside this
// package whose handler runs a code body on the SHARED registry with no def
// cleanup, any number of times — a module's generator driver
// (boru:rand's list-of and map-from, NUR330). Its check-mode ReturnsFn runs
// the body here so the pass sees what the run leaves bound, exactly as each's
// does: the body's defs stay in the model (a later read is the body's
// binding, not the one before the call), under the multi-run guard and the
// conditional-reach depth (the body may run zero times).
func AnalyseMultiRunBody(r *core.Registry, body core.Value, inputs ...core.Value) []core.Value {
	return analyseHigherOrderBodyVals(r, body, inputs...)
}

// analyseHigherOrderBodyVals is the carrier-Value variant of
// analyseHigherOrderBody: the prefix inputs are arbitrary carriers
// (disjuncts, typed lists), not just bare types. Used by the fold
// accumulator fixed point, whose accumulator may widen to a disjunct
// between rounds.
func analyseHigherOrderBodyVals(r *core.Registry, body core.Value, vals ...core.Value) []core.Value {
	if !core.IsConcrete(&body) {
		return nil
	}
	bodyList, _ := core.AsList(body)
	if bodyList.IsNil() {
		return nil
	}
	input := make([]core.Value, 0, len(vals)+bodyList.Len())
	input = append(input, vals...)
	input = append(input, bodyList.Elems()...)
	sub := core.New(r)
	// A higher-order body (each/fold/scan/outer/inner/…) is CONDITIONALLY
	// reached — the collection may be empty, so the body runs zero times.
	// It is a speculative region: an `undef` of an enclosing binding inside
	// it must not leak the deletion into the pass model (SpecUndefBlocked —
	// the wrapped-undef FP class).
	r.Check.PushSpecBaseline(r.Defs.Snapshot())
	result, err := sub.Run(input)
	r.Check.PopSpecBaseline()
	if err != nil {
		r.Check.AddDiagnostic(core.CheckDiagnostic{
			Code:   "body_error",
			Detail: "higher-order body analysis error: " + err.Error(),
		})
		return nil
	}
	return result
}

// foldAccumFixedPoint iterates the fold/scan body analysis until the
// accumulator type stabilises (design/legacy/checker-accuracy-review.10.ignore
// A4): a body like [add 0.5] widens an Integer accumulator to Float
// on the first round, and the second round must see the widened
// accumulator or downstream consumers type against the init only.
// Bounded by the same round count as AnalyseLoopBody; only the final
// round's diagnostics are kept. Returns the stabilised accumulator
// carrier, or ok=false when the body is not analysable.
func foldAccumFixedPoint(r *core.Registry, body core.Value, initAcc core.Value, elemCarrier core.Value) (core.Value, bool) {
	// Normalise the seed to a container-faithful carrier. A List/Map SUBTYPE seed
	// (`[]` / `[9]`) reaches here either concrete or already stripped to a carrier
	// whose Data==nil — both drop the load-bearing ChildTypeInfo, so a body word
	// needing a concrete container (`push`/`set`/`append`, declared [Any List])
	// wrongly fails no_signature. foldAccCarrier rebuilds the typed-list / map
	// carrier from the seed's element type; a scalar seed is unchanged.
	acc := foldAccCarrier(initAcc)
	// The element rides as the caller-built carrier (ElementCarrierFromValue):
	// an UNTYPED element is a DYNAMIC Any so a body word over it matches
	// optimistically; a heterogeneous concrete list is a strict Disjunct so
	// the body dispatch distributes per alternative.
	diagBase := len(r.Check.Diagnostics)
	for round := 0; ; round++ {
		r.Check.TruncateDiagnostics(diagBase)
		stk := analyseHigherOrderBodyVals(r, body, acc, elemCarrier)
		if len(stk) == 0 {
			return core.Value{}, false
		}
		joined := core.JoinCarriers(acc, stk[len(stk)-1])
		if core.ValuesEqual(joined, acc) || round >= 2 {
			return joined, true
		}
		acc = joined
	}
}

// ---- fold ----

// foldAccCarrier builds the check-mode accumulator carrier from fold's seed.
// A bare NewCarrier(init.Parent) is wrong for a LIST or MAP seed: when the
// seed's type is a List/Map SUBTYPE (a typed or empty list, e.g. `[]` / `[9]`),
// NewCarrier attaches the load-bearing ChildTypeInfo only for the exact TList /
// TMap nodes, so the carrier has Data==nil and fails a body word that needs a
// concrete container (`push`/`set`/`append` declare [Any List]). Preserve the
// container shape: a typed-list carrier for a list seed (keeping the element
// type), an Any-mapped carrier for a map seed, and the plain Parent carrier for
// a scalar seed (`0 fold [add]`, unchanged).
func foldAccCarrier(init core.Value) core.Value {
	var out core.Value
	switch {
	case init.Parent().ConformsTo(core.TList):
		out = core.CarrierTypedListOf(check.ElementCarrierOf(init))
	case init.Parent().ConformsTo(core.TMap):
		out = core.NewCarrier(core.TMap)
	case core.IsTypeLiteral(&init):
		out = core.ValueCarrier(init) // a type VALUE seed (NUR323)
	default:
		out = core.NewCarrier(init.Parent())
	}
	// A gradual (dynamic) seed yields a gradual accumulator: a seed of
	// statically-unknown type (`(do {…})`, a get-result threaded as the init)
	// is "type unknown", so a body word over the accumulator must poly-match
	// optimistically rather than fail no_signature against a strict Any. Without
	// this, `(do {n:0}) … [acc … get] fold` typed the accumulator strict Any and
	// every `acc … get`/`add` in the body errored (radix's common-prefix-len).
	if core.IsDynamic(&init) {
		out.SetCarrier(true)
		core.SetDynamic(&out, true)
	}
	return out
}

func foldWithInitHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	// Sig is [TList, TList, TAny]: args[0]=body, args[1]=data, args[2]=init.
	if err := requireConcreteArgs(reg, "fold", "concrete lists", args[0], args[1]); err != nil {
		return nil, err
	}
	dataList, _ := core.AsList(args[1])
	init := args[2]
	return doFold(reg, init, args[0], dataList)
}

// Fold result type is the stabilised accumulator: the body is
// analysed with (accumulator, element) carriers and iterated to a
// bounded fixed point (foldAccumFixedPoint) so a body that widens
// its accumulator types correctly. The join with the init covers the
// empty-list case (result IS the init).
func foldWithInitReturnsFn(args []core.Value, r *core.Registry) []core.Value {
	// A ReturnsFn reads its operands positionally, so a window shorter than
	// its signature (a failed dispatch's recovery, NUR332) is answered with
	// the dynamic Any, never indexed.
	if len(args) < 3 {
		return []core.Value{core.NewDynamicCarrier(core.TAny)}
	}
	acc, ok := foldAccumFixedPoint(r, args[0], args[2], check.ElementCarrierFromValue(args[1]))
	if !ok {
		return []core.Value{core.NewCarrier(core.TAny)}
	}
	return []core.Value{acc}
}

func foldNoInitHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	if err := requireConcreteArgs(reg, "fold", "concrete lists", args[0], args[1]); err != nil {
		return nil, err
	}
	dataList, _ := core.AsList(args[1])
	if dataList.Len() == 0 {
		return nil, reg.BoruError("fold_error", "fold: empty list with no initial value", "fold")
	}
	init := dataList.Get(0)
	// Create a sub-list from element 1 onwards
	rest := make([]core.Value, dataList.Len()-1)
	for i := 1; i < dataList.Len(); i++ {
		rest[i-1] = dataList.Get(i)
	}
	restList := core.NewReadList(rest)
	return doFold(reg, init, args[0], restList)
}

// No init — accumulator type and element type both come from the
// data list; same bounded fixed point as the init form.
func foldNoInitReturnsFn(args []core.Value, r *core.Registry) []core.Value {
	// A ReturnsFn reads its operands positionally, so a window shorter than
	// its signature (a failed dispatch's recovery, NUR332) is answered with
	// the dynamic Any, never indexed.
	if len(args) < 2 {
		return []core.Value{core.NewDynamicCarrier(core.TAny)}
	}
	// A statically-EMPTY collection with no initial value is fold's own
	// GUARANTEED runtime error (the accumulator has nothing to seed from) —
	// flag it here with the byte-identical runtime message. Before the
	// element carriers became join-aware these rows were flagged only
	// coincidentally (the strict-Any accumulator failed the body's
	// dispatch as a no_signature on the body word).
	// Routed through the stamping helper (NUR058): staticEmptyFoldDetail
	// fires only over an exactly-known (concrete, statically-empty)
	// collection, so the finding is a RuntimeMirror — the program compiles
	// and fold's own handler raises the byte-identical error — and the
	// dedupe absorbs re-analysis under repeated call shapes.
	if emptyDetail := staticEmptyFoldDetail(args[1]); emptyDetail != "" {
		core.CheckAddUniqueDiagnostic(r, "fold_error", emptyDetail, "fold", args[1].Pos())
		return []core.Value{core.NewCarrier(core.TAny)}
	}
	elemC := check.ElementCarrierFromValue(args[1])
	acc, ok := foldAccumFixedPoint(r, args[0], elemC, elemC)
	if !ok {
		return []core.Value{core.NewCarrier(core.TAny)}
	}
	return []core.Value{acc}
}

// staticEmptyFoldDetail returns the runtime error text a no-init fold raises
// over the given collection when it is STATICALLY empty, or "" when the
// collection is non-empty or its size is unknown (a carrier).
func staticEmptyFoldDetail(coll core.Value) string {
	if n, ok := check.StaticListLen(coll); ok && n == 0 {
		return "fold: empty list with no initial value"
	}
	if core.IsConcrete(&coll) && coll.Parent().ConformsTo(core.TMap) {
		if m, _ := core.AsMap(coll); m != nil && m.Len() == 0 {
			return "fold: empty map with no initial value"
		}
	}
	return ""
}

// rank2ElemCarrier is the per-step carrier a foldaxis body sees: the element
// carrier one rank BELOW a rank-2 data argument, joined over EVERY element of
// EVERY row. A lane is a row (axis 1) or a column (axis 0), so a step's
// (accumulator, element) can come from any row — reading one row, which the
// first-row `rank2ElemType` this replaces did, typed a body over
// `[[1 2] ["a" "b"]]` as Integer and BAKED that overload into the compiled
// body and, once the ReturnsFn analysed the body, into its consumers
// (measured 2026-09-02, found in review: `foldaxis 1 [add] …` answered
// `[3 0]` compiled against the interpreter's `[3 'ab']`). Rectangular means
// equal LENGTH, not equal type. The join is scan's own
// (ElementCarrierFromValue over the flattened elements): a mixed population
// is a strict Disjunct the body dispatch distributes per alternative, a
// uniform one its plain type. A data argument the check pass cannot open —
// non-concrete, a non-list row, or no element at all — is the gradual Any
// carrier: the honest answer when there is no element to take a type from.
func rank2ElemCarrier(data core.Value) core.Value {
	rows, err := core.AsList(data)
	if err != nil || !core.IsConcrete(&data) {
		return check.NewElementCarrier(core.TAny)
	}
	var elems []core.Value
	for i := 0; i < rows.Len(); i++ {
		row := rows.Get(i)
		if !row.Parent().ConformsTo(core.TList) || !core.IsConcrete(&row) {
			return check.NewElementCarrier(core.TAny)
		}
		rl, _ := core.AsList(row)
		elems = append(elems, rl.Elems()...)
	}
	if len(elems) == 0 {
		return check.NewElementCarrier(core.TAny)
	}
	return check.ElementCarrierFromValue(core.NewList(elems))
}

// foldaxisReturnsFn is fold's accumulator fixed point one rank down. Each
// lane seeds its accumulator from its own first element and folds the rest,
// so the body is analysed with (lane element, lane element) —
// rank2ElemCarrier for both, exactly the carriers the Callable's Inputs hand
// the compiled body — and the result is the list of per-lane accumulators,
// scan's list-of-accumulator shape. Analysing the body here, where the
// structural ReturnsPreserveListAt the word carried before never did, is
// what records the body's bind twins for the twin regime (NUR115's
// discharge; see the spec comment).
//
// A statically-EMPTY rank-2 list runs no lane and so no body — the handler
// answers `[]` — so, as scan does, the body is NOT analysed over it:
// analysing it would flag operand-starved words (`foldaxis 0 [add add] []`)
// that can never run, declining at check a program both engines answer `[]`
// (found in review, 2026-09-02). The bare List carrier is the sound answer.
func foldaxisReturnsFn(args []core.Value, r *core.Registry) []core.Value {
	if n, ok := check.StaticListLen(args[2]); ok && n == 0 {
		return []core.Value{core.NewCarrier(core.TList)}
	}
	// The empty-lane error, mirrored at check time exactly as fold's own
	// statically-empty no-init case is (staticEmptyFoldDetail, NUR058's
	// routing): a GUARANTEED runtime error over exactly-known operands, so
	// the finding is a RuntimeMirror — the program compiles and the handler
	// raises the byte-identical text — and the check-accuracy ratchet sees
	// the row flagged rather than pinned as a checker blind spot.
	if detail := staticEmptyLaneDetail(args); detail != "" {
		// A module-qualified call (ArrayUtil.foldaxis) reaches the ReturnsFn
		// through the module's fn wrapper, whose operands carry no source
		// position — the call site the checker exposed (CurCallPos) is the
		// honest location then, exactly as `make Array` reads it.
		pos := args[2].Pos()
		if pos.Row == 0 {
			pos = r.Check.CurCallPos
		}
		core.CheckAddUniqueDiagnostic(r, "foldaxis_error", detail, "foldaxis", pos)
		return []core.Value{core.NewCarrier(core.TList)}
	}
	elemC := rank2ElemCarrier(args[2])
	acc, ok := foldAccumFixedPoint(r, args[1], elemC, elemC)
	if !ok {
		return []core.Value{core.NewCarrier(core.TList)}
	}
	return []core.Value{core.CarrierTypedListOf(acc)}
}

// staticEmptyLaneDetail is the runtime error text foldaxis raises over a
// rank-2 literal whose rows are EMPTY when reduced along axis 1 — one row,
// zero columns, one empty lane with nothing to seed its accumulator — or ""
// when the shape is not exactly known (a non-concrete axis or data argument)
// or does not raise (axis 0 has no lane at all over such data: the result is
// `[]`). Only the FIRST row decides: the handler enforces rectangularity, so
// zero columns in row 0 is zero columns everywhere, and lane 0 is the row
// that raises.
func staticEmptyLaneDetail(args []core.Value) string {
	axis, err := args[0].AsConcreteInteger()
	if err != nil || axis != 1 {
		return ""
	}
	rows, err := core.AsList(args[2])
	if err != nil || !core.IsConcrete(&args[2]) || rows.Len() == 0 {
		return ""
	}
	if n, ok := check.StaticListLen(rows.Get(0)); ok && n == 0 {
		return "foldaxis: lane 0 is empty (no initial value)"
	}
	return ""
}

// doFold is the shared fold implementation used by both fold signatures:
// the accumulator threads through a tape loop (foldDriver, core loop.go).
func doFold(reg *core.Registry, acc core.Value, body core.Value, data core.ReadList) ([]core.Value, error) {
	return core.StartLoop(reg, "fold", &foldDriver{reg: reg, body: body, data: data, acc: acc})
}

// ---- scan ----

func scanHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	if err := requireConcreteArgs(reg, "scan", "concrete lists", args[0], args[1]); err != nil {
		return nil, err
	}
	dataList, _ := core.AsList(args[1])
	if dataList.Len() == 0 {
		return []core.Value{core.NewList(nil)}, nil
	}

	results := make([]core.Value, dataList.Len())
	acc := dataList.Get(0)
	results[0] = acc
	return core.StartLoop(reg, "scan", &scanDriver{reg: reg, body: args[0], data: dataList, acc: acc, results: results})
}

// scan returns the list of accumulator states, so its element type
// is the stabilised accumulator (same fixed point as fold).
func scanReturnsFn(args []core.Value, r *core.Registry) []core.Value {
	// A statically-empty collection runs the body ZERO times ("empty in,
	// empty out"), so the body never executes at runtime — analysing it here
	// would flag operand-starved words (`scan [add] []` reports no_signature on
	// `add` over the empty element type) that can never actually run. Skip the
	// body analysis and return an empty-list carrier. Sound: the runtime result
	// is the empty list, which a bare List carrier admits.
	if n, ok := check.StaticListLen(args[1]); ok && n == 0 {
		return []core.Value{core.NewCarrier(core.TList)}
	}
	elemC := check.ElementCarrierFromValue(args[1])
	acc, ok := foldAccumFixedPoint(r, args[0], elemC, elemC)
	if !ok {
		return []core.Value{core.NewCarrier(core.TList)}
	}
	return []core.Value{core.CarrierTypedListOf(acc)}
}

// ---- outer ----

func outerHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	if err := requireConcreteArgs(reg, "outer", "concrete lists", args[0], args[1], args[2]); err != nil {
		return nil, err
	}
	left, _ := core.AsList(args[1])
	right, _ := core.AsList(args[2])
	// The body sees (left[i], right[j]) on the stack, one tape region per
	// pair, row-major (outerDriver, core loop.go).
	return core.StartLoop(reg, "outer", newOuterDriver(reg, args[0], left, right))
}

func outerReturnsFn(args []core.Value, r *core.Registry) []core.Value {
	// A ReturnsFn reads its operands positionally, so a window shorter than
	// its signature (a failed dispatch's recovery, NUR332) is answered with
	// the dynamic Any, never indexed.
	if len(args) < 3 {
		return []core.Value{core.NewDynamicCarrier(core.TAny)}
	}
	stk := analyseHigherOrderBodyVals(r, args[0],
		check.ElementCarrierFromValue(args[1]), check.ElementCarrierFromValue(args[2]))
	// outer produces a 2D list: TList<TList<body-result>>.
	innerElem := core.TAny
	if len(stk) > 0 {
		innerElem = stk[len(stk)-1].Parent()
	}
	inner := core.NewCarrierTypedList(innerElem)
	return []core.Value{core.NewCarrierTypedListValue(inner)}
}

// ---- inner ----

func innerHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	if err := requireConcreteArgs(reg, "inner", "concrete lists", args[0], args[1], args[2], args[3]); err != nil {
		return nil, err
	}
	left, _ := core.AsList(args[2])
	right, _ := core.AsList(args[3])

	// 1D case: zip then fold
	if left.Len() > 0 && !left.Get(0).Parent().ConformsTo(core.TList) {
		if left.Len() != right.Len() {
			return nil, reg.BoruError("inner_error", "inner: vectors must have same length", "inner")
		}
		// Pair-op over each pair, then the agg-op fold over the pairs —
		// one tape loop in two phases (innerDriver, core loop.go).
		return core.StartLoop(reg, "inner", newInnerDriver1D(reg, args[0], args[1], left, right))
	}

	// 2D case: matrix inner product — left is a list of rows, right a list
	// of rows transposed to columns; each cell pairs then folds, through
	// the same driver, checking its dimensions as it is reached.
	return core.StartLoop(reg, "inner", newInnerDriver2D(reg, args[0], args[1], left, right))
}

func innerReturnsFn(args []core.Value, r *core.Registry) []core.Value {
	// A ReturnsFn reads its operands positionally, so a window shorter than
	// its signature (a failed dispatch's recovery, NUR332) is answered with
	// the dynamic Any, never indexed.
	if len(args) < 4 {
		return []core.Value{core.NewDynamicCarrier(core.TAny)}
	}
	// pair op consumes (left-elem, right-elem); agg consumes
	// (accumulator, pair-result). Without carrier list element
	// tracking we use the pair output as TAny for the agg input.
	analyseHigherOrderBodyVals(r, args[0],
		check.ElementCarrierFromValue(args[2]), check.ElementCarrierFromValue(args[3]))
	analyseHigherOrderBody(r, args[1], core.TAny, core.TAny)
	return []core.Value{core.NewCarrier(core.TList)}
}

// ---- compress ----

// compressHandler selects elements of data where the parallel mask is
// truthy. Like `replicate` with a boolean mask, but reads as a filter.
// Sig is [mask, data] (mask top-of-stack), matching replicate's
// counts-first order.
func compressHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	mask, err := requireListArg(r, args[0], "compress", "concrete mask list")
	if err != nil {
		return nil, err
	}
	data, err := requireListArg(r, args[1], "compress", "concrete data list")
	if err != nil {
		return nil, err
	}
	if mask.Len() != data.Len() {
		return nil, fmt.Errorf("compress: mask length %d does not match data length %d", mask.Len(), data.Len())
	}
	result := []core.Value{}
	for i := 0; i < mask.Len(); i++ {
		if core.CoerceBoolean(mask.Get(i)) {
			result = append(result, data.Get(i))
		}
	}
	// #4: compress is a mask-filtered subset — retain the data list's [:T] tag.
	return []core.Value{RetainElem(core.NewList(result), args[1])}, nil
}

// ---- eachrank ----

// eachrankHandler applies a code body to every cell at a given rank
// (nesting depth) of a nested list. Rank 0 targets each scalar leaf,
// rank 1 each innermost list, rank 2 each list-of-lists, and so on.
// Sig is [rank, body, data] — body is a quoted code list (NoEvalArgs).
func eachrankHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	depth, err := args[0].AsConcreteInteger()
	if err != nil {
		return nil, reg.BoruError("eachrank_error", "eachrank: rank must be an integer", "eachrank")
	}
	if depth < 0 {
		return nil, reg.BoruError("eachrank_error", fmt.Sprintf("eachrank: negative rank %d", depth), "eachrank")
	}
	if err := requireConcreteArgs(reg, "eachrank", "concrete body and data lists", args[1], args[2]); err != nil {
		return nil, err
	}
	// `rank` is the J-style CELL rank, measured from the leaves: 0 is
	// each scalar, 1 each innermost list, 2 each list-of-lists. Convert
	// it to a descent depth from the top by subtracting from the data's
	// total nesting depth.
	total, err := listDepth(args[2])
	if err != nil {
		return nil, err
	}
	// The rank is tested as the Integer it is: made an int first, one
	// past 2^31 would wrap where an int has 32 bits, and 2^32 would be
	// rank 0.
	if depth > int64(total) {
		return nil, reg.BoruError("eachrank_error", fmt.Sprintf("eachrank: rank %d exceeds data rank %d", depth, total), "eachrank")
	}
	descend := total - int(depth)
	// The walk runs as one tape loop over the cells at that depth, in
	// depth-first order, rebuilding the nesting around the bodies' tops
	// (eachrankDriver, core loop.go).
	return core.StartLoop(reg, "eachrank", &eachrankDriver{reg: reg, body: args[1], root: args[2], depth: descend})
}

// listDepth reports the nesting depth of v along its first-element
// spine: a scalar is 0, a flat list 1, a list of lists 2, and so on. Each
// step down is a level of the value, so the loop counts it
// (core/go/value_depth.go): past the bound — a flex list that holds itself
// first has no end — it is refused with eachrank's evaluation_limit.
func listDepth(v core.Value) (int, error) {
	var w valueWalk
	d := 0
	for v.Parent().ConformsTo(core.TList) && core.IsConcrete(&v) {
		if d > 0 && !w.Enter() {
			return 0, w.refused("eachrank")
		}
		list, _ := core.AsList(v)
		d++
		if list.Len() == 0 {
			break
		}
		v = list.Get(0)
	}
	return d, nil
}

// ---- foldaxis ----

// foldaxisHandler reduces a rank-2 list along one axis with a binary
// body. axis 0 folds down columns (result has one entry per column),
// axis 1 folds along rows (one entry per row). Sig is [axis, body,
// data] — body is a quoted code list (NoEvalArgs).
func foldaxisHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
	axis, err := args[0].AsConcreteInteger()
	if err != nil {
		return nil, reg.BoruError("foldaxis_error", "foldaxis: axis must be an integer", "foldaxis")
	}
	if axis != 0 && axis != 1 {
		return nil, reg.BoruError("foldaxis_error", fmt.Sprintf("foldaxis: axis must be 0 or 1, got %d", axis), "foldaxis")
	}
	if err := requireConcreteArgs(reg, "foldaxis", "concrete body and data lists", args[1], args[2]); err != nil {
		return nil, err
	}
	rows, _ := core.AsList(args[2])
	if rows.Len() == 0 {
		return []core.Value{core.NewList([]core.Value{})}, nil
	}
	// Validate a rectangular rank-2 list.
	if !rows.Get(0).Parent().ConformsTo(core.TList) || !core.IsConcrete(rows.Ref(0)) {
		return nil, reg.BoruError("foldaxis_error", "foldaxis: expected a rank-2 list", "foldaxis")
	}
	first, _ := core.AsList(rows.Get(0))
	cols := first.Len()
	for i := 1; i < rows.Len(); i++ {
		ri, _ := core.AsList(rows.Get(i))
		if !rows.Get(i).Parent().ConformsTo(core.TList) || !core.IsConcrete(rows.Ref(i)) || ri.Len() != cols {
			return nil, reg.BoruError("foldaxis_error", "foldaxis: expected a rectangular rank-2 list", "foldaxis")
		}
	}
	// axis 1 reduces each row directly; axis 0 reduces each column, i.e.
	// each row of the transpose.
	var lanes [][]core.Value
	if axis == 1 {
		lanes = make([][]core.Value, rows.Len())
		for i := 0; i < rows.Len(); i++ {
			ri, _ := core.AsList(rows.Get(i))
			lanes[i] = ri.Slice()
		}
	} else {
		lanes = transposeListOfLists(rows)
	}
	// Every lane reduces through fold's own step on one tape loop
	// (foldaxisDriver, core loop.go). A lane with no element has nothing to
	// seed its accumulator from — fold's own no-init rule (`fold: empty list
	// with no initial value`), raised as this word's error when the lane is
	// reached. `[[]]` reduced along axis 1 is the shape: one row, zero
	// columns, one empty lane. Indexing lane[0] here panicked before
	// (2026-09-02; panics are forbidden).
	return core.StartLoop(reg, "foldaxis", &foldaxisDriver{reg: reg, body: args[1], lanes: lanes, result: make([]core.Value, len(lanes))})
}

// transposeListOfLists transposes a list-of-lists, returning columns as [][]Value.
func transposeListOfLists(rows core.ReadList) [][]core.Value {
	if rows.Len() == 0 {
		return nil
	}
	firstRow, _ := core.AsList(rows.Get(0))
	cols := firstRow.Len()
	result := make([][]core.Value, cols)
	for j := 0; j < cols; j++ {
		result[j] = make([]core.Value, rows.Len())
	}
	for i := 0; i < rows.Len(); i++ {
		row, _ := core.AsList(rows.Get(i))
		for j := 0; j < cols && j < row.Len(); j++ {
			result[j][i] = row.Get(j)
		}
	}
	return result
}
