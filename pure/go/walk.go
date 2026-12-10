package pure

import (
	"strconv"

	core "github.com/boru-lang/boru/core/go"
)

// The core `walk` word — a generic, iterative, visit-only traversal of ANY
// boru data structure.
//
//	walk <options> <data> <descend> [<ascend>]
//
// It descends into lists, maps, XML, and every Ideal value (objects, arrays,
// stores, tables, errors, and user-defined `def` types) via the kernel's
// IdealConverter projection — so user-defined structures traverse with no
// per-type code. The two hooks fire on EVERY node (root, containers, and leaf
// scalars): `descend` in pre-order, `ascend` in post-order. Each hook receives
// one map `{key value path parent depth}`; the root has key=None, path="",
// parent=None, depth=0.
//
// walk is VISIT-ONLY: hooks run for their side effects (e.g. accumulating into
// a captured FlexList), their results are ignored, and walk returns its input
// `data` unchanged so it composes in a pipeline.
//
// The traversal is iterative — an explicit enter/exit stack for depth-first
// (pre + post order) and a FIFO queue for breadth-first (level-order descent,
// ascent replayed in reverse visitation order). There is no recursion, and no
// cycle guard; what bounds it is the depth count every walk of a value takes
// (value_depth.go). Before a hook runs, walk reads the value's containers to
// their end on a count (walkFits) and refuses a value nested past the bound
// — a flex container that holds itself has no end — with its
// evaluation_limit: a walk that stopped there would have run its hooks on
// part of the value, and a breadth-first walk of a map that holds itself
// twice doubles its queue at every level, long before any level is past the
// bound. The traversal counts the levels it reaches as well, for a hook that
// makes the value deeper while it is walked.
//
// This is distinct from `StructUtil.walk` (lang's walk.go), the recursive,
// transform-shaped voxgig-struct word reached only as the qualified module
// export. walk is the set pure/walk (InstallWalk). The hook slots are Any,
// so a quotation `[...]` (passed raw, NoEvalArgs) and a lambda `(m => …)`
// both match; the handler classifies them.

var walkNatives = []core.NativeFunc{
	{
		Name: "walk",

		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TMap, core.TAny, core.TAny, core.TAny},
				NoEvalArgs: map[int]bool{2: true, 3: true},
				Impl:       core.Go(walkCoreHandler),
				// Visit-only: walk returns its input data (arg 1) unchanged,
				// so the result carries the data's exact provenance/type.
				ReturnsFn: core.ReturnsIdentity(1), BarrierPos: -1,
			},
			{
				Args:       []*core.Type{core.TMap, core.TAny, core.TAny},
				NoEvalArgs: map[int]bool{2: true},
				Impl:       core.Go(walkCoreHandler),
				ReturnsFn:  core.ReturnsIdentity(1), BarrierPos: -1,
			},
		},
	},
}

// walkFrame is one traversal node plus its hook-payload metadata. The `exit`
// flag drives the two-state depth-first stack (enter = pre-order descend, exit
// = post-order ascend). The key is a string + presence flag (pointer-free, so
// frames copy cleanly and never alias a loop variable).
type walkFrame struct {
	node      core.Value
	keyStr    string
	hasKey    bool
	path      string
	parent    core.Value
	hasParent bool
	depth     int64
	exit      bool
}

// walkHook is a classified, ready-to-run hook: a lambda Function or a
// quotation token list. `present` is false for an absent (optional) ascend
// hook.
type walkHook struct {
	present bool
	lambda  bool
	fn      core.Value      // when lambda: the Function value
	fnDef   *core.FnDefInfo // when lambda: its definition (captures + defining registry)
	tokens  []core.Value    // when quotation: the body tokens
}

// WalkEntry is one child of a node: its key (map key, or stringified index
// for lists/arrays) and value. walk visits them; lang's emit words write
// them out.
type WalkEntry struct {
	Key string
	Val core.Value
}

// walkCoreHandler backs both `walk` signatures (3-arg descend-only and 4-arg
// descend+ascend). It reads the mode from the options map, classifies the
// hooks, runs the chosen engine, and returns the input data unchanged.
func walkCoreHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	mode := "depth"
	if core.IsConcrete(&args[0]) {
		if om, _ := core.AsMap(args[0]); om != nil {
			if mv, ok := om.Get("mode"); ok {
				ms, ok2 := walkModeValue(mv)
				if !ok2 {
					return nil, r.BoruError("walk_error", `walk: options 'mode' must be "depth" or "breadth"`, "walk")
				}
				mode = ms
			}
		}
	}

	descend, err := walkClassifyHook(r, args[2])
	if err != nil {
		return nil, err
	}
	var fits valueWalk
	fits.walkFits(args[1])
	if err := fits.refused("walk"); err != nil {
		return nil, err
	}
	var ascend walkHook
	if len(args) >= 4 {
		ascend, err = walkClassifyHook(r, args[3])
		if err != nil {
			return nil, err
		}
	}

	switch mode {
	case "depth":
		err = walkDFS(r, args[1], descend, ascend)
	case "breadth":
		err = walkBFS(r, args[1], descend, ascend)
	default:
		return nil, r.BoruError("walk_error", `walk: mode must be "depth" or "breadth", got "`+mode+`"`, "walk")
	}
	if err != nil {
		return nil, err
	}
	return []core.Value{args[1]}, nil
}

