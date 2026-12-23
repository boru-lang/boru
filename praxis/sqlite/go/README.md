# boru table store

The table store of [boru](https://github.com/boru-lang/boru): a SQLite
database held in memory, where a program's tables are stored and
queried. `boru:io` stores a table it reads there, under the file's base
name, and `boru:query`'s words query it. A host that leaves the store
out links no SQLite.

```
go get github.com/boru-lang/boru/praxis/sqlite/go
```

The import path ends in `/go`, like the repository's other modules; its
package is `sqlite`, and `boru:query` is its package `query`. It
depends on [core](https://pkg.go.dev/github.com/boru-lang/boru/core/go),
on [praxis](https://pkg.go.dev/github.com/boru-lang/boru/praxis/go)'s
root package for the store's slot and the host's policy, on
[pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go) for the
kit `boru:query` is built with, and on
[modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite), which is
SQLite compiled to Go, so a program that links the store needs no C
toolchain.

## Use

```go
r, err := core.NewRegistry()
if err != nil {
	return err
}
sqlite.Install(r) // a new store in r's slot; it opens its database on first use
s := sqlite.HostStore(r)
defer s.Close()

if err := s.StoreTable("people", people); err != nil { // a core.TableData
	return err
}
older, err := s.Query("SELECT `name` FROM `people` WHERE `age` > 30", &people.Record)
```

The package's `Example` functions show these programs, and `go test`
runs them.

A `Store` holds one database. `StoreTable` stores a table by name. It
drops any table of that name, then creates one with a column for each of
the record's fields, and inserts the rows. A row that is not a map is
skipped, a field a row lacks is NULL, and a table with no fields is not
stored. `StoreTempTable` stores a table under a name of the store's
choosing.

`Query` runs SQL over the stored tables and answers its rows as a table.
A column reads back by the schema's field of the same name, and a column
the schema does not name reads back as a String. Which type a field
gives its column is the known defect below. `HasTable` asks the store's
record of what it stored, and `DropTable` removes a table. Every database has the SQL function
`regexp(pattern, value)`, so a query can say `value REGEXP pattern`.

### The slot

A host hands a store to its runs through a registry's slot for it,
`praxis.CapSQLite`. `Install` puts a new store there, `SetHostStore` puts
the host's own, and `HostStore` reads it back.

A policy that uninstalls the scope `sqlite` (`scopes: {sqlite: {install:
false}}`) leaves the slot empty, and so does a nil store. A read then
answers the table it decodes without storing it, and a query answers an
error value, `query(error:SQLite store not initialized)`, when its rows
are read. The CLI's profiles that leave the store out (`sandbox`,
`compute` and `gen`) refuse `import "boru:query"` too. Install the
policy first: `Install` and `SetHostStore` ask the policy that is
installed when they run.

### boru:query

`boru:query`, the package `query`, holds the words a program queries
the store with. A host offers it with a resolver:

```go
sqlite.Install(r)
r.Modules.Resolver = pure.NativeResolver(query.Module())
```

after which `import "boru:query"` binds `Query`. `Query.select [name]
Query.from people Query.where [age gt 30]` queries the table the
program's context holds as `people`. A query is lazy: it runs, as one
SQL statement over the store's database, when the program first reads
its rows. The package's `Example` shows a host that hands its program a
table.

## What a host should know

- **Opened on first use.** A store opens its database when it is first
  given a table or a query. A registry whose programs do neither pays
  for no database and starts no goroutine. Once open, the database holds
  one goroutine of `database/sql`'s until it is closed.
- **One connection.** Each connection to an in-memory SQLite database is
  a database of its own, so the store's database is one connection,
  which the store holds from first use. Each method holds the store's
  lock while it runs: a `Store` is safe for concurrent use, and its
  statements run one at a time.
- **Closing.** `Close` closes the database and forgets the tables. A
  closed store refuses every table and every query with `ErrClosed`, and
  `Close` again answers nil. A store that nothing holds any more closes
  its database when it is collected, so a host that drops a registry
  without closing its store leaves nothing behind.
- **The SQL is the host's.** `Query` runs the SQL it is given as
  written, every statement of it. Build it from names you quote and
  values you bind or quote, never from a program's text. `boru:query`
  writes every name and every literal quoted, every number formatted,
  and every keyword from a fixed list.
- **Nothing attaches.** The store refuses only statements that would
  reach past its own database: `ATTACH`, which opens the file it names
  and creates it if need be, and `VACUUM`, which writes through a
  database it attaches. Both fail with `too many attached databases`,
  whatever SQL reaches the store. The guard is SQLite's limit on
  attached databases, set to 0, and it holds for the store's connection
  alone, not for a host's own databases. It is narrow: other statements
  run as given. For example, `PRAGMA temp_store_directory`, which SQLite
  deprecates, sets where the temporary files of every connection in the
  process go.
- **A known defect: a column takes its field type's parent.** A record
  holds each field's type as a type literal, and the store types the
  column, and reads it back, by the literal's parent instead of the type
  it names. An Integer field makes a `REAL` column and reads back as a
  Float (`31.0`). A Number or a Boolean field makes a `TEXT` column and
  reads back as a String (`true`). Only Float and String fields come back
  as they went in. `boru:query`'s words are written against this: a count
  reads back as a Float, and a Boolean in a condition is written as the
  text `'true'`. So the store keeps it until those words move here, and
  the fix comes with them.
- **In a browser.** Under `GOOS=js` the store drives
  [sql.js](https://sql.js.org) instead. The page loads it, as
  `window.__sqlJS`, before the program starts; without it, `Install`
  leaves the slot empty. The database lives in the page's memory, and so
  does any database it attaches: the attach limit is the native build's.
- **Linking.** The package imports praxis's root, which links `net`,
  `crypto/tls` and `net/http`, so with cgo on a binary built on the store
  is linked dynamically. Added to a host that already holds the kernel
  and praxis's root (linux/amd64), the store adds about 3.8 MB to a
  stripped binary, most of it SQLite compiled to Go, and about 0.3 ms to
  its start.

## Status

The module holds the store and `boru:query`, which came from lang
(design/CLI-BASE-LAYER.0.md §3.6). lang installs the store in every
registry it builds and offers `boru:query`, as it always has. The module
is at major version zero, and a release may change its API. It needs Go
1.27 or newer.

MIT licensed; see [LICENSE](https://github.com/boru-lang/boru/blob/main/LICENSE).
