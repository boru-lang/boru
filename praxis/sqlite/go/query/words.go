package query

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// natives is the set of SQL-style query DSL words the module exports
// (module.go), each under Query. The words form a
// left-to-right pipeline in natural SQL order: the entry word `select`
// seeds a lazy QueryBuilder with the projection columns, `from` sets the
// source table, and each subsequent clause word takes the builder off
// the stack plus its own clause as a forward argument and returns the
// updated builder. The query is lazy — it materializes (hits SQLite)
// only when its result is printed, iterated, or otherwise needs rows.
//
//	Query.select [name age]
//	  Query.from people
//	  Query.where [age gt 18]
//	  Query.order [age desc]
//
// The helpers that parse a clause and run the query (toQueryBuilder,
// buildWhereClause, parseColumnSpec, …) are query.go's.
//
// Argument convention (post §1.4 unified, top-first sig order): each
// pipeline word reads its clause from the forward token (sig position
// 0) and the upstream builder from the stack (sig position 1). The
// entry word `select` reads only its one forward arg (it creates the
// builder rather than consuming one).
var natives = []core.NativeFunc{
	{
		// `select` is the SQL-order entry word: it seeds a new lazy
		// query with the projection columns. Single forward arg — it
		// does not consume a builder from the stack, it creates one.
		Name: "select",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList},
			NoEvalArgs: map[int]bool{0: true},
			Impl:       core.Go(selectColsHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},
	{
		// `from` sets the source table of the select-seeded query.
		// name form: `from people` — name forward (quoted), builder
		// from the stack. value form: `from <table-value>`.
		Name: "from",
		Signatures: []core.Signature{
			{
				Args:       []*core.Type{core.TAtom, core.TList},
				QuoteArgs:  map[int]bool{0: true},
				Impl:       core.Go(fromNameHandler),
				Returns:    []*core.Type{core.TList},
				BarrierPos: -1,
			},
			{
				Args:       []*core.Type{core.TList, core.TList},
				Impl:       core.Go(fromValueHandler),
				Returns:    []*core.Type{core.TList},
				BarrierPos: -1,
			},
		},
	},
	{
		Name: "where",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList, core.TList},
			NoEvalArgs: map[int]bool{0: true},
			Impl:       core.Go(queryWhereHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},
	{
		Name: "order",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList, core.TList},
			NoEvalArgs: map[int]bool{0: true},
			Impl:       core.Go(queryOrderHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},
	{
		Name: "group",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList, core.TList},
			NoEvalArgs: map[int]bool{0: true},
			Impl:       core.Go(queryGroupHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},
	{
		Name: "having",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList, core.TList},
			NoEvalArgs: map[int]bool{0: true},
			Impl:       core.Go(queryHavingHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},
	{
		Name: "limit",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TInteger, core.TList},
			Impl:       core.Go(queryLimitHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},
	{
		Name: "offset",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TInteger, core.TList},
			Impl:       core.Go(queryOffsetHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},
	{
		Name: "distinct",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList},
			Impl:       core.Go(queryDistinctHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},

	// Join words — share queryJoinNative.
	queryJoinNative("join", "JOIN"),
	queryJoinNative("innerjoin", "JOIN"),
	queryJoinNative("leftjoin", "LEFT JOIN"),
	queryJoinNative("crossjoin", "CROSS JOIN"),
	{
		Name: "on",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList, core.TList},
			NoEvalArgs: map[int]bool{0: true},
			Impl:       core.Go(queryOnHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},
	{
		Name: "using",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList, core.TList},
			NoEvalArgs: map[int]bool{0: true},
			Impl:       core.Go(queryUsingHandler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	},

	// Set operations — share querySetOpNative.
	querySetOpNative("union", "UNION"),
	querySetOpNative("unionall", "UNION ALL"),
	querySetOpNative("intersect", "INTERSECT"),
	querySetOpNative("except", "EXCEPT"),
}

