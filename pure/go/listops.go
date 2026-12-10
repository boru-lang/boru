package pure

import (
	core "github.com/boru-lang/boru/core/go"
)

// The list-mutation words, push, pop, unshift and shift (the list set,
// list.go): a List grown or shrunk at either end as a new List, and a
// FlexList changed in place.

// plainListGrowReturns is the check-mode mirror for an immutable-list grow
// (push / unshift over a plain [:T] list): args are [value, list]. It flags a
// provably non-conforming top-level grow (CheckTypedWrite) and retains the source
// list's tag on the residual (a both-fields typed carrier) so a chained write
// stays enforced — the plain grows otherwise had no ReturnsFn (#10, Codex round
// 10), unlike their FlexList counterparts (FlexGrowReturns).
func plainListGrowReturns(word string) func([]core.Value, *core.Registry) []core.Value {
	return func(args []core.Value, r *core.Registry) []core.Value {
		res := core.NewCarrier(core.TList)
		if len(args) == 2 {
			CheckTypedWrite(r, args[1], args[0], word, args[0].Pos())
			res = TypedListResidual(args[1])
		}
		return []core.Value{res}
	}
}

// push appends a single element to the end of a list, returning a new list.
//
//	push 99 [1,2,3] → [1,2,3,99]
//	[1,2,3] 99 push → [1,2,3,99]
func pushHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	// A typed list ([:T]) enforces + recursively re-tags the grown element —
	// the immutable grow must uphold the same element invariant `set` does.
	tagged, terr := AdoptTyped(r, args[1], args[0], "push")
	if terr != nil {
		return nil, terr
	}
	// The copy-returning column stays ENTIRELY immutable: an element
	// with flex inside is snapshot to its plain shape (AdoptIntoNode).
	newElem, aerr := core.AdoptIntoNode(tagged)
	if aerr != nil {
		return nil, CopyRefusal(r, aerr, "push_error", "push")
	}
	// ReadList.Slice always allocates (make), so it never returns nil — a
	// "list == nil" guard here would be dead (design/TEST-SEAMS.10.md,
	// ADR-005). A non-concrete List arg yields an empty slice and pushes
	// onto it, matching the pre-existing behaviour of the dead guard.
	_lst, _ := core.AsList(args[1])
	list := _lst.Elems()

	result := make([]core.Value, len(list)+1)
	copy(result, list)
	result[len(list)] = newElem

	return []core.Value{RetainElem(core.NewList(result), args[1])}, nil
}

// pop removes the last element from a list, returning the new list
// and the removed element.
//
//	pop [a,b,c] → [a,b] c
//	[a,b,c] pop → [a,b] c
func popHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_lst, _ := core.AsList(args[0])
	list := _lst.Elems()
	if len(list) == 0 {
		return nil, r.BoruError("pop_error", "pop: cannot pop from empty list", "pop")
	}

	newList := make([]core.Value, len(list)-1)
	copy(newList, list[:len(list)-1])
	popped := list[len(list)-1]

	return []core.Value{RetainElem(core.NewList(newList), args[0]), popped}, nil
}

// unshift prepends a single element to the beginning of a list, returning a new list.
//
//	unshift 99 [1,2,3] → [99,1,2,3]
//	[1,2,3] 99 unshift → [99,1,2,3]
func unshiftHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	// A typed list ([:T]) enforces + recursively re-tags the grown element.
	tagged, terr := AdoptTyped(r, args[1], args[0], "unshift")
	if terr != nil {
		return nil, terr
	}
	// Entirely-immutable invariant for the copy-returning column: see
	// pushHandler.
	newElem, aerr := core.AdoptIntoNode(tagged)
	if aerr != nil {
		return nil, CopyRefusal(r, aerr, "unshift_error", "unshift")
	}
	// Dead "list == nil" guard removed: ReadList.Slice always allocates
	// (design/TEST-SEAMS.10.md, ADR-005). See pushHandler.
	_lst, _ := core.AsList(args[1])
	list := _lst.Elems()

	result := make([]core.Value, len(list)+1)
	result[0] = newElem
	copy(result[1:], list)

	return []core.Value{RetainElem(core.NewList(result), args[1])}, nil
}

// shift removes the first element from a list, returning the new list
// and the removed element.
//
//	shift [a,b,c] → [b,c] a
//	[a,b,c] shift → [b,c] a
func shiftHandler(args []core.Value, ctx map[string]core.Value, stack []core.Value, r *core.Registry) ([]core.Value, error) {
	_lst, _ := core.AsList(args[0])
	list := _lst.Elems()
	if len(list) == 0 {
		return nil, r.BoruError("shift_error", "shift: cannot shift from empty list", "shift")
	}

	shifted := list[0]
	newList := make([]core.Value, len(list)-1)
	copy(newList, list[1:])

	return []core.Value{RetainElem(core.NewList(newList), args[0]), shifted}, nil
}

