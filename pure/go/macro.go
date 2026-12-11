package pure

import (
	"fmt"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// Macro system words. See design/MACROS.8.md and design/legacy/MACROS-PHASE1.10.ignore.
//
// - gensym (Phase 0): fresh non-colliding atoms.
// - macro (1c): the definer — an fn the expander runs on UNEVALUATED operand
//   forms, whose returned token list is spliced into the call site.
// - unquote / splice (1d): template escapes, recognized by the expander
//   (core/go/macro_expand.go); they error if stepped outside an expansion.
// - macroexpand (1e): introspection — return the expansion without splicing.

// macroNatives is the set's table. A function, not a variable: the table
// is built when a host installs the set, so a host that leaves it out
// links none of its code.
func macroNatives() []core.NativeFunc {
	return []core.NativeFunc{
		{
			Name: "gensym",
			// `gensym` mints a fresh, never-colliding atom (`tmp$G<n>`) — the
			// Common-Lisp temporary generator. Capture-free temporaries for
			// hand-written `word`/`__SP` macros today, and the manual-hygiene
			// tool before automatic hygiene (Phase 4) lands. Zero args.
			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(gensymHandler, core.RunInCheck()),
				// Pure mint (a per-registry counter → a fresh `tmp$G<n>` atom), so
				// it runs in check mode too: a hand-hygiene macro that binds
				// `def g (gensym)` and splices `def unquote g …` needs a REAL name
				// during the check pass, or the expansion produces `def <empty>`
				// (invalid_word_name). Running it also keeps the check-time and
				// runtime gensym counters in lockstep, so the compiled expansion is
				// byte-identical to the interpreted one.
				Returns: []*core.Type{core.TAtom}, BarrierPos: 0,
			}},
		},
		{
			Name: "macro",
			// `macro [[params] [body]]` builds a macro: an fn whose every param is
			// raw-capture (FormArgs + NoEvalArgs + NoEvalMapArgs) and whose body
			// runs at expansion time, the returned template spliced into the call
			// site. NoEvalArgs{0}: the [[params][body]] list must not be evaluated
			// (the template body must not run at definition time).
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList},
				NoEvalArgs: map[int]bool{0: true},
				Impl:       core.Go(macroHandler, core.RunInCheck()),
				// Pure construction, like fn/fnsig — runs in check mode so
				// the macro INSTALLS during the check pass: its uses then
				// expand on the tape (execMacro) and the checker sees the
				// expanded stream, never the raw-form operand span (plan
				// R6 #29).
				Returns: []*core.Type{core.TFunction}, BarrierPos: -1,
			}},
		},
		{
			Name: "unquote",
			// Template escape — recognized by the expander. Stepped outside an
			// expansion it is a misuse and errors UNCONDITIONALLY, so the
			// DryPassWrap mirror flags a top-level stepped use at check time
			// (inside a template the expander consumes the word — it is never
			// dispatched, so the mirror cannot misfire there).
			Signatures: []core.Signature{{
				Args:      []*core.Type{core.TAny},
				Impl:      core.Go(unquoteOutsideMacroHandler),
				ReturnsFn: check.DryPassWrap(unquoteOutsideMacroHandler, check.ReturnsStatic(core.TAny)),
				Returns:   []*core.Type{core.TAny}, BarrierPos: -1,
			}},
		},
		{
			Name: "splice",
			// See unquote: an unconditional misuse error, mirrored statically.
			Signatures: []core.Signature{{
				Args:      []*core.Type{core.TAny},
				Impl:      core.Go(spliceOutsideMacroHandler),
				ReturnsFn: check.DryPassWrap(spliceOutsideMacroHandler, check.ReturnsStatic(core.TAny)),
				Returns:   []*core.Type{core.TAny}, BarrierPos: -1,
			}},
		},
		{
			Name: "macroexpand",
			// `macroexpand (mac args…)` — return the expanded token list as data
			// (a List) WITHOUT splicing/running it. Introspection for testing and
			// debugging. The macro call is captured raw (FormArgs{0}); see
			// macroexpandHandler.
			Signatures: []core.Signature{{
				Args:     []*core.Type{core.TAny},
				FormArgs: map[int]bool{0: true},
				Impl:     core.Go(macroexpandHandler),
				Returns:  []*core.Type{core.TList}, BarrierPos: -1,
			}},
		},
		{
			Name: "mini",
			// `mini <kind> <src> <opts?>` — embedded mini-languages
			// (design/MINILANG.5.md). A macro in effect: the call expands to the
			// STANDARD minilang call
			//
			//	MiniLang.lang_<kind> <src> <opts> end
			//
			// spliced at the call site (the trailing `end` stops the generated
			// word's forward collection, so kind-declared inputs always come
			// from the STACK and the tokens after the mini call are never
			// stolen). The kind names the expansion target and must be a
			// literal; it is resolved against the imported `MiniLang` namespace
			// at expansion time — unknown kinds fail loudly here, not
			// downstream. A missing opts is normalized to {}.
			//
			// RunInCheckMode: the handler is check-safe (the splice is built
			// from the collected values whether or not they are concrete), so
			// the checker steps the expansion and validates the call against
			// the kind's standard signature.
			//
			// The handler-contract declaration (design/HANDLER-MIGRATION-LINE.0.md,
			// S2a) on every overload — the quoted kind AND the fn value form — is
			// CompileResteps: the handler returns a SPLICE the tape runs, so
			// neither the kind atom nor the transducer fn is data a CALL_NATIVE
			// could bake (CompileQuoteInert / CompileReadsFn would promise
			// exactly that). The check engine steps the expansion and the
			// recorder follows it, unchanged; the flag names the refusal the
			// zero value used to make silently. Same for `emit` and `parse`.
			Signatures: []core.Signature{
				{
					Args:       []*core.Type{core.TAtom, core.TString, core.TMap},
					QuoteArgs:  map[int]bool{0: true},
					Impl:       core.Go(miniHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TAny},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TAtom, core.TString},
					QuoteArgs:  map[int]bool{0: true},
					Impl:       core.Go(miniHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TAny},
					BarrierPos: -1,
				},
				// The mini-language VALUE form — `mini <fn> <src> <opts?>`:
				// the first operand IS the transducer, a fn (or a word bound to
				// one, handled in miniHandler) whose every signature opens with
				// the standard [src opts] prefix. Every fn value — anonymous
				// literal, def'd fn, module export — is TFunction (ADR-011).
				{
					Args:       []*core.Type{core.TFunction, core.TString, core.TMap},
					Impl:       core.Go(miniHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TAny},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TFunction, core.TString},
					Impl:       core.Go(miniHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TAny},
					BarrierPos: -1,
				},
			},
		},
		{
			Name: "emit",
			// `emit <kind> <opts?> <data>` (explicit) and `emit <opts?> <data>`
			// (auto) — the symmetric inverse of `parse`. The call expands to the
			// STANDARD emitter call
			//
			//	EmitLang get emit_<kind|auto> <data> <opts> end
			//
			// spliced at the call site. `data` is the required LAST surface
			// argument; `opts` is the optional middle one (disambiguated by
			// arity). Unlike `parse`, the kind is OPTIONAL: when the leading
			// operand is not a bare word naming a registered emit kind, the call
			// routes to emit_auto (the value's natural format). The data is often
			// a bare variable word, so position 0 is /q-captured (word→atom) and
			// reconstructed as a Word for the splice when it is data, not a kind —
			// so a variable evaluates normally at the call site.
			// Two sig families. The EXPLICIT-kind family declares slot 0 as TAtom
			// with QuoteArgs{0}: when the next surface token is a bare word (the
			// kind, or a bare-variable data word), the matcher's preferWordSig path
			// selects these and the /q forward-quote intercept captures the word as
			// an Atom (instead of dispatching it — exactly how `parse`'s TAtom slot
			// works). The AUTO family declares slot 0 as TAny (no quote): it matches
			// when the leading operand is a literal map/list/scalar (data-first,
			// no kind). The handler then classifies an Atom slot 0 as kind-or-data.
			Signatures: []core.Signature{
				// CompileResteps on the kind and fn forms: the splice (see mini).
				{
					Args:       []*core.Type{core.TAtom, core.TAny, core.TAny},
					QuoteArgs:  map[int]bool{0: true},
					Impl:       core.Go(emitHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TString},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TAtom, core.TAny},
					QuoteArgs:  map[int]bool{0: true},
					Impl:       core.Go(emitHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TString},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TAtom},
					QuoteArgs:  map[int]bool{0: true},
					Impl:       core.Go(emitHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TString},
					BarrierPos: -1,
				},
				// The emitter VALUE form — `emit <fn> <opts?> <data>`: the first
				// operand IS the emitter, a fn whose every signature is
				// [value:Any opts:Map …] → [String …]. These sit BEFORE the auto
				// family: a Function conforms to TAny, so without them a fn
				// operand would silently route to emit_auto and JSON-emit the fn
				// value itself.
				{
					Args:       []*core.Type{core.TFunction, core.TAny, core.TAny},
					Impl:       core.Go(emitHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TString},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TFunction, core.TAny},
					Impl:       core.Go(emitHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TString},
					BarrierPos: -1,
				},
				{
					Args:    []*core.Type{core.TAny, core.TAny},
					Impl:    core.Go(emitHandler, core.RunInCheck()),
					Returns: []*core.Type{core.TString}, BarrierPos: -1,
				},
				{
					Args:    []*core.Type{core.TAny},
					Impl:    core.Go(emitHandler, core.RunInCheck()),
					Returns: []*core.Type{core.TString}, BarrierPos: -1,
				},
			},
		},
		{
			Name: "parse",
			// `parse <kind> <opts?> <source>` — named parsers (the sibling of
			// `mini`; design/MINILANG.5.md + the ParseLang module). A macro in
			// effect: the call expands to the STANDARD parser call
			//
			//	ParseLang.parse_<kind> <source> <opts> end
			//
			// spliced at the call site. Unlike `mini`, the `source` is the
			// REQUIRED LAST surface argument (a String or a `{src:…}` Source
			// map) and `opts` is the optional MIDDLE one — disambiguated by
			// arity, so a Map source never collides with a Map opts. The kind
			// names the expansion target and must be a literal; it is resolved
			// against the imported `ParseLang` namespace at expansion time —
			// unknown kinds fail loudly here. A parser returns Any (an AST, a
			// transduction, …, per the language).
			//
			// The first operand may instead BE the parser — a ParseLang value,
			// i.e. a Function carrying the standard [source opts] signature
			// prefix (sigs 3-4, and the bare-name fallback in parseHandler for a
			// word bound to one): `parse <fn> <opts?> <source>` expands to the
			// direct call `<fn> <source> <opts> end` with no kind lookup, so a
			// parser can be used without registering it under a kind name.
			//
			// CompileResteps on every overload: the splice (see mini).
			Signatures: []core.Signature{
				{
					Args:       []*core.Type{core.TAtom, core.TMap, core.TAny},
					QuoteArgs:  map[int]bool{0: true},
					Impl:       core.Go(parseHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TAny},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TAtom, core.TAny},
					QuoteArgs:  map[int]bool{0: true},
					Impl:       core.Go(parseHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TAny},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TFunction, core.TMap, core.TAny},
					Impl:       core.Go(parseHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TAny},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TFunction, core.TAny},
					Impl:       core.Go(parseHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TAny},
					BarrierPos: -1,
				},
			},
		},
	}
}

