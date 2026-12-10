package pure

import (
	"strings"
	"testing"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// The array words test a count, an index, a size, a rank or a dimension as
// the Integer it is. Each made it an int before it tested it, and where an
// int has 32 bits an Integer past 2^31 wrapped: `reshape [2^62 4] []`
// passed the cap as [0 4], `take 4294967296 [10 20 30]` answered [] and
// `at [4294967297] …` the element at 1. And take and shed negated a
// negative count, which the least Integer does not survive: its own
// negation made an allocation of negative length, and the run ended with
// internal_error on every platform.
//
// The cases are the Integers an int of 32 bits cannot hold — 2^31, 2^32,
// 2^32+1, the ends of the Integer range, and their negatives — with one
// inside the list beside each, which answers as before. They pass on a
// 64-bit platform either way, but for the least Integer's in take and
// shed; `make test-32bit` runs them where an int has 32 bits.

// arrayIntegerCase is a program and its answer: the value want spells, or
// the refusal whose text holds refused.
type arrayIntegerCase struct{ src, want, refused string }

func runArrayIntegerCases(t *testing.T, cases []arrayIntegerCase) {
	t.Helper()
	r := arrayReg(t)
	for _, c := range cases {
		got, err := w9Run(t, r, c.src)
		if c.refused != "" {
			if err == nil || !strings.Contains(err.Error(), c.refused) {
				t.Errorf("%s: %v / %v, want the refusal %q", c.src, got, err, c.refused)
			}
			continue
		}
		want, werr := w9Run(t, r, c.want)
		if err != nil || werr != nil || len(got) != 1 || len(want) != 1 || !core.ValuesEqual(got[0], want[0]) {
			t.Errorf("%s: %v / %v, want %s", c.src, got, err, c.want)
		}
	}
}

func TestArrayCountsAreTestedAsIntegers(t *testing.T) {
	runArrayIntegerCases(t, []arrayIntegerCase{
		{src: "take 2 [10 20 30]", want: "[10 20]"},
		{src: "take -2 [10 20 30]", want: "[20 30]"},
		{src: "take 2147483648 [10 20 30]", want: "[10 20 30]"},
		{src: "take 4294967296 [10 20 30]", want: "[10 20 30]"},
		{src: "take 4294967297 [10 20 30]", want: "[10 20 30]"},
		{src: "take 9223372036854775807 [10 20 30]", want: "[10 20 30]"},
		{src: "take -2147483648 [10 20 30]", want: "[10 20 30]"},
		{src: "take -4294967296 [10 20 30]", want: "[10 20 30]"},
		{src: "take -4294967297 [10 20 30]", want: "[10 20 30]"},
		{src: "take -9223372036854775808 [10 20 30]", want: "[10 20 30]"},

		{src: "shed 1 [10 20 30]", want: "[20 30]"},
		{src: "shed -1 [10 20 30]", want: "[10 20]"},
		{src: "shed 2147483648 [10 20 30]", want: "[]"},
		{src: "shed 4294967296 [10 20 30]", want: "[]"},
		{src: "shed 4294967297 [10 20 30]", want: "[]"},
		{src: "shed 9223372036854775807 [10 20 30]", want: "[]"},
		{src: "shed -2147483648 [10 20 30]", want: "[]"},
		{src: "shed -4294967296 [10 20 30]", want: "[]"},
		{src: "shed -4294967297 [10 20 30]", want: "[]"},
		{src: "shed -9223372036854775808 [10 20 30]", want: "[]"},

		{src: "window 2 [1 2 3]", want: "[[1 2] [2 3]]"},
		{src: "window 4294967296 [1 2 3]", want: "[]"},
		{src: "window 4294967297 [1 2 3]", want: "[]"},
		{src: "window 9223372036854775807 [1 2 3]", want: "[]"},
		{src: "window 0 [1 2 3]", refused: "window: size must be positive, got 0"},
		{src: "window -4294967296 [1 2 3]", refused: "window: size must be positive, got -4294967296"},
		{src: "window -9223372036854775808 [1 2 3]", refused: "window: size must be positive, got -9223372036854775808"},

		{src: "iota 3", want: "[0 1 2]"},
		{src: "iota 4294967296", refused: "iota: count 4294967296 exceeds the cap of 16777216"},
		{src: "iota 4294967297", refused: "iota: count 4294967297 exceeds the cap of 16777216"},
		{src: "iota 9223372036854775807", refused: "iota: count 9223372036854775807 exceeds the cap of 16777216"},
		{src: "iota -4294967296", refused: "iota: negative count -4294967296"},
		{src: "iota -9223372036854775808", refused: "iota: negative count -9223372036854775808"},

		{src: "replicate [2 0] [10 20]", want: "[10 10]"},
		{src: "replicate [1 -4294967296] [10 20]", refused: "replicate: negative count -4294967296 at index 1"},
		{src: "replicate [-9223372036854775808] [10]", refused: "replicate: negative count -9223372036854775808 at index 0"},

		{src: "reshape [2 3] [1 2 3 4 5 6]", want: "[[1 2 3] [4 5 6]]"},
		{src: "reshape [4294967296 1] []", refused: "reshape: dimension 4294967296 exceeds the cap of 16777216"},
		{src: "reshape [4611686018427387904 4] []", refused: "reshape: dimension 4611686018427387904 exceeds the cap of 16777216"},
		{src: "reshape [1 -4294967296] []", refused: "reshape: negative dimension -4294967296"},
	})
}

func TestArrayIndicesAreTestedAsIntegers(t *testing.T) {
	runArrayIntegerCases(t, []arrayIntegerCase{
		{src: "at [1] [10 20 30]", want: "[20]"},
		{src: "at [4294967296] [10 20 30]", refused: "at: index 4294967296 out of bounds (length 3)"},
		{src: "at [4294967297] [10 20 30]", refused: "at: index 4294967297 out of bounds (length 3)"},
		{src: "at [9223372036854775807] [10 20 30]", refused: "at: index 9223372036854775807 out of bounds (length 3)"},
		{src: "at [-1] [10 20 30]", refused: "at: index -1 out of bounds (length 3)"},
		{src: "at [-4294967295] [10 20 30]", refused: "at: index -4294967295 out of bounds (length 3)"},
		{src: "at [-9223372036854775808] [10 20 30]", refused: "at: index -9223372036854775808 out of bounds (length 3)"},

		{src: "insert-at 3 99 [10 20 30]", want: "[10 20 30 99]"},
		{src: "insert-at 4294967296 99 [10 20 30]", refused: "insert-at: index 4294967296 out of range for list of length 3 (valid: 0..3)"},
		{src: "insert-at 4294967297 99 [10 20 30]", refused: "insert-at: index 4294967297 out of range"},
		{src: "insert-at 9223372036854775807 99 [10 20 30]", refused: "insert-at: index 9223372036854775807 out of range"},
		{src: "insert-at -1 99 [10 20 30]", refused: "insert-at: index -1 out of range"},
		{src: "insert-at -9223372036854775808 99 [10 20 30]", refused: "insert-at: index -9223372036854775808 out of range"},

		{src: "remove-at 1 [10 20 30]", want: "[10 30]"},
		{src: "remove-at 4294967296 [10 20 30]", refused: "remove-at: index 4294967296 out of range for list of length 3 (valid: 0..2)"},
		{src: "remove-at 4294967297 [10 20 30]", refused: "remove-at: index 4294967297 out of range"},
		{src: "remove-at 9223372036854775807 [10 20 30]", refused: "remove-at: index 9223372036854775807 out of range"},
		{src: "remove-at -1 [10 20 30]", refused: "remove-at: index -1 out of range"},
		{src: "remove-at -9223372036854775808 [10 20 30]", refused: "remove-at: index -9223372036854775808 out of range"},

		{src: "eachrank 1 [reverse] [[1 2] [3 4]]", want: "[[2 1] [4 3]]"},
		{src: "eachrank 4294967296 [reverse] [[1 2] [3 4]]", refused: "eachrank: rank 4294967296 exceeds data rank 2"},
		{src: "eachrank 4294967297 [reverse] [[1 2] [3 4]]", refused: "eachrank: rank 4294967297 exceeds data rank 2"},
		{src: "eachrank 9223372036854775807 [reverse] [[1 2] [3 4]]", refused: "eachrank: rank 9223372036854775807 exceeds data rank 2"},
	})
}

// TestIotaChecksAsALengthOnlyWhatItAnswers: the check pass reads `iota n`
// as a list of length n where iota answers one — up to its cap — and as
// a list of unknown length past it, where iota refuses. Made an int
// first, 2^32 checked as a list of length 0 where an int has 32 bits.
func TestIotaChecksAsALengthOnlyWhatItAnswers(t *testing.T) {
	r := arrayReg(t)
	for _, c := range []struct {
		n      int64
		length int
		known  bool
	}{
		{3, 3, true},
		{0, 0, true},
		{maxArrayElems, maxArrayElems, true},
		{maxArrayElems + 1, 0, false},
		{1 << 32, 0, false},
		{1<<63 - 1, 0, false},
		{-1, 0, false},
	} {
		out := returnsIotaLen([]core.Value{core.NewInteger(c.n)}, r)
		length, known := check.StaticListLen(out[0])
		if length != c.length || known != c.known {
			t.Errorf("iota %d checks as length (%d, %v), want (%d, %v)", c.n, length, known, c.length, c.known)
		}
	}
}
