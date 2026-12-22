package log

import (
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The built-in sinks take a nil registry in their stride: the console's
// record and measurement writers have no stream to write to and return,
// and the null sink discards.
func TestSinkNilRegistryGuards(t *testing.T) {
	lsr := newSinkRegistry()
	if err := lsr.available["console"].emit(nil, Record{}); err != nil {
		t.Fatalf("console.emit(nil) = %v", err)
	}
	lsr.available["console"].measure(nil, Measurement{})
	if err := lsr.available["null"].emit(nil, Record{}); err != nil {
		t.Fatalf("null.emit = %v", err)
	}
}

// A record the JSON encoder refuses is rendered as text (the jsonMarshal
// seam).
func TestRenderJSONMarshalFallback(t *testing.T) {
	saved := jsonMarshal
	t.Cleanup(func() { jsonMarshal = saved })
	jsonMarshal = func(any) ([]byte, error) { return nil, errors.New("boom-marshal") }
	rec := Record{Body: core.NewString("hi")}
	if got, want := renderJSON(rec), renderText(rec); got != want {
		t.Fatalf("renderJSON = %q, want the text rendering %q", got, want)
	}
}

// Only a concrete map is a record's attributes.
func TestAsConcreteOrderedMapReject(t *testing.T) {
	if m := asConcreteOrderedMap(core.NewInteger(1)); m != nil {
		t.Fatalf("asConcreteOrderedMap(Integer) = %v, want nil", m)
	}
}

// Sink management answers to the host's policy: with none installed it is
// allowed, a policy that allows it allows it, and one that denies it is
// refused with log_error.
func TestCheckLogInstall(t *testing.T) {
	r := testRegistry(t)
	if err := checkLogInstall(r, "log", "console"); err != nil {
		t.Fatalf("checkLogInstall with no policy = %v, want nil", err)
	}
	setPolicy(r, mustPolicy(t, `{ scopes: { log: { words: { default: "allow" } } } }`))
	if err := checkLogInstall(r, "log", "console"); err != nil {
		t.Fatalf("checkLogInstall under an allowing policy = %v, want nil", err)
	}
	setPolicy(r, mustPolicy(t, `{ scopes: { log: { words: { default: "deny" } } } }`))
	if err := checkLogInstall(r, "log", "console"); err == nil || codeOf(err) != "log_error" {
		t.Fatalf("checkLogInstall under a denying policy = %v, want log_error", err)
	}
}
