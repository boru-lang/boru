package parser

import (
	"errors"
	"fmt"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	jsonic "github.com/tabnas/jsonic/go"
)

// A source that ends inside an open structure is refused as
// unfinished_input where the innermost open structure opened (NUR530), and
// the same source with the structure closed parses: each row pairs the two.
func TestUnfinishedStructures(t *testing.T) {
	cases := []struct {
		src, closer string // the unfinished source, and what closes it
		row, col    int    // where the refusal points
		detail      string
	}{
		{"[1 2", "]", 1, 1, "this `[` is never closed"},
		{"[1,", "]", 1, 1, "this `[` is never closed"},
		{"{a:1", "}", 1, 1, "this `{` is never closed"},
		{"{a:", "1}", 1, 1, "this `{` is never closed"},
		{"x (1 2", ")", 1, 3, "this `(` is never closed"},
		{"x.(1", ")", 1, 3, "this `(` is never closed"},
		{"[1 [2 {a:3", "}]]", 1, 7, "this `{` is never closed"},
		{"[1 2]\n[3", "]", 2, 1, "this `[` is never closed"},
		{"x 'abc", "'", 1, 3, "this string is never closed: 'abc"},
		{`x "abc`, `"`, 1, 3, `this string is never closed: "abc`},
		{"x `ab", "`", 1, 3, "this template string is never closed"},
		{"`a${1", "}`", 1, 3, "this `${` is never closed"},
		{"1 /* c", " */", 1, 3, "this comment is never closed"},
		{"x Box<Integer", ">", 1, 3, "this `Box<` is never closed"},
		{"x <a>", "</a>", 1, 3, "xml: unterminated element <a>"},
		{"<a x='1", "'/>", 1, 6, `xml: unterminated value for attribute "x" in <a>`},
		{"<a>${1", "}</a>", 1, 4, "xml: unterminated ${...} interpolation"},
		{"<a x='${`t}'/>", "`}'/>", 1, 7, "xml: unterminated ${...} interpolation"},
		{"<a><!-- c", " --></a>", 1, 4, "xml: unterminated comment in <a>"},
		// Columns count characters, as the grammar's positions do.
		{"'🙂' [1", "]", 1, 5, "this `[` is never closed"},
		{"'🙂' <a>", "</a>", 1, 5, "xml: unterminated element <a>"},
	}
	for _, c := range cases {
		_, err := Parse(c.src)
		var be *core.BoruError
		if !errors.As(err, &be) || !IsUnfinished(err) {
			t.Errorf("%q: %v, want an unfinished_input refusal", c.src, err)
			continue
		}
		if be.Row != c.row || be.Col != c.col || be.Detail != c.detail {
			t.Errorf("%q: %d:%d %q, want %d:%d %q", c.src, be.Row, be.Col, be.Detail, c.row, c.col, c.detail)
		}
		if len(be.Notes) != 1 {
			t.Errorf("%q: notes %q, want the one saying where the source ends", c.src, be.Notes)
		}
		if _, err := Parse(c.src + c.closer); err != nil {
			t.Errorf("%q closed: %v", c.src+c.closer, err)
		}
	}
}

// A source that is wrong whatever follows it is a syntax_error, never
// unfinished: a closer that closes nothing open, an XML literal refused
// inside a structure (the literal took the rest of the source, so the
// structure only looks unclosed), and a `${…}` hole's program, which is
// whole once the hole closes.
func TestMalformedIsNotUnfinished(t *testing.T) {
	for _, src := range []string{
		"[1 2}", "(1]", "{a:1]", "[1 2]]", "(,)", "a:1 b:",
		"<a></b>", "[<a></b>]", "[<a></b>", "{k:<a x=1/>",
		"<a>${[1}</a>", "<a>${(}</a>", "<a>${<b>}</a>", "<a x='${[1}'/>",
	} {
		_, err := Parse(src)
		var be *core.BoruError
		if !errors.As(err, &be) || be.Code != "syntax_error" || IsUnfinished(err) {
			t.Errorf("%q: %v, want a syntax_error", src, err)
		}
	}
}

