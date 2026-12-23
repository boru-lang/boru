package query

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
)

// JoinClause represents a single JOIN in a query.
type JoinClause struct {
	Type      string // "JOIN", "LEFT JOIN", "CROSS JOIN"
	Table     string // table name in the store
	Alias     string // optional alias
	On        string // ON condition (raw SQL)
	UsingCols string // USING(col1, col2) clause
}

// SetOp represents a set operation combining two queries.
type SetOp struct {
	Op    string       // "UNION", "UNION ALL", "INTERSECT", "EXCEPT"
	Right QueryBuilder // the right-hand query
}

// QueryBuilder accumulates SQL clauses for deferred query execution.
// Instead of running a separate SQL query for each pipeline word
// (where, order, limit), the QueryBuilder collects all clauses and
// executes a single combined query when materialized.
type QueryBuilder struct {
	Source    core.TableData // the source table data (valid only when HasSource)
	HasSource bool           // true once `from` has set the source table
	Cols      []columnSpec   // projected columns (nil = SELECT *)
	Registry  *core.Registry // needed for SQLite access during materialization
	Where     string         // WHERE condition (without keyword)
	OrderBy   string         // ORDER BY clause (without keyword)
	Limit     int            // -1 = no limit
	Offset    int            // -1 = no offset
	Distinct  bool           // true for SELECT DISTINCT
	GroupBy   string         // GROUP BY clause (without keyword)
	Having    string         // HAVING clause (without keyword)
	Joins     []JoinClause
	Alias     string // table alias for the FROM source
	SetOps    []SetOp
}

// NewQueryBuilder creates a QueryBuilder from a table data source.
func NewQueryBuilder(r *core.Registry, td core.TableData) QueryBuilder {
	return QueryBuilder{
		Source:    td,
		HasSource: true,
		Registry:  r,
		Limit:     -1,
		Offset:    -1,
	}
}

// newSelectBuilder seeds a sourceless QueryBuilder from a `select`
// projection. `from` fills in the source later; materialization errors
// if it never does. cols == nil means SELECT *.
func newSelectBuilder(r *core.Registry, cols []columnSpec) QueryBuilder {
	return QueryBuilder{
		Cols:     cols,
		Registry: r,
		Limit:    -1,
		Offset:   -1,
	}
}

// buildSQL constructs the full SQL query string. A set operation's
// right-hand side is a query of its own, which may carry set operations in
// turn, and a program can nest them as deep as it runs (`def q (t union
// q)` in a loop): the walk down them counts its depth (walk.go) and
// stops whole at the bound — the text is "" then — and the materialization
// that asked refuses.
func (qb *QueryBuilder) buildSQL(w *valueWalk, tableName string, colSQL string) string {
	var buf strings.Builder
	qb.writeSQL(&buf, w, tableName, colSQL)
	if w.Over() {
		return ""
	}
	return buf.String()
}

// writeSQL writes the query's SQL to buf, each right-hand side in its place
// (one buffer for the whole, so a query nested n deep writes its text once,
// not once per level above it).
func (qb *QueryBuilder) writeSQL(buf *strings.Builder, w *valueWalk, tableName string, colSQL string) {
	buf.WriteString("SELECT ")
	if qb.Distinct {
		buf.WriteString("DISTINCT ")
	}
	buf.WriteString(colSQL)
	buf.WriteString(" FROM ")
	buf.WriteString(sqlite.QuoteIdent(tableName))
	if qb.Alias != "" {
		buf.WriteString(" AS ")
		buf.WriteString(sqlite.QuoteIdent(qb.Alias))
	}
	for _, j := range qb.Joins {
		buf.WriteString(" ")
		buf.WriteString(j.Type)
		buf.WriteString(" ")
		buf.WriteString(sqlite.QuoteIdent(j.Table))
		if j.Alias != "" {
			buf.WriteString(" AS ")
			buf.WriteString(sqlite.QuoteIdent(j.Alias))
		}
		if j.On != "" {
			buf.WriteString(" ON ")
			buf.WriteString(j.On)
		}
		if j.UsingCols != "" {
			buf.WriteString(" USING(")
			buf.WriteString(j.UsingCols)
			buf.WriteString(")")
		}
	}
	if qb.Where != "" {
		buf.WriteString(" WHERE ")
		buf.WriteString(qb.Where)
	}
	if qb.GroupBy != "" {
		buf.WriteString(" GROUP BY ")
		buf.WriteString(qb.GroupBy)
	}
	if qb.Having != "" {
		buf.WriteString(" HAVING ")
		buf.WriteString(qb.Having)
	}

	// Set operations (UNION, INTERSECT, EXCEPT) are appended after the
	// first SELECT but before ORDER BY / LIMIT which apply to the combined result.
	for _, so := range qb.SetOps {
		if !w.Enter() {
			return
		}
		buf.WriteString(" ")
		buf.WriteString(so.Op)
		buf.WriteString(" ")
		// Write the right-hand SELECT. It uses its own source table.
		rightTable := so.Right.Source.TableName
		if !so.Right.Source.SQLite {
			rightTable = "" // will be resolved during materialize
		}
		so.Right.writeSQL(buf, w, rightTable, "*")
		w.Leave()
		if w.Over() {
			return
		}
	}

	if qb.OrderBy != "" {
		buf.WriteString(" ORDER BY ")
		buf.WriteString(qb.OrderBy)
	}
	if qb.Limit >= 0 {
		fmt.Fprintf(buf, " LIMIT %d", qb.Limit)
	} else if qb.Offset >= 0 {
		// SQLite has no bare OFFSET clause — an offset without a limit
		// must ride on the unlimited LIMIT -1.
		buf.WriteString(" LIMIT -1")
	}
	if qb.Offset >= 0 {
		fmt.Fprintf(buf, " OFFSET %d", qb.Offset)
	}
}

// ensureSource loads the source table into SQLite if needed.
// Returns the table name to use and whether a temp table was created.
func (qb *QueryBuilder) ensureSource() (string, bool, error) {
	if qb.Source.SQLite {
		return qb.Source.TableName, false, nil
	}
	r := qb.Registry
	if sqlite.HostStore(r) == nil {
		return "", false, fmt.Errorf("SQLite store not initialized")
	}
	tmpName, err := sqlite.HostStore(r).StoreTempTable(qb.Source)
	if err != nil {
		return "", false, err
	}
	return tmpName, true, nil
}

