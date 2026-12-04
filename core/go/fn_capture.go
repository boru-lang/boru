package core

import (
	"sort"
)

// frameStateWords are the words whose execution can install a binding in
// the CURRENT def scope, construct an inner fn (which reads the enclosing
// fn baseline), or run opaque dynamic code in scope. A fn body that
// contains none of them (scanning through code lists, parens and interp
// expressions, but not quoted data or already-built inner closures)
// provably creates no body-local defs and constructs no inner fn — so its
// frame needs neither the def-cleanup snapshot nor the fn baseline
// snapshot. The set is deliberately generous: an omission would over-skip
// and leak, so err toward keeping frame state (the closure/def/each tests
// exercise every entry). See buildFnBodyHandler and
// design/legacy/INTERPRETER-SPEED-PLAN.10.ignore #5.
var frameStateWords = map[string]bool{
	"def": true, "undef": true, // bind / unbind in scope
	"fn": true, "afn": true, // construct an inner fn (reads baseline)
	"do": true, "call": true, "eval": true, // run code in the current scope
	"var":    true,                                 // scoped temporaries desugar to def
	"word":   true,                                 // splice unevaluated code into the stream
	"module": true, "import": true, "export": true, // module-scope binding
	"usurp": true, "behave": true, // word / type-behavior modification
	// NOT listed: `unpack`. It binds from Go, outside a leaf frame's
	// sight, and that is the pinned discipline — a fn-body unpack rebinds
	// an outer name past the call on both lanes
	// (lang/go TestUnpackUnprovenSourceCompiles). Listing it here would
	// make the frame clean those bindings up and diverge from the VM.
}

// bodyNeedsFrameState reports whether a fn body may install a body-local
// def or construct an inner fn during execution — i.e. whether its frame
// needs the two DefTable snapshots (fn baseline + def-cleanup). It is a
// conservative over-approximation: any frameStateWords occurrence, at any
// code depth, forces the snapshots. Reuses the vetted WalkBodyWords
// recursion (skips quoted data and nested closures).
//
// A bare body Word can HIDE a frameStateWord: a `word`-macro (an __SP
// splice binding, `def m word [fn …]`) splices its payload inline into
// THIS frame and runs it against the live stack, so a macro whose
// expansion constructs an inner fn or installs a def needs the baseline
// exactly as a literal `fn`/`def` would — but the body only shows the
// macro's name. So resolve each body Word against r: if it is bound to a
// splice, walk the macro's payload too (recursively, with a cycle guard).
// Macro-ness is judged at construction time, consistent with the rest of
// the frame-state analysis; a word unbound or non-macro here is treated as
// non-macro (the same assumption recursion's forward refs rely on).
//
// The walk counts its depth (value_depth.go): a body a program built at run
// time can nest past MaxValueDepth, and one that does is walked to the limit
// and no further. The answer for it is yes — the frame state is what a body
// that might bind needs, so the walk that could not see the whole body
// keeps it. A macro's payload is walked a level below the word that names
// it, on the same count: a chain of macros, each naming the next, is as
// deep as the walk goes into it, as a list's elements are.
func bodyNeedsFrameState(r *Registry, body []Value) bool {
	needs := false
	var seen map[string]bool // guards mutually-recursive macros; built on the first splice word
	var dw depthWalk
	var walk func([]Value)
	walk = func(toks []Value) {
		walkBodyTokens(&dw, toks, func(w WordInfo, _ Value) {
			if needs {
				return
			}
			if frameStateWords[w.Name] {
				needs = true
				return
			}
			if r == nil || seen[w.Name] {
				return
			}
			bound, ok := r.Defs.TopValue(w.Name)
			if !ok {
				return
			}
			// A name bound to a binding word's VALUE — `def mydef def/v`, a
			// module wrapper delegating to one, a word-extension clone of one
			// — installs into this frame exactly as the word itself would,
			// so it is the word for this rule (Codex P1 on #532: the CallBoru
			// path's unconditional snapshots used to cover the alias).
			if fd, isFn := bound.Data().(*FnDefInfo); isFn && fnValueIsBindingWord(r, fd) {
				needs = true
				return
			}
			info, ok := bound.Data().(SpliceInfo)
			if !ok {
				return
			}
			if seen == nil {
				seen = map[string]bool{}
			}
			seen[w.Name] = true
			if dw.enter() {
				walk(SpliceExpand(info.Data))
				dw.leave()
			}
		}, func(info SugarInfo, _ Value) {
			// A sugar marker steps as its bound role word (a `=>` marker
			// IS the afn construction) — judge it by the word the registry
			// would lower it to. An unbound role errors before it could
			// construct anything, so it needs no frame state.
			if needs {
				return
			}
			if name, bound := r.SugarWord(info.Kind); bound && frameStateWords[name] {
				needs = true
			}
		})
	}
	walk(body)
	return needs || dw.over
}

