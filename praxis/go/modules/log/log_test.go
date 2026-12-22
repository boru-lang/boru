package log

import (
	"strings"
	"testing"
	"time"
)

// Module stamps its records from the wall clock: a record emitted through
// it carries an instant between the two either side of the emission.
func TestModuleStampsTheWallClock(t *testing.T) {
	r, err := newTestRegistry(Module())
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now()
	runLog(t, r, `import "boru:log" ; Log.add-sink memory/q ; Log.remove-sink console/q ; Log.info "now"`)
	after := time.Now()
	recs := HostSinks(r).Captured()
	if len(recs) != 1 {
		t.Fatalf("captured %d records, want 1", len(recs))
	}
	if ts := recs[0].Timestamp; ts.Before(before) || ts.After(after) {
		t.Errorf("the record's time %v is not between %v and %v", ts, before, after)
	}
}

// A host's clock stamps the records: ModuleWith's clock, not the wall's.
func TestModuleWithStampsTheHostClock(t *testing.T) {
	r := testRegistry(t)
	runLog(t, r, `import "boru:log" ; Log.add-sink memory/q ; Log.remove-sink console/q ; Log.info "then"`)
	if recs := HostSinks(r).Captured(); len(recs) != 1 || !recs[0].Timestamp.Equal(specClock) {
		t.Fatalf("captured %v, want one record at %v", recs, specClock)
	}
}

// The module's words need a home of their own. When it cannot be made the
// module does not resolve, with the home's refusal, and an import of it
// is refused.
func TestModuleHomeRefused(t *testing.T) {
	r := testRegistry(t)
	failHomes(t)
	if _, err := Module().Resolve(r); err == nil || !strings.Contains(err.Error(), errHome.Error()) {
		t.Errorf("Resolve = %v, want the home's refusal", err)
	}
	if _, err := run(r, `import "boru:log"`); err == nil || !strings.Contains(err.Error(), errHome.Error()) {
		t.Errorf("import = %v, want the home's refusal", err)
	}
}

// The sink slot's accessors take a nil registry in their stride.
func TestHostSinksNilRegistry(t *testing.T) {
	SetHostSinks(nil, NewSinkRegistry()) // must not panic
	if HostSinks(nil) != nil {
		t.Error("HostSinks(nil) should be nil")
	}
}
