package pure

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// import's forms. A module value, an inline body and a native module
// (`boru:<name>`, through the host's resolver, core.ModuleRegistry.Resolver)
// are this package's to load; any other reference — a file, a data file, a
// bare module name — is loaded by the host's loader
// (core.ModuleRegistry.Loader), and refused without one.

func importAllHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	desc, _ := core.AsModuleDesc(args[0])
	return nil, installExports(r, desc, nil)
}

func importRenameHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	desc, _ := core.AsModuleDesc(args[1])
	if !core.IsConcrete(&args[0]) {
		return nil, r.BoruError("import_error", "import: rename list must be a concrete list, got type literal", "import")
	}
	_lst, _ := core.AsList(args[0])
	return nil, installRenamedExports(r, desc, _lst.Elems())
}

func importSingleRenameHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	desc, _ := core.AsModuleDesc(args[1])
	newName, _ := args[0].AsConcreteAtom()
	return nil, installSingleRename(r, desc, newName)
}

func importFileHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	path, _ := args[0].AsConcreteString()
	// In check mode the path string literal has been stripped to a
	// carrier (StripToCarriers), so `path` is empty. We can't read,
	// parse, or analyse the target file without it — but the importing
	// file itself is valid, so a hard error here would block `boru check`
	// on every file that imports a sibling. Treat the import as opaque:
	// return a Module carrier and let analysis continue (imported names
	// resolve to Any, which is the conservative check-mode default).
	if path == "" && r.Check.IsActive() {
		return []core.Value{core.NewCarrier(core.TModule)}, nil
	}
	// In check mode the path literal is preserved (see StripToCarriers /
	// §4.3) so the importing file's cross-module references can be
	// resolved. Loading the target binds its export namespaces, so
	// `Pkg.word` no longer flags undefined_word. But the target may be
	// missing, unparseable, or itself fail to load — none of which should
	// block `boru check` on the importing file. On any such error, fall
	// back to an opaque Module carrier and let analysis continue.
	if r.Check.IsActive() {
		if err := loadImportForCheck(r, path); err != nil {
			mirrorImportRefusal(r, err, importWordPos(r, args[0]))
			return []core.Value{core.NewCarrier(core.TModule)}, nil
		}
		return nil, nil
	}
	if isNativeModImport(path) {
		return nil, resolveNativeMod(r, path)
	}
	loader := r.Modules.Loader
	if loader == nil {
		return nil, noLoader(r, path)
	}
	if !loader.IsPath(path) {
		resolved, err := loader.Resolve(r, path)
		if err != nil {
			return nil, err
		}
		desc, err := loader.Load(r, resolved)
		if err != nil {
			return nil, err
		}
		return nil, installExports(r, desc, nil)
	}
	if loader.IsData(r, path) {
		return loader.Read(r, path)
	}
	desc, err := loader.Load(r, path)
	if err != nil {
		return nil, err
	}
	return nil, installExports(r, desc, nil)
}

// mirrorImportRefusal is the check pass's half of a REFUSED import: one a
// policy denies (NUR079), and one that closes a cycle of imports (NUR537).
// The run raises the coded refusal right here, so where the import
// is reached unconditionally it is a guaranteed error, not an opaque module
// to analyse past: the compile pass records it as the top-level trap (the
// compiled program raises the byte-identical coded error at this import —
// what follows is unreachable), and the check reports it as the mirror it
// is. Any other load failure keeps the opaque-module degradation, and so
// does a refusal under a branch, loop or fn body, whose reach the model
// cannot promise.
//
// A cycle is the importing file's own defect, not the target's: the check
// loads the target as the run does, the target's body imports its way back
// round, and the import that closes the cycle is refused wherever on the
// round it stands. The refusal comes back here inside the load errors of
// the files between, and the check reports it at the import that started
// the round.
func mirrorImportRefusal(r *core.Registry, err error, pos core.SrcPos) {
	var be *core.BoruError
	if !errors.As(err, &be) || !mirroredImportRefusals[be.Code] {
		return
	}
	if !check.CheckAtUncaughtTopLevel(r) {
		return
	}
	core.CheckAddUniqueDiagnostic(r, be.Code, be.Detail, "import", pos)
}

// mirroredImportRefusals are the codes of an import the run refuses for a
// reason the check pass can state as surely as the run does.
var mirroredImportRefusals = map[string]bool{
	"permission_denied":        true,
	"capability_not_installed": true,
	"import_cycle":             true,
}

