package pure

import (
	check "github.com/boru-lang/boru/check/go"

	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// accessorNatives covers strict-access words.
//
// `getr` is the strict variant of `get`: same arg order
// ([Key, Container]) but it returns an error when the parent is None
// or the key/index is missing, instead of silently returning None.
//
// Usage:
//
//	{a:1} getr a       → 1
//	getr a {a:1}       → 1
//	{a:1} b getr       → ERROR (key not found)
//	none a getr        → ERROR (parent is none)
//	[10,20] 5 getr     → ERROR (index out of bounds)
var accessorNatives = []core.NativeFunc{
	{
		Name: "getr",
		// getr EVALUATES its key (the strict sibling of `get`); the
		// bare-word-quoting atom sigs live on `dotr`, which the `!.` sugar
		// lowers to. `m getr "k"` / `m getr <int>` work; a literal field
		// name uses `dotr` (`m dotr a`).
		Signatures: stripQuoteArgs(accessorGetrSignatures()),
	},
	{
		Name: "dotr",
		// dotr is `getr` PLUS the bare-word-quoting atom sigs — the strict
		// (`!.`) dot-sugar target. `m!.a` ≡ `m dotr a` reads the literal
		// field "a" and raises if absent.
		Signatures: accessorGetrSignatures(),
	},
	{
		// `has` is the Boolean presence predicate — the missing third
		// sibling of `get` (None on miss) and `getr` (raise on miss):
		// "is this key/index BOUND, regardless of value", so a
		// present-but-None entry is distinguishable from an absent one
		// (decision DX report finding 3). TOTAL within its container
		// table: a missing key, an out-of-range index, a None parent,
		// or a type-literal container all answer false — it never
		// raises, so it composes inside if/filter/conditions.
		//
		//	{a:None} has 'a'     → true   (present, value is None)
		//	{a:1}    has 'b'     → false  (absent)
		//	[10,20]  has 1       → true
		//	none     has a/q     → false
		//
		// A pure presence reader. `has` EVALUATES its key exactly as `get`
		// does (2026-08-21, get-parity ruling): a bare bound word supplies
		// its value, an unbound bare word is an undefined_word error, and a
		// literal field name is spelled `'k'` or `k/q`. The TAtom overloads
		// still match an EVALUATED Atom key.
		Name: "has",

		Signatures: []core.Signature{
			// [Key | Node] — Map, List, Options, record-shape
			{Args: []*core.Type{core.TAtom, core.TNode}, BarrierPos: 1, Impl: core.Go(hasNodeHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TString, core.TNode}, BarrierPos: 1, Impl: core.Go(hasNodeHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TInteger, core.TNode}, BarrierPos: 1, Impl: core.Go(hasNodeHandler), Returns: []*core.Type{core.TBoolean}},
			// [Key | Class instance]
			{Args: []*core.Type{core.TAtom, core.TClass}, BarrierPos: 1, Impl: core.Go(hasObjectHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TString, core.TClass}, BarrierPos: 1, Impl: core.Go(hasObjectHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TAtom, core.TResource}, BarrierPos: 1, Impl: core.Go(hasObjectHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TString, core.TResource}, BarrierPos: 1, Impl: core.Go(hasObjectHandler), Returns: []*core.Type{core.TBoolean}},
			// [Key | Store]
			{Args: []*core.Type{core.TAtom, core.TStore}, BarrierPos: 1, Impl: core.Go(hasStoreHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TString, core.TStore}, BarrierPos: 1, Impl: core.Go(hasStoreHandler), Returns: []*core.Type{core.TBoolean}},
			// [Key | Node/Xml] — the three well-known fields (tag / attr
			// / cren) are BOUND on every Xml element, so `has` agrees
			// with what dot/get can read (NUR021: it used to answer
			// false for a field `dot` successfully returned); any other
			// key answers false. Wins over [Key | Node] by specificity.
			{Args: []*core.Type{core.TAtom, core.TXml}, BarrierPos: 1, Impl: core.Go(hasXmlHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TString, core.TXml}, BarrierPos: 1, Impl: core.Go(hasXmlHandler), Returns: []*core.Type{core.TBoolean}},
			// [Key | Module] — presence over the same descriptor lookup
			// get/getr read (NUR021). A module NAMESPACE is a plain Map
			// (facet-carrying), so it takes the [Key | Node] rows above;
			// hasNodeHandler answers the $name/$module synthetics there.
			{Args: []*core.Type{core.TAtom, core.TModule}, BarrierPos: 1, Impl: core.Go(hasModuleInstHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TString, core.TModule}, BarrierPos: 1, Impl: core.Go(hasModuleInstHandler), Returns: []*core.Type{core.TBoolean}},
			// [Key | None] — total: an absent parent answers false.
			// The Atom overload takes an EVALUATED atom key (`none has
			// a/q`, `(m get sub) has k/q`) — aligned with get/getr
			// since the 2026-08-21 get-parity ruling.
			{Args: []*core.Type{core.TAtom, core.TNone}, BarrierPos: 1, Impl: core.Go(hasNoneHandler), Returns: []*core.Type{core.TBoolean}},
			{Args: []*core.Type{core.TAny, core.TNone}, BarrierPos: 1, Impl: core.Go(hasNoneHandler), Returns: []*core.Type{core.TBoolean}},
		},
	},
}

// accessorGetrSignatures returns the full strict-read signature set shared by
// `getr` and `dotr`. `dotr` uses it verbatim (bare-word key quoted as a
// literal field — the `!.` sugar); `getr` uses the stripQuoteArgs variant
// (same overloads, QuoteArgs cleared: an evaluated Atom key still matches; a
// bare WORD is evaluated). One source keeps the two words from drifting.
func accessorGetrSignatures() []core.Signature {
	return []core.Signature{
		// [Key | Node] — key forward, container from stack
		// Field type narrows exactly as get's twin does (getNodeReturns);
		// the strict-read difference is the miss behaviour (raise vs none),
		// so a statically-provable miss over a concrete container is
		// flagged at check time (getrNodeReturns).
		{Args: []*core.Type{core.TAtom, core.TNode}, QuoteArgs: map[int]bool{0: true}, BarrierPos: 1, Impl: core.Go(getrMapHandler), ReturnsFn: getrNodeReturns},
		{Args: []*core.Type{core.TString, core.TNode}, BarrierPos: 1, Impl: core.Go(getrMapHandler), ReturnsFn: getrNodeReturns},
		{Args: []*core.Type{core.TInteger, core.TNode}, BarrierPos: 1, Impl: core.Go(getrMapHandler), ReturnsFn: returnsGetrIndexChecked},
		// [Key | Class instance] — strict field read (mirrors get's TClass
		// sigs; getrObjectHandler resolves the flat instance via
		// AsClassInstance and raises on a missing field). Field type
		// narrows from the schema via getObjectReturns, as get does; a
		// concrete key provably outside the CLOSED class schema is a
		// guaranteed runtime not_found, flagged by the getr wrapper.
		{Args: []*core.Type{core.TAtom, core.TClass}, QuoteArgs: map[int]bool{0: true}, BarrierPos: 1, Impl: core.Go(getrObjectHandler), ReturnsFn: getrObjectReturns},
		{Args: []*core.Type{core.TString, core.TClass}, BarrierPos: 1, Impl: core.Go(getrObjectHandler), ReturnsFn: getrObjectReturns},
		{Args: []*core.Type{core.TAtom, core.TResource}, QuoteArgs: map[int]bool{0: true}, BarrierPos: 1, Impl: core.Go(getrObjectHandler), Returns: []*core.Type{core.TAny}},
		{Args: []*core.Type{core.TString, core.TResource}, BarrierPos: 1, Impl: core.Go(getrObjectHandler), Returns: []*core.Type{core.TAny}},
		// [Key | Module] — descriptor fields. A module NAMESPACE is a
		// plain Map (facet-carrying) and takes the [Key | Node] rows
		// above; getrMapHandler answers its synthetics and raises the
		// module-flavored miss there.
		{Args: []*core.Type{core.TAtom, core.TModule}, QuoteArgs: map[int]bool{0: true}, BarrierPos: 1, Impl: core.Go(getrModuleInstHandler), ReturnsFn: moduleInstGetReturns},
		{Args: []*core.Type{core.TString, core.TModule}, BarrierPos: 1, Impl: core.Go(getrModuleInstHandler), ReturnsFn: moduleInstGetReturns},
		// [Key | Store] — strict store read (NUR021: mirrors get's TStore
		// sigs; the miss raises the family's not_found).
		{Args: []*core.Type{core.TAtom, core.TStore}, QuoteArgs: map[int]bool{0: true}, BarrierPos: 1, Impl: core.Go(getrStoreHandler), ReturnsFn: getStoreReturnsFn},
		{Args: []*core.Type{core.TString, core.TStore}, BarrierPos: 1, Impl: core.Go(getrStoreHandler), ReturnsFn: getStoreReturnsFn},
		// [Key | Node/Xml] — strict well-known-field read (NUR021: mirrors
		// get's TXml sigs; wins over the [Key | Node] rows by specificity
		// exactly as get's do, so `x!.tag` reads and an unknown field
		// raises not_found, mirrored statically by getrXmlReturns).
		// Covers FlexXml via conformance.
		{Args: []*core.Type{core.TAtom, core.TXml}, QuoteArgs: map[int]bool{0: true}, BarrierPos: 1, Impl: core.Go(getrXmlHandler), ReturnsFn: getrXmlReturns},
		{Args: []*core.Type{core.TString, core.TXml}, BarrierPos: 1, Impl: core.Go(getrXmlHandler), ReturnsFn: getrXmlReturns},
		// [Key | None]
		// Always raises not_found — never produces a value; a receiver the
		// checker KNOWS is None (a literal, a strict None carrier from a
		// statically-absent lenient read) flags the same error statically.
		// The atom row quotes a bare-word key as every other receiver's
		// does (NUR198's strict twin: `m.b!.c` raises the family's
		// not_found, not `undefined word: c`).
		{Args: []*core.Type{core.TAtom, core.TNone}, QuoteArgs: map[int]bool{0: true}, BarrierPos: 1, Impl: core.Go(getrNoneHandler), ReturnsFn: getrNoneReturns},
		{Args: []*core.Type{core.TAny, core.TNone}, BarrierPos: 1, Impl: core.Go(getrNoneHandler), ReturnsFn: getrNoneReturns},
	}
}

// ---- has handlers (the get lookups, returning presence as Boolean) ----

// listIndex answers i as an index into a list of length n when it is one.
// The test is made on the Integer the program gave, before it is narrowed
// to an int: on a 32-bit platform `int(i)` would wrap 4294967296 to 0 and
// read an element that index does not name.
func listIndex(i int64, n int) (int, bool) {
	if i < 0 || i >= int64(n) {
		return 0, false
	}
	return int(i), true
}

func hasNodeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	key := args[0]
	container := args[1]
	if !core.IsConcrete(&container) {
		return []core.Value{core.NewBoolean(false)}, nil
	}
	if key.Parent().ConformsTo(core.TInteger) {
		idx, _ := core.AsInteger(key)
		if list, _ := core.AsList(container); !list.IsNil() && container.Parent().ConformsTo(core.TList) {
			_, in := listIndex(idx, list.Len())
			return []core.Value{core.NewBoolean(in)}, nil
		}
		// Fall through to map lookup with stringified key (get parity).
	}
	k := core.GetKey(key)
	// A module namespace additionally answers its facet synthetics —
	// presence agrees with what get/getr can read (NUR021).
	if _, ok := moduleNSGetSynthetic(container, k); ok {
		return []core.Value{core.NewBoolean(true)}, nil
	}
	if m, _ := core.AsMap(container); m != nil {
		_, ok := m.Get(k)
		return []core.Value{core.NewBoolean(ok)}, nil
	}
	return []core.Value{core.NewBoolean(false)}, nil
}

func hasObjectHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	container := args[1]
	if !core.IsConcrete(&container) {
		return []core.Value{core.NewBoolean(false)}, nil
	}
	k := core.GetKey(args[0])
	if m, err := core.AsMutableMap(container); err == nil {
		_, found := m.Get(k)
		return []core.Value{core.NewBoolean(found)}, nil
	}
	if ri, err := core.AsResourceInstance(container); err == nil {
		_, ok := ri.GetField(k)
		return []core.Value{core.NewBoolean(ok)}, nil
	}
	oi, err := core.AsClassInstance(container)
	if err != nil {
		return []core.Value{core.NewBoolean(false)}, nil
	}
	_, ok := oi.GetField(k)
	return []core.Value{core.NewBoolean(ok)}, nil
}

func hasStoreHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	store, err := core.AsStore(args[1])
	if err != nil {
		return []core.Value{core.NewBoolean(false)}, nil
	}
	_, ok := store.Get(core.GetKey(args[0]))
	return []core.Value{core.NewBoolean(ok)}, nil
}

func hasNoneHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewBoolean(false)}, nil
}

// hasXmlHandler answers presence for the Xml well-known fields: tag /
// attr / cren are bound on every Xml element (they are exactly what
// dot/get/getr can read), anything else is false. Total — a type
// literal or non-Xml payload answers false.
func hasXmlHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	if _, _, _, ok := core.XmlParts(args[1]); !ok {
		return []core.Value{core.NewBoolean(false)}, nil
	}
	switch core.GetKey(args[0]) {
	case "tag", "attr", "cren":
		return []core.Value{core.NewBoolean(true)}, nil
	}
	return []core.Value{core.NewBoolean(false)}, nil
}

