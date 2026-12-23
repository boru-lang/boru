package query

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// ========================
// parseColumnSpec tests
// ========================

func TestParseColumnSpecAtoms(t *testing.T) {
	cols := core.NewList([]core.Value{core.NewAtom("name"), core.NewAtom("age")})
	specs, err := parseColumnSpec(cols)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 2 {
		t.Fatalf("expected 2 specs, got %d", len(specs))
	}
	if specs[0].Name != "name" {
		t.Errorf("expected 'name', got %q", specs[0].Name)
	}
}

func TestParseColumnSpecStrings(t *testing.T) {
	cols := core.NewList([]core.Value{core.NewString("name")})
	specs, err := parseColumnSpec(cols)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 || specs[0].Name != "name" {
		t.Errorf("expected name spec, got %+v", specs)
	}
}

func TestParseColumnSpecAlias(t *testing.T) {
	// [name, person_name] alias pair
	pair := core.NewList([]core.Value{core.NewAtom("name"), core.NewAtom("person_name")})
	cols := core.NewList([]core.Value{pair})
	specs, err := parseColumnSpec(cols)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 || specs[0].Name != "name" || specs[0].Alias != "person_name" {
		t.Errorf("expected name->person_name alias, got %+v", specs)
	}
}

func TestParseColumnSpecAggregate(t *testing.T) {
	// [count name cnt]
	agg := core.NewList([]core.Value{core.NewAtom("count"), core.NewAtom("name"), core.NewAtom("cnt")})
	cols := core.NewList([]core.Value{agg})
	specs, err := parseColumnSpec(cols)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 {
		t.Fatalf("expected 1 spec, got %d", len(specs))
	}
	if !strings.Contains(specs[0].Raw, "COUNT") {
		t.Errorf("expected COUNT in raw, got %q", specs[0].Raw)
	}
	if specs[0].Alias != "cnt" {
		t.Errorf("expected alias 'cnt', got %q", specs[0].Alias)
	}
}

func TestParseColumnSpecCountStar(t *testing.T) {
	// [count * total]
	agg := core.NewList([]core.Value{core.NewAtom("count"), core.NewAtom("*"), core.NewAtom("total")})
	cols := core.NewList([]core.Value{agg})
	specs, err := parseColumnSpec(cols)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 {
		t.Fatalf("expected 1 spec, got %d", len(specs))
	}
	if !strings.Contains(specs[0].Raw, "COUNT(*)") {
		t.Errorf("expected COUNT(*), got %q", specs[0].Raw)
	}
}

func TestParseColumnSpecCast(t *testing.T) {
	// [cast age integer age_int]
	cast := core.NewList([]core.Value{core.NewAtom("cast"), core.NewAtom("age"), core.NewAtom("integer"), core.NewAtom("age_int")})
	cols := core.NewList([]core.Value{cast})
	specs, err := parseColumnSpec(cols)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 {
		t.Fatalf("expected 1 spec, got %d", len(specs))
	}
	if !strings.Contains(specs[0].Raw, "CAST") {
		t.Errorf("expected CAST in raw, got %q", specs[0].Raw)
	}
	if specs[0].Alias != "age_int" {
		t.Errorf("expected alias 'age_int', got %q", specs[0].Alias)
	}
}

func TestParseColumnSpecCastNoAlias(t *testing.T) {
	// [cast age integer]
	cast := core.NewList([]core.Value{core.NewAtom("cast"), core.NewAtom("age"), core.NewAtom("integer")})
	cols := core.NewList([]core.Value{cast})
	specs, err := parseColumnSpec(cols)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 {
		t.Fatalf("expected 1 spec, got %d", len(specs))
	}
	if specs[0].Alias != "age" {
		t.Errorf("expected alias 'age' (default), got %q", specs[0].Alias)
	}
}

