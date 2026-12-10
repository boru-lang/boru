package basic

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// TestPickAndRollTakeTheIndexAsAnInteger pins pick and roll's index to the
// Integer it is. Made an int before it was tested, an index past 2^31
// wrapped where an int has 32 bits — `pick 4294967296` answered the top of
// the stack — so it is tested first, and refused past the stack on every
// platform.
func TestPickAndRollTakeTheIndexAsAnInteger(t *testing.T) {
	stack := []Value{NewInteger(1), NewInteger(2), NewInteger(3)}
	for _, idx := range []int64{3, 1 << 31, 1 << 32, 1<<32 + 1, math.MaxInt64, -1} {
		for word, h := range map[string]Handler{"pick": pickHandler, "roll": rollHandler} {
			_, err := h([]Value{NewInteger(idx)}, nil, stack, nil)
			want := fmt.Sprintf("%s: index %d out of range (stack depth 3)", word, idx)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s %d: %v, want %q", word, idx, err, want)
			}
		}
	}
	got, err := pickHandler([]Value{NewInteger(2)}, nil, stack, nil)
	if err != nil || len(got) != 4 || !ValuesEqual(got[3], NewInteger(1)) {
		t.Errorf("pick 2: %v / %v, want 1 copied to the top", got, err)
	}
	got, err = rollHandler([]Value{NewInteger(2)}, nil, stack, nil)
	if err != nil || len(got) != 3 || !ValuesEqual(got[0], NewInteger(2)) || !ValuesEqual(got[2], NewInteger(1)) {
		t.Errorf("roll 2: %v / %v, want 2 3 1", got, err)
	}
}
