package pure

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// The quote words (InstallQuote, the set pure/quote): quote and codequote,
// which hold a value back from evaluation — a word as an Atom that records
// what its name was bound to, a list as data, and for codequote a paren as
// code; referent, which answers what an Atom's name refers to; reach, which
// builds a lens over a receiver from a key list; and word, which binds a
// value that splices where it is referenced.

var quoteNatives = []core.NativeFunc{
	{
		Name: "quote",

		Signatures: []core.Signature{
			{
				// /q captures the upcoming Word as an Atom for us; the
				// handler just marks it Quoted=true.
				//
				// RunInCheck for the same reason the TAny sibling below has
				// it, and it is the whole VALUE of quoting a name: /q hands
				// the handler a CONCRETE Atom, so running it yields the
				// actual quoted symbol instead of a bare Atom carrier, and a
				// consumer that reads the key gets one. `m dot (quote a)`
				// checked dynamic(Any) against a payload-free carrier while
				// the identical `m.a` checked Integer — the key was there to
				// be read and the model threw it away.
				Args:      []*core.Type{core.TAtom},
				QuoteArgs: map[int]bool{0: true},
				Impl:      core.Go(quoteWordHandler, core.RunInCheck()),
				Returns:   []*core.Type{core.TAtom}, BarrierPos: -1,
			},
			{
				Args:       []*core.Type{core.TAny},
				NoEvalArgs: map[int]bool{0: true},
				Impl:       core.Go(quoteAnyHandler, core.RunInCheck()),
				ReturnsFn:  core.ReturnsIdentity(0), BarrierPos: -1,
			},
		},
	},

	// `codequote` is `quote`'s code-capturing sibling: it also captures a
	// forward *paren* RAW (as a ParenExpr value) instead of evaluating it.
	// `quote (expr)` evaluates expr then quotes the result (the inert-value
	// idiom); `codequote (expr)` keeps the paren as code — the structural
	// quotability the macro layer wants. Words → atoms and lists → raw list
	// behave exactly like `quote`. See design/legacy/PAREN-REPRESENTATION.9.ignore §2.2.
	{
		Name: "codequote",

		Signatures: []core.Signature{
			{
				// RunInCheck for quote's reason, on quote's handler: the
				// header above promises "words → atoms … behave exactly like
				// `quote`", and a bare-word codequote takes the identical /q
				// capture through the identical quoteWordHandler. Leaving it
				// off made that promise false in check mode alone —
				// `m dot (codequote a)` stayed dynamic(Any) where
				// `m dot (quote a)` reads Integer (PR #351 review, Codex P2).
				Args:      []*core.Type{core.TAtom},
				QuoteArgs: map[int]bool{0: true},
				Impl:      core.Go(quoteWordHandler, core.RunInCheck()),
				Returns:   []*core.Type{core.TAtom}, BarrierPos: -1,
			},
			{
				Args:       []*core.Type{core.TAny},
				NoEvalArgs: map[int]bool{0: true},
				RawParens:  map[int]bool{0: true},
				Impl:       core.Go(quoteAnyHandler, core.RunInCheck()),
				ReturnsFn:  core.ReturnsIdentity(0), BarrierPos: -1,
			},
		},
	},

	// `reach <receiver> [keys]` builds a first-class Reach value (a lens)
	// programmatically: an inert (non-evaluating) dot-access over the
	// receiver with literal `get` segments. Unlike a parsed m.a.b (which
	// evaluates eagerly), a constructed reach is data you can inspect,
	// pass, and convert (see design/REACH.10.md §7). getr/computed segments
	// come from source via codequote; the list-encoding for them is TBD.
	{
		Name: "reach",

		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TAny, core.TList},
				NoEvalArgs: map[int]bool{1: true},
				Impl:       core.Go(reachHandler),
				Returns:    []*core.Type{core.TReach}, BarrierPos: -1,
			},
		},
	},

	// `word <value>` wraps its argument (unevaluated) in an __SP splice
	// marker. When the marker reaches the stack pointer its payload is
	// spliced in: a plain list contributes its top-level elements, any
	// other value contributes itself, and the result is re-stepped against
	// the live stack. `def name word value` binds the marker so a later
	// reference splices. The arg is NoEvalArgs so the body is stored raw.
	{
		Name: "word",

		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TAny},
				NoEvalArgs: map[int]bool{0: true},
				Impl:       core.Go(wordHandler),
				Returns:    []*core.Type{core.TAny}, BarrierPos: -1,
			},
		},
	},

	// `referent <atom>` is quote's inverse: what the atom's name refers to
	// (referentHandler).
	{
		Name: "referent",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TAtom}, Impl: core.Go(referentHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
		},
	},
}