// WalkBodyWords recursively visits every bare Word in a fn body's
// value stream, invoking callback for each. Used by computeCaptures
// to enumerate the names a body references at construction time.
//
// Walks INTO: nested lists (auto-eval or quoted), paren-expr
// payloads, interpolated-string expression parts. Does NOT walk into
// quoted lists (they're data), nor into nested FnDefInfo payloads
// (those are inner closures with their own capture computation).
//
// The walker is strictly read-only — it does not mutate body or
// registry state.
//
// It counts its depth (value_depth.go). A body is a value, and one a program
// built at run time can nest past MaxValueDepth; it is walked to the limit
// and no further, and the walk that stopped is counted (ValueDepthRefusals).
// It has no error to return, so it is for a caller that can do with the
// words it was given; one whose answer must be the whole body's uses
// WalkBodyWordsStrict.
func WalkBodyWords(body []Value, callback func(WordInfo, Value)) {
	var w depthWalk
	walkBodyTokens(&w, body, callback, nil)
}

// WalkBodyWordsStrict is WalkBodyWords with the refusal of a body nested past
// MaxValueDepth as the `evaluation_limit` error (ValueTooDeep): the callback
// has then been given the words down to the limit, and no answer built from
// them is the body's.
func WalkBodyWordsStrict(body []Value, callback func(WordInfo, Value)) error {
	var w depthWalk
	walkBodyTokens(&w, body, callback, nil)
	return w.refused("")
}

// walkBodyTokens is WalkBodyWords plus an optional sugar-marker
// callback: sugarCB (when non-nil) fires for every Word/__SG marker
// the walk reaches, in addition to the word emissions. Frame-state
// analysis uses it to see the constructions a marker will lower to
// (a `=>` marker is an afn construction the word walk can no longer
// observe).
//
// w counts how deep in the body the walk is: the body's own tokens are at its
// level, and everything a token holds — a list's elements, a map's members, a
// paren's tokens, a marker's streams — a level further in (walkBodyIn). Once
// the walk is over it returns at once, and no callback is called again.
func walkBodyTokens(w *depthWalk, body []Value, callback func(WordInfo, Value), sugarCB func(SugarInfo, Value)) {
	for i := range body {
		if w.over {
			return
		}
		walkBodyValue(w, body[i], callback, sugarCB)
	}
}

// walkBodyIn walks the tokens a value holds, a level down.
func walkBodyIn(w *depthWalk, toks []Value, callback func(WordInfo, Value), sugarCB func(SugarInfo, Value)) {
	if !w.enter() {
		return
	}
	walkBodyTokens(w, toks, callback, sugarCB)
	w.leave()
}

// walkBodyOneIn walks one value a value holds — a map's member, a marker's
// head — a level down.
func walkBodyOneIn(w *depthWalk, v Value, callback func(WordInfo, Value), sugarCB func(SugarInfo, Value)) {
	if !w.enter() {
		return
	}
	walkBodyValue(w, v, callback, sugarCB)
	w.leave()
}

