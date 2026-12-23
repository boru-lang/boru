//go:build !js

package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A database/sql driver that fails on demand. The store checks the error
// of every driver call; a healthy in-memory database never fails them, so
// the arms that answer those errors are reached through a driver that
// succeeds up to one chosen step and fails there.

type faults struct {
	connect, begin, prepareInsert, execInsert, commit, rowsNext bool
}

var errFault = errors.New("fault")

type faultConnector struct{ f *faults }

func (c faultConnector) Connect(context.Context) (driver.Conn, error) {
	if c.f.connect {
		return nil, errFault
	}
	return &faultConn{f: c.f}, nil
}
func (c faultConnector) Driver() driver.Driver { return faultDriver{} }

type faultDriver struct{}

func (faultDriver) Open(string) (driver.Conn, error) { return &faultConn{f: &faults{}}, nil }

type faultConn struct{ f *faults }

func (c *faultConn) Prepare(query string) (driver.Stmt, error) {
	if c.f.prepareInsert && strings.HasPrefix(query, "INSERT") {
		return nil, errFault
	}
	return &faultStmt{f: c.f, query: query}, nil
}
func (c *faultConn) Close() error { return nil }
func (c *faultConn) Begin() (driver.Tx, error) {
	if c.f.begin {
		return nil, errFault
	}
	return &faultTx{f: c.f}, nil
}

type faultStmt struct {
	f     *faults
	query string
}

func (s *faultStmt) Close() error  { return nil }
func (s *faultStmt) NumInput() int { return -1 }
func (s *faultStmt) Exec([]driver.Value) (driver.Result, error) {
	if s.f.execInsert && strings.HasPrefix(s.query, "INSERT") {
		return nil, errFault
	}
	return driver.RowsAffected(0), nil
}
func (s *faultStmt) Query([]driver.Value) (driver.Rows, error) { return &faultRows{f: s.f}, nil }

type faultTx struct{ f *faults }

func (t *faultTx) Commit() error {
	if t.f.commit {
		return errFault
	}
	return nil
}
func (t *faultTx) Rollback() error { return nil }

type faultRows struct{ f *faults }

func (r *faultRows) Columns() []string { return []string{"c"} }
func (r *faultRows) Close() error      { return nil }
func (r *faultRows) Next([]driver.Value) error {
	if r.f.rowsNext {
		return errFault
	}
	return io.EOF
}

// faultStore answers a store whose database is the failing driver's,
// opened as the store opens its own but for the limit, which only
// SQLite's connections take.
func faultStore(t *testing.T, f *faults) *Store {
	t.Helper()
	db := sql.OpenDB(faultConnector{f: f})
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return &Store{db: db, conn: conn}
}

// oneRow answers a table of one column and one row, so StoreTable reaches
// its INSERT.
func oneRow() core.TableData {
	return core.TableData{Record: record("c", core.TInteger), Rows: []core.Value{row("c", core.NewInteger(1))}}
}

// Each step of storing a table that fails answers its error, named for
// the step, and the table is not recorded.
func TestStoreTableAnswersEachStepsFailure(t *testing.T) {
	for _, c := range []struct {
		f    faults
		want string
	}{
		{faults{begin: true}, "sqlite begin"},
		{faults{prepareInsert: true}, "sqlite prepare"},
		{faults{execInsert: true}, "sqlite insert"},
		{faults{commit: true}, "sqlite commit"},
	} {
		s := faultStore(t, &c.f)
		err := s.StoreTable("t", oneRow())
		if !errors.Is(err, errFault) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: StoreTable = %v, want %s: fault", c.f, err, c.want)
		}
		if s.HasTable("t") {
			t.Errorf("%+v: a table that failed to store was recorded", c.f)
		}
		_ = s.Close()
	}
}

// A failure while reading a query's rows answers its error.
func TestQueryAnswersARowsFailure(t *testing.T) {
	s := faultStore(t, &faults{rowsNext: true})
	defer s.Close()
	if _, err := s.Query("SELECT c FROM t", nil); !errors.Is(err, errFault) || !strings.Contains(err.Error(), "sqlite rows") {
		t.Fatalf("Query = %v, want sqlite rows: fault", err)
	}
}