// walkModeValue extracts a mode string from the options-map value. Unquoted
// words in a data-context map evaluate (and would error), so the mode is given
// as a string ({mode: "breadth"}) or an atom ({mode: breadth/q}); both are
// accepted here, as AsConcreteString reads an atom's name.
func walkModeValue(v core.Value) (string, bool) {
	if s, err := v.AsConcreteString(); err == nil {
		return s, true
	}
	return "", false
}

// walkClassifyHook classifies a hook arg once, before the traversal loop —
// mirroring the map forms' body (pure/go/map_iter.go): a lambda Function is
// called via CallBoru, and anything else must be a concrete quotation list
// run as a sub-program.
func walkClassifyHook(r *core.Registry, body core.Value) (walkHook, error) {
	h := walkHook{present: true}
	if body.Parent().ConformsTo(core.TFunction) {
		h.lambda = true
		h.fn = body
		h.fnDef, _ = body.Data().(*core.FnDefInfo) // read, never written: the payload itself
		return h, nil
	}
	if !core.IsConcrete(&body) {
		return walkHook{}, r.BoruError("walk_error", "walk: hook must be a quotation list or a lambda", "walk")
	}
	bl, err := core.AsList(body)
	if err != nil {
		return walkHook{}, r.BoruError("walk_error", "walk: hook must be a quotation list or a lambda", "walk")
	}
	h.tokens = bl.Slice()
	return h, nil
}

// callWalkHook runs one hook for a single node, discarding its result
// (visit-only). A quotation receives the payload map on the stack; a lambda
// receives it as its named parameter.
func callWalkHook(r *core.Registry, h walkHook, arg core.Value) error {
	if !h.present {
		return nil
	}
	if h.lambda {
		sig, err := core.MatchFnSigStrict(h.fn, []core.Value{arg}, "walk")
		if err != nil {
			return err
		}
		if sig == nil {
			return r.BoruError("walk_error", "walk: no matching hook signature", "walk")
		}
		// InvokeCallbackFn, not r.CallBoru: a hook lambda written in another module
		// resolves its free words THERE (design/FUNCTION-VALUE-SCOPE.0.md).
		_, err = core.InvokeCallbackFn(r, h.fnDef, sig, []core.Value{arg})
		return err
	}
	_, _, err := RunQuotationBody(r, h.tokens, []core.Value{arg})
	return err
}

// walkBuildHookArg builds the `{key value path parent depth}` payload map for a
// frame. The root has key=None, path="", parent=None (presence is tracked by
// hasKey/hasParent, never by probing Data==nil).
func walkBuildHookArg(f walkFrame) core.Value {
	om := core.NewOrderedMap()
	if f.hasKey {
		om.Set("key", core.NewString(f.keyStr))
	} else {
		om.Set("key", core.NewNone())
	}
	om.Set("value", f.node)
	om.Set("path", core.NewString(f.path))
	if f.hasParent {
		om.Set("parent", f.parent)
	} else {
		om.Set("parent", core.NewNone())
	}
	om.Set("depth", core.NewInteger(f.depth))
	return core.NewMap(om)
}

// walkJoinPath builds a child's dot-joined path from its parent's path and key.
func walkJoinPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

// walkFits reads the containers in v to their end, a level of the walk's
// count for each child — the levels the traversal will reach — and stops
// whole at the bound.
func (w *valueWalk) walkFits(v core.Value) {
	entries, _ := ChildrenOf(v)
	for _, e := range entries {
		if !w.Enter() {
			return
		}
		w.walkFits(e.Val)
		w.Leave()
	}
}

// reach counts the traversal down to a frame at depth d, a level at a time
// as it first gets there (*high is the deepest so far): false — the walk
// over — past the bound. The traversal holds no Go frame for a level, so
// its count is the deepest level it has reached, never left.
func (w *valueWalk) reach(d int64, high *int64) bool {
	if d <= *high {
		return true
	}
	*high = d
	return w.Enter()
}

