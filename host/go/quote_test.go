package host_test

import (
	"context"
	"math/rand/v2"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// readsBack evaluates Quote(s) as a program and reports what it reads as.
func readsBack(t *testing.T, e *host.Engine, s string) {
	t.Helper()
	lit := host.Quote(s)
	out, err := e.Eval(context.Background(), lit)
	if err != nil {
		t.Fatalf("Quote(%q) = %s does not evaluate: %v", s, lit, err)
	}
	if len(out) != 1 {
		t.Fatalf("Quote(%q) = %s evaluates to %d values", s, lit, len(out))
	}
	got, err := core.AsString(out[0])
	if err != nil || got != s {
		t.Fatalf("Quote(%q) = %s reads back as %q (%v)", s, lit, got, err)
	}
}

func TestQuoteReadsBack(t *testing.T) {
	// The kernel alone: a string literal needs no word.
	e, err := host.New(host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		"", "plain", "it's", `say "hi"`, `it's "both"`, `back\slash`, `\`, `\\`, `'`, `"`, "`",
		"line\nbreak", "tab\there", "cr\rhere", "nul\x00here", "esc\x1b[2J", "del\x7f", "c1\u0085\u009b",
		"not utf-8 \xff\xfe", "\xc3", "é ü 日本語 🙂", "$name ${name} #{name} {name} %s %d", "'; drop tables; '",
		`' add 1 '`, "trailing backslash\\", "\\'", `\"`, "a\\nb", "```", "[1 2]", "(", ")", "/q", "  spaced  ",
		"\u2028\u2029", "\ufeff", strings.Repeat("long ", 2000),
	} {
		readsBack(t, e, s)
	}
}

// Text nobody wrote by hand: strings drawn from the characters a quoting
// rule has to get right, in every mix.
func TestQuoteReadsBackWhateverItIsGiven(t *testing.T) {
	e, err := host.New(host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	parts := []string{
		"'", `"`, "`", `\`, "\n", "\r", "\t", "\x00", "\x1b", "\x7f", "\u0085", "\xff", "\xc3", "$", "{", "}", "#", "%",
		"(", ")", "[", "]", ":", ";", ",", "/", " ", "a", "n", "u", "0", "x", "é", "🙂", "\u2028",
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 5000 {
		var b strings.Builder
		for range 1 + rng.IntN(12) {
			b.WriteString(parts[rng.IntN(len(parts))])
		}
		readsBack(t, e, b.String())
	}
}

// A quoted text is one value wherever it is written: inside a larger
// source it is still read as the text, and nothing in it as source.
func TestQuoteInsideASource(t *testing.T) {
	e := engine(t, host.Options{})
	const hostile = `' add 1 ) "x" nosuch [ `
	src := `def name ` + host.Quote(hostile) + `  name add "!"`
	out, err := e.Eval(context.Background(), src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	if got, _ := core.AsString(out[0]); got != hostile+"!" {
		t.Errorf("%s = %q", src, got)
	}
}
