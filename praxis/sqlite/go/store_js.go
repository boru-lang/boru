//go:build js

package sqlite

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall/js"

	core "github.com/boru-lang/boru/core/go"
)

// Store is a SQLite database held in memory, with the record type each
// stored table was stored under. In a browser the database is sql.js's.
// The zero Store is an empty store ready to use; it opens its database
// on first use.
type Store struct {
	mu     sync.Mutex
	db     js.Value // undefined until first use
	closed bool     // set by Close
	tables map[string]core.RecordTypeInfo
	seq    int
}

// NewStore returns a new, empty store. It opens nothing: the store opens
// its database when it is first given a table or a query.
func NewStore() *Store { return new(Store) }

// sqlJS answers the sql.js module the page loaded before the program
// started, as window.__sqlJS, or undefined.
func sqlJS() js.Value { return js.Global().Get("__sqlJS") }

// available reports whether this build can open a database: whether the
// page loaded sql.js.
func available() bool {
	m := sqlJS()
	return !m.IsUndefined() && !m.IsNull()
}

// regexpFn is the SQL function regexp(pattern, value) every database
// gets, as the native build registers it. It is made once: a js.Func
// lives until it is released.
var regexpFn = sync.OnceValue(func() js.Func {
	return js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) < 2 || args[0].IsNull() || args[1].IsNull() {
			return nil
		}
		re := js.Global().Get("RegExp").New(args[0].String())
		if re.Call("test", args[1].String()).Bool() {
			return 1
		}
		return 0
	})
})

// open answers the store's database, opening it on first use, and
// ErrClosed once the store is closed. The caller holds s.mu.
func (s *Store) open() (js.Value, error) {
	if s.closed {
		return js.Value{}, ErrClosed
	}
	if !s.db.IsUndefined() {
		return s.db, nil
	}
	if !available() {
		return js.Value{}, errors.New("sqlite: the page has not loaded sql.js")
	}
	db := sqlJS().Get("Database").New()
	db.Call("create_function", "regexp", regexpFn())
	s.db = db
	return db, nil
}

// Close closes the store's database and forgets its tables. A closed
// store holds no table, and answers ErrClosed to every table it is given
// and every query; Close again answers nil.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.tables = nil
	if !s.db.IsUndefined() {
		s.db.Call("close")
		s.db = js.Undefined()
	}
	return nil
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
	db, err := s.open()
	if err != nil {
		return err
	}

	db.Call("run", fmt.Sprintf("DROP TABLE IF EXISTS %s", QuoteIdent(name)))

	colDefs := make([]string, len(columns))
	colTypes := make([]*core.Type, len(columns))
	for i, col := range columns {
		fieldVal, _ := td.Record.Fields.Get(col)
		colTypes[i] = fieldVal.Parent()
		colDefs[i] = QuoteIdent(col) + " " + columnType(fieldVal.Parent())
	}
	db.Call("run", fmt.Sprintf("CREATE TABLE %s (%s)", QuoteIdent(name), strings.Join(colDefs, ", ")))

	if len(td.Rows) > 0 {
		insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
			QuoteIdent(name), joinQuoted(columns), placeholders(len(columns)))
		for _, row := range td.Rows {
			m, err := core.AsMutableMap(row)
			if err != nil {
				continue
			}
			params := js.Global().Get("Array").New(len(columns))
			for i, col := range columns {
				if v, exists := m.Get(col); exists {
					params.SetIndex(i, jsParam(v, colTypes[i]))
				} else {
					params.SetIndex(i, js.Null())
				}
			}
			db.Call("run", insertSQL, params)
		}
	}

	if s.tables == nil {
		s.tables = make(map[string]core.RecordTypeInfo)
	}
	s.tables[name] = td.Record
	return nil
}

// StoreTempTable stores td under a name of the store's choosing, which it
// answers: "_tmp_" and a number no earlier temporary table had.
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
func (s *Store) Query(querySQL string, schema *core.RecordTypeInfo) (core.TableData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	db, err := s.open()
	if err != nil {
		return core.TableData{}, err
	}
	results := db.Call("exec", querySQL)
	if results.Length() == 0 {
		// No rows: sql.js answers no result set, so the columns are the
		// schema's.
		fields := core.NewOrderedMap()
		if schema != nil {
			for _, k := range schema.Fields.Keys() {
				v, _ := schema.Fields.Get(k)
				fields.Set(k, v)
			}
		}
		return core.TableData{Record: core.RecordTypeInfo{Fields: fields}}, nil
	}

	result := results.Index(0)
	jsCols := result.Get("columns")
	jsVals := result.Get("values")
	numCols := jsCols.Length()

	cols := make([]string, numCols)
	colTypes := make([]*core.Type, numCols)
	for i := 0; i < numCols; i++ {
		cols[i] = jsCols.Index(i).String()
		colTypes[i] = core.TString
		if schema != nil {
			if fieldVal, ok := schema.Fields.Get(cols[i]); ok {
				colTypes[i] = fieldVal.Parent()
			}
		}
	}

	fields := core.NewOrderedMap()
	for i, col := range cols {
		fields.Set(col, core.NewTypeLiteral(colTypes[i]))
	}
	record := core.RecordTypeInfo{Fields: fields}

	numRows := jsVals.Length()
	resultRows := make([]core.Value, 0, numRows)
	for r := 0; r < numRows; r++ {
		jsRow := jsVals.Index(r)
		om := core.NewOrderedMap()
		for i, col := range cols {
			om.Set(col, jsBoruValue(jsRow.Index(i), colTypes[i]))
		}
		resultRows = append(resultRows, core.NewMap(om))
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
	if !s.db.IsUndefined() {
		s.db.Call("run", fmt.Sprintf("DROP TABLE IF EXISTS %s", QuoteIdent(name)))
	}
	delete(s.tables, name)
}

// jsParam converts v to the value a parameter binds for a column of type
// colType, as the native build's sqlParam does. None binds null.
func jsParam(v core.Value, colType *core.Type) any {
	if v.Parent().Equal(core.TNone) {
		return js.Null()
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
				return 1
			}
			return 0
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
				return 1
			}
			return 0
		}
		if v.Parent().ConformsTo(core.TString) {
			str, _ := core.AsString(v)
			if str == "true" {
				return 1
			}
			return 0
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

// jsBoruValue converts a value sql.js answered to a value of the
// column's type. null is None.
func jsBoruValue(v js.Value, colType *core.Type) core.Value {
	if v.IsNull() || v.IsUndefined() {
		return core.NewValueRaw(core.TNone, nil)
	}
	switch {
	case colType.ConformsTo(core.TInteger):
		return core.NewInteger(int64(v.Float()))
	case colType.ConformsTo(core.TNumber):
		return core.NewFloat(v.Float())
	case colType.ConformsTo(core.TBoolean):
		return core.NewBoolean(v.Float() != 0)
	default:
		return core.NewString(v.String())
	}
}