// quoteWordHandler marks the captured atom (already converted from the
// upcoming Word by /q) as Quoted=true and, when its name is currently bound,
// snapshots the binding as the atom's referent — so a quoted name records
// what it referred to at quote time.
func quoteWordHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	v := args[0]
	core.SetQuoted(&v, true)
	captureAtomReferent(&v, r)
	return []core.Value{v}, nil
}

// quoteAnyHandler returns the value with Quoted=true, suppressing
// downstream auto-evaluation. Lists/maps are left structurally intact. An
// atom value additionally captures its referent (see quoteWordHandler).
func quoteAnyHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	v := args[0]
	core.SetQuoted(&v, true)
	captureAtomReferent(&v, r)
	return []core.Value{v}, nil
}

// captureAtomReferent gives this holder of an atom what its name is bound to
// now as its referent, when it has none yet and the name is bound.
// Non-atoms and already-captured atoms are left as they are.
func captureAtomReferent(v *core.Value, r *core.Registry) {
	name, err := core.AsAtom(*v)
	if err != nil {
		return
	}
	if _, has := core.AtomReferent(*v); has {
		return
	}
	if bound, ok := r.Defs.TopValue(name); ok {
		core.SetAtomReferent(v, bound)
	}
}

// referentHandler implements `referent`: given an atom, return what its name
// refers to. A captured snapshot (from `quote` or the load-time resolution
// pass) is returned as-is; otherwise the atom's name is resolved against the
// current bindings (the lazy fallback, which covers a bare `name/q` whose
// binding was made at runtime). An atom whose name is unbound is an error.
func referentHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	v := args[0]
	if ref, ok := core.AtomReferent(v); ok {
		return []core.Value{ref}, nil
	}
	name, err := core.AsAtom(v)
	if err != nil {
		return nil, r.BoruError("referent_error", "referent: expected an atom", "referent")
	}
	if bound, ok := r.Defs.Top(name); ok {
		return []core.Value{bound}, nil
	}
	return nil, r.BoruError("referent_error",
		fmt.Sprintf("referent: atom %q has no referent (name is unbound)", name), "referent")
}

// reachHandler builds an inert Reach over a receiver value (args[0]) and a
// key list (args[1], NOT evaluated). The list encodes one segment per key:
//
//   - a bare word / atom / string / number → a `get` (lenient) segment
//   - a `!` marker element → the NEXT key is a `getr` (strict) segment
//     (so `reach m [a !b]` ≡ m.a!.b — `!b` lexes as `! b`)
//   - a `(expr)` paren element → a computed segment (key evaluated at apply)
//
// e.g. `reach m [a !b (k)]` → an inert m.a!.b.(k) lens (data).
func reachHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	keys, err := core.RequireConcreteList(args[1], "reach")
	if err != nil {
		return nil, err
	}
	segs, err := decodeReachSegments(keys.Elems(), r)
	if err != nil {
		return nil, err
	}
	return []core.Value{core.NewReach(core.ReachInfo{Receiver: []core.Value{args[0]}, Segments: segs, Eval: false})}, nil
}

// decodeReachSegments turns a `reach` key list into Reach segments (see
// reachHandler for the encoding).
func decodeReachSegments(elems []core.Value, r *core.Registry) ([]core.ReachSeg, error) {
	segs := make([]core.ReachSeg, 0, len(elems))
	getrNext := false
	for _, el := range elems {
		if isReachBang(el) {
			getrNext = true
			continue
		}
		seg := core.ReachSeg{Getr: getrNext}
		getrNext = false
		if core.IsParenExpr(&el) {
			toks, _ := core.AsParenExpr(&el)
			seg.Computed = true
			seg.KeyExpr = toks
		} else {
			seg.KeyLit = el
		}
		segs = append(segs, seg)
	}
	if getrNext {
		return nil, r.BoruError("reach_error", "reach: trailing `!` with no following key", "reach")
	}
	return segs, nil
}

// isReachBang reports whether a key-list element is the `!` getr marker (a
// bare `!` lexes to a word; an atom `!` covers the quoted form).
func isReachBang(v core.Value) bool {
	if core.IsWord(&v) {
		w, _ := core.AsWord(&v)
		return w.Name == "!"
	}
	if core.IsAtom(v) {
		a, _ := core.AsAtom(v)
		return a == "!"
	}
	return false
}

// wordHandler wraps its (unevaluated) argument in an __SP splice marker. The
// splice itself happens later, when the marker reaches the engine pointer.
func wordHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewSplice(args[0])}, nil
}
