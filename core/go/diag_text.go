package core

import (
	"strings"
	"unicode/utf8"
)

// This file holds the rules a diagnostic writes its text by (NUR531,
// design/CLI-BASE-LAYER.0.md §6.3–6.4). Whatever a report quotes — a
// line of the source, a message, a label, a file's name — is escaped, so
// no text from a program or its data can move a terminal's cursor or
// change its state; and a source excerpt is capped, so a minified program
// or a line of data cannot flood the report.

// diagLineCap is the most columns of one source line a site shows. A
// longer line is cut to a window of this many columns around the caret,
// each cut marked with `…`, and every line of the site is cut to the same
// columns, so they stay aligned. With the few context lines a site shows,
// it bounds an excerpt whatever the size of the source; the caption after
// the caret is held to the same width.
const diagLineCap = 160

// diagTextCap is the most characters of one text a report quotes — its
// detail, a note, a label, a hint, a suggestion. A message is what the
// program or the engine chose, and is seldom long, but one can quote data
// of any size (`raise` a file's text, an identifier a megabyte long): the
// report shows how it starts, and the Error value keeps it whole.
const diagTextCap = 2000

// diagCut marks where a report cuts a line, a caption or a text.
const diagCut = "…"

// DiagText returns s as a diagnostic writes it: a newline and a tab as
// they are, a carriage return as `\r`, every other control character —
// C0, DEL or C1 — as `\u00XX` (the escapes canon spells them with), and a
// byte that is not UTF-8 as U+FFFD. Nothing in the result is a character
// a terminal acts on. A host that writes an error's text itself — the
// message an Error value carries, a code, a detail it reads off the error
// — passes it through here, as the renderer does.
func DiagText(s string) string {
	if !diagNeedsEscape(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		writeDiagRune(&b, r)
	}
	return b.String()
}

// diagQuote is a text as a report quotes it: escaped (DiagText) and held
// to diagTextCap characters, the cut marked.
func diagQuote(s string) string {
	n := 0
	for i := range s {
		if n == diagTextCap {
			return DiagText(s[:i]) + diagCut
		}
		n++
	}
	return DiagText(s)
}

// diagNeedsEscape reports whether DiagText changes s.
func diagNeedsEscape(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 && c != '\n' && c != '\t' || c == 0x7f || isC1At(s, i) {
			return true
		}
	}
	return !utf8.ValidString(s)
}

// writeDiagRune writes r as DiagText does. Ranging over a string yields
// U+FFFD for a byte that is not UTF-8, which is written as itself.
func writeDiagRune(b *strings.Builder, r rune) {
	switch {
	case r == '\n' || r == '\t':
		b.WriteRune(r)
	case r == '\r':
		b.WriteString(`\r`)
	case r < 0x20 || r == 0x7f || r >= 0x80 && r <= 0x9f:
		writeControlEscape(b, byte(r))
	default:
		b.WriteRune(r)
	}
}

// diagRuneWidth is the columns r takes once a site writes it: an escaped
// control character is as wide as its escape; every other character
// takes one column — a tab too, which the caret's indent copies rather
// than measures (siteIndent). A source line holds no newline.
func diagRuneWidth(r rune) int {
	switch {
	case r == '\r':
		return 2
	case r < 0x20 && r != '\t' || r == 0x7f || r >= 0x80 && r <= 0x9f:
		return 6
	}
	return 1
}

// siteLines returns the lines of src a site shows — the located line,
// which is line row or the source's last line when it has fewer, and up
// to ctx lines either side — with the index of the located line among
// them. A carriage return ending a line is a CRLF source's line break and
// is dropped. It reads the source once and keeps only what it shows: a
// site never splits the whole of a source that may be large.
func siteLines(src string, row, ctx int) ([]string, int) {
	var lines []string
	for i := 0; ; i++ {
		line, rest, more := strings.Cut(src, "\n")
		lines = append(lines, strings.TrimSuffix(line, "\r"))
		if i <= row-1 && len(lines) > ctx+1 {
			// Up to the located line, keep the ctx lines before the one
			// just read: that one is the located line, or is it should
			// the source end here.
			lines = lines[1:]
		}
		if !more || i == row-1+ctx {
			at := len(lines) - 1
			if i > row-1 {
				at -= i - (row - 1)
			}
			return lines, at
		}
		src = rest
	}
}

