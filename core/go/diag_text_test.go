package core

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

// Tests for the text rules a diagnostic writes by (diag_text.go): what a
// report quotes is escaped, and a source excerpt is cut to a window of
// diagLineCap columns around its caret (NUR531; plan §6.3–6.4).

func TestDiagText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"plain text", "plain text"},
		{"a\nb\tc", "a\nb\tc"},
		{"a\rb", `a\rb`},
		{"a\x1bb", `a\u001bb`},
		{"\x00\x01\x1f", `\u0000\u0001\u001f`},
		{"a\x7fb", `a\u007fb`},
		{"a\u0085b\u009bc", `a\u0085b\u009bc`},
		{"a\xffb", "a\uFFFDb"},
		{"\uFFFD é ✓", "\uFFFD é ✓"},
		// A string that needs escaping keeps its newlines and tabs.
		{"x\x1b\ny\tz", "x\\u001b\ny\tz"},
	}
	for _, c := range cases {
		if got := DiagText(c.in); got != c.want {
			t.Errorf("DiagText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// diagSafe reports whether s holds no byte a terminal acts on: nothing
// below U+0020 but newline and tab, no DEL, no C1, and valid UTF-8.
func diagSafe(s string) bool {
	return !diagNeedsEscape(s)
}

func TestDiagTextIsSafe(t *testing.T) {
	rng := rand.New(rand.NewSource(531))
	for i := 0; i < 2000; i++ {
		s := randomDiagLine(rng, 40)
		if got := DiagText(s); !diagSafe(got) {
			t.Fatalf("DiagText(%q) = %q still holds a control character", s, got)
		}
	}
}

func TestDiagRuneWidth(t *testing.T) {
	for r, want := range map[rune]int{
		'a': 1, 'é': 1, '\t': 1, utf8.RuneError: 1, '…': 1,
		'\r': 2,
		0x1b: 6, 0x00: 6, 0x7f: 6, 0x85: 6, 0x9f: 6,
	} {
		if got := diagRuneWidth(r); got != want {
			t.Errorf("diagRuneWidth(%U) = %d, want %d", r, got, want)
		}
	}
}

func TestSiteLines(t *testing.T) {
	cases := []struct {
		src      string
		row, ctx int
		want     []string
		at       int
	}{
		{"a\nb\nc\nd", 1, 2, []string{"a", "b", "c"}, 0},
		{"a\nb\nc\nd\ne\nf", 3, 2, []string{"a", "b", "c", "d", "e"}, 2},
		{"a\nb\nc\nd\ne\nf\ng\nh", 6, 2, []string{"d", "e", "f", "g", "h"}, 2},
		{"a\nb\nc\nd\ne\nf", 4, 0, []string{"d"}, 0},
		// A source shorter than row: its last line is the located one.
		{"a\nb\nc", 5, 2, []string{"a", "b", "c"}, 2},
		{"1\n2\n3", 4, 1, []string{"2", "3"}, 1},
		{"x", 10, 2, []string{"x"}, 0},
		// A CRLF line break leaves no carriage return; one inside a line
		// stays, for the site to escape.
		{"a\r\nb\rx\r\nc\r\n", 2, 1, []string{"a", "b\rx", "c"}, 1},
		{"", 1, 1, []string{""}, 0},
	}
	for _, c := range cases {
		got, at := siteLines(c.src, c.row, c.ctx)
		if strings.Join(got, "|") != strings.Join(c.want, "|") || at != c.at {
			t.Errorf("siteLines(%q, %d, %d) = %q at %d, want %q at %d", c.src, c.row, c.ctx, got, at, c.want, c.at)
		}
	}
}

func TestSiteSpan(t *testing.T) {
	cases := []struct {
		line               string
		col                int
		sub                string
		start, width, totl int
	}{
		{"print nosuchword", 7, "nosuchword", 6, 10, 16},
		// An escaped character before the caret moves it; one under it
		// widens it.
		{"print `a\x1bb` foo", 13, "foo", 17, 3, 20},
		{"print `a\x1bb` foo", 7, "`a\x1bb`", 6, 10, 20},
		// A token's characters are counted, not its bytes.
		{`print "éé" x`, 7, `"éé"`, 6, 4, 12},
		// A token over several lines is underlined to its first line's end.
		{"add [1", 5, "[1\n2]", 4, 2, 6},
		{"abc", 2, "bcdef", 1, 2, 3},
		// An empty token still has one caret; a column past the line's end
		// stands where it says.
		{"ab", 1, "", 0, 1, 2},
		{"ab", 5, "x", 4, 1, 2},
	}
	for _, c := range cases {
		start, width, total := siteSpan(c.line, c.col, c.sub)
		if start != c.start || width != c.width || total != c.totl {
			t.Errorf("siteSpan(%q, %d, %q) = %d, %d, %d; want %d, %d, %d", c.line, c.col, c.sub, start, width, total, c.start, c.width, c.totl)
		}
	}
}

func TestSiteWindow(t *testing.T) {
	cases := []struct{ start, width, total, want int }{
		{0, 5, 100, 0},
		{150, 5, diagLineCap, 0},
		// A long line whose caret is near its start keeps the start.
		{6, 3000, 3007, 0},
		{70, 3, 10000, 0},
		// One whose caret is past the first window shows the caret a third
		// of the way in.
		{10009, 10, 20000, 10009 - diagLineCap/3},
		{200, 3, 300, 200 - diagLineCap/3},
		// A caret past a short line's end, beyond the window.
		{500, 1, 10, 500 - diagLineCap/3},
	}
	for _, c := range cases {
		if got := siteWindow(c.start, c.width, c.total); got != c.want {
			t.Errorf("siteWindow(%d, %d, %d) = %d, want %d", c.start, c.width, c.total, got, c.want)
		}
	}
}

func TestSiteText(t *testing.T) {
	long := strings.Repeat("abcdefghij", 30) // 300 columns
	cases := []struct {
		line string
		lo   int
		want string
	}{
		{"", 0, ""},
		{"", 50, ""},
		{"print `a\x1bb`", 0, "print `a\\u001bb`"},
		{long, 0, long[:diagLineCap] + diagCut},
		{long, 100, diagCut + long[100:100+diagLineCap] + diagCut},
		{long, 200, diagCut + long[200:]},
		// A line that ends before the window shows only the mark.
		{"short", 50, diagCut},
		// An escape is never cut: one that would cross the window's right
		// edge is left out with the rest.
		{strings.Repeat("a", diagLineCap-2) + "\x1b", 0, strings.Repeat("a", diagLineCap-2) + diagCut},
		// Nor is one at the left edge: the window starts after it.
		{"ab\x1bcd", 4, diagCut + "cd"},
	}
	for _, c := range cases {
		if got := siteText(c.line, c.lo); got != c.want {
			t.Errorf("siteText(%q, %d) = %q, want %q", c.line, c.lo, got, c.want)
		}
	}
}

func TestSiteIndent(t *testing.T) {
	cases := []struct {
		line      string
		lo, start int
		want      string
	}{
		{"print x", 0, 6, "      "},
		// A tab is copied, an escape is spaced as wide as it is written.
		{"\t\tprint x", 0, 8, "\t\t      "},
		{"a\x1bb x", 0, 9, strings.Repeat(" ", 9)},
		// A cut before the window takes a column for its mark.
		{strings.Repeat("a", 300), 100, 150, " " + strings.Repeat(" ", 50)},
		// A line that ends before the window: the mark, then the distance
		// from the window's start.
		{"short", 100, 153, " " + strings.Repeat(" ", 53)},
		// A caret past the line's end.
		{"ab", 0, 4, "    "},
	}
	for _, c := range cases {
		if got := siteIndent(c.line, c.lo, c.start); got != c.want {
			t.Errorf("siteIndent(%q, %d, %d) = %q, want %q", c.line, c.lo, c.start, got, c.want)
		}
	}
}

func TestSiteCaption(t *testing.T) {
	long := strings.Repeat("m", diagLineCap+10)
	cases := []struct{ msg, want string }{
		{"undefined word: x", "undefined word: x"},
		{"a\x1bb\rc", `a\u001bb\rc`},
		{"first line\nsecond line", "first line " + diagCut},
		{long, long[:diagLineCap] + diagCut},
		{strings.Repeat("m", diagLineCap-1) + "\x1b", strings.Repeat("m", diagLineCap-1) + diagCut},
	}
	for _, c := range cases {
		if got := siteCaption(c.msg); got != c.want {
			t.Errorf("siteCaption(%q) = %q, want %q", c.msg, got, c.want)
		}
	}
}

// TestRenderEscapesEveryText renders an error whose every text holds a
// control character: none reaches the report.
func TestRenderEscapesEveryText(t *testing.T) {
	repl := "fix\x1b"
	e := &BoruError{
		Code: "c\x1bd", Detail: "detail \x1b[2J here\rover", Row: 1, Col: 8,
		Src: "x\x1b", Hint: "hint\x07", File: "f\x1b.boru",
		FullSource: "print `\x1b[31m` x\x1b\nnext\u009b\xff",
		Notes:      []string{"note\x1b"},
		Suggestions: []DiagSuggestion{
			{Message: "help\x1b", Replacement: &repl},
		},
		Spans: []DiagSpan{
			{Pos: SrcPos{Row: 2, Col: 1, Src: "next"}, Label: "span\x1b", File: "g\x1b.boru"},
			{Pos: SrcPos{Row: 0}, Label: "unplaced\x1b"},
		},
	}
	for _, color := range []bool{false, true} {
		out := e.Render(RenderOpts{Color: color})
		if color {
			// The palette's own escapes are the report's; take them out
			// and nothing a terminal acts on may remain.
			for _, c := range []string{cReset, cBold, cRed, cBlue, cCyan, cGreen, cYellow} {
				out = strings.ReplaceAll(out, c, "")
			}
		}
		if !diagSafe(out) {
			t.Fatalf("color=%v: a control character reached the report:\n%q", color, out)
		}
	}
	plain := e.Error()
	for _, want := range []string{
		`[boru/c\u001bd]: detail \u001b[2J here\rover`,
		`--> f\u001b.boru:1:8`,
		"1 | print `\\u001b[31m` x\\u001b",
		`= hint\u0007`,
		`--> g\u001b.boru:2:1`,
		"2 | next\\u009b\uFFFD",
		`= note: unplaced\u001b`,
		`= note: note\u001b`,
		`= help: help\u001b`,
		`fix\u001b`,
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain report lacks %q:\n%s", want, plain)
		}
	}

	d := CheckDiagnostic{
		Code: "c", Detail: "d", Row: 1, Col: 1, Src: "x\x1b", Severity: SeverityError,
		Notes:       []string{"n\x1b"},
		Suggestions: []DiagSuggestion{{Message: "s\x1b", Replacement: &repl}},
	}
	if out := RenderCheckDiagnostic(d, "x\x1b = 1", "", RenderOpts{}); !diagSafe(out) {
		t.Fatalf("a control character reached the check block:\n%q", out)
	}
}

// TestRenderCapsLongLines renders sites on lines far wider than the cap:
// each line of the report stays bounded, and the caret stays under the
// token.
func TestRenderCapsLongLines(t *testing.T) {
	long := "print [" + strings.Repeat("1 ", 5000) + "] nosuchword"
	src := long + "\n" + long + "\n" + long
	col := utf8.RuneCountInString(long) - len("nosuchword") + 1
	e := &BoruError{Code: "undefined_word", Detail: "undefined word: nosuchword",
		Row: 2, Col: col, Src: "nosuchword", FullSource: src}
	out := e.Error()
	// The gutter, the window, two cut marks; the caret line adds the
	// caption, which is held to the cap too.
	bound := 8 + diagLineCap + 2
	for _, line := range strings.Split(out, "\n") {
		if n := utf8.RuneCountInString(line); n > 2*bound {
			t.Fatalf("a line of %d characters in the report:\n%s", n, line)
		}
	}
	checkCaretUnder(t, out, "2 | ", "nosuchword")

	// An unclosed string running to the end of a long line: its caret
	// ends at the window's edge.
	unclosed := `print "` + strings.Repeat("x", 3000)
	e = &BoruError{Code: "syntax_error", Detail: "this string is never closed", Row: 1, Col: 7,
		Src: unclosed[6:], FullSource: unclosed}
	out = e.Error()
	if len(out) > 4*diagLineCap {
		t.Fatalf("the report of an unclosed string is %d bytes:\n%s", len(out), out)
	}
	checkCaretUnder(t, out, "1 | ", `"xxx`)
}

// TestRenderCaretUnderToken renders random lines — controls, tabs, wide
// escapes, characters of several bytes, lengths either side of the cap —
// and checks that the caret stands under the token's escaped text when
// a terminal expands the tabs.
func TestRenderCaretUnderToken(t *testing.T) {
	rng := rand.New(rand.NewSource(626))
	for i := 0; i < 3000; i++ {
		before := randomDiagLine(rng, 1+rng.Intn(2*diagLineCap))
		after := randomDiagLine(rng, rng.Intn(diagLineCap))
		token := "tok" + string(rune('a'+rng.Intn(26)))
		line := before + token + after
		col := utf8.RuneCountInString(before) + 1
		src := "first line\n" + line + "\nlast line"
		e := &BoruError{Code: "x", Detail: "d", Row: 2, Col: col, Src: token, FullSource: src}
		out := e.Error()
		if !diagSafe(out) {
			t.Fatalf("case %d: a control character reached the report:\n%q", i, out)
		}
		checkCaretUnder(t, out, "2 | ", token)
	}
}

// checkCaretUnder finds the report's line carrying gutter and the caret
// line under it, expands their tabs as a terminal with stops every eight
// columns does, and checks that the caret starts under token.
func checkCaretUnder(t *testing.T, out, gutter, token string) {
	t.Helper()
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if !strings.Contains(l, gutter) || i+1 >= len(lines) {
			continue
		}
		text, caret := expandTabs(l), expandTabs(lines[i+1])
		c := strings.IndexAny(string(caret), "^-")
		if c < 0 {
			t.Fatalf("no caret under %q:\n%s", l, out)
		}
		if c+len(token) > len(text) || string(text[c:c+len(token)]) != token {
			t.Fatalf("the caret is not under %q:\n%s\n%s", token, string(text), string(caret))
		}
		return
	}
	t.Fatalf("no line %q in the report:\n%s", gutter, out)
}

// expandTabs returns s's characters with each tab expanded to the next
// multiple of eight columns, every other character one column.
func expandTabs(s string) []rune {
	var out []rune
	for _, r := range s {
		if r == '\t' {
			out = append(out, ' ')
			for len(out)%8 != 0 {
				out = append(out, ' ')
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

// randomDiagLine returns n characters drawn from printable ASCII, tabs,
// C0 controls, DEL, C1 controls, characters of several bytes and bytes
// that are not UTF-8 — no newline.
func randomDiagLine(rng *rand.Rand, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		switch k := rng.Intn(20); {
		case k < 12:
			b.WriteByte(byte(' ' + rng.Intn(95)))
		case k < 14:
			b.WriteByte('\t')
		case k < 16:
			c := byte(rng.Intn(0x20))
			if c == '\n' {
				c = '\r'
			}
			b.WriteByte(c)
		case k < 17:
			b.WriteByte(0x7f)
		case k < 18:
			b.WriteRune(rune(0x80 + rng.Intn(0x20)))
		case k < 19:
			b.WriteRune([]rune("éßж✓€")[rng.Intn(5)])
		default:
			b.WriteByte(byte(0x80 + rng.Intn(0x40)))
		}
	}
	return b.String()
}

// TestDiagQuote: a report quotes a text escaped and held to diagTextCap
// characters, the cut marked; the Error value keeps the whole of it.
func TestDiagQuote(t *testing.T) {
	short := strings.Repeat("é", diagTextCap)
	if got := diagQuote(short); got != short {
		t.Fatalf("a text of diagTextCap characters is quoted whole, got %d bytes", len(got))
	}
	long := strings.Repeat("a\x1b", diagTextCap)
	want := strings.Repeat(`a\u001b`, diagTextCap/2) + diagCut
	if got := diagQuote(long); got != want {
		t.Fatalf("diagQuote cut %q…, want %q…", got[:20], want[:20])
	}

	e := &BoruError{Code: "user_error", Detail: strings.Repeat("m", 10*diagTextCap)}
	out := e.Error()
	if !strings.HasPrefix(out, "[boru/user_error]: "+strings.Repeat("m", diagTextCap)+diagCut+"\n") {
		t.Fatalf("a long detail is not cut at diagTextCap:\n%.80q", out)
	}
	if v := NewError(e); func() string { info, _ := AsError(v); return info.Message }() != e.Detail {
		t.Fatal("the Error value must keep the whole message")
	}
}
