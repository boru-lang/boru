package describe

import (
	"io"
	"maps"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/boru-lang/boru/pure/go/help"
)

// EnableDynamicHelp asks the kernel to note each function registered after
// MarkReady() (EnableHelpNotes), so that its help examples are computed
// from the live engine. Call this after initial setup and ParseFunc are
// ready.
//
// The note only RECORDS the name (core's NoteHelpWord, whose comment carries
// the measurements), in the registry that registers it — a fork notes in its
// own. Generation happens in FormatWordHelp, when someone actually describes
// the word — because a note is taken on every fn installation, including the
// user's own `def f fn […]` mid-check, and evaluating a synthesised example
// there put a documentation feature inside a user's analysis pass.
func EnableDynamicHelp(r *core.Registry) {
	r.EnableHelpNotes()
}

// FormatWordHelp renders one word's help, synthesising and evaluating its
// examples FIRST if the word was registered after startup (so no build-time
// snapshot exists for it) — the on-demand half of EnableDynamicHelp. The
// results are the registry's (NoteHelpExamples): a later describe of the
// word here reads them, another engine's definition of the same name
// answers its own, and a new definition of it here drops them. An example
// whose result documents nothing, such as an undefined_word from a word
// not yet defined, is not kept, so each describe evaluates it again and
// shows its result once that word is defined.
//
// Every `describe` / hover render site goes through here rather than calling
// help.FormatDynamic directly, so there is one place where the synthetic
// evaluation can happen and it is a place the user asked for output. The
// evaluation is still fully hermetic (makeDynamicEval's seven channels): it
// now runs inside the user's RUN rather than their CHECK, so it must not
// disturb the def stack, the budget, the recording or the diagnostics of the
// program that called `describe`.
func FormatWordHelp(r *core.Registry, info help.FuncInfo) string {
	if r.IsHelpWord(info.Name) {
		results, _ := r.HelpExamples(info.Name)
		if eval := makeDynamicEval(r); eval != nil {
			if found := help.DynamicExamples(info, results, eval); len(found) > 0 {
				maps.Copy(found, results)
				r.NoteHelpExamples(info.Name, found)
				results = found
			}
		}
		info.Results = results
	}
	return help.FormatDynamic(info)
}

// makeDynamicEval returns a function that parses and evaluates a boru
// expression, returning the formatted result. Returns nil if ParseFunc
// is not set.
func makeDynamicEval(r *core.Registry) func(string) (string, error) {
	if r.ParseFunc == nil {
		return nil
	}
	return func(expr string) (string, error) {
		vals, err := r.ParseFunc(expr)
		if err != nil {
			return "", err
		}
		savedOut := r.Output
		r.Output = io.Discard
		defer func() { r.Output = savedOut }()
		// The synthetic example evaluation is DOCUMENTATION, not the user's
		// program, and MUST be fully hermetic — it once fired from the register
		// hook on EVERY fn registration, INCLUDING the program's own `def f fn […]`
		// DURING the check pass, so any trace it leaves contaminates that very
		// program's analysis. Six leak channels are closed:
		//   1. Check diagnostics — snapshot + truncate (the decision.boru false
		//      positives from synthetic stand-in args).
		//   2. Def-stack bindings — snapshot + restore (an example that `def`s).
		//   3. Check-mode step budget — snapshot + restore (IsolateBudget). The
		//      synthetic run shares the registry's StepCount; a doc example that
		//      runs many steps — most acutely a RECURSIVE macro, which loops to
		//      the step ceiling — would otherwise burn the real program's shared
		//      budget and short-circuit its later statements (e.g. a subsequent
		//      `macroexpand (recursive-macro …)` never gets reached).
		//   4. Filesystem — swap the active FileOps for a FRESH seeded
		//      in-memory implementation for this one evaluation (and restore
		//      after). Without this, registering the io words (read/write/
		//      folder — e.g. a test helper installing them bare, or a host
		//      registering fs words) evaluated their generated examples
		//      against the registry's REAL FileOps: `write 'd' 'e'` created
		//      a file named d in the process's cwd. A fresh seed per expr
		//      also keeps results order-independent; the seed matches
		//      genhelp and the help-example validation test, so dynamic and
		//      precomputed results agree.
		//   5. Input — an example of a reading word (stdin) must consume an
		//      empty hermetic reader, never the process's stdin.
		//   6. The fn-body ANALYSIS MEMO family (IsolateFnAnalysis) — the
		//      example's own AnalyseFnBody of the user's real body is
		//      memoised under a key that renders arg TYPE NAMES only, so the
		//      program's own call site took the memo HIT and was handed the
		//      EXAMPLE's residual instead of analysing its concrete args. The
		//      dispatch that should have failed was never attempted, and
		//      channel 1 ate the evidence: `def app fn [[nd:Any m:Map] [Any]
		//      [nd (m get "inc") apply]]  def rules {inc: 42}  app 5 rules`
		//      reported NOTHING on the FIRST check in a process (the example
		//      was evaluated once per process — help's result memo was
		//      package-level then) and its two real errors on every later one.
		// Real construction-time body checking is a first-class pass
		// (checkFnBodyAtConstruction), so suppressing the eval's diagnostics is sound.
		defer r.Check.IsolateBudget()()
		defer r.Check.IsolateFnAnalysis()()
		diagBase := len(r.Check.Diagnostics)
		defer r.Check.TruncateDiagnostics(diagBase)
		// A CONTENT-preserving snapshot (SnapshotEntries), not the depth-based
		// Defs.Snapshot: the depth restore can only truncate, so an example
		// that ran `undef` on a pre-existing name — or an overlapping
		// redefinition — escaped the region while the ledger bracket below
		// suppressed its note (Codex P2, PR #418). The entries restore is IN
		// PLACE and gen-guarded — a table swap (RestoreBindings) breaks every
		// reference the enclosing pass holds across this hook, which fires
		// mid-install.
		defsSnap := r.Defs.SnapshotEntries()
		defer r.Defs.RestoreEntriesSnapshot(defsSnap)

		prevOps, hadOps, _ := r.Capabilities.Get(praxis.CapFileOps)
		prevMem, hadMem, _ := r.Capabilities.Get(praxis.CapMemFileOps)
		mem := capabilities.NewMem()
		for _, name := range []string{"a", "b", "c", "d", "e"} {
			mem.Files[name] = []byte("file-" + name + "-content")
		}
		_ = r.Capabilities.Set(praxis.CapFileOps, capabilities.FileOps(mem))
		_ = r.Capabilities.Set(praxis.CapMemFileOps, capabilities.FileOps(mem))
		restoreCap := func(key string, prev any, had bool) {
			if had {
				_ = r.Capabilities.Set(key, prev)
			} else {
				_, _ = r.Capabilities.Delete(key)
			}
		}
		defer restoreCap(praxis.CapFileOps, prevOps, hadOps)
		defer restoreCap(praxis.CapMemFileOps, prevMem, hadMem)
		savedIn := r.Input
		r.Input = strings.NewReader("")
		defer func() { r.Input = savedIn }()

		eng := core.NewTop(r)
		result, err := eng.Run(vals)
		if err != nil {
			return "", err
		}
		var parts []string
		for _, v := range result {
			parts = append(parts, v.String())
		}
		return strings.Join(parts, " "), nil
	}
}

