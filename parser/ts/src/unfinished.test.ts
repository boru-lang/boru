// The parser's answer to a source that ends inside an open structure
// (NUR530) — the TS twin of parser/go/unfinished_test.go.

/* eslint-disable @typescript-eslint/no-explicit-any */

import { describe, it } from 'node:test'
import { strict as assert } from 'node:assert'

import { BoruError } from '@boru-lang/core'
import { isUnfinished, parse } from './index.ts'
import {
  angleOpen,
  asBoruError,
  endInAngle,
  endInGroup,
  endsInside,
  openedBy,
  openerKey,
  ownOpen,
  pusherOpen,
  refusedAt,
  srcPosAt,
  srcSnippet,
  unfinishedText,
} from './unfinished.ts'
import { XmlFault, holeRefusal, xmlRefusal } from './xml.ts'

// refusal is the error parse(src) throws, or undefined where it parses.
function refusal(src: string): unknown {
  try {
    parse(src)
  } catch (e) {
    return e
  }
  return undefined
}

describe('unfinished input', () => {
  it('refuses each structure the source ends inside, where it opened', () => {
    const cases: Array<[src: string, closer: string, row: number, col: number, detail: string]> = [
      ['[1 2', ']', 1, 1, 'this `[` is never closed'],
      ['[1,', ']', 1, 1, 'this `[` is never closed'],
      ['{a:1', '}', 1, 1, 'this `{` is never closed'],
      ['{a:', '1}', 1, 1, 'this `{` is never closed'],
      ['x (1 2', ')', 1, 3, 'this `(` is never closed'],
      ['x.(1', ')', 1, 3, 'this `(` is never closed'],
      ['[1 [2 {a:3', '}]]', 1, 7, 'this `{` is never closed'],
      ['[1 2]\n[3', ']', 2, 1, 'this `[` is never closed'],
      ["x 'abc", "'", 1, 3, "this string is never closed: 'abc"],
      ['x "abc', '"', 1, 3, 'this string is never closed: "abc'],
      ['x `ab', '`', 1, 3, 'this template string is never closed'],
      ['`a${1', '}`', 1, 3, 'this `${` is never closed'],
      ['1 /* c', ' */', 1, 3, 'this comment is never closed'],
      ['x Box<Integer', '>', 1, 3, 'this `Box<` is never closed'],
      ['x <a>', '</a>', 1, 3, 'xml: unterminated element <a>'],
      ["<a x='1", "'/>", 1, 6, 'xml: unterminated value for attribute "x" in <a>'],
      ['<a>${1', '}</a>', 1, 4, 'xml: unterminated ${...} interpolation'],
      ["<a x='${`t}'/>", "`}'/>", 1, 7, 'xml: unterminated ${...} interpolation'],
      ['<a><!-- c', ' --></a>', 1, 4, 'xml: unterminated comment in <a>'],
      // Columns count characters, as the grammar's positions do.
      ["'🙂' [1", ']', 1, 5, 'this `[` is never closed'],
      ["'🙂' <a>", '</a>', 1, 5, 'xml: unterminated element <a>'],
    ]
    for (const [src, closer, row, col, detail] of cases) {
      const e = refusal(src)
      assert.ok(e instanceof BoruError && isUnfinished(e), `${src}: ${String(e)}, want an unfinished_input refusal`)
      assert.deepEqual([e.row, e.col, e.detail], [row, col, detail], src)
      assert.equal(e.notes.length, 1, `${src}: the one note saying where the source ends`)
      assert.equal(refusal(src + closer), undefined, `${src} closed`)
    }
  })

  it('refuses a source that is wrong whatever follows it as malformed, never unfinished', () => {
    // A closer that closes nothing open, an XML literal refused inside a
    // structure (the literal took the rest of the source, so the
    // structure only looks unclosed), and a `${…}` hole's program, which
    // is whole once the hole closes.
    for (const src of [
      '[1 2}',
      '(1]',
      '{a:1]',
      '[1 2]]',
      '(,)',
      'a:1 b:',
      '<a></b>',
      '[<a></b>]',
      '[<a></b>',
      '{k:<a x=1/>',
      '<a>${[1}</a>',
      '<a>${(}</a>',
      '<a>${<b>}</a>',
      "<a x='${[1}'/>",
    ]) {
      const e = refusal(src)
      assert.ok(e instanceof BoruError && 'syntax_error' === e.code && !isUnfinished(e), `${src}: ${String(e)}`)
    }
  })

  it('reads the mark through any wrapping and nothing else', () => {
    const unfinished = refusal('[1')
    const malformed = refusal('[1}')
    const cases: Array<[err: unknown, want: boolean]> = [
      [unfinished, true],
      [new Error('reading the prompt', { cause: unfinished }), true],
      [new BoruError('unfinished_input', ''), true],
      [malformed, false],
      [new Error('unfinished_input'), false],
      [new Error('no cause', { cause: 'unfinished_input' }), false],
      ['unfinished_input', false],
      [undefined, false],
    ]
    for (const [err, want] of cases) {
      assert.equal(isUnfinished(err), want, String(err))
    }
    assert.equal(asBoruError(new Error('wrapped', { cause: malformed })), malformed)
  })

  it('reports a refused XML literal in its own parse only', () => {
    for (let i = 0; i < 2; i++) {
      const e = refusal('[<a></b>]')
      assert.ok(e instanceof BoruError && 'syntax_error' === e.code, String(e))
      const next = refusal('[1')
      assert.ok(next instanceof BoruError && 'this `[` is never closed' === next.detail, String(next))
    }
  })

  it('points at the end of the source for a rule no other rule pushed', () => {
    // Never so in boru's grammar; the refusal then points at the end of
    // the source instead of reading nothing. The refusal is a new token,
    // so the tokens it quotes keep no error.
    const norule = {}
    const end = { src: '<end>', name: '#ZZ', tin: 1, sI: 9, rI: 1, cI: 10 }
    const ctx = { t0: end, NORULE: norule }
    for (const r of [{}, { parent: norule }]) {
      for (const opener of [pusherOpen, angleOpen]) {
        assert.equal(opener(r, ctx), undefined)
        const tk = endsInside(endInGroup, opener)(r, ctx)
        assert.deepEqual([tk.err, tk.src, tk.use[openerKey], tk.cI], [endInGroup, '<end>', '<end>', 10])
      }
    }
    const open: any = { src: 'Box', name: '#TX', tin: 7, sI: 2, rI: 1, cI: 3 }
    const r = { parent: { o0: open, c0: { src: '<' } } }
    const tk = endsInside(endInAngle, angleOpen)(r, ctx)
    assert.deepEqual([tk.err, tk.src, tk.len, tk.cI], [endInAngle, 'Box<', 4, 3])
    assert.deepEqual(ownOpen({ o0: open }), { tkn: open, text: 'Box' })
    assert.deepEqual([open.err, open.src, (end as any).err], [undefined, 'Box', undefined])
    // An implicit list or map — no bracket of its own — closes at the end.
    assert.equal(openedBy(5)({ o0: { tin: -1 } }), false)
    assert.equal(openedBy(5)({ o0: { tin: 5 } }), true)
  })

  it('names no structure for any other code, and counts positions in characters', () => {
    assert.equal(unfinishedText('unexpected', 'x'), undefined)
    const cases: Array<[src: string, at: number, row: number, col: number]> = [
      ['ab', 0, 1, 1],
      ['ab\ncd', 4, 2, 2],
      ['🙂x', 2, 1, 2],
    ]
    for (const [src, at, row, col] of cases) {
      assert.deepEqual(srcPosAt(src, at), [row, col], `${src} @${at}`)
    }
    assert.equal(refusedAt('unterminated_comment', '/* c'), '/*')
    assert.equal(refusedAt('unterminated_string', "'abc"), "'abc")
    assert.equal(srcSnippet('a'.repeat(40)), 'a'.repeat(40))
    assert.equal(srcSnippet('🙂'.repeat(41)), '🙂'.repeat(40) + '…')
  })

  it('refuses a hole program the source would end inside as malformed at the hole', () => {
    // Any other refusal keeps its code; an error with no code is a
    // syntax_error.
    const s = '<a>${x}</a>'
    const cases: Array<[inner: unknown, code: string, want: string]> = [
      [new BoruError('unfinished_input', 'this `[` is never closed'), 'syntax_error', 'xml: in ${...}: this `[` is never closed'],
      [new BoruError('evaluation_limit', 'too deep'), 'evaluation_limit', 'xml: in ${...}: too deep'],
      [new Error('boom'), 'syntax_error', 'xml: in ${...}: boom'],
    ]
    for (const [inner, code, want] of cases) {
      const be = holeRefusal(s, 3, inner)
      assert.deepEqual([be.code, be.detail, be.row, be.col, be.src], [code, want, 1, 4, '${'])
    }
    // An error the scan did not raise itself passes through xmlRefusal.
    const limit = new BoruError('evaluation_limit', 'too deep')
    assert.equal(xmlRefusal(s, limit), limit)
    const f = new XmlFault(3, '${', 'xml: unterminated ${...} interpolation')
    assert.equal(f.unfinished, false)
    assert.equal(xmlRefusal(s, f).code, 'syntax_error')
  })

  it('quotes the whole character an XML attribute name cannot start with', () => {
    const e = refusal('<a 🙂>')
    assert.ok(e instanceof BoruError, String(e))
    assert.deepEqual([e.code, e.src, e.row, e.col], ['syntax_error', '🙂', 1, 4])
  })
})
