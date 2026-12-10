// The TS half of the core-level parity corpus (core/spec/*.tsv).
//
// core/go/corespec_test.go is the other half. The two runners share NO code —
// they read the same files and each implements the tiny expression notation
// independently. That independence is the point: shared scaffolding can hide
// the same bug from both engines, which is exactly how eng/ts's spec-fixture
// papered over unported mechanisms (design/legacy/CORE-GO-TS-DEFECTS.0.ignore, blind
// spot 9).
//
// This is a SPEC, not a differential. The `expected` column is written from
// the documented contract (REFERENCE.md, design/TYPES.10.md), so a row can
// legitimately fail on BOTH engines — the class of defect an agreement
// corpus is structurally blind to.

import { describe, it } from "node:test";
import { strict as assert } from "node:assert";
import * as fs from "node:fs";
import * as path from "node:path";
import { fileURLToPath } from "node:url";

import {
  BoruError,
  canon,
  compareValues,
  Engine,
  decimalFromString,
  newAtom,
  newBigDecimal,
  newBigInteger,
  newBoolean,
  newDisjunct,
  newEnum,
  unifiesValue,
  unify,
  newDispatchMod,
  newEnd,
  newFnDef,
  newTypedList,
  newTypedMap,
  newCloseParen,
  newFloat,
  newInteger,
  newInterpString,
  newXml,
  newXmlInterp,
  newList,
  newMap,
  newNone,
  newOpenParen,
  newParenExpr,
  newReach,
  newSplice,
  newSugar,
  newString,
  newTypeLiteral,
  newWord,
  OrderedMap,
  Registry,
  returnsIdentity,
  TAtom,
  TAny,
  TBoolean,
  TInteger,
  TList,
  TMap,
  TNone,
  TNumber,
  TScalar,
  TString,
  TWord,
  Value,
  type BoruType,
  type InterpSegment,
  type XmlElement,
  type XmlTmpl,
  type ReachInfo,
  type SugarInfo,
  type WordInfo,
} from "./index.ts";

const SPEC_DIR = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "..",
  "..",
  "spec",
);

interface SpecRow {
  file: string;
  line: number;
  expr: string;
  expected: string;
  note: string;
}

function parseSpec(file: string): SpecRow[] {
  const rows: SpecRow[] = [];
  const text = fs.readFileSync(path.join(SPEC_DIR, file), "utf8");
  const lines = text.split("\n");
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]!;
    if (line.trim() === "" || line.trim().startsWith("#")) continue;
    const parts = line.split("\t");
    assert.ok(
      parts.length >= 2,
      `${file}:${i + 1}: want >= 2 tab-separated columns`,
    );
    rows.push({
      file,
      line: i + 1,
      expr: parts[0]!,
      expected: parts[1]!,
      note: parts[2] ?? "",
    });
  }
  return rows;
}

/** Builtin type names the corpus may name. Kept short on purpose. */
const TYPE_LITS: Record<string, BoruType> = {
  Integer: TInteger,
  String: TString,
  Boolean: TBoolean,
  List: TList,
  Map: TMap,
  Any: TAny,
  None: TNone,
};

/** The two nodes between Any and Integer, which a `fn(` parameter may
 *  also declare, so a row can state a chain of three. */
const FN_TYPES: Record<string, BoruType> = {
  Number: TNumber,
  Scalar: TScalar,
};

/** One `run` token: decimal → Integer, '…' → String, type name → type
 *  literal, parens → the markers, anything else → Word. */
function token(tok: string): Value {
  if (tok.length >= 2 && tok.startsWith("'") && tok.endsWith("'")) {
    return newString(tok.slice(1, -1));
  }
  if (/^-?\d+$/.test(tok)) return newInteger(BigInt(tok));
  // A decimal with a point is a Float, as the parser reads one.
  if (/^-?\d+\.\d+$/.test(tok)) return newFloat(Number(tok));
  const t = TYPE_LITS[tok];
  if (t !== undefined) return newTypeLiteral(t);
  if (tok === "(") return newOpenParen();
  if (tok === ")") return newCloseParen();
  // The END marker. `end` is its word spelling and `;` its synonym
  // (REFERENCE.md:415); the corpus uses the punctuation so a row can still
  // name a WORD called end.
  if (tok === ";") return newEnd();
  // `name/q` is the ATOM `name`, as the parser reads the suffix. A token
  // with a colon (`n:Atom/q`) stays the word it is.
  // A DISPATCH-MODIFIER MARKER on its own: what the parser leaves after a
  // GROUP written with the suffix — `(f)/v`, `m.f/v`.
  if ("/v" === tok || "/q" === tok) return newDispatchMod({ val: "/v" === tok, quote: "/q" === tok });
  if (tok.length > 2 && tok.endsWith("/q") && !tok.includes(":")) return newAtom(tok.slice(0, -2));
  // `name/N`, `name/s`, `name/f`, `name/Ns`, `name/Nf`: a word with
  // call-site modifiers, as the parser would hand it over. A slash whose
  // suffix is not a modifier (`Scalar/String`) leaves the token a plain
  // word. Written independently of the Go runner's copy.
  // The modifiers come in ONE written order — a forced arity N, then at
  // most one of `s` or `f`, then `u` (the bound function with its argument
  // order reversed), then `v` (the bound VALUE, never a call) — each
  // optional and at least one present.
  const mod = /^(.+)\/(\d*)([sf]?)(u?)(v?)$/.exec(tok);
  if (mod !== null && mod.slice(2).some((m) => m !== "")) {
    const info: WordInfo = { name: mod[1]! };
    if (mod[2] !== "") info.argCount = BigInt(mod[2]!);
    if (mod[3] === "s") info.forceStack = true;
    if (mod[3] === "f") info.forceForward = true;
    if (mod[4] === "u") info.forceUsurp = true;
    if (mod[5] === "v") info.forceVal = true;
    return new Value(TWord, info);
  }
  return newWord(tok);
}

