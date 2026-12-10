package pure

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	core "github.com/boru-lang/boru/core/go"
)

// The list words (InstallList, the set pure/list): slice (a substring by
// character, or a sublist), stack (the top values of the stack collected
// into a list), size (a value's natural size), flatten (the lists inside a
// list spliced into it), filter (the elements a predicate keeps, filter.go),
// join (the texts in a list joined into a string), and push, pop, unshift
// and shift (a list grown or shrunk at either end: a new List from a List,
// a FlexList in place, listops.go). They work on the values they are given:
// nothing they answer has been through Go data and back.
var listNatives = []core.NativeFunc{
	sliceNative(),

	{
		Name: "stack",

		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TInteger},
			Impl:       core.Go(stackCollectHandler, core.FullStack(), core.CheckFullStack(stackCollectCheckFullStackFn)),
			BarrierPos: 0,
		}},
	},

	{
		Name: "size",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TAny}, Impl: core.Go(sizeHandler), ReturnsFn: sizeReturns, BarrierPos: -1, Returns: []*core.Type{core.TInteger}},
		},
	},

	{
		Name: "flatten",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TInteger, core.TList}, Impl: core.Go(flattenDepthHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
			{Args: []*core.Type{core.TList}, Impl: core.Go(flattenDefaultHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
		},
	},

	{
		Name: "filter",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TFunction, core.TAny}, Impl: core.Go(filterHandler), ReturnsFn: filterReturnsFn, BarrierPos: -1},
			// Lens form: `filter $.active xs` keeps the elements whose reach
			// applies to a truthy value (the reach reads the ELEMENT, not the
			// {key,value} wrapper the Function form receives).
			{Args: []*core.Type{core.TReach, core.TAny}, Impl: core.Go(filterReachHandler), ReturnsFn: filterReturnsFn, BarrierPos: -1},
			// Quotation form: `filter [body] xs` runs the quoted body once
			// per element (element pushed first, like each/fold) and keeps
			// the elements whose body result is Boolean true.
			{Args: []*core.Type{core.TList, core.TAny}, NoEvalArgs: map[int]bool{0: true}, Impl: core.Go(filterBodyHandler), ReturnsFn: filterReturnsFn, BarrierPos: -1},
		},
	},

	{
		Name: "join",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TString, core.TList}, Impl: core.Go(joinSepHandler), Returns: []*core.Type{core.TString}, BarrierPos: -1},
			{Args: []*core.Type{core.TList}, Impl: core.Go(joinDefaultHandler), Returns: []*core.Type{core.TString}, BarrierPos: -1},
		},
	},

	// push, pop, unshift and shift each carry a FlexList signature beside
	// the List one. The FlexList signature is the more specific (a deeper
	// rank), so it wins for a flex list and changes it IN PLACE, answering
	// the same node (pop and shift the removed element on top as well); a
	// List keeps the immutable copy (listops.go).
	{
		Name: "push",

		Signatures: []core.Signature{
			// CompileStoresFn: push STORES its operand and never steps it —
			// the rule is stated once, at `set` (pure/go/storage.go).
			{Args: []*core.Type{core.TAny, core.TFlexList}, Impl: core.Go(pushFlexHandler), Returns: []*core.Type{core.TFlexList}, ReturnsFn: FlexGrowReturns("push"), BarrierPos: -1},
			// Returns a List (was undeclared → Any, which widened a fold/scan
			// accumulator to Any on the second round and then wrongly rejected the
			// next `push` — `[] fold [push] xs`). Mirrors unshift's List overload.
			{Args: []*core.Type{core.TAny, core.TList}, Impl: core.Go(pushHandler), Returns: []*core.Type{core.TList}, ReturnsFn: plainListGrowReturns("push"), BarrierPos: -1},
		},
	},
	{
		Name: "pop",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TFlexList}, Impl: core.Go(popFlexHandler), Returns: []*core.Type{core.TFlexList, core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TList}, Impl: core.Go(popHandler), Returns: []*core.Type{core.TList, core.TAny}, ReturnsFn: listEdgeElemReturns(true), BarrierPos: -1},
		},
	},
	{
		Name: "unshift",

		Signatures: []core.Signature{
			// CompileStoresFn: unshift STORES its operand — the rule at `set`.
			{Args: []*core.Type{core.TAny, core.TFlexList}, Impl: core.Go(unshiftFlexHandler), Returns: []*core.Type{core.TFlexList}, ReturnsFn: FlexGrowReturns("unshift"), BarrierPos: -1},
			{Args: []*core.Type{core.TAny, core.TList}, Impl: core.Go(unshiftHandler), Returns: []*core.Type{core.TList}, ReturnsFn: plainListGrowReturns("unshift"), BarrierPos: -1},
		},
	},
	{
		Name: "shift",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TFlexList}, Impl: core.Go(shiftFlexHandler), Returns: []*core.Type{core.TFlexList, core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TList}, Impl: core.Go(shiftHandler), Returns: []*core.Type{core.TList, core.TAny}, ReturnsFn: listEdgeElemReturns(false), BarrierPos: -1},
		},
	},
}

