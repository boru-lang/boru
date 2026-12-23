//go:build !js

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A stored table is queried back in its columns' order, each column read
// as the type the schema gives it; without a schema every column reads
// back as a String.
func TestStoreTableAndQuery(t *testing.T) {
	s := NewStore()
	defer s.Close()
	td := people()
	mustStore(t, s, "people", td)
	if !s.HasTable("people") {
		t.Fatal("HasTable(people) = false after StoreTable")
	}

	got := mustQuery(t, s, "SELECT * FROM `people` ORDER BY `age`", &td.Record)
	if len(got.Rows) != 3 {
		t.Fatalf("%d rows, want 3", len(got.Rows))
	}
	if keys := got.Record.Fields.Keys(); strings.Join(keys, ",") != "name,age,score,ok" {
		t.Errorf("result columns %v, want name,age,score,ok", keys)
	}
	var names []string
	for _, r := range got.Rows {
		n, err := core.AsString(cell(t, r, "name"))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if strings.Join(names, ",") != "bo,ann,cy" {
		t.Errorf("names by age %v, want bo,ann,cy", names)
	}
	if f, err := core.AsFloat(cell(t, got.Rows[0], "score")); err != nil || f != 7.25 {
		t.Errorf("first score %f (%v), want the Float 7.25", f, err)
	}

	plain := mustQuery(t, s, "SELECT `score` FROM `people` WHERE `name` = 'cy'", nil)
	if a, err := core.AsString(cell(t, plain.Rows[0], "score")); err != nil || a != "8" {
		t.Errorf("score without a schema %q (%v), want the String 8", a, err)
	}
}

// A field's column is typed for the type the field declares (FieldType),
// and reads back as it: an Integer field is an INTEGER column that reads
// back Integers, a Float field a REAL column of Floats, and a Boolean
// field an INTEGER column of 1 and 0 that reads back Booleans. The store
// once read a type literal's Parent, its supertype, which made an Integer
// field a REAL column of Floats and a Boolean field a TEXT column of
// Strings.
func TestAFieldIsTypedForTheTypeItDeclares(t *testing.T) {
	s := NewStore()
	defer s.Close()
	td := people()
	mustStore(t, s, "people", td)
	got := mustQuery(t, s, "SELECT `age`, `score`, `ok`, typeof(`age`) AS ta, typeof(`score`) AS ts, typeof(`ok`) AS tb FROM `people` WHERE `name` = 'bo'", &td.Record)
	r := got.Rows[0]
	if n, err := core.AsInteger(cell(t, r, "age")); err != nil || n != 27 {
		t.Errorf("an Integer field read back %v (%v), want the Integer 27", cell(t, r, "age"), err)
	}
	if f, err := core.AsFloat(cell(t, r, "score")); err != nil || f != 7.25 {
		t.Errorf("a Float field read back %v (%v), want the Float 7.25", cell(t, r, "score"), err)
	}
	if b, err := core.AsBoolean(cell(t, r, "ok")); err != nil || b {
		t.Errorf("a Boolean field read back %v (%v), want the Boolean false", cell(t, r, "ok"), err)
	}
	for _, c := range []struct{ col, field, want string }{
		{"ta", "an Integer", "integer"},
		{"ts", "a Float", "real"},
		{"tb", "a Boolean", "integer"},
	} {
		if got, _ := core.AsString(cell(t, r, c.col)); got != c.want {
			t.Errorf("%s field is a %s column, want %s", c.field, got, c.want)
		}
	}
	// The Boolean column holds the 1 and 0 a query's Boolean literal
	// matches (boru:query writes true as 1).
	trues := mustQuery(t, s, "SELECT `name` FROM `people` WHERE `ok` = 1 ORDER BY `name`", &td.Record)
	if len(trues.Rows) != 2 {
		t.Errorf("%d rows hold true, want 2 (ann and cy)", len(trues.Rows))
	}
}

// A query that matches nothing answers its columns and no rows.
func TestQueryWithNoRows(t *testing.T) {
	s := NewStore()
	defer s.Close()
	td := people()
	mustStore(t, s, "people", td)
	got := mustQuery(t, s, "SELECT `name` FROM `people` WHERE `age` > 99", &td.Record)
	if len(got.Rows) != 0 || strings.Join(got.Record.Fields.Keys(), ",") != "name" {
		t.Errorf("answered %d rows over %v, want none over name", len(got.Rows), got.Record.Fields.Keys())
	}
}

// Storing a table under a name a table has replaces that table.
func TestStoreTableReplaces(t *testing.T) {
	s := NewStore()
	defer s.Close()
	mustStore(t, s, "t", people())
	mustStore(t, s, "t", core.TableData{
		Record: record("x", core.TInteger),
		Rows:   []core.Value{row("x", core.NewInteger(7))},
	})
	got := mustQuery(t, s, "SELECT * FROM `t`", nil)
	if len(got.Rows) != 1 || strings.Join(got.Record.Fields.Keys(), ",") != "x" {
		t.Errorf("the replaced table has %d rows over %v, want 1 over x", len(got.Rows), got.Record.Fields.Keys())
	}
}

// A None cell, and a field a row lacks, store NULL, which reads back as
// None; a row that is not a map is skipped.
func TestNullsAndRowsThatAreNotMaps(t *testing.T) {
	s := NewStore()
	defer s.Close()
	rec := record("name", core.TString, "score", core.TNumber)
	mustStore(t, s, "t", core.TableData{Record: rec, Rows: []core.Value{
		row("name", core.NewString("ann"), "score", none()),
		row("name", core.NewString("bo")),
		core.NewInteger(99),
	}})
	got := mustQuery(t, s, "SELECT * FROM `t` ORDER BY `name`", &rec)
	if len(got.Rows) != 2 {
		t.Fatalf("%d rows, want 2: the row that is not a map is skipped", len(got.Rows))
	}
	for _, r := range got.Rows {
		if v := cell(t, r, "score"); !core.IsNone(&v) {
			t.Errorf("score %v, want none", v)
		}
	}
}

// Only NULL reads as None. An empty BLOB, which a host's own SQL can make
// and the query words cannot, reads as the empty text. modernc v1.63.0
// changed what the driver answers for one, from a nil []byte to an empty
// one, and the store reads either the same.
func TestOnlyNullReadsAsNone(t *testing.T) {
	s := NewStore()
	defer s.Close()
	got := mustQuery(t, s, "SELECT x'' AS `b`, NULL AS `n`", nil)
	if len(got.Rows) != 1 {
		t.Fatalf("%d rows, want 1", len(got.Rows))
	}
	if v := cell(t, got.Rows[0], "b"); !v.Parent().ConformsTo(core.TString) || core.ValToString(v) != "" {
		t.Errorf("the empty BLOB reads as %v (%s), want the empty String", v, v.Parent())
	}
	if v := cell(t, got.Rows[0], "n"); !core.IsNone(&v) || core.CanonValue(v) != "none" {
		t.Errorf("NULL reads as %v (canon %q), want none", v, core.CanonValue(v))
	}
}

// A table with no fields is not stored, and storing it opens nothing.
func TestATableWithNoFieldsIsNotStored(t *testing.T) {
	s := NewStore()
	defer s.Close()
	if err := s.StoreTable("empty", core.TableData{Record: record()}); err != nil {
		t.Fatal(err)
	}
	if s.HasTable("empty") {
		t.Error("a table with no fields was stored")
	}
	if s.db != nil {
		t.Error("storing a table with no fields opened the database")
	}
}

// A field whose name SQLite takes for another's (its names ignore case)
// fails the CREATE, and the table is not stored.
func TestStoreTableCreateFails(t *testing.T) {
	s := NewStore()
	defer s.Close()
	err := s.StoreTable("t", core.TableData{Record: record("a", core.TInteger, "A", core.TInteger)})
	if err == nil || !strings.Contains(err.Error(), "sqlite create") {
		t.Fatalf("StoreTable = %v, want the CREATE's refusal", err)
	}
	if s.HasTable("t") {
		t.Error("a table the CREATE refused was recorded")
	}
}

// A temporary table gets a name no earlier one had.
func TestStoreTempTable(t *testing.T) {
	s := NewStore()
	defer s.Close()
	td := core.TableData{Record: record("v", core.TString), Rows: []core.Value{row("v", core.NewString("x"))}}
	a, err := s.StoreTempTable(td)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.StoreTempTable(td)
	if err != nil {
		t.Fatal(err)
	}
	if a != "_tmp_1" || b != "_tmp_2" {
		t.Errorf("temporary names %q, %q, want _tmp_1, _tmp_2", a, b)
	}
	if !s.HasTable(a) || !s.HasTable(b) {
		t.Error("a temporary table is not held")
	}
}

// DropTable removes a table: it is no longer held, and a query of it
// fails.
func TestDropTable(t *testing.T) {
	s := NewStore()
	defer s.Close()
	mustStore(t, s, "t", people())
	s.DropTable("t")
	if s.HasTable("t") {
		t.Error("HasTable(t) = true after DropTable")
	}
	if _, err := s.Query("SELECT * FROM `t`", nil); err == nil {
		t.Error("a query of a dropped table answered")
	}
}

// A query SQLite refuses answers its error.
func TestQueryRefused(t *testing.T) {
	s := NewStore()
	defer s.Close()
	if _, err := s.Query("SELECT nonsense FROM", nil); err == nil || !strings.Contains(err.Error(), "sqlite query") {
		t.Fatalf("Query = %v, want SQLite's refusal", err)
	}
}

// regexp(pattern, value) is a SQL function of every database: REGEXP
// matches with Go's regular expressions, a NULL argument answers NULL,
// and an argument that is not text, or a pattern that does not compile,
// fails the query.
func TestRegexp(t *testing.T) {
	s := NewStore()
	defer s.Close()
	rec := record("name", core.TString, "n", core.TInteger)
	mustStore(t, s, "t", core.TableData{Record: rec, Rows: []core.Value{
		row("name", core.NewString("alice"), "n", core.NewInteger(1)),
		row("name", core.NewString("bob"), "n", core.NewInteger(2)),
		row("name", core.NewString("charlie"), "n", core.NewInteger(3)),
	}})
	got := mustQuery(t, s, "SELECT * FROM `t` WHERE `name` REGEXP '^[ab]'", &rec)
	if len(got.Rows) != 2 {
		t.Errorf("REGEXP '^[ab]' matched %d rows, want 2", len(got.Rows))
	}
	nul := mustQuery(t, s, "SELECT regexp(NULL, `name`) AS r FROM `t`", nil)
	if v := cell(t, nul.Rows[0], "r"); !v.Parent().Equal(core.TNone) {
		t.Errorf("regexp(NULL, name) = %v, want NULL", v)
	}
	for _, q := range []string{
		"SELECT regexp(1, `name`) FROM `t`",
		"SELECT regexp('a', 1) FROM `t`",
		"SELECT regexp('[', `name`) FROM `t`",
	} {
		if _, err := s.Query(q, nil); err == nil || !strings.Contains(err.Error(), "regexp") {
			t.Errorf("%s answered %v, want regexp's refusal", q, err)
		}
	}
}

// The store's database is one connection: each connection to ":memory:"
// is a database of its own, so a second would hold none of its tables.
// Tables stored and queried from many goroutines at once are all there.
func TestTheDatabaseIsOneConnection(t *testing.T) {
	s := NewStore()
	defer s.Close()
	mustStore(t, s, "seed", people())
	if n := s.db.Stats().MaxOpenConnections; n != 1 {
		t.Fatalf("the database may open %d connections, want 1", n)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := fmt.Sprintf("t%d", i)
			td := core.TableData{Record: record("i", core.TInteger), Rows: []core.Value{row("i", core.NewInteger(int64(i)))}}
			if err := s.StoreTable(name, td); err != nil {
				errs <- err
				return
			}
			got, err := s.Query("SELECT `i` FROM `"+name+"` UNION ALL SELECT `age` FROM `seed`", &td.Record)
			if err != nil {
				errs <- err
				return
			}
			if len(got.Rows) != 4 {
				errs <- fmt.Errorf("%s: %d rows, want 4", name, len(got.Rows))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// A store opens its database on first use: a new store, and one asked
// only whether it holds a table or to drop one, has none.
func TestAStoreOpensItsDatabaseOnFirstUse(t *testing.T) {
	s := NewStore()
	defer s.Close()
	_ = s.HasTable("t")
	s.DropTable("t")
	if s.db != nil {
		t.Fatal("the store opened its database before its first table or query")
	}
	mustQuery(t, s, "SELECT 1 AS one", nil)
	if s.db == nil {
		t.Fatal("a query did not open the database")
	}

	// The zero Store is ready to use too.
	var z Store
	defer z.Close()
	mustStore(t, &z, "t", people())
	if !z.HasTable("t") {
		t.Error("the zero Store did not hold the table it was given")
	}
}

// When the database cannot be opened, the table or query that would have
// opened it answers why, and the store stays unopened.
func TestOpenFails(t *testing.T) {
	orig := openDB
	t.Cleanup(func() { openDB = orig })
	openDB = func(string, string) (*sql.DB, error) { return nil, errors.New("no database today") }

	s := NewStore()
	if err := s.StoreTable("t", people()); err == nil || !strings.Contains(err.Error(), "no database today") {
		t.Errorf("StoreTable = %v, want the open's error", err)
	}
	if _, err := s.Query("SELECT 1", nil); err == nil || !strings.Contains(err.Error(), "no database today") {
		t.Errorf("Query = %v, want the open's error", err)
	}
	if s.db != nil || s.HasTable("t") {
		t.Error("a store whose database failed to open holds something")
	}
}

// A closed store holds no table and refuses every table and query with
// ErrClosed, whether or not it had opened its database; it never opens
// one again. Close again answers nil.
func TestAClosedStoreRefuses(t *testing.T) {
	opened := NewStore()
	mustStore(t, opened, "t", people())
	db, conn := opened.db, opened.conn
	unopened := NewStore()

	for name, s := range map[string]*Store{"opened": opened, "unopened": unopened} {
		if err := s.Close(); err != nil {
			t.Fatalf("%s: Close = %v", name, err)
		}
		if s.HasTable("t") {
			t.Errorf("%s: a closed store holds a table", name)
		}
		if err := s.StoreTable("u", people()); !errors.Is(err, ErrClosed) {
			t.Errorf("%s: StoreTable = %v, want ErrClosed", name, err)
		}
		if _, err := s.StoreTempTable(people()); !errors.Is(err, ErrClosed) {
			t.Errorf("%s: StoreTempTable = %v, want ErrClosed", name, err)
		}
		if _, err := s.Query("SELECT 1", nil); !errors.Is(err, ErrClosed) {
			t.Errorf("%s: Query = %v, want ErrClosed", name, err)
		}
		s.DropTable("t")
		if err := s.Close(); err != nil {
			t.Errorf("%s: a second Close = %v, want nil", name, err)
		}
	}
	if unopened.db != nil {
		t.Error("a closed store opened a database")
	}
	if err := db.Ping(); err == nil {
		t.Error("Close left the database open")
	}
	if err := conn.PingContext(context.Background()); !errors.Is(err, sql.ErrConnDone) {
		t.Errorf("Close left the store's connection open: Ping = %v", err)
	}
}
