package sdk

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// makeEntityTable creates a table with id, name, city columns for entity tests.
func makeEntityTable(rows [][]core.Value) core.Value {
	return makeTable(
		[]string{"id", "name", "city"},
		rows,
	)
}

func TestCreateHandler(t *testing.T) {
	table := makeEntityTable([][]core.Value{
		{core.NewString("1"), core.NewString("Alice"), core.NewString("London")},
	})

	rec := core.NewOrderedMap()
	rec.Set("id", core.NewString("2"))
	rec.Set("name", core.NewString("Bob"))
	rec.Set("city", core.NewString("Paris"))

	result, err := createHandler([]core.Value{core.NewMap(rec), table}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	rows := _lst.Slice()
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	m, _ := core.AsMap(rows[1])
	v, _ := m.Get("name")
	vs, _ := core.AsString(v)
	if vs != "Bob" {
		t.Errorf("expected Bob, got %s", vs)
	}
}

func TestCreateHandlerDuplicateId(t *testing.T) {
	table := makeEntityTable([][]core.Value{
		{core.NewString("1"), core.NewString("Alice"), core.NewString("London")},
	})

	rec := core.NewOrderedMap()
	rec.Set("id", core.NewString("1"))
	rec.Set("name", core.NewString("Bob"))

	_, err := createHandler([]core.Value{core.NewMap(rec), table}, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for duplicate id")
	}
}

func TestCreateHandlerNoId(t *testing.T) {
	table := makeEntityTable(nil)

	rec := core.NewOrderedMap()
	rec.Set("name", core.NewString("Bob"))

	_, err := createHandler([]core.Value{core.NewMap(rec), table}, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestLoadHandler(t *testing.T) {
	table := makeEntityTable([][]core.Value{
		{core.NewString("1"), core.NewString("Alice"), core.NewString("London")},
		{core.NewString("2"), core.NewString("Bob"), core.NewString("Paris")},
	})

	filter := core.NewOrderedMap()
	filter.Set("id", core.NewString("2"))

	result, err := loadHandler([]core.Value{core.NewMap(filter), table}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	m, _ := core.AsMap(result[0])
	v, _ := m.Get("name")
	vs, _ := core.AsString(v)
	if vs != "Bob" {
		t.Errorf("expected Bob, got %s", vs)
	}
}

func TestLoadHandlerNotFound(t *testing.T) {
	table := makeEntityTable([][]core.Value{
		{core.NewString("1"), core.NewString("Alice"), core.NewString("London")},
	})

	filter := core.NewOrderedMap()
	filter.Set("id", core.NewString("99"))

	_, err := loadHandler([]core.Value{core.NewMap(filter), table}, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for not found")
	}
}

func TestUpdateHandler(t *testing.T) {
	table := makeEntityTable([][]core.Value{
		{core.NewString("1"), core.NewString("Alice"), core.NewString("London")},
		{core.NewString("2"), core.NewString("Bob"), core.NewString("Paris")},
	})

	patch := core.NewOrderedMap()
	patch.Set("id", core.NewString("1"))
	patch.Set("city", core.NewString("Berlin"))

	result, err := updateHandler([]core.Value{core.NewMap(patch), table}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	rows := _lst.Slice()
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	// Check first row was updated.
	m, _ := core.AsMap(rows[0])
	city, _ := m.Get("city")
	cs, _ := core.AsString(city)
	if cs != "Berlin" {
		t.Errorf("expected Berlin, got %s", cs)
	}
	// Name should be preserved.
	name, _ := m.Get("name")
	ns, _ := core.AsString(name)
	if ns != "Alice" {
		t.Errorf("expected Alice, got %s", ns)
	}
	// Second row should be unchanged.
	m2, _ := core.AsMap(rows[1])
	city2, _ := m2.Get("city")
	cs2, _ := core.AsString(city2)
	if cs2 != "Paris" {
		t.Errorf("expected Paris, got %s", cs2)
	}
}

func TestUpdateHandlerNotFound(t *testing.T) {
	table := makeEntityTable([][]core.Value{
		{core.NewString("1"), core.NewString("Alice"), core.NewString("London")},
	})

	patch := core.NewOrderedMap()
	patch.Set("id", core.NewString("99"))
	patch.Set("city", core.NewString("Berlin"))

	_, err := updateHandler([]core.Value{core.NewMap(patch), table}, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for not found")
	}
}

func TestUpdateHandlerNoId(t *testing.T) {
	table := makeEntityTable(nil)

	patch := core.NewOrderedMap()
	patch.Set("city", core.NewString("Berlin"))

	_, err := updateHandler([]core.Value{core.NewMap(patch), table}, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestRemoveHandler(t *testing.T) {
	table := makeEntityTable([][]core.Value{
		{core.NewString("1"), core.NewString("Alice"), core.NewString("London")},
		{core.NewString("2"), core.NewString("Bob"), core.NewString("Paris")},
		{core.NewString("3"), core.NewString("Carol"), core.NewString("Berlin")},
	})

	filter := core.NewOrderedMap()
	filter.Set("id", core.NewString("2"))

	result, err := removeHandler([]core.Value{core.NewMap(filter), table}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	rows := _lst.Slice()
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	// Verify Bob is gone.
	for _, row := range rows {
		m, _ := core.AsMap(row)
		v, _ := m.Get("name")
		vs, _ := core.AsString(v)
		if vs == "Bob" {
			t.Error("Bob should have been removed")
		}
	}
}

func TestRemoveHandlerNotFound(t *testing.T) {
	table := makeEntityTable([][]core.Value{
		{core.NewString("1"), core.NewString("Alice"), core.NewString("London")},
	})

	filter := core.NewOrderedMap()
	filter.Set("id", core.NewString("99"))

	_, err := removeHandler([]core.Value{core.NewMap(filter), table}, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for not found")
	}
}

func TestRemoveHandlerNoId(t *testing.T) {
	table := makeEntityTable(nil)

	filter := core.NewOrderedMap()
	filter.Set("name", core.NewString("Alice"))

	_, err := removeHandler([]core.Value{core.NewMap(filter), table}, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}
