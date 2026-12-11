package pure

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// The module mechanism: module, import and export. module runs a body of
// code as a module, on a registry of its own, and answers the module; export,
// in a module body, publishes a namespace of the body's names; import binds a
// module's namespaces in the importer — a module value's, an inline body's, a
// native module's (`import "boru:math-util"`, through the resolver the host
// installs) or a file's (through the loader the host installs: finding and
// reading a file is an effect, so loading a module from a file is not this
// package's). The words that run a body and bind its exports are here
// (RunModuleBody); the import forms are in module_import.go.

// moduleNatives are the module words: module, import and export.
func moduleNatives() []core.NativeFunc {
	return []core.NativeFunc{
		{
			Name: "module",

			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList},
				NoEvalArgs: map[int]bool{0: true},
				Impl:       core.Go(moduleHandler, core.RunInCheck()),
				Returns:    []*core.Type{core.TModule},
				BarrierPos: -1,
			}},
		},
		{
			Name: "import",

			Signatures: []core.Signature{
				{
					Args:       []*core.Type{core.TModule},
					Impl:       core.Go(importAllHandler, core.RunInCheck()),
					Returns:    []*core.Type{},
					BarrierPos: -1,
				},
				{
					// The leading list holds export *names* to rename
					// (`import [Orig Renamed] mod`) — import name syntax,
					// not evaluable expressions. NoEvalArgs keeps them raw
					// (bare words never degrade to data, so without this
					// the unbound names would raise undefined_word).
					Args:       []*core.Type{core.TList, core.TModule},
					NoEvalArgs: map[int]bool{0: true},
					Impl:       core.Go(importRenameHandler, core.RunInCheck()),
					Returns:    []*core.Type{},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TAtom, core.TModule},
					Impl:       core.Go(importSingleRenameHandler, core.RunInCheck()),
					Returns:    []*core.Type{},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TString},
					Impl:       core.Go(importFileHandler, core.RunInCheck()),
					Returns:    []*core.Type{core.TModule},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TList, core.TString},
					NoEvalArgs: map[int]bool{0: true},
					Impl:       core.Go(importFileRenameHandler, core.RunInCheck()),
					Returns:    []*core.Type{},
					BarrierPos: -1,
				},
				// Inline module forms: use /q to capture "module" as a quoted word
				// instead of executing it as a function.
				{
					Args:       []*core.Type{core.TAtom, core.TList},
					QuoteArgs:  map[int]bool{0: true},
					NoEvalArgs: map[int]bool{1: true},
					Impl:       core.Go(importInlineHandler, core.RunInCheck()),
					Returns:    []*core.Type{},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TList, core.TAtom, core.TList},
					QuoteArgs:  map[int]bool{1: true},
					NoEvalArgs: map[int]bool{0: true, 2: true},
					Impl:       core.Go(importInlineRenameHandler, core.RunInCheck()),
					Returns:    []*core.Type{},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TAtom, core.TAtom, core.TList},
					QuoteArgs:  map[int]bool{1: true},
					NoEvalArgs: map[int]bool{2: true},
					Impl:       core.Go(importInlineSingleRenameHandler, core.RunInCheck()),
					Returns:    []*core.Type{},
					BarrierPos: -1,
				},
			},
		},
		// ---- export (top-level no-op) ----
		//
		// `export` does its real work only inside an import context, where
		// RunModuleBody registers a collecting handler on the module
		// sub-registry that shadows this one. At the top level — running a
		// file directly (`boru foo.boru`) or in the REPL — there is nowhere
		// to export to, so `export` is a no-op that simply consumes its
		// (name, map) arguments. This lets a single file both run
		// standalone and export a namespace when imported. See §8.3 in the
		// DX report. The branch arity/types mirror the real handler
		// (RunModuleBodyCover's) so dispatch behaves identically.
		{
			Name: "export",

			Signatures: []core.Signature{
				{
					Args:       []*core.Type{core.TAtom, core.TMap},
					Impl:       core.Go(exportNoopHandler, core.RunInCheck()),
					Returns:    []*core.Type{},
					BarrierPos: -1,
				},
				{
					Args:       []*core.Type{core.TString, core.TMap},
					Impl:       core.Go(exportNoopHandler, core.RunInCheck()),
					Returns:    []*core.Type{},
					BarrierPos: -1,
				},
			},
		},
	}
}

