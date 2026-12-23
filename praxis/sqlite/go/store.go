//go:build !js

package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"

	core "github.com/boru-lang/boru/core/go"
	msqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// The driver's functions are registered for the whole process, before
// any database is open: registering one later would race with a
// database another goroutine is opening.
func init() {
	msqlite.MustRegisterFunction("regexp", &msqlite.FunctionImpl{
		NArgs:         2,
		Deterministic: true,
		Scalar: func(ctx *msqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			if args[0] == nil || args[1] == nil {
				return nil, nil
			}
			pattern, ok := args[0].(string)
			if !ok {
				return nil, fmt.Errorf("regexp: pattern must be a string")
			}
			value, ok := args[1].(string)
			if !ok {
				return nil, fmt.Errorf("regexp: value must be a string")
			}
			matched, err := regexp.MatchString(pattern, value)
			if err != nil {
				return nil, fmt.Errorf("regexp: %w", err)
			}
			if matched {
				return int64(1), nil
			}
			return int64(0), nil
		},
	})
}

// openDB opens a database. It is sql.Open, a seam so a test can reach
// the arm where opening fails (design/TEST-SEAMS.10.md).
var openDB = sql.Open

// Store is a SQLite database held in memory, with the record type each
// stored table was stored under. The zero Store is an empty store ready
// to use; it opens its database on first use.
type Store struct {
	mu     sync.Mutex
	db     *sql.DB                        // nil until first use
	conn   *sql.Conn                      // the database's one connection, held from first use
	closed bool                           // set by Close
	tables map[string]core.RecordTypeInfo // the record type per stored table
	seq    int                            // the last temporary table's number
}

// NewStore returns a new, empty store. It opens nothing: the store opens
// its database when it is first given a table or a query.
func NewStore() *Store { return new(Store) }

// available reports whether this build can open a database: always.
func available() bool { return true }

// open answers the connection to the store's database, opening the
// database on first use, and ErrClosed once the store is closed. The
// caller holds s.mu.
func (s *Store) open() (*sql.Conn, error) {
	if s.closed {
		return nil, ErrClosed
	}
	if s.conn != nil {
		return s.conn, nil
	}
	db, err := openDB("sqlite", ":memory:")
	if err != nil {
		return nil, fmt.Errorf("sqlite: %w", err)
	}
	// Each connection to ":memory:" is a database of its own, so the
	// store's database is one connection, which the store holds from
	// first use: a second would hold none of the store's tables.
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(context.Background())
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite: %w", err)
	}
	// No database may be attached to the store's. ATTACH names a file
	// and opens it, creating it if need be, and VACUUM writes through a
	// database it attaches, so either would reach the file system past
	// the run's file operations. The limit holds for this connection
	// alone, which is the other reason the store keeps it.
	if _, err := msqlite.Limit(conn, sqlite3.SQLITE_LIMIT_ATTACHED, 0); err != nil {
		_ = conn.Close()
		_ = db.Close()
		return nil, fmt.Errorf("sqlite: %w", err)
	}
	s.db, s.conn = db, conn
	// The database holds a goroutine of database/sql's until it is
	// closed. A host that drops its registry without closing the store
	// leaves the database to be closed when the store is collected.
	runtime.AddCleanup(s, closeDB, opened{db, conn})
	return conn, nil
}

// opened is a store's database and the connection the store holds.
type opened struct {
	db   *sql.DB
	conn *sql.Conn
}

// closeDB closes the database of a store nothing holds any more.
func closeDB(o opened) {
	_ = o.conn.Close()
	_ = o.db.Close()
}

// Close closes the store's database and forgets its tables. A closed
// store holds no table, and answers ErrClosed to every table it is given
// and every query; Close again answers nil.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.tables = nil
	if s.conn == nil {
		return nil
	}
	// The connection goes back to the database, which closes it: a
	// database's Close leaves open a connection that is held.
	_ = s.conn.Close() // fails only for a connection closed already, and Close runs this once
	return s.db.Close()
}

