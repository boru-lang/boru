package process

import (
	"fmt"
	"sort"
	"strings"

	content "github.com/boru-lang/boru/basic/go/content"
	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/process/internal/patrun"
)

// Patrun — a mutable pattern→value dispatch table, backed by the vendored
// github.com/rjrodger/patrun trie (internal/patrun). A pattern
// is a Map of Scalar match-values; `find` returns the value of the MOST
// SPECIFIC pattern that subset-matches a subject — more matched keys win,
// unknown subject keys are ignored — in O(query-key-depth), independent of
// table size.
//
//	def routes (patrun)
//	add {a:1}     "A" routes
//	add {a:1 b:1} "B" routes
//	find {a:1}        routes      # → 'A'
//	find {a:1 b:1}    routes      # → 'B'   (specificity wins)
//	find {a:1 z:9}    routes      # → 'A'   (unknown key z ignored)
//	find {x:9}        routes      # → None
//
// patrun matches on map[string]string. boru match-values are SCALARS compared
// by string coercion (ValToString): 1 and "1" share a rule; 1.0 ("1.0") and
// true ("true") key on their own text. A non-scalar pattern value is a loud
// error. The stored value is any boru value — typically a function, making a
// Patrun a dispatch/router table — so it rides a side table keyed by the
// pattern's canonical signature (patrun's *string data is that signature).

// patrunRule is the boru side of one registered rule: the original pattern Map
// (for `patterns`), the stored value, and a pre-rendered "k=v,…" for Format.
type patrunRule struct {
	raw  core.Value
	val  core.Value
	disp string
}

// patrunMatcher wraps the vendored patrun trie plus a side table. The trie
// owns matching (it stores map[string]string patterns and a *string handle —
// the pattern's canonical signature); the side table maps that signature to
// the boru value and raw pattern, and `order` preserves insertion order for
// `patterns`. add/remove mutate in place; a Patrun Value wraps the pointer
// (ExtensionPayload), so mutation is visible through every copy.
type patrunMatcher struct {
	pm      *patrun.Patrun
	side    map[string]patrunRule
	order   []string
	valType *core.Type // the DECLARED type of every stored value (`patrun T`)
}

func newPatrunMatcher(valType *core.Type) *patrunMatcher {
	return &patrunMatcher{pm: patrun.New(), side: map[string]patrunRule{}, valType: valType}
}

// NewPatrun builds a fresh empty Patrun whose stored values are declared to be
// of type valType.
func NewPatrun(valType *core.Type) core.Value {
	return core.NewExtension(content.TPatrun, newPatrunMatcher(valType))
}

func asPatrun(v core.Value) (*patrunMatcher, bool) {
	ep, ok := v.Data().(core.ExtensionPayload)
	if !ok {
		return nil, false
	}
	m, ok := ep.Body.(*patrunMatcher)
	return m, ok
}

// InstallPatrun installs the Patrun words: patrun, find and patterns, and
// add and remove over a Patrun. The set is installed once per registry
// (core's Install), under "praxis/patrun".
func InstallPatrun(r *core.Registry) error {
	return r.Install("praxis/patrun", func(r *core.Registry) error {
		for _, n := range patrunNatives {
			r.RegisterNativeFunc(n)
		}
		return nil
	})
}