// siteSpan measures the located line: the columns the caret starts at
// and covers, and the columns the whole line takes, each counted as the
// site writes the line (an escaped control character is as wide under
// the caret as above it). The caret covers the token's characters from
// col (1-based) — those of sub's first line, at least one — and no
// further than the line's end; a column past the end (an error at the
// end of the source) puts the caret there.
func siteSpan(line string, col int, sub string) (start, width, total int) {
	first, _, _ := strings.Cut(sub, "\n")
	n := max(utf8.RuneCountInString(first), 1)
	k := 0
	for _, r := range line {
		w := diagRuneWidth(r)
		switch {
		case k < col-1:
			start += w
		case k < col-1+n:
			width += w
		}
		total += w
		k++
	}
	if k < col-1 {
		start += col - 1 - k
	}
	return start, max(width, 1), total
}

// siteWindow returns the first column of the lines a site shows: 0 when
// the located line and its caret fit in diagLineCap columns, or when the
// caret stands near enough the start to show with some of what it
// covers; otherwise a third of the window before the caret, so the caret
// keeps some of the line before it in view. Either way the caret starts
// inside the window.
func siteWindow(start, width, total int) int {
	if max(total, start+width) <= diagLineCap || start+min(width, diagLineCap/2) < diagLineCap {
		return 0
	}
	return start - diagLineCap/3
}

// siteSkip returns the byte offset and column of line's first character
// at or past column lo.
func siteSkip(line string, lo int) (i, col int) {
	for i < len(line) && col < lo {
		r, size := utf8.DecodeRuneInString(line[i:])
		col += diagRuneWidth(r)
		i += size
	}
	return i, col
}

// siteText writes line as a site shows it: escaped, from its first
// character at or past column lo up to column lo+diagLineCap, with a cut
// at either end marked.
func siteText(line string, lo int) string {
	var b strings.Builder
	i, col := siteSkip(line, lo)
	if i > 0 {
		b.WriteString(diagCut)
	}
	for i < len(line) {
		r, size := utf8.DecodeRuneInString(line[i:])
		w := diagRuneWidth(r)
		if col+w > lo+diagLineCap {
			b.WriteString(diagCut)
			break
		}
		writeDiagRune(&b, r)
		col += w
		i += size
	}
	return b.String()
}

// siteIndent returns the blank that sets the caret under column start of
// line as siteText writes it from column lo: a column for the cut mark, a
// space for each column of what the line shows before the caret, but a
// tab for a tab, so the caret lines up whatever the terminal's tab stops.
// A line that ends before lo shows only the mark, and the caret stands
// as far past it as start is past lo.
func siteIndent(line string, lo, start int) string {
	var b strings.Builder
	i, col := siteSkip(line, lo)
	if i > 0 {
		b.WriteByte(' ')
	}
	col = max(col, lo)
	for i < len(line) && col < start {
		r, size := utf8.DecodeRuneInString(line[i:])
		w := diagRuneWidth(r)
		if r == '\t' {
			b.WriteByte('\t')
		} else {
			b.WriteString(strings.Repeat(" ", w))
		}
		col += w
		i += size
	}
	b.WriteString(strings.Repeat(" ", start-col))
	return b.String()
}

// siteCaption is the caption a site writes after its caret: msg's first
// line, escaped and held to diagLineCap columns, with a cut marked. The
// whole message is the report's first line; the caption names it.
func siteCaption(msg string) string {
	line, _, more := strings.Cut(msg, "\n")
	var b strings.Builder
	col := 0
	for _, r := range line {
		w := diagRuneWidth(r)
		if col+w > diagLineCap {
			b.WriteString(diagCut)
			return b.String()
		}
		writeDiagRune(&b, r)
		col += w
	}
	if more {
		b.WriteString(" " + diagCut)
	}
	return b.String()
}
