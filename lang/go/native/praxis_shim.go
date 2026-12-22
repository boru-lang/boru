package native

import (
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// The capability keys and accessors that are praxis's (praxis/go): the
// file system with its policy wrapper and the stub an uninstalled one
// answers, the policy, the clock, the environment, the terminal probe, the
// HTTP transport, the debugger's hooks, the script's arguments, and the
// adapter that gives a gate's refusal its code. The words here and the
// hosts that build on this package reach them through these names; a word
// that moves to praxis names praxis's own.

// The keys of praxis's capability slots.
const (
	CapFileOps         = praxis.CapFileOps
	CapMemFileOps      = praxis.CapMemFileOps
	CapOverlayFileOps  = praxis.CapOverlayFileOps
	CapModelledFileOps = praxis.CapModelledFileOps
	CapPolicy          = praxis.CapPolicy
	CapClock           = praxis.CapClock
	CapDebugOps        = praxis.CapDebugOps
	CapScriptArgs      = praxis.CapScriptArgs
	CapHTTPOps         = praxis.CapHTTPOps
	CapEnv             = praxis.CapEnv
	CapStreamProbe     = praxis.CapStreamProbe
	CapSQLite          = praxis.CapSQLite
)

// EffectiveHTTPOps is praxis.EffectiveHTTPOps: the installed HTTP
// transport, or the default.
func EffectiveHTTPOps(r *Registry) capabilities.HTTPOps { return praxis.EffectiveHTTPOps(r) }

// SetHostHTTPOps is praxis.SetHostHTTPOps.
func SetHostHTTPOps(r *Registry, ops capabilities.HTTPOps) { praxis.SetHostHTTPOps(r, ops) }

// EffectiveDebugOps is praxis.EffectiveDebugOps: the debugger's stepping
// hooks, when a host installed them.
func EffectiveDebugOps(r *Registry) (capabilities.DebugOps, bool) {
	return praxis.EffectiveDebugOps(r)
}

// SetHostDebugOps is praxis.SetHostDebugOps.
func SetHostDebugOps(r *Registry, ops capabilities.DebugOps) { praxis.SetHostDebugOps(r, ops) }

// RemoveHostDebugOps is praxis.RemoveHostDebugOps.
func RemoveHostDebugOps(r *Registry) { praxis.RemoveHostDebugOps(r) }

// EffectiveClock is praxis.EffectiveClock: the installed clock, or the
// wall clock.
func EffectiveClock(r *Registry) capabilities.Clock { return praxis.EffectiveClock(r) }

// SetHostClock is praxis.SetHostClock.
func SetHostClock(r *Registry, clk capabilities.Clock) { praxis.SetHostClock(r, clk) }

// HostPolicy is praxis.HostPolicy: the installed policy, or nil for none.
func HostPolicy(r *Registry) policy.Policy { return praxis.HostPolicy(r) }

// SetHostPolicy is praxis.SetHostPolicy.
func SetHostPolicy(r *Registry, p policy.Policy) { praxis.SetHostPolicy(r, p) }

// HostFileOps is praxis.HostFileOps: the host's file system, or
// praxis.NotInstalledFileOps when the policy uninstalled it.
func HostFileOps(r *Registry) capabilities.FileOps { return praxis.HostFileOps(r) }

// SetHostFileOps is praxis.SetHostFileOps: under a policy, the file system
// is installed behind its checks, or not at all.
func SetHostFileOps(r *Registry, ops capabilities.FileOps) { praxis.SetHostFileOps(r, ops) }

// EffectiveFileOps is praxis.EffectiveFileOps: the file system a word acts
// on, after the program's `__sys.fs` switches and `boru check`'s model.
func EffectiveFileOps(r *Registry) capabilities.FileOps { return praxis.EffectiveFileOps(r) }

// FileAccessUnrestricted is praxis.FileAccessUnrestricted: whether r's
// file reads go to the disk with nothing between.
func FileAccessUnrestricted(r *Registry) bool { return praxis.FileAccessUnrestricted(r) }

// NewPermissionedFileOps is praxis.NewPermissionedFileOps: ops behind
// pol's checks.
func NewPermissionedFileOps(ops capabilities.FileOps, pol policy.Policy) capabilities.FileOps {
	return praxis.NewPermissionedFileOps(ops, pol)
}

// HostScriptArgs is praxis.HostScriptArgs.
func HostScriptArgs(r *Registry) []string { return praxis.HostScriptArgs(r) }

// SetHostScriptArgs is praxis.SetHostScriptArgs.
func SetHostScriptArgs(r *Registry, args []string) { praxis.SetHostScriptArgs(r, args) }

// HostEnvOps is praxis.HostEnvOps: the environment the host lets a run
// see, or nil for none.
func HostEnvOps(r *Registry) capabilities.EnvOps { return praxis.HostEnvOps(r) }

// SetHostEnvOps is praxis.SetHostEnvOps.
func SetHostEnvOps(r *Registry, ops capabilities.EnvOps) { praxis.SetHostEnvOps(r, ops) }

// HostStreamProbe is praxis.HostStreamProbe: the terminal probe, or nil
// for none.
func HostStreamProbe(r *Registry) capabilities.StreamProbe { return praxis.HostStreamProbe(r) }

// SetHostStreamProbe is praxis.SetHostStreamProbe.
func SetHostStreamProbe(r *Registry, probe capabilities.StreamProbe) {
	praxis.SetHostStreamProbe(r, probe)
}

// PolicyRefusal is praxis.PolicyRefusal: a gate's refusal with the code a
// program's handler dispatches on.
func PolicyRefusal(r *Registry, word string, err error) error {
	return praxis.PolicyRefusal(r, word, err)
}
