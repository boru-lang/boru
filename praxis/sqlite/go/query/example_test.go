package query_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
	"github.com/boru-lang/boru/praxis/sqlite/go/query"
	pure "github.com/boru-lang/boru/pure/go"
)

// A host offers boru:query with a resolver, and a table store for its
// queries to run on. Here the host hands the program a table of its own,
// people, under a name in the program's context, where Query.from finds
// it.
func ExampleModule() {
	r, err := core.NewRegistry()
	if err == nil {
		err = basic.Register(r)
	}
	if err == nil {
		err = pure.Register(r)
	}
	if err != nil {
		fmt.Println(err)
		return
	}
	r.SetParseFunc(parser.Parse)
	sqlite.Install(r)
	r.Modules.Resolver = pure.NativeResolver(query.Module())
	r.InitRootContext()
	r.MarkReady()

	fields := core.NewOrderedMap()
	fields.Set("name", core.NewTypeLiteral(core.TString))
	fields.Set("age", core.NewTypeLiteral(core.TInteger))
	person := func(name string, age int64) core.Value {
		row := core.NewOrderedMap()
		row.Set("name", core.NewString(name))
		row.Set("age", core.NewInteger(age))
		return core.NewMap(row)
	}
	r.ContextSet("people", core.NewValueRaw(core.TList, core.TableData{
		Record: core.RecordTypeInfo{Fields: fields},
		Rows:   []core.Value{person("Ann", 31), person("Bo", 25), person("Cy", 40)},
	}))

	program, err := parser.Parse(`
		import "boru:query"
		Query.select [name age] Query.from people Query.where [age gt 30] Query.order [age desc]`)
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(out))
	// Output: [{name:'Cy' age:40.0} {name:'Ann' age:31.0}]
}
