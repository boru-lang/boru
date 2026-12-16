package formatter

import (
	"strings"
	"testing"
)

// TestTrailingCommentNotDetached pins that a statement ending in a
// trailing comment is never wrapped onto multiple lines, so the comment
// stays attached to what it annotates — the property `expr # returns X`
// doc examples rely on. The comment's leading padding is still collapsed.
func TestTrailingCommentNotDetached(t *testing.T) {
	// A long annotated statement stays on one line.
	src := "import \"boru:time-util\" TimeUtil.await [[add 1 2] [add 3 4]]    # returns [3 7]\n"
	got := Format(src)
	if lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n"); len(lines) != 1 {
		t.Errorf("annotated statement was wrapped into %d lines:\n%s", len(lines), got)
	}
	if !strings.HasSuffix(strings.TrimSuffix(got, "\n"), "# returns [3 7]") {
		t.Errorf("trailing comment lost or moved: %q", got)
	}
	// Alignment padding before the comment is collapsed to one space.
	if strings.Contains(got, "]]    #") {
		t.Errorf("comment padding not collapsed: %q", got)
	}
}

// The fn template lays out only a wrapper's three lists, so it declines a
// wrapper that holds any other node but a newline, and the general path
// keeps every token. A comment, a comma or a bare word inside the wrapper
// was dropped from the formatted source.
func TestFnTemplateKeepsWhatTheWrapperHolds(t *testing.T) {
	body := "x mul 2 add 1 sub 3 mul 7 add 100 sub 2 mul 3 add 4 sub 5 mul 6"
	narrow := DefaultRules()
	narrow.Width = 30
	for _, c := range []struct{ name, src, keep string }{
		{"a comment", "def f fn [[x:Integer] # c\n [Integer] [" + body + "]]\n", "# c"},
		{"commas", "def f fn [[x:Integer], [Integer String], [" + body + "]]\n", "], ["},
		{"a bare word", "def f fn [a [x:Integer] [Integer String] [" + body + "]]\n", "a [x:Integer]"},
	} {
		for _, ru := range []Rules{DefaultRules(), narrow} {
			got := FormatRules(c.src, ru)
			if !strings.Contains(strings.Join(strings.Fields(got), " "), c.keep) {
				t.Errorf("%s, width %d: %q lost from %q", c.name, ru.Width, c.keep, got)
			}
			if again := FormatRules(got, ru); again != got {
				t.Errorf("%s, width %d: not idempotent:\n%s\nthen:\n%s", c.name, ru.Width, got, again)
			}
		}
	}

	// A wrapper of its three lists alone still takes the fn template.
	src := "def h fn [[x:Integer y:Integer] [Integer] [" + body + "]]\n"
	want := "def h fn [[x:Integer y:Integer] [Integer] [\n  " + body + "\n]]\n"
	if got := Format(src); got != want {
		t.Errorf("a pristine wrapper:\ngot  %q\nwant %q", got, want)
	}
}

// No template drops a token: the bytes of a formatted source that are not
// spaces or newlines are those of every statement of its canonical tree,
// under every rule table.
func TestFormatEmitsEveryToken(t *testing.T) {
	srcs := append([]string{
		"def f fn [[x:Integer] # c\n [Integer] [x mul 2 add 1 sub 3 mul 7 add 100 sub 2 mul 3 add 4 sub 5 mul 6]]\n",
		"def f fn [[x:Integer], [Integer String], [x mul 2 add 1 sub 3 mul 7 add 100 sub 2 mul 3]]\n",
		"def f fn [a [x:Integer] [Integer String] [x mul 2 add 1 sub 3 mul 7 add 100 sub 2 mul 3]]\n",
	}, floorSources...)
	for name, ru := range floorRules() {
		for _, src := range srcs {
			tree := ParseTree(src)
			want := newRenderer(ru).minLenOf(nonTrivial(tree.Children))
			if got := FormatRules(src, ru); solidLen(got) != want {
				t.Errorf("%s, %q: formatted to %d solid bytes, want %d: %q", name, src, solidLen(got), want, got)
			}
		}
	}
}
