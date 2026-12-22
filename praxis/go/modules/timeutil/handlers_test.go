package timeutil

// Direct calls into the handlers of await (its options) and cancel (a
// handle of the wrong kind), moved from lang/go/native's coverage suites.

import (
	core "github.com/boru-lang/boru/core/go"

	"strings"
	"testing"
)

func TestAwaitOpts(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	empty := core.NewList([]core.Value{})

	// Options value with a String mode.
	fields := core.NewOrderedMap()
	fields.Set("mode", core.NewString("all"))
	out, herr := awaitWithOptsHandler([]core.Value{core.NewOptionsType(fields), empty}, nil, nil, r)
	if herr != nil || len(out) != 1 {
		t.Fatalf("await opts(String mode) = %v, %v", out, herr)
	}

	// Plain map with an Atom mode.
	om := core.NewOrderedMap()
	om.Set("mode", core.NewAtom("first"))
	if _, herr = awaitWithOptsHandler([]core.Value{core.NewMap(om), empty}, nil, nil, r); herr != nil {
		t.Fatalf("await opts(map Atom mode): %v", herr)
	}

	// Plain map with a String mode.
	om2 := core.NewOrderedMap()
	om2.Set("mode", core.NewString("any"))
	if _, herr = awaitWithOptsHandler([]core.Value{core.NewMap(om2), empty}, nil, nil, r); herr != nil {
		t.Fatalf("await opts(map String mode): %v", herr)
	}

	// A map without a mode defaults to "all".
	if _, herr = awaitWithOptsHandler([]core.Value{core.NewMap(core.NewOrderedMap()), empty}, nil, nil, r); herr != nil {
		t.Fatalf("await opts(no mode): %v", herr)
	}

	// An unknown mode with work to do is an error.
	om3 := core.NewOrderedMap()
	om3.Set("mode", core.NewString("bogus"))
	one := core.NewList([]core.Value{core.NewInteger(1)})
	if _, herr = awaitWithOptsHandler([]core.Value{core.NewMap(om3), one}, nil, nil, r); herr == nil ||
		!strings.Contains(herr.Error(), "unknown mode") {
		t.Errorf("await bogus mode err = %v, want 'unknown mode'", herr)
	}

	// A type-literal parallels list is rejected.
	if _, herr = doAwait(r, "all", core.NewTypeLiteral(core.TList)); herr == nil ||
		!strings.Contains(herr.Error(), "concrete list") {
		t.Errorf("doAwait(type literal) err = %v, want 'concrete list'", herr)
	}
}

func TestCancelHandlersWrongType(t *testing.T) {
	r := wordsRegistry(t)
	// cancelTimeoutHandler: non-Timeout (678.9,680.3).
	if _, err := cancelTimeoutHandler([]core.Value{core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "not a Timeout") {
		t.Fatalf("cancelTimeoutHandler wrong type: %v", err)
	}
	// cancelIntervalofHandler: non-Interval (692.9,694.3).
	if _, err := cancelIntervalofHandler([]core.Value{core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "not an Interval") {
		t.Fatalf("cancelIntervalofHandler wrong type: %v", err)
	}
}