func TestIsUnfinished(t *testing.T) {
	_, unfinished := Parse("[1")
	_, malformed := Parse("[1}")
	for _, c := range []struct {
		err  error
		want bool
	}{
		{unfinished, true},
		{fmt.Errorf("reading the prompt: %w", unfinished), true},
		{&core.BoruError{Code: "unfinished_input"}, true},
		{malformed, false},
		{errors.New("unfinished_input"), false},
		{nil, false},
	} {
		if got := IsUnfinished(c.err); got != c.want {
			t.Errorf("IsUnfinished(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

// A parse that refuses an XML literal leaves no record on its pooled parser
// for the next parse to report.
func TestXmlFaultDoesNotOutliveItsParse(t *testing.T) {
	bp := newBoruParser()
	for range 2 {
		if _, _, err := bp.parse("[<a></b>]", 0); err == nil || IsUnfinished(err) {
			t.Fatalf("[<a></b>]: %v, want the literal's syntax_error", err)
		}
		_, _, err := bp.parse("[1", 0)
		var be *core.BoruError
		if !errors.As(err, &be) || be.Detail != "this `[` is never closed" {
			t.Fatalf("[1 after a refused literal: %v, want the list's refusal", err)
		}
	}
}

// The opener helpers answer nil for a rule no other rule pushed — never so
// in boru's grammar — and the refusal then points at the end of the source
// instead of dereferencing nothing. The refusal is raised on a copy, so the
// token it copies keeps no error.
func TestUnfinishedOpeners(t *testing.T) {
	end := &jsonic.Token{Src: "<end>"}
	ctx := &jsonic.Context{T0: end}
	for _, r := range []*jsonic.Rule{{}, {Parent: jsonic.NoRule}} {
		for name, opener := range map[string]func(*jsonic.Rule) *jsonic.Token{
			"pusherOpen": pusherOpen, "angleOpen": angleOpen,
		} {
			if o := opener(r); o != nil {
				t.Errorf("%s on a rule with no pusher: %v, want nil", name, o)
			}
			if tk := endsInside(endInGroup, opener)(r, ctx); tk.Err != endInGroup || tk.Src != "<end>" {
				t.Errorf("%s: refusal %q on %q, want %q on the end of the source", name, tk.Err, tk.Src, endInGroup)
			}
		}
	}
	open := &jsonic.Token{Src: "Box"}
	r := &jsonic.Rule{Parent: &jsonic.Rule{O0: open, C0: &jsonic.Token{Src: "<"}}}
	if tk := endsInside(endInAngle, angleOpen)(r, ctx); tk.Err != endInAngle || tk.Src != "Box<" {
		t.Errorf("angle refusal %q on %q, want %q on Box<", tk.Err, tk.Src, endInAngle)
	}
	if open.Err != "" || open.Src != "Box" || end.Err != "" {
		t.Errorf("the refusal marked the tokens it copied: %q %q / %q", open.Err, open.Src, end.Err)
	}
	// An implicit list or map — no bracket of its own — closes at the end.
	if openedBy(jsonic.TinOS)(&jsonic.Rule{O0: jsonic.NoToken}, nil) {
		t.Error("an implicit list read as opened by `[`")
	}
}

func TestUnfinishedText(t *testing.T) {
	if _, _, _, ok := unfinishedText("unexpected", "x"); ok {
		t.Error("a code naming no structure read as unfinished")
	}
	for _, c := range []struct {
		src      string
		at       int
		row, col int
	}{
		{"ab", 0, 1, 1},
		{"ab\ncd", 4, 2, 2},
		{"🙂x", 4, 1, 2},
	} {
		if row, col := srcPosAt(c.src, c.at); row != c.row || col != c.col {
			t.Errorf("srcPosAt(%q, %d) = %d:%d, want %d:%d", c.src, c.at, row, col, c.row, c.col)
		}
	}
}

// A hole's program refused as unfinished is malformed at the hole; any
// other refusal keeps its code; an error with no code is a syntax_error.
func TestHoleRefusal(t *testing.T) {
	s := "<a>${x}</a>"
	for _, c := range []struct {
		inner      error
		code, want string
	}{
		{&core.BoruError{Code: "unfinished_input", Detail: "this `[` is never closed"}, "syntax_error", "xml: in ${...}: this `[` is never closed"},
		{&core.BoruError{Code: "evaluation_limit", Detail: "too deep"}, "evaluation_limit", "xml: in ${...}: too deep"},
		{errors.New("boom"), "syntax_error", "xml: in ${...}: boom"},
	} {
		var be *core.BoruError
		if err := holeRefusal(s, 3, c.inner); !errors.As(err, &be) || be.Code != c.code || be.Detail != c.want || be.Row != 1 || be.Col != 4 {
			t.Errorf("holeRefusal(%v) = %v, want %s %q at 1:4", c.inner, err, c.code, c.want)
		}
	}
	// A scan's fault reads as its message wherever it is printed raw.
	if got := (&xmlFault{msg: "xml: unterminated element <a>"}).Error(); got != "xml: unterminated element <a>" {
		t.Errorf("xmlFault.Error() = %q", got)
	}
	// An error the scan did not raise itself passes through xmlRefusal.
	limit := core.MakeBoruError("evaluation_limit", "too deep", "", s, "")
	if err := xmlRefusal(s, limit); err != error(limit) {
		t.Errorf("xmlRefusal rewrapped %v as %v", limit, err)
	}
}
