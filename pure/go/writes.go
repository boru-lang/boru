package pure

// The write rules of a typed or weak container. A write into a container
// with an element tag (`{:T}`, `[:T]`) adopts the tag: the value must
// conform, and a nested container written into it is tagged in its turn
// (AdoptTyped). Check mode reports the type_error a write the runtime will
// refuse raises (CheckTypedWrite), and the weak_value_error a weak
// container declines (WeakValueMirror). The flex, storage and list words and
// the array module's insert-at here share them with lang's setpath, which
// reaches them by name.

import (
	"fmt"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// writeConforms reports whether writing `v` into a typed container whose
// element constraint is `elem` is permitted — the SAME per-element unify the
// construction check runs (unifyMapValues: unifyInner(childType, val)). The
// element order (elem first) mirrors construction exactly. A carrier/dynamic
// written value can't be statically judged, so it conforms (gradual — the
// runtime handler re-checks the concrete value). See
// design/TYPED-CONTAINER-TAG-RETENTION.0.md.
func writeConforms(elem, v core.Value) bool {
	if !core.IsConcrete(&v) {
		return true
	}
	_, ok := core.Unify(elem, v)
	return ok
}

// AdoptTyped is the runtime write-adoption for a typed container: it both
// ENFORCES the element tag AND recursively RE-TAGS the stored value, mirroring
// construction (unifyTyped{Map,List}WithConcrete). Returns the value to store
// (unchanged for an untyped container / a scalar element / a non-concrete
// value) or a type_error. The re-tag is the fix for the nested-container hole:
// writing an UNTYPED `{y:2}` into a `{:{:Integer}}` must leave `{y:2}` tagged
// `{:Integer}` so a later write into IT is enforced — construction tags nested
// containers recursively, and writes must too. Scoped to CONTAINER element
// types: a scalar element (`{:Integer}`) needs no tag, so the value is returned
// byte-identical (no stored-representation churn).
func AdoptTyped(r *core.Registry, container, v core.Value, word string) (core.Value, error) {
	elem, ok := container.ElemConstraint()
	if !ok {
		return v, nil
	}
	// The write is the unification's: a pair nested past the depth bound is
	// refused, not a type error that names the marker on both sides (NUR535).
	unified, uerr := core.UnifyExplain(elem, v)
	if uerr != nil {
		if core.IsValueTooDeep(uerr) {
			return core.Value{}, core.ValueTooDeep(word)
		}
		return core.Value{}, r.BoruError("type_error",
			fmt.Sprintf("%s: value %s does not conform to element type %s", word, v.String(), elem.String()),
			word)
	}
	if core.IsTypedMap(&elem) || core.IsTypedList(&elem) {
		// Nested typed container — store the recursively-tagged value. A FLEX child
		// is by-reference: Unify above validated it but rebuilt a DETACHED copy
		// (unifyTyped*WithConcrete's flex branch allocates a fresh store), so a
		// later mutation through the original child would not be visible through
		// the container. Keep the caller's flex value and retag it IN PLACE
		// instead (#9, Codex round 9) — validation already passed via Unify.
		if core.IsFlexMap(v) || core.IsFlexList(v) {
			if ci, cerr := core.AsChildType(elem); cerr == nil {
				return core.RetagFlexElem(v, ci.Child), nil
			}
		}
		return unified, nil
	}
	return v, nil
}

// CopyRefusal is the refusal of a word whose deep copy of a value failed
// (core.FlexDeepCopy, core.NodeDeepCopy, core.AdoptIntoFlex,
// core.AdoptIntoNode). A value nested past the depth bound is refused as
// that — evaluation_limit, naming the word, as every word that walks such a
// value refuses it (lang/spec/edge-containers-2.tsv) — and any other failure
// with the word's own code. flex, node, append, set, push and unshift answer
// with it — a write into a flex container copies a plain value in, and a
// write into a plain one copies any flex out — and so do flatten and filter,
// which snapshot the flex values they keep.
func CopyRefusal(r *core.Registry, err error, code, word string) error {
	if core.IsValueTooDeep(err) {
		return core.ValueTooDeep(word)
	}
	return r.BoruError(code, err.Error(), word)
}

// FlexListShapeWrite joins a value written into a SHAPED FlexList receiver
// (check.MintFlexListShapeCarrier — `flex [...]` of a concrete list) into its
// element shape, adopted the way the runtime AdoptIntoFlex adopts it (a plain
// map element becomes a FlexMap). The FlexMap twin (setFlexMapReturns) keys
// its writes; a list's positions shift, so every write joins the one element
// bound. Both check passes record: a read surfaces the join GRADUAL
// (check.ShapeFieldRead), so on the compile pass it only picks the overload a
// runtime re-match then confirms — `set x 9 (f get 0)` over a pushed map
// commits the FlexMap `set` and its one result (flex.tsv L230), where the
// dynamic(Any) element committed the Class overload's none.
func FlexListShapeWrite(recv, v core.Value) {
	if ss, ok := check.FlexListShapeOf(recv); ok {
		ss.RecordVal(check.AdoptShapeValue(v, 1))
	}
}

// FlexGrowReturns builds the check-mode mirror for a flex GROW word
// (append/push/unshift over a FlexList): args are [value, FlexList], so a
// non-conforming top-level grow into a typed flex list is flagged at check time
// the same way the runtime raises. word rides in the diagnostic.
func FlexGrowReturns(word string) func([]core.Value, *core.Registry) []core.Value {
	return func(args []core.Value, r *core.Registry) []core.Value {
		res := core.NewCarrier(core.TFlexList)
		if len(args) == 2 {
			CheckTypedWrite(r, args[1], args[0], word, args[0].Pos())
			FlexListShapeWrite(args[1], args[0])
			res = RetainElem(res, args[1])
		}
		return []core.Value{res}
	}
}

// CheckTypedWrite is the check-mode mirror of the write enforcement: at the
// top-level straight line, a provably-non-conforming CONCRETE write into a
// tagged container is flagged as the type_error the runtime raises identically
// (a RuntimeMirror — the program compiles and raises). Inside a fn body the
// runtime still enforces (both compiled and interpreted raise), but the
// checker stays conservative here, matching setClassInstanceReturns.
func CheckTypedWrite(r *core.Registry, recv, v core.Value, word string, pos core.SrcPos) {
	if !check.CheckAtUncaughtTopLevel(r) {
		return
	}
	elem, ok := recv.ElemConstraint()
	if !ok || writeConforms(elem, v) {
		return
	}
	core.CheckAddUniqueDiagnostic(r, "type_error",
		fmt.Sprintf("%s: value %s does not conform to element type %s", word, v.String(), elem.String()),
		word, pos)
}

// WeakValueMirror is the check-time twin of the runtime weak-domain
// refusal (the guaranteed-error mirror discipline, core/go/CLAUDE.md):
// a statically-known stored value outside the weak domain — a concrete
// value or a bare type literal — deterministically raises
// weak_value_error at runtime, so the checker reports the same
// diagnostic. Dynamic values stay runtime-only.
func WeakValueMirror(r *core.Registry, v core.Value, word, container string) {
	if !check.CheckAtUncaughtTopLevel(r) {
		return
	}
	// Statically-known stored values: a concrete value, a bare type
	// literal, or ANY None-shaped check value — None has a single
	// inhabitant, so even a None carrier is provably the none the
	// runtime declines.
	if !core.IsConcrete(&v) && !core.IsBareTypeNode(&v) && !core.IsNoneShape(v) {
		return
	}
	if refusal := core.ClassifyWeakRefusal(v); refusal != nil {
		core.CheckAddUniqueDiagnostic(r, "weak_value_error",
			fmt.Sprintf("%s: cannot store %s in a %s", word, refusal.Kind, container),
			word, v.Pos())
	}
}

func weakAppendListReturns(args []core.Value, r *core.Registry) []core.Value {
	if len(args) != 2 {
		return []core.Value{core.NewCarrier(core.TWeakFlexList)}
	}
	WeakValueMirror(r, args[0], "append", "WeakFlexList")
	CheckTypedWrite(r, args[1], args[0], "append", args[0].Pos())
	return []core.Value{args[1]}
}

// weakAppendXmlReturns has no typed-write mirror: Xml carries no
// element constraint (there is no typed-Xml literal).
func weakAppendXmlReturns(args []core.Value, r *core.Registry) []core.Value {
	if len(args) != 2 {
		return []core.Value{core.NewCarrier(core.TWeakFlexXml)}
	}
	WeakValueMirror(r, args[0], "append", "WeakFlexXml")
	return []core.Value{args[1]}
}
