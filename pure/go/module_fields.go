package pure

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// What get, dot, getr, dotr and has read over a module namespace — the
// value `import` binds — and over the Ideal/Module descriptor its $module
// names.
//
// When boru code runs `import "boru:math-util"`, the bound name `MathUtil`
// is a PLAIN MAP of the raw exports (one per `export "Name" {…}`
// declaration) carrying the kernel's module-namespace FACET
// (core.ModuleNSInfo — NUR038: provenance is a facet on a plain value,
// never a wrapper type that masks the value). Exported values are exactly
// what the module exported, while the facet answers the synthetic names
// `$name` and `$module`:
//
//	MathUtil.sqrt          → the exported sqrt function (raw, callable)
//	MathUtil.$name         → 'MathUtil'               (the export name)
//	MathUtil.$module       → the Module instance      (Ideal/Module)
//	MathUtil.$module.name  → 'boru:math-util'         (the module reference)
//
// A Module instance (Ideal/Module) is the descriptor shared by all of a
// module's namespaces via $module. Its fields are name, kind, file,
// folder, and exports (the list of export names). The type, its
// constructor and the descriptor's unwrappers are the kernel's
// (core/go/moduletype.go); what binds a namespace is lang's.

// moduleExportFieldModule and …Name are the synthetic keys a module
// namespace answers in addition to its exported fields.
const (
	moduleExportFieldModule = "$module"
	moduleExportFieldName   = "$name"
)

// ModuleNSFields returns the export-fields map behind a bound module
// namespace (a concrete Map carrying the module-namespace facet), or nil
// for anything else.
func ModuleNSFields(v core.Value) *core.OrderedMap {
	if core.ModuleNSOf(v) == nil || !core.IsConcrete(&v) {
		return nil
	}
	if mp, ok := v.Data().(core.MapPayload); ok {
		return mp.M
	}
	return nil
}

// ModuleExportGet resolves a key against a module namespace: the synthetic
// $module / $name from the facet, otherwise an exported field from the
// map. ok=false when v carries no facet or the key is neither synthetic
// nor an export.
func ModuleExportGet(v core.Value, key string) (core.Value, bool) {
	ns := core.ModuleNSOf(v)
	if ns == nil {
		return core.Value{}, false
	}
	switch key {
	case moduleExportFieldName:
		return core.NewString(ns.Name), true
	case moduleExportFieldModule:
		return ns.Module, true
	}
	fields := ModuleNSFields(v)
	if fields == nil {
		return core.Value{}, false
	}
	return fields.Get(key)
}

// moduleNamespaceBound reports whether name is bound to a module
// namespace (a facet-carrying Map) in the current scope: how mini, parse
// and emit find the kinds MiniLang, ParseLang and EmitLang export.
func moduleNamespaceBound(r *core.Registry, name string) bool {
	top, ok := r.Defs.Top(name)
	return ok && ModuleNSFields(top) != nil
}

// moduleNamespaceExport returns the target export from the module
// namespace bound as name. ok=false when the name is unbound, not a
// namespace, or lacks the export.
func moduleNamespaceExport(r *core.Registry, name, target string) (core.Value, bool) {
	top, ok := r.Defs.Top(name)
	if !ok {
		return core.Value{}, false
	}
	fields := ModuleNSFields(top)
	if fields == nil {
		return core.Value{}, false
	}
	return fields.Get(target)
}

// moduleGet resolves a key against a Module descriptor's normal fields.
func moduleGet(v core.Value, key string) (core.Value, bool) {
	desc, ok := core.AsModuleDesc(v)
	if !ok {
		return core.Value{}, false
	}
	switch key {
	case "name":
		return core.NewString(desc.Ref), true
	case "kind":
		return core.NewString(core.ModuleKind(desc)), true
	case "file":
		return core.NewString(desc.File), true
	case "folder":
		return core.NewString(desc.Folder), true
	case "exports":
		names := core.ModuleExportNames(desc)
		elems := make([]core.Value, len(names))
		for i, e := range names {
			elems[i] = core.NewString(e)
		}
		return core.NewList(elems), true
	}
	return core.Value{}, false
}

// moduleInstGetReturns is the check-mode return computer for a Module
// descriptor read (get/getr/dot/dotr on `X.$module`): the field set is
// CLOSED (moduleGet) — name/kind/file/folder are always Strings, exports
// is always a List of export-name Strings. An unknown or non-concrete key
// stays dynamic(Any) (get reads none, getr raises — the runtime's job).
func moduleInstGetReturns(args []core.Value, _ *core.Registry) []core.Value {
	dyn := []core.Value{core.NewDynamicCarrier(core.TAny)}
	if len(args) != 2 || !core.IsConcrete(&args[0]) {
		return dyn
	}
	switch core.GetKey(args[0]) {
	case "name", "kind", "file", "folder":
		return []core.Value{core.NewCarrier(core.TString)}
	case "exports":
		return []core.Value{core.NewCarrier(core.TList)}
	}
	return dyn
}

