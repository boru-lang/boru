package sdk

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// valueToMap is the Go map of a Map's members, for an SDK call; anything
// but a Map has none.
func TestValueToMap(t *testing.T) {
	m := core.NewOrderedMap()
	m.Set("a", core.NewInteger(1))
	m.Set("b", core.NewString("x"))
	got, _ := valueToMap(core.NewMap(m), "test")
	if len(got) != 2 || got["a"] == nil || got["b"] != "x" {
		t.Errorf("valueToMap = %v", got)
	}
	if got, _ := valueToMap(core.NewTypeLiteral(core.TMap), "test"); got != nil {
		t.Error("valueToMap of a type literal should be nil")
	}
	if got, _ := valueToMap(core.NewInteger(1), "test"); got != nil {
		t.Error("valueToMap of a scalar should be nil")
	}
}
