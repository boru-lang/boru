package native

import host "github.com/boru-lang/boru/host/go"

// Shared test seams (design/TEST-SEAMS.10.md). Every var here defaults
// to the real implementation and is unexported — a seam is not API.
// Production code never checks "is the seam set"; tests that swap one
// must restore it via t.Cleanup and must not run in t.Parallel with
// other tests reading the same seam. Single-consumer seams live next
// to their consumer; this file holds only the seams shared by several
// files of the package.

// newSubRegistry seams subRegistry, which builds the registry a module body
// runs on (moduleHost's NewRegistry, which the loader of the modules a file
// holds calls: praxis/go/loader). It is assigned in init, not by its
// declaration: Register gives every registry the loader, which calls it,
// so a declaration naming subRegistry, which builds a default registry,
// would make an initialisation cycle.
var newSubRegistry func(r *Registry) (*Registry, error)

func init() { newSubRegistry = subRegistry }

// newEngine seams host.New for the error arm of DefaultRegistryWithPolicy
// (setup.go): an engine fails to build only when a set fails, and none of
// the language's does once the process has started.
var newEngine = host.New
