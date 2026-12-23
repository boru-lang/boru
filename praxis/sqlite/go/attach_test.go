//go:build !js

package sqlite

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// No database may be attached to the store's: ATTACH opens the file it
// names, creating it if need be, and VACUUM writes through a database it
// attaches, either past the run's file operations. One store refuses each
// in turn, alone or after another statement, no file is made, and the
// store's own table is still there after each refusal. The VACUUMs come
// after the refused second statement on purpose: a statement a failed
// query left active would make them fail for that instead (modernc before
// v1.48.1 left one).
func TestAStoreAttachesNoDatabase(t *testing.T) {
	dir := t.TempDir()
	s := NewStore()
	defer s.Close()
	mustStore(t, s, "people", people())
	for _, q := range []string{
		"ATTACH DATABASE '" + filepath.Join(dir, "a.db") + "' AS a",
		"ATTACH DATABASE ':memory:' AS m",
		"SELECT 1; ATTACH DATABASE '" + filepath.Join(dir, "b.db") + "' AS b",
		"VACUUM INTO '" + filepath.Join(dir, "v.db") + "'",
		"VACUUM",
	} {
		if _, err := s.Query(q, nil); err == nil || !strings.Contains(err.Error(), "too many attached databases") {
			t.Errorf("%s: Query = %v, want the refusal of an attached database", q, err)
		}
		if got := mustQuery(t, s, "SELECT `name` FROM `people`", nil); len(got.Rows) != 3 {
			t.Errorf("after %s: the store's table has %d rows, want 3", q, len(got.Rows))
		}
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		t.Errorf("a refused statement made %s", e.Name())
	}
}

// openWith makes the store's next database the one connector answers,
// and answers where the database the store opened will be.
func openWith(t *testing.T, f *faults) **sql.DB {
	t.Helper()
	orig := openDB
	t.Cleanup(func() { openDB = orig })
	made := new(*sql.DB)
	openDB = func(string, string) (*sql.DB, error) {
		*made = sql.OpenDB(faultConnector{f: f})
		return *made, nil
	}
	return made
}

// When the database opens but no connection to it can be made, or the
// connection will not take the limit on attached databases, the table or
// query that would have opened it answers why, the database is closed
// again, and the store stays unopened: it never runs SQL on a connection
// that could attach a database.
func TestOpenFailsAfterTheDatabaseOpens(t *testing.T) {
	for _, c := range []struct {
		name string
		f    faults
		want string
	}{
		{"no connection", faults{connect: true}, "fault"},
		{"no limit", faults{}, "unexpected driverConn type"},
	} {
		made := openWith(t, &c.f)
		s := NewStore()
		err := s.StoreTable("t", people())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: StoreTable = %v, want %q", c.name, err, c.want)
		}
		if c.f.connect && !errors.Is(err, errFault) {
			t.Errorf("%s: StoreTable = %v, want the connector's error", c.name, err)
		}
		if s.db != nil || s.conn != nil || s.HasTable("t") {
			t.Errorf("%s: a store whose database failed to open holds something", c.name)
		}
		if *made == nil {
			t.Fatalf("%s: the store did not open a database", c.name)
		}
		if err := (*made).Ping(); err == nil || !strings.Contains(err.Error(), "database is closed") {
			t.Errorf("%s: the database left behind answers Ping = %v, want it closed", c.name, err)
		}
		_ = s.Close()
	}
}
