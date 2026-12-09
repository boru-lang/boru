package test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go"
)

// A fault raised deep in a recursion names the outermost levels it left and
// elides the rest: each driven loop, each callback and each word that names
// itself in a fault is a level of one attribution (core.Attribute). Written
// as errors wrapping errors, each level copied the text of every level
// inside it, so a fault cost memory the square of its depth: one raised
// under 16,000 nested `each` loops took 3.9 GB, and one under 32,000 ended
// the process.

// attributionKept is how many levels an attribution names before its
// elision (core's maxFaultPath, less the elision).
const attributionKept = 63

// recurseAndRaise is a function that recurses through body until n reaches
// depth, and raises there.
func recurseAndRaise(body string, depth int) string {
	return fmt.Sprintf(`def f fn [[n:Integer] [Any] [ if (n lt %d) [%s] [raise 'bottom'] ]] f 0`, depth, body)
}

// runFault runs src on a fresh interpreter, which must fail with the raise
// at the bottom, and returns the fault's text.
func runFault(t *testing.T, opts lang.Options, src string) string {
	t.Helper()
	a, err := lang.New(opts)
	if err != nil {
		t.Fatalf("lang.New: %v", err)
	}
	_, err = a.RunInterpValues(src)
	var be *core.BoruError
	if err == nil || !errors.As(err, &be) || be.Code != "user_error" || !strings.HasSuffix(err.Error(), "bottom") {
		t.Fatalf("%.80s…: err = %v, want the raise at the bottom, attributed", src, err)
	}
	return err.Error()
}

func TestFaultAttributionKeepsTheOutermostLevels(t *testing.T) {
	cases := []struct{ name, body, level string }{
		{"each", `[1] each [f (n add 1)]`, "each: element 0"},
		{"for-each", `[1] for-each [drop f (n add 1) drop] n`, "for-each: element 0"},
		{"filter's quotation form", `filter [f (n add 1) drop true] [1]`, "filter: element 0"},
		{"fold", `0 fold [drop2 (f (n add 1))] [1]`, "fold: step 0"},
		{"filter's callback form", `filter (a:Any => [f (n add 1) drop true]) [1]`, "filter: callback error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Short of the limit, the fault names every level it left.
			msg := runFault(t, lang.Options{}, recurseAndRaise(c.body, 3))
			if !strings.HasPrefix(msg, strings.Repeat(c.level+": ", 3)) || strings.Count(msg, c.level) != 3 || strings.Contains(msg, "…") {
				t.Fatalf("three levels: %q, want all three", msg)
			}
			// Past it, the outermost and an elision for the rest.
			msg = runFault(t, lang.Options{}, recurseAndRaise(c.body, 400))
			if !strings.HasPrefix(msg, strings.Repeat(c.level+": ", attributionKept)+"…: ") || strings.Count(msg, c.level) != attributionKept {
				t.Fatalf("four hundred levels: %.200q…, want the outermost %d and an elision", msg, attributionKept)
			}
		})
	}
}

// Under eight thousand nested `each` loops the fault's text is as short as
// under four hundred. (A tape grown seven times holds the recursion; the
// default ceiling refuses it before the raise.)
func TestFaultAttributionDeepIsShort(t *testing.T) {
	msg := runFault(t, lang.Options{Tape: lang.TapeOptions{MaxGrows: 7}}, recurseAndRaise(`[1] each [f (n add 1)]`, 8000))
	if n := len(msg); n > 2*attributionKept*len("each: element 0: ") {
		t.Fatalf("the fault under 8,000 loops is %d bytes: %.200q…", n, msg)
	}
}
