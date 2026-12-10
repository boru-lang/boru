// This file translates tabnas/jsonic lexer-and-grammar failures into
// boru-voice BoruErrors (design/DIAGNOSTICS.0.md, phase 2) — the TS twin
// of parser/go/parse_error.go. The library's own
// rendering is disabled at the source (errMsgOptions / colorOff below
// kill the always-on ANSI palette, the `--internal:` suffix block, and
// the library docs link), and every JsonicError is rebuilt as an
// [boru/syntax_error] — or, where the source ends inside a structure, an
// [boru/unfinished_input] (unfinished.ts) — carrying the same position, a
// boru-phrased detail line, and a plain-language note — so parse failures
// render through the shared diagnostic renderer exactly like every other
// boru error, on every surface (CLI, REPL, LSP, wasm).

import { JsonicError } from '@tabnas/jsonic'

import { BoruError } from '@boru-lang/core'
import { normalizeReportedPos } from './nodes.ts'
import { asBoruError, openerKey, refusedAt, srcSnippet, unfinishedText } from './unfinished.ts'

// colorOff pins the library renderer's color off; the translated
// BoruError owns presentation (color is caller-resolved there).
// (Go: parseColorOff — grammar.ts inlines the same setting in its
// make() options; exported here for parity and reuse.)
export const colorOff = false

// errMsgOptions brands and quiets the library error format for the
// rare failure that escapes translation untyped.
// (Go: parseErrMsgOptions — grammar.ts inlines the same setting.)
export const errMsgOptions = { name: 'boru', suffix: false }

// INTERNAL_HINT is the help of a refusal that only a defect in the parser
// can raise, the kernel's own wording for its internal_error. (Go:
// internalHint.)
export const INTERNAL_HINT = 'this is a bug in boru; please report it'

// internalParseError is the refusal of a state no source reaches: a
// converter handed a node it has no arm for, or the grammar library
// throwing something it never throws. It is an internal_error, as the
// kernel's are, so even a defect reaches the caller as the one error type
// parse throws. (Go: internalParseError.)
export function internalParseError(detail: string, src: string): BoruError {
  return new BoruError('internal_error', detail, '', { fullSource: src, hint: INTERNAL_HINT })
}

// toBoruError is the one error type at the parser's door: a BoruError, or
// an error whose cause chain holds one (asBoruError), passes as that
// BoruError, and anything else becomes an internal_error that keeps its
// text. Every throw from parse comes through here, so a caller's
// `instanceof BoruError` never fails and the refusal always has a code.
// (Go: toBoruError.)
export function toBoruError(e: unknown, src: string): BoruError {
  const be = asBoruError(e)
  if (be !== undefined) {
    return be
  }
  const msg = e instanceof Error ? e.message : String(e)
  return internalParseError('parse error: ' + msg, src)
}

// HOLE_NOTE is the note on a refusal raised by the program in a template
// string's `${…}` hole. The refusal is otherwise the program's own — its
// code, its detail and its position — so the note is what says where.
// (Go: holeNote.)
export const HOLE_NOTE = 'this is inside the `${…}` hole of a template string'

// inHole marks a refusal raised by a `${…}` hole's program with HOLE_NOTE,
// once however deeply the holes nest, and answers it. (Go: inHole.)
export function inHole(be: BoruError): BoruError {
  if (!be.notes.includes(HOLE_NOTE)) {
    be.notes.push(HOLE_NOTE)
  }
  return be
}

// translateParseError rebuilds a jsonic parse failure as a boru error at
// the same source position: an unfinished_input refusal where the source
// ends inside a structure (NUR530), positioned at the structure's opener,
// and a syntax_error otherwise. Anything else the library throws — a
// BoruError a matcher raised passes as itself — goes through toBoruError.
export function translateParseError(e: unknown, src: string): BoruError {
  if (!(e instanceof JsonicError)) {
    return toBoruError(e, src)
  }
  // The library assigns code/lineNumber/… dynamically (errdesc), so the
  // declared TabnasError type carries none of them — go via unknown.
  const te = e as unknown as JsonicErrorFields
  // A structure the source ends inside is refused on a token that carries
  // its opener's text in the details (unfinished.ts endsInside); the
  // library's own errors carry their token's text in the message.
  const opened = te.details[openerKey]
  const tokenSrc = 'string' === typeof opened ? opened : jsonicErrSrc(te)
  const at = refusedAt(te.code, tokenSrc)
  const unfinished = unfinishedText(te.code, tokenSrc)
  const code = undefined === unfinished ? 'syntax_error' : 'unfinished_input'
  const [detail, note, help] = unfinished ?? parseErrText(te)
  const pos = normalizeReportedPos(src, {
    row: te.lineNumber,
    col: te.columnNumber,
    src: at,
  })
  return new BoruError(code, detail, at, {
    row: pos.row,
    col: pos.col,
    src: at,
    fullSource: src,
    // Every code's text has a note (parseErrText, unfinishedText); only
    // some have a help.
    notes: [note],
    suggestions: '' === help ? [] : [{ message: help }],
  })
}

