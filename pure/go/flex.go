package pure

import (
	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// flexNatives installs the flex-node words:
//
//	flex <node>        — deep mutable copy: Map→FlexMap, List→FlexList,
//	                     nested Nodes converted recursively. Sugar for
//	                     `make FlexMap m` / `make FlexList l`.
//	node <node>        — the inverse: deep immutable conversion.
//	                     Identity on a node that contains no flex parts.
//	append v  fl       — append one element to a FlexList in place.
//	append [..] fl     — concatenate a list's elements in place (the
//	                     List sig outranks the Any sig, so lists concat
//	                     by default; wrap to append a list AS an
//	                     element: `append [[1 2]] fl`).
//
// Mutating words return the flex node itself so calls chain:
// `append 1 fl` leaves fl on the stack for the next word. A write keeps
// the tree entirely mutable (the adoption rule, flex.tsv §12): a plain
// Map or List stored into it is deep-flexed on the way in
// (core.AdoptIntoFlex), and a flex node is stored by reference, shared
// with the caller.
//
// The algorithms (FlexDeepCopy, NodeDeepCopy, MakeNodeHandler) live
// in core/go/core_flex.go; this file owns the word names and dispatch
// wiring. The in-place `set` sigs and the flex push/pop/unshift/shift
// sigs are lang's, with its storage and list words.
var flexNatives = []core.NativeFunc{
	{
		Name: "flex",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TNode},
			Impl:      core.Go(flexHandler),
			Returns:   []*core.Type{core.TNode},
			ReturnsFn: flexReturns, BarrierPos: -1,
		}},
	},
	{
		Name: "node",

		Signatures: []core.Signature{{
			Args:      []*core.Type{core.TNode},
			Impl:      core.Go(nodeHandler),
			Returns:   []*core.Type{core.TNode},
			ReturnsFn: nodeReturns, BarrierPos: -1,
		}},
	},
	{
		Name: "append",

		Signatures: []core.Signature{
			// List source: concatenate its elements. More specific
			// than the Any sig, so it wins whenever the argument is a
			// list (including another FlexList, which conforms to List).
			{
				Args:      []*core.Type{core.TList, core.TFlexList},
				Impl:      core.Go(appendListHandler),
				Returns:   []*core.Type{core.TFlexList},
				ReturnsFn: appendListReturns, BarrierPos: -1,
			},
			// Any other value: append as a single element. CompileStoresFn:
			// the element is STORED, never stepped — the rule at lang's
			// `set`.
			{
				Args:      []*core.Type{core.TAny, core.TFlexList},
				Impl:      core.Go(appendElemHandler),
				Returns:   []*core.Type{core.TFlexList},
				ReturnsFn: FlexGrowReturns("append"), BarrierPos: -1,
			},
			// WeakFlexList: append ONE element, classified per the weak
			// value domain (scalar → strong, handle → weak, immutable
			// Node → declined with weak_value_error). No list-splice
			// form: an immutable List argument is exactly the declined
			// kind, and the refusal is the teachable path. The TList
			// twin exists so a list-valued argument (immutable → the
			// refusal; a flex handle → one weak element) reaches THIS
			// classify path instead of the FlexList concatenate sig,
			// which sorts first on position 0 otherwise.
			{
				Args:      []*core.Type{core.TList, core.TWeakFlexList},
				Impl:      core.Go(appendWeakElemHandler),
				Returns:   []*core.Type{core.TWeakFlexList},
				ReturnsFn: weakAppendListReturns, BarrierPos: -1,
			},
			{
				Args:      []*core.Type{core.TAny, core.TWeakFlexList},
				Impl:      core.Go(appendWeakElemHandler),
				Returns:   []*core.Type{core.TWeakFlexList},
				ReturnsFn: weakAppendListReturns, BarrierPos: -1,
			},
			// WeakFlexXml: append one child, same classification.
			{
				Args:      []*core.Type{core.TAny, core.TWeakFlexXml},
				Impl:      core.Go(appendWeakXmlChildHandler),
				Returns:   []*core.Type{core.TWeakFlexXml},
				ReturnsFn: weakAppendXmlReturns, BarrierPos: -1,
			},
			// FlexXml: append child nodes (elements or text) in place.
			// A List splices its elements; any other value is one child.
			{
				Args:    []*core.Type{core.TList, core.TFlexXml},
				Impl:    core.Go(appendXmlListHandler),
				Returns: []*core.Type{core.TFlexXml}, BarrierPos: -1,
			},
			{
				Args:    []*core.Type{core.TAny, core.TFlexXml},
				Impl:    core.Go(appendXmlChildHandler),
				Returns: []*core.Type{core.TFlexXml}, BarrierPos: -1,
			},
		},
	},
}