// ensureJoinSources ensures all joined tables are in SQLite.
// Returns a list of temp table names that should be cleaned up.
func (qb *QueryBuilder) ensureJoinSources() ([]string, error) {
	var tmpNames []string
	for i := range qb.Joins {
		j := &qb.Joins[i]
		if sqlite.HostStore(qb.Registry).HasTable(j.Table) {
			continue
		}
		// Look up the table in the context store and load it.
		val, ok := core.ContextStoreLookup(qb.Registry, j.Table)
		if !ok {
			return tmpNames, fmt.Errorf("join: unknown table %q", j.Table)
		}
		td, ok := val.Data().(core.TableData)
		if !ok {
			return tmpNames, fmt.Errorf("join: %q has no table data", j.Table)
		}
		if td.SQLite {
			j.Table = td.TableName
		} else {
			tmpName, err := sqlite.HostStore(qb.Registry).StoreTempTable(td)
			if err != nil {
				return tmpNames, err
			}
			j.Table = tmpName
			tmpNames = append(tmpNames, tmpName)
		}
	}
	return tmpNames, nil
}

// mergedSchema returns a combined schema from the source and all joined tables.
func (qb *QueryBuilder) mergedSchema() core.RecordTypeInfo {
	fields := core.NewOrderedMap()
	// Add source fields.
	for _, k := range qb.Source.Record.Fields.Keys() {
		v, _ := qb.Source.Record.Fields.Get(k)
		fields.Set(k, v)
	}
	// Add joined table fields.
	for _, j := range qb.Joins {
		val, ok := core.ContextStoreLookup(qb.Registry, j.Table)
		if !ok {
			// Try the original name if it was remapped to a temp table.
			continue
		}
		td, ok := val.Data().(core.TableData)
		if !ok {
			continue
		}
		for _, k := range td.Record.Fields.Keys() {
			if _, exists := fields.Get(k); !exists {
				v, _ := td.Record.Fields.Get(k)
				fields.Set(k, v)
			}
		}
	}
	return core.RecordTypeInfo{Fields: fields}
}

// materializeAll executes the accumulated query with `SELECT *` and
// returns the result as TableData. It is the raw (pointer-receiver)
// engine path; the public value-receiver Materialize (which satisfies
// core.Materializer and handles the FROM-required check + column
// projection) delegates here for the no-projection case.
func (qb *QueryBuilder) materializeAll() (core.TableData, error) {
	tableName, ownsTmp, err := qb.ensureSource()
	if err != nil {
		return core.TableData{}, err
	}
	if ownsTmp {
		defer sqlite.HostStore(qb.Registry).DropTable(tableName)
	}

	joinTmps, err := qb.ensureJoinSources()
	if err != nil {
		return core.TableData{}, err
	}
	for _, t := range joinTmps {
		defer sqlite.HostStore(qb.Registry).DropTable(t)
	}

	// Ensure set-op right-hand sources are in SQLite.
	setOpTmps, err := qb.ensureSetOpSources()
	if err != nil {
		return core.TableData{}, err
	}
	for _, t := range setOpTmps {
		defer sqlite.HostStore(qb.Registry).DropTable(t)
	}

	schema := qb.mergedSchema()
	var w valueWalk
	query := qb.buildSQL(&w, tableName, "*")
	if err := w.refused("query"); err != nil {
		return core.TableData{}, err
	}
	result, err := sqlite.HostStore(qb.Registry).Query(query, &schema)
	if err != nil {
		return core.TableData{}, err
	}
	return result, nil
}

// MaterializeWithColumns executes with specific column selection.
func (qb *QueryBuilder) MaterializeWithColumns(cols []columnSpec) (core.TableData, error) {
	tableName, ownsTmp, err := qb.ensureSource()
	if err != nil {
		return core.TableData{}, err
	}
	if ownsTmp {
		defer sqlite.HostStore(qb.Registry).DropTable(tableName)
	}

	joinTmps, err := qb.ensureJoinSources()
	if err != nil {
		return core.TableData{}, err
	}
	for _, t := range joinTmps {
		defer sqlite.HostStore(qb.Registry).DropTable(t)
	}

	setOpTmps, err := qb.ensureSetOpSources()
	if err != nil {
		return core.TableData{}, err
	}
	for _, t := range setOpTmps {
		defer sqlite.HostStore(qb.Registry).DropTable(t)
	}

	var colSQL string
	if cols == nil {
		colSQL = "*"
	} else {
		parts := make([]string, len(cols))
		for i, c := range cols {
			if c.Raw != "" {
				// Raw SQL expression (aggregate, cast, etc.)
				if c.Alias != "" {
					parts[i] = c.Raw + " AS " + sqlite.QuoteIdent(c.Alias)
				} else {
					parts[i] = c.Raw
				}
			} else if c.Alias != "" {
				parts[i] = sqlite.QuoteIdent(c.Name) + " AS " + sqlite.QuoteIdent(c.Alias)
			} else {
				parts[i] = sqlite.QuoteIdent(c.Name)
			}
		}
		colSQL = strings.Join(parts, ", ")
	}

	// The record each result column reads back by.
	merged := qb.mergedSchema()
	resultSchema := &merged
	if cols != nil {
		projected := projectedRecord(cols, merged)
		resultSchema = &projected
	}

	var w valueWalk
	query := qb.buildSQL(&w, tableName, colSQL)
	if err := w.refused("query"); err != nil {
		return core.TableData{}, err
	}
	result, err := sqlite.HostStore(qb.Registry).Query(query, resultSchema)
	if err != nil {
		return core.TableData{}, err
	}
	return result, nil
}

// ensureSetOpSources ensures all set-op right-hand sources are in SQLite.
func (qb *QueryBuilder) ensureSetOpSources() ([]string, error) {
	var tmpNames []string
	for i := range qb.SetOps {
		so := &qb.SetOps[i]
		if so.Right.Source.SQLite {
			continue
		}
		tmpName, err := sqlite.HostStore(qb.Registry).StoreTempTable(so.Right.Source)
		if err != nil {
			return tmpNames, err
		}
		so.Right.Source.SQLite = true
		so.Right.Source.TableName = tmpName
		tmpNames = append(tmpNames, tmpName)
	}
	return tmpNames, nil
}

