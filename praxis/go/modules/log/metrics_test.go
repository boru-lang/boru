package log

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A measurement's attributes are a map: anything else reads as an empty
// one, and a map passes through.
func TestAttrsOrEmpty(t *testing.T) {
	got := attrsOrEmpty(core.NewInteger(1))
	if m, _ := core.AsMap(got); !got.Parent().ConformsTo(core.TMap) || m == nil || m.Len() != 0 {
		t.Fatalf("attrsOrEmpty(1) = %v, want an empty Map", got)
	}
	om := core.NewOrderedMap()
	om.Set("a", core.NewInteger(1))
	if m, _ := core.AsMap(attrsOrEmpty(core.NewMap(om))); m == nil || m.Len() != 1 {
		t.Fatalf("attrsOrEmpty(map) = %v, want the map", m)
	}
}

// An instrument's method lives on a home of its own (newHome). When that
// home cannot be made, the instrument's constructor answers the refusal
// and its check-pass shape falls back to a bare Map carrier.
func TestInstrumentHomeRefused(t *testing.T) {
	r := testRegistry(t)
	if got := instrumentCtor("log-counter", "counter", newState()).Signatures[0].ReturnsFn([]core.Value{core.NewString("x")}, r); len(got) != 1 || !core.IsConcrete(&got[0]) {
		t.Fatalf("the counter's shape = %v, want the concrete instrument", got)
	}
	failHomes(t)
	if _, err := buildInstrumentInstance(&instrumentState{kind: "counter"}); !errors.Is(err, errHome) {
		t.Errorf("buildInstrumentInstance = %v, want the home's refusal", err)
	}
	n := instrumentCtor("log-counter", "counter", newState())
	if got := n.Signatures[0].ReturnsFn([]core.Value{core.NewString("x")}, r); len(got) != 1 || !got[0].Parent().ConformsTo(core.TMap) {
		t.Errorf("the counter's shape = %v, want a bare Map carrier", got)
	}
	if _, err := n.Signatures[0].Impl.(*core.GoImpl).Handler([]core.Value{core.NewString("x")}, nil, nil, r); !refusedByHome(err) {
		t.Errorf("log-counter = %v, want the home's refusal", err)
	}
}