// ---- slice ----

// sliceNative builds slice: a substring by character, or a sublist, each in
// three forms — `slice start end data`, `slice start data` (to the end) and
// `slice data` (the whole of it, as a new value).
func sliceNative() core.NativeFunc {
	return core.NativeFunc{
		Name: "slice",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TInteger, core.TInteger, core.TString}, Impl: core.Go(sliceStartEndHandler), Returns: []*core.Type{core.TString}, BarrierPos: -1},
			{Args: []*core.Type{core.TInteger, core.TInteger, core.TList}, Impl: core.Go(sliceStartEndHandler), Returns: []*core.Type{core.TList}, ReturnsFn: sliceListReturns(2), BarrierPos: -1},
			{Args: []*core.Type{core.TInteger, core.TString}, Impl: core.Go(sliceStartHandler), Returns: []*core.Type{core.TString}, BarrierPos: -1},
			{Args: []*core.Type{core.TInteger, core.TList}, Impl: core.Go(sliceStartHandler), Returns: []*core.Type{core.TList}, ReturnsFn: sliceListReturns(1), BarrierPos: -1},
			{Args: []*core.Type{core.TString}, Impl: core.Go(sliceAllHandler), Returns: []*core.Type{core.TString}, BarrierPos: -1},
			{Args: []*core.Type{core.TList}, Impl: core.Go(sliceAllHandler), Returns: []*core.Type{core.TList}, ReturnsFn: sliceListReturns(0), BarrierPos: -1},
		},
	}
}

// sliceStartEndHandler is `slice start end data`.
func sliceStartEndHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	start, _ := args[0].AsConcreteInteger()
	end, _ := args[1].AsConcreteInteger()
	return []core.Value{sliceOf(args[2], start, &end)}, nil
}

// sliceStartHandler is `slice start data`: from start to the end.
func sliceStartHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	start, _ := args[0].AsConcreteInteger()
	return []core.Value{sliceOf(args[1], start, nil)}, nil
}

// sliceAllHandler is `slice data`: the whole of it, as a new value.
func sliceAllHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{sliceOf(args[0], 0, nil)}, nil
}

// sliceOf is the part of a String or a List that start and end pick
// (sliceRange). A String is sliced by character — the one unit every
// string word counts in (NUR007) — and a List by element, the elements
// kept as they are, under the List's element tag (RetainElem).
func sliceOf(v core.Value, start int64, end *int64) core.Value {
	if v.Parent().ConformsTo(core.TString) {
		s, _ := v.AsConcreteString()
		r := []rune(s)
		lo, hi := sliceRange(int64(len(r)), start, end)
		return core.NewString(string(r[lo:hi]))
	}
	list, _ := core.AsList(v)
	elems := list.Elems()
	lo, hi := sliceRange(int64(len(elems)), start, end)
	out := make([]core.Value, hi-lo)
	copy(out, elems[lo:hi])
	return RetainElem(core.NewList(out), v)
}