// hasModuleInstHandler answers presence over the SAME lookup the
// get/getr handlers read (moduleGet), so the three siblings agree on
// what is bound. Total — a type literal answers false where the getters
// raise. (Module NAMESPACE presence — export fields + synthetics — rides
// the plain-map hasNodeHandler above.)
func hasModuleInstHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	if !core.IsConcrete(&args[1]) {
		return []core.Value{core.NewBoolean(false)}, nil
	}
	_, ok := moduleGet(args[1], core.GetKey(args[0]))
	return []core.Value{core.NewBoolean(ok)}, nil
}

// returnsGetrIndexChecked is the check-mode ReturnsFn for the
// integer-index `getr` sig. It runs the static bounds check (a no-op
// for map/object containers and unknown-length carriers) and returns
// the container's element-type carrier. `getr` errors at runtime on an
// out-of-bounds list index, so a provably out-of-range literal —
// `[10 20] 5 getr` — is flagged at `boru check`.
func returnsGetrIndexChecked(args []core.Value, r *core.Registry) []core.Value {
	if len(args) >= 2 {
		check.CheckListIndex(r, args[0], args[1], "getr")
		return check.ReturnsListElemAt(1)(args, r)
	}
	return []core.Value{core.NewCarrier(core.TAny)}
}

// getrXmlReturns is the Xml twin of getrNodeReturns' strict-read
// static-miss contract: the Xml well-known field set is FIXED (tag /
// attr / cren — getrXmlHandler switches on nothing else), so a concrete
// literal key outside it is a GUARANTEED runtime not_found, flagged
// with the handler's byte-identical text. Unlike the map twin, the
// proof needs no concrete RECEIVER: check mode strips an Xml literal to
// a carrier, and the carrier's Xml-family static type suffices — the
// field set is fixed for the whole family, and the sig is a locked
// native, so no user overload can claim a subtype-tagged runtime value
// first (locked-first ordering; contrast the CoreDefault refinement
// escape booleanArithReturns must guard against). Known keys narrow to
// the handler's fixed result shapes (tag → String, attr → Map, cren →
// List); a computed key keeps the gradual dynamic(Any) the
// declared-Any sig produced before this mirror.
func getrXmlReturns(args []core.Value, r *core.Registry) []core.Value {
	dyn := []core.Value{core.NewDynamicCarrier(core.TAny)}
	if len(args) != 2 || !core.IsConcrete(&args[0]) {
		return dyn
	}
	switch k := core.GetKey(args[0]); k {
	case "tag":
		return []core.Value{core.NewCarrier(core.TString)}
	case "attr":
		return []core.Value{core.NewCarrier(core.TMap)}
	case "cren":
		return []core.Value{core.NewCarrier(core.TList)}
	default:
		// A bare `Xml` type literal in the value slot would signature-
		// error at runtime, not not_found — exclude it from the claim.
		if r != nil && r.Check.IsActive() && !core.IsBareTypeNode(&args[1]) {
			core.CheckAddUniqueDiagnostic(r, "not_found",
				fmt.Sprintf("getr: Xml has no field %q (tag / attr / cren)", k), "getr", args[0].Pos())
		}
		return dyn
	}
}

