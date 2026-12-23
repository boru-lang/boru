package query

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
)

// A query answers what its clauses say, each time it is read. A joined
// table, a set operation's right-hand side and a query given to `from` are
// each read whole, as written. A value in a condition is written as SQL
// reads it: a Float as a REAL, and none as NULL. A parenthesised
// expression in a clause runs, as a group does anywhere else, and the
// clause reads what it answers.

// canonOn runs src on r and answers the canon of the table its query reads
// back, read reads times: each read must answer the same.
func canonOn(t *testing.T, r *core.Registry, src string, reads int) string {
	t.Helper()
	result, err := runQuerySrc(t, r, src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	if len(result) != 1 {
		t.Fatalf("%s: %d results, want 1", src, len(result))
	}
	first := ""
	for read := 1; read <= reads; read++ {
		got := core.CanonValue(core.NewValueRaw(core.TList, materialize(t, result[0])))
		if read == 1 {
			first = got
		} else if got != first {
			t.Errorf("%s: read %d answers %s; read 1 answered %s", src, read, got, first)
		}
	}
	return first
}

// checkReads runs each case's src on a typedRegistry of its own and
// requires its query to answer want, the same each of three reads.
func checkReads(t *testing.T, cases []struct{ src, want string }) {
	t.Helper()
	for _, c := range cases {
		if got := canonOn(t, typedRegistry(t), c.src, 3); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.src, got, c.want)
		}
	}
}

// A query that joins a table its program holds, not the store, answers the
// same each time it is read, and the joined table's columns read back as
// the types that table declares. (The table went into the store under a
// temporary name, which the query kept in place of the name the program
// joined it by: a second read found no table of that name, and the
// answer's record, which reads a column's type from the program's table,
// found no table to read it from and typed every joined column a String.)
func TestAJoinedQueryAnswersTheSameEachTimeItIsRead(t *testing.T) {
	r := typedRegistry(t)
	for _, c := range []struct{ src, want string }{
		{`Query.select [name amount paid rate] Query.from people Query.join orders Query.on [name eq who] Query.order [amount]`,
			`[{name:'Alice' amount:3 paid:true rate:2.0} {name:'Bob' amount:7 paid:false rate:1.25} {name:'Alice' amount:12 paid:true rate:0.5}]`},
		{`Query.select [] Query.from people Query.join orders Query.on [name eq who] Query.where [amount lt 10] Query.order [amount]`,
			`[{name:'Alice' age:30 city:'London' who:'Alice' amount:3 paid:true rate:2.0} {name:'Bob' age:25 city:'Paris' who:'Bob' amount:7 paid:false rate:1.25}]`},
	} {
		if got := canonOn(t, r, c.src, 3); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.src, got, c.want)
		}
	}
}

// A set operation's right-hand side is read whole: it selects its own
// columns from its own tables, and its order, limit and set operations are
// its own. (It selected every column, so a set operation over two queries
// that select their columns was refused by SQLite, the two sides' counts
// differing; its order and limit were written as the compound's, which
// SQLite refuses; and its own set operations were read with the outer
// one's, from the left.)
func TestASetOperationReadsItsRightHandSideWhole(t *testing.T) {
	london := `Query.select [name] Query.from people Query.where [city eq 'London']`
	checkReads(t, []struct{ src, want string }{
		{london + ` Query.union (Query.select [name] Query.from people Query.where [city eq 'Berlin']) Query.order [name]`,
			`[{name:'Alice'} {name:'Carol'} {name:'Dave'}]`},
		// The right-hand side's order and limit choose its row: the youngest.
		{london + ` Query.union (Query.select [name] Query.from people Query.order [age] Query.limit 1) Query.order [name]`,
			`[{name:'Alice'} {name:'Carol'} {name:'Dave'}]`},
		{london + ` Query.union (Query.select [name] Query.from people Query.order [age] Query.limit 1 Query.offset 1) Query.order [name]`,
			`[{name:'Alice'} {name:'Bob'} {name:'Carol'}]`},
		// London, and everyone under 30: not London and everyone, less
		// those 30 and over.
		{london + ` Query.union (Query.select [name] Query.from people Query.except (Query.select [name] Query.from people Query.where [age gte 30])) Query.order [name]`,
			`[{name:'Alice'} {name:'Bob'} {name:'Carol'} {name:'Dave'}]`},
		// Columns that differ in type read back by the left-hand side's.
		{`Query.select [who amount] Query.from orders Query.where [paid eq true] Query.unionall (Query.select [who amount] Query.from orders Query.where [paid eq false]) Query.order [amount]`,
			`[{who:'Alice' amount:3} {who:'Bob' amount:7} {who:'Alice' amount:12}]`},
	})
	// A right-hand side with no table is refused.
	r := typedRegistry(t)
	result, err := runQuerySrc(t, r, `Query.select [name] Query.from people Query.union (Query.select [name])`)
	if err != nil {
		t.Fatal(err)
	}
	mp, _ := result[0].Data().(core.MaterializerPayload)
	if _, err := mp.M.Materialize(); err == nil || !strings.Contains(err.Error(), "query has no FROM table") {
		t.Errorf("a right-hand side with no table: %v; want the refusal", err)
	}
}