// patrunNatives is the Patrun words. `patrun` / `find` / `patterns` are
// new; `add` and `remove` carry a Patrun overload that FOLDS into the existing
// core words (upsertFnDef appends), disambiguated by the Patrun receiver type.
var patrunNatives = []core.NativeFunc{
	{
		Name: "patrun",
		Signatures: []core.Signature{
			// patrun T — a dispatch table whose every stored/matched value must
			// be a T (`patrun String`, `patrun Function`). `find` surfaces the
			// DECLARED T (∪ None on a miss), never a poisoned dynamic(Any).
			{Args: []*core.Type{core.TAny}, Impl: core.Go(patrunNewHandler), Returns: []*core.Type{content.TPatrun},
				ReturnsFn: patrunNewReturns, BarrierPos: -1},
		},
	},
	{
		Name: "add",
		Signatures: []core.Signature{
			// add PATTERN VALUE PATRUN — register a rule (in place). The VALUE
			// may be a fn (the dispatch-table pattern: `add {cmd:"sum"} (=>…)
			// pm`), which the handler STASHES in the patrun and never invokes on
			// the VM tape — so a PURE fn literal rides as an inert const
			// (CompileStoresFn; a capturing fn declines at isInertConst and falls
			// back, keeping its real binding).
			{Args: []*core.Type{core.TMap, core.TAny, content.TPatrun}, Impl: core.Go(patrunAddHandler), Returns: []*core.Type{},
				ReturnsFn: patrunAddReturns, BarrierPos: -1},
		},
	},
	{
		Name: "find",
		Signatures: []core.Signature{
			// find SUBJECT PATRUN {opts} — opts: {exact:Boolean}.
			{Args: []*core.Type{core.TMap, content.TPatrun, core.TMap}, Impl: core.Go(patrunFindHandler), Returns: []*core.Type{core.TAny},
				ReturnsFn: patrunFindReturns, BarrierPos: -1},
			// find SUBJECT PATRUN
			{Args: []*core.Type{core.TMap, content.TPatrun}, Impl: core.Go(patrunFindHandler), Returns: []*core.Type{core.TAny},
				ReturnsFn: patrunFindReturns, BarrierPos: -1},
		},
	},
	{
		Name: "remove",
		Signatures: []core.Signature{
			// remove PATTERN PATRUN — delete a rule by its pattern (in place).
			{Args: []*core.Type{core.TMap, content.TPatrun}, Impl: core.Go(patrunRemoveHandler), Returns: []*core.Type{}, BarrierPos: -1},
		},
	},
	{
		Name: "patterns",
		Signatures: []core.Signature{
			// patterns PATRUN — the registered rules as [{pattern value} …].
			{Args: []*core.Type{content.TPatrun}, Impl: core.Go(patrunPatternsHandler), Returns: []*core.Type{core.TList}, BarrierPos: -1},
		},
	},
}

func patrunNewHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{NewPatrun(patrunValType(args))}, nil
}

// patrunValType extracts the declared value type from `patrun T`'s type-literal
// argument, defaulting to TAny defensively (the no-signature recovery may call
// with a short window).
func patrunValType(args []core.Value) *core.Type {
	if len(args) >= 1 {
		if t := core.ValueType(args[0]); t != nil {
			return t
		}
	}
	return core.TAny
}

// ---- check-mode shape twins (design/legacy/checker-precision-fronts.0.ignore §2) ----
//
// A Patrun is a store-class container: a mutable dispatch table whose
// stored values are unreachable to the checker — `find` declared the
// honest dynamic(Any) hatch. Per-creation-site shaping recovers a BOUND
// without touching that epistemics: `patrun` mints an abstract
// StoreShapeInfo in check mode, `add` joins the WRITTEN VALUE's type
// into its unkeyed join (patterns are map-shaped, not string keys — the
// join is over values, the exact analogue of a typed list's element
// join), and `find` surfaces dynamic(join ∪ None) — a gradual bound,
// never a proof, since WHICH rule matches is runtime dispatch. A
// dispatch-bearing stored value (the lambda-router pattern, whose
// reader re-dispatches the found fn) POISONS the join and find keeps
// today's dynamic(Any) — the pinned patrun.tsv:40 residual is
// deliberately unchanged.

func patrunNewReturns(args []core.Value, r *core.Registry) []core.Value {
	if r == nil {
		return []core.Value{core.NewCarrier(content.TPatrun)}
	}
	c := core.NewStoreShapeCarrier(content.TPatrun, 0)
	if ss, ok := check.StoreShapeOf(c); ok {
		ss.DeclaredVal = patrunValType(args) // the declared value type rides the shape
	}
	return []core.Value{c}
}

