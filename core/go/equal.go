package core

// Value equality — the Equal half of the TypeBehavior trio. Lives here
// (not in unify.go) so the kernel's Equal default sits next to
// defaultBehavior in typebehavior.go rather than buried inside the
// unification module.
//
// ValuesEqual is the public entry; valuesEqualDefault is the path
// defaultBehavior.Equal delegates to and the fall-through for
// per-type Behaviors that override only Format. listsEqual and
// mapsEqual are the structural helpers.

// nodeFamily normalises a flex node type to its immutable family root:
// TFlexMap → TMap, TFlexList → TList, anything else unchanged.
// Flexness is a mutability mode, not part of value identity — equality
// and ordering compare flex nodes by content, exactly like their plain
// counterparts. Deliberately exact (not ConformsTo) so other Node
// subtypes (Inspect, Args) keep their own identity.
func nodeFamily(t *Type) *Type {
	if t == nil {
		return nil
	}
	if t.Equal(TFlexMap) {
		return TMap
	}
	if t.Equal(TFlexList) {
		return TList
	}
	// Weak flex nodes fold like their flex parents: weakness is a
	// lifecycle mode, not value identity (design/FLEX-ATTRS.1.md §4).
	// WeakFlexXml folds to FlexXml (which does not itself fold — the
	// Xml family owns its own equality through its Behavior).
	if t.Equal(TWeakFlexMap) {
		return TMap
	}
	if t.Equal(TWeakFlexList) {
		return TList
	}
	if t.Equal(TWeakFlexXml) {
		return TFlexXml
	}
	return t
}

// containerFamily is nodeFamily for the EQUALITY arms: a USER-minted
// refinement of a container (`def S (refine FlexMap)`, `def M (refine
// Map)`) folds through its nearest kernel ancestor first. A refine is a
// member of the family — dispatch admits it as one and `is` says so — and
// a value is eq to itself whatever its tag's ancestry, so `def w:S (flex
// {a:1})  w eq w` is true, where the exact fold over the minted tag reached
// no container arm and answered false (NUR142). The walk stops at the first
// kernel node, so Inspect and Args keep their identity as before. Ordering
// keeps the exact nodeFamily: a refinement may carry its own Comparer
// (`behave`), which the LCA walk must reach before any fold.
func containerFamily(t *Type) *Type {
	for t != nil && t.Origin() == OriginUserDef && t.Parent() != nil {
		t = t.Parent()
	}
	return nodeFamily(t)
}

// ValuesEqual compares the data payloads of two values with the same type.
//
// Routes through Behavior.Equal for the same-Parent case so types
// with normalisation semantics (CalendarDuration, DepScalar in a future
// step, and plugin types) can supply their own equality. The
// cross-Parent case falls through to the default switch since
// equality across types is a matching-strategy concern, not a
// per-type concern.
//
// It has no error to return; ValuesEqualStrict is the form that has, for a
// comparison that would have to walk past MaxValueDepth.
func ValuesEqual(a, b Value) bool {
	var w eqWalk
	return w.end(w.valuesEqual(a, b))
}

// ValuesEqualStrict is ValuesEqual with the refusal as an error.
func ValuesEqualStrict(a, b Value) (bool, error) {
	var w eqWalk
	return w.endStrict(w.valuesEqual(a, b))
}

// UnifiedAsIsStrict is ValuesEqualStrict for what a unification handed back
// and the value it was handed (`is`): a container it handed back as it
// stands — the very container, at any level — is equal without being read,
// so the comparison reads only what the unification rebuilt. A flex map that
// holds itself is a member of `{:Any}` (`m is {:Any}`), where
// ValuesEqualStrict would read it for ever and refuse it (NUR535). A plain
// list comes back rebuilt at every level the prepass reaches
// (resolveWordsDeep), so one nested past MaxValueDepth is still read, and
// refused.
func UnifiedAsIsStrict(unified, v Value) (bool, error) {
	if SameContainer(unified, v) {
		return true, nil
	}
	w := eqWalk{asIs: true}
	return w.endStrict(w.valuesEqual(unified, v))
}

// valuesIn is valuesEqual for a pair one level down.
func (w *eqWalk) valuesIn(a, b Value) bool {
	if w.asIs && SameContainer(a, b) {
		return true
	}
	if !w.enter() {
		return false
	}
	eq := w.valuesEqual(a, b)
	w.leave()
	return eq
}