// importWordPos is where the run's refusal points: the `import` word
// itself (CheckState.CurWordPos, which the engine publishes for the handler
// it is running — the position stampErrPos gives the run's error), else —
// with none recorded — the path operand's.
func importWordPos(r *core.Registry, path core.Value) core.SrcPos {
	if p := r.Check.CurWordPos; p.Row != 0 {
		return p
	}
	return path.Pos()
}

// loadImportForCheck resolves an import in check mode for its export
// symbols only. It mirrors the runtime import paths (native module,
// bare module, file module) but is the single guarded entry the
// check-mode branch of importFileHandler uses so a failure to load the
// target degrades to an opaque module rather than a hard check error.
// Data-file imports are skipped (no exports to bind). See §4.3.
func loadImportForCheck(r *core.Registry, path string) error {
	if isNativeModImport(path) {
		return resolveNativeMod(r, path)
	}
	loader := r.Modules.Loader
	if loader == nil {
		return noLoader(r, path)
	}
	if loader.IsData(r, path) {
		return nil
	}
	resolved := path
	if !loader.IsPath(path) {
		var err error
		resolved, err = loader.Resolve(r, path)
		if err != nil {
			return err
		}
	}
	desc, err := loader.Load(r, resolved)
	if err != nil {
		return err
	}
	return installExports(r, desc, nil)
}

func importFileRenameHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	path, _ := args[1].AsConcreteString()
	// Check mode: the path literal was stripped to a carrier. Skip the
	// import gracefully so `boru check` doesn't hard-fail (see
	// importFileHandler for the full rationale).
	if path == "" && r.Check.IsActive() {
		return nil, nil
	}
	loader := r.Modules.Loader
	if loader == nil {
		return nil, noLoader(r, path)
	}
	if !loader.IsPath(path) {
		resolved, err := loader.Resolve(r, path)
		if err != nil {
			return nil, err
		}
		desc, err := loader.Load(r, resolved)
		if err != nil {
			return nil, err
		}
		_lst, _ := core.AsList(args[0])
		return nil, installRenamedExports(r, desc, _lst.Elems())
	}
	if loader.IsData(r, path) {
		return nil, r.BoruError("import_error", fmt.Sprintf("import: rename not supported for data files (%s)", path), "import")
	}
	desc, err := loader.Load(r, path)
	if err != nil {
		return nil, err
	}
	_lst, _ := core.AsList(args[0])
	return nil, installRenamedExports(r, desc, _lst.Elems())
}

// noLoader refuses an import of a reference the host's loader would load,
// on a registry that has none (core.ModuleRegistry.Loader).
func noLoader(r *core.Registry, ref string) error {
	return r.BoruError("import_error",
		fmt.Sprintf("import: no module loader configured (cannot import %q)", ref), "import")
}

// import: [atom/q list] -> [] — inline module: import module [body]
// The /q captures "module" as a quoted word; the handler runs the body
// to produce a module descriptor, then imports all exports.
func importInlineHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	name := core.DefName(args[0])
	if name != "module" {
		return nil, r.BoruError("import_error", fmt.Sprintf("import: unknown inline form %q (expected 'module')", name), "import")
	}
	if !core.IsConcrete(&args[1]) {
		return nil, r.BoruError("import_error", "import: module body must be a concrete list, got type literal", "import")
	}
	_lst, _ := core.AsList(args[1])
	desc, err := RunModuleBody(r, _lst.Elems())
	if err != nil {
		return nil, fmt.Errorf("import module: %w", err)
	}
	return nil, installExports(r, desc, nil)
}

func importInlineRenameHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	name := core.DefName(args[1])
	if name != "module" {
		return nil, r.BoruError("import_error", fmt.Sprintf("import: unknown inline form %q (expected 'module')", name), "import")
	}
	if !core.IsConcrete(&args[0]) {
		return nil, r.BoruError("import_error", "import: rename list must be a concrete list, got type literal", "import")
	}
	if !core.IsConcrete(&args[2]) {
		return nil, r.BoruError("import_error", "import: module body must be a concrete list, got type literal", "import")
	}
	_lst2, _ := core.AsList(args[2])
	desc, err := RunModuleBody(r, _lst2.Elems())
	if err != nil {
		return nil, fmt.Errorf("import module: %w", err)
	}
	_lst, _ := core.AsList(args[0])
	return nil, installRenamedExports(r, desc, _lst.Elems())
}

func importInlineSingleRenameHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	modName := core.DefName(args[1])
	if modName != "module" {
		return nil, r.BoruError("import_error", fmt.Sprintf("import: unknown inline form %q (expected 'module')", modName), "import")
	}
	if !core.IsConcrete(&args[2]) {
		return nil, r.BoruError("import_error", "import: module body must be a concrete list, got type literal", "import")
	}
	_lst, _ := core.AsList(args[2])
	desc, err := RunModuleBody(r, _lst.Elems())
	if err != nil {
		return nil, fmt.Errorf("import module: %w", err)
	}
	return nil, installSingleRename(r, desc, core.DefName(args[0]))
}

// linkModuleDebugParent links each export-captured module sub-registry
// to the IMPORTING registry (eng SetDebugParent), so engines running
// module fn bodies resolve the importer's LIVE debug hook — the
// `boru debug` session's stepping descends into module fns, and its
// suppression/detach stay authoritative (a copied hook could fire after
// the session disarmed itself). Shared by every import form; a no-op
// for exports that captured no registry.
func linkModuleDebugParent(r *core.Registry, desc core.ModuleDesc) {
	for _, exportMap := range desc.Exports {
		if exportMap != nil {
			for _, key := range exportMap.Keys() {
				if v, ok := exportMap.Get(key); ok {
					if fn, isFn := core.FnDefOf(v.Data()); isFn && fn.HasHome() {
						fn.Registry.SetDebugParent(r)
					}
				}
			}
		}
	}
}

// installExports installs all exports from a module descriptor as defs.
// If names is nil, all exports are installed using their original names.
// Each export is bound as a plain namespace Map whose module-namespace
// facet points at the shared Module instance (NewModuleNamespace).
// Word-extension clones found in the export maps are
// additionally transplanted into r (see transplantWordExtensions) —
// the only error path.
func installExports(r *core.Registry, desc core.ModuleDesc, names []string) error {
	linkModuleDebugParent(r, desc)
	mod := core.NewModuleInstance(desc)
	if names == nil {
		// SORTED, not a map range. The bind ledger's twins are appended in
		// this order, and the arm-residency bridge pairs twins to def-site
		// events by occurrence — so an order that differs run to run makes
		// the compiled stream non-reproducible for a module exporting two or
		// more namespaces. One namespace is trivially stable, which is why no
		// ledgered row exposes it; that is a reason to fix it rather than a
		// reason it does not matter.
		for _, name := range sortedExportNames(desc) {
			core.InstallDef(r, name, NewModuleNamespace(name, desc.Exports[name], mod))
		}
		return transplantWordExtensions(r, desc)
	}
	for _, name := range names {
		if exportMap, ok := desc.Exports[name]; ok {
			core.InstallDef(r, name, NewModuleNamespace(name, exportMap, mod))
		}
	}
	return transplantWordExtensions(r, desc)
}

