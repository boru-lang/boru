package log

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A span's methods live on a home of their own (newHome). When that home
// cannot be made, the words that hand out a span answer the refusal —
// Log.span, and Log.current-span over an open span — and the check pass's
// shape of a span falls back to a bare Map carrier.
func TestSpanHomeRefused(t *testing.T) {
	failHomes(t)
	r := testRegistry(t)
	st := newState()
	if _, err := buildSpanInstance(&spanState{attrs: core.NewOrderedMap()}, st); !errors.Is(err, errHome) {
		t.Errorf("buildSpanInstance = %v, want the home's refusal", err)
	}
	span := logSpanNative(st).Signatures[0].DispatchHandler()
	if _, err := span([]core.Value{core.NewString("s"), core.NewMap(core.NewOrderedMap())}, nil, nil, r); !refusedByHome(err) {
		t.Errorf("Log.span = %v, want the home's refusal", err)
	}
	st.startSpan(r, "s", nil) // an open span, so current-span builds one
	current := logCurrentSpanNative(st).Signatures[0].DispatchHandler()
	if _, err := current(nil, nil, nil, r); !refusedByHome(err) {
		t.Errorf("Log.current-span = %v, want the home's refusal", err)
	}
	if out := spanShapeReturns(st)(nil, r); len(out) != 1 || !out[0].Parent().ConformsTo(core.TMap) {
		t.Errorf("spanShapeReturns = %v, want a bare Map carrier", out)
	}
}