func (w *eqWalk) valuesEqual(a, b Value) bool {
	// Pluggable equality: when both sides share a Parent with a
	// non-default Behavior, delegate. Type literals (Data==nil) are
	// excluded — bare type equality is a lattice-identity check, not
	// a per-type semantic compare.
	if a.Data() != nil && b.Data() != nil &&
		a.Parent() != nil && a.Parent() == b.Parent() &&
		a.Parent().Behavior() != nil && a.Parent().Behavior() != DefaultBehavior {
		return w.equalBy(a.Parent().Behavior(), a, b)
	}
	return w.valuesEqualDefault(a, b)
}

// valuesEqualDefault is the kernel's default equality path,
// bypassing the Behavior dispatch in ValuesEqual. Used by
// DefaultBehavior.Equal and by Behavior implementations that
// override Format but want fall-through equality without
// triggering infinite re-entry.
func valuesEqualDefault(a, b Value) bool {
	var w eqWalk
	return w.end(w.valuesEqualDefault(a, b))
}

func (w *eqWalk) valuesEqualDefault(a, b Value) bool {
	// Two Data==nil values: carriers are abstract (conservatively
	// equal); two type literals are equal iff they are the same
	// lattice identity.
	if a.Data() == nil && b.Data() == nil {
		if a.Carrier() || b.Carrier() {
			return true
		}
		return a.Equal(&b)
	}
	// One is a type literal and the other is a concrete value — not equal.
	if a.Data() == nil || b.Data() == nil {
		return false
	}
	// Bounded Type (`Type of [B]` / `B/t`): equal iff the bounds are
	// the same lattice identity — structural identity, no minting, so
	// `Map/t eq (Type of [Map])` holds however each side was built.
	if IsBoundedType(a) || IsBoundedType(b) {
		an, aerr := AsBoundedType(a)
		bn, berr := AsBoundedType(b)
		if aerr != nil || berr != nil {
			return false
		}
		return an.Equal(bn)
	}
	// Dependent scalar: route to payload comparison BEFORE the
	// ConformsTo(TString)/ConformsTo(TInteger)/... dispatch below. The
	// lattice override makes DepString.ConformsTo(TString)=true, so
	// without this branch a DepScalar would fall into AsString and
	// silently compare zero-value payloads.
	if a.IsDepScalar() || b.IsDepScalar() {
		if !a.IsDepScalar() || !b.IsDepScalar() {
			return false
		}
		ai, err := a.AsDepScalar()
		if err != nil { //covergate:allow shared-assertion / gate-guaranteed kernel guard (§kernel)
			return false
		}
		bi, err := b.AsDepScalar()
		if err != nil { //covergate:allow shared-assertion / gate-guaranteed kernel guard (§kernel)
			return false
		}
		return w.depScalarsEqual(ai, bi)
	}
	// Micron instances (Emailon / Urlon / user kinds) and Pathons:
	// content equality, as a backstop for values whose minted node
	// carries a wrapper Behavior that delegates Equal here. Without
	// these branches the default %v-format arm would compare the
	// OrderedMap POINTER, making equal-content Microns unequal.
	if am, aok := a.Data().(MicronPayload); aok {
		bm, bok := b.Data().(MicronPayload)
		return bok && w.mapsEqual(am.Fields, bm.Fields)
	}
	if _, bok := b.Data().(MicronPayload); bok {
		return false
	}
	if ap, aok := a.Data().(PathonPayload); aok {
		bp, bok := b.Data().(PathonPayload)
		return bok && PathonContentEqual(ap.Info, bp.Info)
	}
	if _, bok := b.Data().(PathonPayload); bok {
		return false
	}
	switch {
	case a.Parent().ConformsTo(TString):
		as, _ := AsString(a)
		bs, _ := AsString(b)
		return as == bs
	case a.Parent().ConformsTo(TInteger):
		ai, _ := AsInteger(a)
		bi, _ := AsInteger(b)
		return ai == bi
	case a.Parent().ConformsTo(TBoolean):
		ab, _ := AsBoolean(a)
		bb, _ := AsBoolean(b)
		return ab == bb
	case a.Parent().ConformsTo(TAtom):
		// Atom identity is by name only — a holder's captured referent is
		// occurrence state (AtomReferent) and never reaches the comparison.
		an, _ := AsAtom(a)
		bn, _ := AsAtom(b)
		return an == bn
	case nodeFamily(a.Parent()).Equal(TList):
		aTT, aTbl := a.Data().(TableTypeInfo)
		bTT, bTbl := b.Data().(TableTypeInfo)
		if aTbl && bTbl {
			return w.mapsEqual(aTT.Record.Fields, bTT.Record.Fields)
		}
		if aTbl != bTbl {
			return false
		}
		aCT, aOk := a.Data().(ChildTypeInfo)
		bCT, bOk := b.Data().(ChildTypeInfo)
		if aOk && bOk {
			return aCT.Child.Parent().Equal(bCT.Child.Parent()) && w.valuesIn(aCT.Child, bCT.Child)
		}
		if aOk != bOk {
			return false
		}
		aLSS, aLShaped := a.Data().(*StoreShapeInfo)
		bLSS, bLShaped := b.Data().(*StoreShapeInfo)
		if aLShaped || bLShaped {
			// Same aliasing model as the map branch below: one minted
			// shape per container, pointer identity is value identity.
			return aLShaped && bLShaped && aLSS == bLSS
		}
		aLst, aLstErr := AsList(a)
		bLst, bLstErr := AsList(b)
		if aLstErr != nil || bLstErr != nil {
			// Not list-readable (abstract or foreign payload on a
			// list-family value): rendering compare, never a nil walk.
			return w.samePayloadRender(a.Data(), b.Data())
		}
		return w.listsEqual(aLst.Elems(), bLst.Elems())
	case nodeFamily(a.Parent()).Equal(TMap):
		aRT, aRec := a.Data().(RecordTypeInfo)
		bRT, bRec := b.Data().(RecordTypeInfo)
		if aRec && bRec {
			return w.mapsEqual(aRT.Fields, bRT.Fields)
		}
		if aRec != bRec {
			return false
		}
		aOT, aOpt := a.Data().(OptionsTypeInfo)
		bOT, bOpt := b.Data().(OptionsTypeInfo)
		if aOpt && bOpt {
			return w.mapsEqual(aOT.Fields, bOT.Fields)
		}
		if aOpt != bOpt {
			return false
		}
		aCT, aOk := a.Data().(ChildTypeInfo)
		bCT, bOk := b.Data().(ChildTypeInfo)
		if aOk && bOk {
			return aCT.Child.Parent().Equal(bCT.Child.Parent()) && w.valuesIn(aCT.Child, bCT.Child)
		}
		if aOk != bOk {
			return false
		}
		aSS, aShaped := a.Data().(*StoreShapeInfo)
		bSS, bShaped := b.Data().(*StoreShapeInfo)
		if aShaped || bShaped {
			// Check-mode store-shaped carriers: ONE shape is minted per
			// container and every carrier copy aliases it (store_shape.go),
			// so the pointer IS the identity — equal iff the same shape.
			return aShaped && bShaped && aSS == bSS
		}
		aMap, aMapErr := AsMap(a)
		bMap, bMapErr := AsMap(b)
		if aMapErr != nil || bMapErr != nil {
			// A map-family value whose payload is not map-readable (an
			// abstract check-mode payload, a foreign marker): fall through
			// to the rendering compare rather than walking a nil ReadMap.
			return w.samePayloadRender(a.Data(), b.Data())
		}
		return w.mapsEqual(aMap, bMap)
	default:
		return w.samePayloadRender(a.Data(), b.Data())
	}
}