// fromNameHandler sets the source table of the query the preceding
// `select` seeded. args[0] is the quoted table-name atom (forward);
// args[1] is the upstream builder (stack). The table is resolved from
// the context store.
func fromNameHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	name, err := args[0].AsConcreteAtom()
	if err != nil {
		return nil, fmt.Errorf("from: %w", err)
	}
	val, ok := core.ContextStoreLookup(r, name)
	if !ok {
		return nil, fmt.Errorf("from: unknown table %q", name)
	}
	td, ok := val.Data().(core.TableData)
	if !ok {
		return nil, fmt.Errorf("from: %q is not a table", name)
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("from: %w", err)
	}
	qb.Source = td
	qb.HasSource = true
	return []core.Value{wrapQB(qb)}, nil
}

// fromValueHandler sets the source from a table value already on the
// stack. args[0] is the source (forward): a table, or a query, whose
// answer is the source — the query runs here, so the query `from` is given
// is read as it stands, with every clause it has; args[1] is the upstream
// builder (stack).
func fromValueHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	src, err := toQueryBuilder(r, args[0])
	if err != nil {
		return nil, fmt.Errorf("from: %w", err)
	}
	if !src.HasSource {
		return nil, fmt.Errorf("from: value is not a table")
	}
	td := src.Source
	if _, lazy := unwrapQB(args[0]); lazy {
		if td, err = src.Materialize(); err != nil {
			return nil, fmt.Errorf("from: %w", err)
		}
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("from: %w", err)
	}
	qb.Source = td
	qb.HasSource = true
	return []core.Value{wrapQB(qb)}, nil
}

// queryWhereHandler sets the WHERE clause. args[0] is the condition list
// (forward), args[1] is the upstream builder (stack).
func queryWhereHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	condList, err := resolveParenSubExprs(r, args[0], "where")
	if err != nil {
		return nil, pure.WordErr("where", err)
	}
	clause, err := buildWhereClause(condList, "where")
	if err != nil {
		return nil, pure.WordErr("where", err)
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("where: %w", err)
	}
	qb.Where = clause
	return []core.Value{wrapQB(qb)}, nil
}

// selectColsHandler seeds a new lazy query with the projection columns.
// It is the SQL-order entry word: `select [name age] from people …`.
// args[0] is the column list (forward). An empty list means SELECT *.
// The returned query has no source yet — `from` supplies it; the query
// runs only when materialized (printed / iterated).
func selectColsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	colList, err := resolveParenSubExprs(r, args[0], "select")
	if err != nil {
		return nil, pure.WordErr("select", err)
	}
	cols, err := parseColumnSpec(colList)
	if err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		// Empty column list means SELECT * .
		cols = nil
	}
	return []core.Value{wrapQB(newSelectBuilder(r, cols))}, nil
}

// queryOrderHandler sets the ORDER BY clause.
func queryOrderHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	clause, err := buildOrderClause(args[0])
	if err != nil {
		return nil, fmt.Errorf("order: %w", err)
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("order: %w", err)
	}
	qb.OrderBy = clause
	return []core.Value{wrapQB(qb)}, nil
}

// queryGroupHandler sets the GROUP BY clause.
func queryGroupHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	clause, err := buildGroupByClause(args[0])
	if err != nil {
		return nil, fmt.Errorf("group: %w", err)
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("group: %w", err)
	}
	qb.GroupBy = clause
	return []core.Value{wrapQB(qb)}, nil
}

// queryHavingHandler sets the HAVING clause. It shares the WHERE-clause
// builder since HAVING uses the same condition grammar.
func queryHavingHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	condList, err := resolveParenSubExprs(r, args[0], "having")
	if err != nil {
		return nil, pure.WordErr("having", err)
	}
	clause, err := buildWhereClause(condList, "having")
	if err != nil {
		return nil, pure.WordErr("having", err)
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("having: %w", err)
	}
	qb.Having = clause
	return []core.Value{wrapQB(qb)}, nil
}

// queryLimitHandler sets the row limit. args[0] is the integer (forward),
// args[1] is the upstream builder (stack).
func queryLimitHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	n, err := args[0].AsConcreteInteger()
	if err != nil {
		return nil, fmt.Errorf("limit: %w", err)
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("limit: %w", err)
	}
	qb.Limit = int(n)
	return []core.Value{wrapQB(qb)}, nil
}

