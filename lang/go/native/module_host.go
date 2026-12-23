package native

import "github.com/boru-lang/boru/praxis/go/loader"

// ModuleInheritedCaps lists host-capability slots that module
// sub-registries inherit by POINTER from their importing parent. A
// host seam (RegisterHostX) appends its key via init() so file/inline
// module bodies resolve the same host backends as the top level; the
// snapshot is taken at import time, so such seams must be registered
// BEFORE the importing program runs (embedders register at startup).
//
// The four slots below are seeded here rather than appended by a module
// builder, precisely because of that ordering rule: a program whose first
// `import "boru:io"` happens inside a module body would otherwise snapshot
// the list before the io module had added them — the body would then read
// an empty environment, an empty argument vector, a stream that is never a
// terminal, and its own second buffer over stdin, while the importing
// program read the truth.
//
//   - CapStdinLines — the ONE buffered reader over r.Input; a second one
//     would consume the importer's bytes.
//   - CapEnv, CapScriptArgs — a module body is part of the same program
//     and sees the same world (boru:cli renders help wrapped to COLUMNS).
//   - CapStreamProbe — likewise for "is this stream a terminal", which is
//     half of the colour decision.
//
// Each inherited value is the POLICY-WRAPPED view its SetHostX installer
// put there, so inheritance never widens what a profile allows.
var ModuleInheritedCaps = []string{CapStdinLines, CapEnv, CapScriptArgs, CapStreamProbe}

// moduleHost is what the loader of the modules a file holds
// (praxis/go/loader) takes from the language: a module body runs on a
// default registry of its own (newSubRegistry), and inherits the slots
// ModuleInheritedCaps lists, read for each body.
func moduleHost() loader.Host {
	return loader.Host{
		NewRegistry: func() (*Registry, error) { return newSubRegistry() },
		Inherited:   func() []string { return ModuleInheritedCaps },
	}
}