// getrNodeReturns is getNodeReturns plus the strict-read static-miss
// contract (the map/list twin of content's getrMicronReturns,
// basic/go/content/micron_access.go): getr means
// REQUIRED, so a miss the checker can prove — a concrete key absent from a
// concrete map, or a concrete list read with a non-integer key — is a
// guaranteed runtime error, flagged with the byte-identical getrMapHandler
// text. The miss is re-proved against the container directly (never
// inferred from the None carrier getNodeReturns returns) because a PRESENT
// key whose stored value is `none` produces the same carrier shape and
// succeeds at runtime. Everything non-concrete keeps getNodeReturns'
// gradual result.
func getrNodeReturns(args []core.Value, r *core.Registry) []core.Value {
	// A module NAMESPACE receiver (facet map) takes its own strict-read
	// model — raw export resolution, and a not_found TRAP for a provably
	// missing export — instead of the mutable-map miss diagnostic below.
	if out, ok := moduleNSGetrReturns(args, r); ok {
		return out
	}
	out := getNodeReturns(args, r)
	if r == nil || !r.Check.IsActive() || len(args) != 2 ||
		!core.IsConcrete(&args[0]) || !core.IsConcrete(&args[1]) {
		return out
	}
	key, container := args[0], args[1]
	if container.Parent().ConformsTo(core.TList) && !key.Parent().ConformsTo(core.TInteger) {
		core.CheckAddUniqueDiagnostic(r, "getr_error",
			fmt.Sprintf("getr: expected a map, got %s", container.Parent().String()), "getr", key.Pos())
		return out
	}
	if m, err := core.AsMap(container); err == nil && m != nil && container.Parent().ConformsTo(core.TMap) {
		if _, ok := m.Get(core.GetKey(key)); !ok {
			core.CheckAddUniqueDiagnostic(r, "not_found",
				fmt.Sprintf("getr: key %q not found in map", core.GetKey(key)), "getr", key.Pos())
		}
	}
	return out
}