// StoreTable stores td under name: it drops a table of that name, then
// creates one with a column for each of td's fields, typed for the
// parent of the field's type (the package comment's known defect), and
// inserts td's rows. A row that is not a map is
// skipped, and a field a row lacks is NULL. A table with no fields is
// not stored.
func (s *Store) StoreTable(name string, td core.TableData) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	columns := td.Record.Fields.Keys()
	if len(columns) == 0 {
		return nil
	}
	conn, err := s.open()
	if err != nil {
		return err
	}
	ctx := context.Background()

	// Drop the table it replaces, if there is one.
	_, _ = conn.ExecContext(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", QuoteIdent(name)))

	// Create the table, a typed column per field.
	colDefs := make([]string, len(columns))
	colTypes := make([]*core.Type, len(columns))
	for i, col := range columns {
		fieldVal, _ := td.Record.Fields.Get(col)
		colTypes[i] = fieldVal.Parent()
		colDefs[i] = QuoteIdent(col) + " " + columnType(fieldVal.Parent())
	}
	createSQL := fmt.Sprintf("CREATE TABLE %s (%s)", QuoteIdent(name), strings.Join(colDefs, ", "))
	if _, err := conn.ExecContext(ctx, createSQL); err != nil {
		return fmt.Errorf("sqlite create: %w", err)
	}

	// Insert the rows, each value as its column's type takes it.
	if len(td.Rows) > 0 {
		insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
			QuoteIdent(name), joinQuoted(columns), placeholders(len(columns)))

		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("sqlite begin: %w", err)
		}
		stmt, err := tx.Prepare(insertSQL)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("sqlite prepare: %w", err)
		}
		defer stmt.Close()

		for _, row := range td.Rows {
			m, err := core.AsMutableMap(row)
			if err != nil {
				continue
			}
			vals := make([]any, len(columns))
			for i, col := range columns {
				if v, exists := m.Get(col); exists {
					vals[i] = sqlParam(v, colTypes[i])
				}
			}
			if _, err := stmt.Exec(vals...); err != nil {
				tx.Rollback()
				return fmt.Errorf("sqlite insert: %w", err)
			}
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("sqlite commit: %w", err)
		}
	}

	if s.tables == nil {
		s.tables = make(map[string]core.RecordTypeInfo)
	}
	s.tables[name] = td.Record
	return nil
}

// StoreTempTable stores td under a name of the store's choosing, which it
// answers: "_tmp_" and a number no earlier temporary table had. The query
// words store a table that is not in the store this way to query it.
func (s *Store) StoreTempTable(td core.TableData) (string, error) {
	s.mu.Lock()
	s.seq++
	name := fmt.Sprintf("_tmp_%d", s.seq)
	s.mu.Unlock()
	return name, s.StoreTable(name, td)
}

