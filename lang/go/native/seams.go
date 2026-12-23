package native

import (
	udk "github.com/voxgig/udk/go"
)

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

// sdkClient is the narrow surface the API-word handlers (create / load /
// list / update / remove / prepare / direct) consume from the host SDK
// (seam shape 3, design/TEST-SEAMS.10.md). The SDKs getSDK (sdk_helper.go)
// makes are *boundSDK (sdk_bound.go); *udk.UniversalSDK satisfies it
// structurally, for an SDK a host plants with Boru.SetSDK; tests plant a
// fake into r.SDKCache, which getSDK consults before making one.
type sdkClient interface {
	Entity(name string, entopts map[string]any) udk.UniversalEntity
	Prepare(fetchargs map[string]any) (map[string]any, error)
	Direct(fetchargs map[string]any) (map[string]any, error)
}
