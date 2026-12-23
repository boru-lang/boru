//go:build !js

package native

import (
	"testing"

	"github.com/boru-lang/boru/praxis/go/capabilities"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
)

// boru:io hands a table it decodes to the host's table store, which it
// finds under praxis.CapSQLite by the one method it calls. The language's
// table store (praxis/sqlite/go) is that store: a csv read on the
// language's registry stores the table under the file's base name, where
// a query finds it.
func TestIOReadStoresATableInTheLanguagesStore(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.HostStore(r)
	if store == nil {
		t.Fatal("the default registry has no table store")
	}
	mem := capabilities.NewMem()
	SetHostFileOps(r, mem)
	if err := mem.WriteFile("/data/people.csv", []byte("name,age\nann,31\nbo,27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := iomod.Read(r, "/data/people.csv", "csv")
	if err != nil {
		t.Fatal(err)
	}
	td, ok := out[0].Data().(TableData)
	if !ok || !td.SQLite || td.TableName != "people" {
		t.Fatalf("read answered %T (sqlite %v, table %q), want the table stored as people", out[0].Data(), td.SQLite, td.TableName)
	}
	if !store.HasTable("people") {
		t.Fatal("the language's store does not hold the table the read stored")
	}
}

// A nil store empties the slot. boru:io finds the store through an
// interface, and a nil *sqlite.Store held there would read as a store:
// the read would call it and panic. With the slot empty, the read answers
// the table and stores it nowhere.
func TestSetHostStoreWithNilEmptiesTheSlot(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	sqlite.SetHostStore(r, nil)
	if _, ok, _ := r.Capabilities.Get(CapSQLite); ok {
		t.Fatal("SetHostStore(nil) left the slot set")
	}
	mem := capabilities.NewMem()
	SetHostFileOps(r, mem)
	if err := mem.WriteFile("/data/people.csv", []byte("name,age\nann,31\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := iomod.Read(r, "/data/people.csv", "csv")
	if err != nil {
		t.Fatal(err)
	}
	if td, ok := out[0].Data().(TableData); !ok || td.SQLite {
		t.Fatalf("read without a store answered %T (sqlite %v), want the table unstored", out[0].Data(), td.SQLite)
	}
}
