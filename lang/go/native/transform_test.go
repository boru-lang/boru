package native

import (
	"testing"
)

func TestTransformHandlerPassthrough(t *testing.T) {
	// Transform with literal spec values passes them through.
	data := NewMap(func() *OrderedMap {
		m := NewOrderedMap()
		m.Set("a", NewInteger(1))
		return m
	}())
	spec := NewMap(func() *OrderedMap {
		m := NewOrderedMap()
		m.Set("x", NewInteger(99))
		return m
	}())

	result, err := transformHandler([]Value{spec, data}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	m, _ := AsMap(result[0])
	v, ok := m.Get("x")
	if !ok {
		t.Fatal("expected key 'x' in result")
	}
	vi, _ := AsInteger(v)
	if vi != 99 {
		t.Errorf("expected 99, got %d", vi)
	}
}

func TestTransformHandlerInject(t *testing.T) {
	// Transform with backtick path injects value from data.
	data := NewMap(func() *OrderedMap {
		m := NewOrderedMap()
		m.Set("name", NewString("Alice"))
		return m
	}())
	spec := NewMap(func() *OrderedMap {
		m := NewOrderedMap()
		m.Set("greeting", NewString("`name`"))
		return m
	}())

	result, err := transformHandler([]Value{spec, data}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := AsMap(result[0])
	v, ok := m.Get("greeting")
	if !ok {
		t.Fatal("expected key 'greeting' in result")
	}
	vs, _ := AsString(v)
	if vs != "Alice" {
		t.Errorf("expected Alice, got %s", vs)
	}
}

func TestTransformHandlerNestedPath(t *testing.T) {
	// Transform with nested backtick path.
	inner := NewOrderedMap()
	inner.Set("b", NewInteger(42))
	data := NewMap(func() *OrderedMap {
		m := NewOrderedMap()
		m.Set("a", NewMap(inner))
		return m
	}())
	spec := NewMap(func() *OrderedMap {
		m := NewOrderedMap()
		m.Set("val", NewString("`a.b`"))
		return m
	}())

	result, err := transformHandler([]Value{spec, data}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := AsMap(result[0])
	v, _ := m.Get("val")
	vi, _ := AsInteger(v)
	if vi != 42 {
		t.Errorf("expected 42, got %d", vi)
	}
}
