package parser

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Deeply nested source must be REJECTED with a clean evaluation_limit error
// rather than overflowing the Go stack during conversion (a fatal, unrecoverable
// crash). These tests pin the maxParseNestingDepth guard added to Parse.

// deepList builds d-deep nested word-context lists: `[[[ … ]]]`.
func deepList(d int) string {
	return strings.Repeat("[", d) + "1" + strings.Repeat("]", d)
}

// deepParens builds d-deep nested paren groups: `(( … ))`.
func deepParens(d int) string {
	return strings.Repeat("(", d) + "1" + strings.Repeat(")", d)
}

// deepMap builds d-deep nested data-context maps: `{a:{a:{ … }}}`.
func deepMap(d int) string {
	return "{" + strings.Repeat("a:{", d) + "x:1" + strings.Repeat("}", d) + "}"
}

func TestParseRejectsDeeplyNestedSource(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"lists", deepList(maxParseNestingDepth + 50)},
		{"parens", deepParens(maxParseNestingDepth + 50)},
		{"maps", deepMap(maxParseNestingDepth + 50)},
		// The depth that crashed the process before the guard (Finding 1).
		{"crash-repro", strings.Repeat("if true [", 200000) + "1" + strings.Repeat("]", 200000)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("%s: Parse panicked instead of erroring cleanly: %v", tc.name, r)
					}
				}()
				_, err := Parse(tc.src)
				if err == nil {
					t.Fatalf("%s: deeply nested source parsed without error; the depth guard did not fire", tc.name)
				}
				if !strings.Contains(err.Error(), "evaluation_limit") &&
					!strings.Contains(err.Error(), "nesting") {
					t.Fatalf("%s: error %q is not the nesting-depth diagnostic", tc.name, err)
				}
			}()
		})
	}
}

func TestParseAcceptsModeratelyNestedSource(t *testing.T) {
	// Negative control: nesting well under the ceiling must parse cleanly, so
	// the guard cannot be regressing legitimate (even unusually deep) programs.
	for _, tc := range []struct {
		name string
		src  string
	}{
		{"lists", deepList(500)},
		{"parens", deepParens(500)},
		{"maps", deepMap(500)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse(tc.src); err != nil {
				t.Fatalf("%s: moderately nested source (depth 500) was rejected: %v", tc.name, err)
			}
		})
	}
}

// The two depth limits are one. Every walk over a value — a print, a canon,
// a comparison — stops at core.MaxValueDepth levels, and the deepest source
// this parser accepts must be inside it: a program that parses is one that
// can be printed, and whose canon parses back to itself (ADR-015), right up
// to the last level. One level deeper is not a value at all: it is the
// parse error.
func TestDeepestSourceRendersAndReparses(t *testing.T) {
	if maxParseNestingDepth > core.MaxValueDepth {
		t.Fatalf("the parser accepts %d levels and a walk stops at %d: the deepest source cannot be rendered",
			maxParseNestingDepth, core.MaxValueDepth)
	}
	for _, tc := range []struct {
		name    string
		deepest string // the deepest source that parses
		over    string // one level deeper
	}{
		{"lists", deepList(maxParseNestingDepth), deepList(maxParseNestingDepth + 1)},
		{"parens", deepParens(maxParseNestingDepth - 1), deepParens(maxParseNestingDepth)},
		// deepMap(d) is d+1 maps.
		{"maps", deepMap(maxParseNestingDepth - 1), deepMap(maxParseNestingDepth)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vals, err := Parse(tc.deepest)
			if err != nil {
				t.Fatalf("the deepest source was rejected: %v", err)
			}
			if len(vals) != 1 {
				t.Fatalf("parsed %d values, want 1", len(vals))
			}
			before := core.ValueDepthRefusals()
			canon, err := core.CanonStrict(vals)
			if err != nil {
				t.Fatalf("the deepest source that parses has no canon: %v", err)
			}
			if canon != tc.deepest {
				t.Errorf("canon is not the source (lengths %d and %d)", len(canon), len(tc.deepest))
			}
			if _, err := core.StringStrict(vals[0]); err != nil {
				t.Errorf("the deepest source that parses cannot be printed: %v", err)
			}
			// (A paren group is code, which deq does not compare.)
			if eq, err := core.DeepEqualStrict(vals[0], vals[0]); err != nil || (!eq && tc.name != "parens") {
				t.Errorf("the deepest source that parses is not deq to itself: %v, %v", eq, err)
			}
			if got := core.ValueDepthRefusals(); got != before {
				t.Errorf("%d walk(s) stopped at the limit over source that parses", got-before)
			}
			again, err := Parse(canon)
			if err != nil {
				t.Fatalf("the canon does not parse back: %v", err)
			}
			if recanon, err := core.CanonStrict(again); err != nil || recanon != canon {
				t.Errorf("the canon does not round-trip: %v", err)
			}

			if _, err := Parse(tc.over); err == nil || !strings.Contains(err.Error(), "evaluation_limit") {
				t.Errorf("one level deeper: %v, want the nesting-depth error", err)
			}
		})
	}
}
