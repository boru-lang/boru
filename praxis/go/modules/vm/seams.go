package vm

import "github.com/boru-lang/boru/praxis/go/policy"

// policyLoad seams policy.Load for the run words' profile-load error arms
// (Vm.run, Vm.run-sandbox and Vm.run-compute). The built-in "sandbox" and
// "compute" profiles always compile from their embedded source, so only a
// seam can observe the failure's propagation. It defaults to the real
// loader and is swapped only by tests, with a t.Cleanup restore, never in
// parallel (design/TEST-SEAMS.10.md).
var policyLoad = policy.Load
