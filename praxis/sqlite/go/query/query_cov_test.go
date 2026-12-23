package query

import (
	"math"
	"math/big"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
)

// Coverage tests for query.go: the QueryBuilder SQL assembly, its
// materialization paths (source / join / set-op loading into SQLite),
// the lazy-value wrapping, and the clause builders. Malformed clauses
// are pinned as rejections alongside every accepted form.

// covEmitMap builds a concrete map value preserving insertion order.
func covEmitMap(pairs ...any) core.Value {
	om := core.NewOrderedMap()
	for i := 0; i+1 < len(pairs); i += 2 {
		om.Set(pairs[i].(string), pairs[i+1].(core.Value))
	}
	return core.NewMap(om)
}

// covTable bundles a TableData fixture.
type covTable struct{ td core.TableData }

// covTableNameAge is a small people table: (name String, age Integer).
func covTableNameAge() covTable {
	fields := core.NewOrderedMap()
	fields.Set("name", core.NewTypeLiteral(core.TString))
	fields.Set("age", core.NewTypeLiteral(core.TInteger))
	rows := []core.Value{
		covEmitMap("name", core.NewString("alice"), "age", core.NewInteger(30)),
		covEmitMap("name", core.NewString("bob"), "age", core.NewInteger(20)),
		covEmitMap("name", core.NewString("carol"), "age", core.NewInteger(25)),
		covEmitMap("name", core.NewString("dave"), "age", core.NewInteger(20)),
	}
	return covTable{td: core.TableData{Record: core.RecordTypeInfo{Fields: fields}, Rows: rows}}
}

// covPetsTable is a companion table: (owner String, pet String).
func covPetsTable() core.TableData {
	fields := core.NewOrderedMap()
	fields.Set("owner", core.NewTypeLiteral(core.TString))
	fields.Set("pet", core.NewTypeLiteral(core.TString))
	rows := []core.Value{
		covEmitMap("owner", core.NewString("alice"), "pet", core.NewString("rex")),
		covEmitMap("owner", core.NewString("alice"), "pet", core.NewString("tom")),
		covEmitMap("owner", core.NewString("bob"), "pet", core.NewString("fifi")),
	}
	return core.TableData{Record: core.RecordTypeInfo{Fields: fields}, Rows: rows}
}

// covOneRowTable holds a single scalar cell (x = val).
func covOneRowTable(val core.Value) core.TableData {
	fields := core.NewOrderedMap()
	fields.Set("x", core.NewTypeLiteral(core.TInteger))
	return core.TableData{
		Record: core.RecordTypeInfo{Fields: fields},
		Rows:   []core.Value{covEmitMap("x", val)},
	}
}

// covOneRowStrTable holds a single string cell (s = val). String-typed
// columns round-trip SQLite as TEXT, so materialized cells stay strings.
func covOneRowStrTable(val string) core.TableData {
	fields := core.NewOrderedMap()
	fields.Set("s", core.NewTypeLiteral(core.TString))
	return core.TableData{
		Record: core.RecordTypeInfo{Fields: fields},
		Rows:   []core.Value{covEmitMap("s", core.NewString(val))},
	}
}

func covCond(elems ...core.Value) core.Value { return core.NewList(elems) }

// ---- buildSQL ----

func TestBuildSQLAllClauses(t *testing.T) {
	right := QueryBuilder{
		Source:    core.TableData{SQLite: true, TableName: "rt"},
		HasSource: true,
		Limit:     -1,
		Offset:    -1,
	}
	qb := QueryBuilder{
		Distinct: true,
		Alias:    "p",
		Joins: []JoinClause{
			{Type: "LEFT JOIN", Table: "pets", Alias: "q", On: "`p`.`name` = `q`.`owner`"},
			{Type: "JOIN", Table: "scores", UsingCols: "`name`"},
		},
		Where:   "`age` > 18",
		GroupBy: "`age`",
		Having:  "`cnt` > 1",
		OrderBy: "`age` DESC",
		Limit:   5,
		Offset:  2,
		SetOps:  []SetOp{{Op: "UNION", Right: right}},
	}
	sql := qb.buildSQL(new(valueWalk), "people", "*")
	for _, frag := range []string{
		"SELECT DISTINCT * FROM `people` AS `p`",
		"LEFT JOIN `pets` AS `q` ON `p`.`name` = `q`.`owner`",
		"JOIN `scores` USING(`name`)",
		"WHERE `age` > 18",
		"GROUP BY `age`",
		"HAVING `cnt` > 1",
		"UNION SELECT * FROM `rt`",
		"ORDER BY `age` DESC",
		"LIMIT 5",
		"OFFSET 2",
	} {
		if !strings.Contains(sql, frag) {
			t.Errorf("buildSQL missing %q in:\n%s", frag, sql)
		}
	}
}

func TestBuildSQLOffsetWithoutLimit(t *testing.T) {
	qb := QueryBuilder{Limit: -1, Offset: 3}
	sql := qb.buildSQL(new(valueWalk), "t", "*")
	if !strings.Contains(sql, "LIMIT -1 OFFSET 3") {
		t.Errorf("offset without limit = %q", sql)
	}

}

// A set operation's right-hand side selects its own columns from its own
// table, and one that carries an ORDER BY, a LIMIT, an OFFSET or set
// operations of its own is read whole, as a subquery.
func TestBuildSQLSetOpRight(t *testing.T) {
	right := func(edit func(*QueryBuilder)) QueryBuilder {
		qb := QueryBuilder{
			Source: core.TableData{SQLite: true, TableName: "rt"}, HasSource: true,
			Cols:  []columnSpec{{Name: "a"}},
			Limit: -1, Offset: -1,
		}
		edit(&qb)
		return qb
	}
	inner := right(func(*QueryBuilder) {})
	for _, c := range []struct {
		name  string
		right QueryBuilder
		want  string
	}{
		{"its columns", inner, " EXCEPT SELECT `a` FROM `rt`"},
		{"every column", right(func(q *QueryBuilder) { q.Cols = nil }), " EXCEPT SELECT * FROM `rt`"},
		{"an order", right(func(q *QueryBuilder) { q.OrderBy = "`a`" }), " EXCEPT SELECT * FROM (SELECT `a` FROM `rt` ORDER BY `a`)"},
		{"a limit", right(func(q *QueryBuilder) { q.Limit = 1 }), " EXCEPT SELECT * FROM (SELECT `a` FROM `rt` LIMIT 1)"},
		{"an offset", right(func(q *QueryBuilder) { q.Offset = 1 }), " EXCEPT SELECT * FROM (SELECT `a` FROM `rt` LIMIT -1 OFFSET 1)"},
		{"a set operation", right(func(q *QueryBuilder) { q.SetOps = []SetOp{{Op: "UNION", Right: inner}} }),
			" EXCEPT SELECT * FROM (SELECT `a` FROM `rt` UNION SELECT `a` FROM `rt`)"},
	} {
		qb := QueryBuilder{Limit: -1, Offset: -1, SetOps: []SetOp{{Op: "EXCEPT", Right: c.right}}}
		if sql := qb.buildSQL(new(valueWalk), "t", "`b`"); sql != "SELECT `b` FROM `t`"+c.want {
			t.Errorf("a right-hand side with %s: %q; want the text ending %q", c.name, sql, c.want)
		}
	}
}

