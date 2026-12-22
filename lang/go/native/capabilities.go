package native

import core "github.com/boru-lang/boru/core/go"

// The capability slots a family still here owns. The keys and accessors of
// the rest — the file system, the policy, the clock, the environment, the
// terminal probe, the HTTP transport, the debugger's hooks and the script's
// arguments — are praxis's (praxis/go/capabilities.go), re-exported in
// praxis_shim.go. A slot whose value or accessors belong to a family that
// has not moved keeps its key here, beside them, and goes to praxis with
// that family: the formats and their extensions with file I/O, SQLite with
// praxis/sqlite, the log sinks with boru:log, the TLS identities and
// transports with the network, and the buffered standard input with
// boru:io.
const (
	CapFormats        = "engine.formats"        // map[string]Format read/write registry
	CapExtensions     = "engine.extensions"     // map[string]string file-ext→format-name
	CapSQLite         = "engine.sqlite"         // *SQLiteStore
	CapLogSinks       = "engine.logsinks"       // *LogSinkRegistry (boru:log fan-out sinks)
	CapClientIdents   = "engine.clientidents"   // map[string]capabilities.ClientIdentity (mTLS)
	CapHTTPTransports = "engine.httptransports" // map[TLSProfile]http.RoundTripper (per-registry cache)
	CapStdinLines     = "engine.stdinlines"     // *stdinLines (the ONE buffered reader over r.Input)
)

// HostLogSinks returns the LogSinkRegistry installed on r, or nil if
// none has been created yet. Most callers want LogSinkRegistryFor,
// which lazily creates and installs a default registry (console sink
// attached) on first use — mirroring how `print` needs no host wiring.
func HostLogSinks(r *Registry) *LogSinkRegistry {
	lsr, _, _ := core.Cap[*LogSinkRegistry](r, CapLogSinks)
	return lsr
}

// SetHostLogSinks installs a LogSinkRegistry as the active sink
// registry. When a policy uninstalls the "log" scope (install:false)
// the slot is left empty so emission is a silent no-op — logging must
// never crash a program. Hosts call this to pre-attach an OTel/Datadog
// sink before the boru program runs `import "boru:log"`.
func SetHostLogSinks(r *Registry, lsr *LogSinkRegistry) {
	if r == nil {
		return
	}
	if pol := HostPolicy(r); pol != nil && !pol.Installed("log") {
		_, _ = r.Capabilities.Delete(CapLogSinks)
		return
	}
	_ = r.Capabilities.Set(CapLogSinks, lsr)
}

// HostFormats returns the format registry installed on r, or nil if
// none. The map is owned by the host and may be mutated in place to
// register or replace individual formats.
func HostFormats(r *Registry) map[string]Format {
	formats, _, _ := core.Cap[map[string]Format](r, CapFormats)
	return formats
}

// SetHostFormats installs the format registry as a single capability.
// When a policy has formats.install=false, the slot is removed so
// HostFormats returns nil and read/write handlers raise
// capability_not_installed.
func SetHostFormats(r *Registry, formats map[string]Format) {
	if pol := HostPolicy(r); pol != nil && !pol.Installed("formats") {
		_, _ = r.Capabilities.Delete(CapFormats)
		return
	}
	_ = r.Capabilities.Set(CapFormats, formats)
}

// HostExtensions returns the file-extension→format-name map installed on
// r, or nil if none. The map is owned by the host and may be mutated in
// place (e.g. by RegisterFormat) to add or override extension mappings.
// Keys are lowercase, without the leading dot.
func HostExtensions(r *Registry) map[string]string {
	exts, _, _ := core.Cap[map[string]string](r, CapExtensions)
	return exts
}

// SetHostExtensions installs the extension→format map. It shares the
// `formats` policy scope with SetHostFormats: when formats.install=false
// the slot is removed so read falls back to text for every extension.
func SetHostExtensions(r *Registry, exts map[string]string) {
	if pol := HostPolicy(r); pol != nil && !pol.Installed("formats") {
		_, _ = r.Capabilities.Delete(CapExtensions)
		return
	}
	_ = r.Capabilities.Set(CapExtensions, exts)
}

// HostSQLite returns the SQLite store installed on r, or nil if none.
func HostSQLite(r *Registry) *SQLiteStore {
	store, _, _ := core.Cap[*SQLiteStore](r, CapSQLite)
	return store
}

// SetHostSQLite installs the SQLite store as a capability. When a
// policy has sqlite.install=false, the slot is removed so HostSQLite
// returns nil and sqlite-* word handlers raise capability_not_installed.
func SetHostSQLite(r *Registry, store *SQLiteStore) {
	if pol := HostPolicy(r); pol != nil && !pol.Installed("sqlite") {
		_, _ = r.Capabilities.Delete(CapSQLite)
		return
	}
	_ = r.Capabilities.Set(CapSQLite, store)
}
