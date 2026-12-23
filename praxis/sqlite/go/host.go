package sqlite

import (
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
)

// Install puts a new, empty store in r's slot for the table store,
// praxis.CapSQLite, unless r's policy uninstalls the scope "sqlite". The
// store opens its database when a program first stores a table or runs a
// query, so a registry whose programs do neither pays for no database and
// no goroutine. In a browser, a page that has not loaded sql.js gets no
// store: the slot is left empty.
func Install(r *core.Registry) {
	var s *Store
	if available() {
		s = NewStore()
	}
	SetHostStore(r, s)
}

// HostStore returns the store in r's slot for the table store, or nil
// when the slot is empty or holds a table store of another kind.
func HostStore(r *core.Registry) *Store {
	s, _, _ := core.Cap[*Store](r, praxis.CapSQLite)
	return s
}

// SetHostStore puts s in r's slot for the table store. A nil s, or a
// policy on r that uninstalls the scope "sqlite", empties the slot
// instead: a read (boru:io) then answers the table it decodes without
// storing it, and a query (boru:query) answers an error value when its
// rows are read.
// (A read finds the store through an interface, where a nil *Store would
// read as a store, so the slot never holds one.) Install the policy
// first: this asks the policy that is installed when it runs.
func SetHostStore(r *core.Registry, s *Store) {
	if pol := praxis.HostPolicy(r); s == nil || (pol != nil && !pol.Installed("sqlite")) {
		_, _ = r.Capabilities.Delete(praxis.CapSQLite)
		return
	}
	_ = r.Capabilities.Set(praxis.CapSQLite, s)
}