// The JsonicError fields the translation reads (assigned onto the
// error by the library's errdesc). The Go library exposes the offending
// token's source as te.Src and the detail line as te.Detail; the TS
// library exposes neither directly — the rendered texts ride on the
// txts() accessor and the token src must be recovered from the message
// template (see jsonicErrSrc).
interface JsonicErrorFields {
  code: string
  message: string
  lineNumber: number
  columnNumber: number
  details: Record<string, unknown>
  txts?: () => { msg?: string; hint?: string; site?: string }
}

// jsonicErrDetail returns the library's own detail line (Go: te.Detail)
// — the errinjected message template without the `[name/code]:` prefix.
function jsonicErrDetail(te: JsonicErrorFields): string {
  const msg = te.txts?.().msg
  if ('string' === typeof msg) {
    return msg
  }
  // Fallback: strip the `[boru/<code>]: ` prefix off the first line.
  // split() always returns at least one element, including for an empty
  // string; the assertion avoids inventing an unreachable fallback branch.
  const first = te.message.split('\n')[0]!
  return first.replace(/^\[[^\]]*\]:\s*/, '')
}

// The library's error message templates (defaults.js `error`), used to
// recover the injected {src} — the offending token's source text, Go's
// te.Src field, which the TS JsonicError does not expose directly.
const errTemplatePrefix: Record<string, string> = {
  unexpected: 'unexpected character(s): ',
  invalid_unicode: 'invalid unicode escape: ',
  invalid_ascii: 'invalid ascii escape: ',
  unprintable: 'unprintable character: ',
  unterminated_string: 'unterminated string: ',
  unterminated_comment: 'unterminated comment: ',
}

// jsonicErrSrc recovers the offending token's source text (Go: te.Src)
// from the detail line's known template prefix; codes whose template
// carries no {src} (end_of_source, unknown codes) yield ''.
function jsonicErrSrc(te: JsonicErrorFields): string {
  const prefix = errTemplatePrefix[te.code]
  if (undefined === prefix) {
    return ''
  }
  const detail = jsonicErrDetail(te)
  if (detail.startsWith(prefix)) {
    return detail.slice(prefix.length)
  }
  return ''
}

// parseErrText maps a tabnas error code to the boru-voice detail line,
// an explanatory note, and an actionable help suggestion (either may be
// empty). The code set is the library's errorMessages table, less the
// codes of a source that ends inside a structure (unfinishedText); unknown
// codes keep the library detail with an honest parser-internal note.
export function parseErrText(te: JsonicErrorFields): [detail: string, note: string, help: string] {
  const q = (s: string): string => '`' + s + '`'
  const src = srcSnippet(jsonicErrSrc(te))
  switch (te.code) {
    case 'unexpected':
      return [
        'unexpected ' + q(src) + ' — nothing valid can appear here',
        "boru's grammar allows no continuation with " + q(src) + ' at this position',
        'check for a missing bracket, quote, or value just before it',
      ]
    case 'empty_child':
      return [
        'empty list element: remove the leading/repeated comma (write `none` for an explicit empty value)',
        "a typed list's `:` child needs a value after the colon",
        'write the element type after the colon, e.g. `[:Integer]`',
      ]
    case 'arrow_no_body':
      return [
        '`=>` has no body',
        "a lambda's body follows the arrow: nothing does here",
        'write the body after the arrow, e.g. `x => [ x mul 2 ]`',
      ]
    case 'invalid_unicode':
      return [
        'invalid unicode escape: ' + src,
        'the escape sequence ' + q(src) + ' does not encode a valid unicode code point',
        '',
      ]
    case 'invalid_ascii':
      return [
        'invalid ascii escape: ' + src,
        'the escape sequence ' + q(src) + ' does not encode a valid ASCII character',
        '',
      ]
    case 'unprintable':
      return [
        'unprintable character inside a string',
        'a raw control character (code point below 32) is not allowed in a string literal',
        'use an escape sequence instead',
      ]
  }
  // unknown_rule / internal / unknown / future codes: the failure is in
  // the parser, not the program — keep the library detail and say so.
  return [
    jsonicErrDetail(te),
    "this is a parser-internal failure — likely a bug in boru's grammar, not in your program",
    '',
  ]
}
