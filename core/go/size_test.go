package core

import (
	"math"
	"testing"
)

// TestNumberSizeIsExactAndSaturates pins a Number's size on every
// platform. An Integer is its own size, every bit of it: through a Float
// it kept 53 bits, and the greatest Integer came back as the least. A
// Float past the Integer range is the end of the range it passed, where
// the conversion answered whatever the processor made of it (the least
// Integer on amd64, the greatest on arm64). And a size is an int64, so
// where an int has 32 bits an Integer past 2^31 is still itself.
func TestNumberSizeIsExactAndSaturates(t *testing.T) {
	cases := []struct {
		name string
		v    Value
		want int64
	}{
		{"greatest Integer", NewInteger(math.MaxInt64), math.MaxInt64},
		{"least Integer", NewInteger(math.MinInt64), math.MinInt64},
		{"Integer past 2^53", NewInteger(1<<53 + 1), 1<<53 + 1},
		{"Integer past 2^31", NewInteger(3_000_000_000), 3_000_000_000},
		{"negative Integer", NewInteger(-7), -7},
		{"Float floors", NewFloat(-7.5), -8},
		{"Float past 2^31", NewFloat(3_000_000_000.5), 3_000_000_000},
		{"greatest Float under 2^63", NewFloat(math.Nextafter(1<<63, 0)), 1<<63 - 1024},
		{"Float at 2^63", NewFloat(1 << 63), math.MaxInt64},
		{"Float past the range", NewFloat(1e300), math.MaxInt64},
		{"Float at -2^63", NewFloat(-(1 << 63)), math.MinInt64},
		{"Float under the range", NewFloat(-1e300), math.MinInt64},
		{"+Inf", NewFloat(math.Inf(1)), 0},
		{"-Inf", NewFloat(math.Inf(-1)), 0},
		{"NaN", NewFloat(math.NaN()), 0},
	}
	for _, c := range cases {
		if got := SizeOf(c.v); got != c.want {
			t.Errorf("size of the %s = %d, want %d", c.name, got, c.want)
		}
	}
}