// gensymHandler returns a fresh atom whose name is guaranteed not to collide
// with any prior gensym in this registry (`tmp$G1`, `tmp$G2`, …).
func gensymHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return []core.Value{core.NewAtom(r.NextGensym())}, nil
}

// macroDegradedAdvisory records the A8 "macro not statically expandable
// here" INFO advisory (checker-accuracy-review.10.md): the expansion
// degrades to a dynamic value the checker cannot see through, and the
// silence should at least be loud. Non-gating — the degradation is the
// correct behavior; the advisory makes the precision loss visible.
func macroDegradedAdvisory(r *core.Registry, word, why string, pos core.SrcPos) {
	r.Check.AddDiagnostic(core.CheckDiagnostic{
		Code:   "macro_not_expandable",
		Detail: word + ": not statically expandable here — " + why + "; the result is dynamic and unchecked",
		Word:   word,
		Row:    pos.Row,
		Col:    pos.Col,
	})
}

// macroHandler builds a macro FnDef from `[[params] [body]]`. Mirrors the afn
// definer, but flags Macro=true and sets FormArgs/NoEvalArgs/NoEvalMapArgs on
// every param so operands arrive as raw code.
func macroHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	spec, err := core.RequireConcreteList(args[0], "macro")
	if err != nil {
		return nil, err
	}
	elems := spec.Slice()
	if len(elems) != 2 {
		return nil, r.BoruError("macro_error",
			fmt.Sprintf("macro: expected [[params] [body]] (2 elements), got %d", len(elems)), "macro")
	}
	// Macro params are plain NAMES of type Any (operands arrive as raw code,
	// so there is nothing to type-match). `[cond body]` → two named Any
	// params. (parseFnParams treats bare words as type names, which is wrong
	// here; typed macro params are a later extension.)
	paramsSpec := elems[0]
	if !paramsSpec.Parent().Equal(core.TList) || !core.IsConcrete(&paramsSpec) {
		return nil, r.BoruError("macro_error", "macro: params must be a list of names", "macro")
	}
	pl, _ := core.AsList(paramsSpec)
	params := make([]core.FnParam, 0, pl.Len())
	for i := 0; i < pl.Len(); i++ {
		el := pl.Get(i)
		if !core.IsWord(&el) {
			return nil, r.BoruError("macro_error",
				"macro: each param must be a bare name (typed params are a later extension)", "macro")
		}
		w, _ := core.AsWord(&el)
		params = append(params, core.FnParam{Name: w.Name, Type: core.TAny})
	}
	if len(params) == 0 {
		return nil, r.BoruError("macro_error", "macro: needs at least one parameter", "macro")
	}
	barrierPos := len(params) // all operands forward-eligible

	// Body: a list runs as the template-producing program; a bare value is
	// wrapped (mirrors afn).
	var bodyElems []core.Value
	if elems[1].Parent().Equal(core.TList) && core.IsConcrete(&elems[1]) {
		bl, _ := core.AsList(elems[1])
		bodyElems = bl.Slice()
	} else {
		bodyElems = []core.Value{elems[1]}
	}

	// Every param is raw-capture: FormArgs (word/paren/literal raw), NoEvalArgs
	// (a list operand stays un-evaluated), NoEvalMapArgs (a map operand keeps
	// its values un-evaluated). See design/legacy/MACROS-PHASE1.10.ignore §3/§3.1.
	form := make(map[int]bool, len(params))
	for i := range params {
		form[i] = true
	}
	sig := core.FnSig{
		Params:        params,
		Returns:       []*core.Type{core.TAny},
		Impl:          core.Boru(bodyElems),
		BarrierPos:    barrierPos,
		FormArgs:      form,
		NoEvalArgs:    form,
		NoEvalMapArgs: form,
	}
	captured, err := core.ComputeCaptures(r, &sig)
	if err != nil {
		return nil, err
	}
	fnDef := core.FnDefInfo{
		Signatures: []core.FnSig{sig},
		Macro:      true,
		Captured:   captured,
		// Home registry, as FnConstruct stamps it for `fn` and `=>`.
		Registry: r,
	}
	// (Re)constructing a macro invalidates any memoized expansions: a
	// redefined macro must re-expand at its call sites.
	r.MacroCacheClear()
	return []core.Value{core.NewFunction(fnDef)}, nil
}