// ---- builder constructors / wrapping ----

func TestBuilderConstructors(t *testing.T) {
	tbl := covTableNameAge()
	qb := NewQueryBuilder(nil, tbl.td)
	if !qb.HasSource || qb.Limit != -1 || qb.Offset != -1 {
		t.Errorf("NewQueryBuilder defaults wrong: %+v", qb)
	}
	sel := newSelectBuilder(nil, []columnSpec{{Name: "name"}})
	if sel.HasSource || len(sel.Cols) != 1 || sel.Limit != -1 || sel.Offset != -1 {
		t.Errorf("newSelectBuilder defaults wrong: %+v", sel)
	}
}

// covFakeMat is a Materializer that is not a QueryBuilder — unwrapQB
// must decline it.
type covFakeMat struct{}

func (covFakeMat) Materialize() (core.TableData, error) { return core.TableData{}, nil }
func (covFakeMat) SourceRecord() core.RecordTypeInfo {
	return core.RecordTypeInfo{Fields: core.NewOrderedMap()}
}

func TestWrapUnwrapAndToQueryBuilder(t *testing.T) {
	tbl := covTableNameAge()
	qb := NewQueryBuilder(nil, tbl.td)
	wrapped := wrapQB(qb)
	got, ok := unwrapQB(wrapped)
	if !ok || !got.HasSource {
		t.Fatalf("unwrapQB(wrapQB) = (%+v,%v)", got, ok)
	}

	// A Materializer that is not a QueryBuilder is declined.
	if _, ok := unwrapQB(core.ValueOf(&core.Datum{Parent: core.TList, Data: core.MaterializerPayload{M: covFakeMat{}}})); ok {
		t.Error("unwrapQB accepted a non-QueryBuilder materializer")
	}
	// The legacy ExtensionPayload wrapping still unwraps.
	if _, ok := unwrapQB(core.ValueOf(&core.Datum{Parent: core.TList, Data: core.ExtensionPayload{Body: qb}})); !ok {
		t.Error("unwrapQB declined the legacy ExtensionPayload form")
	}

	// toQueryBuilder: wrapped query, bare table, and a rejection.
	if got, err := toQueryBuilder(nil, wrapped); err != nil || !got.HasSource {
		t.Errorf("toQueryBuilder(wrapped) = (%+v,%v)", got, err)
	}
	if got, err := toQueryBuilder(nil, core.ValueOf(&core.Datum{Parent: core.TList, Data: tbl.td})); err != nil || !got.HasSource {
		t.Errorf("toQueryBuilder(table) = (%+v,%v)", got, err)
	}
	if _, err := toQueryBuilder(nil, core.NewInteger(42)); err == nil {
		t.Error("toQueryBuilder(42): expected error, got nil")
	}
}

func TestQueryBuilderClone(t *testing.T) {
	tbl := covTableNameAge()
	orig := NewQueryBuilder(nil, tbl.td)
	orig.Joins = []JoinClause{{Type: "JOIN", Table: "pets"}}
	orig.SetOps = []SetOp{{Op: "UNION", Right: QueryBuilder{}}}
	cp := orig.clone()
	cp.Joins = append(cp.Joins, JoinClause{Type: "JOIN", Table: "more"})
	cp.SetOps = append(cp.SetOps, SetOp{Op: "EXCEPT", Right: QueryBuilder{}})
	if len(orig.Joins) != 1 || len(orig.SetOps) != 1 {
		t.Errorf("clone aliased the original: joins=%d setops=%d",
			len(orig.Joins), len(orig.SetOps))
	}
}

// ---- materialization ----

func TestMaterializeRequiresSourceAndStore(t *testing.T) {
	// No FROM table.
	if _, err := newSelectBuilder(nil, nil).Materialize(); err == nil {
		t.Error("no source: expected error, got nil")
	}
	// A registry without a SQLite store cannot load the source.
	bare, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	qb := NewQueryBuilder(bare, covTableNameAge().td)
	if _, err := qb.Materialize(); err == nil {
		t.Error("no sqlite store: expected error, got nil")
	}
}

func TestQueryMaterializeEndToEnd(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	tbl := covTableNameAge()

	qb := NewQueryBuilder(r, tbl.td)
	if qb.Where, err = buildWhereClause(covCond(core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(21)), "where"); err != nil {
		t.Fatal(err)
	}
	if qb.OrderBy, err = buildOrderClause(covCond(core.NewAtom("age"), core.NewAtom("desc"))); err != nil {
		t.Fatal(err)
	}
	qb.Limit = 2
	out, err := qb.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(out.Rows))
	}
	m, _ := core.AsMap(out.Rows[0])
	name, _ := m.Get("name")
	if s, _ := core.AsString(name); s != "alice" {
		t.Errorf("first row = %v, want alice", name)
	}

	// Offset without limit, plus DISTINCT.
	qb2 := NewQueryBuilder(r, tbl.td)
	qb2.Distinct = true
	if qb2.OrderBy, err = buildOrderClause(covCond(core.NewAtom("age"), core.NewAtom("asc"))); err != nil {
		t.Fatal(err)
	}
	qb2.Offset = 1
	out, err = qb2.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 3 {
		t.Errorf("offset 1 of 4 rows = %d rows, want 3", len(out.Rows))
	}
}