// The query DSL words are words.go's, and the module exports them
// (module.go); the helpers that parse a clause and run the query are this
// file's. Aggregate
// functions (count, sum, avg, min, max) and CAST are handled
// directly in parseColumnSpec when they appear as the first element
// of a sub-list in the column spec, e.g.:
//   select [[count name cnt]] from people
//   select [[cast age integer]] from people

// clone returns a deep-enough copy of the QueryBuilder so that
// mutating one pipeline stage does not alias the slice backing arrays
// of an upstream builder. Scalar clause fields copy by value; the
// Joins and SetOps slices are duplicated.
func (qb QueryBuilder) clone() QueryBuilder {
	cp := qb
	if qb.Joins != nil {
		cp.Joins = append([]JoinClause(nil), qb.Joins...)
	}
	if qb.SetOps != nil {
		cp.SetOps = append([]SetOp(nil), qb.SetOps...)
	}
	return cp
}

// toQueryBuilder coerces a pipeline value into a QueryBuilder. It
// accepts a lazy query (the MaterializerPayload wrapper produced by
// wrapQB), cloned so upstream stages are not mutated, or a bare
// TableData source.
func toQueryBuilder(r *core.Registry, v core.Value) (QueryBuilder, error) {
	if qb, ok := unwrapQB(v); ok {
		return qb.clone(), nil
	}
	if td, ok := v.Data().(core.TableData); ok {
		return NewQueryBuilder(r, td), nil
	}
	return QueryBuilder{}, fmt.Errorf("argument is not a table or query")
}

// wrapQB wraps a QueryBuilder as a LAZY table Value. The builder rides
// in a MaterializerPayload under the TList tag: it satisfies the kernel
// Materializer interface (Materialize / SourceRecord), so the engine
// auto-runs the query only when rows or schema are actually needed
// (printing, iteration, AsList). No terminal word is required.
func wrapQB(qb QueryBuilder) core.Value {
	return core.NewValueRaw(core.TList, core.MaterializerPayload{M: qb})
}

// Materialize runs the accumulated query and returns concrete rows.
// Implements core.Materializer (value receiver so it satisfies the
// interface when stored by value in MaterializerPayload). A query with
// no FROM table — a `select` that was never given a `from` — errors
// here rather than silently producing nothing.
func (qb QueryBuilder) Materialize() (core.TableData, error) {
	if !qb.HasSource {
		return core.TableData{}, fmt.Errorf("select: query has no FROM table")
	}
	local := qb
	if local.Cols == nil {
		return local.materializeAll()
	}
	return local.MaterializeWithColumns(local.Cols)
}

// SourceRecord returns the query's result schema without running it.
// Implements core.Materializer. Cheap: derived from the source/join
// schema (and projected columns when present), no SQLite hit.
func (qb QueryBuilder) SourceRecord() core.RecordTypeInfo {
	if !qb.HasSource {
		return core.RecordTypeInfo{Fields: core.NewOrderedMap()}
	}
	local := qb
	merged := local.mergedSchema()
	if local.Cols == nil {
		return merged
	}
	return projectedRecord(local.Cols, merged)
}

// projectedRecord answers the record of a query's answer when it
// selects cols: each column under its output name, its alias or else
// the name it selects, with the field it reads back by (resultField).
// merged is the schema of the query's tables. A query's rows and the
// record SourceRecord answers without running it are typed alike.
func projectedRecord(cols []columnSpec, merged core.RecordTypeInfo) core.RecordTypeInfo {
	fields := core.NewOrderedMap()
	for _, c := range cols {
		name := c.Name
		if c.Alias != "" {
			name = c.Alias
		}
		fields.Set(name, resultField(c, merged))
	}
	return core.RecordTypeInfo{Fields: fields}
}

// resultField answers the field the answer's record gives column c: the
// type c's spec fixes (a cast's), an aggregate's (aggregateField), or
// else the field of the column c names (mergedField).
func resultField(c columnSpec, merged core.RecordTypeInfo) core.Value {
	switch {
	case c.ResultType != nil:
		return core.NewTypeLiteral(c.ResultType)
	case c.Agg != "":
		return aggregateField(c.Agg, c.Source, merged)
	}
	return mergedField(c.Name, merged)
}

// mergedField answers the field merged gives the column name; a column
// merged does not name reads back as a String.
func mergedField(name string, merged core.RecordTypeInfo) core.Value {
	if v, ok := merged.Fields.Get(name); ok {
		return v
	}
	return core.NewTypeLiteral(core.TString)
}

// aggregateField answers the field an aggregate's answer reads back by,
// the type SQLite answers it in: count an Integer and avg a Float; sum
// an Integer over a column of Integers, or of Booleans, which the store
// keeps as 1 and 0, and a Float over any other; min and max a value of
// their column's own field. The column's type is read as the store reads
// it (sqlite.FieldType). Over no rows, every aggregate but count answers
// NULL, which reads back as none.
func aggregateField(fn, col string, merged core.RecordTypeInfo) core.Value {
	switch fn {
	case "count":
		return core.NewTypeLiteral(core.TInteger)
	case "avg":
		return core.NewTypeLiteral(core.TFloat)
	case "sum":
		t := sqlite.FieldType(mergedField(col, merged))
		if t.ConformsTo(core.TInteger) || t.ConformsTo(core.TBoolean) {
			return core.NewTypeLiteral(core.TInteger)
		}
		return core.NewTypeLiteral(core.TFloat)
	default: // min, max
		return mergedField(col, merged)
	}
}

// resolveParenSubExprs walks a clause list and evaluates any
// parenthesized sub-expressions (scalar subqueries, nested queries) in
// a sub-engine, splicing their results back into the list. Nested
// lists are recursed into, except those that are already TableData or
// QueryBuilder values (subquery results carried as data). Shared by
// the select column list and the where/having condition list.
//
// A clause list is a value, as deep as a program builds it, so the walk
// down its nested lists counts its depth (walk.go): a list nested
// past the bound is refused with word's evaluation_limit, and nothing in
// it runs after the refusal.
func resolveParenSubExprs(r *core.Registry, list core.Value, word string) (core.Value, error) {
	var w valueWalk
	return w.resolveParens(r, list, word)
}