func walkBodyValue(w *depthWalk, v Value, callback func(WordInfo, Value), sugarCB func(SugarInfo, Value)) {
	// Quoted values are data — skip.
	if IsQuoted(&v) {
		return
	}
	// Bare Word: emit.
	if IsWord(&v) {
		wi, _ := AsWord(&v)
		callback(wi, v)
		return
	}
	// Sugar marker: report it to the marker callback, then walk the
	// value streams it carries (an Angle marker's gen-params head and
	// use-site type args re-enter the body when the engine lowers the
	// marker, so the words inside them are genuine body references).
	if info, ok := AsSugar(v); ok && IsSugar(&v) {
		if sugarCB != nil {
			sugarCB(info, v)
		}
		if info.Head.Parent() != nil {
			walkBodyOneIn(w, info.Head, callback, sugarCB)
		}
		walkBodyIn(w, info.Items, callback, sugarCB)
		return
	}
	// Nested FnDefInfo: opaque. Its captures were resolved at its
	// own construction; don't descend.
	if _, ok := v.Data().(*FnDefInfo); ok {
		return
	}
	// List payload: recurse.
	if v.Parent().Equal(TList) && v.Data() != nil {
		lst, _ := AsList(v)
		walkBodyIn(w, lst.Elems(), callback, sugarCB)
		return
	}
	// Paren-expr payload (stored inside map values when a paren
	// group appears as a data position): walk the inner tokens.
	if IsParenExpr(&v) {
		toks, _ := AsParenExpr(&v)
		walkBodyIn(w, toks, callback, sugarCB)
		return
	}
	// Interpolated string: walk each expression part.
	if IsInterpString(&v) {
		parts, _ := AsInterpString(v)
		for _, p := range parts {
			walkBodyIn(w, p.Expr, callback, sugarCB)
		}
		return
	}
	// Interpolated XML literal: walk every ${...} expression in the
	// skeleton (attribute values and child holes, recursively) so a
	// closure over `<p>${x}</p>` captures `x`.
	if IsXmlInterp(&v) {
		tmpl, _ := AsXmlInterp(v)
		walkXmlTmplExprs(w, tmpl, callback, sugarCB)
		return
	}
	// Map payload: walk each value (keys are strings, not Words).
	if v.Parent().Equal(TMap) && v.Data() != nil {
		m, _ := AsMap(v)
		if m == nil {
			return
		}
		for _, key := range m.Keys() {
			mv, _ := m.Get(key)
			walkBodyOneIn(w, mv, callback, sugarCB)
		}
		return
	}
	// Reach (`.`/`!.` access, e.g. `e.code`, `m.a.(k)`): the receiver is a
	// value/word stream and a computed key is an expression. Walk both so a
	// name used ONLY as a reach receiver (`e1.code`) or inside a computed key
	// (`m.(k)`) is still seen — both for closure-capture analysis (a closure
	// over `x.field` must capture `x`) and for check-mode use-recording (the
	// receiver `def` is genuinely used). Literal bare-word keys (`.code`) are
	// field names, not references, and are NOT walked.
	if IsReach(&v) {
		if info, err := AsReach(&v); err == nil {
			walkBodyIn(w, info.Receiver, callback, sugarCB)
			for _, seg := range info.Segments {
				walkBodyIn(w, seg.KeyExpr, callback, sugarCB)
			}
		}
		return
	}
	// All other shapes (numbers, strings, booleans, atoms, type
	// literals, markers): nothing to capture.
}

// walkXmlTmplExprs walks every ${...} expression token in an XML
// interpolation skeleton — attribute values and child holes — recursing
// into nested child templates, so closure-capture analysis sees the word
// references inside a `<tag attr=${e}>${e2}</tag>` literal. An expression is
// a level inside the element that holds it, and a child element a level
// inside its parent, on the walk's count.
func walkXmlTmplExprs(w *depthWalk, t XmlTmpl, callback func(WordInfo, Value), sugarCB func(SugarInfo, Value)) {
	for _, a := range t.Attr {
		for _, p := range a.Parts {
			walkBodyIn(w, p.Expr, callback, sugarCB)
		}
	}
	for _, c := range t.Cren {
		switch c.Kind {
		case XmlCrenExpr:
			walkBodyIn(w, c.Expr, callback, sugarCB)
		case XmlCrenChild:
			if c.Child != nil && w.enter() {
				walkXmlTmplExprs(w, *c.Child, callback, sugarCB)
				w.leave()
			}
		}
	}
}