func TestMaterializeWithColumnsEndToEnd(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	tbl := covTableNameAge()

	// Projection with alias + cast.
	cols, err := parseColumnSpec(core.NewList([]core.Value{
		core.NewAtom("name"),
		core.NewList([]core.Value{core.NewAtom("age"), core.NewAtom("years")}),
		core.NewList([]core.Value{core.NewAtom("cast"), core.NewAtom("age"), core.NewAtom("text"), core.NewAtom("age_s")}),
	}))
	if err != nil {
		t.Fatal(err)
	}
	qb := NewQueryBuilder(r, tbl.td)
	qb.Cols = cols
	out, err := qb.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	keys := out.Record.Fields.Keys()
	if strings.Join(keys, ",") != "name,years,age_s" {
		t.Errorf("projected columns = %v", keys)
	}

	// Aggregate + GROUP BY + HAVING.
	aggCols, err := parseColumnSpec(core.NewList([]core.Value{
		core.NewAtom("age"),
		core.NewList([]core.Value{core.NewAtom("count"), core.NewAtom("*"), core.NewAtom("cnt")}),
	}))
	if err != nil {
		t.Fatal(err)
	}
	qb2 := NewQueryBuilder(r, tbl.td)
	qb2.Cols = aggCols
	if qb2.GroupBy, err = buildGroupByClause(covCond(core.NewAtom("age"))); err != nil {
		t.Fatal(err)
	}
	if qb2.Having, err = buildWhereClause(covCond(core.NewAtom("cnt"), core.NewAtom("gt"), core.NewInteger(1)), "where"); err != nil {
		t.Fatal(err)
	}
	out, err = qb2.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 1 {
		t.Fatalf("grouped rows = %d, want 1 (only age 20 repeats)", len(out.Rows))
	}
	// A count reads back as the Integer SQLite answers.
	m, _ := core.AsMap(out.Rows[0])
	cnt, _ := m.Get("cnt")
	if n, err := core.AsInteger(cnt); err != nil || n != 2 {
		t.Errorf("cnt = %v (%v), want the Integer 2", cnt, err)
	}
}

func TestQueryJoinsEndToEnd(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.HostStore(r)
	people := covTableNameAge().td
	pets := covPetsTable()
	if err := store.StoreTable("cov_people", people); err != nil {
		t.Fatal(err)
	}
	if err := store.StoreTable("cov_pets", pets); err != nil {
		t.Fatal(err)
	}
	r.ContextSet("cov_pets", core.ValueOf(&core.Datum{Parent: core.TList, Data: pets}))

	src := people
	src.SQLite = true
	src.TableName = "cov_people"

	// ON join against a table the store holds under the name joined
	// (joinedTable answers that name).
	qb := NewQueryBuilder(r, src)
	on, err := buildJoinCondition(covCond(
		core.NewAtom("cov_people.name"), core.NewAtom("eq"), core.NewAtom("cov_pets.owner")))
	if err != nil {
		t.Fatal(err)
	}
	qb.Joins = []JoinClause{{Type: "JOIN", Table: "cov_pets", On: on}}
	out, err := qb.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 3 {
		t.Errorf("join rows = %d, want 3", len(out.Rows))
	}
	// mergedSchema merges join columns behind the source's.
	if !strings.Contains(strings.Join(out.Record.Fields.Keys(), ","), "pet") {
		t.Errorf("merged schema missing pet: %v", out.Record.Fields.Keys())
	}

	// CROSS JOIN against context tables: one the store holds under another
	// name (joinedTable answers the store's), and one it does not (stored
	// as a temporary table).
	sqliteBacked := pets
	sqliteBacked.SQLite = true
	sqliteBacked.TableName = "cov_pets"
	r.ContextSet("cov_alias", core.ValueOf(&core.Datum{Parent: core.TList, Data: sqliteBacked}))
	r.ContextSet("cov_mem", core.ValueOf(&core.Datum{Parent: core.TList, Data: covPetsTable()}))

	qb2 := NewQueryBuilder(r, src)
	qb2.Joins = []JoinClause{
		{Type: "CROSS JOIN", Table: "cov_alias"},
		{Type: "CROSS JOIN", Table: "cov_mem"},
	}
	out, err = qb2.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 4*3*3 {
		t.Errorf("cross join rows = %d, want 36", len(out.Rows))
	}
}

func TestQueryJoinErrors(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.ContextSet("cov_badtbl", core.NewInteger(1))
	src := covTableNameAge().td

	qb := NewQueryBuilder(r, src)
	qb.Joins = []JoinClause{{Type: "JOIN", Table: "cov_nosuch"}}
	if _, err := qb.Materialize(); err == nil || !strings.Contains(err.Error(), "unknown table") {
		t.Errorf("unknown join table: got %v", err)
	}

	qb2 := NewQueryBuilder(r, src)
	qb2.Joins = []JoinClause{{Type: "JOIN", Table: "cov_badtbl"}}
	if _, err := qb2.Materialize(); err == nil || !strings.Contains(err.Error(), "no table data") {
		t.Errorf("non-table join value: got %v", err)
	}
	// The record the query answers without running (SourceRecord, which a
	// lazy table's type is read from) has no columns from a joined name
	// that holds no table, nor from one the program does not hold.
	for _, q := range []QueryBuilder{qb, qb2} {
		if keys := strings.Join(q.SourceRecord().Fields.Keys(), ","); keys != "name,age" {
			t.Errorf("the record of a query joined to %s = %s, want name,age", q.Joins[0].Table, keys)
		}
	}
}

func TestQuerySetOpsEndToEnd(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	left := NewQueryBuilder(r, covTableNameAge().td)
	right := NewQueryBuilder(r, covTableNameAge().td)
	left.SetOps = []SetOp{{Op: "UNION", Right: right}}
	out, err := left.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	// UNION dedupes the identical tables.
	if len(out.Rows) != 4 {
		t.Errorf("union rows = %d, want 4", len(out.Rows))
	}

	// A right side already in SQLite skips the temp-table load.
	store := sqlite.HostStore(r)
	if err := store.StoreTable("cov_setop", covTableNameAge().td); err != nil {
		t.Fatal(err)
	}
	sqliteTD := covTableNameAge().td
	sqliteTD.SQLite = true
	sqliteTD.TableName = "cov_setop"
	left2 := NewQueryBuilder(r, covTableNameAge().td)
	left2.SetOps = []SetOp{{Op: "UNION ALL", Right: NewQueryBuilder(r, sqliteTD)}}
	out, err = left2.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 8 {
		t.Errorf("union all rows = %d, want 8", len(out.Rows))
	}
}

func TestSourceRecordShapes(t *testing.T) {
	// No source: empty record.
	if rec := newSelectBuilder(nil, nil).SourceRecord(); rec.Fields.Len() != 0 {
		t.Errorf("no-source record = %v", rec.Fields.Keys())
	}

	bare, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	qb := NewQueryBuilder(bare, covTableNameAge().td)
	if got := strings.Join(qb.SourceRecord().Fields.Keys(), ","); got != "name,age" {
		t.Errorf("source record = %q, want name,age", got)
	}

	qb.Cols = []columnSpec{
		{Name: "name", Alias: "who"},
		{Raw: "COUNT(*)", Alias: "cnt", ResultType: core.TInteger},
		{Name: "ghost"},
	}
	rec := qb.SourceRecord()
	if got := strings.Join(rec.Fields.Keys(), ","); got != "who,cnt,ghost" {
		t.Errorf("projected record = %q, want who,cnt,ghost", got)
	}
	// The unknown column falls back to String.
	ghost, _ := rec.Fields.Get("ghost")
	if !(&ghost).Equal(core.TString) {
		t.Errorf("ghost column type = %s, want String", ghost.String())
	}
}