// flexReturns models the precise FLEX subtype `flex` produces from the input's
// node family (mirroring FlexDeepCopy: Map→FlexMap, List→FlexList, Xml→FlexXml).
// The static `Returns: [TNode]` was the supertype, so a FlexMap/FlexList
// consumer (`set`/`append`/`push`/`sort`/`each` over the result) never matched
// its `Flex*` sig and failed no_signature (flex.tsv). An unknown node shape
// (a dynamic Any / bare Node receiver) stays a DYNAMIC Node so a Flex* slot
// still matches optimistically rather than failing on a strict supertype.
//
// In PLAIN check mode a concrete map source additionally mints the
// container's abstract StoreShapeInfo (design/legacy/checker-precision-fronts.0.ignore
// §2 stage 1 — `flex` is a store-creating word: one shape per creation
// site), so downstream `set`/`get`/`dot` over the result read/write ITS
// key types instead of degrading to dynamic(Any). A flex-of-flex source
// CLONES the source's shape (runtime FlexDeepCopy disconnects aliasing).
// The COMPILE pass narrows through the same shape so downstream dispatch
// commits the right result arity (see getNodeReturns' flex-shape rule);
// the dispatches stay runtime-re-matched polys with an enforced NOut claim.
func flexReturns(args []core.Value, r *core.Registry) []core.Value {
	if len(args) != 1 || args[0].Parent() == nil {
		return []core.Value{core.NewDynamicCarrier(core.TNode)}
	}
	shapes := r != nil && r.Check.IsActive()
	// flex only toggles mutability — a {:T}/[:T] source stays typed, so carry the
	// element tag onto the residual (FlexDeepCopy preserves it at runtime). The
	// tag drives the check-mode write mirror (d2CheckWrite reads ElemConstraint),
	// so `append "bad" (flex xs)` for xs:[:Integer] is diagnosed (#6, Codex round 6).
	switch p := args[0].Parent(); {
	case p.ConformsTo(core.TMap):
		if shapes {
			if ss, ok := check.StoreShapeOf(args[0]); ok {
				v := core.NewCarrier(core.TFlexMap)
				v.SetData(ss.CloneShape())
				return []core.Value{RetainElem(v, args[0])}
			}
			if v, ok := check.MintFlexShapeCarrier(args[0], 0); ok {
				return []core.Value{RetainElem(v, args[0])}
			}
		}
		return []core.Value{RetainElem(core.NewCarrier(core.TFlexMap), args[0])}
	case p.ConformsTo(core.TList):
		// A concrete plain list mints an element-join shape
		// (check.MintFlexListShapeCarrier), the list twin of the map shape
		// above; a typed / computed source keeps the bare carrier.
		if shapes {
			if v, ok := check.MintFlexListShapeCarrier(args[0], 0); ok {
				return []core.Value{RetainElem(v, args[0])}
			}
		}
		return []core.Value{RetainElem(core.NewCarrier(core.TFlexList), args[0])}
	case p.ConformsTo(core.TXml):
		return []core.Value{core.NewCarrier(core.TFlexXml)}
	}
	return []core.Value{core.NewDynamicCarrier(core.TNode)}
}