/** A `strx` row's argument, its escapes decoded — `\\`, `\n`, `\t`,
 * `\r` and `\uXXXX` — so a row can hold a character a TSV line cannot
 * carry raw. Any other escape is a broken row. */
function unescapeRow(s: string): string {
  let out = "";
  for (let i = 0; i < s.length; i++) {
    const c = s[i]!;
    if (c !== "\\") {
      out += c;
      continue;
    }
    const e = s[++i];
    if (e === "\\") out += "\\";
    else if (e === "n") out += "\n";
    else if (e === "t") out += "\t";
    else if (e === "r") out += "\r";
    else if (e === "u" && /^[0-9a-fA-F]{4}$/.test(s.slice(i + 1, i + 5))) {
      out += String.fromCharCode(parseInt(s.slice(i + 1, i + 5), 16));
      i += 4;
    } else throw new Error(`strx ${JSON.stringify(s)}: bad escape at ${i - 1}`);
  }
  return out;
}

function fields(s: string): string[] {
  return s.split(" ").filter((f) => f !== "");
}

/**
 * assemble turns the flat token list into VALUES, folding the bracket forms
 * the README describes into containers: `[ … ]` an eval list, `[q … ]` a
 * quoted one, `{ k: v … }` a map. Written independently of the Go runner's
 * copy — an asymmetry between the two shows up as a false divergence, which
 * is the failure mode this corpus exists to prevent.
 *
 * Recursive-descent over an index the callers share, because the forms nest
 * and a scan-for-the-matching-bracket pass would have to re-count depth at
 * every level.
 */
function assemble(toks: string[]): Value[] {
  const st = { i: 0 };
  const out: Value[] = [];
  while (st.i < toks.length) out.push(item(toks, st));
  return out;
}

/** One item: a container if it opens one, else a single token. */
/** Fill a sugar marker's payload from the items a `g( KIND … )` element
 *  wrote after its kind (and, for `mini` and `angle`, its name): the arity,
 *  the literal's source, the bound's tokens, or the head form — a parameter
 *  list, or the reason there is none — and the use-site arguments. A kind
 *  with no payload takes no items. */
function sugarPayload(info: SugarInfo, items: Value[]): void {
  const isInt = (v: Value | undefined): v is Value =>
    v !== undefined && v.isConcrete() && v.vType.matches(TInteger);
  const isStr = (v: Value | undefined): v is Value =>
    v !== undefined && v.isConcrete() && v.vType.matches(TString);
  switch (info.kind) {
    case "force-arity":
      if (1 !== items.length || !isInt(items[0])) throw new Error("g( force-arity wants one integer");
      info.n = items[0].asInteger();
      return;
    case "mini":
      if (1 !== items.length || !isStr(items[0])) throw new Error("g( mini NAME wants one string");
      info.src = items[0].asString();
      return;
    case "type-bound":
      info.items = items;
      return;
    case "angle": {
      const head = items[0];
      if (undefined === head) throw new Error("g( angle NAME wants a head: a list, or a string");
      if (isStr(head)) {
        if ("" === head.asString()) throw new Error("g( angle NAME wants a reason there is no head");
        info.headErr = head.asString();
      } else {
        info.head = head;
      }
      info.items = items.slice(1);
      return;
    }
    default:
      if (0 !== items.length) throw new Error(`g( ${info.kind} takes no items`);
  }
}

// xmlTmpl reads one `x( … )` into the parser's template, and says whether
// anything in it is a hole.
function xmlTmpl(toks: string[], st: { i: number }): [XmlTmpl, boolean] {
  st.i++;
  if (st.i >= toks.length || ")" === toks[st.i]) throw new Error("x( wants a tag");
  const tmpl: XmlTmpl = { tag: toks[st.i]!, attrs: [], children: [] };
  let holes = false;
  st.i++;
  while (st.i < toks.length && ")" !== toks[st.i]) {
    const tok = toks[st.i]!;
    if (tok.length > 1 && tok.endsWith(":")) {
      st.i++;
      const v = item(toks, st);
      let segs: InterpSegment[];
      if (v.isInterpString()) segs = v.asInterpSegments();
      else if (v.isConcrete() && v.vType.matches(TString)) segs = [{ lit: v.asString() }];
      else throw new Error("an x( attribute takes a string or an i( … )");
      holes = holes || segs.some((g) => "expr" in g);
      tmpl.attrs.push({ name: tok.slice(0, -1), segs });
    } else if ("x(" === tok) {
      const [child, childHoles] = xmlTmpl(toks, st);
      holes = holes || childHoles;
      tmpl.children.push({ elem: child });
    } else {
      const v = item(toks, st);
      if (v.isParenExpr()) {
        holes = true;
        tmpl.children.push({ expr: v.data as Value[] });
      } else if (v.isConcrete() && v.vType.matches(TString)) {
        tmpl.children.push({ lit: v.asString() });
      } else throw new Error("x( takes attributes, strings, x( … ) children and p( … ) holes");
    }
  }
  if (st.i >= toks.length) throw new Error("unclosed x(");
  st.i++;
  return [tmpl, holes];
}