// ---- resolveParenSubExprs ----

func TestResolveParenSubExprs(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}

	// Non-list passes through.
	got, err := resolveParenSubExprs(r, core.NewInteger(7), "where")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := core.AsInteger(got); n != 7 {
		t.Errorf("non-list passthrough = %v", got)
	}

	// No parens: unchanged element count.
	got, err = resolveParenSubExprs(r, covCond(core.NewAtom("a"), core.NewInteger(1)), "where")
	if err != nil {
		t.Fatal(err)
	}
	lst, _ := core.AsList(got)
	if lst.Len() != 2 {
		t.Errorf("no-paren list len = %d, want 2", lst.Len())
	}

	// A paren group evaluates in a sub-engine (also inside a nested list).
	inner := covCond(core.NewOpenParen(), core.NewInteger(1), core.NewWord("add"), core.NewInteger(2), core.NewCloseParen())
	got, err = resolveParenSubExprs(r, covCond(core.NewAtom("a"), inner), "where")
	if err != nil {
		t.Fatal(err)
	}
	lst, _ = core.AsList(got)
	innerLst, _ := core.AsList(lst.Slice()[1])
	if innerLst.Len() != 1 {
		t.Fatalf("nested paren result = %v", lst.Slice()[1])
	}
	if n, _ := core.AsInteger(innerLst.Slice()[0]); n != 3 {
		t.Errorf("paren eval = %v, want 3", innerLst.Slice()[0])
	}

	// Unmatched paren is rejected.
	if _, err = resolveParenSubExprs(r, covCond(core.NewOpenParen(), core.NewInteger(1)), "where"); err == nil {
		t.Error("unmatched paren: expected error, got nil")
	}

	// A failing sub-expression is rejected.
	bad := covCond(core.NewOpenParen(), core.NewWord("cov_definitely_undefined"), core.NewCloseParen())
	if _, err = resolveParenSubExprs(r, bad, "where"); err == nil {
		t.Error("failing subexpression: expected error, got nil")
	}
}

// ---- parseColumnSpec extras ----

func TestParseColumnSpecMoreForms(t *testing.T) {
	// A word element is a column name.
	specs, err := parseColumnSpec(core.NewList([]core.Value{core.NewWord("age")}))
	if err != nil || specs[0].Name != "age" {
		t.Errorf("word column = (%+v,%v)", specs, err)
	}

	// Scalar subquery [<table> alias] becomes a raw SQL cell.
	oneRow := core.ValueOf(&core.Datum{Parent: core.TList, Data: covOneRowTable(core.NewInteger(42))})
	specs, err = parseColumnSpec(core.NewList([]core.Value{
		core.NewList([]core.Value{oneRow, core.NewAtom("answer")}),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if specs[0].Raw != "42" || specs[0].Alias != "answer" {
		t.Errorf("subquery column = %+v", specs[0])
	}

	// A cast to a type name it does not map is refused, not written into
	// the SQL: the name is the program's, and the SQL runs as written
	// (NUR564).
	specs, err = parseColumnSpec(core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewAtom("cast"), core.NewAtom("age"), core.NewAtom("blob")}),
	}))
	if err == nil || specs != nil || !strings.Contains(err.Error(), `cast: unknown type "blob"`) {
		t.Errorf("blob cast = (%+v,%v), want the unknown-type refusal", specs, err)
	}
}

func TestParseColumnSpecRejections(t *testing.T) {
	twoRow := core.TableData{
		Record: covOneRowTable(core.NewInteger(1)).Record,
		Rows: []core.Value{
			covEmitMap("x", core.NewInteger(1)),
			covEmitMap("x", core.NewInteger(2)),
		},
	}
	cases := []struct {
		name string
		cols core.Value
	}{
		{"short sub-list", core.NewList([]core.Value{core.NewList([]core.Value{core.NewAtom("a")})})},
		{"three-element alias", core.NewList([]core.Value{core.NewList([]core.Value{core.NewAtom("a"), core.NewAtom("b"), core.NewAtom("c")})})},
		{"non-name alias pair", core.NewList([]core.Value{core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)})})},
		{"unsupported element", core.NewList([]core.Value{core.NewInteger(5)})},
		{"aggregate too many args", core.NewList([]core.Value{core.NewList([]core.Value{core.NewAtom("count"), core.NewAtom("a"), core.NewAtom("b"), core.NewAtom("c")})})},
		{"aggregate bad column", core.NewList([]core.Value{core.NewList([]core.Value{core.NewAtom("count"), core.NewInteger(5)})})},
		{"cast too short", core.NewList([]core.Value{core.NewList([]core.Value{core.NewAtom("cast"), core.NewAtom("age")})})},
		{"cast too long", core.NewList([]core.Value{core.NewList([]core.Value{core.NewAtom("cast"), core.NewAtom("age"), core.NewAtom("text"), core.NewAtom("a"), core.NewAtom("b")})})},
		{"cast bad column", core.NewList([]core.Value{core.NewList([]core.Value{core.NewAtom("cast"), core.NewInteger(5), core.NewAtom("text")})})},
		{"multi-row scalar subquery", core.NewList([]core.Value{core.NewList([]core.Value{
			core.ValueOf(&core.Datum{Parent: core.TList, Data: twoRow}), core.NewAtom("a"),
		})})},
	}
	for _, c := range cases {
		if _, err := parseColumnSpec(c.cols); err == nil {
			t.Errorf("%s: expected error, got nil", c.name)
		}
	}
}

// ---- buildWhereClause ----