// unquoteOutsideMacroHandler / spliceOutsideMacroHandler fire only when the
// word is stepped outside a macro template (the expander consumes them by name
// during expansion and they never reach dispatch there).
func unquoteOutsideMacroHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return nil, r.BoruError("unquote_error", "unquote: only valid inside a macro template", "unquote")
}

func spliceOutsideMacroHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	return nil, r.BoruError("splice_error", "splice: only valid inside a macro template", "splice")
}

// macroexpandHandler returns the expansion of a macro call as a List, without
// splicing or running it. args[0] is the raw `(mac operand…)` form (FormArgs);
// it delegates to the kernel expander via core.ExpandMacroForm.
func macroexpandHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	toks, err := core.ExpandMacroForm(r, args[0])
	if err != nil {
		return nil, err
	}
	return []core.Value{core.NewList(toks)}, nil
}

// miniHandler expands `mini <kind> <src> <opts?>` into the standard minilang
// call `MiniLang.lang_<kind> <src> <opts> end`, returned as an __SP splice so
// the generated tokens re-step at the call site (the `word` mechanism).
// args[0]=kind (Atom via /q — must be literal), args[1]=src, args[2]=opts
// (2-arg form normalizes to {}). src/opts are spliced as collected — they may
// be carriers in check mode; only the kind must be concrete.
func miniHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if args[0].Parent().ConformsTo(core.TFunction) {
		return miniFnExpand(args[0], args, r)
	}
	if gradualMacroOperand(r, args[0]) {
		// A GRADUAL leading operand (`mini m.d 'ab'` over a container member
		// the pass knows only as dynamic(Any)): the interpreter dispatches on
		// what the value IS, so the pass must not raise "the kind must be a
		// literal name" over the carrier (the sweep's `mini` × container
		// cell, a false check error until 2026-09-26). It degrades.
		macroDegradedAdvisory(r, "mini", "the leading operand is not a concrete value under analysis", args[0].Pos())
		return []core.Value{core.NewDynamicCarrier(core.TAny)}, nil
	}
	kind, err := args[0].AsConcreteAtom()
	if err != nil {
		return nil, r.BoruErrorHint("mini_error",
			"mini: the kind must be a literal name", "mini",
			"write the kind as a bare word: mini re '[a-z]+'")
	}
	target := "lang_" + kind

	// Resolve the kind against the imported MiniLang namespace NOW —
	// unknown kinds are expansion-time errors at the call site.
	if !miniKindRegistered(r, target) {
		// A bare word BOUND to a Function is the mini-language VALUE form
		// spelled by name (`def dbl (fn …)  mini dbl 'ab'`) — mirror parse's
		// bound-variable fallback. A registered kind wins a collision
		// (checked above); an unbound name or a non-Function binding keeps
		// the unknown-kind handling below. A name def-bound to a COMPUTED
		// fn (`def m (mk)`) has no Defs binding under analysis and
		// resolves through the per-pass fn-carrier side table
		// (checkFnCarrierBind) instead, like parse.
		top, bound := r.Defs.Top(kind)
		if !bound || !top.Parent().ConformsTo(core.TFunction) {
			if v, hit := core.CheckFnCarrierBind(r, kind); hit {
				top, bound = v, true
			} else {
				bound = false
			}
		}
		if bound {
			// The /q-captured word bypassed stepWord's use tracking.
			r.Check.RecordUse(kind)
			if _, isFn := top.Data().(*core.FnDefInfo); isFn {
				return miniFnExpand(top, args, r)
			}
			if r.Check.IsActive() && !core.IsConcrete(&top) {
				macroDegradedAdvisory(r, "mini", "the mini fn bound to "+kind+" is not a concrete value under analysis", args[0].Pos())
				return []core.Value{core.NewDynamicCarrier(core.TAny)}, nil
			}
		}
		if r.Check.IsActive() && !miniNamespaceBound(r) {
			// The import may be outside the checked fragment; degrade to a
			// dynamic value rather than a false-positive diagnostic. A bound
			// namespace WITHOUT the kind is a real bug in any mode. The
			// carrier is dynamic(Any) — the documented escape-hatch
			// modality — not strict Any, which would poison every typed
			// consumer downstream (checker-accuracy-review.10.md A8).
			macroDegradedAdvisory(r, "mini", "the boru:minilang import is outside the checked fragment", args[0].Pos())
			return []core.Value{core.NewDynamicCarrier(core.TAny)}, nil
		}
		return nil, r.BoruErrorHint("mini_unknown_lang",
			fmt.Sprintf("mini: no mini-language %q is registered", kind), "mini",
			`import "boru:minilang" first; the kinds are fixed (MiniLang.kinds lists them) — pass a custom mini-language as a fn value: mini <fn> '…'`)
	}

	opts := core.NewMap(core.NewOrderedMap())
	if len(args) == 3 {
		opts = args[2]
	}

	// Expansion-hook path (design/MINILANG.5.md §13). When the kind registered
	// a Go hook AND src is concrete, expand at the call site and splice the
	// hook's tokens instead of the standard call. (Hooks are BUILT-IN
	// machinery — the boru `register-compiled` surface died with the frozen
	// kind namespace; `re` is the shipping example.) A check pass stays on
	// the standard `lang_<kind>` call (the semantic reference for checking;
	// a check-mode src is usually a carrier anyway). `mini` has no expansion
	// cache, so the hook re-runs whenever the call is stepped — hooks memoize
	// their work (as `re` does). A non-concrete runtime src falls back to the
	// standard transducer call.
	if !r.Check.IsActive() {
		goHook, hasGo := r.MiniCompileHookFor(kind)
		if hasGo {
			if src, serr := args[1].AsConcreteString(); serr == nil {
				hookToks, herr := goHook(src, opts, r)
				if herr != nil {
					return nil, herr
				}
				if hookToks == nil {
					goto standardCall
				}
				if partial, pok := miniPartialFn(r, kind, target, hookToks); pok {
					// No trailing End: the partial's sigs are STACK-ONLY
					// (BarrierPos 0), so it cannot steal following tokens —
					// and a spliced End LEAKS out of a paren group, ending
					// the OUTER word's statement (see miniPartialFn).
					return []core.Value{core.NewSplice(core.NewList([]core.Value{partial}))}, nil
				}
				return []core.Value{core.NewSplice(core.NewList(hookToks))}, nil
			}
		}
	}

