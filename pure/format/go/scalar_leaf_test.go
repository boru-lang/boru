package format

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Contract tests for the shared scalar-leaf renderer (emit.go): the arms
// every leaf renderer shares and the ones each format keeps. The emit
// outputs asserted here are pinned by the langspec suites; these tests
// guard the helper-level contract directly, negative cases included (see
// CLAUDE.md "Test discipline").

// TestScalarLeafSharedArms pins the format-independent arms (Float /
// Integer / Boolean render identically through every leaf renderer) and
// the per-format divergences (string quoting; None supported by
// json/yaml, rejected by toml, String()-fallback for ini).
func TestScalarLeafSharedArms(t *testing.T) {
	shared := []struct {
		v    core.Value
		want string
	}{
		{core.NewInteger(42), "42"},
		{core.NewFloat(1.5), "1.5"},
		{core.NewBoolean(true), "true"},
		{core.NewBoolean(false), "false"},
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
	s := core.NewString("hi")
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
	none := core.NewNone()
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