// listsEqual compares two list payloads element by element.
func (w *eqWalk) listsEqual(a, b []Value) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !nodeFamily(a[i].Parent()).Equal(nodeFamily(b[i].Parent())) || !w.valuesIn(a[i], b[i]) {
			return false
		}
	}
	return true
}

// mapsEqual compares two map payloads by keys and values.
func mapsEqual(a, b ReadMap) bool {
	var w eqWalk
	return w.end(w.mapsEqual(a, b))
}

func (w *eqWalk) mapsEqual(a, b ReadMap) bool {
	if a.Len() != b.Len() {
		return false
	}
	for _, k := range a.Keys() {
		aVal, _ := a.Get(k)
		bVal, ok := b.Get(k)
		if !ok {
			return false
		}
		if !nodeFamily(aVal.Parent()).Equal(nodeFamily(bVal.Parent())) || !w.valuesIn(aVal, bVal) {
			return false
		}
	}
	return true
}

// eqWalk is one equality comparison — by eq, by deq, by a type body's
// structure — and the count of how deep in the two values it is (depthWalk,
// value_depth.go). The three are one walk because they fall into each
// other: deq compares a type body as eq does, and eq a refinement as the
// structural comparison does.
//
// The rule is render's: a pair INSIDE the pair being compared goes through
// a counted step (deepIn, valuesIn), the pair the walk is AT through the
// body (deepEqual, valuesEqual, exactEqual). Every step answers false past
// the limit, and an equality is a conjunction — each caller returns false
// on a false — so the walk is over as soon as it is refused.
//
// asIs is UnifiedAsIsStrict's walk: a pair that is one container is equal
// without being read.
type eqWalk struct {
	depthWalk
	asIs bool
}