standardCall:
	// Standard call tail. For a FILTER kind (every sig takes exactly one
	// input beyond the [src opts] prefix) the expansion produces a
	// PARTIALLY-APPLIED anonymous Function instead of a stranded call:
	// src and opts are bound, the subject is the remaining parameter.
	// Standard anonymous-function semantics then do the rest — the fn
	// auto-dispatches when a matching subject is on the stack (today's
	// filter behaviour, unchanged) and stays DATA when not, so it can
	// be bound with def or parked with /v and applied later. Value
	// kinds (hb / bb / math / micron — no input beyond the prefix) and
	// mixed kinds (bf, whose generator form must run bare) keep the
	// immediate call splice: conceptually every mini expansion is a
	// function in place; theirs is called on the spot.
	callTail := []core.Value{
		core.NewWord("MiniLang"), core.NewWord("dot"), core.NewWord(target),
		args[1], opts, core.NewEnd(),
	}
	if partial, pok := miniPartialFn(r, kind, target, callTail); pok {
		// No trailing End — see the hook-path comment above.
		return []core.Value{core.NewSplice(core.NewList([]core.Value{partial}))}, nil
	}
	return []core.Value{core.NewSplice(core.NewList(callTail))}, nil
}

// miniFnExpand expands the mini-language VALUE form `mini <fn> <src>
// <opts?>` into the direct call `<fn> <src> <opts> end`, spliced at the call
// site — the fn supplied by the caller instead of the MiniLang namespace. fn
// must be a concrete Function whose every signature opens with the standard
// [src opts] prefix — the shared MiniLangFnSigWhy contract — so a
// wrong-shaped fn fails loudly rather than
// silently mis-collecting its operands. A FILTER-shaped fn (every sig
// exactly [src opts subject]) expands to the same partially-applied
// Function a registered filter kind produces — subject pending — but with
// no MiniKind tag (member types are name-keyed to registered kinds). A
// Function-typed carrier under analysis degrades to a dynamic value like
// the other not-statically-expandable macro paths.
func miniFnExpand(fn core.Value, args []core.Value, r *core.Registry) ([]core.Value, error) {
	fnDef, ok := fn.Data().(*core.FnDefInfo)
	if !ok {
		if r.Check.IsActive() && !core.IsConcrete(&fn) {
			macroDegradedAdvisory(r, "mini", "the mini fn is not a concrete value under analysis", args[0].Pos())
			return []core.Value{core.NewDynamicCarrier(core.TAny)}, nil
		}
		// A fn-family value whose payload is not an FnDefInfo — defensive:
		// the sig matcher never delivers one from surface syntax.
		return nil, r.BoruErrorHint("mini_error",
			"mini: the mini-language is not a usable function value", "mini",
			"pass a transducer fn: mini (fn [[src:String opts:Map] [Any] [...]]) 'text'")
	}
	if why := MiniLangFnSigWhy(*fnDef); why != "" {
		return nil, r.BoruErrorHint("mini_bad_signature",
			"mini: "+why, "mini",
			"declare the fn as fn [[src:String opts:Map …inputs] [outputs] [body]]")
	}
	opts := core.NewMap(core.NewOrderedMap())
	if len(args) == 3 {
		opts = args[2]
	}
	tail := []core.Value{appliedTransducer(fn), args[1], opts, core.NewEnd()}
	if MiniLangFnFilterShaped(*fnDef) {
		// No trailing End on the partial splice — see miniPartialFn.
		partial := miniPartialFromSigs(r, "fn", "", fnDef.OwnSigs(), tail)
		return []core.Value{core.NewSplice(core.NewList([]core.Value{partial}))}, nil
	}
	return []core.Value{core.NewSplice(core.NewList(tail))}, nil
}