// A query given to from is read as it stands, with every clause it has.
// (Only its table was read: its conditions, columns, order and limit were
// dropped.)
func TestFromAQueryReadsItWhole(t *testing.T) {
	checkReads(t, []struct{ src, want string }{
		{`Query.select [name] Query.from (Query.select [] Query.from people Query.where [age gt 28]) Query.order [name]`,
			`[{name:'Alice'} {name:'Carol'}]`},
		{`Query.select [] Query.from (Query.select [name] Query.from people Query.order [age] Query.limit 2) Query.order [name]`,
			`[{name:'Bob'} {name:'Dave'}]`},
		{`Query.select [[sum amount total]] Query.from (Query.select [] Query.from orders Query.where [paid eq true])`,
			`[{total:15}]`},
	})
	// One that fails is refused by from.
	r := typedRegistry(t)
	_, err := runQuerySrc(t, r, `Query.select [] Query.from (Query.select [] Query.from people Query.where [nosuch eq 1])`)
	if err == nil || !strings.Contains(err.Error(), "from: ") || !strings.Contains(err.Error(), "nosuch") {
		t.Errorf("from a query that fails: %v; want from's refusal", err)
	}
}

// A Float in a condition is the REAL SQLite compares the column with.
// (A Float was refused: "unsupported value type in condition".)
func TestAFloatInAConditionIsAReal(t *testing.T) {
	checkReads(t, []struct{ src, want string }{
		{`Query.select [who rate] Query.from orders Query.where [rate gt 1.0] Query.order [rate]`,
			`[{who:'Bob' rate:1.25} {who:'Alice' rate:2.0}]`},
		{`Query.select [who] Query.from orders Query.where [rate eq 2.0]`,
			`[{who:'Alice'}]`},
		{`Query.select [who amount] Query.from orders Query.where [amount between 6.5 12.0] Query.order [amount]`,
			`[{who:'Bob' amount:7} {who:'Alice' amount:12}]`},
		{`Query.select [who] Query.from orders Query.where [rate in [0.5 2.0]] Query.order [rate]`,
			`[{who:'Alice'} {who:'Alice'}]`},
	})
}

// A parenthesised expression in a clause runs, as a group does elsewhere,
// and the clause reads what it answers: a value; or a query, which a
// condition reads as the one value it answers, or after in as its first
// column's values, and which a column list reads as a column of the one
// value it answers. (No parenthesised expression ran: every one was
// refused, as a value with no SQL form.)
func TestAParenthesisedExpressionInAClauseRuns(t *testing.T) {
	checkReads(t, []struct{ src, want string }{
		{`Query.select [name] Query.from people Query.where [age eq (29 add 1)]`,
			`[{name:'Alice'}]`},
		{`Query.select [name] Query.from people Query.where [age gt (Query.select [[avg age]] Query.from people)] Query.order [name]`,
			`[{name:'Alice'} {name:'Carol'}]`},
		{`Query.select [name] Query.from people Query.where [age in (Query.select [age] Query.from people Query.where [city eq 'London'])] Query.order [name]`,
			`[{name:'Alice'} {name:'Carol'}]`},
		{`Query.select [who] Query.from orders Query.where [who eq (Query.select [name] Query.from people Query.order [age] Query.limit 1 Query.offset 1)]`,
			`[{who:'Bob'}]`},
		{`Query.select [name [(Query.select [[count name]] Query.from people) n] [(Query.select [[avg age]] Query.from people) mean]] Query.from people Query.order [age] Query.limit 1`,
			`[{name:'Dave' n:4 mean:28.25}]`},
		{`Query.select [[count name n]] Query.from people Query.group [city] Query.having [n gt (0 add 1)]`,
			`[{n:2}]`},
	})
	// One that fails is refused by its word.
	r := typedRegistry(t)
	_, err := runQuerySrc(t, r, `Query.select [name] Query.from people Query.where [age eq (1 div 0)]`)
	if err == nil || !strings.Contains(err.Error(), "where: query subexpression: ") || !strings.Contains(err.Error(), "division by zero") {
		t.Errorf("a parenthesised expression that fails: %v; want where's refusal", err)
	}
}