// sliceRange is the part [lo, hi) of a value of length n that slice's start
// and end pick. A negative start drops that many from the end, whatever end
// says: `slice -2 xs` is all of xs but its last two elements. Otherwise the
// part runs from start to end, or to the end of the value when there is no
// end, and a negative end counts back from the end. Both are held to the
// value, and a part that would end before it starts is empty. The
// arithmetic is the Integers' own, in int64, so slice answers the same on
// every platform: no count is narrowed to a Go int.
func sliceRange(n, start int64, end *int64) (lo, hi int64) {
	hi = n
	switch {
	case start < 0:
		hi = max(n+start, 0)
		start = 0
	case end != nil:
		hi = *end
		if hi < 0 {
			hi = max(n+hi, 0)
		}
		hi = min(hi, n)
	}
	lo = min(start, n)
	if lo > hi {
		return 0, 0
	}
	return lo, hi
}

// sliceListReturns is the check-mode residual for a LIST slice overload (data
// arg at index dataIdx): slice is a subset that preserves element types, so the
// residual is a both-fields typed-list carrier retaining the source [:T] tag —
// so `((slice xs) set 0 "bad")` for xs:[:Integer] is diagnosed at check, like
// reverse/take/shed (#10, Codex round 10). Only wired on the TList overloads
// (the TString overloads return a string with no element tag).
func sliceListReturns(dataIdx int) func([]core.Value, *core.Registry) []core.Value {
	return func(args []core.Value, _ *core.Registry) []core.Value {
		res := core.NewCarrier(core.TList)
		if dataIdx < len(args) {
			res = TypedListResidual(args[dataIdx])
		}
		return []core.Value{res}
	}
}

// ---- stack ----

// stackCollectHandler runs at execution time: it answers the whole stack
// as it is, with a list of copies of its top N values on top. N is tested
// as the Integer it is, so a count past a 32-bit int is out of range there
// as everywhere.
func stackCollectHandler(args []core.Value, _ map[string]core.Value, stack []core.Value, _ *core.Registry) ([]core.Value, error) {
	n, _ := args[0].AsConcreteInteger()
	if n < 0 || n > int64(len(stack)) {
		return nil, fmt.Errorf("stack: count %d out of range (stack depth %d)", n, len(stack))
	}
	items := make([]core.Value, n)
	copy(items, stack[len(stack)-int(n):])
	return append(stack, core.NewList(items)), nil
}

// stackCollectCheckFullStackFn is the check-mode model for `stack N`:
// we don't know N statically, so produce a typed-list carrier whose
// element type joins all preserved stack carriers, leaving the original
// stack intact below it.
func stackCollectCheckFullStackFn(_ []core.Value, stack []core.Value, _ *core.Registry) []core.Value {
	elem := core.TAny
	if len(stack) > 0 {
		elem = stack[0].Parent()
		for i := 1; i < len(stack); i++ {
			elem = core.CommonAncestorType(elem, stack[i].Parent())
		}
	}
	return append(append([]core.Value(nil), stack...), core.NewCarrierTypedList(elem))
}

// ---- size ----

// sizeHandler reports the natural size of any value through the kernel's
// Sizer behaviour — see core.SizeOf for the per-type rules.
func sizeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewInteger(core.SizeOf(args[0]))}, nil
}

