package native

import (
	"testing"
)

// --- helpers ---

func newMap(kvs ...any) Value {
	m := NewOrderedMap()
	for i := 0; i < len(kvs); i += 2 {
		m.Set(kvs[i].(string), kvs[i+1].(Value))
	}
	return NewMap(m)
}

// --- Register ---

func TestRegister(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	Register(r)
	// If we get here without panic, registration worked.
}

// --- Register functions ---

func TestRegisterFunctions(t *testing.T) {
	// After consolidation, registration is driven by a single Natives slice
	// installed via the public Register entry point. Verify each formerly
	// per-word name still resolves to a registered function with at least
	// one signature whose handler is non-nil.
	// fetch/prepare/direct moved to boru:net, so they are no longer
	// expected in the global registry.
	names := []string{
		"create", "filter", "flatten", "join", "list", "load",
		"remove", "size", "slice", "update",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			r, err := NewRegistry()
			if err != nil {
				t.Fatal(err)
			}
			Register(r)
			fn := r.Lookup(name)
			if fn == nil {
				t.Fatalf("expected word %q to be registered", name)
			}
			if len(fn.Signatures) == 0 {
				t.Error("expected at least one signature")
			}
			for i, sig := range fn.Signatures {
				if sig.DispatchHandler() == nil {
					t.Errorf("signature %d has nil handler", i)
				}
			}
		})
	}
}

// --- record handlers ---

func TestListRecordAllHandler(t *testing.T) {
	recType := newMap()
	result, err := listRecordAllHandler([]Value{recType}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

func TestListRecordFilterHandler(t *testing.T) {
	recType := newMap()
	filter := newMap("city", NewString("paris"))
	result, err := listRecordFilterHandler([]Value{recType, filter}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

func TestCreateRecordHandler(t *testing.T) {
	recType := newMap()
	table := makeEntityTable(nil)
	rec := newMap("id", NewString("1"), "name", NewString("Alice"))
	result, err := createRecordHandler([]Value{recType, table, rec}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

func TestLoadRecordHandler(t *testing.T) {
	recType := newMap()
	table := makeEntityTable(nil)
	filter := newMap("id", NewString("1"))
	result, err := loadRecordHandler([]Value{recType, table, filter}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Returns an empty map
	m, _ := AsMap(result[0])
	if m.Len() != 0 {
		t.Errorf("expected empty map, got %d keys", m.Len())
	}
}

func TestUpdateRecordHandler(t *testing.T) {
	recType := newMap()
	table := makeEntityTable(nil)
	patch := newMap("id", NewString("1"), "city", NewString("Berlin"))
	result, err := updateRecordHandler([]Value{recType, table, patch}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

func TestRemoveRecordHandler(t *testing.T) {
	recType := newMap()
	table := makeEntityTable(nil)
	filter := newMap("id", NewString("1"))
	result, err := removeRecordHandler([]Value{recType, table, filter}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := AsList(result[0])
	list := _lst.Slice()
	if len(list) != 0 {
		t.Errorf("expected 0 rows, got %d", len(list))
	}
}

// --- helpers for callback-based tests ---

func defaultRegistry(t *testing.T) *Registry {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	registerIOWords(r)
	return r
}