// RunModuleBody runs elems as a module body, on a registry of its own that
// the host's Modules.NewBody builds, and answers the module: the exports the
// body made, and the registry it ran on. Without a NewBody, the body is
// refused.
func RunModuleBody(parent *core.Registry, elems []core.Value) (core.ModuleDesc, error) {
	return RunModuleBodyCover(parent, elems, "", "")
}

// RunModuleBodyCover is RunModuleBody with optional coverage tagging: when
// coverID is non-empty AND a coverage run is armed, the module's sub-registry
// is tagged so its module-load rows AND its later fn-body rows attribute to
// coverID, and coverSrc is registered as the denominator source. A file import
// under `Test.cover` passes the import string + file text; every other caller
// passes "" (no tagging, no cost).
func RunModuleBodyCover(parent *core.Registry, elems []core.Value, coverID, coverSrc string) (core.ModuleDesc, error) {
	// No body runs without a registry to run on, and nothing is reported
	// as having run.
	if parent.Modules.NewBody == nil {
		return core.ModuleDesc{}, parent.BoruError("module_error",
			"module: no registry to run a module body on (the host sets Modules.NewBody)", "module")
	}
	// `boru check` runs this for real (see the CheckMode note below and eng's
	// "module_body_executed_in_check" severity entry), so say so. The command
	// is documented as "type-check without running", and the body's non-effect
	// work — every def, every computation — happens here. Emitted per
	// execution and not deduped: file modules are never cached, so the count
	// IS the finding, and the residual effect classes multiply with it.
	//
	// Scoped to a PURE check pass. A compile pass also runs the body, but
	// there that execution is the program's own (the VM does not re-import),
	// so it is not a finding and its effects stay real — the same split
	// modelEffects turns on below.
	//
	// KNOWN UNDERCOUNT, deliberate: a module imported from inside a module
	// body draws no entry. The advisory lands on parent.Check, and a module
	// sub-registry owns its own CheckState by design
	// (design/legacy/module-fn-checkstate-ownership.1.ignore §3.2), so a nested body's
	// entry would be recorded where nothing reads it. The nested body IS
	// modelled — only its report is missing.
	inPureCheck := parent.Check.IsActive()
	if inPureCheck {
		ref := coverID
		if ref == "" {
			ref = "an inline module body"
		}
		parent.Check.AddDiagnostic(core.CheckDiagnostic{
			Code: "module_body_executed_in_check",
			Detail: "check executed " + ref + " for real: `import` runs during " +
				"check so the module's exports can be typed, and check mode is " +
				"not propagated into a module body (carrier-stripping would " +
				"destroy the concrete export names). Its filesystem writes and " +
				"its output were MODELLED — a mem-over-host overlay and a " +
				"discarded writer — so neither escaped; a network send and a " +
				"stdin read are not modelled and still do",
			Word: "import",
		})
	}
	// The host builds the body's registry (core.ModuleRegistry.NewBody): the
	// words a program has, and what else of the importer's the host gives a
	// module body — lang's gives it the importer's streams and observe hooks
	// (the coverage hook, the warnings, the ID stream), its file system,
	// formats, host capabilities and policy. The streams and the hooks are
	// the host's to give: a pure word reaches neither (ADR-017). What
	// follows is what every body takes from its importer, whoever built its
	// registry.
	modReg, err := parent.Modules.NewBody(parent)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	// The module's minted types (refine newtypes, classes) escape to the
	// importer through its exports, so they must draw IDs from the
	// importing tree's counter — a fresh counter would let the module's
	// Nth mint collide with the parent's Nth mint, making one module's
	// newtype teq-identical to another's. See eng TypeTable.mintID and
	// lang/spec/module-instance.tsv §7.
	modReg.Types.AdoptSeqFrom(parent.Types)
	// Coverage (coverage.go): tag the module sub-registry BEFORE its body runs,
	// so the module-load rows (def / export lines) attribute too — not just the
	// fn-body rows exercised later. Gated on an armed coverage run (the
	// importer's CoverageArmed), so an ordinary import tags nothing; the body
	// reports through the observe hooks its host's NewBody gave it.
	if coverID != "" && parent.CoverageArmed() {
		modReg.SetCoverID(coverID)
		parent.RegisterCoverSource(coverID, coverSrc)
	}
	modReg.ParseFunc = parent.ParseFunc
	modReg.BaseDir = parent.BaseDir
	modReg.BaseFile = parent.BaseFile
	// The TCO kill switch must follow module code: intra-module tail
	// recursion runs on THIS registry (module fns are InstallFnDef'd
	// here and dispatch via execMatch inside CallBoru's sub-engine), so
	// a host that disables elision on the parent expects module frames
	// to nest too. Counters stay per-registry.
	modReg.TCO.Disable = parent.TCO.Disable
	// The module's own source text, for error excerpts from fns that
	// run later via CallBoru on this sub-registry (file imports set it
	// to the module file; inline modules inherit the entry source).
	modReg.Source = parent.Source
	// CheckMode is deliberately NOT propagated to the module sub-
	// registry. Module bodies need concrete string literals (used as
	// export names / map keys) which carrier-stripping under CheckMode
	// destroys. A typo inside an inline module body therefore raises
	// a hard `undefined_word` error from stepWord and aborts the
	// import; the user sees a clear single-error diagnostic and can
	// fix the body before re-running. Top-level / if / do / for / fn
	// bodies all stay in CheckMode and collect every typo as usual.
	//
	// What IS propagated is the other half of what check mode does. Check
	// mode strips values to carriers AND substitutes handlers; only the
	// first breaks module bodies, so ModelEffects carries the second across
	// on its own: values stay concrete, effect BACKENDS are substituted.
	// That is what makes `boru check` honest about "type-check without
	// running" — the body still runs, and still produces the exports the
	// checker needs to type `Mod.v`, but its writes go nowhere.
	//
	// Propagated transitively (a module body's own imports inherit it) and
	// derived from the PARENT's state rather than set by the caller, so
	// there is no import path that can forget it.
	//
	// The two substitutions:
	//
	//   - filesystem — a mem-over-host overlay, installed lazily by
	//     EffectiveFileOps/hostOrModelled once ModelEffects is on. Every fs
	//     mutation in the tree already routes through EffectiveFileOps
	//     (write, folder, remove, open, lock, mmap, temp, positioned
	//     writes), so one substitution covers the whole class, and reads
	//     still resolve — a write-then-read-back body sees its own bytes.
	//   - output — io.Discard in place of the importer's writers, which the
	//     host's NewBody gives a body whose importer models its effects
	//     (lang's newModuleBody does; a pure word touches no stream), so a
	//     body that prints at load draws nothing during check. Discarding
	//     rather than counting is also what keeps the effect ledger
	//     (core effects.go) honest: nothing escaped during check, so nothing
	//     is counted.
	//
	// Input is NOT substituted, and that is the rule not an omission: the
	// mode models WRITES. Reads stay real so no body that loads today can
	// start failing under check — an EOF stdin would make a body that reads
	// input at load report a check error for a program that runs fine.
	// Network sends stay real too, and note WHY, because a substitutable
	// transport does exist (capabilities.HTTPOps, which fetch resolves its
	// http.Client transport from) — so the reason is not "no seam". It is
	// that no synthetic response is safe to invent: a fabricated status
	// takes a wrong branch and a fabricated body fails a real parse, so
	// modelling a fetch would break bodies that work, which is the one test
	// the write classes pass and this one does not. Both residuals are
	// recorded in design/verse-report-defects-investigation.0.md §D.
	//
	// A pure check pass (Check.Begin — the `check` subcommand, the CLI's
	// quiet pre-flight, lang.Boru.Check) is nobody's execution and is
	// modelled; a run is the execution and stays real.
	if inPureCheck || parent.Check.ModelsEffects() {
		modReg.Check.ModelEffects = true
	}

	// Inherit the module CONFIG (InitFunc + Resolver) as a unit, then
	// run InitFunc to seed the child sub-registry with native words.
	// Using ModuleRegistry.InheritConfig rather than copying fields one
	// at a time is what keeps a future config field from being silently
	// dropped here — the Resolver omission that broke `import "boru:math-util"`
	// from file-imported modules (native imports only worked at the top
	// level) was exactly that field-by-field bug.
	modReg.Modules.InheritConfig(parent.Modules)
	if modReg.Modules.InitFunc != nil {
		modReg.Modules.InitFunc(modReg)
	}

	// Inherit parent context so module can read parent values.
	// The module's Run will push its own copy-on-write layer on top.
	if parentCtx := parent.Contexts.Top(); parentCtx != nil {
		modReg.Contexts.PushExisting(parentCtx)
	}

	// The body runs inside the import that asked for it, on the importer's
	// goroutine and further down its stack: its nesting is counted where
	// the importer's is, so an import reached from inside an import is one
	// descent (core's evalstack.go).
	modReg.NestUnder(parent)

	exports := make(map[string]*core.OrderedMap)

	exportHandler := func(name string, rawMap core.ReadMap) {
		resolved := core.NewOrderedMap()
		for _, key := range rawMap.Keys() {
			val, _ := rawMap.Get(key)
			ev := resolveModuleExport(modReg, val)
			resolved.Set(key, ev)
			// An exported fn's body gets the declaration-shaped analysis a
			// top-level fn gets at construction, on the IMPORTING pass, in
			// the module registry it was written in (NUR128: a module
			// body's own check is inactive, so a dead branch in an exported
			// fn was reported only when someone called it).
			if fd, isFn := ev.Data().(*core.FnDefInfo); isFn {
				core.NoteFnBodyPendingIn(parent, modReg, *fd)
			}
		}
		exports[name] = resolved
	}

	// Drop the inherited top-level no-op `export` (registered in the
	// default registry so files run standalone — see §8.3) before
	// installing the real collecting handler. RegisterNativeFunc APPENDS
	// signatures to an existing word, so without this delete the no-op's
	// (Atom|String, Map) sigs would shadow the collecting sigs and module
	// exports would be silently discarded.
	modReg.Defs.Delete("export")
	modReg.RegisterNativeFunc(core.NativeFunc{
		Name: "export",

		Signatures: []core.Signature{
			{
				Args: []*core.Type{core.TAtom, core.TMap},
				Impl: core.Go(func(eargs []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					if !core.IsConcrete(&eargs[1]) {
						return nil, parent.BoruError("export_error", "export: value must be a concrete map, got type literal", "export")
					}
					_as1, _ := eargs[0].AsConcreteAtom()
					_m, _ := core.AsMap(eargs[1])
					exportHandler(_as1, _m)
					return nil, nil
				}),
				Returns: []*core.Type{}, BarrierPos: -1,
			},
			{
				Args: []*core.Type{core.TString, core.TMap},
				Impl: core.Go(func(eargs []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					if !core.IsConcrete(&eargs[1]) {
						return nil, parent.BoruError("export_error", "export: value must be a concrete map, got type literal", "export")
					}
					_as2, _ := eargs[0].AsConcreteString()
					_m, _ := core.AsMap(eargs[1])
					exportHandler(_as2, _m)
					return nil, nil
				}),
				Returns: []*core.Type{}, BarrierPos: -1,
			},
		},
	})

	// A module body is code: unquoted words (as the parser yields them)
	// run; quoted strings and atoms are DATA and are left untouched. A
	// string is never silently promoted to a word and dispatched — a
	// quoted value whose text happens to name a word (`"def"`, `"print"`)
	// stays a string, the same contract `do` and every other evaluator
	// honour.
	// The module's identity is drawn BEFORE the body runs so every type
	// the body mints (refine / class) is owner-stamped with this
	// module's token — the provenance the ownership-anchored signature
	// rules verify at def-merge and transplant time
	// (design/OPEN-WORDS.1.md §4).
	//
	// That stamp is what holds a module body to the core-word extension
	// rule: `def <core word> fn […]` here reaches InstallWordExtension,
	// which hands this registry's MintOwner to requireOwnedAnchor
	// (core/go/word_extend.go) — every added signature that takes
	// arguments needs a nominal type carrying this owner, or the def
	// raises [boru/extend_owner]. A top-level program meets the same
	// check under OwnerProgram, so the registry carries no "module scope"
	// mark of its own. Pinned by lang/spec/open-words.tsv §6 and
	// TestModuleExtendFileUserTypeRule (lang/go/test).
	//
	// NUR389: NextID counts the modules THIS parent has imported, and a
	// module body's own imports count from zero again, so the token is
	// not unique across an import tree — the Nth module here and the Nth
	// module it imports itself both read "module#mod_N".
	modID := parent.Modules.NextID()
	modReg.Types.MintOwner = "module#" + modID
	sub := core.New(modReg)
	_, err = sub.Run(elems)
	if err != nil {
		return core.ModuleDesc{}, err
	}

	desc := core.ModuleDesc{
		ID:      modID,
		Exports: exports,
		Kind:    "inline", // overridden by the host's loader and resolver
		// The body registry — import transports escaped type machinery
		// (adopted type nodes, constructing ideals) from here, which is
		// what lets a FACADE module re-export another module's type
		// literal and keep it constructible (adoptEscapedTypes).
		Src: modReg,
	}
	return desc, nil
}

func moduleHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if !core.IsConcrete(&args[0]) {
		return nil, r.BoruError("module_error", "module: argument must be a concrete list, got type literal", "module")
	}
	_lst, _ := core.AsList(args[0])
	desc, err := RunModuleBody(r, _lst.Elems())
	if err != nil {
		return nil, fmt.Errorf("module: %w", err)
	}
	return []core.Value{core.NewModuleInstance(desc)}, nil
}

// exportNoopHandler is the top-level `export` handler: it discards the
// export name and map, producing no value. The real collecting handler
// is registered per-module in RunModuleBody and shadows this one. See
// the "export (top-level no-op)" entry above and §8.3 in the DX report.
//
// In CHECK mode it does one thing before discarding: it records every export
// value as a use of its def. A standalone module file (`boru check trie.boru`)
// reaches this no-op, not the collecting handler — so without this, every
// reference-exported public word (`export "X" { make: impl/v }`) is falsely
// flagged unused_def precisely because it is public. The map arrives already
// auto-evaluated, so `name/v` values are fn data whose name is read off the
// FnDefInfo; a bare name resolves through ResolveRef (which also records it).
func exportNoopHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if r == nil || !r.Check.IsActive() || len(args) < 2 || !core.IsConcrete(&args[1]) {
		return nil, nil
	}
	m, err := core.RequireConcreteMap(args[1], "export")
	if err != nil {
		return nil, nil
	}
	for _, key := range m.Keys() {
		v, _ := m.Get(key)
		if fnDef, ok := v.Data().(*core.FnDefInfo); ok && fnDef.Name != "" {
			r.Check.RecordUse(fnDef.Name)
			continue
		}
		switch {
		case core.IsWord(&v):
			w, _ := core.AsWord(&v)
			r.Check.RecordUse(w.Name)
		case core.IsAtom(v):
			a, _ := core.AsAtom(v)
			r.Check.RecordUse(a)
		case v.Parent().ConformsTo(core.TString):
			// A bare name in an export map can survive as a String after
			// auto-eval; treat its text as the referenced name.
			if s, sok := core.AsString(v); sok == nil {
				r.Check.RecordUse(s)
			}
		}
	}
	return nil, nil
}