// BuildQualifiedFuncInfo builds help.FuncInfo for a dotted module-export
// name (e.g. "ArrayUtil.indices") by resolving the namespace binding that
// `import` installed in the def stack and reading the export's FnDefInfo
// provenance (Module/Doc) and signatures. Returns nil when name is not a
// dotted name, the namespace is unbound (module not imported), or the word
// is not an exported function. This is the runtime `describe` path; it needs
// no access to the modules package because the namespace value is already a
// facet-carrying namespace Map bound in r.Defs.
func BuildQualifiedFuncInfo(r *core.Registry, name string) *help.FuncInfo {
	dot := strings.IndexByte(name, '.')
	if dot <= 0 || dot >= len(name)-1 {
		return nil
	}
	ns, word := name[:dot], name[dot+1:]
	binding, ok := r.Defs.Top(ns)
	if !ok {
		return nil
	}
	exp, ok := pure.ModuleExportGet(binding, word)
	if !ok {
		return nil
	}
	fnDef, ok := exp.Data().(*core.FnDefInfo)
	if !ok {
		return nil
	}
	return FnDefFuncInfo(name, fnDef)
}

// FnDefFromValue unwraps an FnDefInfo carried by a function Value (e.g. a
// module export's wrapper), for callers outside the engine package that hold
// the Value but not the payload. ok=false when v is not an FnDef.
func FnDefFromValue(v core.Value) (*core.FnDefInfo, bool) {
	src, ok := core.FnDefOf(v.Data())
	if !ok {
		return nil, false
	}
	fn := *src // a copy: callers edit it (modules' export provenance)
	return &fn, true
}

// sigKeywordSlots returns the KEYWORD-slot render overrides for a
// signature: a position with a /q flag AND a concrete Atom pattern
// admits exactly one literal word, and displays as `<word>/q` (e.g.
// def's `def name fn [...]` form shows position 1 as `fn/q`). Nil when
// the signature has no keyword slots. Shared by the two SigInfo
// builders so describe/help render both def-form paths identically.
func sigKeywordSlots(sig core.Signature) map[int]string {
	var kw map[int]string
	for i, pat := range sig.Patterns {
		// A keyword slot is a /q position with a CONCRETE Atom pattern.
		// IsConcrete filters bare atom nodes / type literals, so the
		// AsAtom below always yields the name (err path is a plain skip,
		// no separate branch).
		if !sig.QuoteArgs[i] || !core.IsConcrete(&pat) || !pat.Parent().ConformsTo(core.TAtom) {
			continue
		}
		if name, err := core.AsAtom(pat); err == nil {
			if kw == nil {
				kw = map[int]string{}
			}
			kw[i] = name + "/q"
		}
	}
	return kw
}

