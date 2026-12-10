package pure

import (
	"fmt"
	"strconv"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// filter (the list set, list.go) keeps the elements of a list, or the
// entries of a map, that a predicate keeps, in three forms: a Function
// value called on each (filterHandler), a lens applied to each
// (filterReachHandler), and a quotation body run on each
// (filterBodyHandler, driven as a loop by filterDriver).

// filterReturnsFn narrows `filter` to its INPUT collection type: filtering
// keeps a SUBSET of the same shape, so a List stays a List of the same
// element type and a Map stays a Map. Without it filter declared no Returns
// and poisoned every result with dynamic(Any). The predicate body is compiled
// separately by the closure path (filter's declared Callable spec); this types only
// the result. A non-collection or computed receiver keeps dynamic(Any).
func filterReturnsFn(args []core.Value, _ *core.Registry) []core.Value {
	if len(args) < 2 {
		return []core.Value{core.NewDynamicCarrier(core.TAny)}
	}
	data := args[1]
	switch {
	case data.Parent().ConformsTo(core.TList):
		return []core.Value{core.NewCarrierTypedList(check.DataListElemTypeFromValue(data))}
	case data.Parent().ConformsTo(core.TMap):
		return []core.Value{core.NewCarrier(data.Parent())}
	default:
		return []core.Value{core.NewDynamicCarrier(core.TAny)}
	}
}

// filterHandler is the Function form of filter: the callback (args[0]), a
// Function VALUE, is called once per element and the elements it answers
// Boolean true for are kept. Over a LIST it receives a {key, value} pair Map
// — key the element's index as a String, value the element — so a predicate
// reads the element via `.value`: `filter ([p:Any] => [p.value gt 3]) xs`.
// Over a MAP it receives a KeyVal {k v i n} (read the value via `.v`) and the
// result keeps the map shape — see filterMapFunction. Over a class or
// Resource instance it receives a pair for each field, in the fields' own
// order, and answers the List of the values it keeps; over any other value,
// the empty List. (The callback's parameter must be typed — a bare `[p]`
// parses as a type name.)
//
// An element is handed to the callback, and kept, as a new List holds it:
// itself, or its plain snapshot when there is flex inside
// (core.AdoptIntoNode) — read for every element before the first call, so
// an element nested past the depth bound is refused before any callback
// runs. A result that is not a Boolean drops the element; the first call
// that fails ends the filter with its error.
func filterHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	cb := newFilterCallback(args[0])
	data := args[1]

	// Map input: hand the callback a KeyVal {k v i n} and keep the map shape,
	// consistent with filter's quotation and lens forms. (List input keeps the
	// {key, value} pair with an index key, below.)
	if data.Parent().ConformsTo(core.TMap) && core.IsConcrete(&data) {
		return filterMapFunction(cb, data, r)
	}

	var keys []string
	var vals []core.Value
	switch {
	case data.Parent().ConformsTo(core.TList) && core.IsConcrete(&data):
		list, _ := core.AsList(data)
		vals = list.Elems()
		keys = make([]string, len(vals))
		for i := range vals {
			keys[i] = strconv.Itoa(i)
		}
	case core.IsFlatInstance(data):
		fields, _ := core.FlatInstanceFields(data)
		keys = fields.Keys()
		for _, k := range keys {
			v, _ := fields.Get(k)
			vals = append(vals, v)
		}
	}

	nodes := make([]core.Value, len(vals))
	for i, v := range vals {
		node, err := core.AdoptIntoNode(v)
		if err != nil {
			return nil, CopyRefusal(r, err, "filter_error", "filter")
		}
		nodes[i] = node
	}

	out := make([]core.Value, 0, len(nodes))
	for i, node := range nodes {
		item := core.NewOrderedMap()
		item.Set("key", core.NewString(keys[i]))
		item.Set("value", node)
		res, err := runFilterCallback(r, cb, []core.Value{core.NewMap(item)})
		if err != nil {
			return nil, WordErr("filter: callback error", err)
		}
		if len(res) > 0 && res[0].Parent().ConformsTo(core.TBoolean) {
			if keep, _ := core.AsBoolean(res[0]); keep {
				out = append(out, node)
			}
		}
	}
	// #4 (round 3): filter keeps a subset of the elements — retain the
	// source list's [:T] tag so downstream reads/writes stay enforced.
	return []core.Value{RetainElem(core.NewList(out), data)}, nil
}