func TestParseColumnSpecSumAvgMinMax(t *testing.T) {
	for _, fn := range []string{"sum", "avg", "min", "max"} {
		agg := core.NewList([]core.Value{core.NewAtom(fn), core.NewAtom("val")})
		cols := core.NewList([]core.Value{agg})
		specs, err := parseColumnSpec(cols)
		if err != nil {
			t.Errorf("%s: %v", fn, err)
			continue
		}
		if len(specs) != 1 {
			t.Errorf("%s: expected 1 spec, got %d", fn, len(specs))
			continue
		}
		if !strings.Contains(specs[0].Raw, strings.ToUpper(fn)) {
			t.Errorf("%s: expected %s in raw, got %q", fn, strings.ToUpper(fn), specs[0].Raw)
		}
	}
}

// ========================
// nameFromValue tests
// ========================

func TestNameFromValueAtom(t *testing.T) {
	if got := nameFromValue(core.NewAtom("foo")); got != "foo" {
		t.Errorf("expected 'foo', got %q", got)
	}
}

func TestNameFromValueString(t *testing.T) {
	if got := nameFromValue(core.NewString("bar")); got != "bar" {
		t.Errorf("expected 'bar', got %q", got)
	}
}

func TestNameFromValueWord(t *testing.T) {
	if got := nameFromValue(core.NewWord("baz")); got != "baz" {
		t.Errorf("expected 'baz', got %q", got)
	}
}

func TestNameFromValueOther(t *testing.T) {
	if got := nameFromValue(core.NewInteger(42)); got != "" {
		t.Errorf("expected empty, got %q", got)
	}
}

// ========================
// boruTypenameToSQLType / sqlTypeToBoruType tests
// ========================

func TestBoruTypenameToSQLType(t *testing.T) {
	tests := map[string]string{
		"Integer": "INTEGER", "int": "INTEGER",
		"real": "REAL", "float": "REAL", "Number": "REAL",
		"text": "TEXT", "String": "TEXT",
		"Boolean": "INTEGER", "bool": "INTEGER",
	}
	for input, expected := range tests {
		if got, ok := boruTypenameToSQLType(input); !ok || got != expected {
			t.Errorf("boruTypenameToSQLType(%q) = %q, %v, want %q, true", input, got, ok, expected)
		}
	}
	// Any other name is refused, never passed on: it is the program's text,
	// and the SQL runs as written (NUR564).
	for _, input := range []string{"blob", "numeric", "varchar(10)", "", "text) as a from t; attach database 'x.db' as p; select (1"} {
		if got, ok := boruTypenameToSQLType(input); ok || got != "" {
			t.Errorf("boruTypenameToSQLType(%q) = %q, %v, want \"\", false", input, got, ok)
		}
	}
}

func TestParseColumnSpecCastUnknownType(t *testing.T) {
	// [cast age "text) as a from t; attach database 'x.db' as p; select (1"]
	typ := "text) as a from t; attach database 'x.db' as p; select (1"
	cast := core.NewList([]core.Value{core.NewAtom("cast"), core.NewAtom("age"), core.NewString(typ)})
	specs, err := parseColumnSpec(core.NewList([]core.Value{cast}))
	if err == nil || !strings.Contains(err.Error(), "cast: unknown type") {
		t.Fatalf("want the unknown-type refusal, got specs %v, error %v", specs, err)
	}
	if specs != nil {
		t.Errorf("want no specs with the refusal, got %v", specs)
	}
}

func TestSqlTypeToBoruType(t *testing.T) {
	if got := sqlTypeToBoruType("INTEGER"); !got.Equal(core.TInteger) {
		t.Errorf("expected TInteger, got %v", got)
	}
	if got := sqlTypeToBoruType("REAL"); !got.Equal(core.TFloat) {
		t.Errorf("expected TFloat, got %v", got)
	}
	if got := sqlTypeToBoruType("TEXT"); !got.Equal(core.TString) {
		t.Errorf("expected TString, got %v", got)
	}
	if got := sqlTypeToBoruType("UNKNOWN"); !got.Equal(core.TString) {
		t.Errorf("expected TString (default), got %v", got)
	}
}

// ========================
// valueToSQL tests
// ========================

