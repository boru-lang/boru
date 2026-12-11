package native

import core "github.com/boru-lang/boru/core/go"

// Module namespaces — what `import` binds: a PLAIN MAP of a module's raw
// exports carrying the kernel's module-namespace FACET (core.ModuleNSInfo
// — NUR038: provenance is a facet on a plain value, never a wrapper type
// that masks the value). What get, dot, getr, dotr and has read over a
// namespace — its exports and the synthetic `$name` and `$module` — and
// over the Ideal/Module descriptor `$module` names is pure's
// (pure/go/module_fields.go), as is how the macro words find one bound in
// scope; this file builds a namespace.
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