// resolveParensIn is resolveParens a level down: refused past the bound.
func (w *valueWalk) resolveParensIn(r *core.Registry, list core.Value, word string) (core.Value, error) {
	if !w.Enter() {
		return core.Value{}, w.refused(word)
	}
	out, err := w.resolveParens(r, list, word)
	w.Leave()
	return out, err
}

// resolveParens is resolveParenSubExprs at one level of its walk.
func (w *valueWalk) resolveParens(r *core.Registry, list core.Value, word string) (core.Value, error) {
	if !list.Parent().Equal(core.TList) {
		return list, nil
	}
	_lst, err := core.AsList(list)
	if err != nil {
		return list, nil
	}
	elems := _lst.Elems()
	if len(elems) == 0 {
		return list, nil
	}

	// Recurse into nested lists that are not themselves query results.
	work := make([]core.Value, len(elems))
	for i, e := range elems {
		if e.Parent().Equal(core.TList) && !isTableOrQuery(e) {
			resolved, err := w.resolveParensIn(r, e, word)
			if err != nil {
				return core.Value{}, err
			}
			work[i] = resolved
			continue
		}
		work[i] = e
	}

	// Fast path: no paren markers at this level.
	hasParen := false
	for _, e := range work {
		if core.IsOpenParen(&e) {
			hasParen = true
			break
		}
	}
	if !hasParen {
		return core.NewList(work), nil
	}

	// Evaluate each parenthesized group in a sub-engine.
	var out []core.Value
	i := 0
	for i < len(work) {
		if core.IsOpenParen(&work[i]) {
			depth := 1
			j := i + 1
			for j < len(work) && depth > 0 {
				if core.IsOpenParen(&work[j]) {
					depth++
				} else if core.IsCloseParen(&work[j]) {
					depth--
				}
				j++
			}
			if depth != 0 {
				return core.Value{}, fmt.Errorf("unmatched parenthesis in query clause")
			}
			subExpr := work[i+1 : j-1]
			sub := core.New(r)
			evalResult, err := sub.Run(subExpr)
			if err != nil {
				return core.Value{}, fmt.Errorf("query subexpression: %w", err)
			}
			out = append(out, evalResult...)
			i = j
		} else {
			out = append(out, work[i])
			i++
		}
	}

	return core.NewList(out), nil
}

// aggregateFuncs is the set of recognized aggregate function names.
var aggregateFuncs = map[string]bool{
	"count": true,
	"sum":   true,
	"avg":   true,
	"min":   true,
	"max":   true,
}

// columnSpec describes a column selection, with optional alias and raw SQL.
type columnSpec struct {
	Name       string     // column name (empty if Raw is set)
	Alias      string     // empty means no alias
	Raw        string     // raw SQL expression (for aggregates, cast, etc.)
	ResultType *core.Type // the type the column reads back as, when the spec fixes it (a cast's)
	Agg        string     // an aggregate's function, whose type is read from Source's field (aggregateField)
	Source     string     // the column an aggregate reads
}

// parseColumnSpec parses the column list from a select word.
// Supports:
//   - [a, b]                     — plain columns
//   - [[a x] b]                  — column aliasing
//   - [[count name cnt]]         — aggregate with alias: COUNT("name") AS "cnt"
//   - [[count * total]]          — COUNT(*) AS "total"
//   - [[cast age integer]]       — CAST("age" AS INTEGER)
//   - [[cast age integer a]]     — CAST("age" AS INTEGER) AS "a"
func parseColumnSpec(colList core.Value) ([]columnSpec, error) {
	_lst, _ := core.AsList(colList)
	elems := _lst.Elems()
	cols := make([]columnSpec, 0, len(elems))
	for _, e := range elems {
		switch {
		case e.Parent().Equal(core.TAtom):
			_as6, _ := core.AsAtom(e)
			cols = append(cols, columnSpec{Name: _as6})
		case e.Parent().ConformsTo(core.TString):
			_as7, _ := core.AsString(e)
			cols = append(cols, columnSpec{Name: _as7})
		case core.IsWord(&e):
			// A word that appears in the column list without evaluation
			// is treated as a column name OR as an aggregate function name.
			_as8, _ := core.AsWord(&e)
			wname := _as8.Name
			cols = append(cols, columnSpec{Name: wname})
		case e.Parent().Equal(core.TList):
			_lst, _ := core.AsList(e)
			pair := _lst.Elems()
			if len(pair) < 2 {
				return nil, fmt.Errorf("select: column spec list must have at least 2 elements")
			}

			firstName := nameFromValue(pair[0])

			// Check for cast: [cast col type] or [cast col type alias]
			if firstName == "cast" {
				spec, err := parseCastSpec(pair)
				if err != nil {
					return nil, err
				}
				cols = append(cols, spec)
				continue
			}

			// Check for aggregate: [count col alias] or [sum col alias] etc.
			if aggregateFuncs[firstName] {
				spec, err := parseAggregateSpec(firstName, pair[1:])
				if err != nil {
					return nil, err
				}
				cols = append(cols, spec)
				continue
			}

			// Check for scalar subquery: [<TableData/QueryBuilder> alias]
			if isTableOrQuery(pair[0]) {
				scalar, err := resolveScalarValue(pair[0])
				if err != nil {
					return nil, fmt.Errorf("select scalar subquery: %w", err)
				}
				sqlVal, err := valueToSQL(scalar)
				if err != nil {
					return nil, fmt.Errorf("select scalar subquery: %w", err)
				}
				alias := ""
				if len(pair) >= 2 {
					alias = nameFromValue(pair[1])
				}
				cols = append(cols, columnSpec{Raw: sqlVal, Alias: alias})
				continue
			}

			// Standard [name alias] pair
			if len(pair) != 2 {
				return nil, fmt.Errorf("select: column alias must be [name alias], got %d elements", len(pair))
			}
			name := valueToColName(pair[0])
			alias := valueToColName(pair[1])
			if name == "" || alias == "" {
				return nil, fmt.Errorf("select: column alias elements must be atoms, strings, or words")
			}
			cols = append(cols, columnSpec{Name: name, Alias: alias})
		default:
			return nil, fmt.Errorf("select: unsupported column spec type: %s", e.Parent())
		}
	}
	return cols, nil
}