// ---- module-namespace hooks for the shared map accessor family ----
//
// A namespace dispatches the ORDINARY map get/getr/has/dot sigs (it IS a
// Map); these helpers add the facet-only behaviours the retired
// Ideal/ModuleExport sigs used to own: the $name/$module synthetics, the
// module-flavored strict-miss error, and the check-mode raw-export
// resolution.

// moduleNSGetSynthetic answers the $name/$module synthetics for a facet
// map. ok=false for a non-namespace receiver or a plain key (which then
// takes the normal map read).
func moduleNSGetSynthetic(container core.Value, key string) (core.Value, bool) {
	if core.ModuleNSOf(container) == nil {
		return core.Value{}, false
	}
	switch key {
	case moduleExportFieldName, moduleExportFieldModule:
		return ModuleExportGet(container, key)
	}
	return core.Value{}, false
}

// moduleNSGetrMiss builds the strict-read miss error for a module
// namespace — "export … not found in module", with the did-you-mean
// suggestion over the export keys — replacing the generic map wording so
// a typo'd export points at the module contract, not at a mutable map.
func moduleNSGetrMiss(r *core.Registry, container core.Value, k string, keyPos core.SrcPos) error {
	var keys []string
	if fields := ModuleNSFields(container); fields != nil {
		keys = fields.Keys()
	}
	return notFoundKeyError(r, fmt.Sprintf("getr: export %q not found in module", k), k, keyPos, keys)
}

// moduleNSGetReturns is the check-mode read over a module namespace for
// `get`/`dot`. Without it `Pkg.fn` would take the plain-map narrowing —
// which deliberately degrades a Function field to dynamic(Any) and reads
// a missing key as None. A namespace needs the opposite on both counts:
// the raw export value rides out (a function export keeps its FnDefInfo,
// so it stays dispatchable — toCarrier preserves it), and a MISSING key
// stays a strict Any because a module's keyspace can GROW at run time
// (the DSL `register` family; the growth ledger governs which absences
// may fold — module_export_growth.go). ok=false for a non-namespace
// receiver.
func moduleNSGetReturns(args []core.Value) ([]core.Value, bool) {
	if len(args) != 2 || core.ModuleNSOf(args[1]) == nil || !core.IsConcrete(&args[1]) {
		return nil, false
	}
	if core.IsConcrete(&args[0]) {
		if val, ok := ModuleExportGet(args[1], core.GetKey(args[0])); ok {
			return []core.Value{val}, true
		}
	}
	// A missing / unresolved export stays a strict Any: emitting
	// dynamic(Any) here would *admit* downstream typed uses and so mask
	// a likely typo worse than the strict fallback (which fails loudly
	// at the next typed slot). Dynamic escape hatches are for genuinely
	// unknown VALUES, not unresolved names.
	return []core.Value{core.NewCarrier(core.TAny)}, true
}

// moduleNSGetrReturns is the getr-specific check-mode read over a module
// namespace. It mirrors moduleNSGetReturns for a resolvable export, but
// for a MISSING concrete key it records a TERMINAL not_found trap
// (top-level only): getr raises not_found at runtime for a missing
// export, so the compiled program raises the byte-identical error here
// via OpTrap instead of declining downstream on the unmaterialisable Any
// residual. RecordTrap truncates the program to the trap, dropping the
// residual. A nested occurrence declines the trap (off the top frame)
// and keeps the lenient Any fallback. ok=false for a non-namespace
// receiver.
func moduleNSGetrReturns(args []core.Value, r *core.Registry) ([]core.Value, bool) {
	if len(args) != 2 || core.ModuleNSOf(args[1]) == nil || !core.IsConcrete(&args[1]) {
		return nil, false
	}
	if core.IsConcrete(&args[0]) {
		k := core.GetKey(args[0])
		if val, ok := ModuleExportGet(args[1], k); ok {
			return []core.Value{val}, true
		}
		// A module's export map is sealed at import (boru-level; runtime
		// growers are ledger-modelled), so a concrete-key miss is ALSO a
		// check diagnostic (the strict-read contract, same text).
		if r.Check.IsActive() {
			core.CheckAddUniqueDiagnostic(r, "not_found",
				fmt.Sprintf("getr: export %q not found in module", k), "getr", args[0].Pos())
		}
	}
	return []core.Value{core.NewCarrier(core.TAny)}, true
}

// ---- get / getr handlers for the Module descriptor ----

func getModuleInstHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if !core.IsConcrete(&args[1]) {
		return nil, r.BoruError("get_error", "get: cannot access property on type literal", "get")
	}
	if val, ok := moduleGet(args[1], core.GetKey(args[0])); ok {
		return []core.Value{val}, nil
	}
	return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
}

func getrModuleInstHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if !core.IsConcrete(&args[1]) {
		return nil, r.BoruError("getr_error", "getr: cannot access property on type literal", "getr")
	}
	k := core.GetKey(args[0])
	if val, ok := moduleGet(args[1], k); ok {
		return []core.Value{val}, nil
	}
	return nil, r.BoruError("not_found", fmt.Sprintf("getr: field %q not found in Module", k), "getr")
}
