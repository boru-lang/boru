package parser

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	jsonic "github.com/tabnas/jsonic/go"
)

// Parse failures must surface as boru-voice [boru/syntax_error]s — or, for
// a source that ends inside an open structure, [boru/unfinished_input]s
// (NUR530) — same renderer, same position discipline, zero ANSI — never as
// raw library output (which used to leak an always-on color palette, an
// `--internal:` block, and the library docs link into the REPL and the
// wasm DOM).

// parseErrOf runs Parse on bad source and returns the translated error.
func parseErrOf(t *testing.T, src string) *core.BoruError {
	t.Helper()
	_, err := Parse(src)
	if err == nil {
		t.Fatalf("Parse(%q) must fail", src)
	}
	var ae *core.BoruError
	if !errors.As(err, &ae) {
		t.Fatalf("Parse(%q) must yield a *BoruError, got %T: %v", src, err, err)
	}
	return ae
}

func TestParseErrorTranslation(t *testing.T) {
	cases := []struct {
		src        string
		wantCode   string
		wantDetail string // substring of the boru-voice detail
		wantExtra  string // substring of a note/help line ("" = none asserted)
	}{
		{"(fn x]", "syntax_error", "unexpected `]` — nothing valid can appear here", "check for a missing bracket, quote, or value"},
		{"def s 'abc", "unfinished_input", "this string is never closed", "add the closing quote"},
		{`def s "a\u{zzzz}b"`, "syntax_error", "invalid unicode escape", "does not encode a valid unicode code point"},
		{`def s "a\x{zz}b"`, "syntax_error", "invalid ascii escape", "does not encode a valid ASCII character"},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			ae := parseErrOf(t, c.src)
			if ae.Code != c.wantCode {
				t.Fatalf("code = %q, want %s", ae.Code, c.wantCode)
			}
			if ae.Row <= 0 {
				t.Fatalf("translated parse error must keep the source position: %v", ae)
			}
			rendered := ae.Error()
			if !strings.Contains(rendered, c.wantDetail) {
				t.Fatalf("missing detail %q in:\n%s", c.wantDetail, rendered)
			}
			if c.wantExtra != "" && !strings.Contains(rendered, c.wantExtra) {
				t.Fatalf("missing note/help %q in:\n%s", c.wantExtra, rendered)
			}
			if strings.Contains(rendered, "\x1b[") {
				t.Fatalf("parse error must be ANSI-free:\n%q", rendered)
			}
			if strings.Contains(rendered, "tabnas") || strings.Contains(rendered, "--internal") {
				t.Fatalf("library internals must not leak:\n%s", rendered)
			}
		})
	}
}

func TestParseErrorSyntheticCodes(t *testing.T) {
	// Codes a real Parse cannot produce here still translate sensibly.
	mk := func(code, detail, src string) *jsonic.JsonicError {
		return &jsonic.JsonicError{Code: code, Detail: detail, Row: 1, Col: 1, Src: src}
	}
	cases := []struct {
		te       *jsonic.JsonicError
		wantCode string
		want     string
	}{
		{mk("unterminated_comment", "unterminated comment: /*", "/*"), "unfinished_input", "this comment is never closed"},
		{mk("end_of_source", "unexpected end of source", ""), "unfinished_input", "the source ends in the middle of an expression"},
		{mk("unprintable", "unprintable character: \x01", "\x01"), "syntax_error", "unprintable character inside a string"},
		{mk("internal", "internal error: boom", "boom"), "syntax_error", "parser-internal failure"},
		{mk("some_future_code", "novel detail", "x"), "syntax_error", "novel detail"},
	}
	for _, c := range cases {
		t.Run(c.te.Code, func(t *testing.T) {
			err := translateParseError(c.te, "x")
			var ae *core.BoruError
			if !errors.As(err, &ae) {
				t.Fatalf("want *BoruError, got %T", err)
			}
			if ae.Code != c.wantCode {
				t.Fatalf("code = %q, want %s", ae.Code, c.wantCode)
			}
			if !strings.Contains(ae.Error(), c.want) {
				t.Fatalf("missing %q in:\n%s", c.want, ae.Error())
			}
		})
	}
}

func TestParseErrorNonJsonicFallback(t *testing.T) {
	// An error of a type the library never answers is still the one error
	// type Parse answers: an internal_error that keeps the error's text,
	// so nothing is lost and nothing passes as the user's fault.
	err := translateParseError(errors.New("boom"), "src")
	ae, ok := err.(*core.BoruError)
	if !ok {
		t.Fatalf("a non-jsonic error must come back a *core.BoruError, got %T: %v", err, err)
	}
	if ae.Code != "internal_error" || ae.Detail != "parse error: boom" || ae.Hint != internalHint {
		t.Fatalf("got code %q, detail %q, hint %q", ae.Code, ae.Detail, ae.Hint)
	}
	if !strings.Contains(ae.Error(), "source position unknown") {
		t.Fatalf("an internal refusal has no position and must say so:\n%s", ae.Error())
	}
}