// nameFromValue extracts a name from an atom, string, or word value.
// Unlike valueToColName, this also recognizes unevaluated word values.
func nameFromValue(v core.Value) string {
	if v.Parent().Equal(core.TAtom) {
		_as9, _ := core.AsAtom(v)
		return _as9
	}
	if v.Parent().ConformsTo(core.TString) {
		_as10, _ := core.AsString(v)
		return _as10
	}
	if core.IsWord(&v) {
		_as11, _ := core.AsWord(&v)
		return _as11.Name
	}
	return ""
}

// parseAggregateSpec parses the arguments after the aggregate function name.
// remaining is the elements after the function name, e.g., for [count name cnt]
// remaining = [name, cnt].
func parseAggregateSpec(fnName string, remaining []core.Value) (columnSpec, error) {
	if len(remaining) == 0 || len(remaining) > 2 {
		return columnSpec{}, fmt.Errorf("%s: expected [%s col] or [%s col alias]", fnName, fnName, fnName)
	}

	fn := strings.ToUpper(fnName)
	col := nameFromValue(remaining[0])
	if col == "" {
		return columnSpec{}, fmt.Errorf("%s: expected column name", fnName)
	}

	var raw string
	if col == "*" {
		raw = fn + "(*)"
	} else {
		raw = fn + "(" + sqlite.QuoteIdent(col) + ")"
	}

	alias := strings.ToLower(fn) + "_" + col
	if len(remaining) == 2 {
		alias = nameFromValue(remaining[1])
	}

	return columnSpec{
		Raw:    raw,
		Alias:  alias,
		Agg:    fnName,
		Source: col,
	}, nil
}

// parseCastSpec parses [cast col type] or [cast col type alias] into a columnSpec.
func parseCastSpec(elems []core.Value) (columnSpec, error) {
	if len(elems) < 3 || len(elems) > 4 {
		return columnSpec{}, fmt.Errorf("cast: expected [cast column type] or [cast column type alias]")
	}
	col := valueToColName(elems[1])
	typeName := valueToColName(elems[2])
	if col == "" || typeName == "" {
		return columnSpec{}, fmt.Errorf("cast: column and type must be atoms or strings")
	}

	sqlType, resultType, ok := castType(typeName)
	if !ok {
		return columnSpec{}, fmt.Errorf("cast: unknown type %q (want integer, float, string or boolean)", typeName)
	}
	raw := "CAST(" + sqlite.QuoteIdent(col) + " AS " + sqlType + ")"

	alias := col
	if len(elems) == 4 {
		alias = valueToColName(elems[3])
	}

	return columnSpec{
		Raw:        raw,
		Alias:      alias,
		ResultType: resultType,
	}, nil
}

// castType maps a cast's type name to the SQL type the cast names and
// the type its answer reads back as, and reports false for a name it
// does not know. The SQL type is always one of these few, never the
// name: the name is the program's, and the SQL runs as written
// (NUR564). A cast to boolean is SQLite's cast to INTEGER, read back as
// true for a value that is not 0, so the text 'true' casts to false.
func castType(name string) (string, *core.Type, bool) {
	switch strings.ToLower(name) {
	case "integer", "int":
		return "INTEGER", core.TInteger, true
	case "real", "float", "number", "decimal":
		return "REAL", core.TFloat, true
	case "text", "string":
		return "TEXT", core.TString, true
	case "boolean", "bool":
		return "INTEGER", core.TBoolean, true // SQLite stores booleans as integers
	default:
		return "", nil, false
	}
}

// valueToColName extracts the string content from an atom, string, or word value.
func valueToColName(v core.Value) string {
	if v.Parent().Equal(core.TAtom) {
		_as12, _ := core.AsAtom(v)
		return _as12
	}
	if v.Parent().ConformsTo(core.TString) {
		_as13, _ := core.AsString(v)
		return _as13
	}
	if core.IsWord(&v) {
		_as14, _ := core.AsWord(&v)
		return _as14.Name
	}
	return ""
}

// unwrapQB extracts a QueryBuilder from a Value, accepting both the
// wrapped form (ExtensionPayload{Body: qb} — the post-Step-5 storage
// shape so QueryBuilder satisfies Payload) and the legacy bare form.
// Returns (QueryBuilder{}, false) when v is not a query builder.
func unwrapQB(v core.Value) (QueryBuilder, bool) {
	// Current wrapper: the lazy MaterializerPayload produced by wrapQB.
	if mp, ok := v.Data().(core.MaterializerPayload); ok {
		if qb, ok := mp.M.(QueryBuilder); ok {
			return qb, true
		}
	}
	// Back-compat: the older ExtensionPayload-wrapped form.
	if ep, ok := v.Data().(core.ExtensionPayload); ok {
		if qb, ok := ep.Body.(QueryBuilder); ok {
			return qb, true
		}
	}
	return QueryBuilder{}, false
}

// comparisonOps maps boru comparison word names to SQL operators.
var comparisonOps = map[string]string{
	"eq":     "=",
	"neq":    "!=",
	"lt":     "<",
	"gt":     ">",
	"lte":    "<=",
	"gte":    ">=",
	"like":   "LIKE",
	"glob":   "GLOB",
	"regexp": "REGEXP",
}

// logicalOps maps boru logical word names to SQL connectors.
var logicalOps = map[string]string{
	"and": "AND",
	"or":  "OR",
}

// buildWhereClause translates a condition list into a SQL WHERE clause.
// Supported forms:
//
//	[column op value]                          — standard comparison
//	[column is null]                           — IS NULL
//	[column is not null]                       — IS NOT NULL
//	[column between value1 value2]             — BETWEEN ... AND ...
//	[column not between value1 value2]         — NOT BETWEEN ... AND ...
//	[column in [v1 v2 v3]]                     — IN (v1, v2, v3)
//	[column in (select [col] from table)]      — IN (subquery result)
//	[column not in [v1 v2 v3]]                 — NOT IN (v1, v2, v3)
//	[... and/or ...]                           — logical connectives
//
// A group nests a condition list in a condition list, as deep as a program
// builds it, so the walk down the groups counts its depth (walk.go):
// a list nested past the bound is refused with word's evaluation_limit.
func buildWhereClause(condList core.Value, word string) (string, error) {
	var w valueWalk
	return w.whereClause(condList, word)
}

