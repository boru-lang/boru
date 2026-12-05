package native

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	voxgigstruct "github.com/voxgig/struct/go"
)

// The "walk" word is registered via the consolidated Natives slice in
// natives.go. This file keeps the leaf-only/before/before-after handlers
// plus the makeWalkApply helper that bridges boru callbacks into
// voxgigstruct.Walk.
//
// walkHandler uses voxgigstruct.Walk to traverse the value depth-first,
// collecting each leaf node into a list of maps with "path" and "value" keys.
func walkHandler(args []Value, ctx map[string]Value, stack []Value, r *Registry) ([]Value, error) {
	data, err := valueToAnyStrict(args[0], "walk")
	if err != nil {
		return nil, err
	}

	var leaves []Value

	voxgigstruct.Walk(data, func(key *string, val any, parent any, path []string) any {
		// Only collect leaf nodes (non-map, non-list values).
		if !voxgigstruct.IsNode(val) {
			leaf := NewOrderedMap()

			pathStr := strings.Join(path, ".")
			leaf.Set("path", NewString(pathStr))

			v, err := w9WalkAnyToValue(val)
			if err != nil {
				v = NewString(fmt.Sprintf("%v", val))
			}
			leaf.Set("value", v)

			leaves = append(leaves, NewMap(leaf))
		}
		return val
	})

	if leaves == nil {
		leaves = []Value{}
	}
	return []Value{NewList(leaves)}, nil
}

// makeWalkApply creates a voxgigstruct.WalkApply from a boru function callback.
// The callback receives a {key, value, path} map and its return value replaces
// the node in the tree.
func makeWalkApply(cb Value, r *Registry, callErr *error) func(*string, any, any, []string) any {
	return func(key *string, val any, parent any, path []string) any {
		if *callErr != nil {
			return val
		}

		leaf := NewOrderedMap()

		if key != nil {
			leaf.Set("key", NewString(*key))
		} else {
			leaf.Set("key", NewString(""))
		}

		pathStr := strings.Join(path, ".")
		leaf.Set("path", NewString(pathStr))

		v, err := w9WalkAnyToValue(val)
		if err != nil {
			// A node a callback's answer made deeper than the bound has no
			// value to hand the next callback: its print would be an answer
			// made up in its place, which a callback could keep (NUR535).
			if core.IsValueTooDeep(err) {
				*callErr = err
				return val
			}
			v = NewString(fmt.Sprintf("%v", val))
		}
		leaf.Set("value", v)

		cbArgs := []Value{NewMap(leaf)}
		cbSig, err := MatchFnSigStrict(cb, cbArgs, "walk")
		if err != nil {
			*callErr = err
			return val
		}
		if cbSig == nil {
			// A BoruError, not a bare fmt.Errorf (NUR164): a non-Boru error
			// off the VM reads as an internal bail and re-runs the interpreter.
			*callErr = r.BoruError("signature_error", "walk: no matching callback signature", "walk")
			return val
		}
		cbDef, _ := cb.Data().(*FnDefInfo) // read, never written: the payload itself
		// InvokeCallbackFn, not r.CallBoru: the callback resolves its free words in
		// the module that DEFINED it (design/FUNCTION-VALUE-SCOPE.0.md), and a
		// stamped body runs on the VM.
		cbResult, err := InvokeCallbackFn(r, cbDef, cbSig, cbArgs)
		if err != nil {
			*callErr = err
			return val
		}
		if len(cbResult) > 0 {
			// The callback's value replaces the node, so the conversion is
			// the walk's answer: one nested past the bound is refused.
			out, err := valueToAnyStrict(cbResult[0], "walk")
			if err != nil {
				*callErr = err
				return val
			}
			return out
		}
		return val
	}
}

// walkBeforeHandler walks the value depth-first with a before callback (pre-order).
// The callback receives a {key, value, path} map for each node and its return
// value replaces the node. Returns the transformed tree.
func walkBeforeHandler(args []Value, ctx map[string]Value, stack []Value, r *Registry) ([]Value, error) {
	beforeCb := args[0]
	data, err := valueToAnyStrict(args[1], "walk")
	if err != nil {
		return nil, err
	}

	var callErr error
	beforeApply := makeWalkApply(beforeCb, r, &callErr)

	result := voxgigstruct.Walk(data, beforeApply)

	if callErr != nil {
		return nil, wordErr("walk: before callback error", callErr)
	}

	resultVal, err := w9WalkAnyToValue(result)
	if err != nil {
		return nil, wordErr("walk: error converting result", err)
	}
	return []Value{resultVal}, nil
}

// walkBeforeAfterHandler walks the value depth-first with before (pre-order)
// and after (post-order) callbacks. Both callbacks receive a {key, value, path}
// map and their return values replace the node. Returns the transformed tree.
func walkBeforeAfterHandler(args []Value, ctx map[string]Value, stack []Value, r *Registry) ([]Value, error) {
	beforeCb := args[0]
	afterCb := args[1]
	data, err := valueToAnyStrict(args[2], "walk")
	if err != nil {
		return nil, err
	}

	var callErr error
	beforeApply := makeWalkApply(beforeCb, r, &callErr)
	afterApply := makeWalkApply(afterCb, r, &callErr)

	result := voxgigstruct.Walk(data, beforeApply, afterApply)

	if callErr != nil {
		return nil, wordErr("walk: callback error", callErr)
	}

	resultVal, err := w9WalkAnyToValue(result)
	if err != nil {
		return nil, wordErr("walk: error converting result", err)
	}
	return []Value{resultVal}, nil
}
