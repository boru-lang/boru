package log

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A logger's methods live on a home of their own (newHome). When that home
// cannot be made, every word that builds a logger answers the refusal —
// Log.logger, Log.with and a logger's child — and the check pass's shape
// of a logger falls back to a bare Map carrier.
func TestLoggerHomeRefused(t *testing.T) {
	r := testRegistry(t)
	st := newState()
	// With homes to be had, the constructors build.
	if _, err := buildLoggerInstance(&loggerState{name: "app", attrs: core.NewOrderedMap(), lsr: st}); err != nil {
		t.Fatalf("buildLoggerInstance: %v", err)
	}
	logH := logLoggerNative(st).Signatures[0].Impl.(*core.GoImpl).Handler
	if _, err := logH([]core.Value{core.NewString("app")}, nil, nil, r); err != nil {
		t.Fatalf("log-logger: %v", err)
	}

	failHomes(t)
	if _, err := buildLoggerInstance(&loggerState{name: "x", attrs: core.NewOrderedMap(), lsr: st}); !errors.Is(err, errHome) {
		t.Errorf("buildLoggerInstance = %v, want the home's refusal", err)
	}
	if _, err := logH([]core.Value{core.NewString("app")}, nil, nil, r); !refusedByHome(err) {
		t.Errorf("log-logger = %v, want the home's refusal", err)
	}
	withH := logWithNative(st).Signatures[0].Impl.(*core.GoImpl).Handler
	if _, err := withH([]core.Value{core.NewString("app"), core.NewMap(core.NewOrderedMap())}, nil, nil, r); !refusedByHome(err) {
		t.Errorf("log-with = %v, want the home's refusal", err)
	}
	childH := loggerChildNative(&loggerState{name: "p", attrs: core.NewOrderedMap(), lsr: st}).
		Signatures[0].Impl.(*core.GoImpl).Handler
	if _, err := childH([]core.Value{core.NewMap(core.NewOrderedMap())}, nil, nil, r); !refusedByHome(err) {
		t.Errorf("logger-child = %v, want the home's refusal", err)
	}
	if got := loggerShapeReturns(st)(nil, r); len(got) != 1 || !got[0].Parent().ConformsTo(core.TMap) {
		t.Errorf("loggerShapeReturns = %v, want a bare Map carrier", got)
	}
}