// TestParseContainsAPanic: Parse's last guard (containParsePanic) answers
// a panic in the parse — a defect in the parser, which no source reaches —
// as an internal_error that keeps the panic's text and the kernel's help,
// so the host's process outlives it; and it leaves a parse that did not
// panic as it was.
func TestParseContainsAPanic(t *testing.T) {
	vals, err := func() (vals []core.Value, err error) {
		defer containParsePanic("x y", &vals, &err)
		vals = []core.Value{core.NewInteger(1)}
		panic("boom")
	}()
	var be *core.BoruError
	if vals != nil || !errors.As(err, &be) {
		t.Fatalf("a panic must answer no values and a *core.BoruError, got %v, %T %v", vals, err, err)
	}
	if be.Code != "internal_error" || be.Detail != "internal parser error: boom" || be.Hint != internalHint {
		t.Errorf("got code %q, detail %q, hint %q", be.Code, be.Detail, be.Hint)
	}

	vals, err = func() (vals []core.Value, err error) {
		defer containParsePanic("1", &vals, &err)
		return []core.Value{core.NewInteger(1)}, nil
	}()
	if err != nil || len(vals) != 1 {
		t.Errorf("a parse that did not panic must pass as it was, got %v, %v", vals, err)
	}
}

func TestAsBoruErrorPassesABoruErrorThrough(t *testing.T) {
	// A *core.BoruError passes as itself, wrapped or not: the door keeps the
	// refusal's own code, detail and position rather than re-wrapping it.
	be := core.MakeBoruError("syntax_error", "the refusal", "x", "x", "")
	for _, err := range []error{be, fmt.Errorf("context: %w", be)} {
		if got := toBoruError(err, "x"); got != be {
			t.Fatalf("toBoruError(%v) = %v, want the refusal itself", err, got)
		}
	}
}

// TestParseErrorQuotesASnippet: a syntax error's detail quotes at most
// srcSnippetCap characters of the source — an unclosed string's text runs
// to the end of the source — and its report holds no control character
// the source did (NUR531).
func TestParseErrorQuotesASnippet(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"`abc`", "`abc`"},
		{strings.Repeat("x", srcSnippetCap), strings.Repeat("x", srcSnippetCap)},
		{strings.Repeat("x", srcSnippetCap+1), strings.Repeat("x", srcSnippetCap) + "…"},
		{strings.Repeat("é", srcSnippetCap+5), strings.Repeat("é", srcSnippetCap) + "…"},
	} {
		if got := srcSnippet(c.in); got != c.want {
			t.Errorf("srcSnippet(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	src := `print "` + strings.Repeat("x", 3000)
	ae := parseErrOf(t, src)
	want := `this string is never closed: "` + strings.Repeat("x", srcSnippetCap-1) + "…"
	if ae.Detail != want {
		t.Fatalf("detail = %q, want %q", ae.Detail, want)
	}
	if out := ae.Error(); len(out) > 1000 {
		t.Fatalf("the report of an unclosed string is %d bytes:\n%s", len(out), out)
	}

	ae = parseErrOf(t, "print 1 ] `a\x1bb")
	if out := ae.Error(); strings.ContainsRune(out, 0x1b) {
		t.Fatalf("a control character reached the report:\n%q", out)
	}
}

// TestHoleRefusalIsTheProgramsOwn: a refusal raised by the program in a
// template string's `${…}` hole is that program's refusal — its code and
// detail render the same first line as the program refused on its own — and
// it carries holeNote exactly once, however deeply the holes nest. It used
// to come back as a plain `interpolation expression error: %w` wrap, the one
// error Parse answered that was not a *core.BoruError.
func TestHoleRefusalIsTheProgramsOwn(t *testing.T) {
	firstLine := func(s string) string { return strings.SplitN(s, "\n", 2)[0] }
	for _, c := range []struct{ src, program, code string }{
		{"`${1e400}`", "1e400", "float_overflow"},
		{"`x${1__0}y`", "1__0", "syntax_error"},
		{"`${[1,,2]}`", "[1,,2]", "syntax_error"},
		{"`${`${1__0}`}`", "1__0", "syntax_error"},
		{"`a${`b${`c${1e400}`}`}`", "1e400", "float_overflow"},
		{"{k: `${{a/ss}}`}", "{a/ss}", "syntax_error"},
	} {
		_, err := Parse(c.src)
		ae, ok := err.(*core.BoruError)
		if !ok {
			t.Fatalf("Parse(%q) answered %T, not a *core.BoruError: %v", c.src, err, err)
		}
		if ae.Code != c.code {
			t.Errorf("Parse(%q): code %q, want %q", c.src, ae.Code, c.code)
		}
		alone := parseErrOf(t, c.program)
		if got, want := firstLine(ae.Error()), firstLine(alone.Error()); got != want {
			t.Errorf("Parse(%q): first line %q, want the program's own %q", c.src, got, want)
		}
		if n := strings.Count(ae.Error(), "= note: "+holeNote); n != 1 {
			t.Errorf("Parse(%q): the hole note appears %d times, want once:\n%s", c.src, n, ae.Error())
		}
	}
}
