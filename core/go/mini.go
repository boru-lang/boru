package core

// What the mini macro keeps on a registry: the compile hooks a
// mini-language kind's module gives it, and the count that names each
// partial function an expansion builds. The kernel holds both, so that the
// macro words reach neither the host's capability store nor state the
// process shares (design/MINILANG.5.md §13).

// MiniCompileHook is a mini-language kind's expansion-time compiler: given
// the source and the (possibly deferred) options value, it returns the
// tokens `mini` splices at the call site in place of the kind's standard
// call, or nil to keep that call. The standard call stays the semantic
// reference — the checker's target, and the fallback whenever the source
// is not concrete — so a hook may only make the call cheaper.
type MiniCompileHook func(src string, opts Value, r *Registry) ([]Value, error)

// SetMiniCompileHook gives the mini-language kind its compile hook on r. The
// module that provides the kind sets it on the registry that imports the
// module, and `mini` runs it when it expands a call of the kind there or on
// a fork, which shares the registry's module state. A later hook for the
// same kind replaces the earlier one.
func (r *Registry) SetMiniCompileHook(kind string, hook MiniCompileHook) {
	if r.Modules == nil {
		r.Modules = NewModuleRegistry()
	}
	m := r.Modules
	m.miniMu.Lock()
	defer m.miniMu.Unlock()
	if m.miniHooks == nil {
		m.miniHooks = map[string]MiniCompileHook{}
	}
	m.miniHooks[kind] = hook
}

// MiniCompileHookFor returns the compile hook set for the mini-language
// kind on r, if one is.
func (r *Registry) MiniCompileHookFor(kind string) (MiniCompileHook, bool) {
	m := r.Modules
	if m == nil {
		return nil, false
	}
	m.miniMu.Lock()
	defer m.miniMu.Unlock()
	hook, ok := m.miniHooks[kind]
	return hook, ok
}

// NextMiniPartial counts one more partial function a mini expansion built
// on r and returns the count (1, 2, …), which names the function
// (`mini-re#1`) apart from every other the registry built: the check pass
// keys its per-function tables on a function's name. The count is the
// registry's, as gensym's is, so what a program's partials are called does
// not depend on what else ran in the process, and engines on several
// goroutines share no counter. A fork continues from its parent's count.
func (r *Registry) NextMiniPartial() uint64 {
	r.miniPartialN++
	return r.miniPartialN
}