// sizeReturns folds `size` over a CONCRETE list or map to its statically-known
// element count — the same value SizeOf computes at run time, but available to
// the checker so a downstream `for (xs size) [...]` sees a concrete count
// (enabling zero-count loop pruning when the collection is statically empty —
// module-test:38's `for (subs size)` over `subs: []`). A non-concrete receiver,
// or a non-list/map shape whose size depends on runtime content, keeps the
// declared Integer carrier so nothing is baked unsoundly. Strings keep the
// carrier: their `size` is the rune count, faithful to fold, but the loop-prune
// use only needs containers, and a static string fold has no consumer here.
func sizeReturns(args []core.Value, _ *core.Registry) []core.Value {
	carrier := []core.Value{core.NewCarrier(core.TInteger)}
	if len(args) != 1 {
		return carrier
	}
	v := args[0]
	if !core.IsConcrete(&v) {
		return carrier
	}
	// The fold below assumes SizeOf answers with the PHYSICAL element
	// count — true only when the Sizer that owns the dispatch is the
	// kernel family node's. A user type in the chain (a refinement with
	// `behave size` installed) answers with its own body, so folding
	// the container length would make the checker model a size the
	// runtime never reports (and prune loops that actually run).
	if owner := core.SizeOwner(v.Parent()); owner != nil && owner.Origin() != core.OriginBuiltin {
		return carrier
	}
	switch {
	case v.Parent().ConformsTo(core.TList):
		if lst, err := core.AsList(v); err == nil && !lst.IsNil() {
			return []core.Value{core.NewInteger(int64(lst.Len()))}
		}
	case v.Parent().ConformsTo(core.TMap):
		if m, err := core.AsMap(v); err == nil && m != nil {
			return []core.Value{core.NewInteger(int64(m.Len()))}
		}
	}
	return carrier
}

// ---- flatten ----

// flattenDefaultHandler is `flatten list`: one level of nesting removed.
func flattenDefaultHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return flatten(r, args[0], 1)
}

// flattenDepthHandler is `flatten depth list`: depth levels of nesting
// removed, and every level for a negative depth (canonically -1) — the
// deep flatten, which is this word's and no array-module word's (ADR-001).
func flattenDepthHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	depth, err := args[0].AsConcreteInteger()
	if err != nil {
		return nil, r.BoruError("flatten_error", "flatten: depth: "+err.Error(), "flatten")
	}
	return flatten(r, args[1], depth)
}

// flatten is a new List of list's elements with each list among them
// replaced by its own elements, down to depth levels — every level when
// depth is negative. A FlexList among them is a list like any other. An
// element is kept as the value it is: one with flex inside as its plain
// snapshot (core.AdoptIntoNode), as the immutable column of push keeps it,
// and anything else untouched — a Float stays a Float, an Atom an Atom, a
// map keeps its key order. The lists it splices are counted as the levels
// of a walk, the list's own first: a list nested past the depth bound that
// it would splice to the bottom is refused with evaluation_limit, as every
// walk refuses one, and so is an element it keeps that is nested past the
// bound, as push refuses its operand.
func flatten(r *core.Registry, list core.Value, depth int64) ([]core.Value, error) {
	if depth < 0 {
		depth = math.MaxInt64
	}
	var w valueWalk
	out, err := w.spliceLists(make([]core.Value, 0), list, depth)
	if err != nil {
		return nil, CopyRefusal(r, err, "flatten_error", "flatten")
	}
	return []core.Value{core.NewList(out)}, nil
}

// spliceLists appends list's elements to out, a level of the walk's count,
// each list among them spliced in as its own elements while depth lasts
// (flatten).
func (w *valueWalk) spliceLists(out []core.Value, list core.Value, depth int64) ([]core.Value, error) {
	if !w.Enter() {
		return nil, w.refused("flatten")
	}
	defer w.Leave()
	l, _ := core.AsList(list)
	for i := 0; i < l.Len(); i++ {
		elem := l.Get(i)
		if depth > 0 && core.IsConcrete(&elem) && elem.Parent().ConformsTo(core.TList) {
			var err error
			if out, err = w.spliceLists(out, elem, depth-1); err != nil {
				return nil, err
			}
			continue
		}
		node, err := core.AdoptIntoNode(elem)
		if err != nil {
			return nil, err
		}
		out = append(out, node)
	}
	return out, nil
}

