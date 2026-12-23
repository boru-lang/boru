// Package query is boru:query, the words that query the tables of boru's
// table store (praxis/sqlite/go). Query.select seeds a query with the
// columns it answers; Query.from names its table; Query.where,
// Query.order, Query.group, Query.having, Query.limit, Query.offset and
// Query.distinct add its clauses; the joins (Query.join, Query.innerjoin,
// Query.leftjoin, Query.crossjoin, with Query.on or Query.using) and the
// set operations (Query.union, Query.unionall, Query.intersect,
// Query.except) combine it with others. A query is lazy: it runs, as one
// SQL statement over the store's database, when its program first reads
// its rows.
//
// A host offers the module with a resolver, and gives its runs a store:
//
//	sqlite.Install(r)
//	r.Modules.Resolver = pure.NativeResolver(query.Module())
//
// after which `import "boru:query"` binds Query. Query.from finds its
// table by name in the program's context (`context set people (IO.read
// …)`, or a table its host put there), and the query runs on the store
// in the registry's slot (sqlite.HostStore). With the slot empty, a
// query's answer is an error value, query(error:…), when its rows are
// read.
//
// A query answers each column in the type its table declares, read as
// the store reads it (sqlite.FieldType). An aggregate answers in the type
// SQLite answers it in: [count x] an Integer, [avg x] a Float, [sum x] an
// Integer over a column of Integers or Booleans and a Float over any
// other, and [min x] and [max x] a value of x's type; over no rows every
// aggregate but count answers none. A cast answers the type it names:
// [cast x boolean] is SQLite's cast to INTEGER, read back as true for a
// value that is not 0, so the text 'true' casts to false. NULL reads back
// as none.
//
// A Boolean in a condition, and the words true and false a clause list
// holds, are the 1 and 0 the store keeps a Boolean as. Against a column of
// Strings, which a decoded CSV file gives, true is the text '1'; to match
// the text 'true', a condition names the String 'true'.
//
// The SQL a query runs is built from names it quotes (sqlite.QuoteIdent),
// literals it quotes, numbers it formats and keywords from fixed lists: a
// program's text never goes into it as written (NUR564).
//
// The package is praxis's. It imports the kernel, pure's native-module
// kit and the store's package, through which it links SQLite.
package query
