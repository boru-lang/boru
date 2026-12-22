package native

import (
	"errors"
	"strings"
	"testing"
)

// Seam-7 coverage for log_logger.go (sub-registry init-error arms)
// (design/TEST-SEAMS.10.md). The file system's stub and policy wrapper
// moved to praxis with their tests.

func TestSeam7BuildLoggerInstanceInitError(t *testing.T) {
	r := seam5Reg(t)
	lsr := NewLogSinkRegistry()

	// Positive: with the real sub-registry, the constructors build.
	if _, err := buildLoggerInstance(&loggerState{name: "app", attrs: NewOrderedMap(), lsr: lsr}); err != nil {
		t.Fatalf("buildLoggerInstance positive: %v", err)
	}
	logH := logLoggerNative(lsr).Signatures[0].Impl.(*GoImpl).Handler
	if _, err := logH([]Value{NewString("app")}, nil, nil, r); err != nil {
		t.Fatalf("log-logger positive: %v", err)
	}

	// Swap the sub-registry constructor to fail; every buildLoggerInstance
	// consumer surfaces the init error.
	saved := newSubRegistry
	t.Cleanup(func() { newSubRegistry = saved })
	newSubRegistry = func(...func(*Registry)) (*Registry, error) { return nil, errors.New("subreg boom") }

	// buildLoggerInstance itself.
	if _, err := buildLoggerInstance(&loggerState{name: "x", attrs: NewOrderedMap(), lsr: lsr}); err == nil ||
		!strings.Contains(err.Error(), "subreg boom") {
		t.Fatalf("expected buildLoggerInstance error, got %v", err)
	}

	// Log.logger handler.
	if _, err := logH([]Value{NewString("app")}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "subreg boom") {
		t.Fatalf("expected log-logger error, got %v", err)
	}

	// Log.with handler.
	withH := logWithNative(lsr).Signatures[0].Impl.(*GoImpl).Handler
	if _, err := withH([]Value{NewString("app"), NewMap(NewOrderedMap())}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "subreg boom") {
		t.Fatalf("expected log-with error, got %v", err)
	}

	// Logger.child handler.
	childH := loggerChildNative(&loggerState{name: "p", attrs: NewOrderedMap(), lsr: lsr}).
		Signatures[0].Impl.(*GoImpl).Handler
	if _, err := childH([]Value{NewMap(NewOrderedMap())}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "child logger") {
		t.Fatalf("expected logger-child error, got %v", err)
	}

	// loggerShapeReturns falls back to a bare Map carrier on init error.
	got := loggerShapeReturns(lsr)(nil, r)
	if len(got) != 1 || !got[0].Parent().ConformsTo(TMap) {
		t.Fatalf("loggerShapeReturns fallback: %v", got)
	}
}