// appliedTransducer is the fn a mini / parse / emit VALUE-form splice runs.
// The splice APPLIES it, so a `/v` that handed it to the macro word — the
// way a function is passed now that no slot type takes a bare name or a dot
// read as a reference (NUR078: `mini M.dbl/v 'ab'`) — was the caller's data
// intent for the argument slot, spent there; left on, the spliced fn would
// sit inert as data.
func appliedTransducer(fn core.Value) core.Value {
	core.SetQuoted(&fn, false)
	return fn
}

// miniSubjParam is the synthetic parameter name a mini partial binds
// its subject to — the body pushes it under the embedded standard call
// so the call's stack slot is filled exactly as an inline subject
// would fill it.
const miniSubjParam = "__mini_subject"

// miniKindExport returns the kind's wrapper FnDef from the bound
// MiniLang namespace.
func miniKindExport(r *core.Registry, target string) (core.Value, bool) {
	return moduleNamespaceExport(r, "MiniLang", target)
}

// miniPartialFn builds the partially-applied Function for a FILTER
// kind: an anonymous FnDef with one sig per wrapper overload, whose
// single parameter is the wrapper's subject slot and whose body pushes
// the subject then re-steps the expansion tail (the standard call or a
// compile hook's tokens). ok=false when the kind is not filter-shaped
// (any sig without exactly one post-prefix input), in which case the
// caller splices the plain call — today's behaviour.
func miniPartialFn(r *core.Registry, kind, target string, tail []core.Value) (core.Value, bool) {
	wrapper, ok := miniKindExport(r, target)
	if !ok {
		return core.Value{}, false
	}
	info, ok := wrapper.Data().(*core.FnDefInfo)
	if !ok || !MiniLangFnFilterShaped(*info) {
		return core.Value{}, false
	}
	return miniPartialFromSigs(r, kind, kind, info.OwnSigs(), tail), true
}

// miniPartialFromSigs builds the partially-applied filter Function from the
// given FILTER-shaped sigs (every sig exactly [src opts subject]) — the
// shared core of the registered-kind path (miniPartialFn, kindTag = kind so
// the per-kind member types match) and the fn-VALUE form (miniFnExpand,
// kindTag = "" — an anonymous transducer has no name-keyed member type).
// label names the partial for downstream identity.
func miniPartialFromSigs(r *core.Registry, label, kindTag string, sigs []core.FnSig, tail []core.Value) core.Value {
	// The tail's trailing End is the bare-splice statement terminator;
	// inside a SIG BODY it instead ends the CALLER's statement when the
	// partial dispatches within an enclosing fn body (dropping pending
	// tokens like a trailing dot-chain), and the body list is already
	// self-delimiting — so strip it.
	for len(tail) > 0 && core.IsEnd(&tail[len(tail)-1]) {
		tail = tail[:len(tail)-1]
	}
	body := append([]core.Value{core.NewWord(miniSubjParam)}, tail...)
	outSigs := make([]core.FnSig, 0, len(sigs))
	for _, ws := range sigs {
		outSigs = append(outSigs, core.FnSig{
			Params:  []core.FnParam{{Name: miniSubjParam, Type: ws.Params[2].Type}},
			Returns: ws.Returns,
			Impl:    core.Boru(body),
			// STACK-ONLY: a filter's subject comes from the stack (the
			// documented semantics), and a stack-only partial never
			// forward-collects the tokens after it — which is what lets
			// the splice drop the trailing End guard. A spliced End is
			// harmless at top level but LEAKS out of a paren group
			// (`(+re/…/) is T`, `apply (+re/…/) x`), ending the OUTER
			// word's statement and silently killing its dispatch.
			BarrierPos: 0,
		})
	}
	// Uniquely named per expansion: two partials of the same kind carry
	// different bound sources, and the check pass keys its per-function
	// tables on the name. The count is the registry's (NextMiniPartial).
	return core.NewFunction(core.FnDefInfo{
		Name:       fmt.Sprintf("mini-%s#%d", label, r.NextMiniPartial()),
		Signatures: outSigs,
		Anonymous:  true,
		// The kind tag the per-kind member types (MiniLang.Re, …)
		// match on — the partial's NAMED type for fn params. Empty for
		// the fn-value form.
		MiniKind: kindTag,
	})
}

// (miniCompileExport / miniInvokeBoruCompile — the boru compile-hook plumbing —
// died with the frozen kind namespace: hooks are Go-only builtin machinery
// now, which the kind's module sets on the importing registry
// (Registry.SetMiniCompileHook).)

// miniNamespaceBound reports whether the `MiniLang` namespace is bound to a
// module namespace in the current scope.
func miniNamespaceBound(r *core.Registry) bool {
	return moduleNamespaceBound(r, "MiniLang")
}

// miniKindRegistered reports whether `lang_<kind>` is an export of the bound
// MiniLang namespace.
func miniKindRegistered(r *core.Registry, target string) bool {
	_, ok := moduleNamespaceExport(r, "MiniLang", target)
	return ok
}