// ComputeCaptures walks a single fn-sig body and returns the list of
// enclosing-fn-local bindings the body references. Returns nil at top
// level (no enclosing fn → no captures) or when no body Word resolves
// to an enclosing-fn local. Result is sorted by name for deterministic
// install order at dispatch.
//
// Capture rule: name is captured iff (1) the name is currently bound
// in r.Defs AND (2) Depth(name) > baseline[name] where baseline is the
// innermost TopFnBaseline. Names not bound (forward refs / recursion),
// names bound at module/global scope (Depth ≤ baseline), and the sig's
// own named params are all skipped.
//
// The captures are part of what the fn IS, so the walk must see the whole
// body: a body a program built at run time that nests past MaxValueDepth is
// refused with the `evaluation_limit` error (ValueTooDeep) rather than given
// the captures of the part the walk could reach — a word past the limit can
// still be run, since evaluation is bounded by its own count
// (evalstack.go), and would read its name where the fn is called, not where
// it was made.
func ComputeCaptures(r *Registry, sig *FnSig) ([]CapturedBinding, error) {
	if r == nil {
		return nil, nil
	}
	baseline := r.TopFnBaseline()
	if baseline == nil {
		return nil, nil
	}
	paramNames := make(map[string]bool, len(sig.Params))
	for _, p := range sig.Params {
		if p.Name != "" {
			paramNames[p.Name] = true
		}
	}
	// Names bound by a `def NAME …` (or `var [[NAME …] …]`) INSIDE this body are
	// the body's OWN locals — the closure-body compile promotes them to frame
	// slots, so they are never captures, even though an analysis sub-engine run of
	// the body leaves them bound in r ABOVE the enclosing-fn baseline (which would
	// otherwise make the depth check below grab them). This is the each/closure
	// body-local-value-def leaf: an each body `[def j (cur get 0) j]` must capture
	// only `cur` (the genuine enclosing binding), not its own `j`.
	bodyLocals := map[string]bool{}
	if err := collectBodyLocalDefsStrict(sig.Body(), bodyLocals); err != nil {
		return nil, err
	}
	seen := map[string]Value{}
	err := WalkBodyWordsStrict(sig.Body(), func(w WordInfo, _ Value) {
		if w.Name == "" || paramNames[w.Name] || bodyLocals[w.Name] {
			return
		}
		if _, dup := seen[w.Name]; dup {
			return
		}
		v, ok := r.Defs.Top(w.Name)
		if !ok {
			return
		}
		if r.Defs.Depth(w.Name) <= baseline[w.Name] {
			return
		}
		seen[w.Name] = v
	})
	if err != nil {
		return nil, err
	}
	if len(seen) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]CapturedBinding, len(names))
	for i, n := range names {
		out[i] = CapturedBinding{Name: n, Value: seen[n]}
	}
	return out, nil
}

// collectBodyLocalDefs gathers the names a body binds for ITSELF — `def NAME …`
// at any non-closure depth, plus `var [[NAME …] …]` temporaries — into locals.
// These are frame-locals of the body being analysed, NOT captures (see
// ComputeCaptures). It recurses into list / paren tokens but NOT into a nested
// FnDefInfo (an inner closure owns its own locals + capture analysis), mirroring
// walkBodyValue's descent rules.
//
// It counts its depth as walkBodyValue does: a body nested past MaxValueDepth
// is walked to the limit and no further, and the walk that stopped is counted
// (ValueDepthRefusals).
func CollectBodyLocalDefs(body []Value, locals map[string]bool) {
	var w depthWalk
	collectBodyLocalDefs(&w, body, locals)
}

// collectBodyLocalDefsStrict is CollectBodyLocalDefs with the refusal of a
// body nested past MaxValueDepth as the `evaluation_limit` error.
func collectBodyLocalDefsStrict(body []Value, locals map[string]bool) error {
	var w depthWalk
	collectBodyLocalDefs(&w, body, locals)
	return w.refused("")
}