// queryOffsetHandler sets the row offset.
func queryOffsetHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	n, err := args[0].AsConcreteInteger()
	if err != nil {
		return nil, fmt.Errorf("offset: %w", err)
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("offset: %w", err)
	}
	qb.Offset = int(n)
	return []core.Value{wrapQB(qb)}, nil
}

// queryDistinctHandler flags the query as SELECT DISTINCT. It takes only
// the upstream builder (forward-eligible or from the stack).
func queryDistinctHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	qb, err := toQueryBuilder(r, args[0])
	if err != nil {
		return nil, fmt.Errorf("distinct: %w", err)
	}
	qb.Distinct = true
	return []core.Value{wrapQB(qb)}, nil
}

// queryJoinNative builds a join word (join/innerjoin/leftjoin/crossjoin).
// The handler captures the boru word name (for errors) and the SQL join
// type. args[0] is the joined table name (forward, quoted), args[1] is
// the upstream builder (stack).
func queryJoinNative(name, joinType string) core.NativeFunc {
	handler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		tableName, err := args[0].AsConcreteAtom()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		qb, err := toQueryBuilder(r, args[1])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		qb.Joins = append(qb.Joins, JoinClause{Type: joinType, Table: tableName})
		return []core.Value{wrapQB(qb)}, nil
	}
	return core.NativeFunc{
		Name: name,
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TAtom, core.TList},
			QuoteArgs:  map[int]bool{0: true},
			Impl:       core.Go(handler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	}
}

// queryOnHandler sets the ON condition of the most recent join.
func queryOnHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	clause, err := buildJoinCondition(args[0])
	if err != nil {
		return nil, fmt.Errorf("on: %w", err)
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("on: %w", err)
	}
	if len(qb.Joins) == 0 {
		return nil, fmt.Errorf("on: no preceding join")
	}
	qb.Joins[len(qb.Joins)-1].On = clause
	return []core.Value{wrapQB(qb)}, nil
}

// queryUsingHandler sets the USING columns of the most recent join.
func queryUsingHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	lst, err := core.AsList(args[0])
	if err != nil {
		return nil, fmt.Errorf("using: %w", err)
	}
	elems := lst.Elems()
	cols := make([]string, 0, len(elems))
	for _, e := range elems {
		colName := valueToColName(e)
		if colName == "" {
			return nil, fmt.Errorf("using: expected column name, got %s", e.Parent())
		}
		cols = append(cols, sqlite.QuoteIdent(colName))
	}
	qb, err := toQueryBuilder(r, args[1])
	if err != nil {
		return nil, fmt.Errorf("using: %w", err)
	}
	if len(qb.Joins) == 0 {
		return nil, fmt.Errorf("using: no preceding join")
	}
	qb.Joins[len(qb.Joins)-1].UsingCols = strings.Join(cols, ", ")
	return []core.Value{wrapQB(qb)}, nil
}

// querySetOpNative builds a set-operation word (union/unionall/intersect/
// except). args[0] is the right-hand query/table (forward), args[1] is
// the left-hand upstream builder (stack).
func querySetOpNative(name, op string) core.NativeFunc {
	handler := func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		rightQB, err := toQueryBuilder(r, args[0])
		if err != nil {
			return nil, fmt.Errorf("%s: right operand: %w", name, err)
		}
		leftQB, err := toQueryBuilder(r, args[1])
		if err != nil {
			return nil, fmt.Errorf("%s: left operand: %w", name, err)
		}
		leftQB.SetOps = append(leftQB.SetOps, SetOp{Op: op, Right: rightQB})
		return []core.Value{wrapQB(leftQB)}, nil
	}
	return core.NativeFunc{
		Name: name,
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList, core.TList},
			Impl:       core.Go(handler),
			Returns:    []*core.Type{core.TList},
			BarrierPos: -1,
		}},
	}
}
