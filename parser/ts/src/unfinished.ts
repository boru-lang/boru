// The parser's answer to a source that ends inside an open structure
// (NUR530) — the TS twin of parser/go/unfinished.go. Such a source is the
// beginning of a program, not a wrong one: a list, map or group, a string,
// template string or `${…}` hole, a comment, a type argument list or an
// XML literal was opened and the source ended before it was closed. The
// parser refuses it — it never supplies the missing closer, so a file cut
// short is never run as if it were whole — and the refusal carries the
// code `unfinished_input` rather than `syntax_error`, so a prompt can tell
// input it should ask the rest of from input that is wrong (isUnfinished).

/* eslint-disable @typescript-eslint/no-explicit-any */

import { BoruError } from '@boru-lang/core'

// asBoruError is the BoruError e is, or carries as its cause at any depth
// (Go: errors.As), and undefined for an error that carries none.
export function asBoruError(e: unknown): BoruError | undefined {
  let x = e
  while (x instanceof Error) {
    if (x instanceof BoruError) {
      return x
    }
    x = x.cause
  }
  return undefined
}

// isUnfinished reports whether e refuses a source that ends inside an open
// structure: a list, map or group, a string, a template string or its
// `${…}` hole, a comment, a type argument list, or an XML literal opened
// and never closed. Such a refusal is a BoruError with the code
// `unfinished_input`, positioned where the innermost open structure
// opened. A prompt that meets one reads another line and parses the two
// together; any other error, and undefined, answers false
// (Go: IsUnfinished).
export function isUnfinished(e: unknown): boolean {
  return 'unfinished_input' === asBoruError(e)?.code
}

// The engine error codes the grammar raises where the source ends inside a
// structure, one per structure. translateParseError turns each into an
// unfinished_input refusal (unfinishedText).
export const endInList = 'unfinished_list'
export const endInMap = 'unfinished_map'
export const endInGroup = 'unfinished_group'
export const endInTemplate = 'unfinished_template'
export const endInHole = 'unfinished_hole'
export const endInAngle = 'unfinished_angle'

// openerKey is the detail the refusal carries its opener's text in. The TS
// engine's error keeps the details of the token it is raised on, but
// recovers a token's text only through a message template, and these codes
// have none (errors.ts jsonicErrSrc). Go reads the token's text directly.
export const openerKey = 'boru_open'

// An opener is the token a structure opened on and the text that names it.
export interface Opener {
  tkn: any
  text: string
}

// endsInside is the error of the alternate that meets the end of the
// source while a structure is open. It raises code on a token at the place
// the structure opened (opener), so the refusal points there, not at the
// end of the source, and names it by the opener's text. The token is a
// new one: the opener's own keeps no error. An opener that finds no token
// — a rule no other rule pushed, which boru's grammar never makes —
// leaves the refusal at the end of the source.
export function endsInside(code: string, opener: (r: any, ctx: any) => Opener | undefined): (r: any, ctx: any) => any {
  return (r: any, ctx: any) => {
    // The end of the source, which the alternate matched.
    const at = opener(r, ctx) ?? { tkn: ctx.t0, text: ctx.t0.src }
    return {
      err: code,
      use: { [openerKey]: at.text },
      name: at.tkn.name,
      tin: at.tkn.tin,
      sI: at.tkn.sI,
      rI: at.tkn.rI,
      cI: at.tkn.cI,
      src: at.text,
      len: at.text.length,
    }
  }
}

// ownOpen is the token a list or map rule opened on: its `[` or `{`.
export function ownOpen(r: any): Opener {
  return { tkn: r.o0, text: r.o0.src }
}

// pusherOpen is the token the rule that pushed r opened on: the `(` of a
// group, the backtick of a template string and the `${` of its hole are
// each matched by the rule that pushes the structure's own rule. It is
// undefined for a rule with no pusher.
export function pusherOpen(r: any, ctx: any): Opener | undefined {
  const p = r.parent
  if (!p || p === ctx.NORULE) {
    return undefined
  }
  return { tkn: p.o0, text: p.o0.src }
}

// angleOpen is a type argument list's opener: the receiver's name and the
// `<` after it, which the rule that pushed the angle rule opened on and
// closed with. The refusal points at the name and quotes both.
export function angleOpen(r: any, ctx: any): Opener | undefined {
  const o = pusherOpen(r, ctx)
  if (undefined === o) {
    return undefined
  }
  return { tkn: o.tkn, text: o.text + r.parent.c0.src }
}

// openedBy is the condition of a list's or map's end-of-source alternate:
// the structure opened on its own bracket (tin). An implicit list or map —
// the program itself, `a:1` at the top level — has no closer to wait for,
// and the source's end closes it. (An implicit structure's opener is the
// engine's no-token, whose tin is -1.)
export function openedBy(tin: number): (r: any) => boolean {
  return (r: any) => tin === r.o0.tin
}

