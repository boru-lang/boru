package native

import core "github.com/boru-lang/boru/core/go"

// The capability accessors a family still here owns. The keys and
// accessors of the rest — the file system, the policy, the clock, the
// environment, the terminal probe, the HTTP transport, the debugger's
// hooks, the script's arguments and the SQLite store's key — are praxis's
// (praxis/go/capabilities.go), re-exported in praxis_shim.go; the log
// sinks' are boru:log's (praxis/go/modules/log), the formats, their
// extensions and the buffered standard input are boru:io's
// (praxis/go/modules/io, re-exported in io_shim.go), and the TLS client
// identities and the transports built for them are boru:net's
// (praxis/go/modules/net), which went with their modules. The SQLite
// store's accessors stay here, beside the store, and go to praxis/sqlite
// with it.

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