// sortedExportNames gives installExports a deterministic order over the
// export map. See its caller for why the order is load-bearing.
func sortedExportNames(desc core.ModuleDesc) []string {
	names := make([]string, 0, len(desc.Exports))
	for name := range desc.Exports {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// transplantWordExtensions scans a module's exports for word-extension
// clones (`def <locked word> fn […]` in the module body, exported like
// any other fn) and merges each one's unlocked signatures into the
// importing registry's same-named word — the implicit top-level def
// the importer consented to by importing (design/OPEN-WORDS.0.md
// §2.4). One level only: the transplant lands in r and stops; only a
// re-export propagates further (the re-exporting module's clone then
// carries the signatures under ITS origin — it takes ownership).
// Provenance is the module ref, so a diamond re-import is idempotent
// and quiet, while two different modules extending the same unlocked
// tuple raise [boru/extend_conflict]. When the base word does not
// resolve in r, nothing transplants and the export stays a plain
// namespaced binding (§4.9 — M.word still works). The transplanted
// handlers remain closed over the module's sub-registry, so module-
// private helpers keep resolving.
func transplantWordExtensions(r *core.Registry, desc core.ModuleDesc) error {
	adoptEscapedTypes(r, desc)
	origin := desc.Ref
	if origin == "" {
		// An inline module has no ref; its per-import instance ID is its
		// provenance (each inline `import module […]` is a distinct module).
		origin = "inline#" + desc.ID
	}
	// The exporting module's own mint owner — the AUTHOR the transplant
	// admission verifies source-clone anchors against (host clones carry
	// ExtOwner instead). Src is the module's body/sub-registry.
	owner := ""
	if desc.Src != nil && desc.Src.Types != nil {
		owner = desc.Src.Types.MintOwner
	}
	for _, exportMap := range desc.Exports {
		for _, key := range exportMap.Keys() {
			v, _ := exportMap.Get(key)
			ext, ok := core.IsWordExtension(v)
			if !ok {
				continue
			}
			if err := core.TransplantExtension(r, ext, origin, owner); err != nil {
				return err
			}
		}
	}
	return nil
}

// adoptEscapedTypes walks a module's exports for BARE TYPE LITERALS —
// module-minted types the importer can now reference (`make
// MatrixUtil.Matrix …`, `x is TimeUtil.Timezone`) — and transports each
// one's escaped machinery into the importing registry:
//
//   - the canonical *Type node is ADOPTED into r's TypeTable (same
//     pointer, no re-mint), so the compiled OpPushType path
//     (r.Types.LookupByID) resolves it — without this every
//     force-compiled program using an exported module type aborts with
//     "unresolvable type operand";
//   - the type's constructing IDEAL, when the module's own registry
//     has one and the importer has neither a matching nor a same-named
//     ideal, is registered in r — so `make` keeps working when the
//     literal arrives through a FACADE module that re-exports it (the
//     facade's body registry acquired the ideal when IT imported the
//     defining module, so the transport chains one level per import).
//
// Both steps are idempotent per type: re-adoption of a known ID is a
// no-op and an already-satisfied ideal is left alone. desc.Src is nil
// for descriptors that predate the field (host tests) — nothing to
// transport then.
func adoptEscapedTypes(r *core.Registry, desc core.ModuleDesc) {
	if desc.Src == nil {
		return
	}
	for _, exportMap := range desc.Exports {
		for _, key := range exportMap.Keys() {
			v, _ := exportMap.Get(key)
			if !core.IsBareTypeNode(&v) {
				continue
			}
			canonical := desc.Src.Types.LookupByID(core.IDOf(&v))
			if canonical == nil {
				continue // a builtin literal — the VM's Builtin fallback covers it
			}
			r.Types.Adopt(canonical)
			lit := core.NewTypeLiteral(canonical)
			if r.Ideals.Match(lit) != nil {
				continue // the importer can already construct it
			}
			ideal := desc.Src.Ideals.Match(lit)
			if ideal == nil || r.Ideals.Get(ideal.Name) != nil {
				continue // nothing to transport / a same-named ideal owns the slot
			}
			r.Ideals.Register(ideal)
		}
	}
}

// installRenamedExports applies a rename list to module exports and installs them.
func installRenamedExports(r *core.Registry, desc core.ModuleDesc, renameList []core.Value) error {
	if len(renameList) == 0 {
		return fmt.Errorf("import: empty rename list")
	}
	linkModuleDebugParent(r, desc)
	mod := core.NewModuleInstance(desc)

	if renameList[0].Parent().Equal(core.TList) {
		// Multiple rename pairs: [[from1 to1] [from2 to2] ...]
		for _, pair := range renameList {
			pairElems, _ := core.AsList(pair)
			if pairElems.Len() != 2 {
				return fmt.Errorf("import: rename pair must have exactly 2 elements")
			}
			fromName := valToAtomOrString(pairElems.Get(0))
			toName := valToAtomOrString(pairElems.Get(1))
			exportMap, ok := desc.Exports[fromName]
			if !ok {
				return fmt.Errorf("import: export %q not found in module", fromName)
			}
			core.InstallDef(r, toName, NewModuleNamespace(fromName, exportMap, mod))
		}
	} else {
		// Single rename pair: [from to]
		if len(renameList) != 2 {
			return fmt.Errorf("import: rename list must have exactly 2 elements (from to)")
		}
		fromName := valToAtomOrString(renameList[0])
		toName := valToAtomOrString(renameList[1])
		exportMap, ok := desc.Exports[fromName]
		if !ok {
			return fmt.Errorf("import: export %q not found in module", fromName)
		}
		core.InstallDef(r, toName, NewModuleNamespace(fromName, exportMap, mod))
	}
	// Renaming the namespace does not opt out of the module's word
	// extensions — the extension targets the base word, not the
	// namespace name. The firewall idiom is the opt-out.
	return transplantWordExtensions(r, desc)
}

// installSingleRename renames the single export in a module to newName.
// If the module has zero or more than one export, an error is returned.
func installSingleRename(r *core.Registry, desc core.ModuleDesc, newName string) error {
	linkModuleDebugParent(r, desc)
	mod := core.NewModuleInstance(desc)
	if len(desc.Exports) == 0 {
		return fmt.Errorf("import: module has no exports to rename")
	}
	if len(desc.Exports) != 1 {
		return fmt.Errorf("import: rename requires module with exactly one export, got %d", len(desc.Exports))
	}
	for name, exportMap := range desc.Exports {
		core.InstallDef(r, newName, NewModuleNamespace(name, exportMap, mod))
	}
	return transplantWordExtensions(r, desc)
}

// isNativeModImport returns true if the path looks like a native module
// import (starts with "boru:").
func isNativeModImport(path string) bool {
	return strings.HasPrefix(path, "boru:")
}

// resolveNativeMod resolves a native module import (e.g. "boru:math-util").
// The module name is extracted from the "boru:" prefix and resolved via the
// registry's NativeModResolver callback. The resolver returns a ModuleDesc
// whose exports are installed as defs, just like file-based modules.
// Each native module is loaded at most once per registry.
func resolveNativeMod(r *core.Registry, path string) error {
	name := strings.TrimPrefix(path, "boru:")
	if name == "" {
		return fmt.Errorf("import: empty native module name in %q", path)
	}
	if desc, ok := r.Modules.LoadedDesc(name); ok {
		// Already resolved once in this registry. Re-bind any namespace
		// defs that are no longer present — a fn-body / property-body
		// import installs the namespace via InstallDef, which CallBoru's
		// def-cleanup then strips, leaving the module marked loaded but
		// `pkg` unbound for the next call. Rebinding only the absent names
		// keeps repeated top-level imports from stacking shadow bindings.
		// See §11b.1 in the DX report.
		ensureExportsBound(r, desc)
		// Re-run the word-extension transplant too: an `undef add` may
		// have popped the module's extension, and a re-import is the
		// natural way to restore it. Idempotent by origin, so a plain
		// repeated import installs nothing.
		return transplantWordExtensions(r, desc)
	}
	if r.Modules.Resolver == nil {
		return r.BoruError("import_error",
			fmt.Sprintf("import: native module resolver not configured (cannot import %q)", path), "import")
	}
	desc, err := r.Modules.Resolver(name, r)
	if err != nil {
		// A refusal arrives CODED — a host's gate in front of the
		// resolver, such as praxis.PolicyResolver, answers a
		// *core.BoruError — and is surfaced as it is, so its code reaches
		// the program; any other failure keeps the import prefix.
		var be *core.BoruError
		if errors.As(err, &be) {
			return err
		}
		return fmt.Errorf("import: %w", err)
	}
	// NUR045: stamp the per-export policy identity before the exports
	// are installed, so every binding that flows out of installExports
	// (and every sig copied from one) carries the gate.
	core.StampModuleCallGates(desc.Exports, "boru:"+name)
	if err := installExports(r, desc, nil); err != nil {
		return err
	}
	r.Modules.MarkLoaded(name, desc)
	return nil
}

// ensureExportsBound re-installs any module-namespace defs that are not
// currently bound. Used when re-importing an already-resolved native
// module whose namespace binding was torn down (e.g. by CallBoru's
// fn-body def-cleanup). Only absent names are installed, so a plain
// repeated top-level import stays a no-op rather than stacking bindings.
// The re-bind MUST be a real facet-carrying namespace, exactly like the
// first-load installExports — a facet-LESS Map here would make the
// re-bound namespace a different value kind (pure.ModuleNSFields
// answers nil), so mini/parse kind lookups and `$module`/`$name` reads
// would break after any teardown+re-import.
func ensureExportsBound(r *core.Registry, desc core.ModuleDesc) {
	mod := core.NewModuleInstance(desc)
	// SORTED, for installExports' reason: these installs note bind-ledger
	// transitions, and anything pairing against them by occurrence order
	// must not be reading from a map.
	for _, name := range sortedExportNames(desc) {
		if !r.Defs.Has(name) {
			core.InstallDef(r, name, NewModuleNamespace(name, desc.Exports[name], mod))
		}
	}
}

// valToAtomOrString extracts a string from a Value that is an atom, string, or word.
func valToAtomOrString(v core.Value) string {
	if core.IsWord(&v) {
		_as4, _ := core.AsWord(&v)
		return _as4.Name
	}
	if core.IsAtom(v) {
		_as5, _ := core.AsAtom(v)
		return _as5
	}
	if v.Parent().ConformsTo(core.TString) {
		_as6, _ := core.AsString(v)
		return _as6
	}
	return v.String()
}