// setupUnfinishedGrammar refuses an explicit list or map the source ends
// inside. jsonic closes one at the end of the source for the writer
// (rule.finish), which boru does not want for a bracket the writer opened;
// the implicit structures keep jsonic's own end-of-source close. The
// group, template, hole and type-argument rules carry their own refusal
// (setupParenGrammar, setupInterpGrammar, setupAngleGrammar).
export function setupUnfinishedGrammar(j: any): void {
  const ZZ = j.token('#ZZ')
  // rs.close prepends: the tabnas TS default (grammar.ts prependClose).
  j.rule('list', (rs: any) => {
    rs.close([{ s: [ZZ], c: openedBy(j.token('#OS')), e: endsInside(endInList, ownOpen) }])
  })
  j.rule('map', (rs: any) => {
    rs.close([{ s: [ZZ], c: openedBy(j.token('#OB')), e: endsInside(endInMap, ownOpen) }])
  })
}

// commentOpen is the opener of a block comment, the one comment a source
// can end inside (a line comment ends where the source does).
export const commentOpen = '/*'

// refusedAt is the text a refusal of an engine error code quotes as where
// it stands: the refused token's own text (src), except where the source
// ends inside a comment. The engine cuts that token as a span from the
// comment's opener, a span the end of the source shortens, and the two
// ports' engines shorten it differently (Go's to its first character,
// TypeScript's to the end of the source); the refusal quotes the
// comment's opener instead, as the refusal of any other structure the
// source ends inside quotes its own (Go: refusedAt).
export function refusedAt(code: string, src: string): string {
  return 'unterminated_comment' === code ? commentOpen : src
}

// srcSnippetCap bounds how much of a refused token's text a refusal's
// detail quotes (Go: srcSnippetCap, parse_error.go).
export const srcSnippetCap = 40

// srcSnippet is s, or its first srcSnippetCap characters (code points) and
// an ellipsis where it is longer (Go: srcSnippet, parse_error.go).
export function srcSnippet(s: string): string {
  const cps = Array.from(s)
  return cps.length > srcSnippetCap ? cps.slice(0, srcSnippetCap).join('') + '…' : s
}

// unfinishedText is the detail, note and help of a refusal of a source
// that ends inside the structure an engine error code names, and undefined
// for a code that names none. src is the text of the structure's opener
// (for a string, the string as far as the source goes).
export function unfinishedText(code: string, src: string): [detail: string, note: string, help: string] | undefined {
  const q = (s: string): string => '`' + s + '`'
  switch (code) {
    case endInList:
      return ['this ' + q(src) + ' is never closed', 'the source ends inside the list it opens', 'add the closing `]`']
    case endInMap:
      return ['this ' + q(src) + ' is never closed', 'the source ends inside the map it opens', 'add the closing `}`']
    case endInGroup:
      return ['this ' + q(src) + ' is never closed', 'the source ends inside the group it opens', 'add the closing `)`']
    case endInHole:
      return [
        'this ' + q(src) + ' is never closed',
        "the source ends inside the template string's `${…}` hole",
        'add the closing `}`',
      ]
    case endInAngle:
      return [
        'this ' + q(src) + ' is never closed',
        'the source ends inside the type arguments it opens',
        'add the closing `>`',
      ]
    case endInTemplate:
      return ['this template string is never closed', 'the source ends inside it', 'add the closing backtick']
    case 'unterminated_string':
      return ['this string is never closed: ' + srcSnippet(src), 'the source ends inside it', 'add the closing quote']
    case 'unterminated_comment':
      return [
        'this comment is never closed',
        'the source ends inside it',
        'close the comment before the end of the source',
      ]
    case 'end_of_source':
      // jsonic's own end-of-source refusal, raised only where rule.finish
      // is off; boru's grammar refuses each structure itself, above.
      return [
        'the source ends in the middle of an expression',
        'an unclosed `[` list, `{` map, `(` group, or string earlier is the usual cause',
        '',
      ]
  }
  return undefined
}

// srcPosAt is the row, 1-based, and the column, 1-based and counted in
// characters (code points), of the UTF-16 offset at in src, as the Go
// contract counts a position — for a refusal raised outside the grammar,
// at an offset of the source its scan walks (an XML literal's).
export function srcPosAt(src: string, at: number): [row: number, col: number] {
  let row = 1
  let col = 1
  for (let i = 0; i < at; ) {
    const cp = src.codePointAt(i)!
    if (10 === cp) {
      row++
      col = 1
    } else {
      col++
    }
    i += cp > 0xffff ? 2 : 1
  }
  return [row, col]
}
