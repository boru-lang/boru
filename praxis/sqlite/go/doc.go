// Package sqlite is boru's table store: a SQLite database held in
// memory, where a program's tables are stored and queried.
//
// A [Store] holds one database. [Store.StoreTable] stores a table — a
// core.TableData, rows under a record type — by name, with a column for
// each of the record's fields; [Store.Query] runs SQL over the stored
// tables and answers its rows as a table, each column read back by a
// schema's field of the same name. A store opens its database on first
// use: one that is never given a table opens nothing and starts no
// goroutine. A store that has opened its database closes it when nothing
// holds the store any more, or when its host calls [Store.Close].
//
// A host hands a store to its runs through a registry's slot for it,
// praxis.CapSQLite: [Install] puts a new store there, [SetHostStore] puts
// the host's own, and [HostStore] reads it back. A policy that uninstalls
// the scope "sqlite" leaves the slot empty. boru:io stores a table it
// reads in the store it finds there, under the file's base name, and
// boru:query's words query it.
//
// The database is SQLite compiled to Go (modernc.org/sqlite), so a
// program that links the package needs no C toolchain. In a browser
// (GOOS=js) the store drives sql.js instead, which the page loads, as
// window.__sqlJS, before the program starts; without it [Install] leaves
// the slot empty. Every database has the SQL function regexp(pattern,
// value), so a query can say `value REGEXP pattern`.
//
// [Store.Query] runs the SQL its host gives it as written: a host builds
// it from names it quotes and values it binds or quotes, never from a
// program's text. The store refuses only what would reach past its own
// database. No database may be attached to it, so ATTACH, which opens
// the file it names, and VACUUM, which writes through a database it
// attaches, fail. The limit is set on the store's own connection, and a
// host's other databases keep theirs. In a browser the database lives
// in the page's memory, and the limit is not set.
//
// A field's column is typed for the type the field declares
// ([FieldType]): an Integer or a Boolean field makes an INTEGER column, a
// Float or another Number field a REAL one, and any other field a TEXT
// one. A column reads back as its field declares: an Integer field as
// Integers, another Number field as Floats, a Boolean field as true for
// a value that is not 0, and any other field as Strings. NULL reads back
// as none.
//
// A Store is safe for concurrent use: each method holds the store's lock
// while it runs.
package sqlite