// nodeReturns is the inverse: `node` deep-copies a flex tree back to a PLAIN
// Node, so the result's family is the input's (FlexMap→Map, FlexList→List,
// FlexXml→Xml). Same dynamic-Node fallback for an unknown shape.
func nodeReturns(args []core.Value, _ *core.Registry) []core.Value {
	if len(args) != 1 || args[0].Parent() == nil {
		return []core.Value{core.NewDynamicCarrier(core.TNode)}
	}
	// node just toggles mutability back — a {:T}/[:T] flex stays typed as a plain
	// container, so retain the element tag (NodeDeepCopy preserves it at runtime).
	switch p := args[0].Parent(); {
	case p.ConformsTo(core.TMap):
		return []core.Value{RetainElem(core.NewCarrier(core.TMap), args[0])}
	case p.ConformsTo(core.TList):
		return []core.Value{RetainElem(core.NewCarrier(core.TList), args[0])}
	case p.ConformsTo(core.TXml):
		return []core.Value{core.NewCarrier(core.TXml)}
	}
	return []core.Value{core.NewDynamicCarrier(core.TNode)}
}

func flexHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if !core.IsConcrete(&args[0]) {
		return nil, r.BoruError("flex_error", "flex: expected a concrete map or list, got "+args[0].String(), "flex")
	}
	out, err := core.FlexDeepCopy(args[0])
	if err != nil {
		return nil, r.BoruError("flex_error", err.Error(), "flex")
	}
	return []core.Value{out}, nil
}

func nodeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if !core.IsConcrete(&args[0]) {
		return nil, r.BoruError("node_error", "node: expected a concrete map or list, got "+args[0].String(), "node")
	}
	out, err := core.NodeDeepCopy(args[0])
	if err != nil { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		return nil, r.BoruError("node_error", err.Error(), "node")
	}
	return []core.Value{out}, nil
}

func appendElemHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fd, err := core.AsFlexList(args[1])
	if err != nil {
		return nil, r.BoruError("append_error", "append: expected a FlexList, got "+args[1].Parent().String(), "append")
	}
	// A typed flex list ([:T]) enforces + recursively re-tags on a grow.
	tagged, werr := AdoptTyped(r, args[1], args[0], "append")
	if werr != nil {
		return nil, werr
	}
	// A flex tree stays ENTIRELY mutable: a plain Node element is deep-
	// flexed on the way in (core.AdoptIntoFlex; flex handles share).
	elem, aerr := core.AdoptIntoFlex(tagged)
	if aerr != nil {
		return nil, r.BoruError("append_error", aerr.Error(), "append")
	}
	fd.Elems = append(fd.Elems, elem)
	return []core.Value{args[1]}, nil
}

// appendWeakElemHandler appends one classified element to a
// WeakFlexList (design/FLEX-ATTRS.1.md §4.4).
func appendWeakElemHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	wd, err := core.AsWeakFlexList(args[1])
	if err != nil {
		return nil, r.BoruError("append_error", "append: expected a WeakFlexList, got "+args[1].Parent().String(), "append")
	}
	// Typed weak list ([:T]) enforcement on grow, mirroring the flex
	// column — weakness never drops the element contract.
	tagged, werr := AdoptTyped(r, args[1], args[0], "append")
	if werr != nil {
		return nil, werr
	}
	if refusal := wd.Append(tagged); refusal != nil {
		return nil, core.WeakRefusalError(r, "append", "WeakFlexList", refusal)
	}
	return []core.Value{args[1]}, nil
}

// appendWeakXmlChildHandler appends one classified child to a
// WeakFlexXml element.
func appendWeakXmlChildHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	wd, err := core.AsWeakFlexXml(args[1])
	if err != nil {
		return nil, r.BoruError("append_error", "append: expected a WeakFlexXml, got "+args[1].Parent().String(), "append")
	}
	if refusal := wd.AppendChild(args[0]); refusal != nil {
		return nil, core.WeakRefusalError(r, "append", "WeakFlexXml", refusal)
	}
	return []core.Value{args[1]}, nil
}

func appendXmlChildHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fd, err := core.AsFlexXml(args[1])
	if err != nil {
		return nil, r.BoruError("append_error", "append: expected a FlexXml, got "+args[1].Parent().String(), "append")
	}
	// A flex tree stays entirely mutable: a plain Node/Xml child is
	// deep-flexed on the way in; flex handles share.
	child, aerr := core.AdoptIntoFlex(args[0])
	if aerr != nil {
		return nil, r.BoruError("append_error", aerr.Error(), "append")
	}
	fd.Cren = append(fd.Cren, child)
	return []core.Value{args[1]}, nil
}

func appendXmlListHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fd, err := core.AsFlexXml(args[1])
	if err != nil {
		return nil, r.BoruError("append_error", "append: expected a FlexXml, got "+args[1].Parent().String(), "append")
	}
	src, err := core.RequireConcreteList(args[0], "append")
	if err != nil {
		return nil, r.BoruError("append_error", err.Error(), "append")
	}
	elems := src.Slice()
	for _, el := range elems {
		child, aerr := core.AdoptIntoFlex(el)
		if aerr != nil {
			return nil, r.BoruError("append_error", aerr.Error(), "append")
		}
		fd.Cren = append(fd.Cren, child)
	}
	return []core.Value{args[1]}, nil
}

func appendListHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fd, err := core.AsFlexList(args[1])
	if err != nil {
		return nil, r.BoruError("append_error", "append: expected a FlexList, got "+args[1].Parent().String(), "append")
	}
	src, err := core.RequireConcreteList(args[0], "append")
	if err != nil {
		return nil, r.BoruError("append_error", err.Error(), "append")
	}
	// Slice() snapshots before the grow, so `append f f` (self-concat)
	// is well-defined. Each appended element is enforced + re-tagged against
	// the [:T] element type (the concat spread must not bypass what the
	// single-value append enforces) then adopted so the tree stays mutable.
	elems := src.Slice()
	adopted := make([]core.Value, len(elems))
	for i, el := range elems {
		tagged, terr := AdoptTyped(r, args[1], el, "append")
		if terr != nil {
			return nil, terr
		}
		a, aerr := core.AdoptIntoFlex(tagged)
		if aerr != nil {
			return nil, r.BoruError("append_error", aerr.Error(), "append")
		}
		adopted[i] = a
	}
	fd.Elems = append(fd.Elems, adopted...)
	return []core.Value{args[1]}, nil
}

// appendListReturns is the check-mode mirror for the list-concat append
// (`[TList, TFlexList]`): dispatch picks this more-specific overload for a list
// source, which otherwise has no ReturnsFn, so check mode never preflighted the
// per-element enforcement appendListHandler runs at runtime. Each provably-known
// source element is validated against the destination's [:T] tag (mirroring the
// runtime raise), and the flex list's tag is retained on the residual (#5, Codex
// round 5). args are [sourceList, FlexList].
func appendListReturns(args []core.Value, r *core.Registry) []core.Value {
	res := core.NewCarrier(core.TFlexList)
	if len(args) == 2 {
		if src, err := core.RequireConcreteList(args[0], "append"); err == nil {
			for i := 0; i < src.Len(); i++ {
				CheckTypedWrite(r, args[1], src.Get(i), "append", args[0].Pos())
				FlexListShapeWrite(args[1], src.Get(i))
			}
		} else {
			// A computed source splices elements the shape cannot see: widen
			// the element join to dynamic(Any), the unshaped read's own answer.
			FlexListShapeWrite(args[1], core.NewDynamicCarrier(core.TAny))
		}
		res = RetainElem(res, args[1])
	}
	return []core.Value{res}
}
