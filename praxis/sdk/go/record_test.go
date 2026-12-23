package sdk

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The entity words over a record type (doc.go): a record type stands for
// rows it does not hold, so list, create, update and remove answer an
// empty table and load an empty Map.

func TestListRecordAllHandler(t *testing.T) {
	recType := newMap()
	result, err := listRecordAllHandler([]core.Value{recType}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

func TestListRecordFilterHandler(t *testing.T) {
	recType := newMap()
	filter := newMap("city", core.NewString("paris"))
	result, err := listRecordFilterHandler([]core.Value{recType, filter}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

func TestCreateRecordHandler(t *testing.T) {
	recType := newMap()
	table := makeEntityTable(nil)
	rec := newMap("id", core.NewString("1"), "name", core.NewString("Alice"))
	result, err := createRecordHandler([]core.Value{recType, table, rec}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

func TestLoadRecordHandler(t *testing.T) {
	recType := newMap()
	table := makeEntityTable(nil)
	filter := newMap("id", core.NewString("1"))
	result, err := loadRecordHandler([]core.Value{recType, table, filter}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Returns an empty map
	m, _ := core.AsMap(result[0])
	if m.Len() != 0 {
		t.Errorf("expected empty map, got %d keys", m.Len())
	}
}

func TestUpdateRecordHandler(t *testing.T) {
	recType := newMap()
	table := makeEntityTable(nil)
	patch := newMap("id", core.NewString("1"), "city", core.NewString("Berlin"))
	result, err := updateRecordHandler([]core.Value{recType, table, patch}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

func TestRemoveRecordHandler(t *testing.T) {
	recType := newMap()
	table := makeEntityTable(nil)
	filter := newMap("id", core.NewString("1"))
	result, err := removeRecordHandler([]core.Value{recType, table, filter}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := core.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}
