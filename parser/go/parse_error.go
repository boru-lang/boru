package parser

import (
	"errors"
	"slices"

	core "github.com/boru-lang/boru/core/go"
	jsonic "github.com/tabnas/jsonic/go"
)

// This file translates tabnas/jsonic lexer-and-grammar failures into
// boru-voice BoruErrors (design/DIAGNOSTICS.0.md, phase 2). The library's
// own rendering is disabled at the source (parseErrMsgOptions /
// parseColorOff below kill the always-on ANSI palette, the
// `--internal:` suffix block, and the library docs link), and every
// *JsonicError is rebuilt as an [boru/syntax_error] — or, where the source
// ends inside a structure, an [boru/unfinished_input] (unfinished.go) —
// carrying the same position, a boru-phrased detail line, and a
// plain-language note — so
// parse failures render through the shared diagnostic renderer exactly
// like every other boru error, on every surface (CLI, REPL, LSP, wasm).

// parseColorOff pins the library renderer's color off; the translated
// BoruError owns presentation (color is caller-resolved there).
var parseColorOff = false

// parseErrMsgOptions brands and quiets the library error format for the
// rare failure that escapes translation untyped.
var parseErrMsgOptions = jsonic.ErrMsgOptions{
	Name:   "boru",
	Suffix: false,
}

// translateParseError rebuilds a jsonic parse failure as a boru error at
// the same source position: an unfinished_input refusal where the source
// ends inside a structure (NUR530), positioned at the structure's opener,
// and a syntax_error otherwise. An error of any other type, which the
// library never answers (it turns even a panic in a matcher into a
// *jsonic.JsonicError), goes through toBoruError.
func translateParseError(err error, src string) error {
	var te *jsonic.JsonicError
	if !errors.As(err, &te) {
		return toBoruError(err, src)
	}
	at := refusedAt(te.Code, te.Src)
	pos := core.SrcPos{Row: te.Row, Col: te.Col, Src: at}
	if detail, note, help, ok := unfinishedText(te.Code, te.Src); ok {
		return withNoteHelp(core.MakeBoruErrorAt("unfinished_input", detail, at, src, "", pos), note, help)
	}
	detail, note, help := parseErrText(te)
	return withNoteHelp(core.MakeBoruErrorAt("syntax_error", detail, at, src, "", pos), note, help)
}

// internalHint is the help of a refusal that only a defect in the parser
// can raise, the kernel's own wording for its internal_error.
const internalHint = "this is a bug in boru; please report it"

// internalParseError is the refusal of a state no source reaches: a
// converter handed a node it has no arm for, or the grammar library
// answering with an error of a type it never answers. It is an
// internal_error, as the kernel's are, so even a defect reaches the
// caller as the one error type Parse answers.
func internalParseError(detail, src string) *core.BoruError {
	return core.MakeBoruError("internal_error", detail, "", src, internalHint)
}

// toBoruError is the one error type at the parser's door: a
// *core.BoruError, wrapped or not, passes as itself, and anything else
// becomes an internal_error that keeps its text. Every error Parse answers
// comes through here, so a caller's errors.As never comes back empty and
// the refusal always has a code.
func toBoruError(err error, src string) *core.BoruError {
	var be *core.BoruError
	if errors.As(err, &be) {
		return be
	}
	return internalParseError("parse error: "+err.Error(), src)
}

// holeNote is the note on a refusal raised by the program in a template
// string's `${…}` hole. The refusal is otherwise the program's own — its
// code, its detail and its position — so the note is what says where.
const holeNote = "this is inside the `${…}` hole of a template string"

// inHole marks a refusal raised by a `${…}` hole's program with holeNote,
// once however deeply the holes nest, and answers it.
func inHole(be *core.BoruError) *core.BoruError {
	if !slices.Contains(be.Notes, holeNote) {
		be.Notes = append(be.Notes, holeNote)
	}
	return be
}

// withNoteHelp adds a refusal's explanatory note and its actionable help,
// each where it is not empty.
func withNoteHelp(ae *core.BoruError, note, help string) *core.BoruError {
	if note != "" {
		ae.Notes = append(ae.Notes, note)
	}
	if help != "" {
		ae.Suggestions = append(ae.Suggestions, core.DiagSuggestion{Message: help})
	}
	return ae
}

// parseErrText maps a tabnas error code to the boru-voice detail line,
// an explanatory note, and an actionable help suggestion (either may be
// empty). The code set is the library's errorMessages table, less the
// codes of a source that ends inside a structure (unfinishedText); unknown
// codes keep the library detail with an honest parser-internal note.
func parseErrText(te *jsonic.JsonicError) (detail, note, help string) {
	src := srcSnippet(te.Src)
	q := func(s string) string { return "`" + s + "`" }
	switch te.Code {
	case "unexpected":
		return "unexpected " + q(src) + " — nothing valid can appear here",
			"boru's grammar allows no continuation with " + q(src) + " at this position",
			"check for a missing bracket, quote, or value just before it"
	case "empty_child":
		return emptyElementDetail,
			"a typed list's `:` child needs a value after the colon",
			"write the element type after the colon, e.g. `[:Integer]`"
	case "arrow_no_body":
		return "`=>` has no body",
			"a lambda's body follows the arrow: nothing does here",
			"write the body after the arrow, e.g. `x => [ x mul 2 ]`"
	case "invalid_unicode":
		return "invalid unicode escape: " + src,
			"the escape sequence " + q(src) + " does not encode a valid unicode code point",
			""
	case "invalid_ascii":
		return "invalid ascii escape: " + src,
			"the escape sequence " + q(src) + " does not encode a valid ASCII character",
			""
	case "unprintable":
		return "unprintable character inside a string",
			"a raw control character (code point below 32) is not allowed in a string literal",
			"use an escape sequence instead"
	}
	// unknown_rule / internal / unknown / future codes: the failure is in
	// the parser, not the program — keep the library detail and say so.
	return te.Detail,
		"this is a parser-internal failure — likely a bug in boru's grammar, not in your program",
		""
}

// srcSnippetCap is the most characters of the source a syntax error's
// detail quotes. An unclosed string's text runs to the end of the
// source, so its detail names the string by how it starts; the
// excerpt under the detail shows where.
const srcSnippetCap = 40

// srcSnippet returns s cut to srcSnippetCap characters, the cut marked
// with `…` as the renderer marks its own.
func srcSnippet(s string) string {
	n := 0
	for i := range s {
		if n == srcSnippetCap {
			return s[:i] + "…"
		}
		n++
	}
	return s
}
