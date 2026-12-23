//go:build !js

package sqlite

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// newRegistry answers a registry of the kernel's alone: the store and its
// slot need nothing a language installs.
func newRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// inlinePolicy loads a policy from its inline source.
func inlinePolicy(t *testing.T, src string) policy.Policy {
	t.Helper()
	p, err := policy.LoadInline(src)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// record answers a record type of the fields given as name, type pairs.
func record(fields ...any) core.RecordTypeInfo {
	m := core.NewOrderedMap()
	for i := 0; i < len(fields); i += 2 {
		m.Set(fields[i].(string), core.NewTypeLiteral(fields[i+1].(*core.Type)))
	}
	return core.RecordTypeInfo{Fields: m}
}

// row answers a row, a map of the cells given as name, value pairs.
func row(cells ...any) core.Value {
	m := core.NewOrderedMap()
	for i := 0; i < len(cells); i += 2 {
		m.Set(cells[i].(string), cells[i+1].(core.Value))
	}
	return core.NewMap(m)
}

// none answers None.
func none() core.Value { return core.NewValueRaw(core.TNone, nil) }

// mustStore stores td under name, failing the test on an error.
func mustStore(t *testing.T, s *Store, name string, td core.TableData) {
	t.Helper()
	if err := s.StoreTable(name, td); err != nil {
		t.Fatalf("StoreTable %s: %v", name, err)
	}
}

// mustQuery runs a query, failing the test on an error.
func mustQuery(t *testing.T, s *Store, q string, schema *core.RecordTypeInfo) core.TableData {
	t.Helper()
	td, err := s.Query(q, schema)
	if err != nil {
		t.Fatalf("Query %s: %v", q, err)
	}
	return td
}

// cell answers the value under key in the map v.
func cell(t *testing.T, v core.Value, key string) core.Value {
	t.Helper()
	m, err := core.AsMap(v)
	if err != nil {
		t.Fatalf("row %v is not a map: %v", v, err)
	}
	c, ok := m.Get(key)
	if !ok {
		t.Fatalf("row %v has no %q", v, key)
	}
	return c
}

// people answers a table of three people, a column of each type a stored
// table maps.
func people() core.TableData {
	return core.TableData{
		Record: record("name", core.TString, "age", core.TInteger, "score", core.TFloat, "ok", core.TBoolean),
		Rows: []core.Value{
			row("name", core.NewString("ann"), "age", core.NewInteger(31), "score", core.NewFloat(9.5), "ok", core.NewBoolean(true)),
			row("name", core.NewString("bo"), "age", core.NewInteger(27), "score", core.NewFloat(7.25), "ok", core.NewBoolean(false)),
			row("name", core.NewString("cy"), "age", core.NewInteger(45), "score", core.NewFloat(8), "ok", core.NewBoolean(true)),
		},
	}
}