// whereClauseIn is whereClause a level down: refused past the bound.
func (w *valueWalk) whereClauseIn(condList core.Value, word string) (string, error) {
	if !w.Enter() {
		return "", w.refused(word)
	}
	clause, err := w.whereClause(condList, word)
	w.Leave()
	return clause, err
}

// whereClause is buildWhereClause at one level of its walk.
func (w *valueWalk) whereClause(condList core.Value, word string) (string, error) {
	_lst, _ := core.AsList(condList)
	elems := _lst.Elems()
	if len(elems) == 0 {
		return "1=1", nil
	}

	var parts []string
	i := 0
	for i < len(elems) {
		// --- NOT prefix ---
		// [not col op val ...]  → NOT (col op val)
		// [not [sub-condition]] → NOT (sub-condition)
		firstCol := valueToColName(elems[i])
		if firstCol == "not" {
			i++
			if i >= len(elems) {
				return "", fmt.Errorf("incomplete condition: expected condition after not")
			}
			// If followed by a sub-list, negate the whole group.
			if elems[i].Parent().Equal(core.TList) {
				inner, err := w.whereClauseIn(elems[i], word)
				if err != nil {
					return "", err
				}
				parts = append(parts, "NOT ("+inner+")")
				i++
				// Check for logical connector after the NOT group.
				if i < len(elems) {
					connName := valueToColName(elems[i])
					if sqlConn, ok := logicalOps[connName]; ok {
						parts = append(parts, sqlConn)
						i++
					}
				}
				continue
			}
			// Otherwise, NOT applies to the next single condition.
			// Collect tokens for the single condition: col op val
			// (or col not in [...], col is null, etc.)
			singleCond, consumed, err := parseSingleCondition(elems, i)
			if err != nil {
				return "", err
			}
			parts = append(parts, "NOT ("+singleCond+")")
			i = consumed
			// Check for logical connector.
			if i < len(elems) {
				connName := valueToColName(elems[i])
				if sqlConn, ok := logicalOps[connName]; ok {
					parts = append(parts, sqlConn)
					i++
				}
			}
			continue
		}

		// --- Sub-list (parenthesized group) ---
		// [[col op val or col op val] and ...]  → (...) AND ...
		if elems[i].Parent().Equal(core.TList) {
			inner, err := w.whereClauseIn(elems[i], word)
			if err != nil {
				return "", err
			}
			parts = append(parts, "("+inner+")")
			i++
			// Check for logical connector after the group.
			if i < len(elems) {
				connName := valueToColName(elems[i])
				if sqlConn, ok := logicalOps[connName]; ok {
					parts = append(parts, sqlConn)
					i++
				}
			}
			continue
		}

		// --- Standard condition ---
		singleCond, consumed, err := parseSingleCondition(elems, i)
		if err != nil {
			return "", err
		}
		parts = append(parts, singleCond)
		i = consumed

		// Check for logical connector.
		if i < len(elems) {
			connName := valueToColName(elems[i])
			sqlConn, ok := logicalOps[connName]
			if ok {
				parts = append(parts, sqlConn)
				i++
			}
		}
	}

	return strings.Join(parts, " "), nil
}

// parseSingleCondition parses one condition starting at elems[start].
// Returns the SQL string and the new index after the condition.
func parseSingleCondition(elems []core.Value, start int) (string, int, error) {
	i := start
	col := valueToColName(elems[i])
	if col == "" {
		return "", i, fmt.Errorf("expected column name, got %s", elems[i].Parent())
	}
	i++

	if i >= len(elems) {
		return "", i, fmt.Errorf("incomplete condition after column %q", col)
	}

	opName := valueToColName(elems[i])

	switch opName {
	case "is":
		// is null / is not null
		i++
		if i >= len(elems) {
			return "", i, fmt.Errorf("incomplete condition: expected null or not after is")
		}
		next := valueToColName(elems[i])
		if next == "null" {
			i++
			return fmt.Sprintf("%s IS NULL", sqlite.QuoteIdent(col)), i, nil
		} else if next == "not" {
			i++
			if i >= len(elems) {
				return "", i, fmt.Errorf("incomplete condition: expected null after is not")
			}
			nn := valueToColName(elems[i])
			if nn != "null" {
				return "", i, fmt.Errorf("expected null after is not, got %q", nn)
			}
			i++
			return fmt.Sprintf("%s IS NOT NULL", sqlite.QuoteIdent(col)), i, nil
		} else {
			return "", i, fmt.Errorf("expected null or not after is, got %q", next)
		}

	case "between":
		// between value1 value2
		i++
		if i+1 >= len(elems) {
			return "", i, fmt.Errorf("between requires two values")
		}
		lo, err := valueToSQL(elems[i])
		if err != nil {
			return "", i, err
		}
		i++
		hi, err := valueToSQL(elems[i])
		if err != nil {
			return "", i, err
		}
		i++
		return fmt.Sprintf("%s BETWEEN %s AND %s", sqlite.QuoteIdent(col), lo, hi), i, nil

	case "in":
		// in [v1 v2 v3]
		i++
		if i >= len(elems) {
			return "", i, fmt.Errorf("in requires a value list")
		}
		inSQL, err := buildInList(elems[i])
		if err != nil {
			return "", i, err
		}
		i++
		return fmt.Sprintf("%s IN (%s)", sqlite.QuoteIdent(col), inSQL), i, nil

	case "not":
		// not between / not in
		i++
		if i >= len(elems) {
			return "", i, fmt.Errorf("incomplete condition: expected between or in after not")
		}
		next := valueToColName(elems[i])
		switch next {
		case "between":
			i++
			if i+1 >= len(elems) {
				return "", i, fmt.Errorf("not between requires two values")
			}
			lo, err := valueToSQL(elems[i])
			if err != nil {
				return "", i, err
			}
			i++
			hi, err := valueToSQL(elems[i])
			if err != nil {
				return "", i, err
			}
			i++
			return fmt.Sprintf("%s NOT BETWEEN %s AND %s", sqlite.QuoteIdent(col), lo, hi), i, nil
		case "in":
			i++
			if i >= len(elems) {
				return "", i, fmt.Errorf("not in requires a value list")
			}
			inSQL, err := buildInList(elems[i])
			if err != nil {
				return "", i, err
			}
			i++
			return fmt.Sprintf("%s NOT IN (%s)", sqlite.QuoteIdent(col), inSQL), i, nil
		default:
			return "", i, fmt.Errorf("expected between or in after not, got %q", next)
		}

	default:
		// Standard comparison: op value [collate nocase|binary|rtrim]
		sqlOp, ok := comparisonOps[opName]
		if !ok {
			return "", i, fmt.Errorf("unknown comparison operator %q", opName)
		}
		i++
		if i >= len(elems) {
			return "", i, fmt.Errorf("incomplete condition: expected value after %q", opName)
		}
		val := elems[i]
		// Handle scalar subquery result (TableData or QueryBuilder).
		val, err := resolveScalarValue(val)
		if err != nil {
			return "", i, fmt.Errorf("where scalar subquery: %w", err)
		}
		sqlVal, err := valueToSQL(val)
		if err != nil {
			return "", i, err
		}
		i++

		// Optional COLLATE modifier.
		collateSuffix := ""
		if i < len(elems) {
			next := valueToColName(elems[i])
			if strings.ToLower(next) == "collate" {
				i++
				if i >= len(elems) {
					return "", i, fmt.Errorf("collate must be followed by nocase, binary, or rtrim")
				}
				cname := strings.ToLower(valueToColName(elems[i]))
				switch cname {
				case "nocase", "binary", "rtrim":
					collateSuffix = " COLLATE " + strings.ToUpper(cname)
					i++
				default:
					return "", i, fmt.Errorf("collate must be followed by nocase, binary, or rtrim, got %q", cname)
				}
			}
		}

		return fmt.Sprintf("%s %s %s%s", sqlite.QuoteIdent(col), sqlOp, sqlVal, collateSuffix), i, nil
	}
}