func TestValueToSQLString(t *testing.T) {
	got, err := valueToSQL(core.NewString("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "'hello'" {
		t.Errorf("expected 'hello', got %q", got)
	}
}

func TestValueToSQLInt(t *testing.T) {
	got, err := valueToSQL(core.NewInteger(42))
	if err != nil {
		t.Fatal(err)
	}
	if got != "42" {
		t.Errorf("expected '42', got %q", got)
	}
}

func TestValueToSQLBool(t *testing.T) {
	got, err := valueToSQL(core.NewBoolean(true))
	if err != nil {
		t.Fatal(err)
	}
	if got != "'true'" {
		t.Errorf("expected \"'true'\", got %q", got)
	}
}

func TestValueToSQLNone(t *testing.T) {
	got, err := valueToSQL(core.ValueOf(&core.Datum{Parent: core.TNone}))
	if err != nil {
		t.Fatal(err)
	}
	if got != "NULL" {
		t.Errorf("expected 'NULL', got %q", got)
	}
}

func TestValueToSQLAtom(t *testing.T) {
	got, err := valueToSQL(core.NewAtom("foo"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "'foo'" {
		t.Errorf("expected \"'foo'\", got %q", got)
	}
}

func TestValueToSQLWord(t *testing.T) {
	got, err := valueToSQL(core.NewWord("bar"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "'bar'" {
		t.Errorf("expected \"'bar'\", got %q", got)
	}
}

func TestValueToSQLStringWithQuote(t *testing.T) {
	got, err := valueToSQL(core.NewString("it's"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "''") {
		t.Errorf("expected escaped quote, got %q", got)
	}
}

// ========================
// buildInList tests
// ========================

func TestBuildInListValues(t *testing.T) {
	inList := core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)})
	got, err := buildInList(inList)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "1") || !strings.Contains(got, "3") {
		t.Errorf("expected 1,2,3 in result, got %q", got)
	}
}

func TestBuildInListSingleValue(t *testing.T) {
	got, err := buildInList(core.NewInteger(42))
	if err != nil {
		t.Fatal(err)
	}
	if got != "42" {
		t.Errorf("expected '42', got %q", got)
	}
}

func TestBuildInListFromTableValues(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("id", core.NewTypeLiteral(core.TInteger))
	rec := core.RecordTypeInfo{Fields: fields}

	row1 := core.NewOrderedMap()
	row1.Set("id", core.NewInteger(10))
	row2 := core.NewOrderedMap()
	row2.Set("id", core.NewInteger(20))
	td := core.TableData{Record: rec, Rows: []core.Value{core.NewMap(row1), core.NewMap(row2)}}

	got, err := buildInListFromTable(td)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "10") || !strings.Contains(got, "20") {
		t.Errorf("expected 10,20 in result, got %q", got)
	}
}

func TestBuildInListFromTableEmpty(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("id", core.NewTypeLiteral(core.TInteger))
	rec := core.RecordTypeInfo{Fields: fields}
	td := core.TableData{Record: rec, Rows: nil}

	got, err := buildInListFromTable(td)
	if err != nil {
		t.Fatal(err)
	}
	if got != "NULL" {
		t.Errorf("expected 'NULL', got %q", got)
	}
}

func TestBuildInListFromTableInWhere(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("id", core.NewTypeLiteral(core.TInteger))
	rec := core.RecordTypeInfo{Fields: fields}

	row := core.NewOrderedMap()
	row.Set("id", core.NewInteger(5))
	td := core.TableData{Record: rec, Rows: []core.Value{core.NewMap(row)}}
	tdVal := core.ValueOf(&core.Datum{Parent: core.TList, Data: td})

	got, err := buildInList(tdVal)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "5") {
		t.Errorf("expected 5 in result, got %q", got)
	}
}

// ========================
// isTableOrQuery tests
// ========================

func TestIsTableOrQueryTableData(t *testing.T) {
	td := core.TableData{}
	v := core.ValueOf(&core.Datum{Parent: core.TList, Data: td})
	if !isTableOrQuery(v) {
		t.Error("expected true for TableData")
	}
}

