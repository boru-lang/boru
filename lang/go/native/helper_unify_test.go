package native

// Contract tests for the unified helpers introduced by the
// dedup/refactor pass: the shared key sort (transform.go). (The array
// words' concrete-list guards are pure's: pure/go/array_guards_test.go;
// the shared scalar-leaf renderer is the format module's:
// pure/format/go/scalar_leaf_test.go.) These tests guard the helper-level
// contract directly, negative cases included (see CLAUDE.md "Test
// discipline").

import "testing"

// TestSortedAnyMapKeys pins the shared key-sorting helper.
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
