package native

import (
	host "github.com/boru-lang/boru/host/go"
	"github.com/boru-lang/boru/praxis/go/loader"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
)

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
// (praxis/go/loader) takes from the language for r, the registry the
// loader is installed on: a module body runs on a registry of its own
// built as r was (newSubRegistry), and inherits the slots
// ModuleInheritedCaps lists, read for each body.
func moduleHost(r *Registry) loader.Host {
	return loader.Host{
		NewRegistry: func() (*Registry, error) { return newSubRegistry(r) },
		Inherited:   func() []string { return ModuleInheritedCaps },
	}
}

// ModuleBody builds the registry a module of the language's runs code of
// parent's program on, where the code does not run on parent itself: the
// registry a file module's body runs on, given to parent as the loader
// gives one (praxis/go/loader's Host.Body) — holding parent's policy, its
// file access, its formats, its clock and HTTP transport, a table store
// where parent has one, and the slots a module body inherits
// (ModuleInheritedCaps): what the program reaches, and no more.
func ModuleBody(parent *Registry) (*Registry, error) {
	return moduleHost(parent).Body(parent)
}

// subRegistry builds the registry a module body of r's program runs on,
// before the loader gives it its importer's capabilities.
//
// Where an engine built r (host/go) the engine builds the body's: the sets
// the engine was given and the words its host declared, under its limits,
// with no grant. So a host that builds the language on an engine has its
// own words in a module body, and the body is bounded as the program is.
// The table store is the one capability a body has of its own — a table a
// body reads is stored under its file's name, and two modules' tables do
// not answer to one name — so it is installed here; the loader removes it
// where the importer has none.
//
// A registry no engine built — the language installed by Register on a
// registry its caller made — has a default registry for a body's.
func subRegistry(r *Registry) (*Registry, error) {
	if !host.Built(r) {
		return DefaultRegistry()
	}
	body, err := host.BodyBuilder(r)()
	if err != nil {
		return nil, err
	}
	sqlite.Install(body)
	return body, nil
}
