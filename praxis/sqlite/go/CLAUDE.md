# praxis/sqlite/go — Table store CLAUDE.md

The `sqlite` module (`github.com/boru-lang/boru/praxis/sqlite/go`,
package `sqlite`) is boru's table store: a SQLite database held in
memory, where a program's tables are stored (`boru:io` stores each table
it reads) and queried (`boru:query`'s words, its package `query`). It
is a module of the praxis family beside `praxis/go`, whose root package
it imports for the slot's key (`praxis.CapSQLite`) and the host's
policy, and it sits below `lang`:

```
core/go  ←  praxis/go  ←  praxis/sqlite/go  ←  lang/go  ←  cmd/go
```

The store came from `lang/go/native` in item `praxis-sqlite`'s first
slice, and `boru:query`, from `lang/go/native` and `lang/go/modules`, in
its second (design/CLI-BASE-LAYER.0.md §3.6). The query package also
imports `pure/go` for the native-module kit its exports are built with;
a praxis host links pure already.

## A leaf a host may leave out

The store is the one part of the language that links SQLite:
`modernc.org/sqlite`, with the eight modules it brings. A host that
offers praxis without this module links none of them, and
`test/go/tiergate`'s `TestPraxisLinksNoSQLite` holds that on every
platform it builds for. So nothing in `praxis/go` may import this
module, and nothing here may grow a dependency a praxis host would then
link: what the store needs from praxis is the root package's slot and
policy, nothing more. `lang` installs the store in every registry it
builds (`native/setup.go` calls `sqlite.Install`) and offers
`boru:query` (`modules/modules.go`).

## What lives here

- `doc.go` — the package comment.
- `host.go` — `Install`, `HostStore` and `SetHostStore`: the slot
  `praxis.CapSQLite`, emptied by a nil store or by a policy that
  uninstalls the scope `sqlite`.
- `sql.go` — what both builds share: `ErrClosed`, `columnType` (a
  field's type to its column's), `QuoteIdent` (backticks, and why;
  exported because the query words quote every name with it),
  `joinQuoted` and `placeholders`.
- `store.go` (`!js`) — the store over modernc: `open` (on first use, one
  connection held for the store's life, the attach limit, the cleanup),
  `Close`, `StoreTable`, `StoreTempTable`, `Query`, `HasTable`,
  `DropTable`, and the conversions between values and the driver's; the
  `regexp` function, registered at `init`.
- `store_js.go` (`js`) — the same store over sql.js, which the page
  loads as `window.__sqlJS`.
- Tests: `store_test.go` (the store's behaviour), `attach_test.go` (the
  attach limit, and opening that fails after the database opens),
  `fault_test.go` (a `database/sql` driver that fails at a chosen step),
  `convert_test.go`, `host_test.go` (the slot, the policy, goroutines and
  the cleanup), `helpers_test.go` and `example_test.go`.
- `query/` — package `query`, `boru:query`: `doc.go`; `module.go`
  (`Module`, and `build`, which wraps each word as an export); `words.go`
  (the words and their handlers); `query.go` (the query builder, the SQL
  it writes, and how it runs on the store); `walk.go` (the depth count a
  clause's walkers share); `docs.go` (each export's page and examples).
  Its tests run programs on a registry with basic's and pure's words and
  a store (`helpers_test.go`'s `newRegistry`).

## Rules that bite

- **One connection, held.** Each connection to `:memory:` is a database
  of its own, so `open` takes the database's one connection
  (`db.Conn`) and the store keeps it (`s.conn`). Every statement goes
  through `s.conn`. Never run a statement, or a `Ping`, on `s.db`: with
  its one connection held by the store, a call on the `*sql.DB` waits
  for it forever. A test that wants to know whether the database is
  closed reads `db.Stats().OpenConnections`, as `host_test.go` does.
- **The attach limit is the connection's.** `open` sets SQLite's limit on
  attached databases (`SQLITE_LIMIT_ATTACHED`) to 0 on the store's
  connection before the store uses it. That refuses `ATTACH`, which
  opens the file it names and creates it if need be, and `VACUUM`, which
  writes through a database it attaches. A new connection would not
  have the limit, which is the other reason the store holds one.
  modernc's connection hooks act on every connection in the process,
  which would reach a host's own databases, so the limit is set on the
  connection and never through a hook. If the limit cannot be set, the
  store does not open (`TestOpenFailsAfterTheDatabaseOpens`).
- **Functions are registered at init.** `regexp` is registered for the
  whole process before any database opens: registering one later would
  race with a database another goroutine is opening.
- **A field's type is the type it names, read with `FieldType`.** A
  record holds each field's type as a type literal (`core.NewTypeLiteral`,
  a copy of the type's node). The type it names is
  `core.TypeNodeOf(fieldVal)`, not `fieldVal.Parent()`, the node's
  parent: Integer's parent is Number. `FieldType` reads it, and
  `StoreTable`, `Query` (both builds) and `boru:query`'s aggregate types
  all go through it. Until `praxis-sqlite`'s part 2 the store read the
  parent: an Integer field made a `REAL` column that read back Floats,
  and a Boolean field a `TEXT` column of `'true'` and `'false'`
  (`TestAFieldIsTypedForTheTypeItDeclares`).
- **A Boolean is stored as 1 or 0.** A Boolean field makes an `INTEGER`
  column, and `boru:query` writes a Boolean in a condition as `1` or
  `0`, so the two agree. Change one and change the other.
- **NULL is `none`.** A NULL cell reads back as `core.NewNone()`, the
  value `none`, which prints and reads back as `none`. A bare
  `core.NewValueRaw(core.TNone, nil)` has no canon spelling.
- **The SQL is the caller's.** `Query` runs what it is given, every
  statement of it. The query words build their SQL from quoted names,
  quoted literals, formatted numbers and keywords from fixed lists, and
  a new word must do the same: a program's text never goes into SQL as
  written (NUR564).
- **The driver pins its libc.** `modernc.org/sqlite` is built against
  the one `modernc.org/libc` its `go.mod` names, and every module that
  links the driver pins that version: this one, `lang`, `cmd`, `test`
  and `wpg`. Move the two together, never libc alone. After a bump,
  `attach_test.go` also checks that a failed statement leaves nothing
  active: it refuses its five statements on one store, and a driver
  that left a failed query's earlier statement active (modernc before
  v1.48.1) fails it.
- **Each failing step answers its own error,** named for the step:
  `sqlite:` while opening, then `sqlite create`, `begin`, `prepare`,
  `insert`, `commit`, `query` and `rows`. `fault_test.go` reaches each
  through a driver that fails on demand. The two steps no driver can
  fail (`columns`, `scan`) are guarded by a `//covergate:allow` with its
  proof.
- **Both builds.** `store.go` and `store_js.go` give the same API. The
  tests are the native build's; `GOOS=js GOARCH=wasm go vet .` checks the
  browser's, and CI's wasm step (`make -C wpg wasm`) compiles it into the
  playground.
- **Coverage.** The module's own tests cover every reachable statement
  (ADR-008); `make cover-gate` checks it.
