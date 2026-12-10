package parser_test

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/parser/go"
)

// oneErrorTypePrefixRunes bounds the prefix sweep: a source longer than this
// is checked whole, not cut. Every corpus source is shorter, so it only keeps
// a future long row from making the sweep quadratic.
const oneErrorTypePrefixRunes = 400

// TestParseAnswersOneErrorType is the one-error-type contract on Parse's doc
// comment (design/CLI-BASE-LAYER.0.md §4.2): every error Parse answers is a
// *core.BoruError itself — not wrapped, not a plain error — with a code, and
// none is an internal_error, which only a defect in the parser raises.
//
// It sweeps every source in the parser's corpora and every prefix of each.
// The prefixes are where the refusals are: a well-formed source cut short
// ends inside a structure it opened, or cuts a literal, a template or a hole
// in two. Over the same sweep the `${…}` hole's `%w` wrap was the one plain
// error left (NUR530).
func TestParseAnswersOneErrorType(t *testing.T) {
	var srcs []string
	for _, name := range []string{"parse.tsv", "divergent.tsv"} {
		for _, r := range readSpec(t, name) {
			srcs = append(srcs, r.src)
		}
	}
	for _, r := range readShapeSpec(t) {
		srcs = append(srcs, r.src)
	}

	seen := map[string]bool{}
	refused := 0
	check := func(src string) {
		if seen[src] {
			return
		}
		seen[src] = true
		_, err := parser.Parse(src)
		if err == nil {
			return
		}
		refused++
		ae, ok := err.(*core.BoruError)
		switch {
		case !ok:
			t.Errorf("Parse(%q) answered %T, not a *core.BoruError: %v", src, err, err)
		case ae.Code == "":
			t.Errorf("Parse(%q) answered a refusal with no code: %v", src, err)
		case ae.Code == "internal_error":
			t.Errorf("Parse(%q) answered an internal_error, which no source should reach: %v", src, err)
		}
	}
	for _, src := range srcs {
		check(src)
		r := []rune(src)
		if len(r) > oneErrorTypePrefixRunes {
			continue
		}
		for i := 1; i < len(r); i++ {
			check(string(r[:i]))
		}
	}
	// The sweep must reach the refusals to mean anything: thousands of the
	// prefixes are refused (an empty-handed sweep would pass vacuously).
	if refused < 1000 {
		t.Fatalf("only %d of %d sources were refused; the sweep is not reaching the refusals", refused, len(seen))
	}
	t.Logf("%d sources, %d refused, every refusal a *core.BoruError", len(seen), refused)
}