// Query runs querySQL and answers its rows as a table. A column reads
// back by schema's field of the same name, as the parent of the field's
// type (the package comment's known defect); a column schema does not
// name, or every column when schema is nil, reads back as a String.
//
// The store runs the SQL it is given as written, every statement of it:
// a host builds it from names it quotes and values it binds or quotes,
// never from a program's text. It refuses only what would reach past the
// store's own database: a statement that attaches a database (ATTACH,
// VACUUM) fails.
func (s *Store) Query(querySQL string, schema *core.RecordTypeInfo) (core.TableData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	conn, err := s.open()
	if err != nil {
		return core.TableData{}, err
	}
	rows, err := conn.QueryContext(context.Background(), querySQL)
	if err != nil {
		return core.TableData{}, fmt.Errorf("sqlite query: %w", err)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil { //covergate:allow rows.Columns fails only on closed rows, and these were opened just above and are closed only by the deferred Close
		return core.TableData{}, fmt.Errorf("sqlite columns: %w", err)
	}

	// The type each column reads back as.
	colTypes := make([]*core.Type, len(cols))
	for i, col := range cols {
		colTypes[i] = core.TString
		if schema != nil {
			if fieldVal, ok := schema.Fields.Get(col); ok {
				colTypes[i] = fieldVal.Parent()
			}
		}
	}

	fields := core.NewOrderedMap()
	for i, col := range cols {
		fields.Set(col, core.NewTypeLiteral(colTypes[i]))
	}
	record := core.RecordTypeInfo{Fields: fields}

	// Scan into interfaces, to have the values as the driver has them.
	var resultRows []core.Value
	scanDest := make([]any, len(cols))
	for i := range scanDest {
		scanDest[i] = new(any)
	}
	for rows.Next() {
		if err := rows.Scan(scanDest...); err != nil { //covergate:allow scanning into *any accepts every value the driver answers, so Scan fails only on a column count that differs from the destinations', and both are len(cols)
			return core.TableData{}, fmt.Errorf("sqlite scan: %w", err)
		}
		om := core.NewOrderedMap()
		for i, col := range cols {
			om.Set(col, boruValue(*(scanDest[i].(*any)), colTypes[i]))
		}
		resultRows = append(resultRows, core.NewMap(om))
	}
	if err := rows.Err(); err != nil {
		return core.TableData{}, fmt.Errorf("sqlite rows: %w", err)
	}

	return core.TableData{Record: record, Rows: resultRows}, nil
}

// HasTable reports whether the store holds a table of that name. It asks
// the store's record of what it stored, so it opens nothing.
func (s *Store) HasTable(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.tables[name]
	return ok
}

// DropTable removes the table of that name from the store, if it holds
// one.
func (s *Store) DropTable(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		_, _ = s.conn.ExecContext(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s", QuoteIdent(name)))
	}
	delete(s.tables, name)
}

// sqlParam converts v to the value a parameter binds for a column of
// type colType: an Integer, or a String that parses as one, for an
// INTEGER column; a number for a REAL one; 1 or 0 for a Boolean one; and
// otherwise the value's text. None binds NULL.
func sqlParam(v core.Value, colType *core.Type) any {
	if v.Parent().Equal(core.TNone) {
		return nil
	}

	switch {
	case colType.ConformsTo(core.TInteger):
		if v.Parent().ConformsTo(core.TInteger) {
			n, _ := core.AsInteger(v)
			return n
		}
		if v.Parent().ConformsTo(core.TString) {
			str, _ := core.AsString(v)
			if n, err := strconv.ParseInt(str, 10, 64); err == nil {
				return n
			}
		}
		if v.Parent().ConformsTo(core.TBoolean) {
			b, _ := core.AsBoolean(v)
			if b {
				return int64(1)
			}
			return int64(0)
		}
		return core.ValToString(v)

	case colType.ConformsTo(core.TNumber):
		if v.Parent().ConformsTo(core.TFloat) {
			f, _ := core.AsFloat(v)
			return f
		}
		if v.Parent().ConformsTo(core.TInteger) {
			n, _ := core.AsInteger(v)
			return float64(n)
		}
		if v.Parent().ConformsTo(core.TString) {
			str, _ := core.AsString(v)
			if f, err := strconv.ParseFloat(str, 64); err == nil {
				return f
			}
		}
		return core.ValToString(v)

	case colType.ConformsTo(core.TBoolean):
		if v.Parent().ConformsTo(core.TBoolean) {
			b, _ := core.AsBoolean(v)
			if b {
				return int64(1)
			}
			return int64(0)
		}
		if v.Parent().ConformsTo(core.TString) {
			str, _ := core.AsString(v)
			if str == "true" {
				return int64(1)
			}
			return int64(0)
		}
		return core.ValToString(v)

	default:
		if v.Parent().ConformsTo(core.TString) {
			str, _ := core.AsString(v)
			return str
		}
		return core.ValToString(v)
	}
}

// boruValue converts a value the driver answered to a value of the
// column's type. NULL is None.
func boruValue(raw any, colType *core.Type) core.Value {
	if raw == nil {
		return core.NewValueRaw(core.TNone, nil)
	}

	switch {
	case colType.ConformsTo(core.TInteger):
		return core.NewInteger(toInt64(raw))
	case colType.ConformsTo(core.TNumber):
		return core.NewFloat(toFloat64(raw))
	case colType.ConformsTo(core.TBoolean):
		return core.NewBoolean(toInt64(raw) != 0)
	default:
		return core.NewString(toString(raw))
	}
}

// toInt64 converts a scanned value to an int64.
func toInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	case []byte:
		n, _ := strconv.ParseInt(string(x), 10, 64)
		return n
	default:
		return 0
	}
}

// toFloat64 converts a scanned value to a float64.
func toFloat64(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	case []byte:
		f, _ := strconv.ParseFloat(string(x), 64)
		return f
	default:
		return 0
	}
}

// toString converts a scanned value to a string.
func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", v)
	}
}