func patrunAddReturns(args []core.Value, r *core.Registry) []core.Value {
	// The stored value's type is DECLARED at construction, so `add` no longer
	// INFERS it — but a CONCRETE value the checker can prove is not the declared
	// type is a static error (the mirror of patrunAddHandler's runtime guard),
	// so the checker flags `add {a:1} 5 (patrun String)` rather than deferring
	// the whole class to runtime. Abstract / carrier values can't be proven and
	// stay a runtime check.
	if r != nil && len(args) >= 3 {
		if ss, ok := check.StoreShapeOf(args[2]); ok && ss.DeclaredVal != nil &&
			!ss.DeclaredVal.Equal(core.TAny) && core.IsConcrete(&args[1]) && !args[1].Is(ss.DeclaredVal) {
			// A proven-concrete wrong-typed value is a GUARANTEED runtime
			// error mirror of patrunAddHandler's guard — stamped and deduped
			// through the helper (NUR058).
			core.CheckAddUniqueDiagnostic(r, "patrun_error",
				fmt.Sprintf("add: value must be a %s, got %s", ss.DeclaredVal.Leaf(), args[1].Parent().String()),
				"add", args[1].Pos())
		}
	}
	return nil
}

func patrunFindReturns(args []core.Value, r *core.Registry) []core.Value {
	if r != nil && len(args) >= 2 {
		if ss, ok := check.StoreShapeOf(args[1]); ok && ss.DeclaredVal != nil {
			// A typed table: surface the DECLARED element type ∪ None (an
			// unmatched subject reads None, patrunFindHandler's miss path). No
			// poisoning — the type is a declaration, not an inference.
			bound := core.JoinCarriers(core.NewCarrier(ss.DeclaredVal), core.NewCarrier(core.TNone))
			return []core.Value{core.NewDynamicCarrierValue(bound)}
		}
	}
	return []core.Value{core.NewDynamicCarrier(core.TAny)} // unshaped fallback (recovery / no shape)
}

func patrunAddHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	m, ok := asPatrun(args[2])
	if !ok {
		return nil, r.BoruError("patrun_error", "add: expected a Patrun, got "+args[2].Parent().String(), "add")
	}
	if m.valType != nil && !m.valType.Equal(core.TAny) && !args[1].Is(m.valType) {
		return nil, r.BoruErrorHint("patrun_error",
			fmt.Sprintf("add: value must be a %s, got %s", m.valType.Leaf(), args[1].Parent().String()),
			"add", "this Patrun was declared `patrun "+m.valType.Leaf()+"` — its stored values must be that type")
	}
	pat, keys, sig, err := coercePattern(args[0], "add", r)
	if err != nil {
		return nil, err
	}
	if _, exists := m.side[sig]; !exists {
		m.order = append(m.order, sig)
	}
	m.side[sig] = patrunRule{raw: args[0], val: args[1], disp: patrunDisp(keys, pat)}
	h := sig
	m.pm.Add(pat, &h)
	return nil, nil
}

func patrunFindHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	m, ok := asPatrun(args[1])
	if !ok {
		return nil, r.BoruError("patrun_error", "find: expected a Patrun, got "+args[1].Parent().String(), "find")
	}
	exact := false
	if len(args) == 3 {
		b, err := patrunOptBool(args[2], "exact")
		if err != nil {
			return nil, r.BoruError("patrun_error", "find: "+err.Error(), "find")
		}
		exact = b
	}
	subj, err := coerceSubject(args[0], "find")
	if err != nil {
		return nil, err
	}
	var h *string
	var found bool
	if exact {
		h, found = m.pm.FindExact(subj)
	} else {
		h, found = m.pm.Find(subj)
	}
	if !found || h == nil {
		return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
	}
	rule, ok := m.side[*h]
	if !ok {
		return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
	}
	return []core.Value{rule.val}, nil
}

func patrunRemoveHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	m, ok := asPatrun(args[1])
	if !ok {
		return nil, r.BoruError("patrun_error", "remove: expected a Patrun, got "+args[1].Parent().String(), "remove")
	}
	pat, _, sig, err := coercePattern(args[0], "remove", r)
	if err != nil {
		return nil, err
	}
	if _, exists := m.side[sig]; exists {
		delete(m.side, sig)
		for i, s := range m.order {
			if s == sig {
				m.order = append(m.order[:i], m.order[i+1:]...)
				break
			}
		}
		m.pm.Remove(pat)
	}
	return nil, nil
}

func patrunPatternsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	m, ok := asPatrun(args[0])
	if !ok {
		return nil, r.BoruError("patrun_error", "patterns: expected a Patrun, got "+args[0].Parent().String(), "patterns")
	}
	out := make([]core.Value, 0, len(m.order))
	for _, sig := range m.order {
		rule := m.side[sig]
		row := core.NewOrderedMap()
		row.Set("pattern", rule.raw)
		row.Set("value", rule.val)
		out = append(out, core.NewMap(row))
	}
	return []core.Value{core.NewList(out)}, nil
}