// buildInList converts a list value to a comma-separated SQL value list.
// If the value is a table result (from a subquery), extracts the first column values.
func buildInList(v core.Value) (string, error) {
	if !v.Parent().Equal(core.TList) {
		// Single value
		sql, err := valueToSQL(v)
		if err != nil {
			return "", err
		}
		return sql, nil
	}

	// Check for subquery result: TableData or QueryBuilder.
	if td, ok := v.Data().(core.TableData); ok {
		return buildInListFromTable(td)
	}
	if qb, ok := unwrapQB(v); ok {
		td, err := qb.Materialize()
		if err != nil {
			return "", fmt.Errorf("in subquery: %w", err)
		}
		return buildInListFromTable(td)
	}

	_lst, _ := core.AsList(v)
	elems := _lst.Elems()
	if len(elems) == 0 {
		return "", fmt.Errorf("empty IN list")
	}
	parts := make([]string, len(elems))
	for i, e := range elems {
		sql, err := valueToSQL(e)
		if err != nil {
			return "", err
		}
		parts[i] = sql
	}
	return strings.Join(parts, ", "), nil
}

// buildInListFromTable extracts the first column values from a TableData
// and returns them as a comma-separated SQL value list for use in IN clauses.
func buildInListFromTable(td core.TableData) (string, error) {
	cols := td.Record.Fields.Keys()
	if len(cols) == 0 {
		return "", fmt.Errorf("in subquery: result has no columns")
	}
	firstCol := cols[0]

	if len(td.Rows) == 0 {
		// Empty subquery result — use a value that matches nothing.
		return "NULL", nil
	}

	parts := make([]string, 0, len(td.Rows))
	for _, row := range td.Rows {
		m, _ := core.AsMap(row)
		val, ok := m.Get(firstCol)
		if !ok {
			continue
		}
		sql, err := valueToSQL(val)
		if err != nil {
			return "", fmt.Errorf("in subquery value: %w", err)
		}
		parts = append(parts, sql)
	}
	if len(parts) == 0 {
		return "NULL", nil
	}
	return strings.Join(parts, ", "), nil
}

// isTableOrQuery returns true if the Value wraps a TableData or QueryBuilder.
func isTableOrQuery(v core.Value) bool {
	if _, ok := v.Data().(core.TableData); ok {
		return true
	}
	if _, ok := unwrapQB(v); ok {
		return true
	}
	return false
}

// scalarFromTable extracts a single scalar value from a TableData that has
// exactly one row. Used for scalar subquery results.
func scalarFromTable(td core.TableData) (core.Value, error) {
	cols := td.Record.Fields.Keys()
	if len(cols) == 0 {
		return core.Value{}, fmt.Errorf("scalar subquery returned no columns")
	}
	if len(td.Rows) == 0 {
		return core.NewTypeLiteral(core.TNone), nil
	}
	if len(td.Rows) > 1 {
		return core.Value{}, fmt.Errorf("scalar subquery returned %d rows, expected 1", len(td.Rows))
	}
	_m, _ := core.AsMap(td.Rows[0])
	val, ok := _m.Get(cols[0])
	if !ok {
		return core.NewTypeLiteral(core.TNone), nil
	}
	return val, nil
}

// resolveScalarValue extracts a scalar value from a Value that may be a
// TableData or QueryBuilder (result of a scalar subquery).
func resolveScalarValue(v core.Value) (core.Value, error) {
	if td, ok := v.Data().(core.TableData); ok {
		return scalarFromTable(td)
	}
	if qb, ok := unwrapQB(v); ok {
		td, err := qb.Materialize()
		if err != nil {
			return core.Value{}, fmt.Errorf("scalar subquery: %w", err)
		}
		return scalarFromTable(td)
	}
	return v, nil
}

