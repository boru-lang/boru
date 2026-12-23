package native

// Shared test seams (design/TEST-SEAMS.10.md). Every var here defaults
// to the real implementation and is unexported — a seam is not API.
// Production code never checks "is the seam set"; tests that swap one
// must restore it via t.Cleanup and must not run in t.Parallel with
// other tests reading the same seam. Single-consumer seams live next
// to their consumer; this file holds only the seams shared by several
// files of the package.

// newSubRegistry seams DefaultRegistry for the registry a module body runs
// on (moduleHost's NewRegistry, which the loader of the modules a file
// holds calls: praxis/go/loader). It is assigned in init, not by its
// declaration: Register gives every registry the loader, which calls it,
// so a declaration naming DefaultRegistry would make an initialisation
// cycle.
var newSubRegistry func(providers ...func(*Registry)) (*Registry, error)

func init() { newSubRegistry = DefaultRegistry }

// newEngRegistry seams core.NewRegistry for the kernel-init error arm of
// DefaultRegistryWithPolicy (setup.go) — core.NewRegistry fails only on
// an init-time builtin-table error, which is unreachable from here.
var newEngRegistry = NewRegistry
