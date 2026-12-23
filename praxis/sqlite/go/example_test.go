//go:build !js

package sqlite_test

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
)

// A table stored under a name is queried with SQL, and its rows come back
// as values.
func ExampleStore() {
	fields := core.NewOrderedMap()
	fields.Set("name", core.NewTypeLiteral(core.TString))
	fields.Set("age", core.NewTypeLiteral(core.TInteger))
	people := core.RecordTypeInfo{Fields: fields}

	person := func(name string, age int64) core.Value {
		m := core.NewOrderedMap()
		m.Set("name", core.NewString(name))
		m.Set("age", core.NewInteger(age))
		return core.NewMap(m)
	}

	s := sqlite.NewStore()
	defer s.Close()
	err := s.StoreTable("people", core.TableData{
		Record: people,
		Rows:   []core.Value{person("ann", 31), person("bo", 27), person("cy", 45)},
	})
	if err != nil {
		panic(err)
	}

	older, err := s.Query("SELECT `name` FROM `people` WHERE `age` > 30 ORDER BY `age`", &people)
	if err != nil {
		panic(err)
	}
	for _, row := range older.Rows {
		m, _ := core.AsMap(row)
		name, _ := m.Get("name")
		fmt.Println(core.ValToString(name))
	}
	// Output:
	// ann
	// cy
}

// Install gives a registry a store, which its programs' tables go to and
// its queries ask; HostStore reads it back.
func ExampleInstall() {
	r, err := core.NewRegistry()
	if err != nil {
		panic(err)
	}
	sqlite.Install(r)
	s := sqlite.HostStore(r)
	defer s.Close()
	fmt.Println(s.HasTable("people"))
	// Output:
	// false
}
