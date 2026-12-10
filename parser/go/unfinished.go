package parser

import (
	"errors"
	"unicode/utf8"

	core "github.com/boru-lang/boru/core/go"
	jsonic "github.com/tabnas/jsonic/go"
)

// This file holds the parser's answer to a source that ends inside an open
// structure (NUR530). Such a source is the beginning of a program, not a
// wrong one: a list, map or group, a string, template string or `${…}` hole,
// a comment, a type argument list or an XML literal was opened and the
// source ended before it was closed. The parser refuses it — it never
// supplies the missing closer, so a file cut short is never run as if it
// were whole — and the refusal carries the code `unfinished_input` rather
// than `syntax_error`, so a prompt can tell input it should ask the rest of
// from input that is wrong (IsUnfinished).

// IsUnfinished reports whether err refuses a source that ends inside an
// open structure: a list, map or group, a string, a template string or its
// `${…}` hole, a comment, a type argument list, or an XML literal opened and
// never closed. Such a refusal is a *core.BoruError with the code
// `unfinished_input`, positioned where the innermost open structure opened.
// A prompt that meets one reads another line and parses the two together;
// any other error, and nil, answers false.
func IsUnfinished(err error) bool {
	var be *core.BoruError
	return errors.As(err, &be) && be.Code == "unfinished_input"
}

// The tabnas error codes the grammar raises where the source ends inside a
// structure, one per structure. translateParseError turns each into an
// unfinished_input refusal (unfinishedText).
const (
	endInList     = "unfinished_list"
	endInMap      = "unfinished_map"
	endInGroup    = "unfinished_group"
	endInTemplate = "unfinished_template"
	endInHole     = "unfinished_hole"
	endInAngle    = "unfinished_angle"
)

// endsInside is the error of the alternate that meets the end of the source
// while a structure is open. It raises code on a copy of the token that
// opened the structure (opener), so the refusal points where the structure
// opened, not at the end of the source, and names it by that token's text.
// An opener that finds no token — a rule no other rule pushed, which boru's
// grammar never makes — leaves the refusal at the end of the source.
func endsInside(code string, opener func(*jsonic.Rule) *jsonic.Token) jsonic.AltError {
	return func(r *jsonic.Rule, ctx *jsonic.Context) *jsonic.Token {
		at := ctx.T0 // the end of the source, which the alternate matched
		if o := opener(r); o != nil {
			at = o
		}
		tk := *at
		return tk.Bad(code)
	}
}

// ownOpen is the token a list or map rule opened on: its `[` or `{`.
func ownOpen(r *jsonic.Rule) *jsonic.Token { return r.O0 }

// pusherOpen is the token the rule that pushed r opened on: the `(` of a
// group, the backtick of a template string and the `${` of its hole are
// each matched by the rule that pushes the structure's own rule. It is nil
// for a rule with no pusher.
func pusherOpen(r *jsonic.Rule) *jsonic.Token {
	if p := r.Parent; p != nil && p != jsonic.NoRule {
		return p.O0
	}
	return nil
}

// angleOpen is a type argument list's opener: the receiver's name and the
// `<` after it, which the rule that pushed the angle rule opened on and
// closed with. The refusal points at the name and quotes both.
func angleOpen(r *jsonic.Rule) *jsonic.Token {
	o := pusherOpen(r)
	if o == nil {
		return nil
	}
	tk := *o
	tk.Src += r.Parent.C0.Src
	return &tk
}

// openedBy is the condition of a list's or map's end-of-source alternate:
// the structure opened on its own bracket (tin). An implicit list or map —
// the program itself, `a:1` at the top level — has no closer to wait for,
// and the source's end closes it.
func openedBy(tin jsonic.Tin) func(*jsonic.Rule, *jsonic.Context) bool {
	return func(r *jsonic.Rule, _ *jsonic.Context) bool {
		return r.O0 != jsonic.NoToken && r.O0.Tin == tin
	}
}