// ---- coercion ----

// coercePattern coerces a pattern Map to patrun's map[string]string plus the
// sorted keys and a canonical signature (the trie's *string handle). Every
// match-value must be a concrete Scalar; anything else is a loud error (unlike
// patrun-JS, which silently stringifies objects).
func coercePattern(pv core.Value, op string, r *core.Registry) (map[string]string, []string, string, error) {
	mp, err := core.RequireConcreteMap(pv, op)
	if err != nil {
		return nil, nil, "", err
	}
	mkeys := mp.Keys()
	pat := make(map[string]string, len(mkeys))
	for _, k := range mkeys {
		val, _ := mp.Get(k)
		if !core.IsConcrete(&val) || !val.Parent().ConformsTo(core.TScalar) {
			return nil, nil, "", r.BoruErrorHint("patrun_error",
				fmt.Sprintf("%s: pattern value for %q must be a Scalar, got %s", op, k, val.Parent().String()),
				op, "patterns match on scalar values (Integer/Float/String/Boolean/Atom)")
		}
		pat[k] = core.ValToString(val)
	}
	keys := append([]string(nil), mkeys...)
	sort.Strings(keys)
	return pat, keys, patrunSig(keys, pat), nil
}

// coerceSubject coerces a subject Map to patrun's map[string]string, keeping
// only its scalar values (a non-scalar subject value is not matchable, so it
// is skipped rather than erroring — only patterns are strict).
func coerceSubject(sv core.Value, op string) (map[string]string, error) {
	mp, err := core.RequireConcreteMap(sv, op)
	if err != nil {
		return nil, err
	}
	subj := make(map[string]string, len(mp.Keys()))
	for _, k := range mp.Keys() {
		val, _ := mp.Get(k)
		if core.IsConcrete(&val) && val.Parent().ConformsTo(core.TScalar) {
			subj[k] = core.ValToString(val)
		}
	}
	return subj, nil
}

// patrunSig is the canonical, collision-free signature of a coerced pattern:
// sorted key\x00value\x00 pairs. It is the trie's *string handle and the side
// table key, so distinct coerced patterns map to distinct rules and identical
// ones overwrite.
func patrunSig(keys []string, pat map[string]string) string {
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte(0)
		b.WriteString(pat[k])
		b.WriteByte(0)
	}
	return b.String()
}

// patrunDisp renders a coerced pattern as "k=v,k=v" for Format.
func patrunDisp(keys []string, pat map[string]string) string {
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(pat[k])
	}
	return b.String()
}

func patrunOptBool(opts core.Value, key string) (bool, error) {
	m, _ := core.AsMap(opts)
	if m == nil {
		return false, nil
	}
	v, ok := m.Get(key)
	if !ok {
		return false, nil
	}
	b, err := v.AsConcreteBoolean()
	if err != nil {
		return false, fmt.Errorf("opts.%s: %w", key, err)
	}
	return b, nil
}

// ---- behavior ----

// FormatPatrun renders the matcher as "Patrun(k=v,… -> value; …)" in
// insertion order — the delegation seam content.PatrunBehavior formats
// through (the type identity and Behavior shell moved to basic/go with
// the Ideal/Patrun registration; the matcher stays here with the words).
// A rule's value is any value, the Patrun itself among them through a flex
// map: each is rendered as ValToString renders it, a level below the
// Patrun, as a step of the walk w that reached it, and past
// core.MaxValueDepth the walk is over — the text is then not the Patrun's,
// and the walk refuses it.
func (m *patrunMatcher) FormatPatrun(w *core.ValueWalk) string {
	if len(m.order) == 0 {
		return "Patrun()"
	}
	var b strings.Builder
	b.WriteString("Patrun(")
	for i, sig := range m.order {
		if i > 0 {
			b.WriteString("; ")
		}
		rule := m.side[sig]
		b.WriteString(rule.disp)
		b.WriteString(" -> ")
		if !w.Enter() {
			return ""
		}
		b.WriteString(w.ValToString(rule.val))
		w.Leave()
	}
	b.WriteByte(')')
	return b.String()
}
