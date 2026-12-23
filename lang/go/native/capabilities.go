package native

import sqlite "github.com/boru-lang/boru/praxis/sqlite/go"

// The capability accessors a family still here owns. The keys and
// accessors of the rest — the file system, the policy, the clock, the
// environment, the terminal probe, the HTTP transport, the debugger's
// hooks, the script's arguments and the table store's key — are praxis's
// (praxis/go/capabilities.go), re-exported in praxis_shim.go; the log
// sinks' are boru:log's (praxis/go/modules/log), the formats, their
// extensions and the buffered standard input are boru:io's
// (praxis/go/modules/io, re-exported in io_shim.go), the TLS client
// identities and the transports built for them are boru:net's
// (praxis/go/modules/net), which went with their modules, and the table
// store's are praxis/sqlite's (praxis/sqlite/go), which went with the
// store.

// HostSQLite returns the table store installed on r, or nil if none. The
// query words (query.go) ask it for the store they query until they go
// to praxis/sqlite themselves.
func HostSQLite(r *Registry) *sqlite.Store { return sqlite.HostStore(r) }
