// Unit campaign for the canonical renderer's tails: the escape-fallback
// string form, the exponential float forms and their plain-decimal
// expansion, the typed-container render, and the fn-def render — the
// arms the corpus reaches only through rows that happen to carry those
// shapes. Mirrors eng/go/canon.go / value.go::FormatFloat.

import { describe, it } from "node:test";
import { strict as assert } from "node:assert";

import {
  canonAtom,
  canonString,
  canonValue,
  escapeControls,
  formatFloat,
} from "./canon.ts";
import { makePathon } from "./make.ts";
import { TError, TInteger, TString } from "./type.ts";
import {
  newAtom,
  newDisjunct,
  newErrorValue,
  newFnDef,
  newInteger,
  newList,
  newString,
  newTypeLiteral,
  newTypedList,
  newTypedMap,
  Value,
} from "./value.ts";

describe("canonString escape fallback", () => {
  it("keeps plain content single-quoted", () => {
    assert.equal(canonString("abc"), "'abc'");
  });
  it("switches to double quotes for a single quote", () => {
    assert.equal(canonString("it's"), '"it\'s"');
  });
  it("escapes content carrying both quote kinds", () => {
    assert.equal(canonString(`a'b"c`), `'a\\'b"c'`);
  });
  it("escapes backslashes and control characters", () => {
    assert.equal(canonString("a\\b"), "'a\\\\b'");
    assert.equal(canonString("l1\nl2"), "'l1\\nl2'");
    assert.equal(canonString("a\tb"), "'a\\tb'");
    assert.equal(canonString("a\rb"), "'a\\rb'");
  });
});

describe("formatFloat exponential forms", () => {
  it("renders the everyday range with a decimal point", () => {
    assert.equal(formatFloat(2.5), "2.5");
    assert.equal(formatFloat(3), "3.0");
  });
  it("special values", () => {
    assert.equal(formatFloat(Number.NaN), "nan");
    assert.equal(formatFloat(Infinity), "inf");
    assert.equal(formatFloat(-Infinity), "-inf");
    assert.equal(formatFloat(-0), "-0.0");
  });
  it("switches to the exponent form at the magnitude bounds", () => {
    assert.equal(formatFloat(1e21), "1e+21");
    assert.equal(formatFloat(-2.5e22), "-2.5e+22");
    assert.equal(formatFloat(1e-11), "1e-11");
  });
  it("expands mid-range JS exponentials to plain decimal", () => {
    // String(1e-7) is "1e-7" in JS, but the value is inside the
    // non-scientific window — the expansion arm renders 0.0000001.
    assert.equal(formatFloat(1e-7), "0.0000001");
    assert.equal(formatFloat(-1.25e-7), "-0.000000125");
  });
});

describe("canonValue typed containers and fn defs", () => {
  it("renders a typed list with its child tag and elements", () => {
    const tl = newTypedList(newTypeLiteral(TInteger), [
      newInteger(1),
      newInteger(2),
    ]);
    assert.equal(canonValue(tl), "[:Integer 1 2]");
  });
  it("renders a typed map with its child tag", () => {
    const tm = newTypedMap(newTypeLiteral(TString));
    assert.equal(canonValue(tm), "{:String}");
  });
  it("renders a fn value through its signature triple", () => {
    const fd = newFnDef({
      sigs: [
        {
          params: [{ name: "x", type: TInteger }],
          returns: [TInteger],
          body: [newInteger(1)],
        },
      ],
    });
    assert.match(canonValue(fd), /^fn \[\[x:.*\]\[.*\]\[1\]\]$/);
  });
});

// What a display shows bare — an atom's name, a path, an error's message —
// writes each control character as a string spells it, and an atom whose
// name is no word canonicalises as the conversion that makes it. Mirrors
// core/go/escape_test.go (NUR531).
describe("control characters a display shows bare (NUR531)", () => {
  it("escapes each control character as a string spells it, and nothing else", () => {
    assert.equal(escapeControls(""), "");
    assert.equal(escapeControls(`plain \\ 'quoted'`), `plain \\ 'quoted'`);
    assert.equal(escapeControls("a\x1bb"), "a\\u001bb");
    assert.equal(escapeControls("\n\t\r"), "\\n\\t\\r");
    assert.equal(
      escapeControls("\x00\x1f\x7f\x85\x9f"),
      "\\u0000\\u001f\\u007f\\u0085\\u009f",
    );
    assert.equal(escapeControls("é日\u00a0"), "é日\u00a0");
  });
  it("writes an atom whose name is a word as name/q", () => {
    for (const name of ["foo", "tmp$g1", "a-b_c@d", "1x", "-", "é日", "0d"]) {
      assert.equal(canonAtom(name), `${name}/q`);
    }
  });
  it("writes any other atom as the conversion that makes it", () => {
    assert.equal(canonAtom(""), "(make Atom '')");
    assert.equal(canonAtom("a b"), "(make Atom 'a b')");
    assert.equal(canonAtom("a.b"), "(make Atom 'a.b')");
    assert.equal(canonAtom("it's"), `(make Atom "it's")`);
    assert.equal(canonAtom("0d5"), "(make Atom '0d5')");
    assert.equal(canonAtom("0dx"), "(make Atom '0dx')");
    assert.equal(canonAtom("-0D_"), "(make Atom '-0D_')");
    assert.equal(canonAtom("a\x1bb"), "(make Atom 'a\\u001bb')");
    assert.equal(canonAtom("x\u0085"), "(make Atom 'x\\u0085')");
  });
  it("spells a union's atom alternatives the same way", () => {
    const u = newDisjunct([newAtom("a\x1bb"), newAtom("green")]);
    assert.equal(canonValue(u), "(make Atom 'a\\u001bb') tor green");
    assert.equal(u.toString(), "a\\u001bb tor green");
  });
  it("escapes an atom, a path and an error's message in the value print", () => {
    assert.equal(newAtom("a\x1bb").toString(), "a\\u001bb");
    assert.equal(newList([newAtom("a\x1bb")]).toString(), "[a\\u001bb]");
    assert.equal(newErrorValue("x\x1by\nz").toString(), "error(x\\u001by\\nz)");
    const [path] = makePathon(newString("/d\x1be/f"), undefined);
    assert.equal(path?.toString(), "/d\\u001be/f");
    // a payload no arm recognises prints as it is, escaped
    assert.equal(new Value(TError, "a\x1bb").toString(), "a\\u001bb");
  });
});