// setupUnfinishedGrammar refuses an explicit list or map the source ends
// inside. jsonic closes one at the end of the source for the writer
// (rule.finish), which boru does not want for a bracket the writer opened;
// the implicit structures keep jsonic's own end-of-source close. The
// group, template, hole and type-argument rules carry their own refusal
// (setupParenGrammar, setupInterpGrammar, setupAngleGrammar).
func setupUnfinishedGrammar(j *jsonic.Jsonic) {
	j.Rule("list", func(rs *jsonic.RuleSpec, _ *jsonic.Parser) {
		prependClose(rs, []*jsonic.AltSpec{
			{S: [][]jsonic.Tin{{jsonic.TinZZ}}, C: openedBy(jsonic.TinOS), E: endsInside(endInList, ownOpen)},
		})
	})
	j.Rule("map", func(rs *jsonic.RuleSpec, _ *jsonic.Parser) {
		prependClose(rs, []*jsonic.AltSpec{
			{S: [][]jsonic.Tin{{jsonic.TinZZ}}, C: openedBy(jsonic.TinOB), E: endsInside(endInMap, ownOpen)},
		})
	})
}

// commentOpen is the opener of a block comment, the one comment a source can
// end inside (a line comment ends where the source does).
const commentOpen = "/*"

// refusedAt is the text a refusal of a tabnas error code quotes as where it
// stands: the refused token's own text (src), except where the source ends
// inside a comment. The engine cuts that token as a span from the comment's
// opener, a span the end of the source shortens, and the two ports' engines
// shorten it differently (Go's to its first character, TypeScript's to the
// end of the source); the refusal quotes the comment's opener instead, as
// the refusal of any other structure the source ends inside quotes its own.
func refusedAt(code, src string) string {
	if code == "unterminated_comment" {
		return commentOpen
	}
	return src
}

// unfinishedText is the detail, note and help of a refusal of a source that
// ends inside the structure a tabnas error code names, and ok == false for
// a code that names none. src is the text of the structure's opener (for a
// string, the string as far as the source goes).
func unfinishedText(code, src string) (detail, note, help string, ok bool) {
	q := func(s string) string { return "`" + s + "`" }
	switch code {
	case endInList:
		return "this " + q(src) + " is never closed", "the source ends inside the list it opens", "add the closing `]`", true
	case endInMap:
		return "this " + q(src) + " is never closed", "the source ends inside the map it opens", "add the closing `}`", true
	case endInGroup:
		return "this " + q(src) + " is never closed", "the source ends inside the group it opens", "add the closing `)`", true
	case endInHole:
		return "this " + q(src) + " is never closed", "the source ends inside the template string's `${…}` hole", "add the closing `}`", true
	case endInAngle:
		return "this " + q(src) + " is never closed", "the source ends inside the type arguments it opens", "add the closing `>`", true
	case endInTemplate:
		return "this template string is never closed", "the source ends inside it", "add the closing backtick", true
	case "unterminated_string":
		return "this string is never closed: " + srcSnippet(src), "the source ends inside it", "add the closing quote", true
	case "unterminated_comment":
		return "this comment is never closed", "the source ends inside it", "close the comment before the end of the source", true
	case "end_of_source":
		// jsonic's own end-of-source refusal, raised only where rule.finish
		// is off; boru's grammar refuses each structure itself, above.
		return "the source ends in the middle of an expression",
			"an unclosed `[` list, `{` map, `(` group, or string earlier is the usual cause", "", true
	}
	return "", "", "", false
}

// srcPosAt is the row, 1-based, and the column, 1-based and counted in
// characters, of the byte offset at in src, as tabnas counts a token's —
// for a refusal raised outside the grammar, at a byte offset of the source
// its scan walks (an XML literal's).
func srcPosAt(src string, at int) (row, col int) {
	row, col = 1, 1
	for i := 0; i < at; {
		r, w := utf8.DecodeRuneInString(src[i:])
		if r == '\n' {
			row, col = row+1, 1
		} else {
			col++
		}
		i += w
	}
	return row, col
}
