package native

import (
	"fmt"
	"os"

	host "github.com/boru-lang/boru/host/go"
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
//
// The registry is an engine's (host/go): the language's sets (Sets) and
// the providers after them, with the language's grant under p (Grant), on
// the process's streams. The kernel leaves a registry quiet
// (core.NewRegistry): output discarded, no input, and its warnings
// dropped. The language is the process's own: it reads and writes the
// process's streams, and prints the kernel's warnings on its error stream,
// as it always has (design/CLI-BASE-LAYER.0.md §3.7). A host that wants it
// quiet builds its own engine from the same pieces, with streams of its
// own.
//
// A provider is a set of words as the language's own are, so the registry
// a module body runs on has its words too.
func DefaultRegistryWithPolicy(p policy.Policy, providers ...func(*Registry)) (*Registry, error) {
	// The language's sets surface an init-time external-type registration
	// error (content.Install), so the engine is not built.
	sets := Sets()
	for _, provide := range providers {
		sets = append(sets, func(r *Registry) error {
			provide(r)
			return nil
		})
	}
	e, err := newEngine(host.Options{
		Install: sets,
		Grant:   []host.Set{Grant(p)},
		In:      os.Stdin,
		Out:     os.Stdout,
		Err:     os.Stderr,
		Warn:    WriteWarning,
	})
	if err != nil {
		return nil, err
	}
	return e.Registry(), nil
}

// Grant returns the set that gives a registry what a program of the
// language's has by default, under p (nil for no policy): the operating
// system's files, the format registry, the one reader over the input and
// the table store. An engine takes it in Options.Grant, so the program's
// registry and the static check's have it and a module body has what its
// importer hands down (praxis/go/loader). The environment, the script's
// arguments and the terminal probe are not in it: a host that means a
// program to have one grants it itself (praxis.SetHostEnvOps and the
// rest), after this.
func Grant(p policy.Policy) host.Set {
	return func(r *Registry) error {
		// The policy goes first, so the SetHostX hooks below can consult
		// it: they skip a capability the policy uninstalls, and wrap the
		// rest behind its checks.
		if p != nil {
			SetHostPolicy(r, p)
		}

		// Default file operations: OS-backed.
		SetHostFileOps(r, capabilities.NewDefault())

		// Default format registry. Its jsonic format holds no resolver: a
		// read gives it one over the reading registry's effective file
		// access, for that read (readingFormat), so an @"path" include is
		// read as the document that names it was.
		SetHostFormats(r, DefaultFormats())
		SetHostExtensions(r, DefaultExtensions())

		// The shared stdin reader is installed EAGERLY, and both reasons
		// matter.
		//
		// It cannot be created lazily on first IO.read-line: ForkConcurrent
		// shares the capability store across goroutines, so two forks
		// reading at once could each create a holder — two buffers over one
		// input, each taking bytes meant for the other's reads.
		//
		// And it must exist before any `import`: the loader of file modules
		// (praxis/go/loader) copies the ModuleInheritedCaps slots into a
		// body's registry at IMPORT time (module_host.go), so a holder
		// created later is not inherited, and a module body that read stdin
		// first would open a SECOND buffer over the importer's reader and
		// eat its bytes. Existing at construction makes the snapshot copy
		// the pointer.
		installStdinLines(r)

		// The table store (praxis/sqlite/go). It opens its database on
		// first use, so a registry whose programs store no table and run no
		// query opens none and starts no goroutine.
		sqlite.Install(r)
		return nil
	}
}

// WriteWarning is the language's warning hook (core's Registry.Warn, an
// engine's Options.Warn): a
// kernel warning is a line on the error stream of the registry that warned,
// "boru: warning: <msg>". The registry is the warning one, not the one the
// hook was set on, because a fork may write to a stream of its own (a
// process's, made safe for its goroutine).
func WriteWarning(r *Registry, msg string) {
	if r.ErrOutput != nil {
		fmt.Fprintf(r.ErrOutput, "boru: warning: %s\n", msg)
	}
}
