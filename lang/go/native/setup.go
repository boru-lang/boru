package native

import (
	"fmt"
	"os"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
)

// DefaultRegistry returns a registry populated with every built-in
// boru word, plus any additional provider functions passed in. Each
// provider is a function that registers extra words.
//
// Post engine→native consolidation (May 2026) there is a single
// built-in provider — native.Register — and it is invoked
// unconditionally; callers no longer have to pass it explicitly. The
// variadic surface is preserved for host extensions.
//
// This is the entry point that wires the host-side capabilities
// (FileOps, format registry, table store) onto the bare
// core.Registry returned by core.NewRegistry. borueng itself knows
// nothing about these — it just stores them in opaque capability slots
// for the host's word handlers to retrieve.
//
// To apply a permissions policy, use DefaultRegistryWithPolicy: the
// policy must be installed before host capabilities so SetHostX
// hooks can consult it for install:false decisions and (post-Phase 3)
// auto-wrapping.
func DefaultRegistry(providers ...func(*Registry)) (*Registry, error) {
	return DefaultRegistryWithPolicy(nil, providers...)
}

// DefaultRegistryWithPolicy is like DefaultRegistry but installs a
// permissions policy before host capabilities. Pass nil for p to
// mean "no policy" (allow-everything, the historical default).
func DefaultRegistryWithPolicy(p policy.Policy, providers ...func(*Registry)) (*Registry, error) {
	// Surface any init-time external-type registration error (recorded at
	// package import instead of panicking — see typeinit.go / ADR-005).
	if err := TypeInitError(); err != nil {
		return nil, err
	}
	r, err := newEngRegistry()
	if err != nil {
		return nil, err
	}
	// The kernel leaves a registry quiet (core.NewRegistry): output
	// discarded, no input, and its warnings dropped. The language is the
	// process's own: it reads and writes the process's streams, and prints
	// the kernel's warnings on its error stream, as it always has
	// (design/CLI-BASE-LAYER.0.md §3.7). A host that wants it quiet passes
	// streams of its own.
	r.Output, r.ErrOutput, r.Input = os.Stdout, os.Stderr, os.Stdin
	r.Warn = writeWarning

	// Install the policy first so subsequent SetHostX hooks can
	// consult it (e.g. skip-install when install:false, wrap with
	// the permissioned variant once Phase 3 lands).
	if p != nil {
		SetHostPolicy(r, p)
	}

	// Default file operations: OS-backed.
	ops := capabilities.NewDefault()
	SetHostFileOps(r, ops)

	// Default format registry. Its jsonic format holds no resolver: a read
	// gives it one over the reading registry's effective file access, for
	// that read (readingFormat), so an @"path" include is read as the
	// document that names it was.
	SetHostFormats(r, DefaultFormats())
	SetHostExtensions(r, DefaultExtensions())

	// The shared stdin reader is installed EAGERLY, and both reasons matter.
	//
	// It cannot be created lazily on first IO.read-line: ForkConcurrent shares
	// the capability store across goroutines, so two forks reading at once
	// could each create a holder — two buffers over one input, each taking
	// bytes meant for the other's reads.
	//
	// And it must exist before any `import`: the loader of file modules
	// (praxis/go/loader) copies the ModuleInheritedCaps slots into a body's
	// registry at IMPORT time (module_host.go), so a holder created later is
	// not inherited, and a module body that read stdin first would open a
	// SECOND buffer over the importer's reader and eat its bytes. Existing at
	// construction makes the snapshot copy the pointer.
	installStdinLines(r)

	// The table store (praxis/sqlite/go). It opens its database on first
	// use, so a registry whose programs store no table and run no query
	// opens none and starts no goroutine.
	sqlite.Install(r)

	// Register engine-bundled words and any caller-supplied providers, then
	// mark the registry ready, which runs the finishing steps over all of
	// them (core's Install): the scalar defaults and def's keyword forms.
	Register(r)
	for _, p := range providers {
		p(r)
	}
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// writeWarning is the language's warning hook (core's Registry.Warn): a
// kernel warning is a line on the error stream of the registry that warned,
// "boru: warning: <msg>". The registry is the warning one, not the one the
// hook was set on, because a fork may write to a stream of its own (a
// process's, made safe for its goroutine).
func writeWarning(r *Registry, msg string) {
	if r.ErrOutput != nil {
		fmt.Fprintf(r.ErrOutput, "boru: warning: %s\n", msg)
	}
}
