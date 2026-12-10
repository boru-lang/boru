package native

import core "github.com/boru-lang/boru/core/go"

// Module namespaces — what `import` binds: a PLAIN MAP of a module's raw
// exports carrying the kernel's module-namespace FACET (core.ModuleNSInfo
// — NUR038: provenance is a facet on a plain value, never a wrapper type
// that masks the value). What get, dot, getr, dotr and has read over a
// namespace — its exports and the synthetic `$name` and `$module` — and
// over the Ideal/Module descriptor `$module` names is pure's
// (pure/go/module_fields.go); this file builds a namespace and finds one
// bound in scope.
//
// (The former Ideal/ModuleExport wrapper type — FixedID 5001 — is
// RETIRED: the FixedID is never recycled. See the fixedid stability
// test's retired table.)

// The Ideal/Module type identity, constructor, Behavior, and descriptor
// unwrappers are kernel-declared (core/go/moduletype.go — ADR-012 stage 2);
// asModuleDesc keeps this package's historical spelling of the unwrapper.
var asModuleDesc = core.AsModuleDesc

// NewModuleNamespace builds the value `import` binds for one export: a
// PLAIN Map over the export fields, carrying the module-namespace facet
// (export name + owning Module descriptor). The map payload is the
// module's own export *OrderedMap — shared, not copied — so runtime
// export growth (the DSL `register` family) is visible through the
// binding, and the kernel's growth ledger (module_export_growth.go) keys
// per-map state on the same pointer.
func NewModuleNamespace(name string, fields *OrderedMap, module Value) Value {
	if fields == nil {
		fields = NewOrderedMap()
	}
	return core.WithModuleNS(NewMap(fields), name, module)
}

// moduleNamespaceBound reports whether name is bound to a module
// namespace (a facet-carrying Map) in the current scope.
func moduleNamespaceBound(r *Registry, name string) bool {
	top, ok := r.Defs.Top(name)
	return ok && moduleNSFields(top) != nil
}

// moduleNamespaceExport returns the target export from the module
// namespace bound as name. ok=false when the name is unbound, not a
// namespace, or lacks the export.
func moduleNamespaceExport(r *Registry, name, target string) (Value, bool) {
	top, ok := r.Defs.Top(name)
	if !ok {
		return Value{}, false
	}
	fields := moduleNSFields(top)
	if fields == nil {
		return Value{}, false
	}
	return fields.Get(target)
}