// FnDefFuncInfo builds a help.FuncInfo from a function's FnDefInfo, under the
// display label (e.g. "ArrayUtil.indices"). It carries module provenance
// (Module/Doc) when present and prefers the signatures' authored Returns —
// module wrappers declare them explicitly — falling back to inferReturns for
// core words whose Returns are derived. Shared by the qualified-name path
// above and any caller that already holds an FnDefInfo (e.g. the CLI).
func FnDefFuncInfo(display string, fn *core.FnDefInfo) *help.FuncInfo {
	info := &help.FuncInfo{
		Name:        display,
		ForwardArgs: fnDefForwardEligible(fn),
		Module:      fn.Module,
		Doc:         fn.Doc,
		Examples:    fn.Examples,
	}
	// A module export has no static help Entry; a bare core word might.
	if fn.Module == "" {
		info.Entry = help.Lookup(fn.Name)
	}
	for i := range fn.Signatures {
		sig := fn.Signatures[i]
		if sig.Fallback {
			continue
		}
		si := help.SigInfo{BarrierPos: sig.BarrierPos, Keywords: sigKeywordSlots(sig)}
		for j, t := range sig.ArgTypes() {
			si.Args = append(si.Args, sigArgDisplay(&sig, j, t))
		}
		if len(sig.Returns) > 0 {
			for _, t := range sig.Returns {
				si.Returns = append(si.Returns, t.String())
			}
		} else {
			si.Returns = pure.InferReturns(fn.Name, sig)
		}
		info.Sigs = append(info.Sigs, si)
	}
	return info
}

// sigArgDisplay renders the declared type at sig position i for the
// describe listing. A negation Pattern on the slot (e.g. fn's triple
// form, whose input slot is `Any` constrained by `tnot List`) IS the
// dispatch-visible contract, so it displays as `(tnot List)` instead of
// the bare slot type. All other patterns keep the historical bare-type
// rendering.
func sigArgDisplay(sig *core.Signature, i int, t *core.Type) string {
	pat, ok := sigDisplayPattern(sig, i)
	if !ok || !core.IsNegation(pat) {
		return t.String()
	}
	ni, _ := core.AsNegation(pat) // payload presence guaranteed by IsNegation
	inner := ni.Inner
	if core.IsBareTypeNode(&inner) {
		return "(tnot " + (&inner).Leaf() + ")"
	}
	return "(tnot " + inner.String() + ")"
}

// sigDisplayPattern returns the Pattern declared at sig position i,
// consulting Params first (the normalized store) and falling back to
// the positional Patterns mirror for a sig that has not been
// normalized (mirrors eng's unexported sigPattern).
func sigDisplayPattern(sig *core.Signature, i int) (core.Value, bool) {
	if i < len(sig.Params) && sig.Params[i].Pattern != nil {
		return *sig.Params[i].Pattern, true
	}
	if len(sig.Params) == 0 && sig.Patterns != nil {
		p, ok := sig.Patterns[i]
		return p, ok
	}
	return core.Value{}, false
}

// fnDefForwardEligible reports whether any signature can collect forward
// arguments. Unlike HasForwardSigs (which only counts a positive resolved
// BarrierPos), this also treats the -1 "all-forward" sentinel as forward —
// module wrappers carry BarrierPos: -1 and are called in forward form, so
// describe should show forward precedence for them. Only a sig pinned to 0
// (pure stack) is non-forward.
func fnDefForwardEligible(fn *core.FnDefInfo) bool {
	for i := range fn.Signatures {
		if fn.Signatures[i].BarrierPos != 0 {
			return true
		}
	}
	return false
}

// BuildFuncInfo extracts dynamic signature data from the registry for a word.
func BuildFuncInfo(r *core.Registry, name string) *help.FuncInfo {
	fn := r.Lookup(name)
	if fn == nil {
		// Check if it's a simple def (not a function)
		if r.Defs.Has(name) {
			return &help.FuncInfo{
				Name:  name,
				Entry: help.Lookup(name),
			}
		}
		return nil
	}

	info := &help.FuncInfo{
		Name:        fn.Name,
		ForwardArgs: fn.HasForwardSigs(),
		Entry:       help.Lookup(name),
	}

	for _, sig := range fn.Signatures {
		if sig.Fallback {
			continue
		}
		si := help.SigInfo{BarrierPos: sig.BarrierPos, Keywords: sigKeywordSlots(sig)}
		for j, t := range sig.ArgTypes() {
			si.Args = append(si.Args, sigArgDisplay(&sig, j, t))
		}
		si.Returns = pure.SigReturnNames(fn.Name, sig)
		info.Sigs = append(info.Sigs, si)
	}

	return info
}
