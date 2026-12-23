package modules

import (
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
)

// TestW8ProfileRowsSorted drives profileRows's comparator differing-count arm
// (debug.go:749): two words with distinct step counts sort by count desc.
func TestW8ProfileRowsSorted(t *testing.T) {
	out := profileRows(map[string]int{"a": 1, "b": 3})
	lst, err := native.AsList(out)
	if err != nil || lst.Len() != 2 {
		t.Fatalf("profileRows: got %v (%v)", out, err)
	}
	first, _ := native.AsMap(lst.Get(0))
	w, _ := first.Get("word")
	name, _ := w.AsConcreteString()
	if name != "b" {
		t.Errorf("profileRows first row = %q, want b (higher count first)", name)
	}
}
