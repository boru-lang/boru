package native

import (
	"strings"
	"testing"

	parser "github.com/boru-lang/boru/parser/go"
)

// weakRunErr runs source and returns the error (nil on success), for
// negative-path assertions that must not panic.
func weakRunErr(t *testing.T, src string) error {
	t.Helper()
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	_, runErr := NewTop(r).Run(toks)
	return runErr
}

// ── direct handler arms (deterministic coverage of every branch) ─────

// ── no-panic battery: bare weak type literals through the words ──────

func TestWeakTypeLiteralNoPanic(t *testing.T) {
	programs := []string{
		"set n/q 1 WeakFlexMap",
		"set 0 1 WeakFlexList",
		"set n/q 1 WeakFlexXml",
		"append 1 WeakFlexList",
		"append 1 WeakFlexXml",
		"make WeakFlexMap 42",
		"make WeakFlexList 42",
		"make WeakFlexXml 42",
	}
	for _, src := range programs {
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("panic on %q: %v", src, p)
				}
			}()
			if err := weakRunErr(t, src); err == nil {
				t.Fatalf("expected an error for %q", src)
			}
		}()
	}
}

// ── diagnostic quality: the designed rendering, end to end ───────────

func TestWeakRefusalDiagnosticRendering(t *testing.T) {
	err := weakRunErr(t, "def w (make WeakFlexMap { }) set k/q {a:1} w")
	if err == nil {
		t.Fatal("expected refusal")
	}
	msg := err.Error()
	for _, want := range []string{
		"[boru/weak_value_error]",
		"cannot store an immutable Map in a WeakFlexMap",
		"= note:",
		"no independent identity",
		"= help:",
		"flex the map first",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("diagnostic missing %q:\n%s", want, msg)
		}
	}
}

// ── check-mode mirrors + typed-write plumbing (Codex round) ──────────