func TestIsTableOrQueryQueryBuilder(t *testing.T) {
	qb := QueryBuilder{}
	v := core.ValueOf(&core.Datum{Parent: core.TList, Data: core.ExtensionPayload{Body: qb}})
	if !isTableOrQuery(v) {
		t.Error("expected true for QueryBuilder")
	}
}

func TestIsTableOrQueryOther(t *testing.T) {
	v := core.NewInteger(42)
	if isTableOrQuery(v) {
		t.Error("expected false for integer")
	}
}

// ========================
// scalarFromTable tests
// ========================

func TestScalarFromTableOneRow(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("x", core.NewTypeLiteral(core.TInteger))
	rec := core.RecordTypeInfo{Fields: fields}

	row := core.NewOrderedMap()
	row.Set("x", core.NewInteger(42))
	td := core.TableData{Record: rec, Rows: []core.Value{core.NewMap(row)}}

	val, err := scalarFromTable(td)
	if err != nil {
		t.Fatal(err)
	}
	_as51, _ := core.AsInteger(val)
	if !val.Parent().ConformsTo(core.TInteger) || _as51 != 42 {
		t.Errorf("expected 42, got %v", val)
	}
}

func TestScalarFromTableNoRows(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("x", core.NewTypeLiteral(core.TInteger))
	rec := core.RecordTypeInfo{Fields: fields}
	td := core.TableData{Record: rec, Rows: nil}

	val, err := scalarFromTable(td)
	if err != nil {
		t.Fatal(err)
	}
	if !core.IsNoneShape(val) {
		t.Errorf("expected None, got %v", val.Parent())
	}
}

func TestScalarFromTableMultipleRows(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("x", core.NewTypeLiteral(core.TInteger))
	rec := core.RecordTypeInfo{Fields: fields}

	row1 := core.NewOrderedMap()
	row1.Set("x", core.NewInteger(1))
	row2 := core.NewOrderedMap()
	row2.Set("x", core.NewInteger(2))
	td := core.TableData{Record: rec, Rows: []core.Value{core.NewMap(row1), core.NewMap(row2)}}

	_, err := scalarFromTable(td)
	if err == nil {
		t.Error("expected error for multiple rows")
	}
}

// ========================
// resolveScalarValue tests
// ========================

func TestResolveScalarValuePlain(t *testing.T) {
	v := core.NewInteger(42)
	got, err := resolveScalarValue(v)
	if err != nil {
		t.Fatal(err)
	}
	_as52, _ := core.AsInteger(got)
	if _as52 != 42 {
		t.Errorf("expected 42, got %v", got)
	}
}

func TestResolveScalarValueTableData(t *testing.T) {
	fields := core.NewOrderedMap()
	fields.Set("x", core.NewTypeLiteral(core.TInteger))
	rec := core.RecordTypeInfo{Fields: fields}

	row := core.NewOrderedMap()
	row.Set("x", core.NewInteger(99))
	td := core.TableData{Record: rec, Rows: []core.Value{core.NewMap(row)}}

	v := core.ValueOf(&core.Datum{Parent: core.TList, Data: td})
	got, err := resolveScalarValue(v)
	if err != nil {
		t.Fatal(err)
	}
	_as53, _ := core.AsInteger(got)
	if _as53 != 99 {
		t.Errorf("expected 99, got %v", got)
	}
}

// ========================
// buildGroupByClause tests
// ========================

func TestBuildGroupByClause(t *testing.T) {
	cols := core.NewList([]core.Value{core.NewAtom("dept"), core.NewAtom("role")})
	clause, err := buildGroupByClause(cols)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, ",") {
		t.Errorf("expected comma-separated, got %q", clause)
	}
}

func TestBuildGroupByClauseEmpty(t *testing.T) {
	cols := core.NewList([]core.Value{})
	_, err := buildGroupByClause(cols)
	if err == nil {
		t.Error("expected error for empty group by")
	}
}