// collectBodyLocalDefs is CollectBodyLocalDefs on the walk w: a list's
// elements and a paren's tokens are a level down.
func collectBodyLocalDefs(w *depthWalk, body []Value, locals map[string]bool) {
	for i := 0; i < len(body) && !w.over; i++ {
		v := body[i]
		if IsQuoted(&v) {
			continue
		}
		if _, isFn := v.Data().(*FnDefInfo); isFn {
			continue // nested closure: its defs are its own
		}
		if wi, err := AsWord(&v); err == nil {
			switch wi.Name {
			case "def":
				// def NAME … — NAME is the next bare-word token.
				if i+1 < len(body) {
					if nw, nerr := AsWord(&body[i+1]); nerr == nil && nw.Name != "" {
						locals[nw.Name] = true
					}
				}
			case "var":
				// var [[NAME …] body] — the decl list's first element holds the
				// temporary names; they desugar to `def NAME` at run time.
				if i+1 < len(body) && body[i+1].Parent().Equal(TList) && body[i+1].Data() != nil {
					if outer, lerr := AsList(body[i+1]); lerr == nil {
						elems := outer.Elems()
						if len(elems) > 0 && elems[0].Parent().Equal(TList) && elems[0].Data() != nil {
							if decls, derr := AsList(elems[0]); derr == nil {
								for _, d := range decls.Elems() {
									if dw, dwe := AsWord(&d); dwe == nil && dw.Name != "" {
										locals[dw.Name] = true
									}
								}
							}
						}
					}
				}
			}
		}
		var inner []Value
		if v.Parent().Equal(TList) && v.Data() != nil {
			if lst, lerr := AsList(v); lerr == nil {
				inner = lst.Elems()
			}
		} else if IsParenExpr(&v) {
			if toks, perr := AsParenExpr(&v); perr == nil {
				inner = toks
			}
		}
		if inner != nil && w.enter() {
			collectBodyLocalDefs(w, inner, locals)
			w.leave()
		}
	}
}

// MergeCaptures combines per-sig capture lists into a single
// deduplicated list. Multi-sig fns get one captures list at the
// FnDefInfo level; if the same name appears in two sigs we take the
// first (they came from the same Defs.Top at the same construction
// time, so the Values are identical anyway).
func MergeCaptures(perSig [][]CapturedBinding) []CapturedBinding {
	if len(perSig) == 0 {
		return nil
	}
	if len(perSig) == 1 {
		return perSig[0]
	}
	seen := map[string]Value{}
	for _, list := range perSig {
		for _, cb := range list {
			if _, dup := seen[cb.Name]; dup {
				continue
			}
			seen[cb.Name] = cb.Value
		}
	}
	if len(seen) == 0 {
		return nil
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]CapturedBinding, len(names))
	for i, n := range names {
		out[i] = CapturedBinding{Name: n, Value: seen[n]}
	}
	return out
}

// fnValueIsBindingWord reports whether a Function value stands for one of
// frameStateWords: the word's own dispatch table reached as a value (`def
// mydef def/v` — the alias keeps the word's IDENTITY token, the same one
// `mydef/v def/v eq` compares, while `def` renames the stored value), a
// trivial-delegation wrapper whose single body word is one (what `import`
// and `unpack` produce), or a word-extension clone of one
// (FnDefInfo.Extends). The identity walk over the binding words runs only
// for a value made of native signatures: a user fn's body-runner sigs can
// never be a native word's table, and user fns are what bodies call.
func fnValueIsBindingWord(r *Registry, fd *FnDefInfo) bool {
	if frameStateWords[fd.Name] || frameStateWords[fd.Extends] {
		return true
	}
	native, anySig := fd.ident != nil, false
	for i := range fd.Signatures {
		if target, ok := trivialDelegationTarget(&fd.Signatures[i]); ok && frameStateWords[target] {
			return true
		}
		anySig = true
		if _, isGo := fd.Signatures[i].Impl.(*GoImpl); !isGo {
			native = false
		}
	}
	if !native || !anySig {
		return false
	}
	for w := range frameStateWords {
		if top, ok := r.Defs.TopValue(w); ok {
			if tfd, isFn := top.Data().(*FnDefInfo); isFn && tfd.ident == fd.ident {
				return true
			}
		}
	}
	return false
}
