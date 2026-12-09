package lang

import (
	"strings"
	"testing"
)

func TestParseOptionsNesting(t *testing.T) {
	// Colon chains nest (the documented --options syntax).
	m, err := ParseOptions("tape:initial:65536,tape:grows:9")
	if err != nil {
		t.Fatalf("ParseOptions: %v", err)
	}
	tape, ok := m["tape"].(map[string]any)
	if !ok {
		t.Fatalf("tape not a map: %#v", m["tape"])
	}
	// jsonic numbers arrive as int or int64; coerce before comparing.
	if got := asI64(tape["initial"]); got != 65536 {
		t.Errorf("initial = %v, want 65536", tape["initial"])
	}
	if got := asI64(tape["grows"]); got != 9 {
		t.Errorf("grows = %v, want 9", tape["grows"])
	}
}

func asI64(v any) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	default:
		return -1
	}
}

func TestApplyOptionsTape(t *testing.T) {
	var o Options
	m, err := ParseOptions("tape:initial:4096,tape:grows:5,tape:factor:3.0")
	if err != nil {
		t.Fatalf("ParseOptions: %v", err)
	}
	if err := ApplyOptions(&o, m); err != nil {
		t.Fatalf("ApplyOptions: %v", err)
	}
	if o.Tape.InitialSize != 4096 {
		t.Errorf("InitialSize = %d, want 4096", o.Tape.InitialSize)
	}
	if o.Tape.MaxGrows != 5 {
		t.Errorf("MaxGrows = %d, want 5", o.Tape.MaxGrows)
	}
	if o.Tape.GrowthFactor != 3.0 {
		t.Errorf("GrowthFactor = %v, want 3.0", o.Tape.GrowthFactor)
	}
}

// Strictness: unknown keys and malformed values must error (fail loud),
// never be silently dropped.
func TestApplyOptionsRejectsBadInput(t *testing.T) {
	cases := []string{
		"tape:nope:10",     // misspelled key in a known section
		"bogus:1",          // unknown top-level section
		"tape:initial:1.5", // non-integer where an int is required
		"tape:factor:fast", // non-number factor (parses to nested map)
		"steps:0",          // a budget of 0 aborts before the first step
		"steps:-5",         // negative is meaningless
		"steps:1.5",        // non-integer where an int is required
		"run:1",            // the run section is a map
		"run:bogus:1",      // misspelled key in the run section
		"run:steps:0",      // a run of no steps: zero is "unset"
		"run:depth:-1",     // negative is meaningless
		"run:stack:1.5",    // non-integer where an int is required
	}
	for _, src := range cases {
		var o Options
		m, err := ParseOptions(src)
		if err != nil {
			continue // a parse-level rejection is also "fails loud"
		}
		if err := ApplyOptions(&o, m); err == nil {
			t.Errorf("ApplyOptions(%q) = nil error, want a rejection", src)
		}
	}
}

// `steps:N` sets the evaluation budget; unset leaves the engine default.
func TestApplyOptionsSteps(t *testing.T) {
	var o Options
	m, err := ParseOptions("steps:50000000")
	if err != nil {
		t.Fatalf("ParseOptions: %v", err)
	}
	if err := ApplyOptions(&o, m); err != nil {
		t.Fatalf("ApplyOptions: %v", err)
	}
	if o.Steps != 50000000 {
		t.Errorf("Steps = %d, want 50000000", o.Steps)
	}

	var unset Options
	if unset.Steps != 0 {
		t.Errorf("zero Options.Steps = %d, want 0 (engine default)", unset.Steps)
	}
}

// `run:…` sets the bounds of the whole run; unset leaves each at its
// default.
func TestApplyOptionsRun(t *testing.T) {
	for src, want := range map[string]RunOptions{
		"run:steps:1000000,run:depth:500,run:stack:65536": {Steps: 1000000, Depth: 500, Stack: 65536},
		"run:{steps:7}": {Steps: 7},
		"steps:9":       {},
	} {
		var o Options
		m, err := ParseOptions(src)
		if err != nil {
			t.Fatalf("ParseOptions(%q): %v", src, err)
		}
		if err := ApplyOptions(&o, m); err != nil {
			t.Fatalf("ApplyOptions(%q): %v", src, err)
		}
		if o.Run != want {
			t.Errorf("%q: Run = %+v, want %+v", src, o.Run, want)
		}
	}
	// A rejection names what it rejects, and what it knows.
	for src, want := range map[string]string{
		"run:bogus:1": `unknown run option "bogus" (known: steps, depth, stack)`,
		"run:1":       `option "run" must be a map`,
		"run:steps:0": `option "run:steps" must be at least 1, got 0`,
		"run:depth:x": `option "run:depth" must be an integer`,
		"bogus:1":     `(known: tape, steps, run)`,
	} {
		var o Options
		m, err := ParseOptions(src)
		if err != nil {
			t.Fatalf("ParseOptions(%q): %v", src, err)
		}
		if err := ApplyOptions(&o, m); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ApplyOptions(%q) = %v, want %q", src, err, want)
		}
	}
}

func TestParseOptionsTopLevelMustBeMap(t *testing.T) {
	if _, err := ParseOptions("[1,2,3]"); err == nil {
		t.Error("a non-map option blob should be rejected")
	}
}
