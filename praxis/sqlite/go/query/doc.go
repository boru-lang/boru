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
// The SQL a query runs is built from names it quotes (sqlite.QuoteIdent),
// literals it quotes, numbers it formats and keywords from fixed lists: a
// program's text never goes into it as written (NUR564).
//
// The package is praxis's. It imports the kernel, pure's native-module
// kit and the store's package, through which it links SQLite.
package query