// walkDFS traverses depth-first with an explicit enter/exit stack: an ENTER
// frame fires descend then pushes an EXIT frame (when ascend is present)
// followed by its children in reverse (so the leftmost child is visited
// first); an EXIT frame fires ascend after all descendants. No recursion.
func walkDFS(r *core.Registry, root core.Value, descend, ascend walkHook) error {
	var w valueWalk
	var high int64
	stack := []walkFrame{{node: root}}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if f.exit {
			if err := callWalkHook(r, ascend, walkBuildHookArg(f)); err != nil {
				return err
			}
			continue
		}

		if !w.reach(f.depth, &high) {
			return w.refused("walk")
		}
		if err := callWalkHook(r, descend, walkBuildHookArg(f)); err != nil {
			return err
		}

		entries, _ := ChildrenOf(f.node)

		if ascend.present {
			ef := f
			ef.exit = true
			stack = append(stack, ef)
		}
		for i := len(entries) - 1; i >= 0; i-- {
			stack = append(stack, walkChildFrame(f, entries[i]))
		}
	}
	return nil
}

// walkBFS traverses breadth-first: a FIFO queue drives level-order descent;
// when ascend is present, every visited frame is recorded and ascent replays
// in reverse visitation order. No recursion.
func walkBFS(r *core.Registry, root core.Value, descend, ascend walkHook) error {
	var w valueWalk
	var high int64
	queue := []walkFrame{{node: root}}
	var visited []walkFrame
	for head := 0; head < len(queue); head++ {
		f := queue[head]

		if !w.reach(f.depth, &high) {
			return w.refused("walk")
		}
		if err := callWalkHook(r, descend, walkBuildHookArg(f)); err != nil {
			return err
		}
		if ascend.present {
			visited = append(visited, f)
		}

		entries, _ := ChildrenOf(f.node)
		for _, e := range entries {
			queue = append(queue, walkChildFrame(f, e))
		}
	}

	for i := len(visited) - 1; i >= 0; i-- {
		if err := callWalkHook(r, ascend, walkBuildHookArg(visited[i])); err != nil {
			return err
		}
	}
	return nil
}

// walkChildFrame builds a child frame from its parent frame and entry.
func walkChildFrame(parent walkFrame, e WalkEntry) walkFrame {
	return walkFrame{
		node:      e.Val,
		keyStr:    e.Key,
		hasKey:    true,
		path:      walkJoinPath(parent.path, e.Key),
		parent:    parent.node,
		hasParent: true,
		depth:     parent.depth + 1,
	}
}

// ChildrenOf returns a node's ordered child entries and whether it is a
// container — the children walk visits, and lang's emit words write.
// Lists/maps/XML dispatch directly; every other Ideal value (object, array,
// store, table, error, user-defined) projects through the IdealConverter
// walk. Scalars, carriers/type literals, and empty containers are leaves —
// every concrete access is guarded (panic-prevention).
func ChildrenOf(v core.Value) ([]WalkEntry, bool) {
	if !core.IsConcrete(&v) {
		return nil, false
	}
	if v.Parent().ConformsTo(core.TList) {
		return listChildren(v)
	}
	if v.Parent().ConformsTo(core.TMap) {
		// Record/Options/ChildType carriers share Parent=TMap but AsMap
		// returns nil for them — those are leaves.
		return mapChildren(v)
	}
	if core.IsXmlValue(v) {
		_, _, cren, ok := core.XmlParts(v)
		if !ok || len(cren) == 0 {
			return nil, false
		}
		out := make([]WalkEntry, 0, len(cren))
		for i, c := range cren {
			out = append(out, WalkEntry{Key: strconv.Itoa(i), Val: c})
		}
		return out, true
	}
	if v.Parent().ConformsTo(core.TIdeal) {
		return idealChildren(v)
	}
	return nil, false
}

// idealChildren enumerates an Ideal value's children via the IdealConverter
// projection: tables project to a List (integer-index keys, so paths
// read list-style); every other Ideal projects to a Map (named keys).
func idealChildren(v core.Value) ([]WalkEntry, bool) {
	if v.Parent().ConformsTo(core.TTable) {
		lv, err := core.ConvertIdealToList(v)
		if err != nil { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
			return nil, false
		}
		return listChildren(lv)
	}
	mv, err := core.ConvertIdealToMap(v)
	if err != nil { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		return nil, false
	}
	return mapChildren(mv)
}

// listChildren enumerates a concrete List's elements with stringified-index
// keys.
func listChildren(v core.Value) ([]WalkEntry, bool) {
	rl, err := core.AsList(v)
	if err != nil {
		return nil, false
	}
	n := rl.Len()
	if n == 0 {
		return nil, false
	}
	out := make([]WalkEntry, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, WalkEntry{Key: strconv.Itoa(i), Val: rl.Get(i)})
	}
	return out, true
}

// mapChildren enumerates a concrete Map's entries in insertion order.
func mapChildren(v core.Value) ([]WalkEntry, bool) {
	rm, err := core.AsMap(v)
	if err != nil || rm == nil {
		return nil, false
	}
	keys := rm.Keys()
	if len(keys) == 0 {
		return nil, false
	}
	out := make([]WalkEntry, 0, len(keys))
	for _, k := range keys {
		cv, _ := rm.Get(k)
		out = append(out, WalkEntry{Key: k, Val: cv})
	}
	return out, true
}