// xmlConst builds the constant element of a template with no hole: adjacent
// text one text node and empty text none, as the engine builds one.
function xmlConst(tmpl: XmlTmpl): XmlElement {
  const elem: XmlElement = { tag: tmpl.tag, attrs: [], children: [] };
  for (const a of tmpl.attrs) {
    const value = a.segs.map((g) => ("lit" in g ? g.lit : "")).join("");
    const at = elem.attrs.findIndex((x) => x.name === a.name);
    if (at >= 0) elem.attrs[at] = { name: a.name, value };
    else elem.attrs.push({ name: a.name, value });
  }
  let text = "";
  const flush = (): void => {
    if (text !== "") elem.children.push(text);
    text = "";
  };
  for (const c of tmpl.children) {
    if ("elem" in c) {
      flush();
      elem.children.push(xmlConst(c.elem));
    } else if ("lit" in c) text += c.lit;
  }
  flush();
  return elem;
}

function item(toks: string[], st: { i: number }): Value {
  const tok = toks[st.i]!;
  if ("[" === tok || "[q" === tok) {
    st.i++;
    const elems: Value[] = [];
    while (st.i < toks.length && "]" !== toks[st.i]) elems.push(item(toks, st));
    assert.equal(toks[st.i], "]", `unclosed ${tok} in ${toks.join(" ")}`);
    st.i++;
    return newList(elems, { eval: "[" === tok });
  }
  if ("fn(" === tok) {
    // fn( NAME PTYPE … RTYPE [ body ] ) — the parameters in signature
    // order, one return, a boru body. Written independently of the Go
    // runner's copy, per the two-runner rule.
    st.i++;
    const spec: string[] = [];
    while (st.i < toks.length && "[" !== toks[st.i] && "[q" !== toks[st.i]) {
      spec.push(toks[st.i++]!);
    }
    // `fn( RTYPE [ body ] )` — the return alone — is a function of NO
    // parameters.
    if (0 === spec.length % 2) {
      throw new Error(`fn( wants NAME PTYPE … RTYPE before its body: ${spec.join(" ")}`);
    }
    const fnType = (name: string): BoruType => {
      const t = FN_TYPES[name] ?? TYPE_LITS[name];
      if (undefined === t) throw new Error(`fn( ${name}: not a corpus-known type name`);
      return t;
    };
    const params: { name: string; type: BoruType }[] = [];
    for (let i = 0; i + 1 < spec.length; i += 2) {
      // `_` is the UNNAMED parameter: the empty name, whose argument is
      // the frame's own stack data rather than a binding.
      const pname = "_" === spec[i] ? "" : spec[i]!;
      params.push({ name: pname, type: fnType(spec[i + 1]!) });
    }
    const rtype = fnType(spec[spec.length - 1]!);
    const body = item(toks, st);
    st.i++; // past the ')'
    // NAMED, because that is what the form builds in the Go runner: it
    // installs the function under a scratch name and hands back the
    // installed value. The name is what makes a failed call of the value
    // an error (`uncalled_function`) rather than a function left as data,
    // so a nameless one here would be a different value, not a twin.
    return newFnDef(
      {
        sigs: [
          {
            params,
            returns: [rtype],
            body: body.asList(),
          },
        ],
      },
      "__corespec_fn",
    );
  }
  if ("d(" === tok) {
    // `d( … )` — a DISJUNCT of the listed items. The corpus could name
    // seven builtin type literals and nothing else, so the whole
    // type-CONSTRUCTOR surface — the part of unification that actually
    // differs between the ports — had no expression. Three forms open
    // it: this one and the two typed containers below. Written
    // independently of the Go runner's copy, per the two-runner rule.
    st.i++;
    const alts: Value[] = [];
    while (st.i < toks.length && ")" !== toks[st.i]) alts.push(item(toks, st));
    st.i++;
    return newDisjunct(alts);
  }
  if ("[:" === tok) {
    // `[: T e1 e2 … ]` — a typed list: child constraint, then any
    // retained elements. `[: T ]` alone is the bare carrier.
    st.i++;
    const child = item(toks, st);
    const elems: Value[] = [];
    while (st.i < toks.length && "]" !== toks[st.i]) elems.push(item(toks, st));
    st.i++;
    return newTypedList(child, elems);
  }
  if ("{:" === tok) {
    // `{: T k: v … }` — a typed map: child constraint, then any retained
    // entries.
    st.i++;
    const child = item(toks, st);
    const entries: Array<{ key: string; value: Value }> = [];
    while (st.i < toks.length && "}" !== toks[st.i]) {
      const key = toks[st.i]!;
      st.i++;
      entries.push({ key: key.slice(0, -1), value: item(toks, st) });
    }
    st.i++;
    return newTypedMap(child, entries);
  }
  if ("p(" === tok) {
    st.i++;
    const items: Value[] = [];
    while (st.i < toks.length && ")" !== toks[st.i]) items.push(item(toks, st));
    st.i++;
    return newParenExpr(items);
  }
  if ("i(" === tok) {
    // `i( PART… )` — an INTERPOLATED STRING (`Word/__IS`), the template the
    // parser makes of a backtick string: its parts in order, each a string
    // — literal text — or a `p( … )`, a HOLE whose tokens are run when the
    // template is, and whose results are written into the string.
    st.i++;
    const segments: InterpSegment[] = [];
    while (st.i < toks.length && ")" !== toks[st.i]) {
      const v = item(toks, st);
      if (v.isParenExpr()) segments.push({ expr: v.data as Value[] });
      else if (v.isConcrete() && v.vType.matches(TString)) segments.push({ lit: v.asString() });
      else throw new Error("i( takes strings and p( … ) holes");
    }
    if (st.i >= toks.length) throw new Error("unclosed i(");
    st.i++;
    return newInterpString(segments);
  }
  if ("x(" === tok) {
    // `x( TAG name: ITEM … CHILD … )` — an XML LITERAL, as the parser makes
    // one of `<tag name="v">…</tag>`: after the tag the attributes, each
    // `name:` and one item (a string, or an `i( … )` of literal text and
    // holes), then the children — a string is literal text, an `x( … )` a
    // child element, a `p( … )` a HOLE. A literal that interpolates is the
    // skeleton (`Word/__XI`) the engine evaluates; one that does not is a
    // constant element (`Node/Xml`). Written independently of the Go
    // runner's copy, per the two-runner rule.
    const [tmpl, holes] = xmlTmpl(toks, st);
    return holes ? newXmlInterp(tmpl) : newXml(xmlConst(tmpl));
  }
  if ("r(" === tok || "rq(" === tok) {
    // `r( RECEIVER… . key !. key … )` — a REACH (`Ideal/Reach`), the
    // dot-access node the parser makes of `m.a!.b`: the receiver's tokens,
    // then one segment per `.` (lenient) or `!.` (strict), each followed by
    // ONE item — its key as written, or a `p( … )` whose tokens are a
    // COMPUTED key. `r(` is the parser's reach, which evaluates where it is
    // stepped; `rq(` the inert one a constructor builds.
    st.i++;
    const info: ReachInfo = { receiver: [], segments: [], eval: "r(" === tok };
    while (st.i < toks.length && ")" !== toks[st.i] && "." !== toks[st.i] && "!." !== toks[st.i]) {
      info.receiver.push(item(toks, st));
    }
    while ("." === toks[st.i] || "!." === toks[st.i]) {
      const getr = "!." === toks[st.i];
      st.i++;
      if (st.i >= toks.length || ")" === toks[st.i]) throw new Error("a reach segment has no key");
      const key = item(toks, st);
      if (key.isParenExpr()) info.segments.push({ getr, computed: true, keyExpr: key.data as Value[] });
      else info.segments.push({ getr, computed: false, keyLit: key });
    }
    if (")" !== toks[st.i]) throw new Error("unclosed reach");
    st.i++;
    return newReach(info);
  }
  if ("g(" === tok) {
    // `g( KIND item… )` — a SUGAR MARKER (`Word/__SG`), the structural
    // token the parser leaves for syntax that has no word of its own:
    // stepped, it is replaced by the word the registry binds to its role.
    // `mini` and `angle` are followed by a name; then the kind's payload.
    st.i++;
    const kind = toks[st.i];
    if (undefined === kind || ")" === kind) throw new Error("g( wants a kind");
    st.i++;
    const info: SugarInfo = { kind: kind as SugarInfo["kind"] };
    if ("mini" === kind || "angle" === kind) {
      const name = toks[st.i];
      if (undefined === name || ")" === name) throw new Error(`g( ${kind} wants a name`);
      info.name = name;
      st.i++;
    }
    const items: Value[] = [];
    while (st.i < toks.length && ")" !== toks[st.i]) items.push(item(toks, st));
    if (st.i >= toks.length) throw new Error("unclosed g(");
    st.i++;
    sugarPayload(info, items);
    return newSugar(info);
  }
  if ("s(" === tok) {
    // `s( item )` — a SPLICE MARKER (`__SP`) wrapping one item: stepped with
    // nothing waiting for it, it is replaced by its payload — a plain
    // list's elements, any other value itself.
    st.i++;
    const payload = item(toks, st);
    if (")" !== toks[st.i]) throw new Error("s( wants one item and a closing )");
    st.i++;
    return newSplice(payload);
  }
  if ("{" === tok || "{q" === tok) {
    st.i++;
    const m = new OrderedMap();
    while (st.i < toks.length && "}" !== toks[st.i]) {
      const key = toks[st.i]!;
      assert.ok(
        key.endsWith(":"),
        `map key ${JSON.stringify(key)} must end with ':'`,
      );
      st.i++;
      assert.ok(st.i < toks.length, `map key ${key} has no value`);
      m.set(key.slice(0, -1), item(toks, st));
    }
    assert.equal(toks[st.i], "}", `unclosed { in ${toks.join(" ")}`);
    st.i++;
    return newMap(m, { eval: "{" === tok });
  }
  if (
    tok.length > 1 &&
    tok.endsWith(":") &&
    st.i + 1 < toks.length &&
    !["]", "}", ")"].includes(toks[st.i + 1]!)
  ) {
    // `name: ITEM`, outside a map, is an IMPLICIT PAIR: the one-key map the
    // parser makes of `name:Type` written in a list — the kernel's own form
    // of a named parameter. core/ts has no function-spec reader to read it;
    // it is a map flagged as written in pair syntax.
    st.i++;
    const m = new OrderedMap();
    m.implicit = true;
    m.set(tok.slice(0, -1), item(toks, st));
    return newMap(m);
  }
  st.i++;
  return token(tok);
}

