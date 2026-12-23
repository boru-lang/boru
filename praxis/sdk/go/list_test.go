package sdk

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// makeTable creates a table Value with the given column names and rows.
// Each row is a map with the column names as keys.
func makeTable(columns []string, rows [][]core.Value) core.Value {
	fields := core.NewOrderedMap()
	for _, col := range columns {
		fields.Set(col, core.NewTypeLiteral(core.TAny))
	}
	rec := core.RecordTypeInfo{Fields: fields}

	var rowValues []core.Value
	for _, row := range rows {
		m := core.NewOrderedMap()
		for i, col := range columns {
			m.Set(col, row[i])
		}
		rowValues = append(rowValues, core.NewMap(m))
	}

	return core.ValueOf(&core.Datum{Parent: core.TList, Data: core.TableData{
		Record: rec,
		Rows:   rowValues,
	}})
}

func TestListAllHandler(t *testing.T) {
	table := makeTable(
		[]string{"name", "age"},
		[][]core.Value{
			{core.NewString("alice"), core.NewInteger(30)},
			{core.NewString("bob"), core.NewInteger(25)},
		},
	)

	result, err := listAllHandler([]core.Value{table}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 2 {
		t.Errorf("expected 2 rows, got %d", len(list))
	}
}

func TestListFilterHandler(t *testing.T) {
	table := makeTable(
		[]string{"name", "age", "city"},
		[][]core.Value{
			{core.NewString("alice"), core.NewInteger(30), core.NewString("london")},
			{core.NewString("bob"), core.NewInteger(25), core.NewString("paris")},
			{core.NewString("carol"), core.NewInteger(30), core.NewString("london")},
		},
	)

	// Filter by city == "london"
	filter := core.NewOrderedMap()
	filter.Set("city", core.NewString("london"))

	result, err := listFilterHandler(
		[]core.Value{core.NewMap(filter), table},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 2 {
		t.Errorf("expected 2 matching rows, got %d", len(list))
	}

	// Check the names
	for _, row := range list {
		m, _ := core.AsMap(row)
		nameVal, _ := m.Get("name")
		name, _ := core.AsString(nameVal)
		if name != "alice" && name != "carol" {
			t.Errorf("unexpected name: %s", name)
		}
	}
}

func TestListFilterMultipleKeys(t *testing.T) {
	table := makeTable(
		[]string{"name", "age", "city"},
		[][]core.Value{
			{core.NewString("alice"), core.NewInteger(30), core.NewString("london")},
			{core.NewString("bob"), core.NewInteger(25), core.NewString("paris")},
			{core.NewString("carol"), core.NewInteger(30), core.NewString("paris")},
		},
	)

	// Filter by age == 30 AND city == "london"
	filter := core.NewOrderedMap()
	filter.Set("age", core.NewInteger(30))
	filter.Set("city", core.NewString("london"))

	result, err := listFilterHandler(
		[]core.Value{core.NewMap(filter), table},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 1 {
		t.Errorf("expected 1 matching row, got %d", len(list))
	}
	if len(list) > 0 {
		m, _ := core.AsMap(list[0])
		nameVal, _ := m.Get("name")
		ns, _ := core.AsString(nameVal)
		if ns != "alice" {
			t.Errorf("expected alice, got %s", ns)
		}
	}
}

func TestListFilterNoMatch(t *testing.T) {
	table := makeTable(
		[]string{"name", "age"},
		[][]core.Value{
			{core.NewString("alice"), core.NewInteger(30)},
		},
	)

	filter := core.NewOrderedMap()
	filter.Set("name", core.NewString("nobody"))

	result, err := listFilterHandler(
		[]core.Value{core.NewMap(filter), table},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 matching rows, got %d", len(list))
	}
}

func TestListFilterMissingField(t *testing.T) {
	table := makeTable(
		[]string{"name", "age"},
		[][]core.Value{
			{core.NewString("alice"), core.NewInteger(30)},
		},
	)

	// Filter on field that doesn't exist in records
	filter := core.NewOrderedMap()
	filter.Set("city", core.NewString("london"))

	result, err := listFilterHandler(
		[]core.Value{core.NewMap(filter), table},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 matching rows, got %d", len(list))
	}
}

func TestListAllEmptyTable(t *testing.T) {
	table := makeTable([]string{"name"}, nil)

	result, err := listAllHandler([]core.Value{table}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

func TestValuesEqual(t *testing.T) {
	tests := []struct {
		a, b core.Value
		want bool
	}{
		{core.NewInteger(1), core.NewInteger(1), true},
		{core.NewInteger(1), core.NewInteger(2), false},
		{core.NewString("a"), core.NewString("a"), true},
		{core.NewString("a"), core.NewString("b"), false},
		{core.NewBoolean(true), core.NewBoolean(true), true},
		{core.NewBoolean(true), core.NewBoolean(false), false},
		{core.NewAtom("x"), core.NewAtom("x"), true},
		{core.NewAtom("x"), core.NewString("x"), true},
		{core.NewString("x"), core.NewAtom("x"), true},
	}
	for i, tt := range tests {
		got := valuesEqual(tt.a, tt.b)
		if got != tt.want {
			t.Errorf("test %d: valuesEqual(%s, %s) = %v, want %v",
				i, tt.a, tt.b, got, tt.want)
		}
	}
}
