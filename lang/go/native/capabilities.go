package native

import core "github.com/boru-lang/boru/core/go"

// The capability slots a family still here owns. The keys and accessors of
// the rest — the file system, the policy, the clock, the environment, the
// terminal probe, the HTTP transport, the debugger's hooks, the script's
// arguments and the SQLite store's key — are praxis's
// (praxis/go/capabilities.go), re-exported in praxis_shim.go; the log
// sinks' are boru:log's (praxis/go/modules/log), and the formats, their
// extensions and the buffered standard input are boru:io's
// (praxis/go/modules/io, re-exported in io_shim.go), which went with their
// modules. A slot whose value or accessors belong to a family that has not
// moved keeps its key here, beside them, and goes to praxis with that
// family: the SQLite store's accessors with praxis/sqlite, the TLS
// identities and transports with the network.
const (
	CapClientIdents   = "engine.clientidents"   // map[string]capabilities.ClientIdentity (mTLS)
	CapHTTPTransports = "engine.httptransports" // *transportCache (per-registry, locked: the forks share it)
)

// HostSQLite returns the SQLite store installed on r, or nil if none.
func HostSQLite(r *Registry) *SQLiteStore {
	store, _, _ := core.Cap[*SQLiteStore](r, CapSQLite)
	return store
}

// SetHostSQLite installs the SQLite store as a capability. When a
// policy has sqlite.install=false, the slot is removed so HostSQLite
// returns nil and sqlite-* word handlers raise capability_not_installed;
// a nil store removes it too. boru:io reads the slot through an interface
// (a read stores a decoded table in it), and a nil *SQLiteStore held
// there would read as a store.
func SetHostSQLite(r *Registry, store *SQLiteStore) {
	if pol := HostPolicy(r); store == nil || (pol != nil && !pol.Installed("sqlite")) {
		_, _ = r.Capabilities.Delete(CapSQLite)
		return
	}
	_ = r.Capabilities.Set(CapSQLite, store)
}