/** The fixture: a bare registry plus ONE word, so the registry, signature
 *  matching, dispatch and the step loop are exercised with no word library. */
function fixtureRegistry(): Registry {
  const r = new Registry();
  // THE SUGAR ROLES — which word a marker of each kind lowers to is the
  // host's to say, and a bare kernel says nothing. Bound as the Go runner
  // binds them (coreSpecSugarRoles): the generic roles and the lambda to
  // the fixture's twins of the shipped words — which core/ts does not
  // register, so a lowering to one is an unknown word here — and the
  // modifier roles and the minilang literal to words whose shape lets a
  // row read the lowering off. `stack-args` is left UNBOUND.
  r.bindSugarWord("lambda", "afn");
  r.bindSugarWord("gen-head", "genq");
  r.bindSugarWord("gen-apply", "ofiq");
  r.bindSugarWord("gen-default", "defaultq");
  r.bindSugarWord("usurp", "sumq");
  r.bindSugarWord("forward-args", "addq");
  r.bindSugarWord("force-arity", "negq");
  r.bindSugarWord("mini", "qanyq");
  r.registerNativeFunc({
    name: "addq",
    signatures: [
      {
        args: [TInteger, TInteger],
        argNames: ["a", "b"],
        returns: [TInteger],
        barrierPos: 2,
        handler: (args: Value[]): Value[] => [
          newInteger(BigInt.asIntN(64, args[0]!.asInteger() + args[1]!.asInteger())),
        ],
      },
    ],
  });
  // One word reaches only the one dispatch shape. These four add the shapes
  // the step loop actually distinguishes — a STACK-form word, a MULTI-return
  // word, a gradual (Any) slot, and a handler that RAISES — so a corpus row
  // can exercise collection, residual layout, gradual matching and error
  // propagation rather than just forward addition. core/go/corespec_test.go
  // declares the same five independently; any asymmetry here shows up as a
  // false divergence, which is the failure mode this corpus exists to
  // prevent, so keep them in step.
  r.registerNativeFunc({
    name: "negq",
    signatures: [
      {
        args: [TInteger],
        argNames: ["a"],
        returns: [TInteger],
        barrierPos: 1,
        handler: (args: Value[]): Value[] => [
          newInteger(BigInt.asIntN(64, -args[0]!.asInteger())),
        ],
      },
    ],
  });
  r.registerNativeFunc({
    name: "pairq",
    signatures: [
      {
        args: [TInteger],
        argNames: ["a"],
        returns: [TInteger, TInteger],
        barrierPos: 1,
        handler: (args: Value[]): Value[] => [
          newInteger(args[0]!.asInteger()),
          newInteger(args[0]!.asInteger()),
        ],
      },
    ],
  });
  r.registerNativeFunc({
    name: "sumq",
    signatures: [
      {
        args: [TInteger, TInteger],
        argNames: ["a", "b"],
        returns: [TInteger],
        barrierPos: 0, // STACK form: both operands come off the stack
        handler: (args: Value[]): Value[] => [
          newInteger(BigInt.asIntN(64, args[0]!.asInteger() + args[1]!.asInteger())),
        ],
      },
    ],
  });
  r.registerNativeFunc({
    name: "boomq",
    signatures: [
      {
        args: [TAny],
        argNames: ["a"],
        returns: [TAny],
        barrierPos: 1,
        handler: (): Value[] => {
          throw new BoruError("fixture_boom", "the fixture word always raises");
        },
      },
    ],
  });
  // patq carries a concrete-scalar PATTERN on its only slot: it matches
  // the Integer 7 and nothing else, so a row can pin that a pattern
  // NARROWS the overload rather than merely typing it.
  r.registerNativeFunc({
    name: "patq",
    signatures: [
      {
        args: [TInteger],
        argNames: ["n"],
        returns: [TInteger],
        patterns: new Map([[0, newInteger(7n)]]),
        barrierPos: 1,
        handler: (): Value[] => [newInteger(1n)],
      },
    ],
  });
  // dupq returns its operand TWICE through the identity-returns
  // mechanism (returnsIdentity): the returns are the ARGS themselves
  // rather than fresh values, which is what lets a duplicating word keep
  // its operand's identity. Declared independently of the Go runner's
  // copy, per the two-runner rule.
  r.registerNativeFunc({
    name: "dupq",
    signatures: [
      {
        args: [TAny],
        argNames: ["a"],
        returns: [TAny, TAny],
        returnsFn: returnsIdentity(0, 0),
        barrierPos: 1,
        handler: (a: Value[]): Value[] => [a[0]!, a[0]!],
      },
    ],
  });
  // __pa pops the per-call args frame, and undef removes a def binding.
  // NEITHER is a core word — basic/go registers both. Go's frame tail
  // emitted them until 2026-10-08 (its DefCleanup marker does the work
  // now) and no frame here ever ran them: they are in the vocabulary
  // because the corpus rows call them. FIXTURES rather than a port: the
  // mechanisms are core's own (the args stack, the def table); only the
  // words are basic's.
  r.registerNativeFunc({
    name: "__pa",
    signatures: [
      {
        args: [],
        returns: [],
        barrierPos: 0,
        handler: (
          _a: Value[],
          _c: unknown,
          _s: Value[],
          reg: Registry,
        ): Value[] => {
          reg.popArgs();
          return [];
        },
      },
    ],
  });
  // argsq reads the per-call args frame: the list a function's body sees
  // as its own arguments — every one of them, named or not, in signature
  // order. Outside a function there is none, and the fixture says so
  // rather than answer an empty list (basic's `args` word answers `[]`;
  // the fixture keeps the two cases apart).
  r.registerNativeFunc({
    name: "argsq",
    signatures: [
      {
        args: [],
        returns: [TList],
        barrierPos: 0,
        handler: (
          _a: Value[],
          _c: unknown,
          _s: Value[],
          reg: Registry,
        ): Value[] => {
          const top = reg.topArgs();
          if (undefined === top) {
            throw new BoruError("fixture_no_args", "argsq: not inside a function");
          }
          return [newList([...top])];
        },
      },
    ],
  });
  // undef's name slot is TAtom, as basic/go's own `undef` declares it:
  // /q capture is CONDITIONAL on the slot type, so an Any-typed one would
  // collect the raw Word rather than the Atom name (see the /q block in
  // core/spec/dispatch.tsv). Declared independently of the Go runner's
  // copy, per the two-runner rule.
  r.registerNativeFunc({
    name: "undef",
    signatures: [
      {
        args: [TAtom],
        argNames: ["n"],
        returns: [],
        quoteArgs: new Set([0]),
        barrierPos: 1,
        handler: (
          a: Value[],
          _c: unknown,
          _s: Value[],
          reg: Registry,
        ): Value[] => {
          reg.popDef(a[0]!.asAtom());
          return [];
        },
      },
    ],
  });
  // def binds a name while the program RUNS — `def name value` — where a
  // row's leading `def NAME item ;` clauses bind before it starts. It is
  // what lets a function's body make a definition of its own, which the
  // frame's close is then to undo. bindq does the same under a name the
  // Go kernel's frame analysis does not list as a binding word, so a body
  // that binds only through it is a frame with nothing recorded to undo.
  // Both are the def table's push; only the names differ.
  for (const binder of ["def", "bindq"]) {
    r.registerNativeFunc({
      name: binder,
      signatures: [
        {
          args: [TAtom, TAny],
          argNames: ["n", "v"],
          returns: [],
          quoteArgs: new Set([0]),
          barrierPos: 2,
          handler: (
            a: Value[],
            _c: unknown,
            _s: Value[],
            reg: Registry,
          ): Value[] => {
            reg.pushDef(a[0]!.asAtom(), a[1]!);
            return [];
          },
        },
      ],
    });
  }
  // qanyq is the /q fixture whose name slot is ANY rather than Atom, and it
  // RETURNS what it captured so a row can read the capture back. Paired
  // with undef's Atom slot it pins /q's CONDITIONAL coercion: the Atom
  // slot takes the Word→Atom conversion, the Any slot — which the raw Word
  // already fills — does not. Written independently of the Go runner's
  // copy, per the two-runner rule.
  r.registerNativeFunc({
    name: "qanyq",
    signatures: [
      {
        args: [TAny],
        argNames: ["n"],
        returns: [TAny],
        quoteArgs: new Set([0]),
        barrierPos: 1,
        handler: (a: Value[]): Value[] => [a[0]!],
      },
    ],
  });
  // bothq takes TWO gradual args from the forward side. One-arg words
  // cannot reach the collection loop's middle: a marker that parks and
  // then collects TWICE, and one that meets `end` with its slots still
  // unfilled, both need an arity of two.
  r.registerNativeFunc({
    name: "bothq",
    signatures: [
      {
        args: [TAny, TAny],
        argNames: ["a", "b"],
        returns: [TAny],
        barrierPos: 2,
        handler: (a: Value[]): Value[] => [a[1]!],
      },
    ],
  });
  // tyq's only slot is a TYPE-ARG slot: it admits a type (a bare literal
  // or a structural type body) and refuses every concrete value, which is
  // a different rule from "a slot whose declared type is Type". It returns
  // what it was given so a row can read the match back.
  r.registerNativeFunc({
    name: "tyq",
    signatures: [
      {
        args: [TAny],
        argNames: ["t"],
        returns: [TAny],
        typeArgs: new Set([0]),
        barrierPos: 1,
        handler: (a: Value[]): Value[] => [a[0]!],
      },
    ],
  });
  // rawlq's slot takes a pending LIST unevaluated (noEvalArgs) and hands it
  // back; rawmq's takes a pending MAP (noEvalMapArgs, a separate field);
  // raw2q puts the list slot SECOND of two and returns both arguments in
  // signature order, so a row can tell which position the mode belongs to.
  // The kernel's two other raw-capture modes — a paren expression captured
  // as code, a form captured as written — are signature fields core/ts does
  // not have: their fixtures (rawpq, formq, form2q) are not registered
  // here, and their rows are the divergence ledger's.
  r.registerNativeFunc({
    name: "rawlq",
    signatures: [
      {
        args: [TAny],
        argNames: ["x"],
        returns: [TAny],
        noEvalArgs: new Set([0]),
        barrierPos: 1,
        handler: (a: Value[]): Value[] => [a[0]!],
      },
    ],
  });
  r.registerNativeFunc({
    name: "rawmq",
    signatures: [
      {
        args: [TAny],
        argNames: ["x"],
        returns: [TAny],
        noEvalMapArgs: new Set([0]),
        barrierPos: 1,
        handler: (a: Value[]): Value[] => [a[0]!],
      },
    ],
  });
  r.registerNativeFunc({
    name: "raw2q",
    signatures: [
      {
        args: [TAny, TAny],
        argNames: ["a", "b"],
        returns: [TList],
        noEvalArgs: new Set([1]),
        barrierPos: 2,
        handler: (a: Value[]): Value[] => [newList([a[0]!, a[1]!])],
      },
    ],
  });
  // spliceq makes a SPLICE MARKER of its argument, as basic's `word` does.
  // Handed back, the marker is at the pointer with nothing waiting for it,
  // and fires: `spliceq [q 1 2 ]` leaves 1 and 2.
  r.registerNativeFunc({
    name: "spliceq",
    signatures: [
      {
        args: [TAny],
        argNames: ["v"],
        returns: [TAny],
        barrierPos: 1,
        handler: (a: Value[]): Value[] => [newSplice(a[0]!)],
      },
    ],
  });
  // (mpatq, rawmpatq, lpatq and rawlpatq — a pattern that reads a
  // container's CONTENTS, a map shape or a typed list, and the evaluation
  // of the pending operand it judges — are not registered here: core/ts's
  // patterns compare a payload by identity, so they are scalar patterns
  // only, and a container pattern would admit nothing. Their rows are the
  // divergence ledger's.)
  // (typeq — the kernel's type installer as a word: an alias, a union, a
  // singleton or a structural type under a capitalised name — is not
  // registered either: core/ts installs no types. Its rows are the
  // divergence ledger's. Nor are refineq and tagq — the nominal newtype
  // and the value tagged with one — nor notq, the complement of a type,
  // nor gtq, gteq, ltq, lteq and betweenq, the bounded scalar, nor
  // fnpredq, the declared predicate, nor fnsig, the function
  // shape, nor recq and makeq, the record type and `make`, nor classq
  // and subq, the class and the class that extends one, nor tableq, the
  // table type, nor surfq and exposesq, the surface and the declaration
  // that a type exposes one, nor genq and ofq, type parameters and the
  // instantiation of a generic schema — nor `Type of [B]`, which `ofq`
  // also builds — nor extendsq and defaultq, a parameter's bound and
  // default.)
  // tpatq carries a TYPE-LITERAL pattern (rather than patq's concrete
  // scalar one) on a STACK slot — the shape that reaches the pattern
  // matcher's type arm, since a type pattern is enforced only on stack
  // positions.
  r.registerNativeFunc({
    name: "tpatq",
    signatures: [
      {
        args: [TAny],
        argNames: ["v"],
        returns: [TInteger],
        patterns: new Map([[0, newTypeLiteral(TInteger)]]),
        barrierPos: 0,
        handler: (a: Value[]): Value[] => [a[0]!],
      },
    ],
  });
  // unifyq is the door onto UNIFICATION — the one core mechanism this
  // corpus could not reach at all, because unify's clients (`is`, `case`,
  // typed defs, record shapes) are basic-layer words and a bare core
  // registry called it from nowhere.
  //
  // The PREDICATE half: did the two values unify. `meetq` below is the
  // VALUE half — the two were one word short while core/ts had a predicate
  // and no meet. Declared independently of the Go runner's copy, per the
  // two-runner rule.
  r.registerNativeFunc({
    name: "unifyq",
    signatures: [
      {
        args: [TAny, TAny],
        argNames: ["a", "b"],
        returns: [TBoolean],
        barrierPos: 2,
        handler: (
          a: Value[],
          _c: unknown,
          _s: Value[],
          reg: Registry,
        ): Value[] => [newBoolean(unifiesValue(a[0]!, a[1]!, reg))],
      },
    ],
  });
  // meetq is unifyq's VALUE half: the unified value itself — the meet of
  // the two — or the fixture error `fixture_no_meet` when they have none.
  // The predicate cannot tell `5 tor 6` from `5` as the answer to
  // `d( 5 6 )` against `Integer`; this can.
  r.registerNativeFunc({
    name: "meetq",
    signatures: [
      {
        args: [TAny, TAny],
        argNames: ["a", "b"],
        returns: [TAny],
        barrierPos: 2,
        handler: (
          a: Value[],
          _c: unknown,
          _s: Value[],
          reg: Registry,
        ): Value[] => {
          const meet = unify(a[0]!, a[1]!, reg);
          if (meet === undefined) {
            throw new BoruError("fixture_no_meet", "the two values do not unify");
          }
          return [meet];
        },
      },
    ],
  });
  // tcmpq is the TOTAL ORDER as a word: the sign of `compareValues` over
  // the two operands, in the shipped word's order (`a b tcmpq` is a
  // against b). The exact and the deep equality, and the comparison
  // that refuses across families, are words this kernel does not have;
  // the order is, and this is its door.
  r.registerNativeFunc({
    name: "tcmpq",
    signatures: [
      {
        args: [TAny, TAny],
        argNames: ["b", "a"],
        returns: [TInteger],
        barrierPos: 2,
        handler: (a: Value[]): Value[] => [
          newInteger(BigInt(Math.sign(compareValues(a[1]!, a[0]!)))),
        ],
      },
    ],
  });
  // enumq is `enum [a b c]`: an ENUMERATION of a list's elements, in the
  // order they were written — a word among them read as the atom of its
  // name. A list that carries a child constraint has each element put to
  // the kernel's own unifier against it first. Declared independently of
  // the Go runner's copy, per the two-runner rule.
  r.registerNativeFunc({
    name: "enumq",
    signatures: [
      {
        args: [TList],
        argNames: ["members"],
        returns: [TAny],
        barrierPos: 1,
        handler: (a: Value[], _c: unknown, _s: Value[], reg: Registry): Value[] => {
          const list = a[0]!;
          const typed = list.isTypedList();
          const child = typed ? (list.data as { child: Value }).child : undefined;
          const elems = typed ? (list.data as { elements: Value[] }).elements : list.asList();
          const alts = elems.map((e) => (e.isWord() ? newAtom(e.asWord().name) : e));
          if (child !== undefined && !alts.every((e) => unifiesValue(e, child, reg))) {
            throw new BoruError("type_error", "enum: an element does not satisfy the child type");
          }
          return [newEnum(alts)];
        },
      },
    ],
  });
  // depthq is the FULL-STACK fixture: the handler receives the whole
  // resolved stack of the current paren scope and returns its complete
  // replacement, rather than N args and their replacement. Declared here
  // independently of the Go runner's copy — any asymmetry shows up as a
  // false divergence, which is the failure mode this corpus prevents.
  r.registerNativeFunc({
    name: "depthq",
    signatures: [
      {
        args: [],
        fullStack: true,
        barrierPos: 0,
        handler: (
          _a: Value[],
          _c: Map<string, Value> | null,
          stack: Value[],
        ): Value[] => [...stack, newInteger(BigInt(stack.length))],
      },
    ],
  });
  return r;
}