// ---- join ----

// joinDefaultHandler is `join list`, joined with a comma.
func joinDefaultHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return join(r, args[0], ",")
}

// joinSepHandler is `join sep list`.
func joinSepHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	sep, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("join_error", "join: separator: "+err.Error(), "join")
	}
	return join(r, args[1], sep)
}

// join is the texts of list's elements (joinText) that are not empty,
// joined with sep. With a separator of one character, the parts are
// merged where they meet (mergePart): `join "/" ["a/" "/b"]` is "a/b".
// What a text is, and the merging, are the rules join has had since it was
// built on voxgig/struct's Join, kept as that Join meant them: a run of the
// separator inside a part becomes one however close it is to another, and
// a "$" separator is a character like any other. A List with no elements
// to read, the typed empty list `[:String]`, joins to the empty string; a
// value that is no List at all is refused.
func join(r *core.Registry, list core.Value, sep string) ([]core.Value, error) {
	l, err := core.AsList(list)
	if err != nil && !list.Parent().ConformsTo(core.TList) {
		return nil, r.BoruError("join_error", "join: expected list, got the type "+list.Parent().Name(), "join")
	}
	var w valueWalk
	parts := make([]string, 0, l.Len())
	for i := 0; i < l.Len(); i++ {
		var s string
		if w.Enter() {
			s = w.joinText(l.Get(i))
			w.Leave()
		}
		if err := w.refused("join"); err != nil {
			return nil, err
		}
		if s != "" {
			parts = append(parts, s)
		}
	}
	if len(sep) == 1 && sep[0] < utf8.RuneSelf {
		merged := parts[:0]
		for i, s := range parts {
			if s = mergePart(s, sep[0], i == 0); s != "" {
				merged = append(merged, s)
			}
		}
		parts = merged
	}
	return []core.Value{core.NewString(strings.Join(parts, sep))}, nil
}

// joinText is the text join takes from an element: a String's own, an
// Atom's name, and the print of a value with no data of its own to read —
// a function, Bytes, a Store, a map with no entries to read (a record
// type's descriptor) — on the walk's count (core.ValueWalk.Text). A number,
// a Boolean, None, a List, a Map, an instance and a value that is not
// concrete give none: "". These are the texts the conversion to Go data
// that join was first built on gave, and the ones a program has had.
func (w *valueWalk) joinText(v core.Value) string {
	if !core.IsConcrete(&v) {
		return ""
	}
	p := v.Parent()
	switch {
	case p.ConformsTo(core.TInteger):
		return ""
	case p.ConformsTo(core.TFloat):
		// A Float with a payload no concrete read takes (a dependent
		// scalar's) prints.
		if _, err := v.AsConcreteFloat(); err == nil {
			return ""
		}
	case p.ConformsTo(core.TString):
		s, _ := core.AsString(v)
		return s
	case p.ConformsTo(core.TBoolean):
		return ""
	case p.Equal(core.TAtom):
		a, _ := core.AsAtom(v)
		return a
	case p.Equal(core.TNone):
		return ""
	case p.ConformsTo(core.TMap):
		if m, _ := core.AsMap(v); m != nil {
			return ""
		}
	case p.ConformsTo(core.TList), core.IsFlatInstance(v):
		return ""
	}
	return w.Text(v)
}

// mergePart is one part of a join with the one-character separator c,
// merged where it meets the others: its trailing run of c dropped, its
// leading run dropped unless it is the first part, and each run of c
// inside it made one c.
func mergePart(s string, c byte, first bool) string {
	end := len(s)
	for end > 0 && s[end-1] == c {
		end--
	}
	start := 0
	for start < end && s[start] == c {
		start++
	}
	var b strings.Builder
	if first {
		b.WriteString(s[:start])
	}
	run := false
	for i := start; i < end; i++ {
		if s[i] == c {
			run = true
			continue
		}
		if run {
			b.WriteByte(c)
			run = false
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