// ---- FlexList variants: mutate IN PLACE through the pointer-backed
// store and return the same node (plus the removed element for
// pop/shift). The shapes mirror the plain handlers above so the two
// semantics stay side by side.

func pushFlexHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fd, err := core.AsFlexList(args[1])
	if err != nil {
		return nil, r.BoruError("push_error", "push: expected a FlexList, got "+args[1].Parent().String(), "push")
	}
	// A typed flex list ([:T]) enforces + recursively re-tags on a grow.
	tagged, werr := AdoptTyped(r, args[1], args[0], "push")
	if werr != nil {
		return nil, werr
	}
	// A flex tree stays ENTIRELY mutable: a plain Node element is deep-
	// flexed on the way in (core.AdoptIntoFlex; flex handles share).
	elem, aerr := core.AdoptIntoFlex(tagged)
	if aerr != nil {
		return nil, CopyRefusal(r, aerr, "push_error", "push")
	}
	fd.Elems = append(fd.Elems, elem)
	return []core.Value{args[1]}, nil
}

func popFlexHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fd, err := core.AsFlexList(args[0])
	if err != nil {
		return nil, r.BoruError("pop_error", "pop: expected a FlexList, got "+args[0].Parent().String(), "pop")
	}
	if len(fd.Elems) == 0 {
		return nil, r.BoruError("pop_error", "pop: cannot pop from empty list", "pop")
	}
	popped := fd.Elems[len(fd.Elems)-1]
	fd.Elems = fd.Elems[:len(fd.Elems)-1]
	return []core.Value{args[0], popped}, nil
}

func unshiftFlexHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fd, err := core.AsFlexList(args[1])
	if err != nil {
		return nil, r.BoruError("unshift_error", "unshift: expected a FlexList, got "+args[1].Parent().String(), "unshift")
	}
	// A typed flex list ([:T]) enforces + recursively re-tags on a grow.
	tagged, werr := AdoptTyped(r, args[1], args[0], "unshift")
	if werr != nil {
		return nil, werr
	}
	// Entirely-mutable invariant: adopt a plain Node element into flex.
	elem, aerr := core.AdoptIntoFlex(tagged)
	if aerr != nil {
		return nil, CopyRefusal(r, aerr, "unshift_error", "unshift")
	}
	fd.Elems = append([]core.Value{elem}, fd.Elems...)
	return []core.Value{args[1]}, nil
}

func shiftFlexHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fd, err := core.AsFlexList(args[0])
	if err != nil {
		return nil, r.BoruError("shift_error", "shift: expected a FlexList, got "+args[0].Parent().String(), "shift")
	}
	if len(fd.Elems) == 0 {
		return nil, r.BoruError("shift_error", "shift: cannot shift from empty list", "shift")
	}
	shifted := fd.Elems[0]
	fd.Elems = append([]core.Value(nil), fd.Elems[1:]...)
	return []core.Value{args[0], shifted}, nil
}

// listEdgeElemReturns is the check-mode narrower for pop (last=true) and
// shift (last=false) over a plain List: the removed ELEMENT's type is the
// statically-known edge element's type when the list is concrete —
// `pop [1 2 3]` yields (…, Integer) instead of (…, dynamic(Any)). The
// remaining-list slot keeps the declared List carrier. A non-concrete or
// statically-empty list (the runtime raises on empty) falls back to the
// declared shape.
func listEdgeElemReturns(last bool) core.ReturnsFunc {
	return func(args []core.Value, _ *core.Registry) []core.Value {
		fallback := []core.Value{core.NewCarrier(core.TList), core.NewDynamicCarrier(core.TAny)}
		if len(args) != 1 || !core.IsConcrete(&args[0]) {
			return fallback
		}
		list, err := core.AsList(args[0])
		if err != nil || list.IsNil() || list.Len() == 0 {
			return fallback
		}
		elem := list.Get(0)
		if last {
			elem = list.Get(list.Len() - 1)
		}
		if core.IsUndefined(&elem) {
			return fallback
		}
		et := core.ValueType(elem)
		if et == nil || et.Equal(core.TAny) {
			return fallback
		}
		c := core.NewCarrier(et)
		// A carrier / dynamic element propagates its own gradual claim.
		if core.IsDynamic(&elem) {
			core.SetDynamic(&c, true)
		}
		return []core.Value{core.NewCarrier(core.TList), c}
	}
}