function render(vs: Value[]): string {
  return canon(vs);
}

function evalExpr(expr: string): string {
  const sp = expr.indexOf(" ");
  const kind = sp < 0 ? expr : expr.slice(0, sp);
  const arg = sp < 0 ? "" : expr.slice(sp + 1);
  switch (kind) {
    case "int":
      return canon([newInteger(BigInt(arg))]);
    case "bigint":
      return canon([newBigInteger(BigInt(arg))]);
    case "bigdec":
      return canon([newBigDecimal(decimalFromString(arg)!)]);
    case "float":
      return canon([newFloat(Number(arg))]);
    case "str":
      return canon([newString(arg)]);
    case "strx":
      return canon([newString(unescapeRow(arg))]);
    case "atomx":
      return canon([newAtom(unescapeRow(arg))]);
    case "bool":
      return canon([newBoolean(arg === "true")]);
    case "none":
      return canon([newNone()]);
    case "end":
      return canon([newEnd()]);
    case "closeparen":
      return canon([newCloseParen()]);
    case "dispatchmod":
      return canon([newDispatchMod({ val: "v" === arg, quote: "q" === arg })]);
    case "typedlist": {
      const toks = fields(arg);
      return canon([newTypedList(token(toks[0]!), toks.slice(1).map(token))]);
    }
    case "typedmap": {
      const toks = fields(arg);
      const entries = toks.slice(1).map((t) => {
        const i = t.indexOf(":");
        return { key: t.slice(0, i), value: token(t.slice(i + 1)) };
      });
      return canon([newTypedMap(token(toks[0]!), entries)]);
    }
    case "typelit": {
      const t = TYPE_LITS[arg];
      assert.ok(
        t !== undefined,
        `typelit ${arg}: not a corpus-known type name`,
      );
      return canon([newTypeLiteral(t)]);
    }
    case "list":
      return canon([newList(assemble(fields(arg)))]);
    case "run":
      return runRow(arg, 0);
    case "runsteps": {
      // `runsteps N <program>`: the `run` row's program, on a run whose
      // steps the host bounds at N, every scope's together (NUR529,
      // Registry.setRunStepLimit).
      const sp2 = arg.indexOf(" ");
      const n = Number(sp2 < 0 ? arg : arg.slice(0, sp2));
      assert.ok(
        Number.isInteger(n) && n >= 1,
        `runsteps ${JSON.stringify(arg)}: the count must be a positive integer`,
      );
      return runRow(sp2 < 0 ? "" : arg.slice(sp2 + 1), n);
    }
  }
  throw new Error(`unknown expression kind ${JSON.stringify(kind)}`);
}

