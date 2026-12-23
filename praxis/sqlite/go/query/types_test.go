package query

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	sqlite "github.com/boru-lang/boru/praxis/sqlite/go"
)

// The types a query answers in: a column reads back as the type its
// table declares, an aggregate as the type SQLite answers it in, and a
// cast as the type it names. A Boolean in a condition is the 1 or 0 the
// store keeps a Boolean as, and NULL reads back as none.

// typedRegistry answers queryRegistry's registry with two more tables:
// orders, a column of each type a stored table maps, and empty, a table
// with no rows; and flags, the column of Strings a decoded CSV file
// gives.
func typedRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r := queryRegistry(t)

	f := core.NewOrderedMap()
	f.Set("who", core.NewTypeLiteral(core.TString))
	f.Set("amount", core.NewTypeLiteral(core.TInteger))
	f.Set("paid", core.NewTypeLiteral(core.TBoolean))
	f.Set("rate", core.NewTypeLiteral(core.TFloat))
	order := func(who string, amount int64, paid bool, rate float64) core.Value {
		m := core.NewOrderedMap()
		m.Set("who", core.NewString(who))
		m.Set("amount", core.NewInteger(amount))
		m.Set("paid", core.NewBoolean(paid))
		m.Set("rate", core.NewFloat(rate))
		return core.NewMap(m)
	}
	r.ContextSet("orders", core.NewValueRaw(core.TList, core.TableData{
		Record: core.RecordTypeInfo{Fields: f},
		Rows:   []core.Value{order("Alice", 12, true, 0.5), order("Bob", 7, false, 1.25), order("Alice", 3, true, 2)},
	}))

	e := core.NewOrderedMap()
	e.Set("x", core.NewTypeLiteral(core.TInteger))
	r.ContextSet("empty", core.NewValueRaw(core.TList, core.TableData{Record: core.RecordTypeInfo{Fields: e}}))

	s := core.NewOrderedMap()
	s.Set("f", core.NewTypeLiteral(core.TString))
	flag := func(text string) core.Value {
		m := core.NewOrderedMap()
		m.Set("f", core.NewString(text))
		return core.NewMap(m)
	}
	r.ContextSet("flags", core.NewValueRaw(core.TList, core.TableData{
		Record: core.RecordTypeInfo{Fields: s},
		Rows:   []core.Value{flag("true"), flag("1"), flag("0"), flag("yes")},
	}))
	return r
}

// canonOf runs src on a typedRegistry and answers the canon of the table
// its query reads back.
func canonOf(t *testing.T, src string) string {
	t.Helper()
	result, err := runQuerySrc(t, typedRegistry(t), src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	if len(result) != 1 {
		t.Fatalf("%s: %d results, want 1", src, len(result))
	}
	td := materialize(t, result[0])
	return core.CanonValue(core.NewValueRaw(core.TList, td))
}

func checkCanon(t *testing.T, cases []struct{ src, want string }) {
	t.Helper()
	for _, c := range cases {
		if got := canonOf(t, c.src); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.src, got, c.want)
		}
	}
}

// A column reads back as the type its table declares: an Integer as an
// Integer, a Boolean as a Boolean, a Float as a Float.
func TestAColumnAnswersTheTypeItsTableDeclares(t *testing.T) {
	checkCanon(t, []struct{ src, want string }{
		{`Query.select [who amount paid rate] Query.from orders`,
			`[{who:'Alice' amount:12 paid:true rate:0.5} {who:'Bob' amount:7 paid:false rate:1.25} {who:'Alice' amount:3 paid:true rate:2.0}]`},
		{`Query.select [name age] Query.from people Query.where [age gt 28] Query.order [age]`,
			`[{name:'Alice' age:30} {name:'Carol' age:40}]`},
	})
}

// An aggregate answers in the type SQLite answers it in: count an
// Integer, avg a Float, sum an Integer over Integers and Booleans and a
// Float over Floats, and min and max a value of their column's type. Over
// no rows every aggregate but count answers none.
func TestAnAggregateAnswersTheTypeSQLiteAnswersItIn(t *testing.T) {
	checkCanon(t, []struct{ src, want string }{
		{`Query.select [[count name] [sum age] [avg age] [min name] [max age] [min city]] Query.from people`,
			`[{count_name:4 sum_age:113 avg_age:28.25 min_name:'Alice' max_age:40 min_city:'Berlin'}]`},
		{`Query.select [[sum amount] [sum rate] [sum paid] [avg paid] [min paid] [max rate] [count *]] Query.from orders`,
			`[{sum_amount:22 sum_rate:3.75 sum_paid:2 avg_paid:0.6666666666666666 min_paid:false max_rate:2.0 'count_*':3}]`},
		{`Query.select [[count x] [sum x] [avg x] [min x] [max x]] Query.from empty`,
			`[{count_x:0 sum_x:none avg_x:none min_x:none max_x:none}]`},
		{`Query.select [who [sum amount total] [avg rate mean]] Query.from orders Query.group [who] Query.order [who]`,
			`[{who:'Alice' total:15 mean:1.25} {who:'Bob' total:7 mean:1.25}]`},
		// A column of Strings, as a decoded CSV file gives, sums as
		// Floats and its min and max are Strings.
		{`Query.select [[sum f] [min f] [max f] [count f]] Query.from flags`,
			`[{sum_f:1.0 min_f:'0' max_f:'yes' count_f:4}]`},
	})
}

