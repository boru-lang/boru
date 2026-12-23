//go:build !js

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"

	praxis "github.com/boru-lang/boru/praxis/go"
)

// Install puts a new store in the slot, one that has opened nothing.
func TestInstall(t *testing.T) {
	r := newRegistry(t)
	Install(r)
	s := HostStore(r)
	if s == nil {
		t.Fatal("Install left the slot empty")
	}
	if s.db != nil {
		t.Error("Install opened the store's database")
	}
}

// A policy that uninstalls the scope "sqlite" keeps the slot empty, and
// so does a nil store: a read finds the store through an interface, where
// a nil *Store would read as a store.
func TestTheSlotIsEmptiedByAPolicyOrANilStore(t *testing.T) {
	off := newRegistry(t)
	praxis.SetHostPolicy(off, inlinePolicy(t, `{name: "no-sqlite", scopes: {sqlite: {install: false}}}`))
	Install(off)
	if _, ok, _ := off.Capabilities.Get(praxis.CapSQLite); ok {
		t.Error("Install under a policy that uninstalls sqlite set the slot")
	}

	on := newRegistry(t)
	praxis.SetHostPolicy(on, inlinePolicy(t, `{name: "files-only", scopes: {fileops: {install: false}}}`))
	Install(on)
	if HostStore(on) == nil {
		t.Error("Install under a policy that keeps sqlite left the slot empty")
	}
	SetHostStore(on, nil)
	if _, ok, _ := on.Capabilities.Get(praxis.CapSQLite); ok {
		t.Error("SetHostStore(nil) left the slot set")
	}
}

// HostStore answers nil for a slot that holds a table store of another
// kind.
func TestHostStoreOfAnotherKind(t *testing.T) {
	r := newRegistry(t)
	_ = r.Capabilities.Set(praxis.CapSQLite, "not a store")
	if s := HostStore(r); s != nil {
		t.Errorf("HostStore = %v, want nil", s)
	}
}

// openers counts the goroutines database/sql keeps for an open database.
func openers() int {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return strings.Count(string(buf[:n]), "database/sql.(*DB).connectionOpener")
		}
		buf = make([]byte, 2*len(buf))
	}
}

// A registry whose programs store no table and run no query starts no
// goroutine: before the store opened its database on first use, every
// registry the language built started one, which lived for the process.
func TestInstallStartsNoGoroutine(t *testing.T) {
	before := openers()
	for range 20 {
		Install(newRegistry(t))
	}
	if after := openers(); after != before {
		t.Fatalf("20 installs: %d database goroutines, want %d", after, before)
	}
}

// A store that opened its database closes it once nothing holds the
// store, so a host that drops a registry without closing its store does
// not leave the database, and its goroutine, behind.
func TestAStoreNothingHoldsClosesItsDatabase(t *testing.T) {
	o := func() opened {
		s := NewStore()
		mustStore(t, s, "t", people())
		return opened{s.db, s.conn}
	}()
	// The store holds the database's one connection, so the test asks
	// how many are open rather than for one of its own, which would wait
	// for the store's.
	deadline := time.Now().Add(30 * time.Second)
	for o.db.Stats().OpenConnections != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the database of a store nothing holds is still open after 30s")
		}
		runtime.GC()
		time.Sleep(time.Millisecond)
	}
	if err := o.db.Ping(); err == nil {
		t.Error("the database of a store nothing holds closed its connection but is still open")
	}
	if err := o.conn.PingContext(context.Background()); !errors.Is(err, sql.ErrConnDone) {
		t.Errorf("the connection of a store nothing holds answers Ping = %v, want sql.ErrConnDone", err)
	}
}