/**
 * A `run` row's program, run on the fixture registry; with steps above
 * zero, on a run the host bounds at that many steps.
 */
function runRow(arg: string, steps: number): string {
  try {
    // A leading `def NAME <item> ;` clause installs a def BINDING before
    // the program runs, which is the only way the corpus can reach the
    // engine's def-substitution paths — nothing in the fixture
    // vocabulary binds a name. `;` ends the clause; several may stack.
    let toks = fields(arg);
    const reg = fixtureRegistry();
    reg.setRunStepLimit(steps);
    while (toks.length > 0 && "def" === toks[0]) {
      const st = { i: 2 };
      const bound = item(toks, st);
      if (";" !== toks[st.i])
        throw new Error(`def clause for ${toks[1]} must end with ';'`);
      reg.pushDef(toks[1]!, bound);
      toks = toks.slice(st.i + 1);
    }
    return render(new Engine(reg).run(assemble(toks)));
  } catch (e) {
    if (e instanceof BoruError) return `ERROR:${e.code}`;
    return `ERROR:non_boru:${(e as Error).message}`;
  }
}

// divergent.tsv is the parity DEBT and has a different column shape, so it
// is read by its own block below rather than as a two-column spec file.
const DIVERGENT = "divergent.tsv";

const files = fs
  .readdirSync(SPEC_DIR)
  .filter((f) => f.endsWith(".tsv") && DIVERGENT !== f)
  .sort();