func TestBuildWhereClauseForms(t *testing.T) {
	oneRow := core.ValueOf(&core.Datum{Parent: core.TList, Data: covOneRowTable(core.NewInteger(25))})
	cases := []struct {
		name string
		cond core.Value
		want string
	}{
		{"empty", covCond(), "1=1"},
		{"simple", covCond(core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(18)), "`age` > 18"},
		{"and", covCond(core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(18),
			core.NewAtom("and"), core.NewAtom("name"), core.NewAtom("eq"), core.NewString("x")),
			"`age` > 18 AND `name` = 'x'"},
		{"not single", covCond(core.NewAtom("not"), core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(18)),
			"NOT (`age` > 18)"},
		{"not single then or", covCond(core.NewAtom("not"), core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(18),
			core.NewAtom("or"), core.NewAtom("age"), core.NewAtom("lt"), core.NewInteger(5)),
			"NOT (`age` > 18) OR `age` < 5"},
		{"not group", covCond(core.NewAtom("not"),
			covCond(core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(18)),
			core.NewAtom("and"), core.NewAtom("age"), core.NewAtom("lt"), core.NewInteger(99)),
			"NOT (`age` > 18) AND `age` < 99"},
		{"group", covCond(
			covCond(core.NewAtom("a"), core.NewAtom("eq"), core.NewInteger(1),
				core.NewAtom("or"), core.NewAtom("a"), core.NewAtom("eq"), core.NewInteger(2)),
			core.NewAtom("and"), core.NewAtom("b"), core.NewAtom("eq"), core.NewInteger(3)),
			"(`a` = 1 OR `a` = 2) AND `b` = 3"},
		{"is null", covCond(core.NewAtom("a"), core.NewAtom("is"), core.NewAtom("null")), "`a` IS NULL"},
		{"is not null", covCond(core.NewAtom("a"), core.NewAtom("is"), core.NewAtom("not"), core.NewAtom("null")),
			"`a` IS NOT NULL"},
		{"between", covCond(core.NewAtom("a"), core.NewAtom("between"), core.NewInteger(1), core.NewInteger(10)),
			"`a` BETWEEN 1 AND 10"},
		{"not between", covCond(core.NewAtom("a"), core.NewAtom("not"), core.NewAtom("between"), core.NewInteger(1), core.NewInteger(10)),
			"`a` NOT BETWEEN 1 AND 10"},
		{"in", covCond(core.NewAtom("a"), core.NewAtom("in"), core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)})),
			"`a` IN (1, 2)"},
		{"not in", covCond(core.NewAtom("a"), core.NewAtom("not"), core.NewAtom("in"), core.NewList([]core.Value{core.NewInteger(1)})),
			"`a` NOT IN (1)"},
		{"like", covCond(core.NewAtom("name"), core.NewAtom("like"), core.NewString("%a%")), "`name` LIKE '%a%'"},
		{"collate", covCond(core.NewAtom("name"), core.NewAtom("eq"), core.NewString("x"), core.NewAtom("collate"), core.NewAtom("nocase")),
			"`name` = 'x' COLLATE NOCASE"},
		{"scalar subquery value", covCond(core.NewAtom("age"), core.NewAtom("eq"), oneRow), "`age` = 25"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := buildWhereClause(c.cond, "where")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != c.want {
				t.Errorf("where %s = %q, want %q", c.name, got, c.want)
			}
		})
	}
}

func TestBuildWhereClauseRejections(t *testing.T) {
	twoRow := core.ValueOf(&core.Datum{Parent: core.TList, Data: core.TableData{
		Record: covOneRowTable(core.NewInteger(1)).Record,
		Rows:   []core.Value{covEmitMap("x", core.NewInteger(1)), covEmitMap("x", core.NewInteger(2))},
	}})
	cases := []struct {
		name string
		cond core.Value
	}{
		{"dangling not", covCond(core.NewAtom("not"))},
		{"column only", covCond(core.NewAtom("a"))},
		{"is dangling", covCond(core.NewAtom("a"), core.NewAtom("is"))},
		{"is not dangling", covCond(core.NewAtom("a"), core.NewAtom("is"), core.NewAtom("not"))},
		{"is not bogus", covCond(core.NewAtom("a"), core.NewAtom("is"), core.NewAtom("not"), core.NewAtom("bogus"))},
		{"is bogus", covCond(core.NewAtom("a"), core.NewAtom("is"), core.NewAtom("bogus"))},
		{"between one value", covCond(core.NewAtom("a"), core.NewAtom("between"), core.NewInteger(1))},
		{"in dangling", covCond(core.NewAtom("a"), core.NewAtom("in"))},
		{"not dangling after col", covCond(core.NewAtom("a"), core.NewAtom("not"))},
		{"not bogus", covCond(core.NewAtom("a"), core.NewAtom("not"), core.NewAtom("bogus"), core.NewInteger(1))},
		{"not between one value", covCond(core.NewAtom("a"), core.NewAtom("not"), core.NewAtom("between"), core.NewInteger(1))},
		{"not in dangling", covCond(core.NewAtom("a"), core.NewAtom("not"), core.NewAtom("in"))},
		{"unknown op", covCond(core.NewAtom("a"), core.NewAtom("bogus"), core.NewInteger(1))},
		{"missing value", covCond(core.NewAtom("a"), core.NewAtom("eq"))},
		{"value with no SQL form", covCond(core.NewAtom("a"), core.NewAtom("eq"), covNoSQL())},
		{"non-name column", covCond(core.NewInteger(5), core.NewAtom("eq"), core.NewInteger(1))},
		{"collate dangling", covCond(core.NewAtom("a"), core.NewAtom("eq"), core.NewString("x"), core.NewAtom("collate"))},
		{"collate bogus", covCond(core.NewAtom("a"), core.NewAtom("eq"), core.NewString("x"), core.NewAtom("collate"), core.NewAtom("bogus"))},
		{"multi-row scalar subquery", covCond(core.NewAtom("a"), core.NewAtom("eq"), twoRow)},
	}
	for _, c := range cases {
		if _, err := buildWhereClause(c.cond, "where"); err == nil {
			t.Errorf("%s: expected error, got nil", c.name)
		}
	}
}

// ---- buildInList / scalar helpers ----

func TestBuildInListMore(t *testing.T) {
	if _, err := buildInList(core.NewList([]core.Value{})); err == nil {
		t.Error("empty IN list: expected error, got nil")
	}
	if _, err := buildInList(core.NewList([]core.Value{covNoSQL()})); err == nil {
		t.Error("IN value with no SQL form: expected error, got nil")
	}

	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	// A wrapped query materializes to its first column values.
	got, err := buildInList(wrapQB(NewQueryBuilder(r, covOneRowStrTable("v9"))))
	if err != nil || got != "'v9'" {
		t.Errorf("query IN list = (%q,%v), want 'v9'", got, err)
	}
	// A sourceless query is rejected.
	if _, err := buildInList(wrapQB(newSelectBuilder(r, nil))); err == nil {
		t.Error("sourceless query IN list: expected error, got nil")
	}
}

func TestBuildInListFromTableMore(t *testing.T) {
	if _, err := buildInListFromTable(core.TableData{Record: core.RecordTypeInfo{Fields: core.NewOrderedMap()}}); err == nil {
		t.Error("no columns: expected error, got nil")
	}
	// A row value that has no SQL form is rejected.
	bad := covOneRowTable(covNoSQL())
	if _, err := buildInListFromTable(bad); err == nil {
		t.Error("cell with no SQL form: expected error, got nil")
	}
	// Rows missing the first column collapse to NULL.
	missing := core.TableData{
		Record: covOneRowTable(core.NewInteger(1)).Record,
		Rows:   []core.Value{covEmitMap("other", core.NewInteger(1))},
	}
	got, err := buildInListFromTable(missing)
	if err != nil || got != "NULL" {
		t.Errorf("missing column = (%q,%v), want NULL", got, err)
	}
}