// A cast answers the type it names. A cast to boolean is SQLite's cast to
// INTEGER read back as true for a value that is not 0, so the text 'true'
// casts to false and the text '1' to true.
func TestACastAnswersTheTypeItNames(t *testing.T) {
	checkCanon(t, []struct{ src, want string }{
		{`Query.select [[cast age boolean] [cast age float f] [cast name integer n] [cast age string s]] Query.from people Query.limit 1`,
			`[{age:true f:30.0 n:0 s:'30'}]`},
		{`Query.select [[cast paid boolean b] [cast paid integer i] [cast rate int r]] Query.from orders`,
			`[{b:true i:1 r:0} {b:false i:0 r:1} {b:true i:1 r:2}]`},
		{`Query.select [f [cast f bool b]] Query.from flags`,
			`[{f:'true' b:false} {f:'1' b:true} {f:'0' b:false} {f:'yes' b:false}]`},
	})
}

// A Boolean in a condition, and the words true and false a clause list
// holds, are the 1 and 0 the store keeps a Boolean as, so they match a
// Boolean column. Against a column of Strings, true is the text '1'; the
// text 'true' is matched by the String 'true'.
func TestABooleanInAConditionMatchesTheStoredBoolean(t *testing.T) {
	checkCanon(t, []struct{ src, want string }{
		{`Query.select [who amount] Query.from orders Query.where [paid eq true]`,
			`[{who:'Alice' amount:12} {who:'Alice' amount:3}]`},
		{`Query.select [who] Query.from orders Query.where [paid eq false]`,
			`[{who:'Bob'}]`},
		{`Query.select [who] Query.from orders Query.where [paid neq true]`,
			`[{who:'Bob'}]`},
		{`Query.select [f] Query.from flags Query.where [f eq true]`,
			`[{f:'1'}]`},
		{`Query.select [f] Query.from flags Query.where [f eq 'true']`,
			`[{f:'true'}]`},
	})
}

// A cell a left join finds no row for is NULL, which reads back as none.
func TestANullCellReadsBackAsNone(t *testing.T) {
	r := typedRegistry(t)
	makeVisitsTable(r)
	result, err := runQuerySrc(t, r, `Query.select [name place] Query.from people Query.leftjoin visits Query.on [name eq who] Query.order [name]`)
	if err != nil {
		t.Fatal(err)
	}
	td := materialize(t, result[0])
	want := `[{name:'Alice' place:'Museum'} {name:'Bob' place:'Park'} {name:'Carol' place:none} {name:'Dave' place:none}]`
	if got := core.CanonValue(core.NewValueRaw(core.TList, td)); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	m, _ := core.AsMap(td.Rows[2])
	if place, _ := m.Get("place"); !core.IsNone(&place) {
		t.Errorf("Carol's place is %v, want none", place)
	}
}

// The record a query answers without running it (SourceRecord) types each
// column as its rows read back.
func TestSourceRecordTypesAColumnAsItsRowsReadBack(t *testing.T) {
	r := typedRegistry(t)
	result, err := runQuerySrc(t, r, `Query.select [who [count *] [sum amount] [sum rate] [sum paid] [avg amount] [min rate] [max who] [cast amount boolean b]] Query.from orders Query.group [who]`)
	if err != nil {
		t.Fatal(err)
	}
	mp, ok := result[0].Data().(core.MaterializerPayload)
	if !ok {
		t.Fatalf("the query is a %T, want a lazy query", result[0].Data())
	}
	rec := mp.M.SourceRecord()
	td := materialize(t, result[0])
	want := map[string]*core.Type{
		"who": core.TString, "count_*": core.TInteger, "sum_amount": core.TInteger,
		"sum_rate": core.TFloat, "sum_paid": core.TInteger, "avg_amount": core.TFloat,
		"min_rate": core.TFloat, "max_who": core.TString, "b": core.TBoolean,
	}
	for _, name := range rec.Fields.Keys() {
		f, _ := rec.Fields.Get(name)
		got := sqlite.FieldType(f)
		if w, ok := want[name]; !ok || !got.Equal(w) {
			t.Errorf("SourceRecord types %s as %s, want %v", name, got, w)
		}
		rf, ok := td.Record.Fields.Get(name)
		if !ok || !sqlite.FieldType(rf).Equal(got) {
			t.Errorf("the rows' record types %s as %v, SourceRecord as %s", name, rf, got)
		}
	}
	if rec.Fields.Len() != len(want) {
		t.Errorf("SourceRecord has %v, want the %d columns selected", rec.Fields.Keys(), len(want))
	}
}

// An aggregate over a column its tables do not have is typed as SQLite
// would answer it, were the column there: a sum as a Float and a min as
// a String. SQLite refuses the query when it runs.
func TestAnAggregateOverAMissingColumn(t *testing.T) {
	merged := core.RecordTypeInfo{Fields: core.NewOrderedMap()}
	if got := sqlite.FieldType(aggregateField("sum", "ghost", merged)); !got.Equal(core.TFloat) {
		t.Errorf("sum over a missing column is typed %s, want Float", got)
	}
	if got := sqlite.FieldType(aggregateField("min", "ghost", merged)); !got.Equal(core.TString) {
		t.Errorf("min over a missing column is typed %s, want String", got)
	}
}
