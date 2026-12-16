package native

import "testing"

// NormalizeUnicode puts text in each of the four forms with x/text's
// tables, and answers a form it does not know with the text as it is.
func TestNormalizeUnicode(t *testing.T) {
	composed, decomposed := "\u00e9", "e\u0301"
	for _, c := range []struct{ form, in, want string }{
		{"NFC", decomposed, composed},
		{"NFD", composed, decomposed},
		{"NFKC", "\ufb01", "fi"},
		{"NFKD", "\ufb01", "fi"},
		{"NFKD", composed, decomposed},
		{"bogus", decomposed, decomposed},
	} {
		if got := NormalizeUnicode(c.form, c.in); got != c.want {
			t.Errorf("NormalizeUnicode(%s, %q) = %q, want %q", c.form, c.in, got, c.want)
		}
	}
}