// end is the walk's answer where there is no error to return: a walk that
// stopped at the limit established nothing, and is not an equality.
func (w *eqWalk) end(equal bool) bool { return equal && !w.over }

// endStrict is the walk's answer where there is: a walk that stopped is the
// error — its own, or the refusal a render it fell to carried
// (depthWalk.refused).
func (w *eqWalk) endStrict(equal bool) (bool, error) {
	if w.over {
		return false, w.refused("")
	}
	return equal, nil
}

// sameString compares two values by their rendering — what deq falls to
// for a type-level operand with no content to read. A value nested past
// the limit has no rendering, only the marker every such value shares:
// the comparison is refused, not answered from it.
func (w *eqWalk) sameString(a, b Value) bool {
	r := renderWithin(&w.depthWalk)
	as, bs := r.strBody(a), r.strBody(b)
	if r.over {
		w.stopAs(&r.depthWalk)
		return false
	}
	return as == bs
}

// samePayloadRender compares two payloads by how they print, the
// comparison of last resort for a payload the kernel has no reading of. A
// payload that holds a value nested past the limit has no print: the
// comparison is refused, not answered from the marker.
func (w *eqWalk) samePayloadRender(a, b Payload) bool {
	r := renderWithin(&w.depthWalk)
	as, bs := r.payloadText(a), r.payloadText(b)
	if r.over {
		w.stopAs(&r.depthWalk)
		return false
	}
	return as == bs
}

// equalKind names the kernel comparison a Behavior's Equal is, as
// formatKind does for Format (render.go): a walk runs that comparison on
// its own count instead of calling Equal, which starts one.
type equalKind uint8

const (
	// equalLeaf: Equal compares the values by themselves — every Behavior
	// outside the kernel. It is called as it is.
	equalLeaf equalKind = iota
	// equalDefault: the kernel's structural comparison (valuesEqualDefault).
	equalDefault
	// equalXml: the XML family's.
	equalXml
)

// equalRouteOf is the kernel comparison b's Equal is, and the Behavior
// whose Equal is called where there is none — read as formatRouteOf reads
// Format: the kernel's Behaviors by their exact type, a Behavior from
// outside the kernel that says its Equal is another's (EqualDelegating)
// followed to that one, and a leaf for whatever is not named. The wrappers
// are a chain, read by a loop to its end, as formatRouteOf reads them.
func equalRouteOf(b TypeBehavior) (equalKind, TypeBehavior) {
	for {
		switch bt := b.(type) {
		case defaultBehavior, idealRootBehavior, typeMembershipBehavior, MemberUnifier,
			moduleTypeBehavior, listFormatBehavior, mapFormatBehavior,
			objectConvertBehavior, storeConvertBehavior, errorConvertBehavior,
			reachConvertBehavior, tableConvertBehavior,
			numberCompareBehavior, stringCompareBehavior, booleanCompareBehavior,
			atomCompareBehavior, wordCompareBehavior, scalarCompareBehavior:
			return equalDefault, b
		case xmlBehavior:
			return equalXml, b
		case *genParamUnifier, *schemaUnifier, *surfaceUnifier,
			*BindingBodyUnifier, *DepScalarUnifier, *DisjunctUnifier,
			*FnUndefUnifier, *NegationUnifier, *PredicateUnifier, *bareRefineUnifier:
			prev, _ := PrevBehavior(b)
			b = baseBehavior(prev)
			continue
		case EqualDelegating:
			if to := bt.DelegatesEqualTo(); to != nil {
				b = to
				continue
			}
		}
		return equalLeaf, b
	}
}

// equalBy compares a and b as the Behavior beh's Equal does, on the walk's
// count where beh is one of the kernel's comparisons.
func (w *eqWalk) equalBy(beh TypeBehavior, a, b Value) bool {
	kind, leaf := equalRouteOf(beh)
	switch kind {
	case equalDefault:
		return w.valuesEqualDefault(a, b)
	case equalXml:
		return w.xmlEqual(a, b)
	}
	return leaf.Equal(a, b)
}
