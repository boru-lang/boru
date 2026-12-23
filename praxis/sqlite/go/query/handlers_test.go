package query

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// Wave-4 coverage for the query words' handlers (words.go), called bare
// on a registry whose context store holds the fixture tables.

// ---------------------------------------------------------------------------
// Query DSL (words.go)
// ---------------------------------------------------------------------------

// w4QueryReg builds a registry with the boru:query natives registered
// bare (the same set build wraps, module.go) plus the fixture tables
// from query_cov_test.go in the context store.
func w4QueryReg(t *testing.T) *core.Registry {
	t.Helper()
	r, err := newRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	for _, n := range natives {
		r.RegisterNativeFunc(n)
	}
	r.ContextSet("people", core.NewValueRaw(core.TList, covTableNameAge().td))
	r.ContextSet("pets", core.NewValueRaw(core.TList, covPetsTable()))
	r.ContextSet("notable", core.NewInteger(42))
	return r
}

// w4Materialize forces a lazy query Value into concrete TableData.
func w4Materialize(t *testing.T, v core.Value) core.TableData {
	t.Helper()
	mp, ok := v.Data().(core.MaterializerPayload)
	if !ok {
		t.Fatalf("expected a lazy query, got %T", v.Data())
	}
	td, err := mp.M.Materialize()
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	return td
}

// w4Seed builds a fresh SELECT * builder value via the entry handler.
func w4Seed(t *testing.T, r *core.Registry) core.Value {
	t.Helper()
	out, err := selectColsHandler([]core.Value{core.NewList(nil)}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("selectColsHandler: %v", err)
	}
	return out[0]
}

// w4From attaches the named context table to a builder.
func w4From(t *testing.T, r *core.Registry, name string, b core.Value) core.Value {
	t.Helper()
	out, err := fromNameHandler([]core.Value{core.NewAtom(name), b}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("fromNameHandler(%s): %v", name, err)
	}
	return out[0]
}

func TestW4QueryClauseHandlers(t *testing.T) {
	// The clause words whose names collide with core words (where /
	// group / join and friends) are exercised through their handlers
	// directly — same args, sig order.
	r := w4QueryReg(t)
	b := w4From(t, r, "people", w4Seed(t, r))

	// where
	cond := covCond(core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(21))
	out, err := queryWhereHandler([]core.Value{cond, b}, nil, nil, r)
	if err != nil {
		t.Fatalf("where: %v", err)
	}
	if rows := len(w4Materialize(t, out[0]).Rows); rows != 2 { // 30, 25
		t.Errorf("where age>21 = %d rows, want 2", rows)
	}
	if _, err = queryWhereHandler([]core.Value{cond, core.NewInteger(9)}, nil, nil, r); err == nil {
		t.Error("where: non-builder should error")
	}
	if _, err = queryWhereHandler([]core.Value{covCond(core.NewAtom("age"), core.NewAtom("gt")), b}, nil, nil, r); err == nil {
		t.Error("where: dangling condition should error")
	}

	// group + having
	out, err = queryGroupHandler([]core.Value{covCond(core.NewAtom("age")), b}, nil, nil, r)
	if err != nil {
		t.Fatalf("group: %v", err)
	}
	grouped := out[0]
	if rows := len(w4Materialize(t, grouped).Rows); rows != 3 {
		t.Errorf("group by age = %d rows, want 3", rows)
	}
	out, err = queryHavingHandler([]core.Value{covCond(core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(21)), grouped}, nil, nil, r)
	if err != nil {
		t.Fatalf("having: %v", err)
	}
	if rows := len(w4Materialize(t, out[0]).Rows); rows != 2 {
		t.Errorf("group+having = %d rows, want 2", rows)
	}
	if _, err = queryGroupHandler([]core.Value{covCond(core.NewAtom("age")), core.NewInteger(1)}, nil, nil, r); err == nil {
		t.Error("group: non-builder should error")
	}
	if _, err = queryGroupHandler([]core.Value{covCond(core.NewInteger(1)), b}, nil, nil, r); err == nil {
		t.Error("group: non-column clause should error")
	}
	if _, err = queryHavingHandler([]core.Value{covCond(core.NewAtom("x"), core.NewAtom("gt")), b}, nil, nil, r); err == nil {
		t.Error("having: dangling condition should error")
	}
	if _, err = queryHavingHandler([]core.Value{covCond(), core.NewInteger(1)}, nil, nil, r); err == nil {
		t.Error("having: non-builder should error")
	}

	// order / limit / offset error arms
	if _, err = queryOrderHandler([]core.Value{covCond(), b}, nil, nil, r); err == nil {
		t.Error("order: empty column list should error")
	}
	if _, err = queryOrderHandler([]core.Value{covCond(core.NewAtom("age")), core.NewInteger(1)}, nil, nil, r); err == nil {
		t.Error("order: non-builder should error")
	}
	if _, err = queryLimitHandler([]core.Value{core.NewTypeLiteral(core.TInteger), b}, nil, nil, r); err == nil {
		t.Error("limit: type-literal count should error")
	}
	if _, err = queryLimitHandler([]core.Value{core.NewInteger(1), core.NewInteger(2)}, nil, nil, r); err == nil {
		t.Error("limit: non-builder should error")
	}
	if _, err = queryOffsetHandler([]core.Value{core.NewTypeLiteral(core.TInteger), b}, nil, nil, r); err == nil {
		t.Error("offset: type-literal count should error")
	}
	if _, err = queryOffsetHandler([]core.Value{core.NewInteger(1), core.NewInteger(2)}, nil, nil, r); err == nil {
		t.Error("offset: non-builder should error")
	}
	if _, err = queryDistinctHandler([]core.Value{core.NewInteger(3)}, nil, nil, r); err == nil {
		t.Error("distinct: non-builder should error")
	}
}