// getrObjectReturns is getObjectReturns plus the strict-read static-miss
// contract for CLASS instances: a class schema is a closed field set (a
// runtime `set` cannot add fields — it rejects unknown names), so a
// concrete key the resolvable schema lacks is a guaranteed runtime
// not_found, flagged with getrObjectHandler's text. An unresolvable
// schema, a computed key, and every present field keep getObjectReturns'
// result unchanged.
func getrObjectReturns(args []core.Value, r *core.Registry) []core.Value {
	out := getObjectReturns(args, r)
	if r == nil || !r.Check.IsActive() || len(args) != 2 ||
		!core.IsConcrete(&args[0]) || args[1].Parent() == nil {
		return out
	}
	body, ok := r.TopTypeBody(args[1].Parent().Leaf())
	if !ok {
		return out
	}
	info, oerr := core.AsClassType(body)
	if oerr != nil {
		return out
	}
	if _, ok := info.AllFields().Get(core.GetKey(args[0])); !ok {
		core.CheckAddUniqueDiagnostic(r, "not_found",
			fmt.Sprintf("getr: field %q not found in object", core.GetKey(args[0])), "getr", args[0].Pos())
	}
	return out
}

// getrNoneReturns mirrors getrNoneHandler statically: the [Any|None] sig
// ALWAYS raises, so a receiver the checker knows is None — the `none`
// literal, or a strict (non-dynamic) None carrier from a statically-absent
// lenient read — flags the same not_found. A DYNAMIC None (an optimistic
// maybe-miss) stays silent; the residual model stays empty either way
// (the sig never produces a value).
func getrNoneReturns(args []core.Value, r *core.Registry) []core.Value {
	if r != nil && r.Check.IsActive() && len(args) == 2 &&
		core.IsNoneShape(args[1]) && !core.IsDynamic(&args[1]) {
		core.CheckAddUniqueDiagnostic(r, "not_found",
			"getr: parent is None — nothing to read a key from", "getr", args[0].Pos())
	}
	return []core.Value{}
}

// notFoundKeyError builds the strict-read not_found error with a
// did-you-mean suggestion over the container's actual keys (the
// diagnostics phase-4 hook: a typo'd key suggests its neighbours) and
// the key's source position, so the report points at the offending
// access.
func notFoundKeyError(r *core.Registry, detail, key string, keyPos core.SrcPos, keys []string) error {
	return buildNotFoundKeyError(r, detail, key, keyPos, keys)
}

