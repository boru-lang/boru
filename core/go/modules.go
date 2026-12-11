package core

import (
	"fmt"
	"sync"
)

// ModuleRegistry tracks module-loading state for a Registry. It owns:
//   - the load set for native modules (so `import boru:foo` is idempotent),
//   - the module-ID sequence (so each loaded module gets a unique
//     internal name),
//   - the host's module-init callback (run when a sub-registry is
//     created for a fresh module),
//   - the native-module resolver (the bridge from `boru:<name>` to a
//     ModuleDesc),
//   - the host's constructor of the registry a module body runs on, and its
//     loader of the modules a file holds,
//   - the compile hooks a module's import gives its mini-language kinds
//     (Registry.SetMiniCompileHook, mini.go).
//
// Extracted from Registry so module-loading state lives in one place
// instead of as four loose fields. The public method surface stays
// minimal: most interaction is via the resolver/init-func callbacks
// the host installs.
type ModuleRegistry struct {
	// loaded maps a native-module name to the ModuleDesc it resolved to.
	// Presence means "already resolved" (so the resolver runs at most once
	// per registry); the cached desc lets a re-import re-bind the module's
	// namespace defs without re-resolving — needed because a fn-body /
	// property-body import installs the namespace via InstallDef, which
	// CallBoru's def-cleanup then strips, leaving the module marked loaded
	// but its `pkg` name unbound. See resolveNativeMod (§11b.1).
	Loaded map[string]ModuleDesc
	seq    int

	// InitFunc is called when a fresh sub-Registry is minted for a
	// module so the host can register extension words on it. Mirrors
	// the OnRegisterHook contract but fires once per sub-registry.
	InitFunc func(*Registry)

	// Resolver resolves `boru:<name>` native module imports to a
	// ModuleDesc. The kernel doesn't know how the host finds modules;
	// it just calls this and uses the result.
	Resolver func(name string, r *Registry) (ModuleDesc, error)

	// NewBody makes the registry a module body runs on — `module […]`,
	// `import module […]` and a file's module: a registry of its own, with
	// the words a program has, which the host builds as it builds the
	// program's, and with what of the importer's a body may reach outside
	// the run — the importer's streams and observe hooks
	// (Registry.InheritObserveHooks), say — which only the host gives.
	// When the importer models its effects (Check.IsActive or
	// Check.ModelsEffects), a host that gives a body the importer's output
	// gives it io.Discard instead. The module words give it the importer's
	// type counter, parser, base directory and module configuration before
	// the body runs. Without NewBody, a module body is refused.
	NewBody func(parent *Registry) (*Registry, error)

	// Loader is how `import` reaches a module that a reference other than
	// `boru:<name>` names: a file, a data file, or a bare name the host
	// resolves to a file. Finding and reading a file is an effect, so it is
	// the host's; without a loader, such an import is refused.
	Loader ModuleLoader

	// miniHooks are the mini-language kinds' compile hooks, by kind, under
	// miniMu: a fork shares this ModuleRegistry, so a hook an import sets
	// on one goroutine may be read on another.
	miniMu    sync.Mutex
	miniHooks map[string]MiniCompileHook
}

// NewModuleRegistry returns an empty module registry.
func NewModuleRegistry() *ModuleRegistry {
	return &ModuleRegistry{Loaded: make(map[string]ModuleDesc)}
}

// ModuleLoader is the host's half of `import "<reference>"` for a
// reference that does not name a native module (`boru:<name>`). The module
// words decide what the import does; the loader answers what a reference
// names, and reads it.
type ModuleLoader interface {
	// IsPath reports whether ref is written as a path ("./lib.boru",
	// "/abs/lib.boru"), which import loads as it is, rather than as a bare
	// module name ("lib"), which Resolve finds.
	IsPath(ref string) bool
	// IsData reports whether the file ref names holds data (JSON, CSV, …),
	// which import reads as a value, rather than a module, which it runs.
	IsData(r *Registry, ref string) bool
	// Resolve answers the path of the file the bare module name names.
	Resolve(r *Registry, name string) (string, error)
	// Load runs the module in the file at path, on a registry of its own,
	// and answers its exports.
	Load(r *Registry, path string) (ModuleDesc, error)
	// Read answers the values the data file at path holds.
	Read(r *Registry, path string) ([]Value, error)
}

// InheritConfig copies the module CONFIG — the host-installed callbacks
// (InitFunc, Resolver, NewBody and Loader) — from parent into m as a single
// unit, leaving m's own per-registry runtime state (the loaded set and the
// ID sequence) untouched. Module-body spin-up sites MUST call this instead
// of copying the callback fields one at a time: the field-by-field copying
// is exactly how the Resolver came to be silently dropped, which broke
// `import "boru:math-util"` from file-imported modules (native-module
// imports only worked from the top-level script). A new config field added
// here is then inherited at every spin-up site by default.
func (m *ModuleRegistry) InheritConfig(parent *ModuleRegistry) {
	if m == nil || parent == nil {
		return
	}
	m.InitFunc = parent.InitFunc
	m.Resolver = parent.Resolver
	m.NewBody = parent.NewBody
	m.Loader = parent.Loader
}

// IsLoaded reports whether the named native module has already been
// loaded (so a second import re-binds from the cached desc rather than
// re-resolving).
func (m *ModuleRegistry) IsLoaded(name string) bool {
	if m == nil || m.Loaded == nil {
		return false
	}
	_, ok := m.Loaded[name]
	return ok
}

// LoadedDesc returns the cached ModuleDesc for an already-loaded native
// module. The bool is false when the module has not been loaded.
func (m *ModuleRegistry) LoadedDesc(name string) (ModuleDesc, bool) {
	if m == nil || m.Loaded == nil {
		return ModuleDesc{}, false
	}
	d, ok := m.Loaded[name]
	return d, ok
}

// MarkLoaded records that the named native module has been loaded,
// caching its ModuleDesc so a later re-import can re-bind the namespace
// without re-resolving.
func (m *ModuleRegistry) MarkLoaded(name string, desc ModuleDesc) {
	if m == nil {
		return
	}
	if m.Loaded == nil {
		m.Loaded = make(map[string]ModuleDesc)
	}
	m.Loaded[name] = desc
}

// NextID generates a fresh unique module identifier of the form
// "mod_<n>". Each call increments the counter.
func (m *ModuleRegistry) NextID() string {
	if m == nil {
		return "mod_0"
	}
	m.seq++
	return fmt.Sprintf("mod_%d", m.seq)
}