func TestW4QueryJoinHandlers(t *testing.T) {
	r := w4QueryReg(t)
	b := w4From(t, r, "people", w4Seed(t, r))
	joinFn := queryJoinNative("join", "JOIN")
	h := joinFn.Signatures[0].DispatchHandler()

	out, err := h([]core.Value{core.NewAtom("pets"), b}, nil, nil, r)
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	joined := out[0]
	// on: attach the join predicate, then materialize the join.
	onCond := covCond(core.NewAtom("name"), core.NewAtom("eq"), core.NewAtom("owner"))
	out, err = queryOnHandler([]core.Value{onCond, joined}, nil, nil, r)
	if err != nil {
		t.Fatalf("on: %v", err)
	}
	if rows := len(w4Materialize(t, out[0]).Rows); rows != 3 { // alice×2 + bob×1
		t.Errorf("join..on = %d rows, want 3", rows)
	}
	// using: shared-column join spelling — a self-join on the shared
	// `name` column so the SQL actually runs.
	selfJoined, err := h([]core.Value{core.NewAtom("people"), b}, nil, nil, r)
	if err != nil {
		t.Fatalf("self join: %v", err)
	}
	out, err = queryUsingHandler([]core.Value{covCond(core.NewAtom("name")), selfJoined[0]}, nil, nil, r)
	if err != nil {
		t.Fatalf("using: %v", err)
	}
	if rows := len(w4Materialize(t, out[0]).Rows); rows != 4 { // names are unique
		t.Errorf("self join using(name) = %d rows, want 4", rows)
	}

	// Negative arms.
	if _, err = h([]core.Value{core.NewTypeLiteral(core.TAtom), b}, nil, nil, r); err == nil {
		t.Error("join: non-atom table should error")
	}
	if _, err = h([]core.Value{core.NewAtom("pets"), core.NewInteger(1)}, nil, nil, r); err == nil {
		t.Error("join: non-builder should error")
	}
	if _, err = queryOnHandler([]core.Value{onCond, b}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "no preceding join") {
		t.Errorf("on without join: %v", err)
	}
	if _, err = queryOnHandler([]core.Value{covCond(core.NewAtom("a")), joined}, nil, nil, r); err == nil {
		t.Error("on: malformed condition should error")
	}
	if _, err = queryOnHandler([]core.Value{onCond, core.NewInteger(1)}, nil, nil, r); err == nil {
		t.Error("on: non-builder should error")
	}
	if _, err = queryUsingHandler([]core.Value{covCond(core.NewAtom("name")), b}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "no preceding join") {
		t.Errorf("using without join: %v", err)
	}
	if _, err = queryUsingHandler([]core.Value{covCond(core.NewInteger(1)), joined}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "expected column name") {
		t.Errorf("using non-column: %v", err)
	}
	if _, err = queryUsingHandler([]core.Value{core.NewInteger(1), joined}, nil, nil, r); err == nil {
		t.Error("using: non-list should error")
	}
	if _, err = queryUsingHandler([]core.Value{covCond(core.NewAtom("name")), core.NewInteger(1)}, nil, nil, r); err == nil {
		t.Error("using: non-builder should error")
	}
}