// filterMapFunction is the Function form of filter over a map: it calls the
// callback once per entry with a KeyVal {k v i n}, keeping the entries whose
// result is Boolean true and returning a Map (shape-preserving, like the
// quotation and lens forms). A non-Boolean result is a loud error, matching the
// quotation map form rather than dropping silently.
func filterMapFunction(cb filterCallback, mapVal core.Value, r *core.Registry) ([]core.Value, error) {
	data, _ := core.AsMap(mapVal)
	keys := data.Keys()
	n := int64(len(keys))
	out := core.NewOrderedMap()
	for idx, k := range keys {
		v, _ := data.Get(k)
		cbArgs := []core.Value{core.NewKeyVal(k, v, int64(idx), n)}
		res, err := runFilterCallback(r, cb, cbArgs)
		if err != nil {
			return nil, core.Attribute(err, fmt.Sprintf("filter: key %q", k))
		}
		if len(res) == 0 {
			return nil, r.BoruError("filter_error", fmt.Sprintf("filter: key %q: predicate produced no result", k), "filter")
		}
		top := res[len(res)-1]
		if !top.Parent().ConformsTo(core.TBoolean) || !core.IsConcrete(&top) {
			return nil, r.BoruError("filter_error", fmt.Sprintf("filter: key %q: predicate must produce a Boolean, got %s", k, top.Parent().Name()), "filter")
		}
		if b, _ := core.AsBoolean(top); b {
			out.Set(k, v)
		}
	}
	// #4 (round 3): filter (Function map form) keeps a subset of entries —
	// retain the source map's {:T} tag.
	return []core.Value{RetainElem(core.NewMap(out), mapVal)}, nil
}

// filterCallback is filter's Function-form callback, prepared ONCE per
// dispatch.
type filterCallback struct {
	val core.Value
}

func newFilterCallback(cb core.Value) filterCallback {
	return filterCallback{val: cb}
}

// runFilterCallback invokes filter's Function-form callback once for one entry,
// returning its result stack. The lambda matches a signature and runs through
// InvokeCallbackFn on the fn's DEFINING registry, so a predicate written in
// another module resolves its free words there
// (design/FUNCTION-VALUE-SCOPE.0.md). It consumes cbArgs and yields a Boolean
// predicate result.
func runFilterCallback(r *core.Registry, fc filterCallback, cbArgs []core.Value) ([]core.Value, error) {
	cb := fc.val
	sig, err := core.MatchFnSigStrict(cb, cbArgs, "filter")
	if err != nil {
		return nil, err
	}
	if sig == nil {
		// A BoruError, not a bare fmt.Errorf (NUR164).
		return nil, r.BoruError("signature_error", "filter: no matching callback signature", "filter")
	}
	fnDef, _ := cb.Data().(*core.FnDefInfo) // read, never written: the payload itself
	return core.InvokeCallbackFn(r, fnDef, sig, cbArgs)
}

// filterBodyHandler is the quotation form of filter: `filter [body] xs`
// runs the quoted body once per element — the element is pushed first,
// then the body tokens, exactly as each/fold run their bodies — and keeps
// the elements whose body result is Boolean true. Unlike the Function
// form there is no {key, value} wrapper: the body sees the element
// directly, so `filter [2 gt] [1 2 3 4]` keeps the elements greater
// than 2. A body result that is not a Boolean is a loud error rather
// than a silent drop (voxgig DX report T9.2 — silent failures are the
// expensive ones). Lists filter to lists; maps filter to maps by value
// (matching the Reach form, filterReachHandler).
func filterBodyHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if !core.IsConcrete(&args[0]) {
		return nil, r.BoruError("filter_error", "filter: expected a concrete body list", "filter")
	}
	// One tape loop over the elements (the entries), the body's Boolean
	// top deciding each (filterDriver, core loop.go); under the VM the
	// driver runs from Go over the compiled closure.
	switch {
	case args[1].Parent().ConformsTo(core.TList) && core.IsConcrete(&args[1]):
		data, _ := core.AsList(args[1])
		return core.StartLoop(r, "filter", &filterDriver{reg: r, body: args[0], src: args[1], list: data, out: make([]core.Value, 0, data.Len())})
	case args[1].Parent().ConformsTo(core.TMap) && core.IsConcrete(&args[1]):
		data, _ := core.AsMap(args[1])
		return core.StartLoop(r, "filter", &filterDriver{reg: r, body: args[0], src: args[1], data: data, keys: data.Keys(), outMap: core.NewOrderedMap()})
	default:
		return nil, r.BoruError("filter_error", "filter: quotation form expects a concrete list or map", "filter")
	}
}