// buildNotFoundKeyError is the shared not_found builder both the runtime
// handlers and the compile-time trap use, so the strict-read miss error
// is byte-identical across engines.
func buildNotFoundKeyError(r *core.Registry, detail, key string, keyPos core.SrcPos, keys []string) *core.BoruError {
	ae := core.MakeBoruErrorAt("not_found", detail, "getr", srcOf(r), "", keyPos)
	if s := core.DidYouMean(key, keys); s != "" {
		ae.Suggestions = append(ae.Suggestions, core.DiagSuggestion{Message: s})
	}
	return ae
}

// srcOf returns the registry's source text (for error excerpts), or "".
func srcOf(r *core.Registry) string {
	if r == nil {
		return ""
	}
	return r.Source
}

func getrMapHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	key := args[0]
	container := args[1]
	if !core.IsConcrete(&container) {
		return nil, r.BoruError("getr_error", "getr: cannot access property on type literal", "getr")
	}
	// Integer key on list.
	if key.Parent().ConformsTo(core.TInteger) {
		if list, _ := core.AsList(container); !list.IsNil() && container.Parent().ConformsTo(core.TList) {
			_as3, _ := core.AsInteger(key)
			// index_out_of_range is the code this very condition's
			// CHECK-MODE mirror emits (eng/go/indexcheck.go emitIndexOOB).
			// It was a bare fmt.Errorf, so `[1,2] dotr 9` produced an error
			// with NO code — nothing for `do […] error [dot code case …]` to
			// dispatch on, for the most ordinary indexing mistake there is.
			idx, in := listIndex(_as3, list.Len())
			if !in {
				return nil, r.BoruError("index_out_of_range",
					fmt.Sprintf("getr: index %d out of bounds (length %d)", _as3, list.Len()), "getr")
			}
			return []core.Value{list.Get(idx)}, nil
		}
	}
	k := core.GetKey(key)
	// A module namespace answers $name/$module from its facet, and a
	// missing export raises the module-flavored miss (the strict export
	// contract) instead of the generic map wording.
	if val, ok := moduleNSGetSynthetic(container, k); ok {
		return []core.Value{val}, nil
	}
	m, _ := core.AsMap(container)
	if m == nil {
		// Same code, same message, as this handler's own check-mode mirror
		// forty lines up (getrNodeReturns) — which was already coded while
		// the runtime path was not.
		return nil, r.BoruError("getr_error",
			fmt.Sprintf("getr: expected a map, got %s", container.Parent().String()), "getr")
	}
	val, ok := m.Get(k)
	if !ok {
		if core.ModuleNSOf(container) != nil {
			return nil, moduleNSGetrMiss(r, container, k, key.Pos())
		}
		return nil, notFoundKeyError(r, fmt.Sprintf("getr: key %q not found in map", k), k, key.Pos(), m.Keys())
	}
	return []core.Value{val}, nil
}

func getrObjectHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	key := args[0]
	container := args[1]
	if !core.IsConcrete(&container) {
		return nil, r.BoruError("getr_error", "getr: cannot access property on type literal", "getr")
	}
	k := core.GetKey(key)
	if m, err := core.AsMutableMap(container); err == nil {
		val, found := m.Get(k)
		if !found {
			return nil, notFoundKeyError(r, fmt.Sprintf("getr: key %q not found in object", k), k, key.Pos(), m.Keys())
		}
		return []core.Value{val}, nil
	}
	if ri, err := core.AsResourceInstance(container); err == nil {
		val, ok := ri.GetField(k)
		if !ok {
			return nil, notFoundKeyError(r, fmt.Sprintf("getr: field %q not found in resource", k), k, key.Pos(), ri.Fields.Keys())
		}
		return []core.Value{val}, nil
	}
	oi, _ := core.AsClassInstance(container)
	val, ok := oi.GetField(k)
	if !ok {
		return nil, notFoundKeyError(r, fmt.Sprintf("getr: field %q not found in object", k), k, key.Pos(), oi.Fields.Keys())
	}
	return []core.Value{val}, nil
}

func getrNoneHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return nil, r.BoruError("not_found", "getr: parent is None — nothing to read a key from", "getr")
}