func TestW4QuerySetOps(t *testing.T) {
	r := w4QueryReg(t)
	left := w4From(t, r, "people", w4Seed(t, r))
	right := w4From(t, r, "people", w4Seed(t, r))
	union := querySetOpNative("union", "UNION")
	h := union.Signatures[0].DispatchHandler()

	out, err := h([]core.Value{right, left}, nil, nil, r)
	if err != nil {
		t.Fatalf("union: %v", err)
	}
	if rows := len(w4Materialize(t, out[0]).Rows); rows != 4 { // UNION dedupes
		t.Errorf("people UNION people = %d rows, want 4", rows)
	}
	all := querySetOpNative("unionall", "UNION ALL").Signatures[0].DispatchHandler()
	out, err = all([]core.Value{right, left}, nil, nil, r)
	if err != nil {
		t.Fatalf("unionall: %v", err)
	}
	if rows := len(w4Materialize(t, out[0]).Rows); rows != 8 {
		t.Errorf("people UNION ALL people = %d rows, want 8", rows)
	}
	if _, err = h([]core.Value{core.NewInteger(1), left}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "right operand") {
		t.Errorf("union bad right: %v", err)
	}
	if _, err = h([]core.Value{right, core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "left operand") {
		t.Errorf("union bad left: %v", err)
	}
}

// w4QueryRun runs src and returns the single residual value.
func w4QueryRun(t *testing.T, r *core.Registry, src string) core.Value {
	t.Helper()
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(toks)
	if err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	if len(out) != 1 {
		t.Fatalf("%q: expected 1 residual, got %d", src, len(out))
	}
	return out[0]
}

func TestW4QuerySelectFromPipeline(t *testing.T) {
	r := w4QueryReg(t)
	// SELECT * — the empty column list.
	td := w4Materialize(t, w4QueryRun(t, r, `select [] from people`))
	if len(td.Rows) != 4 {
		t.Errorf("select * from people = %d rows, want 4", len(td.Rows))
	}
	// Projection + limit + offset + distinct through the language surface.
	td = w4Materialize(t, w4QueryRun(t, r, `select [name] from people limit 2`))
	if len(td.Rows) != 2 || td.Record.Fields.Len() != 1 {
		t.Errorf("projection+limit = %d rows, %d cols", len(td.Rows), td.Record.Fields.Len())
	}
	td = w4Materialize(t, w4QueryRun(t, r, `select [age] from people distinct`))
	if len(td.Rows) != 3 { // ages 30, 20, 25, 20 → 3 distinct
		t.Errorf("distinct ages = %d rows, want 3", len(td.Rows))
	}
	td = w4Materialize(t, w4QueryRun(t, r, `select [name] from people offset 1`))
	if len(td.Rows) != 3 {
		t.Errorf("offset 1 = %d rows, want 3", len(td.Rows))
	}
	// order attaches through the language surface too (collision-free name).
	td = w4Materialize(t, w4QueryRun(t, r, `select [] from people order [age desc] limit 1`))
	if len(td.Rows) != 1 {
		t.Fatalf("order+limit = %d rows", len(td.Rows))
	}
	m, err := core.AsMap(td.Rows[0])
	if err != nil || m == nil {
		t.Fatal("row is not a map")
	}
	// Integer columns round-trip SQLite as numerics; accept 30 / 30.0.
	if v, _ := m.Get("age"); !strings.HasPrefix(core.FormatForPrint(v), "30") {
		t.Errorf("top age = %v, want 30", v)
	}
}

func TestW4QueryFromErrors(t *testing.T) {
	r := w4QueryReg(t)
	for _, c := range []struct{ src, substr string }{
		{`select [] from missing`, "unknown table"},
		{`select [] from notable`, "not a table"},
	} {
		toks, err := parser.Parse(c.src)
		if err != nil {
			t.Fatal(err)
		}
		_, err = core.NewTop(r).Run(toks)
		if err == nil || !strings.Contains(err.Error(), c.substr) {
			t.Errorf("%q: error %v, want %q", c.src, err, c.substr)
		}
	}
}