func TestResolveScalarValueQueryBuilder(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	got, err := resolveScalarValue(wrapQB(NewQueryBuilder(r, covOneRowStrTable("s7"))))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := core.AsString(got); s != "s7" {
		t.Errorf("scalar from query = %v, want s7", got)
	}
	if _, err := resolveScalarValue(wrapQB(newSelectBuilder(r, nil))); err == nil {
		t.Error("sourceless scalar query: expected error, got nil")
	}
}

// A Float is written as the REAL SQLite reads it as, a point included;
// NaN and the infinities, which SQL has no literal for, are refused, as is
// a BigInteger, which no SQLite INTEGER holds.
func TestValueToSQLFloat(t *testing.T) {
	for _, c := range []struct {
		f    float64
		want string
	}{
		{1.5, "1.5"},
		{2, "2.0"},
		{-0.25, "-0.25"},
		{1e21, "1e+21"},
		{1.5e-7, "1.5e-07"},
		{0, "0.0"},
	} {
		if got, err := valueToSQL(core.NewFloat(c.f)); err != nil || got != c.want {
			t.Errorf("valueToSQL(%v) = (%q, %v), want %q", c.f, got, err, c.want)
		}
	}
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := valueToSQL(core.NewFloat(f)); err == nil || !strings.Contains(err.Error(), "has no SQL literal") {
			t.Errorf("valueToSQL(%v): %v; want the refusal", f, err)
		}
	}
	if _, err := valueToSQL(covNoSQL()); err == nil || !strings.Contains(err.Error(), "unsupported value type") {
		t.Errorf("valueToSQL of a BigInteger: %v; want the refusal", err)
	}
}

// covNoSQL is a value valueToSQL has no SQL form for: a BigInteger, past
// what an SQLite INTEGER holds.
func covNoSQL() core.Value {
	return core.NewBigInteger(new(big.Int).Lsh(big.NewInt(1), 70))
}

func TestScalarFromTableNoColumns(t *testing.T) {
	if _, err := scalarFromTable(core.TableData{Record: core.RecordTypeInfo{Fields: core.NewOrderedMap()}}); err == nil {
		t.Error("no columns: expected error, got nil")
	}
}

// ---- buildJoinCondition ----

func TestBuildJoinConditionForms(t *testing.T) {
	got, err := buildJoinCondition(covCond(
		core.NewAtom("a.id"), core.NewAtom("eq"), core.NewAtom("b.id"),
		core.NewAtom("and"), core.NewAtom("x"), core.NewAtom("lt"), core.NewAtom("b.y")))
	if err != nil {
		t.Fatal(err)
	}
	if got != "`a`.`id` = `b`.`id` AND `x` < `b`.`y`" {
		t.Errorf("join condition = %q", got)
	}
	got, err = buildJoinCondition(covCond())
	if err != nil || got != "1=1" {
		t.Errorf("empty join condition = (%q,%v)", got, err)
	}

	cases := []struct {
		name string
		cond core.Value
	}{
		{"non-name lhs", covCond(core.NewInteger(5), core.NewAtom("eq"), core.NewAtom("b"))},
		{"incomplete", covCond(core.NewAtom("a"))},
		{"unknown op", covCond(core.NewAtom("a"), core.NewAtom("bogus"), core.NewAtom("b"))},
		{"missing rhs", covCond(core.NewAtom("a"), core.NewAtom("eq"))},
		{"non-name rhs", covCond(core.NewAtom("a"), core.NewAtom("eq"), core.NewInteger(5))},
	}
	for _, c := range cases {
		if _, err := buildJoinCondition(c.cond); err == nil {
			t.Errorf("%s: expected error, got nil", c.name)
		}
	}
}

// ---- buildOrderClause ----

func TestBuildOrderClauseForms(t *testing.T) {
	cases := []struct {
		name string
		cols core.Value
		want string
	}{
		{"positional", covCond(core.NewInteger(1), core.NewInteger(2), core.NewAtom("desc")), "1, 2 DESC"},
		{"asc nulls first", covCond(core.NewAtom("name"), core.NewAtom("asc"), core.NewAtom("nulls"), core.NewAtom("first")),
			"`name` ASC NULLS FIRST"},
		{"desc nulls last", covCond(core.NewAtom("name"), core.NewAtom("desc"), core.NewAtom("nulls"), core.NewAtom("last")),
			"`name` DESC NULLS LAST"},
		{"collate", covCond(core.NewAtom("name"), core.NewAtom("collate"), core.NewAtom("nocase")),
			"`name` COLLATE NOCASE"},
		{"multi", covCond(core.NewAtom("a"), core.NewAtom("b"), core.NewAtom("desc")), "`a`, `b` DESC"},
	}
	for _, c := range cases {
		got, err := buildOrderClause(c.cols)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("order %s = %q, want %q", c.name, got, c.want)
		}
	}

	rejects := []struct {
		name string
		cols core.Value
	}{
		{"empty", covCond()},
		{"modifier first", covCond(core.NewAtom("asc"))},
		{"nulls dangling", covCond(core.NewAtom("name"), core.NewAtom("nulls"))},
		{"nulls bogus", covCond(core.NewAtom("name"), core.NewAtom("nulls"), core.NewAtom("bogus"))},
		{"collate dangling", covCond(core.NewAtom("name"), core.NewAtom("collate"))},
		{"collate bogus", covCond(core.NewAtom("name"), core.NewAtom("collate"), core.NewAtom("bogus"))},
		{"bad element", covCond(core.NewFloat(1.5))},
	}
	for _, c := range rejects {
		if _, err := buildOrderClause(c.cols); err == nil {
			t.Errorf("%s: expected error, got nil", c.name)
		}
	}
}

// ---- buildGroupByClause ----

func TestBuildGroupByBadElement(t *testing.T) {
	if _, err := buildGroupByClause(covCond(core.NewFloat(1.5))); err == nil {
		t.Error("non-name group column: expected error, got nil")
	}
}

// ---- residual edge branches ----

func TestQueryMaterializeSQLErrors(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	people := covTableNameAge().td

	// An unknown column in WHERE surfaces the SQLite error.
	qb := NewQueryBuilder(r, people)
	qb.Where = "`nosuchcol` > 1"
	if _, err := qb.Materialize(); err == nil {
		t.Error("bad where column: expected error, got nil")
	}

	// An unknown projected column errors through the column path.
	qb2 := NewQueryBuilder(r, people)
	qb2.Cols = []columnSpec{{Name: "ghost"}}
	if _, err := qb2.Materialize(); err == nil {
		t.Error("bad projected column: expected error, got nil")
	}
}

