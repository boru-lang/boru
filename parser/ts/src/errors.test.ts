// Unit campaign for the parse-error translation layer (the TS twin of
// parser/go/parse_error.go): every tabnas code's boru-voice text,
// the {src} recovery from the library's message templates, and the
// translateParseError entry across its input kinds. JsonicError
// instances are built via Object.create so the library constructor's
// context plumbing stays out of a unit test.

import { describe, it } from 'node:test'
import { strict as assert } from 'node:assert'

import { JsonicError } from '@tabnas/jsonic'

import { BoruError } from '@boru-lang/core'
import {
  HOLE_NOTE,
  INTERNAL_HINT,
  colorOff,
  errMsgOptions,
  inHole,
  parseErrText,
  toBoruError,
  translateParseError,
} from './errors.ts'

interface FakeFields {
  code: string
  message: string
  lineNumber: number
  columnNumber: number
  details: Record<string, unknown>
  txts?: () => { msg?: string; hint?: string; site?: string }
}

function fakeJsonicError(fields: FakeFields): JsonicError {
  const e = Object.create(JsonicError.prototype) as JsonicError
  Object.assign(e, fields)
  return e
}

describe('parse-error translation', () => {
  it('exports the renderer-quieting options', () => {
    assert.equal(colorOff, false)
    assert.equal(errMsgOptions.name, 'boru')
    assert.equal(errMsgOptions.suffix, false)
  })

  it('passes an existing BoruError through unchanged', () => {
    const be = new BoruError('type_error', 'already translated', '')
    assert.equal(translateParseError(be, 'src'), be)
  })

  it('keeps the first-line message stable while exposing diagnostic metadata', () => {
    const out = new BoruError('type_error', 'bad value', 'bad', {
      row: 4,
      col: 7,
      src: 'value',
      hint: 'legacy hint',
      fullSource: 'let value',
      notes: ['why it failed'],
      suggestions: [{ message: 'replace it', replacement: 'good' }],
    })
    assert.equal(out.message, '[boru/type_error]: bad value')
    assert.deepEqual(
      {
        row: out.row,
        col: out.col,
        src: out.src,
        hint: out.hint,
        fullSource: out.fullSource,
        notes: out.notes,
        suggestions: out.suggestions,
      },
      {
        row: 4,
        col: 7,
        src: 'value',
        hint: 'legacy hint',
        fullSource: 'let value',
        notes: ['why it failed'],
        suggestions: [{ message: 'replace it', replacement: 'good' }],
      },
    )
    const defaults = new BoruError('type_error', 'plain')
    assert.deepEqual(
      [defaults.word, defaults.row, defaults.col, defaults.src, defaults.hint, defaults.fullSource],
      ['', 0, 0, '', '', ''],
    )
    assert.deepEqual(defaults.notes, [])
    assert.deepEqual(defaults.suggestions, [])
  })

  it('refuses a plain Error as an internal_error that keeps its text', () => {
    // The library never throws one; if it did, the refusal is still the one
    // error type parse throws, and nothing passes as the user's fault
    // (Go: TestParseErrorNonJsonicFallback).
    const out = translateParseError(new Error('boom'), 'src')
    assert.ok(out instanceof BoruError)
    assert.equal(out.code, 'internal_error')
    assert.equal(out.detail, 'parse error: boom')
    assert.equal(out.hint, INTERNAL_HINT)
    assert.equal(out.fullSource, 'src')
  })

  it('refuses a non-Error thrown value via String()', () => {
    const out = translateParseError('just a string', 'src')
    assert.equal(out.code, 'internal_error')
    assert.equal(out.detail, 'parse error: just a string')
  })

  it('passes a BoruError through the door as itself, wrapped or not', () => {
    // Go: TestAsBoruErrorPassesABoruErrorThrough (errors.As there, the
    // cause chain here).
    const be = new BoruError('syntax_error', 'the refusal', 'x')
    assert.equal(toBoruError(be, 'x'), be)
    assert.equal(toBoruError(new Error('context', { cause: be }), 'x'), be)
    assert.equal(translateParseError(be, 'x'), be)
  })

  it('marks a hole refusal with the hole note once, however deep', () => {
    const be = new BoruError('float_overflow', 'out of range', '1e400', { notes: ['its own note'] })
    assert.equal(inHole(inHole(be)), be)
    assert.deepEqual(be.notes, ['its own note', HOLE_NOTE])
  })

  it('translates a JsonicError with a txts() detail line', () => {
    const e = fakeJsonicError({
      code: 'unexpected',
      message: '[boru/unexpected]: unexpected character(s): %',
      lineNumber: 1,
      columnNumber: 2,
      details: {},
      txts: () => ({ msg: 'unexpected character(s): %' }),
    })
    const out = translateParseError(e, ' %')
    assert.equal(out.code, 'syntax_error')
    assert.match(out.detail, /unexpected `%`/)
    assert.equal(out.row, 1)
    assert.equal(out.col, 2)
    assert.equal(out.src, '%')
    assert.equal(out.fullSource, ' %')
    assert.match(out.notes[0] ?? '', /no continuation/)
    assert.match(out.suggestions[0]?.message ?? '', /missing bracket/)
  })

  it('recovers the detail from the message when txts is absent', () => {
    const e = fakeJsonicError({
      code: 'unterminated_string',
      message: "[boru/unterminated_string]: unterminated string: 'abc",
      lineNumber: 1,
      columnNumber: 1,
      details: {},
    })
    const out = translateParseError(e, "'abc")
    assert.equal(out.code, 'unfinished_input')
    assert.match(out.detail, /this string is never closed: 'abc/)
  })

  it('refuses the source the library finds ending mid-expression as unfinished, quoting nothing', () => {
    const e = fakeJsonicError({
      code: 'end_of_source',
      message: '[boru/end_of_source]: source ended unexpectedly',
      lineNumber: 1,
      columnNumber: 1,
      details: {},
      txts: () => ({ msg: 'source ended unexpectedly' }),
    })
    const out = translateParseError(e, '[1')
    assert.equal(out.code, 'unfinished_input')
    assert.match(out.detail, /source ends in the middle/)
    assert.equal(out.src, '')
    assert.deepEqual(out.suggestions, [])
    assert.match(out.notes[0] ?? '', /unclosed/)
  })

  it('refuses an unclosed comment as unfinished, quoting its opener', () => {
    // The library's token is a span from the opener that the end of the
    // source cuts short (and Go's cuts it to one character): the refusal
    // quotes the opener itself, as every other structure's does.
    const e = fakeJsonicError({
      code: 'unterminated_comment',
      message: '[boru/unterminated_comment]: unterminated comment: /* c',
      lineNumber: 1,
      columnNumber: 3,
      details: {},
      txts: () => ({ msg: 'unterminated comment: /* c' }),
    })
    const out = translateParseError(e, '1 /* c')
    assert.equal(out.code, 'unfinished_input')
    assert.equal(out.detail, 'this comment is never closed')
    assert.equal(out.src, '/*')
    assert.equal(out.col, 3)
  })

  it('refuses a structure the grammar finds unclosed at the opener its details name', () => {
    const e = fakeJsonicError({
      code: 'unfinished_angle',
      message: '[boru/unfinished_angle]: unknown',
      lineNumber: 1,
      columnNumber: 3,
      details: { boru_open: 'Box<' },
    })
    const out = translateParseError(e, 'x Box<Integer')
    assert.equal(out.code, 'unfinished_input')
    assert.equal(out.detail, 'this `Box<` is never closed')
    assert.equal(out.src, 'Box<')
    assert.deepEqual(out.suggestions, [{ message: 'add the closing `>`' }])
  })

  it('yields an empty src when the detail does not match the template', () => {
    const e = fakeJsonicError({
      code: 'unexpected',
      message: '[boru/unexpected]: some rephrased message',
      lineNumber: 1,
      columnNumber: 1,
      details: {},
      txts: () => ({ msg: 'some rephrased message' }),
    })
    const [detail] = parseErrText(e as unknown as Parameters<typeof parseErrText>[0])
    assert.match(detail, /unexpected `` /)
  })

  it('maps every templated code to its boru-voice text', () => {
    const cases: Array<[code: string, msg: string, wantDetail: RegExp]> = [
      ['invalid_unicode', 'invalid unicode escape: \\uZZZZ', /invalid unicode escape: \\uZZZZ/],
      ['invalid_ascii', 'invalid ascii escape: \\xZZ', /invalid ascii escape: \\xZZ/],
      ['unprintable', 'unprintable character: \u0001', /unprintable character inside a string/],
    ]
    for (const [code, msg, wantDetail] of cases) {
      const e = fakeJsonicError({
        code,
        message: `[boru/${code}]: ${msg}`,
        lineNumber: 3,
        columnNumber: 4,
        details: {},
        txts: () => ({ msg }),
      })
      const [detail] = parseErrText(e as unknown as Parameters<typeof parseErrText>[0])
      assert.match(detail, wantDetail, code)
    }
  })

  it('quotes at most the snippet cap of a long token', () => {
    const long = 'u{' + '1'.repeat(60)
    const e = fakeJsonicError({
      code: 'invalid_unicode',
      message: `[boru/invalid_unicode]: invalid unicode escape: ${long}`,
      lineNumber: 1,
      columnNumber: 1,
      details: {},
      txts: () => ({ msg: `invalid unicode escape: ${long}` }),
    })
    const [detail] = parseErrText(e as unknown as Parameters<typeof parseErrText>[0])
    assert.equal(detail, 'invalid unicode escape: ' + long.slice(0, 40) + '…')
  })

  it('keeps the library detail for unknown codes with the honest note', () => {
    const e = fakeJsonicError({
      code: 'unknown_rule',
      message: '[boru/unknown_rule]: rule fell off the grammar',
      lineNumber: 1,
      columnNumber: 1,
      details: {},
      txts: () => ({ msg: 'rule fell off the grammar' }),
    })
    const [detail, note] = parseErrText(e as unknown as Parameters<typeof parseErrText>[0])
    assert.equal(detail, 'rule fell off the grammar')
    assert.match(note, /parser-internal failure/)
  })
})