// none in a condition is NULL, as the store binds it: eq none asks IS
// NULL and neq none IS NOT NULL, as is null and is not null do. (eq none
// wrote = NULL, which SQL finds nothing against.) A query that answers
// none is SQL's NULL, compared as SQL compares it.
func TestNoneInAConditionIsNull(t *testing.T) {
	r := typedRegistry(t)
	makeVisitsTable(r)
	from := `Query.select [name] Query.from people Query.leftjoin visits Query.on [name eq who] Query.where `
	for _, c := range []struct{ cond, want string }{
		{`[place eq none]`, `[{name:'Carol'} {name:'Dave'}]`},
		{`[place is null]`, `[{name:'Carol'} {name:'Dave'}]`},
		{`[place eq (none)]`, `[{name:'Carol'} {name:'Dave'}]`},
		{`[place neq none]`, `[{name:'Alice'} {name:'Bob'}]`},
		{`[not place eq none]`, `[{name:'Alice'} {name:'Bob'}]`},
		{`[place eq none or name eq 'Bob']`, `[{name:'Bob'} {name:'Carol'} {name:'Dave'}]`},
		{`[place eq (Query.select [[max x]] Query.from empty)]`, `[]`},
	} {
		src := from + c.cond + ` Query.order [name]`
		if got := canonOn(t, r, src, 1); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", src, got, c.want)
		}
	}
}

// A read leaves the store as it found it: the tables it puts in the store
// for the run are dropped after it, and a table the store holds already,
// whatever name the program's context gives it, is read where it is, not
// copied. (The store numbers the temporary tables it makes, so the next
// one is _tmp_1 only when no read made one.)
func TestAReadLeavesTheStoreAsItFoundIt(t *testing.T) {
	// people and orders are the program's, not the store's: each read
	// stores them for the run, and drops them after.
	r := typedRegistry(t)
	canonOn(t, r, `Query.select [name amount] Query.from people Query.join orders Query.on [name eq who]`, 2)
	store := sqlite.HostStore(r)
	for _, name := range []string{"_tmp_1", "_tmp_2", "_tmp_3", "_tmp_4"} {
		if store.HasTable(name) {
			t.Errorf("after two reads the store still holds %s", name)
		}
	}

	// staff and sales name tables the store holds, as people and orders.
	r = typedRegistry(t)
	store = sqlite.HostStore(r)
	held := func(program, stored string) {
		t.Helper()
		v, _ := core.ContextStoreLookup(r, program)
		td := v.Data().(core.TableData)
		if err := store.StoreTable(stored, td); err != nil {
			t.Fatal(err)
		}
		r.ContextSet(map[string]string{"people": "staff", "orders": "sales"}[program],
			core.NewValueRaw(core.TList, core.TableData{Record: td.Record, SQLite: true, TableName: stored}))
	}
	held("people", "held_people")
	held("orders", "held_orders")
	const want = `[{name:'Alice' amount:3} {name:'Bob' amount:7} {name:'Alice' amount:12}]`
	if got := canonOn(t, r, `Query.select [name amount] Query.from staff Query.join sales Query.on [name eq who] Query.order [amount]`, 2); got != want {
		t.Errorf("a join of tables the store holds:\n got %s\nwant %s", got, want)
	}
	name, err := store.StoreTempTable(covPetsTable())
	if err != nil {
		t.Fatal(err)
	}
	if name != "_tmp_1" {
		t.Errorf("the next temporary table is %s, so a read copied a table the store holds; want _tmp_1", name)
	}
}