func TestQueryClosedStoreErrors(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.HostStore(r)
	people := covTableNameAge().td
	if err := store.StoreTable("cov_closed", people); err != nil {
		t.Fatal(err)
	}
	src := people
	src.SQLite = true
	src.TableName = "cov_closed"
	r.ContextSet("cov_closed_mem", core.ValueOf(&core.Datum{Parent: core.TList, Data: covPetsTable()}))
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	// Loading a non-SQLite source fails on the closed store.
	if _, err := NewQueryBuilder(r, people).Materialize(); err == nil {
		t.Error("closed store source load: expected error, got nil")
	}

	// Loading a joined in-memory table fails.
	qbJ := NewQueryBuilder(r, src)
	qbJ.Joins = []JoinClause{{Type: "CROSS JOIN", Table: "cov_closed_mem"}}
	if _, err := qbJ.Materialize(); err == nil {
		t.Error("closed store join load: expected error, got nil")
	}

	// Loading a set-op right side fails.
	qbS := NewQueryBuilder(r, src)
	qbS.SetOps = []SetOp{{Op: "UNION", Right: NewQueryBuilder(r, people)}}
	if _, err := qbS.Materialize(); err == nil {
		t.Error("closed store set-op load: expected error, got nil")
	}

	// A plain query against the closed store fails at execution.
	if _, err := NewQueryBuilder(r, src).Materialize(); err == nil {
		t.Error("closed store query: expected error, got nil")
	}

	// The same three failure points exist on the column path.
	qbC := NewQueryBuilder(r, people)
	qbC.Cols = []columnSpec{{Name: "name"}}
	if _, err := qbC.Materialize(); err == nil {
		t.Error("closed store cols source: expected error, got nil")
	}
	qbCJ := NewQueryBuilder(r, src)
	qbCJ.Cols = []columnSpec{{Name: "name"}}
	qbCJ.Joins = []JoinClause{{Type: "JOIN", Table: "cov_totally_unknown"}}
	if _, err := qbCJ.Materialize(); err == nil {
		t.Error("cols join error: expected error, got nil")
	}
	qbCS := NewQueryBuilder(r, src)
	qbCS.Cols = []columnSpec{{Name: "name"}}
	qbCS.SetOps = []SetOp{{Op: "UNION", Right: NewQueryBuilder(r, people)}}
	if _, err := qbCS.Materialize(); err == nil {
		t.Error("cols set-op load: expected error, got nil")
	}
}

func TestMaterializeWithColumnsRawAndTemps(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	people := covTableNameAge().td

	// A raw expression without an alias projects as-is and falls back
	// to a String-typed result column.
	qb := NewQueryBuilder(r, people)
	qb.Cols = []columnSpec{{Raw: "41+1"}}
	out, err := qb.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 4 {
		t.Fatalf("raw column rows = %d, want 4", len(out.Rows))
	}
	m, _ := core.AsMap(out.Rows[0])
	cell, _ := m.Get("41+1")
	if s, _ := core.AsString(cell); s != "42" {
		t.Errorf("raw cell = %v, want 42", cell)
	}

	// Joins and set-ops load temp tables through the column path too.
	r.ContextSet("cov_mem2", core.ValueOf(&core.Datum{Parent: core.TList, Data: covOneRowStrTable("z")}))
	qb2 := NewQueryBuilder(r, people)
	qb2.Cols = []columnSpec{{Name: "name"}}
	qb2.Joins = []JoinClause{{Type: "CROSS JOIN", Table: "cov_mem2"}}
	qb2.SetOps = []SetOp{{Op: "UNION ALL", Right: NewQueryBuilder(r, covOneRowStrTable("q"))}}
	out, err = qb2.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 5 {
		t.Errorf("join+setop rows = %d, want 5 (4 cross-joined + 1 union all)", len(out.Rows))
	}
}

func TestMergedSchemaSkipsNonTableEntries(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.HostStore(r)
	people := covTableNameAge().td
	if err := store.StoreTable("cov_people3", people); err != nil {
		t.Fatal(err)
	}
	if err := store.StoreTable("cov_weird", covPetsTable()); err != nil {
		t.Fatal(err)
	}
	// The context entry for the joined name is NOT table data, so the
	// merged schema keeps only the source columns.
	r.ContextSet("cov_weird", core.NewInteger(1))
	src := people
	src.SQLite = true
	src.TableName = "cov_people3"
	qb := NewQueryBuilder(r, src)
	qb.Joins = []JoinClause{{Type: "CROSS JOIN", Table: "cov_weird"}}
	out, err := qb.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 12 {
		t.Errorf("cross join rows = %d, want 12", len(out.Rows))
	}
}

func TestResolveParenSubExprsEdges(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}

	// A list-typed value with no readable elements passes through.
	odd := core.ValueOf(&core.Datum{Parent: core.TList, Data: core.StrPayload{S: "x"}})
	if _, err := resolveParenSubExprs(r, odd, "where"); err != nil {
		t.Errorf("odd list payload: unexpected error %v", err)
	}
	// An empty list passes through.
	if _, err := resolveParenSubExprs(r, core.NewList([]core.Value{}), "where"); err != nil {
		t.Errorf("empty list: unexpected error %v", err)
	}

	// A paren group mixed with plain elements at the same level.
	got, err := resolveParenSubExprs(r, covCond(
		core.NewAtom("a"),
		core.NewOpenParen(), core.NewInteger(1), core.NewWord("add"), core.NewInteger(2), core.NewCloseParen()), "where")
	if err != nil {
		t.Fatal(err)
	}
	lst, _ := core.AsList(got)
	if lst.Len() != 2 {
		t.Fatalf("mixed list = %v", got)
	}
	if n, _ := core.AsInteger(lst.Slice()[1]); n != 3 {
		t.Errorf("paren value = %v, want 3", lst.Slice()[1])
	}

	// Nested parens are depth-counted as one outer group.
	got, err = resolveParenSubExprs(r, covCond(
		core.NewOpenParen(),
		core.NewOpenParen(), core.NewInteger(1), core.NewWord("add"), core.NewInteger(2), core.NewCloseParen(),
		core.NewWord("mul"), core.NewInteger(2),
		core.NewCloseParen()), "where")
	if err != nil {
		t.Fatal(err)
	}
	lst, _ = core.AsList(got)
	if lst.Len() != 1 {
		t.Fatalf("nested paren list = %v", got)
	}
	if n, _ := core.AsInteger(lst.Slice()[0]); n != 6 {
		t.Errorf("nested paren value = %v, want 6", lst.Slice()[0])
	}

	// A nested list carrying a broken group propagates the error.
	if _, err = resolveParenSubExprs(r, covCond(
		covCond(core.NewOpenParen(), core.NewInteger(1))), "where"); err == nil {
		t.Error("nested unmatched paren: expected error, got nil")
	}
}