// parseHandler expands `parse <kind> <opts?> <source>` into the standard
// parser call `ParseLang.parse_<kind> <source> <opts> end`, returned as an
// __SP splice so the generated tokens re-step at the call site (the same
// mechanism as `mini`). args[0]=kind (Atom via /q — must be literal); the
// `source` is the required LAST surface arg, `opts` the optional middle one
// (2-arg form normalizes to {}). source/opts are spliced as collected — they
// may be carriers in check mode; only the kind must be concrete.
//
// A Function first operand is the ParseLang-VALUE form instead: the operand
// IS the parser (no kind lookup), and the call expands to the direct fn call
// — see parseFnExpand.
func parseHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if args[0].Parent().ConformsTo(core.TFunction) {
		return parseFnExpand(args[0], args, r)
	}
	if gradualMacroOperand(r, args[0]) {
		// A GRADUAL leading operand under analysis — a container member read
		// (`parse m.p 'x'` over `{p: <parser fn>}`), whose value the pass
		// knows only as dynamic(Any). The interpreter reads the member and
		// dispatches on what it IS (a fn: the value form; an atom: a kind),
		// so the pass must not raise "the kind must be a literal name" over
		// the carrier — that was a false check error (the sweep's `parse` ×
		// container cell, 2026-09-26). It degrades like the other
		// not-statically-expandable forms.
		macroDegradedAdvisory(r, "parse", "the leading operand is not a concrete value under analysis", args[0].Pos())
		return []core.Value{core.NewDynamicCarrier(core.TAny)}, nil
	}
	kind, err := args[0].AsConcreteAtom()
	if err != nil {
		return nil, r.BoruErrorHint("parse_error",
			"parse: the kind must be a literal name", "parse",
			"write the kind as a bare word: parse calc 'x + y'")
	}
	target := "parse_" + kind

	// Resolve the kind against the imported ParseLang namespace NOW —
	// unknown kinds are expansion-time errors at the call site.
	if !parseKindRegistered(r, target) {
		// A bare word BOUND to a Function is the ParseLang-value form spelled
		// by name (`def myp (fn …)  parse myp '…'`) — mirror emit's
		// bound-variable reconstruction. A registered kind wins a collision
		// (checked above); an unbound name or a non-Function binding keeps
		// the unknown-kind handling below, so `parse nope 'x'` still raises
		// parse_unknown_lang unchanged. A name def-bound to a COMPUTED fn
		// (`def op (Parse.parser g)`) has no Defs binding under analysis —
		// installDef declines so the compiled closure machinery owns the
		// name — and resolves through the per-pass fn-carrier side table
		// (checkFnCarrierBind) instead.
		top, bound := r.Defs.Top(kind)
		if !bound || !top.Parent().ConformsTo(core.TFunction) {
			if v, hit := core.CheckFnCarrierBind(r, kind); hit {
				top, bound = v, true
			} else {
				bound = false
			}
		}
		if bound {
			// The /q-captured word bypassed stepWord's use tracking, so an
			// only-used-as-a-parser fn would be falsely flagged unused_def.
			r.Check.RecordUse(kind)
			if _, isFn := top.Data().(*core.FnDefInfo); isFn {
				return parseFnExpand(top, args, r)
			}
			if r.Check.IsActive() && !core.IsConcrete(&top) {
				// A Function-typed carrier binding (a fn param, a computed
				// parser) under analysis: the parser is real at run time but
				// not expandable here — degrade like the other macro paths.
				macroDegradedAdvisory(r, "parse", "the parser fn bound to "+kind+" is not a concrete value under analysis", args[0].Pos())
				return []core.Value{core.NewDynamicCarrier(core.TAny)}, nil
			}
			// A non-concrete non-carrier Function binding (the bare Function
			// type literal): not a parser — fall through to unknown-kind.
		}
		if r.Check.IsActive() && !parseNamespaceBound(r) {
			// The import may be outside the checked fragment; degrade to a
			// dynamic value rather than a false-positive diagnostic (mirror
			// of miniHandler).
			macroDegradedAdvisory(r, "parse", "the boru:parselang import is outside the checked fragment", args[0].Pos())
			return []core.Value{core.NewDynamicCarrier(core.TAny)}, nil
		}
		return nil, r.BoruErrorHint("parse_unknown_lang",
			fmt.Sprintf("parse: no parser %q is registered", kind), "parse",
			`import "boru:parselang" first; the kinds are fixed (ParseLang.kinds lists them) — pass a custom parser as a fn value: parse <fn> '…'`)
	}

	source, opts := parseSurfaceOperands(args)
	toks := []core.Value{
		core.NewWord("ParseLang"), core.NewWord("dot"), core.NewWord(target),
		source, opts, core.NewEnd(),
	}
	return []core.Value{core.NewSplice(core.NewList(toks))}, nil
}

// gradualMacroOperand reports whether a macro word's leading operand is a
// GRADUAL carrier under analysis — dynamic, not concrete, of a static type that
// admits both a function and a kind name — whose runtime value the pass cannot
// classify. A strict non-fn type (an Integer binding) is not gradual: it
// raises the literal-name error exactly as the interpreter will.
func gradualMacroOperand(r *core.Registry, v core.Value) bool {
	if r == nil || !r.Check.IsActive() || core.IsConcrete(&v) || v.Parent() == nil {
		return false
	}
	// A dynamic(Any) read, or an Atom-typed carrier (`{p: ini/q}.p` — a kind
	// name the pass cannot read concretely).
	return (core.IsDynamic(&v) && v.Parent().Equal(core.TAny)) || v.Parent().ConformsTo(core.TAtom)
}

// parseSurfaceOperands maps the parse surface [kind|fn, opts?, source] to the
// standard parser call shape: source is the required LAST operand, opts the
// optional MIDDLE one (2-arg form normalizes to {}).
func parseSurfaceOperands(args []core.Value) (source, opts core.Value) {
	if len(args) == 3 {
		return args[2], args[1]
	}
	return args[1], core.NewMap(core.NewOrderedMap())
}

// parseFnExpand expands the ParseLang-VALUE form `parse <fn> <opts?>
// <source>` into the direct call `<fn> <source> <opts> end`, spliced at the
// call site — the token sequence the deferred dispatch replays for a
// resolved kind, with the fn value supplied by the caller instead of the
// ParseLang namespace. fn is the parser operand (args[0], or the value a
// bare word resolved to); it must be a concrete Function whose every
// signature opens with the standard [source opts] prefix — the shared
// ParseLangFnSigWhy contract — so a wrong-shaped fn fails loudly here
// rather than silently mis-collecting its operands. A Function-typed carrier
// under analysis (a computed parser) degrades to a dynamic value, exactly
// like the other not-statically-expandable macro paths.
func parseFnExpand(fn core.Value, args []core.Value, r *core.Registry) ([]core.Value, error) {
	fnDef, ok := fn.Data().(*core.FnDefInfo)
	if !ok {
		if r.Check.IsActive() && !core.IsConcrete(&fn) {
			macroDegradedAdvisory(r, "parse", "the parser fn is not a concrete value under analysis", args[0].Pos())
			return []core.Value{core.NewDynamicCarrier(core.TAny)}, nil
		}
		// A fn-family value whose payload is not an FnDefInfo — defensive: the
		// sig matcher never delivers one from surface syntax (a bare `Function`
		// type literal is parented at Type and declines every parse sig), so
		// only a crafted or corrupted function value lands here.
		return nil, r.BoruErrorHint("parse_error",
			"parse: the parser is not a usable function value", "parse",
			"pass a parser fn: parse (fn [[source:String opts:Map] [Any] [...]]) 'x'")
	}
	if why := ParseLangFnSigWhy(*fnDef); why != "" {
		return nil, r.BoruErrorHint("parse_bad_signature",
			"parse: "+why, "parse",
			"declare the fn as fn [[source:String opts:Map] [outputs] [body]]")
	}
	source, opts := parseSurfaceOperands(args)
	toks := []core.Value{appliedTransducer(fn), source, opts, core.NewEnd()}
	return []core.Value{core.NewSplice(core.NewList(toks))}, nil
}