// valueToSQL converts a Value to a SQL literal string. A Boolean, and
// the words true and false, are the 1 or 0 the store keeps a Boolean as;
// to match the text 'true' in a column of Strings, a condition names the
// String 'true'.
func valueToSQL(v core.Value) (string, error) {
	switch {
	case v.Parent().ConformsTo(core.TString):
		_as23, _ := core.AsString(v)
		return "'" + strings.ReplaceAll(_as23, "'", "''") + "'", nil
	case v.Parent().ConformsTo(core.TInteger):
		_as24, _ := core.AsInteger(v)
		return fmt.Sprintf("%d", _as24), nil
	case v.Parent().ConformsTo(core.TBoolean):
		// The store keeps a Boolean as 1 or 0 (sqlite.FieldType).
		_as25, _ := core.AsBoolean(v)
		if _as25 {
			return "1", nil
		}
		return "0", nil
	case v.Parent().Equal(core.TAtom):
		_as26, _ := core.AsAtom(v)
		return "'" + strings.ReplaceAll(_as26, "'", "''") + "'", nil
	case v.Parent().Equal(core.TNone):
		return "NULL", nil
	case v.Parent().Equal(core.TWord):
		_as27, _ := core.AsWord(&v)
		// A clause list is not evaluated, so a program's true and false
		// reach here as words. They are the Booleans; any other word is
		// the text of its name.
		switch _as27.Name {
		case "true":
			return "1", nil
		case "false":
			return "0", nil
		}
		return "'" + strings.ReplaceAll(_as27.Name, "'", "''") + "'", nil
	default:
		return "", fmt.Errorf("unsupported value type in condition: %s", v.Parent())
	}
}

// buildGroupByClause translates a column list into a SQL GROUP BY clause.
func buildGroupByClause(colList core.Value) (string, error) {
	_lst, _ := core.AsList(colList)
	elems := _lst.Elems()
	if len(elems) == 0 {
		return "", fmt.Errorf("empty group by column list")
	}
	parts := make([]string, 0, len(elems))
	for _, e := range elems {
		name := valueToColName(e)
		if name == "" {
			return "", fmt.Errorf("groupby: expected column name, got %s", e.Parent())
		}
		parts = append(parts, sqlite.QuoteIdent(name))
	}
	return strings.Join(parts, ", "), nil
}

// buildJoinCondition translates a condition list into a SQL ON clause.
// Supports dot-separated qualified names: [a.id eq b.id]
func buildJoinCondition(condList core.Value) (string, error) {
	_lst, _ := core.AsList(condList)
	elems := _lst.Elems()
	if len(elems) == 0 {
		return "1=1", nil
	}

	var parts []string
	i := 0
	for i < len(elems) {
		lhs := valueToColName(elems[i])
		if lhs == "" {
			return "", fmt.Errorf("expected column name, got %s", elems[i].Parent())
		}
		i++

		if i >= len(elems) {
			return "", fmt.Errorf("incomplete join condition after %q", lhs)
		}

		opName := valueToColName(elems[i])
		sqlOp, ok := comparisonOps[opName]
		if !ok {
			return "", fmt.Errorf("unknown comparison operator %q in join condition", opName)
		}
		i++

		if i >= len(elems) {
			return "", fmt.Errorf("incomplete join condition: expected value after %q", opName)
		}

		rhs := valueToColName(elems[i])
		if rhs == "" {
			return "", fmt.Errorf("expected column name on right side of join condition, got %s", elems[i].Parent())
		}
		i++

		parts = append(parts, fmt.Sprintf("%s %s %s", quoteJoinCol(lhs), sqlOp, quoteJoinCol(rhs)))

		// Check for logical connector.
		if i < len(elems) {
			connName := valueToColName(elems[i])
			sqlConn, ok := logicalOps[connName]
			if ok {
				parts = append(parts, sqlConn)
				i++
			}
		}
	}

	return strings.Join(parts, " "), nil
}

// quoteJoinCol quotes a column reference that may be dot-qualified (table.col).
func quoteJoinCol(name string) string {
	if idx := strings.IndexByte(name, '.'); idx >= 0 {
		return sqlite.QuoteIdent(name[:idx]) + "." + sqlite.QuoteIdent(name[idx+1:])
	}
	return sqlite.QuoteIdent(name)
}

// buildOrderClause translates a column list into a SQL ORDER BY clause.
// Supports:
//   - [col1, col2]                   — multiple columns
//   - [col1 asc, col2 desc]          — with direction
//   - [col1 asc nulls first]         — with nulls placement
//   - [1, 2 desc]                    — positional (1-based)
func buildOrderClause(colList core.Value) (string, error) {
	_lst, _ := core.AsList(colList)
	elems := _lst.Elems()
	if len(elems) == 0 {
		return "", fmt.Errorf("empty order column list")
	}

	isModifier := func(name string) (string, bool) {
		switch name {
		case "asc":
			return "ASC", true
		case "desc":
			return "DESC", true
		case "nulls":
			return "NULLS", true
		case "first":
			return "FIRST", true
		case "last":
			return "LAST", true
		case "collate":
			return "COLLATE", true
		default:
			return "", false
		}
	}

	collations := map[string]string{
		"nocase": "NOCASE",
		"binary": "BINARY",
		"rtrim":  "RTRIM",
	}

	var parts []string
	i := 0
	for i < len(elems) {
		e := elems[i]

		if e.Parent().ConformsTo(core.TInteger) {
			_as28, _ := core.AsInteger(e)
			parts = append(parts, fmt.Sprintf("%d", _as28))
			i++
			continue
		}

		name := valueToColName(e)
		if name == "" {
			return "", fmt.Errorf("expected column name, position, or modifier, got %s", e.Parent())
		}
		lower := strings.ToLower(name)

		if sql, ok := isModifier(lower); ok {
			if len(parts) == 0 {
				return "", fmt.Errorf("%s without preceding column name", lower)
			}
			if lower == "nulls" {
				i++
				if i >= len(elems) {
					return "", fmt.Errorf("nulls must be followed by first or last")
				}
				next := strings.ToLower(valueToColName(elems[i]))
				if next != "first" && next != "last" {
					return "", fmt.Errorf("nulls must be followed by first or last, got %q", next)
				}
				parts[len(parts)-1] += " " + sql + " " + strings.ToUpper(next)
			} else if lower == "collate" {
				i++
				if i >= len(elems) {
					return "", fmt.Errorf("collate must be followed by nocase, binary, or rtrim")
				}
				next := strings.ToLower(valueToColName(elems[i]))
				colSQL, ok := collations[next]
				if !ok {
					return "", fmt.Errorf("collate must be followed by nocase, binary, or rtrim, got %q", next)
				}
				parts[len(parts)-1] += " " + sql + " " + colSQL
			} else {
				parts[len(parts)-1] += " " + sql
			}
		} else {
			parts = append(parts, sqlite.QuoteIdent(name))
		}
		i++
	}

	return strings.Join(parts, ", "), nil
}
