package native

// Contract tests for the unified helpers introduced by the
// dedup/refactor pass: the shared scalar-leaf renderer (emit.go) and the
// delegating sortedMapKeys alias (fileio.go → transform.go). (The array
// words' concrete-list guards are pure's: pure/go/array_guards_test.go.)
// The emit outputs asserted here are pinned by the langspec suites; these
// tests guard the helper-level contract directly, negative cases included
// (see CLAUDE.md "Test discipline").

import "testing"

// TestScalarLeafSharedArms pins the format-independent arms (Float /
// Integer / Boolean render identically through every leaf renderer) and
// the per-format divergences (string quoting; None supported by
// json/yaml, rejected by toml, String()-fallback for ini).
func TestScalarLeafSharedArms(t *testing.T) {
	shared := []struct {
		v    Value
		want string
	}{
		{NewInteger(42), "42"},
		{NewFloat(1.5), "1.5"},
		{NewBoolean(true), "true"},
		{NewBoolean(false), "false"},
	}
	for _, tc := range shared {
		if got := new(valueWalk).emitScalarText(tc.v); got != tc.want {
			t.Errorf("emitScalarText(%s) = %q, want %q", tc.v.String(), got, tc.want)
		}
		if got := new(valueWalk).yamlLeaf(tc.v); got != tc.want {
			t.Errorf("yamlLeaf(%s) = %q, want %q", tc.v.String(), got, tc.want)
		}
		if got, err := new(valueWalk).tomlScalar(tc.v); err != nil || got != tc.want {
			t.Errorf("tomlScalar(%s) = %q, %v, want %q, nil", tc.v.String(), got, err, tc.want)
		}
		if got := new(valueWalk).iniScalar(tc.v); got != tc.want {
			t.Errorf("iniScalar(%s) = %q, want %q", tc.v.String(), got, tc.want)
		}
	}

	// String quoting stays per-format.
	s := NewString("hi")
	if got := new(valueWalk).emitScalarText(s); got != `"hi"` {
		t.Errorf("emitScalarText(string) = %q, want %q", got, `"hi"`)
	}
	if got, err := new(valueWalk).tomlScalar(s); err != nil || got != `"hi"` {
		t.Errorf("tomlScalar(string) = %q, %v, want %q, nil", got, err, `"hi"`)
	}
	if got := new(valueWalk).yamlLeaf(s); got != "hi" {
		t.Errorf("yamlLeaf(string) = %q, want %q", got, "hi")
	}
	if got := new(valueWalk).iniScalar(s); got != "hi" {
		t.Errorf("iniScalar(string) = %q, want %q", got, "hi")
	}

	// None: null in json/yaml; toml must DECLINE it (no null in TOML —
	// falling to a string would corrupt the round-trip).
	none := NewNone()
	if got := new(valueWalk).emitScalarText(none); got != "null" {
		t.Errorf("emitScalarText(none) = %q, want %q", got, "null")
	}
	if got := new(valueWalk).yamlLeaf(none); got != "null" {
		t.Errorf("yamlLeaf(none) = %q, want %q", got, "null")
	}
	if _, err := new(valueWalk).tomlScalar(none); err == nil {
		t.Error("tomlScalar(none) must error — TOML has no null")
	} else if EmitErrorCode(err) != "emit_unsupported" {
		t.Errorf("tomlScalar(none) error code = %q, want emit_unsupported", EmitErrorCode(err))
	}
}

// TestSortedAnyMapKeys pins the shared key-sorting helper (the fileio
// sortedMapKeys alias delegates to it; see also TestSortedMapKeys in
// fileio_test.go).
func TestSortedAnyMapKeys(t *testing.T) {
	m := map[string]any{"zz": 1, "a": 2, "m": 3, "": 4}
	keys := sortedAnyMapKeys(m)
	want := []string{"", "a", "m", "zz"}
	if len(keys) != len(want) {
		t.Fatalf("got %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("got %v, want %v", keys, want)
		}
	}
	if got := sortedAnyMapKeys(map[string]any{}); len(got) != 0 {
		t.Errorf("empty map: got %v, want []", got)
	}
}