// The three contracts below read a fn value's OWN signatures (OwnSigs): a
// value read through `/v`, a module member in place (`M.dbl`, `(M.up)`) or
// a paren carries the dispatch AGGREGATE, whose synthesized 0-arg fallback
// signature (Signature.Fallback) is not a declaration — it took every
// aggregate-bearing spelling to `mini_bad_signature` / `emit_bad_signature`
// ("every signature must start with the standard prefix", the fallback's
// empty param list) where the def-bound spelling of the same fn (`def g
// M.dbl/v`, whose install stores the own signatures) passed: NUR163. The
// fn is the same fn however it is reached.
// ParseLangFnSigWhy reports why fnDef cannot serve as a parser — every
// signature must open with the standard parser prefix
// [source:(String|Any) opts:Map …] and declare exactly one return (a parser
// yields one result) — or "" when it conforms. parse holds a fn value to it
// (parseFnExpand), and a host's parser constructor builds values that meet
// it (the whole language's NewParseLangFn).
func ParseLangFnSigWhy(fnDef core.FnDefInfo) string {
	for _, sig := range fnDef.OwnSigs() {
		if len(sig.Params) < 2 {
			return "every signature must start [source:String opts:Map …]"
		}
		p0 := sig.Params[0].Type
		if p0 == nil || !(p0.ConformsTo(core.TString) || p0.Equal(core.TAny)) ||
			sig.Params[1].Type == nil || !sig.Params[1].Type.ConformsTo(core.TMap) {
			return "every signature must start [source:String opts:Map …]"
		}
		if len(sig.Returns) != 1 {
			return "every signature must declare exactly one return (a parser yields one result)"
		}
	}
	return ""
}

// MiniLangFnSigWhy reports why fnDef cannot serve as a mini-language
// transducer — every signature must open with the standard prefix
// [src:String opts:Map …] — or "" when it conforms. mini holds a fn value
// to it (miniFnExpand), and a host's mini-language constructor builds
// values that meet it (the whole language's NewMiniLangFn).
func MiniLangFnSigWhy(fnDef core.FnDefInfo) string {
	for _, sig := range fnDef.OwnSigs() {
		if len(sig.Params) < 2 ||
			sig.Params[0].Type == nil || !sig.Params[0].Type.ConformsTo(core.TString) ||
			sig.Params[1].Type == nil || !sig.Params[1].Type.ConformsTo(core.TMap) {
			return "every signature must start with the standard prefix [src:String opts:Map …]"
		}
	}
	return ""
}

// MiniLangFnFilterShaped reports whether every signature is exactly the
// FILTER shape [src opts subject] — the shape whose `mini` expansion is a
// partially-applied Function (subject pending) rather than an immediate
// call, for a kind a namespace exports (miniPartialFn) and for a fn value
// (miniFnExpand) alike. A fn with no signatures is not of the shape.
func MiniLangFnFilterShaped(fnDef core.FnDefInfo) bool {
	own := fnDef.OwnSigs()
	if len(own) == 0 {
		return false
	}
	for _, sig := range own {
		if len(sig.Params) != 3 {
			return false
		}
	}
	return true
}

// EmitLangFnSigWhy reports why fnDef cannot serve as an emitter — every
// signature must be [value:Any opts:Map …] → [String …] (the first
// parameter exactly Any so the emitter accepts every value) — or "" when it
// conforms. emit holds a fn value to it (emitFnExpand), and a host's
// emitter constructor builds values that meet it (the whole language's
// NewEmitLangFn).
func EmitLangFnSigWhy(fnDef core.FnDefInfo) string {
	for _, sig := range fnDef.OwnSigs() {
		if len(sig.Params) < 2 {
			return "every signature must start [value:Any opts:Map …] and return a value"
		}
		p0 := sig.Params[0].Type
		if p0 == nil || !p0.Equal(core.TAny) {
			return "the first parameter must be value:Any so the emitter accepts every value"
		}
		p1 := sig.Params[1].Type
		if p1 == nil || !p1.ConformsTo(core.TMap) {
			return "every signature must start [value:Any opts:Map …] and return a String"
		}
		if len(sig.Returns) == 0 || sig.Returns[0] == nil || !sig.Returns[0].ConformsTo(core.TString) {
			return "every signature must return a String (emit is value→string)"
		}
	}
	return ""
}

// parseNamespaceBound reports whether the `ParseLang` namespace is bound to a
// module namespace in the current scope.
func parseNamespaceBound(r *core.Registry) bool {
	return moduleNamespaceBound(r, "ParseLang")
}

// parseKindRegistered reports whether `parse_<kind>` is an export of the
// bound ParseLang namespace.
func parseKindRegistered(r *core.Registry, target string) bool {
	_, ok := moduleNamespaceExport(r, "ParseLang", target)
	return ok
}