// filterReachHandler is the lens form of filter: it keeps the elements of a
// list (or the values of a map) for which the receiverless Reach (args[0])
// applies to Boolean true. Unlike the Function form, the reach reads the
// element directly — `filter $.active xs` keeps each x where x.active is true.
func filterReachHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	info, err := core.AsReach(&args[0])
	if err != nil {
		return nil, fmt.Errorf("filter: %w", err)
	}
	keep := func(elem core.Value) (bool, error) {
		res, err := core.ApplyReach(r, info, elem)
		if err != nil {
			return false, err
		}
		if res.Parent().ConformsTo(core.TBoolean) {
			b, _ := core.AsBoolean(res)
			return b, nil
		}
		return false, nil
	}

	switch {
	case args[1].Parent().ConformsTo(core.TList) && core.IsConcrete(&args[1]):
		data, _ := core.AsList(args[1])
		out := make([]core.Value, 0, data.Len())
		for i := 0; i < data.Len(); i++ {
			elem := data.Get(i)
			ok, err := keep(elem)
			if err != nil {
				return nil, core.Attribute(err, fmt.Sprintf("filter: element %d", i))
			}
			if ok {
				out = append(out, elem)
			}
		}
		// #4 (round 3): filter (lens list form) — retain the source [:T] tag.
		return []core.Value{RetainElem(core.NewList(out), args[1])}, nil
	case args[1].Parent().ConformsTo(core.TMap) && core.IsConcrete(&args[1]):
		data, _ := core.AsMap(args[1])
		out := core.NewOrderedMap()
		for _, k := range data.Keys() {
			v, _ := data.Get(k)
			ok, err := keep(v)
			if err != nil {
				return nil, core.Attribute(err, fmt.Sprintf("filter: key %q", k))
			}
			if ok {
				out.Set(k, v)
			}
		}
		// #4 (round 3): filter (lens map form) — retain the source {:T} tag.
		return []core.Value{RetainElem(core.NewMap(out), args[1])}, nil
	default:
		return nil, r.BoruError("filter_error", "filter: lens form expects a concrete list or map", "filter")
	}
}

// filter's quotation form is a LoopDriver, as the collection words' are
// (loop_drivers.go): filterBodyHandler builds the driver and exits through
// StartLoop, and the engine drives it on the tape (core loop.go) — or,
// under the VM, DriveLoop drives the same driver from Go.

// filterDriver keeps the elements of a list (the entries of a map) whose
// body result is Boolean true; any other result is a loud error.
type filterDriver struct {
	reg    *core.Registry
	body   core.Value
	src    core.Value
	list   core.ReadList
	data   core.ReadMap
	keys   []string
	out    []core.Value
	outMap *core.OrderedMap
	in     [1]core.Value
	cur    int
}

func (d *filterDriver) isMap() bool { return d.outMap != nil }

func (d *filterDriver) size() int {
	if d.isMap() {
		return len(d.keys)
	}
	return d.list.Len()
}

func (d *filterDriver) label(it int) string {
	if d.isMap() {
		return fmt.Sprintf("key %q", d.keys[it])
	}
	return fmt.Sprintf("element %d", it)
}

func (d *filterDriver) elem(it int) core.Value {
	if d.isMap() {
		v, _ := d.data.Get(d.keys[it])
		return v
	}
	return d.list.Get(it)
}

func (d *filterDriver) Next(it int) ([]core.Value, core.Value, bool, error) {
	if it >= d.size() {
		return nil, core.Value{}, false, nil
	}
	d.cur = it
	d.in[0] = d.elem(it)
	return d.in[:], d.body, true, nil
}

func (d *filterDriver) Collect(it int, res []core.Value) error {
	label := d.label(it)
	if len(res) == 0 {
		return d.reg.BoruError("filter_error", fmt.Sprintf("filter: %s: body produced no result", label), "filter")
	}
	top := res[len(res)-1]
	if !top.Parent().ConformsTo(core.TBoolean) || !core.IsConcrete(&top) {
		return d.reg.BoruError("filter_error", fmt.Sprintf("filter: %s: body must produce a Boolean, got %s", label, top.Parent().Name()), "filter")
	}
	if b, _ := core.AsBoolean(top); b {
		if d.isMap() {
			d.outMap.Set(d.keys[it], d.elem(it))
		} else {
			d.out = append(d.out, d.elem(it))
		}
	}
	return nil
}

func (d *filterDriver) Finish() ([]core.Value, error) {
	// #4 (round 3): filter keeps a subset of unchanged elements — retain
	// the source's [:T] / {:T} tag.
	if d.isMap() {
		return []core.Value{RetainElem(core.NewMap(d.outMap), d.src)}, nil
	}
	return []core.Value{RetainElem(core.NewList(d.out), d.src)}, nil
}

func (d *filterDriver) Describe() string {
	return fmt.Sprintf("filter %d/%d", d.cur+1, d.size())
}

func (d *filterDriver) WrapError(it int, err error) error {
	return core.Attribute(err, "filter: "+d.label(it))
}