// resolveModuleExport resolves an export map value through the module's
// def stacks. If the value is a string, atom, or word that names a def'd word,
// the def body is returned. Otherwise the value is returned as-is.
func resolveModuleExport(modReg *core.Registry, v core.Value) core.Value {
	// A function value — typically produced by `name/v` in the export
	// map, which auto-evaluates to the bound fn as data — must carry the
	// module registry so it executes in module scope (resolving module-
	// private words) when called after import.
	if fnDef, ok := v.Data().(*core.FnDefInfo); ok {
		// An exported word (the public API) IS used — record it so check mode
		// does not falsely flag every exported impl as unused_def. The `name/v`
		// reference form auto-evaluates to the bound fn HERE (as data), so the
		// name was never stepped through the normal dispatch/ResolveRef use path.
		modReg.Check.RecordUse(fnDef.Name)
		// THIS module's own fn is minted afresh, a Go-built one is adopted,
		// and one homed ELSEWHERE (imported and re-exported) passes through —
		// HomeExportedFn holds the rule.
		homed, _ := core.HomeExportedFn(v, modReg)
		return homed
	}
	// A bare name (word/string/atom) resolves by lookup in the module
	// registry. After auto-eval this path is reached mainly in check
	// mode and for type/value names that resolved to themselves.
	var name string
	if core.IsWord(&v) {
		_as3, _ := core.AsWord(&v)
		name = _as3.Name
	} else if v.Parent().ConformsTo(core.TString) {
		name, _ = core.AsString(v)
	} else if core.IsAtom(v) {
		name, _ = core.AsAtom(v)
	} else {
		return v
	}
	// A bare-name export value (`{ f: impl }`, `{ Color: Color }`) is a use of
	// that def/type — record it so unused_def does not flag the public API.
	modReg.Check.RecordUse(name)
	// Resolution order: r.Types (canonical home for user-defined
	// types post-§5.2) wins, then DefStacks (value defs and the
	// fn-def stash). Without the r.Types check, exports of named
	// types (`export "color" {Color:Color}`) would leave the value
	// side as an unresolved Word.
	if tv, ok := modReg.TopTypeBody(name); ok {
		homed, _ := core.HomeExportedFn(tv, modReg)
		return homed
	}
	if val, ok := modReg.Defs.Top(name); ok {
		// A fn value carries the module's registry so it executes in the
		// correct context (closure semantics) — stamped at construction for a
		// boru-bodied fn, adopted here for a Go-built one; a non-fn value is
		// returned as-is.
		homed, _ := core.HomeExportedFn(val, modReg)
		return homed
	}
	return v
}

// NewModuleNamespace builds the value `import` binds for one export: a
// PLAIN Map over the export fields, carrying the module-namespace facet
// (export name + owning Module descriptor). The map payload is the
// module's own export *OrderedMap — shared, not copied — so runtime
// export growth (the DSL `register` family) is visible through the
// binding, and the kernel's growth ledger (module_export_growth.go) keys
// per-map state on the same pointer. (The former Ideal/ModuleExport wrapper
// type, FixedID 5001, is retired, and the FixedID is never recycled: see the
// fixedid stability test's retired table.)
func NewModuleNamespace(name string, fields *core.OrderedMap, module core.Value) core.Value {
	if fields == nil {
		fields = core.NewOrderedMap()
	}
	return core.WithModuleNS(core.NewMap(fields), name, module)
}
