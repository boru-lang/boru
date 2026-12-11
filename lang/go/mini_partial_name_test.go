package lang

import (
	"strings"
	"testing"
)

// The partial function a mini expansion builds is named by its registry's
// count (core's Registry.NextMiniPartial): a program's partials are
// numbered the same however many partials other engines in the process
// built before it, and a second partial in one program is numbered apart
// from the first. The count was once the process's, written without a
// lock from every engine.
func TestMiniPartialNamesCountPerRegistry(t *testing.T) {
	const one = `import "boru:minilang" end mini re '[a-z]+'`
	first := lrRun(t, one)
	if !strings.Contains(first, "fn mini-re#1(") {
		t.Fatalf("a program's first partial: %s, want mini-re#1", first)
	}
	if again := lrRun(t, one); again != first {
		t.Fatalf("the same program in a fresh engine: %s, want %s as before", again, first)
	}
	two := lrRun(t, `import "boru:minilang" end mini re '[a-z]+' mini re '[0-9]+'`)
	if !strings.Contains(two, "fn mini-re#1(") || !strings.Contains(two, "fn mini-re#2(") {
		t.Fatalf("a program's two partials: %s, want mini-re#1 and mini-re#2", two)
	}
}
