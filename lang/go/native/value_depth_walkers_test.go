package native

// The query builder's walkers count their depth (NUR535): its clause
// lists and its set operations. (The other walkers that count their depth
// are tested where their words are: `write` in
// praxis/go/modules/io/depth_test.go; `send`'s test of a message in
// praxis/go/process/send_depth_test.go; `await`'s test of a value in
// praxis/go/modules/timeutil/await_depth_test.go; `xml-text` in
// pure/go/xml_test.go; the scalar ops over a Micron's fields, `unify`'s
// fold test, the array words and the generic `walk` in
// pure/go/scalar_ops_test.go, unify_test.go, array_depth_test.go and
// walk_test.go; the emit encoders in pure/format/go/depth_test.go.) Before
// the count each recursed as deep as its input went, and a flex container
// written into itself has no end: one deep enough ran the Go stack out,
// which ends the process. A walk whose answer is the walk raises the
// refusal, `evaluation_limit`, counted once, and answers nothing it made
// from part of the value.

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// leafList is leaf inside n lists.
func leafList(n int, leaf Value) Value {
	v := leaf
	for i := 0; i < n; i++ {
		v = NewList([]Value{v})
	}
	return v
}

// refusedWith runs f and reports whether it raised the refusal, counted
// once.
func refusedWith(f func() error) bool {
	var err error
	return refusedOnce(func() { err = f() }) && core.IsValueTooDeep(err)
}

// ---- the query builder ----

// The clause lists nest as deep as a program builds them: a condition
// group and a column list past the bound are refused, and the refusal goes
// up from the word as it is (a native's error is read as a boru error only
// unwrapped).
func TestQueryClauseDepth(t *testing.T) {
	r := w9Reg(t)
	cond := NewList([]Value{NewAtom("a"), NewAtom("eq"), NewInteger(1)})
	group := func(levels int) Value {
		v := cond
		for i := 0; i < levels; i++ {
			v = NewList([]Value{v})
		}
		return v
	}
	if clause, err := buildWhereClause(group(core.MaxValueDepth), "where"); err != nil || !strings.Contains(clause, "`a` = 1") {
		t.Errorf("a condition group at the bound = %.40q, %v", clause, err)
	}
	if !refusedWith(func() error { _, err := buildWhereClause(group(core.MaxValueDepth+1), "where"); return err }) {
		t.Error("a condition group past the bound: want the refusal, counted once")
	}
	negated := NewList([]Value{NewAtom("not"), group(core.MaxValueDepth)})
	if !refusedWith(func() error { _, err := buildWhereClause(negated, "where"); return err }) {
		t.Error("a negated group past the bound: want the refusal, counted once")
	}
	if _, err := resolveParenSubExprs(r, group(core.MaxValueDepth), "where"); err != nil {
		t.Errorf("resolving a group at the bound: %v", err)
	}
	if !refusedWith(func() error { _, err := resolveParenSubExprs(r, group(core.MaxValueDepth+1), "where"); return err }) {
		t.Error("resolving a group past the bound: want the refusal, counted once")
	}

	table := wrapQB(NewQueryBuilder(r, covTableNameAge().td))
	for name, run := range map[string]func() error{
		"where": func() error {
			_, err := queryWhereHandler([]Value{group(core.MaxValueDepth + 1), table}, nil, nil, r)
			return err
		},
		"having": func() error {
			_, err := queryHavingHandler([]Value{group(core.MaxValueDepth + 1), table}, nil, nil, r)
			return err
		},
		"select": func() error {
			_, err := selectColsHandler([]Value{group(core.MaxValueDepth + 1)}, nil, nil, r)
			return err
		},
	} {
		err := run()
		if be, ok := err.(*BoruError); !ok || !core.IsValueTooDeep(be) {
			t.Errorf("%s of a list past the bound: %v; want the refusal, unwrapped", name, err)
		}
	}
	// Any other failure keeps the word's name.
	_, err := queryWhereHandler([]Value{NewList([]Value{NewAtom("a"), NewAtom("eq")}), table}, nil, nil, r)
	if err == nil || !strings.HasPrefix(err.Error(), "where: ") {
		t.Errorf("an incomplete condition: %v; want the where error", err)
	}
}

// A set operation's right-hand side is a query, which may carry set
// operations of its own: a query whose set operations nest past the bound
// is refused when it runs, and one at the bound runs.
func TestQuerySetOpDepth(t *testing.T) {
	r := w9Reg(t)
	src := covTableNameAge().td
	nested := func(levels int) QueryBuilder {
		qb := NewQueryBuilder(r, src)
		for i := 0; i < levels; i++ {
			outer := NewQueryBuilder(r, src)
			outer.SetOps = []SetOp{{Op: "UNION", Right: qb}}
			qb = outer
		}
		return qb
	}
	var w valueWalk
	at := nested(core.MaxValueDepth)
	if sql := at.buildSQL(&w, "t", "*"); w.Over() || strings.Count(sql, "UNION") != core.MaxValueDepth {
		t.Errorf("set operations at the bound: over %v, %d unions", w.Over(), strings.Count(sql, "UNION"))
	}
	past := nested(core.MaxValueDepth + 1)
	if !refusedWith(func() error { _, err := past.materializeAll(); return err }) {
		t.Error("running set operations past the bound: want the refusal, counted once")
	}
	if !refusedWith(func() error { _, err := past.MaterializeWithColumns(nil); return err }) {
		t.Error("running set operations past the bound with columns: want the refusal, counted once")
	}
}
