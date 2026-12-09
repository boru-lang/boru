// The TS half of scripts/core-probe.sh — see core/go/corespec_test.go's
// TestCoreProbe for the Go half and the rationale.
//
// It re-implements the corpus's expression notation the same way the runner
// does. That duplication is deliberate and matches scripts/parity-probe.ts:
// importing the runner's copy would make the probe agree with the runner by
// construction, which is the one thing a probe must not do.

import * as fs from "node:fs";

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
  newCloseParen,
  newDispatchMod,
  newEnd,
  newFnDef,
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
  newTypedList,
  newTypedMap,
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
  type BoruType,
  TWord,
  Value,
  type InterpSegment,
  type XmlElement,
  type XmlTmpl,
  type ReachInfo,
  type SugarInfo,
  type WordInfo,
} from "../core/ts/src/index.ts";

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

function token(tok: string): Value {
  if (tok.length >= 2 && tok.startsWith("'") && tok.endsWith("'")) {
    return newString(tok.slice(1, -1));
  }
  if (/^-?\d+$/.test(tok)) return newInteger(BigInt(tok));
  // A decimal with a point is a Float, as the parser reads one.
  if (/^-?\d+\.\d+$/.test(tok)) return newFloat(Number(tok));
  const t = TYPE_LITS[tok];
  if (t !== undefined) return newTypeLiteral(t);
  if ("(" === tok) return newOpenParen();
  if (")" === tok) return newCloseParen();
  // The END marker. `end` is its word spelling and `;` its synonym
  // (REFERENCE.md:415); the corpus uses the punctuation so a row can still
  // name a WORD called end.
  if (";" === tok) return newEnd();
  // `name/q` is the ATOM `name`, as the parser reads the suffix. A token
  // with a colon (`n:Atom/q`) stays the word it is.
  // A DISPATCH-MODIFIER MARKER on its own: what the parser leaves after a
  // GROUP written with the suffix — `(f)/v`, `m.f/v`.
  if ("/v" === tok || "/q" === tok) return newDispatchMod({ val: "/v" === tok, quote: "/q" === tok });
  if (tok.length > 2 && tok.endsWith("/q") && !tok.includes(":")) return newAtom(tok.slice(0, -2));
  // `name/N`, `name/s`, `name/f`, `name/Ns`, `name/Nf` — a modified word
  // (the same reading as core/ts/src/corespec.test.ts's token()).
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
    // NAMED, as the runner's copy is: the Go form installs the function
    // under a scratch name, and the name is what makes a failed call of
    // the value an error rather than a function left as data.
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
    // `x( TAG name: ITEM … CHILD … )` — an XML literal: a skeleton where it
    // interpolates, a constant element where it does not.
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
      st.i++;
      m.set(key.slice(0, -1), item(toks, st));
    }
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

function assemble(toks: string[]): Value[] {
  const st = { i: 0 };
  const out: Value[] = [];
  while (st.i < toks.length) out.push(item(toks, st));
  return out;
}

function fields(s: string): string[] {
  return s.split(" ").filter((f) => "" !== f);
}

/** The fixture vocabulary, kept in step with both runners' copies. */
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
  const int = (v: Value): bigint => v.asInteger();
  r.registerNativeFunc({
    name: "addq",
    signatures: [
      {
        args: [TInteger, TInteger],
        argNames: ["a", "b"],
        returns: [TInteger],
        barrierPos: 2,
        handler: (a: Value[]): Value[] => [newInteger(BigInt.asIntN(64, int(a[0]!) + int(a[1]!)))],
      },
    ],
  });
  r.registerNativeFunc({
    name: "negq",
    signatures: [
      {
        args: [TInteger],
        argNames: ["a"],
        returns: [TInteger],
        barrierPos: 1,
        handler: (a: Value[]): Value[] => [newInteger(BigInt.asIntN(64, -int(a[0]!)))],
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
        handler: (a: Value[]): Value[] => [
          newInteger(int(a[0]!)),
          newInteger(int(a[0]!)),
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
        barrierPos: 0,
        handler: (a: Value[]): Value[] => [newInteger(BigInt.asIntN(64, int(a[0]!) + int(a[1]!)))],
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
  // with undef's Atom slot it pins /q's CONDITIONAL coercion.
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
  // VALUE half.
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
  // meetq: the unified value itself, or `fixture_no_meet`.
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
  // tcmpq: the sign of the total order over the two operands.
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
  // enumq: an enumeration of a list's elements, in written order.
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
  r.registerNativeFunc({
    name: "depthq",
    signatures: [
      {
        args: [],
        fullStack: true,
        barrierPos: 0,
        handler: (_a: Value[], _c: unknown, stack: Value[]): Value[] => [
          ...stack,
          newInteger(BigInt(stack.length)),
        ],
      },
    ],
  });
  return r;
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
    case "bool":
      return canon([newBoolean("true" === arg)]);
    case "none":
      return canon([newNone()]);
    case "end":
      return canon([newEnd()]);
    case "closeparen":
      return canon([newCloseParen()]);
    case "dispatchmod":
      return canon([newDispatchMod({ ref: "r" === arg, quote: "q" === arg })]);
    case "typedlist": {
      const toks = fields(arg);
      return canon([newTypedList(token(toks[0]!), toks.slice(1).map(token))]);
    }
    case "typedmap": {
      const toks = fields(arg);
      return canon([
        newTypedMap(
          token(toks[0]!),
          toks.slice(1).map((t) => {
            const i = t.indexOf(":");
            return { key: t.slice(0, i), value: token(t.slice(i + 1)) };
          }),
        ),
      ]);
    }
    case "typelit":
      return canon([newTypeLiteral(TYPE_LITS[arg]!)]);
    case "list":
      return canon([newList(assemble(fields(arg)))]);
    case "run":
      return runRow(arg, 0);
    case "runsteps": {
      // `runsteps N <program>`: the `run` row's program, on a run whose
      // steps the host bounds at N (NUR529).
      const sp2 = arg.indexOf(" ");
      const n = Number(sp2 < 0 ? arg : arg.slice(0, sp2));
      if (!Number.isInteger(n) || n < 1)
        return `ERROR:runsteps count ${JSON.stringify(arg)} is not a positive integer`;
      return runRow(sp2 < 0 ? "" : arg.slice(sp2 + 1), n);
    }
  }
  return `ERROR:unknown expression kind ${JSON.stringify(kind)}`;
}

// A `run` row's program on the fixture registry; with steps above zero, on
// a run the host bounds at that many steps.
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
    return canon(new Engine(reg).run(assemble(toks)));
  } catch (e) {
    if (e instanceof BoruError) return `ERROR:${e.code}`;
    return `ERROR:non_boru:${(e as Error).message}`;
  }
}

const file = process.argv[2];
if (undefined === file) {
  console.error("usage: core-probe.ts <file-of-expressions>");
  process.exit(1);
}
for (const line of fs
  .readFileSync(file, "utf8")
  .replace(/\n$/, "")
  .split("\n")) {
  if ("" === line) continue;
  let out: string;
  try {
    out = evalExpr(line);
  } catch (e) {
    out = `ERROR:runner:${(e as Error).message}`;
  }
  console.log(out);
}
