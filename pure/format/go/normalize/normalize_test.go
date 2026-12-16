package normalize

import (
	"fmt"
	"testing"
)

// Unicode puts text in each of the four forms with x/text's tables, and
// answers a form it does not know with the text as it is.
func TestUnicode(t *testing.T) {
	composed, decomposed := "é", "é"
	for _, c := range []struct{ form, in, want string }{
		{"NFC", decomposed, composed},
		{"NFD", composed, decomposed},
		{"NFKC", "ﬁ", "fi"},
		{"NFKD", "ﬁ", "fi"},
		{"NFKD", composed, decomposed},
		{"bogus", decomposed, decomposed},
		{"nfc", decomposed, decomposed},
	} {
		if got := Unicode(c.form, c.in); got != c.want {
			t.Errorf("Unicode(%s, %q) = %q, want %q", c.form, c.in, got, c.want)
		}
	}
}

// A host gives boru:string-util this normaliser; the word `normalize`
// then answers the text in the form a program names.
func ExampleUnicode() {
	decomposed := "é" // e and a combining acute accent
	fmt.Println(len(decomposed), len(Unicode("NFC", decomposed)))
	// Output: 3 2
}
