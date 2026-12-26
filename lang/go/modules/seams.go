package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
)

// Test seams (design/TEST-SEAMS.10.md). Each var defaults to the real
// implementation and is swapped only by tests (with a t.Cleanup restore)
// to drive the registry-construction error arms of the Build*Module
// constructors and of the registries lang lends boru:vm's sandboxes
// (vmSandbox) — arms that are otherwise unreachable because the default
// registry construction cannot fail once the process has started.
var (
	// newModuleBody seams native.ModuleBody for the module constructors'
	// init-error arms: the registry a module's code runs on (moduleBody).
	newModuleBody = native.ModuleBody
	// newDefaultRegistryWithPolicy seams native.DefaultRegistryWithPolicy
	// for the init-error arm of a boru:vm sandbox's registry (vmSandbox).
	newDefaultRegistryWithPolicy = native.DefaultRegistryWithPolicy
	// transplantExtension seams native.TransplantExtension for the
	// Install*Exports transplant-failure arms — the extensions the time /
	// matrix builders export always transplant cleanly onto a fresh
	// default registry, so only a seam can observe the propagation.
	transplantExtension = native.TransplantExtension
)