// emitHandler expands `emit <kind> <opts?> <data>` (explicit) or `emit
// <opts?> <data>` (auto) into the standard emitter call `EmitLang get
// emit_<kind|auto> <data> <opts> end`, returned as an __SP splice so the
// generated tokens re-step at the call site (the same mechanism as `parse`).
//
// Position 0 is /q-captured (word→atom). Classification:
//   - leading operand is an Atom W and `emit_<W>` is registered in the bound
//     EmitLang namespace → EXPLICIT (kind=W); the remaining operands are
//     opts? then data.
//   - otherwise → AUTO (emit_auto); the leading operand is data (a /q'd bare
//     word is reconstructed as a Word so a variable evaluates) and any prior
//     operand is opts.
//
// data is always the LAST operand; opts the optional middle one. data/opts are
// spliced as collected — they may be carriers in check mode.
func emitHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	// The emitter VALUE form — `emit <fn> <opts?> <data>` (sigs 4-7): the
	// first operand IS the emitter, so no kind classification happens.
	if len(args) >= 2 &&
		args[0].Parent().ConformsTo(core.TFunction) {
		return emitFnExpand(args[0], args, r)
	}
	if len(args) >= 2 && gradualMacroOperand(r, args[0]) {
		// A GRADUAL leading operand (`emit m.up {a:1}` over a container
		// member the pass knows only as dynamic(Any)). The auto form below
		// would take it as the OPTIONS map and bake an emit_auto call the
		// runtime fn value then reaches transposed (NUR170); the interpreter
		// dispatches on what the value IS. It degrades (2026-09-26).
		macroDegradedAdvisory(r, "emit", "the leading operand is not a concrete value under analysis", args[0].Pos())
		return []core.Value{core.NewDynamicCarrier(core.TString)}, nil
	}
	// Try to read the leading operand as a kind name (a /q'd bare word).
	kind, isWord := "", false
	if a, err := args[0].AsConcreteAtom(); err == nil {
		kind, isWord = a, true
	}

	// A leading bare word with at least one operand after it is an EXPLICIT
	// kind attempt; a lone leading word is a bare-variable `emit m`.
	leadingKind := isWord && len(args) >= 2
	explicit := leadingKind && emitKindRegistered(r, "emit_"+kind)

	// A bare word BOUND to a Function (with data after it) is the emitter
	// VALUE form spelled by name (`def up (fn …)  emit up {a:1}`) — without
	// this it would fall to the auto form below and JSON-emit the fn value
	// itself. A registered kind wins a collision; a lone `emit f` stays a
	// bare-variable auto emit, unchanged. A name def-bound to a COMPUTED fn
	// has no Defs binding under analysis and resolves through the per-pass
	// fn-carrier side table (checkFnCarrierBind), like parse.
	if leadingKind && !explicit {
		top, bound := r.Defs.Top(kind)
		if !bound || !top.Parent().ConformsTo(core.TFunction) {
			if v, hit := core.CheckFnCarrierBind(r, kind); hit {
				top, bound = v, true
			} else {
				bound = false
			}
		}
		if bound {
			// The /q-captured word bypassed stepWord's use tracking.
			r.Check.RecordUse(kind)
			if _, isFn := top.Data().(*core.FnDefInfo); isFn {
				return emitFnExpand(top, args, r)
			}
			if r.Check.IsActive() && !core.IsConcrete(&top) {
				macroDegradedAdvisory(r, "emit", "the emitter fn bound to "+kind+" is not a concrete value under analysis", args[0].Pos())
				return []core.Value{core.NewDynamicCarrier(core.TString)}, nil
			}
		}
	}

	// A leading bare word that is neither a registered kind nor a bound value is
	// an unknown-kind typo → loud expansion-time error (mirror parse), with the
	// check-mode dynamic-carrier fallback. A leading word that resolves to a
	// VALUE (e.g. an options map held in a variable: `def opts {…} emit opts
	// {a:1}`) is DATA/OPTS, not a kind, and falls through to the auto form.
	if leadingKind && !explicit && !r.Defs.Has(kind) {
		if r.Check.IsActive() && !emitNamespaceBound(r) {
			return []core.Value{core.NewDynamicCarrier(core.TString)}, nil
		}
		return nil, r.BoruErrorHint("emit_unknown_lang",
			fmt.Sprintf("emit: no emitter %q is registered", kind), "emit",
			`import "boru:emitlang" first; the kinds are fixed (EmitLang.kinds lists them) — pass a custom emitter as a fn value: emit <fn> <data>`)
	}

	// Reconstruct a /q'd leading bare word as a Word so the variable it names
	// (used as data in `emit m`, or as the options map in `emit opts {a:1}`)
	// evaluates at the call site rather than being spliced as a literal atom.
	lead := args[0]
	if isWord {
		lead = core.NewWord(kind)
	}

	target := "emit_auto"
	var data, opts core.Value
	if explicit {
		target = "emit_" + kind
		if len(args) == 3 {
			opts = args[1]
			data = args[2]
		} else { // len == 2
			opts = core.NewMap(core.NewOrderedMap())
			data = args[1]
		}
	} else {
		// Auto: `emit <opts?> <data>` — data is the last operand, opts the
		// optional leading one (reconstructed above when it is a bare word).
		if len(args) >= 2 {
			opts = lead
			data = args[len(args)-1]
		} else { // len == 1: the data
			opts = core.NewMap(core.NewOrderedMap())
			data = lead
		}
	}

	toks := []core.Value{
		core.NewWord("EmitLang"), core.NewWord("dot"), core.NewWord(target),
		data, opts, core.NewEnd(),
	}
	return []core.Value{core.NewSplice(core.NewList(toks))}, nil
}

// emitFnExpand expands the emitter VALUE form `emit <fn> <opts?> <data>`
// into the direct call `<fn> <data> <opts> end`, spliced at the call site —
// the fn supplied by the caller instead of the EmitLang namespace. fn must
// be a concrete Function whose every signature is [value:Any opts:Map …] →
// [String …] — the shared EmitLangFnSigWhy contract. A
// Function-typed carrier under analysis degrades to a
// dynamic String like the other not-statically-expandable macro paths.
func emitFnExpand(fn core.Value, args []core.Value, r *core.Registry) ([]core.Value, error) {
	fnDef, ok := fn.Data().(*core.FnDefInfo)
	if !ok {
		if r.Check.IsActive() && !core.IsConcrete(&fn) {
			macroDegradedAdvisory(r, "emit", "the emitter fn is not a concrete value under analysis", args[0].Pos())
			return []core.Value{core.NewDynamicCarrier(core.TString)}, nil
		}
		// A fn-family value whose payload is not an FnDefInfo — defensive:
		// the sig matcher never delivers one from surface syntax.
		return nil, r.BoruErrorHint("emit_error",
			"emit: the emitter is not a usable function value", "emit",
			"pass an emitter fn: emit (fn [[value:Any opts:Map] [String] [...]]) {a:1}")
	}
	if why := EmitLangFnSigWhy(*fnDef); why != "" {
		return nil, r.BoruErrorHint("emit_bad_signature",
			"emit: "+why, "emit",
			"declare the fn as fn [[value:Any opts:Map] [String] [body]]")
	}
	var data, opts core.Value
	if len(args) == 3 {
		opts = args[1]
		data = args[2]
	} else {
		opts = core.NewMap(core.NewOrderedMap())
		data = args[1]
	}
	toks := []core.Value{appliedTransducer(fn), data, opts, core.NewEnd()}
	return []core.Value{core.NewSplice(core.NewList(toks))}, nil
}

// emitNamespaceBound reports whether the `EmitLang` namespace is bound to a
// module namespace in the current scope.
func emitNamespaceBound(r *core.Registry) bool {
	return moduleNamespaceBound(r, "EmitLang")
}

// emitKindRegistered reports whether `emit_<kind>` is an export of the bound
// EmitLang namespace.
func emitKindRegistered(r *core.Registry, target string) bool {
	_, ok := moduleNamespaceExport(r, "EmitLang", target)
	return ok
}