func TestBuildWhereClauseNestedErrors(t *testing.T) {
	fl := covNoSQL()
	cases := []struct {
		name string
		cond core.Value
	}{
		{"not group inner error", covCond(core.NewAtom("not"), covCond(core.NewAtom("a")))},
		{"not single inner error", covCond(core.NewAtom("not"), core.NewAtom("a"))},
		{"group inner error", covCond(covCond(core.NewAtom("a")), core.NewAtom("and"), core.NewAtom("b"), core.NewAtom("eq"), core.NewInteger(1))},
		{"between bad lo", covCond(core.NewAtom("a"), core.NewAtom("between"), fl, core.NewInteger(2))},
		{"between bad hi", covCond(core.NewAtom("a"), core.NewAtom("between"), core.NewInteger(1), fl)},
		{"in bad element", covCond(core.NewAtom("a"), core.NewAtom("in"), core.NewList([]core.Value{fl}))},
		{"not between bad lo", covCond(core.NewAtom("a"), core.NewAtom("not"), core.NewAtom("between"), fl, core.NewInteger(2))},
		{"not between bad hi", covCond(core.NewAtom("a"), core.NewAtom("not"), core.NewAtom("between"), core.NewInteger(1), fl)},
		{"not in bad element", covCond(core.NewAtom("a"), core.NewAtom("not"), core.NewAtom("in"), core.NewList([]core.Value{fl}))},
	}
	for _, c := range cases {
		if _, err := buildWhereClause(c.cond, "where"); err == nil {
			t.Errorf("%s: expected error, got nil", c.name)
		}
	}
}

func TestQueryScalarAndOrderResiduals(t *testing.T) {
	// A scalar subquery row lacking the column resolves to None.
	missing := core.TableData{
		Record: covOneRowTable(core.NewInteger(1)).Record,
		Rows:   []core.Value{covEmitMap("other", core.NewInteger(1))},
	}
	v, err := scalarFromTable(missing)
	if err != nil || !core.IsNoneShape(v) {
		t.Errorf("missing scalar column = (%v,%v), want None", v, err)
	}

	// A false boolean has a SQL form: the 0 the store keeps it as.
	got, err := valueToSQL(core.NewBoolean(false))
	if err != nil || got != "0" {
		t.Errorf("false = (%q,%v), want 0", got, err)
	}

	// A bare non-list IN value with no SQL form is rejected.
	if _, err := buildInList(covNoSQL()); err == nil {
		t.Error("IN scalar with no SQL form: expected error, got nil")
	}

	// A subquery column with a cell valueToSQL rejects is declined.
	if _, err := parseColumnSpec(core.NewList([]core.Value{core.NewList([]core.Value{
		core.ValueOf(&core.Datum{Parent: core.TList, Data: covOneRowTable(covNoSQL())}), core.NewAtom("a"),
	})})); err == nil {
		t.Error("subquery cell with no SQL form: expected error, got nil")
	}

	// Word elements resolve as column names.
	clause, err := buildOrderClause(covCond(core.NewWord("age")))
	if err != nil || clause != "`age`" {
		t.Errorf("word order column = (%q,%v)", clause, err)
	}

	// Bare first/last modifiers attach to the preceding column.
	clause, err = buildOrderClause(covCond(core.NewAtom("name"), core.NewAtom("first")))
	if err != nil || clause != "`name` FIRST" {
		t.Errorf("bare first = (%q,%v)", clause, err)
	}
	clause, err = buildOrderClause(covCond(core.NewAtom("name"), core.NewAtom("last")))
	if err != nil || clause != "`name` LAST" {
		t.Errorf("bare last = (%q,%v)", clause, err)
	}
}

// TestColumnsSQL: the SQL of a column list — every column for none, else
// each column's expression, a raw one's or its quoted name, under its
// alias.
func TestColumnsSQL(t *testing.T) {
	for _, c := range []struct {
		cols []columnSpec
		want string
	}{
		{nil, "*"},
		{[]columnSpec{}, "*"},
		{[]columnSpec{{Name: "a"}, {Name: "b", Alias: "c"}}, "`a`, `b` AS `c`"},
		{[]columnSpec{{Raw: "41+1"}, {Raw: "COUNT(*)", Alias: "n"}}, "41+1, COUNT(*) AS `n`"},
	} {
		if got := columnsSQL(c.cols); got != c.want {
			t.Errorf("columnsSQL(%v) = %q, want %q", c.cols, got, c.want)
		}
	}
}

// A query whose column list is empty, not nil, selects every column, and
// its rows are typed by the whole record.
func TestMaterializeWithAnEmptyColumnList(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	qb := NewQueryBuilder(r, covTableNameAge().td)
	qb.Cols = []columnSpec{}
	out, err := qb.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 4 || out.Record.Fields.Len() != 2 {
		t.Errorf("an empty column list = %d rows / %d cols, want 4/2",
			len(out.Rows), out.Record.Fields.Len())
	}
	if keys := strings.Join(qb.SourceRecord().Fields.Keys(), ","); keys != "name,age" {
		t.Errorf("its record = %s, want name,age", keys)
	}
}

// TestQueryBuilderIsAMaterializer: a query builder rides in a
// MaterializerPayload, the lazy table every encoder and printer
// materializes when it needs rows, and gives the rows of its query; a
// query with no source refuses when it is materialized. (How an encoder
// treats a lazy table is pure/format's to test: its own
// TestEncodeTabularMaterializer.)
func TestQueryBuilderIsAMaterializer(t *testing.T) {
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	payload := func(v core.Value) core.MaterializerPayload {
		t.Helper()
		mp, ok := v.Data().(core.MaterializerPayload)
		if !ok {
			t.Fatalf("a wrapped query holds %T, not a MaterializerPayload", v.Data())
		}
		return mp
	}
	td, err := payload(wrapQB(NewQueryBuilder(r, covTableNameAge().td))).M.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	if keys := strings.Join(td.Record.Fields.Keys(), ","); keys != "name,age" || len(td.Rows) != 4 {
		t.Fatalf("materialized %d rows of %s; want the 4 rows of name,age", len(td.Rows), keys)
	}
	if name := cellText(t, td.Rows[1], "name"); name != "bob" {
		t.Errorf("row 1's name = %q, want bob", name)
	}

	// A query with no FROM refuses.
	if _, err := payload(wrapQB(newSelectBuilder(r, nil))).M.Materialize(); err == nil || !strings.Contains(err.Error(), "no FROM table") {
		t.Errorf("no-source query: %v; want its refusal", err)
	}
}

// cellText is the String under key in the row v.
func cellText(t *testing.T, v core.Value, key string) string {
	t.Helper()
	m, err := core.AsMap(v)
	if err != nil {
		t.Fatalf("row %v is not a map: %v", v, err)
	}
	c, _ := m.Get(key)
	s, err := core.AsString(c)
	if err != nil {
		t.Fatalf("%s = %v, not a String: %v", key, c, err)
	}
	return s
}