assert.ok(
  files.length > 0,
  "core/spec has no .tsv files — the corpus is not being read",
);

describe("core/spec", () => {
  for (const file of files) {
    describe(file.replace(/\.tsv$/, ""), () => {
      for (const row of parseSpec(file)) {
        it(`L${row.line} ${row.expr}`, () => {
          assert.equal(evalExpr(row.expr), row.expected, row.note);
        });
      }
    });
  }
});

// Pins the TS side of every recorded divergence, and fails a row that has
// STOPPED diverging — a fixed divergence must move to the spec file it
// belongs in, not sit here looking like debt. The Go runner asserts the other
// column from the same file, so both suites stay green while the difference
// stays visible. Same discipline as parser/spec/divergent.tsv.
describe("core/spec — divergent.tsv (parity debt)", () => {
  const rows = parseSpec(DIVERGENT);
  if (0 === rows.length) {
    // The debt is paid. Kept as a live assertion rather than deleted: the
    // file is the ratchet, so a NEW divergence has to be added here
    // deliberately instead of quietly landing as a changed expectation
    // somewhere else.
    it("is empty — core/go and core/ts agree on every corpus expression", () => {
      assert.equal(rows.length, 0);
    });
  }
  for (const row of rows) {
    it(`L${row.line} ${row.expr}`, () => {
      // parseSpec puts column 2 in `expected` and column 3 in `note`; for
      // this file those are the go and ts columns.
      const [wantGo, wantTs] = [row.expected, row.note];
      assert.notEqual(
        wantGo,
        wantTs,
        "go and ts columns are identical — move this row out of divergent.tsv",
      );
      assert.equal(evalExpr(row.expr), wantTs);
    });
  }
});
