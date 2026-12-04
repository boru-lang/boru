#!/usr/bin/env python3
"""diff-fuzz — differential testing of the Lean model against core/go.

Generates random programs in the core/spec notation over the fixture
vocabulary, evaluates each on BOTH the Lean model (`lake exe corespec
--probe`) and the Go kernel (`TestCoreProbe`, the probe core/go already
ships for writing corpus rows), and reports every expression the two
answer differently.

This is a search tool, not a proof and not a gate: agreement on N random
programs refutes nothing beyond those N. Its value is the other
direction — a disagreement is a concrete expression where the
specification and the kernel part ways, and either the model or the
kernel (or the corpus, which did not pin the case) is wrong.

    tools/diff-fuzz.py [--n 2000] [--seed 1] [--max-len 8] [--out FILE]

Four disagreements are KNOWN and are the kernel's, recorded in NUR.md; the
model states the rule in each, and a seed may still draw them:

  NUR407  a callee that unbinds its own parameter, called LAST by a
          function of the same parameter name (tail-call elision shows)
  NUR412  an all-unnamed function value — a `fn(` of `_` parameters,
          `name/u` of one, or the value of a bounded-scalar word (`gtq/v`
          and its kin, whose two parameters have no names) handed back by
          a word — with its arguments on the stack in the order the one
          argument rule refuses (the kernel reads them bottom-up; the
          host word's value is then given a frame with no body, and
          answers its top argument where the model refuses the call)
  NUR423  a union as an element of a list (or a member of a map) met with
          a typed container whose child takes ONE of its alternatives: the
          kernel hands back the union retagged, which prints as a zero
  NUR455  a declared predicate asked the same question twice in a row —
          two equal elements under a typed container of a normalising
          predicate, or a value tagged with a predicate type right after
          its payload was asked: the kernel's memo answers the second
          with the candidate itself, where the model runs the predicate
"""
import argparse, os, random, re, subprocess, sys, tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
SPEC = os.path.dirname(HERE)
REPO = os.path.dirname(SPEC)

WORDS = ["addq", "negq", "pairq", "sumq", "boomq", "patq", "dupq", "__pa", "undef",
         "qanyq", "bothq", "tyq", "tpatq", "unifyq", "meetq", "meetq", "depthq", "afn", "eachq",
         "forq", "forq", "rangeq", "whileq", "breakq", "contq", "ifq", "ifq", "replayq", "callq", "callq",
         "argsq", "def", "bindq", "rawlq", "rawmq", "rawpq", "formq", "raw2q", "form2q",
         "mpatq", "rawmpatq", "lpatq", "rawlpatq", "spliceq", "afn0q", "applyq", "applyq", "typeq",
         "gtq", "ltq", "gteq", "lteq", "betweenq", "fnpredq", "fnsig", "recq", "makeq", "makeq",
         # the two equalities, the negation, the family order and the total order
         "eqq", "eqq", "neqq", "deqq", "deqq", "cmpq", "tcmpq", "tcmpq",
         # an enumeration of a list's elements
         "enumq", "enumq",
         # the two conversions of the flexible containers
         "flexq", "nodeq",
         # the stores' readers (a write only as a whole snippet: STORES)
         "sgetq", "skeysq", "smapq", "sdelq"]
RAW = ("rawlq", "rawmq", "rawpq", "formq", "raw2q", "form2q", "mpatq", "rawmpatq", "lpatq", "rawlpatq")
# (`name/q` is an ATOM literal: the parser's own spelling of one)
# (a decimal with a point is a FLOAT; the first eight are the data literals `gen_value` draws)
LITS = ["0", "1", "2", "5", "7", "-3", "'a'", "'x'", "true", "false", "none", "null", "foo/q", "kw/q", "x/q",
        "1.5", "1.0", "-0.0"]
TYPES = ["Integer", "String", "Any", "None", "List", "Map", "Boolean", "Word", "Scalar/String"]
# the two RESOURCE TYPES a registry is given, and what `make` builds of
# them — and refuses to
RESOURCES = [["Resource"], ["Entity"], ["Resource"], ["Entity"],
             ["(", "makeq", "Resource", "{q", "kind:", "'k'", "}", ")"],
             ["(", "makeq", "Resource", "{q", "kind:", "'k'", "}", ")"],
             ["(", "makeq", "Entity", "{q", "kind:", "'k'", "spec:", "'s'", "entity:", "'e'", "}", ")"],
             ["(", "makeq", "Entity", "{q", "kind:", "'k'", "}", ")"],
             ["(", "makeq", "Resource", "{q", "kind:", "5", "}", ")"],
             ["(", "tagq", "Entity", "{q", "kind:", "'k'", "spec:", "'s'", "entity:", "'e'", "}", ")"],
             ["(", "tagq", "Entity", "(", "makeq", "Resource", "{q", "kind:", "'k'", "}", ")", ")"],
             ["(", "meetq", "[:", "Entity", "]", "[", "(", "makeq", "Resource", "{q", "kind:", "'k'", "}", ")", "]", ")"],
             ["(", "(", "meetq", "[:", "Entity", "]", "[", "(", "makeq", "Resource", "{q", "kind:", "'k'", "}", ")", "]", ")",
              "dot", "0", ")"]]
# the FLEXIBLE containers: the two conversions, `make`'s, the two types,
# and the shapes a flexible value meets
FLEX = [["(", "flexq", "[q", "1", "2", "]", ")"], ["(", "flexq", "[q", "1", "2", "]", ")"],
        ["(", "flexq", "{q", "a:", "1", "}", ")"], ["(", "flexq", "[q", "]", ")"],
        ["(", "flexq", "[q", "[q", "1", "]", "{q", "a:", "1", "}", "]", ")"],
        ["(", "flexq", "[:", "Integer", "1", "2", "]", ")"], ["(", "flexq", "Integer", ")"],
        ["(", "nodeq", "(", "flexq", "[q", "1", "]", ")", ")"], ["(", "nodeq", "[q", "1", "]", ")"],
        ["(", "makeq", "FlexList", "[q", "1", "]", ")"], ["(", "makeq", "FlexMap", "{q", "a:", "1", "}", ")"],
        ["(", "makeq", "List", "(", "flexq", "[q", "1", "]", ")", ")"],
        ["(", "makeq", "List", "(", "flexq", "[q", "1", "]", ")", "{q", "}", ")"],
        ["(", "meetq", "(", "flexq", "[q", "1", "]", ")", "[:", "Integer", "]", ")"],
        ["(", "(", "flexq", "[q", "[q", "1", "]", "]", ")", "dot", "0", ")"],
        ["FlexList"], ["FlexMap"], ["FlexList"]]
# a PATH, which a bare kernel makes only with an options map
PATHS = [["(", "makeq", "Pathon", t, "{", "}", ")"] for t in ["'a/b'", "'/a/b'", "''", "'C:\\x'", "'a'", "'b'"]] + \
        [["(", "makeq", "Pathon", "[q", "'a'", "'b'", "]", "{", "abs:", "true", "}", ")"],
         ["(", "makeq", "Pathon", "'a/b'", ")"], ["Pathon"]]
# the STORES: the context, its nested stores, and writes only as whole
# snippets with scalar values. (A store written into another is held
# there, and one written into itself, or into a store it is held in, is
# refused — `store_cycle`: core/spec/divergent.tsv pins both.)
STORES = [["(", "ctxq", ")"], ["(", "ctxq", ")"], ["(", "sgetq", "__sys", "(", "ctxq", ")", ")"],
          ["(", "skeysq", "(", "ctxq", ")", ")"], ["(", "sgetq", "a", "(", "ctxq", ")", ")"],
          ["(", "ssetq", "a", "1", "(", "ctxq", ")", ")"], ["(", "ssetq", "x", "'v'", "(", "sgetq", "__val", "(", "sgetq", "__sys", "(", "ctxq", ")", ")", ")", ")"],
          ["(", "sdelq", "a", "(", "ctxq", ")", ")"], ["(", "skeysq", "(", "sgetq", "__val", "(", "sgetq", "__sys", "(", "ctxq", ")", ")", ")", ")"]]
# names a program may have bound as TYPES (`typeq`): a union, a singleton,
# a typed list, a map shape, an alias
USER_TYPES = ["Foo", "One", "Lst", "Shp", "Pos", "Q", "Neg", "Al", "Big", "Pr", "Sg", "Rc", "Op", "Cl", "Sb", "Tb", "Rr", "Sf", "Gb", "Gr", "Ge", "Gd", "Gs", "Gw", "Gf", "En"]
TYPES += USER_TYPES
NAMES = ["x", "y", "n", "nosuchword", "w", "w", "m", "z", "z"]
MARKS = ["(", ")", ";"]


def gen_sugar(rng):
    # a SUGAR MARKER: a kind and its payload. The fixture binds `lambda`,
    # the generic roles, `usurp`, `forward-args`, `force-arity` and `mini`,
    # and leaves `stack-args` unbound
    k = rng.choice(["lambda", "usurp", "forward-args", "stack-args", "gen-default", "force-arity", "force-arity",
                    "mini", "type-bound", "angle", "angle"])
    if k == "force-arity":
        return ["g(", k, rng.choice(["0", "2", "-1"]), ")"]
    if k == "mini":
        return ["g(", k, rng.choice(["re", "x", "Integer", "addq"]), rng.choice(["'a'", "''"]), ")"]
    if k == "type-bound":
        return ["g(", k] + rng.choice(["[q Integer/q ]", "[q Foo/q ]", "[ x ]", "", "[q Bogus/q ]"]).split() + [")"]
    if k == "angle":
        name = rng.choice(["Gb", "Gr", "Foo", "Integer", "x", "nosuchword", "negq"])
        head = rng.choice(["[q T ]", "[ T ]", "'nohead'", "[q T U ]"])
        args = sum((gen_value(rng, 0) for _ in range(rng.randint(0, 2))), [])
        return ["g(", k, name] + head.split() + args + [")"]
    return ["g(", k, ")"]


def gen_reach(rng, top):
    # a REACH: a receiver — a name the program may have bound, a literal,
    # or none — and up to two segments, lenient or strict, with a key
    # written out or computed. At the top level, now and then, the
    # dispatch-modifier marker after it (`m.f/v`)
    recv = rng.choice([["x"], ["x"], ["y"], ["z"], ["w"], [], ["{q", "a:", "1", "b:", "[q", "5", "6", "]", "}"],
                       ["[q", "7", "8", "]"], ["nosuchword"]])
    segs = []
    for _ in range(rng.randint(0, 2)):
        segs += [rng.choice([".", ".", "!."])] + rng.choice([["a"], ["b"], ["0"], ["1"], ["'a'"], ["n"],
                                                             ["p(", "addq", "0", "1", ")"], ["p(", "'b'", ")"]])
    out = [rng.choice(["r(", "r(", "r(", "rq("])] + recv + segs + [")"]
    if top and rng.random() < 0.15:
        out += [rng.choice(["/v", "/q"])]
    return out


# TEXTS `make` reads as a number, or does not: Go's float reader's forms
# — a decimal, an exponent, an underscore, a hexadecimal mantissa, the
# three words — their near misses, and the edges of the range
FLOAT_TEXTS = ["1.5", "2", "+1.5", "-7.25", ".5", "5.", ".", "", "00012", "1e3", "1E-2", "1e+5", "1e", "1e+", "1e5e5",
               "1.5.5", "1_000.5", "1__0", "_1", "1_", "1_.5", "1e1_0", "1e_5", "0x1p4", "0X1.8P1", "0x.8p0", "0x1p",
               "0x10", "0x_1p0", "0xp1", "inf", "-Infinity", "+INF", "NaN", "-nan", "infin", "0.1",
               "0.30000000000000004", "9007199254740993", "9007199254740993.0", "1.7976931348623157e308",
               "1.7976931348623159e308", "1e400", "4.9e-324", "2.4e-324", "-1e-400", "-0.0", "x", "1,5", "true",
               "9223372036854775807", "-9223372036854775809", "1e18", "0x1p62", "-0x1p63", "1.99", "-1.99"]
FLOAT_ALPHABET = "0123456789" * 3 + "..ee__+-xXpPaAfFnNiI"


def gen_float_text(rng):
    """A text for `make`: one of the forms, or a short run of the reader's
    alphabet — most are no number, and the reader must say so."""
    if rng.random() < 0.6:
        return rng.choice(FLOAT_TEXTS)
    return "".join(rng.choice(FLOAT_ALPHABET) for _ in range(rng.randint(1, 7)))


def gen_item(rng, depth):
    r = rng.random()
    if r < 0.012:
        # `make` of a TEXT: to a Float, to an Integer through one, and back
        return ["(", "makeq", rng.choice(["Float", "Float", "Float", "Integer", "Number", "String", "Pos"]),
                "'" + gen_float_text(rng) + "'", ")"]
    if r < 0.016:
        # a NaN and the infinities, which no token spells
        return ["(", "makeq", "Float", rng.choice(["'nan'", "'nan'", "'inf'", "'-inf'"]), ")"]
    if r < 0.030:
        # a resource type, an instance, and the Resource a typed container
        # of `Entity` retags (NUR515)
        return list(rng.choice(RESOURCES))
    if r < 0.044:
        # a flexible container, a conversion, a flexible type
        return list(rng.choice(FLEX))
    if r < 0.052:
        # a path
        return list(rng.choice(PATHS))
    if r < 0.062:
        # the context and its stores
        return list(rng.choice(STORES))
    if depth > 0 and r < 0.16:
        kind = rng.choice(["[", "[q", "p(", "{", "{q", "d(", "[:", "{:", "s(", "g(", "r(", "i(", "x("])
        if kind == "x(":
            # an XML LITERAL: an element where nothing in it is a hole, a
            # skeleton the engine builds where something is
            def xml(d):
                out = ["x(", rng.choice(["p", "b", "div"])]
                for _ in range(rng.choice([0, 0, 1, 2])):
                    name = rng.choice(["a", "b", "a"]) + ":"
                    if rng.random() < 0.5:
                        out += [name, rng.choice(["'v'", "''", "'q<'"])]
                    else:
                        out += [name, "i(", rng.choice(["'t'", "''"]), "p("] + rng.choice(
                            ["5", "x", "addq 1 2", "1 2", "", "n", "nosuchword", "w"]).split() + [")", ")"]
                for _ in range(rng.choice([0, 1, 1, 2, 3])):
                    r3 = rng.random()
                    if r3 < 0.35:
                        out += [rng.choice(["'text'", "''", "'a<b'"])]
                    elif r3 < 0.8:
                        out += ["p("] + rng.choice(["5", "x", "addq 1 2", "1 2", "", "n", "nosuchword", "dupq 1", "w",
                                                    "[q 1 2 ]", "none", "x( b )", "[ x( b ) 'z' ]", "breakq", "i",
                                                    "def y 3", "depthq", "true"]).split() + [")"]
                    elif d > 0:
                        out += xml(d - 1)
                return out + [")"]
            return xml(2)
        n = rng.randint(0, 3)
        if kind == "i(":
            # an INTERPOLATED STRING: literal text and holes — a hole is a
            # small program
            parts = []
            for _ in range(n):
                if rng.random() < 0.5:
                    parts += [rng.choice(["'a'", "'-'", "''", "'x='"])]
                else:
                    parts += ["p("] + rng.choice(["5", "x", "addq 1 2", "1 2", "", "n", "nosuchword", "dupq 1", "w",
                                                  "[q 1 2 ]", "negq/v", "true", "y", "depthq", "breakq"]).split() + [")"]
            return ["i("] + parts + [")"]
        if kind == "g(":
            return gen_sugar(rng)
        if kind == "r(":
            return gen_reach(rng, depth == 2)
        if kind == "s(":
            # a splice marker: its payload is ONE item — a list of values, a
            # list that is a program, or a single value
            payload = rng.choice([lambda: ["[q"] + sum((gen_value(rng, 0) for _ in range(n)), []) + ["]"],
                                  lambda: ["[q"] + rng.choice(["addq 1", "negq", "x", "1 addq", "w", "dupq",
                                                               "def y 3", "breakq", "n", "s( [q 1 2 ] )"]).split() + ["]"],
                                  lambda: gen_value(rng, 1)])()
            return ["s("] + payload + [")"]
        if kind in ("[", "[q"):
            return [kind] + sum((gen_item(rng, depth - 1) for _ in range(n)), []) + ["]"]
        if kind == "p(":
            # a bare `)` child would close the form early and leave the
            # rest as siblings — malformed inside a map
            kids = [k for k in (gen_item(rng, depth - 1) for _ in range(n)) if k != [")"]]
            return [kind] + sum(kids, []) + [")"]
        if kind == "d(":
            return [kind] + sum((gen_value(rng, depth - 1) for _ in range(n)), []) + [")"]
        if kind == "[:":
            return [kind] + gen_value(rng, 0) + sum((gen_value(rng, depth - 1) for _ in range(n)), []) + ["]"]
        if kind == "{:":
            out = [kind] + gen_value(rng, 0)
            for k in rng.sample(["a", "b", "c"], min(n, 3)):
                out += [k + ":"] + gen_value(rng, depth - 1)
            return out + ["}"]
        out = [kind]
        for k in rng.sample(["a", "b", "c"], min(n, 3)):
            out += [k + ":"] + gen_item(rng, depth - 1)
        return out + ["}"]
    if r < 0.50:
        w = rng.choice(WORDS)
        if w in ("def", "bindq") and depth == 2 and rng.random() < 0.9:
            # a binding made at RUN TIME: a name and a value. In a function's
            # body it is the frame's to undo — when the body names a word
            # the frame analysis knows (`def`), and not when it does not
            # (`bindq`)
            return [w, rng.choice(["x", "y", "n", "c", "i", "inc"])] + gen_value(rng, 1) + (
                [";"] if rng.random() < 0.5 else [])
        if w == "afn" and depth == 2 and rng.random() < 0.8:
            # mostly well-formed: a parameter name and a quoted body (at
            # the top level only — a map member is ONE item)
            # a body that is ONE bare container is the deferred residual: an
            # anonymous function leaves it unevaluated, and its consumer
            # evaluates it where the parameter is no longer bound
            body = rng.choice(["addq n 1", "n", "addq n x", "x", "n n", "", "afn m [q addq n m ]", "negq n",
                               "[ n ]", "{ a: n }", "[ n ] 1", "p( n )", "[ x ]", "[ addq n 1 ]", "[ c ]",
                               "[ breakq ]", "( [ n ] )", "[ n ] ;", "[q n ]", "[: Integer ]", "[ argsq ]"])
            return ["afn", "n", "[q"] + body.split() + ["]"]
        if w == "eachq" and depth == 2 and rng.random() < 0.85:
            # a driven loop: elements, and a body stepped once per element
            # with the element as its whole stack
            elems = sum((gen_value(rng, 1) for _ in range(rng.randint(0, 3))), [])
            body = rng.choice(["negq", "", "dupq", "addq 10", "depthq", "9", "boomq", "(", ")", ";",
                               "addq 1 ;", "addq", "pairq", "[ negq 5 ]", "negq/v", "x", "addq x",
                               "eachq [q 10 20 ] [q addq 1 ]", "afn n [q addq n 1 ]", "unifyq Integer",
                               "bothq", "n", "inc", "undef x", "( negq )", "negq (",
                               "def y", "def x ; x", "bindq y", "def y ; y negq"])
            return ["eachq", "[q"] + elems + ["]", "[q"] + body.split() + ["]"]
        if w in ("forq", "rangeq") and depth == 2 and rng.random() < 0.85:
            # a counted loop: `mark body… move` on the caller's own stack,
            # the index bound as `i`; its values are stepped where it stood
            body = rng.choice(["i", "i i", "", "7", "negq/s", "addq i 10", "addq i", "depthq", "sumq",
                               "dupq/s", "[ i ]", "{ a: i }", "[q i ]", "negq/v", "negq", "bothq 1",
                               "fn( n Integer Integer [ addq n 1 ] )", "fn( n Integer Integer [ addq n 1 ] ) i",
                               "forq 2 [q i ]", "i forq 2 [q i ] i", "eachq [q 5 6 ] [q i ]", "undef i",
                               "undef i i", "boomq", "(", ")", ";", "i ;", "( i )", "( i", "pairq i",
                               "bothq i", "afn n [q addq n i ]", "x", "addq x", "inc", "unifyq i",
                               "whileq [q false ] [q 1 ]", "i depthq", "dupq i", "i negq/s", "i/v",
                               "c undef c", "rangeq i 3 1 [q i ]", "meetq i Integer",
                               # the flow signals: the nearest loop ahead takes one, through
                               # a group, a literal, a call frame and a driven loop
                               "i breakq", "breakq i", "i contq 9", "contq", "( i breakq ) 7",
                               "i ( contq ) 7", "[ i breakq ] 7", "{ a: contq } 7", "i [ 5 contq ]",
                               "bothq 1 ( i breakq ) 7", "negq ( contq )", "i bothq 1 breakq",
                               "forq 2 [q i breakq ] 7", "forq 2 [q i contq 8 ] 7", "forq 2 [q i ] breakq 7",
                               "eachq [q 1 2 ] [q breakq ] 7", "i eachq [q 1 2 ] [q contq ] 7",
                               "inc breakq", "outer 1 breakq", "negq/s breakq", "negq/s contq",
                               "depthq breakq", "i breakq/s", "1 breakq/v", "i ; contq", "( breakq",
                               "afn n [q n breakq ]", "bothq 0 ( afn n [q n breakq ] ) i 7",
                               "whileq [q true ] [q i breakq ] 7", "whileq [q c ] [q undef c contq ] i",
                               "x breakq", "undef i contq", "i breakq contq", "ov i breakq", "ov i 1 contq",
                               "ifq [q i ] [q i ] [q 'z' ]", "ifq [q i ] [q breakq ] [q i ]",
                               "ifq [q i ] [q contq ] [q i ] 7", "ifq [q i breakq ] [q 1 ] [q 2 ]",
                               "i ifq [q contq ] [q 1 ] [q 2 ]", "replayq [q i ]", "replayq [q i breakq ]",
                               "ifq [q c ] [q undef c ] [q breakq ]", "ifq [q depthq ] [q 1 ] [q 2 ]",
                               "callq i [q 7 ]", "callq i [q breakq ]", "i callq 9 [q contq ] 7",
                               "callq i [q negq/v ]",
                               # a binding made in a round, the index's name among them
                               "def y i ;", "def y i ; y", "bindq y i ;", "def i 9 ; i", "i def i 9 ;",
                               "def x i ; x breakq", "def c false ; i", "def y i ; contq", "undef y i"])
            if w == "forq":
                head = ["forq", rng.choice(["0", "1", "2", "2", "3", "-1", "'a'", "x"])]
            else:
                head = ["rangeq", rng.choice(["0", "1", "5"]), rng.choice(["0", "3", "5", "-2"]),
                        rng.choice(["1", "2", "-1", "-2", "0"])]
                # the edge of the Integer range: the index's advance wraps
                if rng.random() < 0.06:
                    head = rng.choice([
                        ["rangeq", "9223372036854775805", "9223372036854775807", "1"],
                        ["rangeq", "9223372036854775806", "9223372036854775807", "2"],
                        ["rangeq", "-9223372036854775807", "-9223372036854775808", "-2"]])
            return head + ["[q"] + body.split() + ["]"]
        if w == "ifq" and depth == 2 and rng.random() < 0.85:
            # the `if` continuation: a condition region whose LAST value picks
            # the branch — a paren group — that takes the region's place
            cond = rng.choice(["true", "false", "c", "c", "x", "0", "1", "''", "none", "", "5 false",
                               "false 5", "None", "Any", "Integer", "[q ]", "[ 0 ]", "nosuchword",
                               "boomq", "negq/s", "sumq", "depthq", "dupq/s", "(", "1 ;", "bothq 1",
                               "breakq", "contq", "i", "n", "( c )", "inc", "ifq [q c ] [q true ] [q false ]"])
            arms = ["1", "2", "", "1 2 3", "negq/s", "addq 1", "boomq", "x", "c undef c", "breakq", "contq",
                    "fn( n Integer Integer [ addq n 1 ] )", "negq/v", "[ addq 1 2 ]", "(", ")", "i", "n",
                    "ifq [q c ] [q 2 ] [q 3 ]", "forq 2 [q i ]", "eachq [q 1 2 ] [q negq ]", "inc", "depthq"]
            return (["ifq", "[q"] + cond.split() + ["]", "[q"] + rng.choice(arms).split() + ["]",
                    "[q"] + rng.choice(arms).split() + ["]"])
        if w == "callq" and depth == 2 and rng.random() < 0.85:
            # a call region: a driven loop of one round, whose residual is the
            # word's results — stepped again where the word stood
            body = rng.choice(["", "negq", "negq/s", "7", "addq 1", "depthq", "sumq", "negq/v", "boomq",
                               "fn( n Integer Integer [ addq n 1 ] )", "[ addq 1 2 ]", "(", ")", ";",
                               "bothq 1", "callq 6 [q sumq ]", "callq 6 [q ]", "breakq", "contq", "x",
                               "addq x", "afn n [q addq n 1 ]", "ifq [q dupq/s ] [q 'y' ] [q 'n' ]",
                               "eachq [q 5 6 ] [q negq ]", "forq 2 [q i breakq ]", "inc", "dupq", "undef x",
                               "i", "c undef c", "pairq", "unifyq Integer", "negq/s negq/s"])
            return ["callq"] + gen_value(rng, 1) + ["[q"] + body.split() + ["]"]
        if w == "replayq" and depth == 2 and rng.random() < 0.85:
            # the plain mark and move: the body runs, and then runs again in
            # the place of everything its first run left
            body = rng.choice(["1 2", "", "c undef c", "negq/s", "addq 1 2", "boomq", "replayq [q 7 ]", "i",
                               "breakq", "depthq", "fn( n Integer Integer [ addq n 1 ] )", "(", "[ addq 1 2 ]",
                               "x", "inc", "ifq [q c ] [q 1 ] [q 2 ]", "forq 2 [q i ]", "contq", "n"])
            return ["replayq", "[q"] + body.split() + ["]"]
        if w == "whileq" and depth == 2 and rng.random() < 0.85:
            # a conditional loop: the condition region's LAST value decides.
            # `c` is a stack of bindings a body pops, so the loop can end
            cond = rng.choice(["c", "c", "c", "true", "true", "true breakq", "contq", "breakq", "c contq",
                               "false", "0", "none", "''", "[q ]", "{q }", "", "5 c",
                               "Integer", "None", "List", "x", "nosuchword", "null", "0.0", "c c",
                               "( c )", "negq 0", "[ c ]", "depthq", "true", "Any"])
            body = rng.choice(["7 breakq", "breakq 7", "undef c 7 contq 8", "undef c 7 breakq 8",
                               "6 undef c contq", "undef c [ 5 breakq ]", "undef c ( contq ) 7",
                               "undef c forq 2 [q i breakq ] 7", "undef c eachq [q 1 ] [q breakq ]",
                               "undef c 7", "undef c", "c undef c", "undef c [ c ]", "undef c i",
                               "undef c forq 2 [q i ]", "undef c negq/s", "undef c depthq",
                               "undef c fn( n Integer Integer [ n ] )", "undef c ;", "undef c (",
                               "undef c boomq", "undef c x", "7", ""])
            return ["whileq", "[q"] + cond.split() + ["]", "[q"] + body.split() + ["]"]
        if w in ("afn0q", "applyq") and depth == 2 and rng.random() < 0.8:
            # a function of NO parameters: anonymous, it is data where it
            # stands, and only an application that was asked for calls it
            body = rng.choice(["42", "1 2", "", "x", "n", "addq 1 2", "afn0q [q 7 ]", "depthq", "argsq", "breakq",
                               "nosuchword", "w", "i", "def y 3 ; y", "[ 1 ]", "negq", "c"])
            made = ["afn0q", "[q"] + body.split() + ["]"]
            if w == "afn0q":
                return made
            target = rng.choice([["("] + made + [")"], ["("] + made + [")"], ["z/v"], ["z"], ["negq/v"], ["5"],
                                 ["(", "afn", "n", "[q", "n", "]", ")"], ["fn(", "Any", "[", "42", "]", ")"], ["x"]])
            return rng.choice([["applyq"] + target, ["applyq"] + target, target + ["applyq"],
                               ["dupq", "(", "applyq"] + target + [")"]])
        if w in RAW and depth == 2 and rng.random() < 0.7:
            # a raw-capture word with operands its modes tell apart: a
            # pending list, a pending map, a paren expression, a word bound
            # or not — before the word, after it, or either side of it
            def operand():
                return rng.choice(["[ addq 1 2 ]", "{ a: p( addq 1 2 ) }", "p( addq 1 2 )", "x", "nosuchword",
                                   "[ x ]", "p( x )", "{ a: [ x ] }", "5", "negq", "[q addq 1 2 ]", "x/v",
                                   "( addq 1 2 )", "[ breakq ]", "p( breakq )", "[: Integer 1 ]", "negq/v",
                                   "inc", "p( )", "[ ]", "nosuchword/2", "c", "i", "n", "[ n ]",
                                   "fn( n Integer Integer [ n ] )", "rawlq", "formq", ";",
                                   # operands a contents-reading pattern judges: pending,
                                   # and evaluated at the match unless the slot is raw
                                   "{ a: 1 }", "{ a: p( addq 0 1 ) }", "{ a: x }", "{ a: 1 b: p( nosuchword ) }",
                                   "{ a: p( bindq y 1 1 ) }", "{ a: p( breakq ) }", "{ a: 2 }", "{q a: 1 }",
                                   "[ 1 2 ]", "[ addq 0 1 ]", "[ 'a' ]", "[ bindq y 1 1 ]", "[q 1 2 ]",
                                   "{ a: [ addq 0 1 ] }", "[ 1 addq 0 1 ]", "{ a: n }", "y"]).split()
            mod = rng.choice(["", "", "", "", "/u", "/u", "/s", "/f", "/1", "/2", "/v", "/uv"])
            before = sum((operand() for _ in range(rng.choice([0, 0, 0, 1, 2]))), [])
            after = sum((operand() for _ in range(rng.choice([0, 1, 1, 1, 2, 2, 3]))), [])
            return before + [w + mod] + after
        # call-site modifiers: /s stack only, /f forward only, /N arity,
        # /v the bound value, /u the function with its arguments reversed
        if rng.random() < 0.22:
            w += "/" + rng.choice(["s", "f", "1", "2", "0", "1s", "2f", "1f", "2s", "v", "v", "v",
                                   "u", "u", "u", "uv", "uv", "su", "2u", "fuv", "sv", "1v"])
        return [w]
    if r < 0.78:
        return [rng.choice(LITS)]
    if r < 0.86:
        return [rng.choice(TYPES)]
    if r < 0.92:
        n = rng.choice(NAMES + ["inc"])
        r2 = rng.random()
        return [n + "/v"] if r2 < 0.2 else [n + "/u"] if r2 < 0.3 else [n + "/uv"] if r2 < 0.35 else [n]
    return [rng.choice(MARKS)]


def gen_value(rng, depth):
    """An item that is data: no markers, no bare words."""
    r = rng.random()
    if depth > 0 and r < 0.2:
        n = rng.randint(0, 2)
        if rng.random() < 0.5:
            return ["[q"] + sum((gen_value(rng, depth - 1) for _ in range(n)), []) + ["]"]
        out = ["{q"]
        for k in rng.sample(["a", "b", "c"], n):
            out += [k + ":"] + gen_value(rng, depth - 1)
        return out + ["}"]
    if r < 0.63:
        return [rng.choice(LITS[:8])]
    if r < 0.66:
        return [rng.choice(["1.5", "1.0", "0.0", "-0.0", "2.5"])]
    if r < 0.70:
        # a function is a value too — and one with an IDENTITY: the same
        # text written twice is two functions
        return ["fn(", "n", "Integer", "Integer", "[", "n", "]", ")"]
    return [rng.choice(TYPES[:7])]


def gen_spec(rng):
    """A function specification: `[q [q params ] [q returns ] [q body ] … ]`."""
    types = ["Integer", "Integer", "String", "Any", "Any", "Boolean", "List", "Map", "None", "Number", "Scalar",
             "Float", "Atom", "Function", "Scalar/String", "Node", "Nosuch", "integer"]
    # a name the program may have bound as a type, as a parameter's or a
    # return's type. Never an OPTIONAL one: the omitted parameter is given
    # its type's base value unasked, and where that is no member the
    # function calls itself without end (NUR420)
    # (`Options` and `Type` among them: a slot that takes a map, and one
    # that takes a type — a pair and a map of types included)
    named = types + USER_TYPES * 2 + ["Options", "Type"]
    out = ["[q"]
    for _ in range(rng.choice([1, 1, 1, 2])):
        params = []
        for name in rng.sample(["n", "m", "k"], rng.choice([0, 1, 1, 1, 2, 2, 3])):
            r = rng.random()
            if r < 0.08:
                # the PAIR `name: ITEM` — the reader's own form of a named
                # parameter, whose type may be more than a name. (Never an
                # optional one of a named type: NUR420.)
                params += [f"{name}:"] + rng.choice([
                    ["Integer"], [rng.choice(named)], ["[:", "Integer", "]"], ["{:", "Integer", "}"],
                    ["{q", "a:", "Integer", "}"], ["d(", "Integer", "None", ")"], ["d(", "Integer", "String", ")"],
                    ["5"], ["'a'"], ["p(", "notq", "Integer", ")"], ["p(", "gtq", "10", "Integer", ")"],
                    ["p(", "1", "2", ")"], ["p(", "boomq", "1", ")"], ["p(", "fnsig", "[q", "[q", "Integer", "]", "[q", "Integer", "]", "]", ")"],
                    ["[q", "Integer", "]"], ["p(", "d(", "Integer", "String", ")", ")"],
                    # a slot of a structural type: an options type (whose
                    # defaults the argument arrives with), a table type,
                    # the types under a bound
                    # an atom: a captured name, or a keyword
                    ["Atom/q"], ["kw/q"], ["Integer/q"],
                    ["Options"], ["Type"], ["p(", "makeq", "Options", "{q", "a:", "1", "b:", "'x'", "}", ")"],
                    ["p(", "tableq", "(", "recq", "[q", "{q", "a:", "Integer", "}", "]", ")", ")"],
                    ["p(", "ofq", "Type", "[q", "Map", "]", ")"]])
            elif r < 0.45:
                params.append(f"{name}:{rng.choice(named)}")
            elif r < 0.62:
                params.append(f"{name}?:{rng.choice(types)}")
            elif r < 0.68:
                params.append(f"{name}:{rng.choice(['Atom/q', 'kw/q', 'Integer/q', 'Any/q'])}")
            elif r < 0.76:
                params.append(rng.choice(named))
            elif r < 0.84:
                params.append(rng.choice(["7", "'a'", "0", "''"]))
            elif r < 0.88:
                params += [f"{name}:{rng.choice(types)}", "?"]
            elif r < 0.92:
                params += ["|", f"{name}:{rng.choice(types)}"]
            else:
                params += rng.choice([["nosuch"], ["none"], ["[q", "1", "]"], ["d(", "Integer", "String", ")"],
                                      ["{q", "x:", "Integer", "}"], ["[:", "Integer", "]"], ["?"], ["|"],
                                      ["Bad:Integer"], ["n:"], [":Integer"], ["{q", "}"], ["{:", "Integer", "}"],
                                      # an atom with no name: a capturing slot, a keyword slot
                                      ["Atom/q"], ["kw/q"], ["kw/q"], ["Any/q"]])
        returns = []
        for _ in range(rng.choice([0, 1, 1, 1, 1, 2])):
            returns += rng.choice([[rng.choice(named)], [rng.choice(types)], ["d(", "Integer", "String", ")"], ["7"],
                                   ["'a'"], ["r:Integer"], ["none"], ["[q", "1", "]"], ["[:", "Integer", "]"],
                                   ["{q", "a:", "Integer", "}"], ["d(", ")"], ["d(", "7", "'a'", ")"], ["x"],
                                   ["'Integer'"], ["'ok'"], ["'Nosuch'"], ["Bad:Integer"]])
        body = rng.choice(["n", "n", "addq n 1", "m", "[ n m ]", "", "7", "'a'", "n m", "argsq", "negq/s", "true",
                           "depthq", "k", "n 'a'", "[q 1 ]", "none", "{ a: n }", "def y n ; y", "sumq",
                           "5", "n k m", "ifq [q n ] [q ( addq n -1 ) sf/s ] [q 0 ]"])
        # (no body that calls `sf` unguarded: with an optional parameter it
        # recurses without end, which the kernel's elision makes cheap and
        # the model's nesting makes slow — the answer is a resource limit
        # either way)
        # a part that is not a list stands for the list of itself
        ps = ["[q"] + params + ["]"] if (len(params) != 1 or rng.random() < 0.85) else params
        rs = ["[q"] + returns + ["]"] if (len(returns) != 1 or rng.random() < 0.8) else returns
        out += ps + rs + ["[q"] + body.split() + ["]"]
    if rng.random() < 0.04:
        out = out[:-rng.randint(1, 3)]  # a specification cut short
        depth = sum(1 for t in out if t in ("[q", "[", "d(", "{q", "[:", "{:")) - sum(1 for t in out if t in ("]", ")", "}"))
        out += ["]"] * max(depth - 1, 0)
    return out + ["]"]


def _pred(inp, body):
    return f"( fnpredq ( fn [q [q {inp} ] [q Any ] [q {body} ] ] ) )"


TYPE_BODIES = {"Foo": ["d( Integer String )", "d( Integer String )", "d( 1 2 )", "d( Integer None )", "d( 'a' Boolean )",
                       "d( [: Integer ] String )", "d( )"],
               # an ENUMERATION: a union that keeps the order and the repeats
               # it was written with — unless it holds a list (NUR508)
               "En": ["( enumq [q red green ] )", "( enumq [q red green ] )", "( enumq [q 2 1 2 ] )", "( enumq [q 1 'a' ] )",
                      "( enumq [q c b a [q 9 ] ] )", "( enumq [q ] )", "( enumq [: Integer 2 1 ] )", "( enumq [q Integer String ] )"],
               "One": ["1", "1", "7", "'a'", "true", "none", "0"],
               "Lst": ["[: Integer ]", "[: Integer ]", "[q 1 2 ]", "[: String ]", "[q ]", "[: Foo ]", "[q Integer ]"],
               "Shp": ["{q a: Integer }", "{q a: 1 }", "{q }", "{: Integer }", "{q a: Integer b: String }"],
               "Al": ["Integer", "Integer", "String", "Foo", "One", "List", "Any", "None", "Pos", "Resource", "Entity"],
               # NEWTYPES: `refineq Base` mints an anonymous nominal subtype,
               # and the name it is bound to names it. `Q` is one over `Pos`
               # — or over another base, or an alias of it
               "Pos": ["( refineq Integer )", "( refineq Integer )", "( refineq Integer )", "( refineq String )",
                       "( refineq Boolean )", "( refineq Number )", "( refineq One )", "( refineq Any )",
                       "( refineq Float )", "( refineq Scalar )", "( refineq Resource )", "( refineq Entity )"],
               "Q": ["( refineq Pos )", "( refineq Pos )", "( refineq Integer )", "Pos", "( refineq List )"],
               # a COMPLEMENT: `notq T` is the kernel's `tnot`
               "Neg": ["( notq Integer )", "( notq Integer )", "( notq 5 )", "( notq String )",
                       "( notq d( Integer String ) )", "( notq One )", "( notq Foo )", "( notq Pos )",
                       "( notq [: Integer ] )", "( notq None )"],
               # a BOUNDED SCALAR: `gtq b T` (and `gteq`, `ltq`, `lteq`) is the
               # kernel's dependent signature, `betweenq lo hi T` its `between`
               "Big": ["( gtq 10 Integer )", "( gtq 10 Integer )", "( gtq 10 Integer )", "( ltq 20 Integer )",
                       "( betweenq 1 5 Integer )", "( gteq 'm' String )", "( gtq 0 Pos )", "( lteq 5 Number )",
                       "( gtq true Boolean )", "( betweenq 5 1 Integer )", "( notq ( gtq 10 Integer ) )",
                       "( betweenq 1 5 Number )",
                       # over a Float: membership is the total order's (NUR512)
                       "( gtq 1.5 Float )", "( gteq 0.0 Float )", "( ltq 0.0 Float )", "( betweenq -0.0 2.5 Float )",
                       "( gtq ( makeq Float 'nan' ) Float )", "( lteq ( makeq Float 'inf' ) Float )"],
               # a DECLARED PREDICATE: `fnpredq f` is the mark `fnpred` puts on
               # the function it builds. The bodies are fixed, and none names
               # its own type: a predicate that asks itself does not end
               "Pr": [_pred("n:Integer", "unifyq n ( gtq 0 Integer )"), _pred("n:Integer", "unifyq n ( gtq 0 Integer )"),
                      _pred("n:Integer", "unifyq n ( gtq 0 Integer )"),
                      _pred("n:Integer", "ifq [q unifyq n ( gtq 0 Integer ) ] [q n ] [q none ]"),
                      _pred("n:Integer", "addq n 1"), _pred("n:Any", "unifyq n 5"), _pred("b:Boolean", "b"),
                      _pred("n:Integer", "boomq 1"), _pred("n:Integer", "n n"), _pred("n:Integer", ""),
                      _pred("n:Integer", "none"), _pred("n:Integer", "true"), _pred("Integer", "true"),
                      _pred("n:Any", "ifq [q unifyq n 5 ] [q n ] [q none ]"), _pred("xs:List", "xs"),
                      _pred("n:Scalar", "unifyq n 5"), _pred("n:String", "unifyq n 'a'"),
                      "( fnpredq ( fn [q [q n:Integer ] [q Any ] [q unifyq n ( gtq 0 Integer ) ] [q s:String ] "
                      "[q Any ] [q unifyq s 'a' ] ] ) )",
                      "( fnpredq ( fn [q [q a:Integer b:Integer ] [q Any ] [q true ] ] ) )",
                      "( fn [q [q n:Integer ] [q Any ] [q true ] ] )"],
               # a FUNCTION SHAPE: `fnsig` reads input/output pairs
               "Sg": ["( fnsig [q [q Integer ] [q Integer ] ] )", "( fnsig [q [q Integer ] [q Integer ] ] )",
                      "( fnsig [q [q Integer ] [q Integer ] ] )", "( fnsig [q [q Number ] [q Integer ] ] )",
                      "( fnsig [q [q Integer ] [q Number ] ] )", "( fnsig [q [q Any ] [q Any ] ] )",
                      "( fnsig [q [q String ] [q String ] ] )", "( fnsig [q [q Integer Integer ] [q Integer ] ] )",
                      "( fnsig [q [q ] [q Any ] ] )", "( fnsig [q [q n?:Integer ] [q Integer ] ] )",
                      "( fnsig [q [q Integer ] [q Integer ] [q String ] [q String ] ] )",
                      "( fnsig [q [q Pos ] [q Pos ] ] )", "( fnsig [q [q Integer ] ] )",
                      # a parameter that carries a PATTERN
                      "( fnsig [q [q 5 ] [q Integer ] ] )", "( fnsig [q [q {q a: Integer } ] [q Integer ] ] )",
                      "( fnsig [q [q {: Number } ] [q Integer ] ] )"],
               # a RECORD TYPE: `recq` reads a list of field maps
               "Rc": ["( recq [q {q a: Integer b: String } ] )", "( recq [q {q a: Integer b: String } ] )",
                      "( recq [q {q a: Integer } ] )", "( recq [q {q a: Number } {q b: Boolean } ] )",
                      "( recq [q {q a: d( Integer None ) b: String } ] )", "( recq [q {q a: 5 } ] )",
                      "( recq [q {q a: Any } ] )", "( recq [q {q } ] )", "( recq [q {q a: Atom b: String } ] )",
                      "( recq [q {q a: {q x: Integer } } ] )", "( recq [q {q a: [: Integer ] } ] )"],
               # an OPTIONS TYPE: `makeq Options` builds one from a map
               "Op": ["( makeq Options {q a: 1 b: Integer } )", "( makeq Options {q a: 1 b: Integer } )",
                      "( makeq Options {q a: 1 } )", "( makeq Options {q a: Integer } )",
                      "( makeq Options {q a: 'd' b: true } )", "( makeq Options {q } )",
                      "( makeq Options {q a: d( Integer None ) b: String } )", "( makeq Options {q a: d( 1 2 ) } )",
                      "( makeq Options {q a: [: Integer ] } )", "( makeq Options {q a: Any b: None } )",
                      "( makeq Options {q a: {q x: 1 } } )"],
               # a CLASS: `classq` reads a map of fields; and one that
               # EXTENDS it (`Sb` is defined after `Cl`)
               "Cl": ["( classq {q a: Integer b: 'dflt' } )", "( classq {q a: Integer b: 'dflt' } )",
                      "( classq {q a: Integer } )", "( classq {q a: 1 } )", "( classq {q } )",
                      "( classq {q a: d( Integer String ) } )", "( classq {q a: [: Integer ] } )",
                      "( classq {q a: Pos } )", "( classq {q a: String b: Boolean } )", "( classq {q a: Any } )",
                      "( classq {q a: d( Integer None ) } )", "( classq {q a: {q x: 1 } } )"],
               "Sb": ["( subq {q c: Boolean } Cl )", "( subq {q c: Boolean } Cl )", "( subq {q a: 5 } Cl )",
                      "( subq {q a: String } Cl )", "( subq {q } Cl )", "( subq {q c: 1 } Cl )",
                      "( subq {q a: 1 } Integer )", "( subq {q c: Cl } Cl )", "( subq {q a: Integer } Cl )"],
               # a TABLE TYPE: `tableq` reads a record type (`Tb` is defined
               # after `Rc`)
               "Tb": ["( tableq Rc )", "( tableq Rc )", "( tableq ( recq [q {q a: Integer b: String } ] ) )",
                      "( tableq ( recq [q {q a: Integer } ] ) )", "( tableq ( recq [q {q a: Number } {q b: String } ] ) )",
                      "( tableq ( recq [q {q a: d( Integer None ) b: String } ] ) )", "( tableq 5 )", "( tableq Op )",
                      "( tableq ( recq [q {q a: Pos } ] ) )", "( tableq ( recq [q {q a: Any } ] ) )"],
               # a record, an options and a table type whose fields are those
               # of `Rc`, `Op` and `Tb` in ANOTHER ORDER: equal to them, and
               # no meet with them
               "Rr": ["( recq [q {q b: String a: Integer } ] )", "( recq [q {q b: String a: Integer } ] )",
                      "( recq [q {q b: String } {q a: Integer } ] )", "( makeq Options {q b: Integer a: 1 } )",
                      "( tableq ( recq [q {q b: String a: Integer } ] ) )",
                      "( tableq ( recq [q {q b: String a: Integer } ] ) )"],
               # a SURFACE: `surfq` reads a map of operation shapes
               "Sf": ["( surfq {q area: [q [q Self ] [q Integer ] ] } )", "( surfq {q area: [q [q Self ] [q Integer ] ] } )",
                      "( surfq {q area: [q [q Self ] [q Integer ] ] } )", "( surfq {q area: [q [q Self ] [q Any ] ] } )",
                      "( surfq {q area: [q [q Self ] [q Integer ] ] scale: [q [q Self Integer ] [q Self ] ] } )",
                      "( surfq {q } )", "( surfq 5 )"],
               # GENERIC SCHEMAS: type parameters, then the constructor that
               # takes them — of a class, and of a record
               "Gb": ["( genq [q T ] classq {q value: T } )", "( genq [q T ] classq {q value: T } )",
                      "( genq [q T ] classq {q value: T } )", "( genq [q T U ] classq {q a: T b: U } )",
                      "( genq [q T ] classq {q value: [: T ] } )", "( genq [q T ] classq {q value: T n: 1 } )",
                      "( genq [q t ] classq {q value: Integer } )"],
               "Gr": ["( genq [q A B ] recq [q {q fst: A } {q snd: B } ] )",
                      "( genq [q A B ] recq [q {q fst: A } {q snd: B } ] )", "( genq [q T ] recq [q {q a: T } ] )",
                      "( genq [q T ] recq [q {q a: d( T None ) } ] )", "( genq [q T ] recq [q {q a: {q x: T } } ] )",
                      "( genq [q T ] recq [q {q a: {: T } } ] )", "( genq [q T T ] recq [q {q a: T } ] )"],
               # parameters with a BOUND: an entry in parentheses, run with
               # its parameter's name bound — a builtin, a type a program
               # defined, a union written in place, an earlier parameter
               "Ge": ["( genq [q p( T extendsq Integer ) ] classq {q value: T } )",
                      "( genq [q p( T extendsq Integer ) ] classq {q value: T } )",
                      "( genq [q p( T extendsq Integer ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T extendsq Foo ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T extendsq Cl ) ] classq {q value: T } )",
                      "( genq [q p( T extendsq Sf ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T extendsq Pr ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T extendsq Big ) ] recq [q {q a: [: T ] } ] )",
                      "( genq [q p( T extendsq d( Integer String ) ) U ] recq [q {q a: T } {q b: U } ] )",
                      "( genq [q p( T extendsq Integer ) p( U extendsq T ) ] recq [q {q a: T } {q b: U } ] )",
                      "( genq [q T p( U extendsq T ) ] recq [q {q a: T } {q b: U } ] )",
                      "( genq [q p( T extendsq 5 ) ] recq [q {q a: T } ] )",
                      # a bound that holds its OWN parameter, inside a
                      # container
                      "( genq [q p( T extendsq [: T ] ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T extendsq {: T } ) ] classq {q value: T } )",
                      "( genq [q p( T extendsq [: d( T Integer ) ] ) ] recq [q {q a: T } ] )",
                      # and one that comes back to it with nothing in
                      # between, or is a type under it: refused where it is
                      # declared (`bound_cycle`), so the name stays unbound
                      "( genq [q p( T extendsq T ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T extendsq d( T Integer ) ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T extendsq d( ( refineq T ) ) ) ] classq {q value: T } )",
                      "( genq [q p( T extendsq d( [: T ] Integer ) ) ] recq [q {q a: T } ] )"],
               # and with a DEFAULT: alone, after a bound, naming an earlier
               # parameter; `(T)` is the bare parameter
               "Gd": ["( genq [q p( T defaultq Integer ) ] classq {q value: T } )",
                      "( genq [q p( T defaultq Integer ) ] classq {q value: T } )",
                      "( genq [q p( T defaultq Integer ) p( U defaultq T ) ] recq [q {q a: T } {q b: U } ] )",
                      "( genq [q p( T extendsq Integer defaultq 5 ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T extendsq Integer defaultq String ) ] recq [q {q a: T } ] )",
                      "( genq [q T p( U defaultq Cl ) ] recq [q {q a: T } {q b: U } ] )",
                      "( genq [q p( T defaultq 'a' ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T ) ] recq [q {q a: T } ] )",
                      "( genq [q p( T 5 ) ] recq [q {q a: T } ] )"],
               # a schema that NAMES ITSELF: `Self of [...]` with its own
               # arguments, with others, `Self` bare. (NEVER with an
               # argument that GROWS — `Self of [[:T]]` — which the kernel
               # instantiates for ever: NUR474.)
               "Gs": ["( genq [q T ] classq { value: T next: p( ofq Self [q T ] ) } )",
                      "( genq [q T ] classq { value: T next: p( ofq Self [q T ] ) } )",
                      "( genq [q T ] recq [ { value: T next: p( ofq Self [q T ] ) } ] )",
                      "( genq [q T ] classq {q value: T next: Self } )",
                      "( genq [q T ] recq [ { a: T b: p( ofq Self [q String ] ) } ] )",
                      "( genq [q T U ] recq [ { a: T b: p( ofq Self [q U T ] ) } ] )",
                      "( genq [q T ] recq [ { a: p( ofq Self [q T T ] ) } ] )"],
               # and one whose body holds a DEFERRED instantiation of
               # another schema
               "Gw": ["( genq [q T ] recq [ { a: p( ofq Gb [q T ] ) } ] )",
                      "( genq [q T ] recq [ { a: p( ofq Gb [q T ] ) } ] )",
                      "( genq [q T ] recq [ { a: p( ofq Ge [q T ] ) b: T } ] )",
                      "( genq [q T ] classq { inner: p( ofq Gr [q T T ] ) } )",
                      "( genq [q T ] recq [ { a: p( ofq Gd [q ] ) b: T } ] )",
                      "( genq [q T ] recq [ { a: p( ofq Gs [q T ] ) } ] )",
                      "( genq [q T ] recq [ { a: p( ofq Gb [q p( ofq Gb [q T ] ) ] ) } ] )"],
               # a schema of a FUNCTION SHAPE, and a function shape as a
               # field of one
               "Gf": ["( genq [q T ] fnsig [q [q T ] [q T ] ] )", "( genq [q T ] fnsig [q [q T ] [q T ] ] )",
                      "( genq [q T U ] fnsig [q [q T ] [q U ] ] )", "( genq [q T ] fnsig [q [q x:T ] [q Integer ] ] )",
                      "( genq [q T ] fnsig [q [q Integer ] [q T ] ] )", "( genq [q T ] fnsig [q [q Self ] [q T ] ] )",
                      "( genq [q T ] fnsig [q [q {q a: T } ] [q T ] ] )",
                      "( genq [q p( T extendsq Integer ) ] fnsig [q [q T ] [q T ] ] )",
                      "( genq [q T ] recq [ { f: p( fnsig [q [q T ] [q T ] ] ) v: T } ] )",
                      "( genq [q T ] fnsig [q [q T ] ] )"]}


# Bodies the installer, or the constructor inside them, refuses — always, or
# with most of the bodies the names they depend on take.
REFUSED_BODIES = {
    "( fn [q [q n:Integer ] [q Any ] [q true ] ] )", "( fnsig [q [q Integer ] ] )",
    "( subq {q a: 1 } Integer )", "( subq {q a: String } Cl )", "( subq {q a: 5 } Cl )", "( subq {q a: Integer } Cl )",
    "( tableq 5 )", "( tableq Op )", "( surfq 5 )", "( surfq {q } )",
    "( genq [q t ] classq {q value: Integer } )", "( genq [q T T ] recq [q {q a: T } ] )",
    "( genq [q p( T extendsq 5 ) ] recq [q {q a: T } ] )", "( genq [q p( T 5 ) ] recq [q {q a: T } ] )",
    "( genq [q T ] fnsig [q [q T ] ] )",
}


def type_uses(rng):
    """USES of the types a program defined: the two sides of a unification,
    an argument at a slot of the type, a return declared as it, the type
    where a value is expected."""
    ops = USER_TYPES * 2 + ["Integer", "String", "Any", "None", "List", "Map", "Boolean", "Scalar", "Number",
                            "1", "2", "7", "0", "'a'", "true", "none", "[q 1 2 ]", "[q ]", "[q 'a' ]", "[q 1 'a' ]",
                            "{q a: 1 }", "{q a: 'x' }", "{q a: 1 b: 'y' }", "{q }", "[: Integer ]", "[: String ]",
                            "d( Integer String )", "d( 1 2 )", "d( String Boolean )", "[ addq 1 2 ]",
                            "{ a: p( addq 0 1 ) }", "[: Foo ]", "[: One 1 ]", "d( Foo Boolean )", "{ a: One }",
                            "[q Foo ]", "[q One ]", "( negq -1 )", "[: Al ]", "d( Al Boolean )", "{: One }",
                            "[: Lst ]", "{: Foo a: 1 }",
                            # values TAGGED with a newtype, and shapes over one
                            "( tagq Pos 5 )", "( tagq Pos 5 )", "( tagq Pos 7 )", "( tagq Q 5 )", "( tagq Pos 'a' )",
                            "( tagq Pos true )", "( tagq Al 5 )", "( tagq One 1 )", "( tagq Foo 5 )", "[: Pos ]",
                            "{: Pos }", "d( Pos String )", "[ ( tagq Pos 5 ) ]", "[q 5 ]", "[q 7 5 ]", "( refineq Pos )",
                            # complements, written in place and by name
                            "( notq Integer )", "( notq Integer )", "( notq String )", "( notq 5 )", "( notq Any )",
                            "( notq Never )", "( notq None )", "( notq d( Integer String ) )", "( notq ( notq Integer ) )",
                            "( notq Foo )", "( notq One )", "( notq Pos )", "( notq Neg )", "( notq [: Integer ] )",
                            "( notq [q 1 2 ] )", "Never", "true", "5", "'a'",
                            # bounded scalars, written in place and by name
                            "( gtq 10 Integer )", "( gtq 10 Integer )", "( gtq 5 Integer )", "( ltq 20 Integer )",
                            "( gteq 7 Integer )", "( lteq 7 Integer )", "( betweenq 1 5 Integer )",
                            "( betweenq 6 20 Integer )", "( gtq 'a' String )", "( notq ( gtq 10 Integer ) )",
                            "( notq Big )", "( gtq 12 Big )", "( ltq 5 Big )", "[: Big ]", "d( Big String )", "11", "15",
                            "( tagq Big 11 )", "( gtq 1 Number )", "( betweenq 1 5 Number )", "( refineq Big )",
                            "[q 11 15 ]", "d( 5 15 )", "( gtq ( gtq 10 Integer ) Integer )",
                            # a declared predicate: its type, a value bound under
                            # it, and shapes over it
                            "Pr", "Pr", "( tagq Pr 5 )", "( tagq Pr 0 )", "( tagq Pr 'a' )", "[: Pr ]", "{: Pr }",
                            "d( Pr String )", "d( Pr 0 )", "( notq Pr )", "-3", "0", "[q 5 0 ]", "{q a: 5 }",
                            "( refineq Pr )", "[q Pr ]",
                            # a function shape, the functions put to it, and
                            # shapes over it
                            "Sg", "Sg", "( negq/v )", "( negq/v )", "( addq/v )", "( dupq/v )",
                            "( fn [q [q n:Integer ] [q Integer ] [q n ] ] )",
                            "( fn [q [q n:Number ] [q Integer ] [q 1 ] ] )",
                            "( fn [q [q n:Integer ] [q Any ] [q n ] ] )", "( fn [q [q s:String ] [q String ] [q s ] ] )",
                            "( fnsig [q [q Integer ] [q Integer ] ] )", "( fnsig [q [q Any ] [q Any ] ] )",
                            "[: Sg ]", "d( Sg Integer )", "( notq Sg )", "( tagq Sg ( negq/v ) )", "Function",
                            "FunctionSignature", "Type", "Scalar", "[ negq/v ]",
                            # functions and shapes whose parameter carries a
                            # pattern: a literal, a map, a typed map
                            "( fn [q [q 5 ] [q Integer ] [q 1 ] ] )", "( fn [q [q 6 ] [q Integer ] [q 1 ] ] )",
                            "( fn [q [q {q a: Integer } ] [q Integer ] [q 1 ] ] )",
                            "( fn [q [q {: Integer } ] [q Integer ] [q 1 ] ] )",
                            "( fnsig [q [q 5 ] [q Integer ] ] )", "( fnsig [q [q {q a: 5 } ] [q Integer ] ] )",
                            "( fnsig [q [q {: Number } ] [q Integer ] ] )", "( fnsig [q [q Map ] [q Integer ] ] )",
                            "( fnsig [q [q {: d( Integer String ) } ] [q Integer ] ] )",
                            # a union of functions, which a shape meets
                            # alternative by alternative; and a `/q` parameter
                            "d( fn( n Integer Integer [ n ] ) fn( n Integer Integer [ 1 ] ) )",
                            "d( fn( n Integer Integer [ n ] ) fn( s String String [ s ] ) )",
                            "d( fn( n Number Integer [ 1 ] ) 5 )", "( fnsig [q [q n:Atom/q ] [q Atom ] ] )",
                            "( fnsig [q [q n:kw/q m?:Integer ] [q Integer ] ] )",
                            "( fn [q [q n:Atom/q ] [q Atom ] [q n ] ] )",
                            # a record type, its instances, and `make`
                            "Rc", "Rc", "( recq [q {q a: Integer b: String } ] )", "( recq [q {q a: Number b: String } ] )",
                            "{q a: 5 b: 'x' }", "{q b: 'x' a: 5 }", "{q a: 5 }", "{q a: 5 b: 'x' c: 1 }", "[q 5 'x' ]",
                            "[q {q a: 5 } {q b: 'x' } ]", "{q a: '7' b: 9 }", "{q a: none b: 'x' }", "{q a: true }",
                            "( makeq Rc {q a: 5 b: 'x' } )", "( makeq Rc [q 5 'x' ] )", "( makeq Integer '42' )",
                            "( makeq String 42 )", "( makeq Boolean 0 )", "'42'", "'-7'", "'1.5'", "'abc'", "''",
                            # an options type, and the maps put to it
                            "Op", "Op", "( makeq Options {q a: 1 b: Integer } )", "( makeq Options {q b: Integer a: 2 } )",
                            "{q b: 2 }", "{q a: 5 b: 2 }", "{q }", "{q a: 'x' }", "{q a: none }", "{q b: 2 c: 3 }",
                            "{q a: {q y: 2 } }", "{q a: [q 1 ] }", "[: Op ]", "{: Op }", "d( Op String )", "( notq Op )",
                            # a class, a class that extends it, and their
                            # instances
                            "Cl", "Cl", "Sb", "Sb", "( makeq Cl {q a: 5 } )", "( makeq Cl {q a: 5 } )",
                            "( makeq Cl {q a: 5 b: 'x' } )", "( makeq Cl {q } )", "( makeq Cl {q a: 'x' } )",
                            "( makeq Sb {q a: 5 c: true } )", "( makeq Sb {q a: 5 c: true } )", "( makeq Sb {q } )",
                            "( makeq Sb {q a: 5 } )", "( classq {q a: Integer } )", "[: Cl ]", "{: Cl }", "[: Sb ]",
                            "d( Cl String )", "d( Cl Sb )", "( notq Cl )", "( notq Sb )", "Class", "Ideal",
                            "[ ( makeq Cl {q a: 5 } ) ]", "{ a: ( makeq Cl {q a: 5 } ) }", "( refineq Cl )",
                            "( tagq Cl ( makeq Cl {q a: 5 } ) )", "( tagq Cl ( makeq Sb {q a: 5 c: true } ) )",
                            "( tagq Sb ( makeq Cl {q a: 5 } ) )", "( recq [q {q a: Cl } ] )",
                            "( makeq Options {q a: Cl } )",
                            # a table type, the rows put to it, and the
                            # tables made of them
                            "Tb", "Tb", "Tb", "( tableq Rc )", "( tableq ( recq [q {q a: Integer b: String } ] ) )",
                            "( tableq ( recq [q {q a: Number } {q b: String } ] ) )", "[q [q 5 'x' ] ]",
                            "[q [q 5 'x' ] [q 7 'y' ] ]", "[q [q {q a: 5 } {q b: 'x' } ] ]", "[q [q 5 ] ]", "[q [q ] ]",
                            "[q [q 'x' 5 ] ]", "[q [q {q a: 5 } ] ]", "[q {q a: 5 b: 'x' } ]", "[: Tb ]", "{: Tb }",
                            "d( Tb String )", "( notq Tb )", "Table", "( makeq Tb [q [q 5 'x' ] ] )",
                            "( makeq Tb [q ] )", "( makeq Tb [q [q 5 ] ] )", "( tagq Tb [q [q 5 'x' ] ] )",
                            "( recq [q {q a: Tb } ] )", "( refineq Tb )", "[: Integer [q 5 'x' ] ]",
                            # a typed list as a row and as a record's values;
                            # types of the same fields in another order
                            "[q [: Any 5 'x' ] ]", "[: Any [: Any 5 'x' ] ]", "[: Any 5 'x' ]", "[: Integer 5 'x' ]",
                            "Rr", "Rr", "d( Rc Rr )", "d( Rr Rc )", "d( Tb Rr )", "d( Rr Tb )", "d( Op Rr )",
                            "d( Rc Rr Integer )", "( makeq Rr [q 'x' 5 ] )", "( makeq Rr [q [q 'x' 5 ] ] )",
                            # a surface, and what is put to it
                            "Sf", "Sf", "Sf", "[: Sf ]", "d( Sf Integer )", "d( Sf Cl )", "( notq Sf )", "( refineq Sf )",
                            "Surface", "( surfq {q area: [q [q Self ] [q Integer ] ] } )",
                            "( tagq Sf ( makeq Cl {q a: 5 } ) )", "( makeq Sb {q a: 5 c: true } )",
                            # generic schemas, their instantiations, and the
                            # instances made of those
                            "Gb", "Gb", "Gr", "( ofq Gb [q Integer ] )", "( ofq Gb [q Integer ] )", "( ofq Gb [q String ] )",
                            "( ofq Gr [q Integer String ] )", "( ofq Gr [q Integer ] )", "( ofq Gb [q Cl ] )",
                            "( ofq Gb [q Foo ] )", "( ofq Gb [q 5 ] )", "( ofq Gb [q Integer String ] )",
                            "( makeq ( ofq Gb [q Integer ] ) {q value: 5 } )", "( makeq ( ofq Gb [q Integer ] ) {q value: 5 } )",
                            "( makeq ( ofq Gb [q String ] ) {q value: 'a' } )", "( makeq ( ofq Gr [q Integer String ] ) [q 5 'x' ] )",
                            "[: Gb ]", "d( Gb Integer )", "( notq Gb )", "( refineq Gb )", "( refineq Gr )",
                            "( tagq ( ofq Gb [q String ] ) ( makeq ( ofq Gb [q Integer ] ) {q value: 5 } ) )",
                            "( ofq Integer [q Integer ] )", "{q value: 5 }",
                            # schemas whose parameters have a bound or a
                            # default: within the bound and outside it, an
                            # argument left to its default
                            "Ge", "Gd", "( ofq Ge [q Integer ] )", "( ofq Ge [q Integer ] )", "( ofq Ge [q String ] )",
                            "( ofq Ge [q Any ] )", "( ofq Ge [q Cl ] )", "( ofq Ge [q Sb ] )", "( ofq Ge [q Pos ] )",
                            "( ofq Ge [q Foo ] )", "( ofq Ge [q 5 ] )", "( ofq Ge [q 20 ] )", "( ofq Ge [q None ] )",
                            "( ofq Ge [q Integer Integer ] )", "( ofq Ge [q Integer String ] )", "( ofq Ge [q ] )",
                            "( ofq Gd [q ] )", "( ofq Gd [q ] )", "( ofq Gd [q String ] )", "( ofq Gd [q Integer Boolean ] )",
                            "( ofq Gd [q Integer ] )", "( makeq ( ofq Gd [q ] ) {q value: 5 } )",
                            "( makeq ( ofq Ge [q Integer ] ) {q value: 5 } )", "( makeq ( ofq Ge [q Any ] ) {q value: 'x' } )",
                            "( refineq Ge )", "[: Gd ]",
                            # deferred instantiations, and schemas that
                            # hold them
                            "Gs", "Gw", "( ofq Gs [q Integer ] )", "( ofq Gs [q Integer ] )", "( ofq Gs [q String ] )",
                            "( ofq Gs [q Integer String ] )", "( ofq Gw [q Integer ] )", "( ofq Gw [q Integer ] )",
                            "( ofq Gw [q String ] )", "( ofq Gw [q Cl ] )", "( ofq Gw [q 5 ] )", "( ofq Self [q Integer ] )",
                            "( ofq Self [q Integer ] )", "( ofq Gb [q Self ] )", "( ofq Gb [q ( ofq Self [q Integer ] ) ] )",
                            "( makeq ( ofq Gs [q Integer ] ) {q value: 1 } )", "( makeq ( ofq Gs [q Integer ] ) {q value: 1 } )",
                            "( makeq ( ofq Gw [q Integer ] ) {q a: 5 } )", "( refineq Gs )", "[: ( ofq Self [q Integer ] ) ]",
                            # a schema where a type is wanted: its arguments
                            # INFERRED from the value — `make`, and the typed
                            # bind
                            "( makeq Gb {q value: 5 } )", "( makeq Gb {q value: 5 } )", "( makeq Gb {q value: 'a' } )",
                            "( makeq Gb {q value: '' } )", "( makeq Gb {q value: [q 1 'a' ] } )", "( makeq Gb {q a: 1 b: 'x' } )",
                            "( makeq Gb {q value: Integer } )", "( makeq Gb {q } )", "( makeq Gb [q 5 ] )",
                            "( makeq Gr {q fst: 1 snd: 'x' } )", "( makeq Gr {q a: 1 } )", "( makeq Gr [q 1 'x' ] )",
                            "( makeq Ge {q value: 5 } )", "( makeq Ge {q value: 'a' } )", "( makeq Ge {q a: 5 b: 'x' } )",
                            "( makeq Gd {q value: 5 } )", "( makeq Gd {q } )", "( makeq Gd {q a: 5 } )",
                            "( makeq Gs {q value: 1 } )", "( makeq Gw {q a: 5 b: 1 } )",
                            "( tagq Gb {q value: 5 } )", "( tagq Gb {q value: 5 } )", "( tagq Gr {q fst: 1 snd: 2 } )",
                            "( tagq Gb ( makeq ( ofq Gb [q Integer ] ) {q value: 5 } ) )", "( tagq Ge {q value: 'a' } )",
                            "( tagq Gd {q } )",
                            # `Type of [B]`: the types under a bound — the
                            # bound a builtin, a name, an evaluated type
                            "( ofq Type [q Integer ] )", "( ofq Type [q Integer ] )", "( ofq Type [q Any ] )",
                            "( ofq Type [q String ] )", "( ofq Type [q Pos ] )", "( ofq Type [q Foo ] )", "( ofq Type [q Cl ] )",
                            "( ofq Type [ Foo ] )", "( ofq Type [ Cl ] )", "( ofq Type [ Big ] )", "( ofq Type [ Pos ] )",
                            "( ofq Type [ Sf ] )", "( ofq Type [ Gb ] )", "( ofq Type [q Integer String ] )", "( ofq Type [q 5 ] )",
                            "[: ( ofq Type [q Integer ] ) ]", "d( ( ofq Type [q Integer ] ) 5 )",
                            # a schema of a function shape: instantiated, and
                            # a function put to the instantiation
                            "Gf", "Gf", "( ofq Gf [q Integer ] )", "( ofq Gf [q Integer ] )", "( ofq Gf [q String ] )",
                            "( ofq Gf [q Integer String ] )", "( ofq Gf [q Pos ] )", "( ofq Gf [q Foo ] )", "( ofq Gf [q Cl ] )",
                            "( ofq Gf [q 5 ] )", "( ofq Gf [q d( Integer String ) ] )", "( ofq Gf [q ] )", "( refineq Gf )",
                            "( fn [q [q n:Integer ] [q Integer ] [q n ] ] )"]
    uses = []
    for _ in range(rng.randint(1, 3)):
        a, b, t = rng.choice(ops).split(), rng.choice(ops).split(), rng.choice(USER_TYPES)
        t2 = rng.choice(USER_TYPES + ["Integer", "Any", "String", "List", "Scalar"])
        body = rng.choice(["n", "'in'", "addq n 1", "[ n ]", "argsq", "n n"])
        uses.append(rng.choice([
            ["unifyq"] + a + b, ["meetq"] + a + b, ["meetq"] + a + b,
            ["tyq"] + a, ["addq"] + a + ["1"], ["negq"] + a, ["bothq", "0"] + a, ["dupq"] + a, a,
            [";", "def", "tf", "(", "fn", "[q", "[q", f"n:{t}", "]", "[q", "Any", "]", "[q"] + body.split() + ["]", "]", ")", ";",
             "tf"] + a,
            [";", "def", "tf", "(", "fn", "[q", "[q", f"n:{t}", "]", "[q", "Any", "]", "[q", "'one'", "]",
             "[q", f"n:{t2}", "]", "[q", "Any", "]", "[q", "'two'", "]", "]", ")", ";", "tf"] + a,
            [";", "def", "tf", "(", "fn", "[q", "[q", "n:Any", "]", "[q", t, "]", "[q", "n", "]", "]", ")", ";", "tf"] + a,
            [";", "def", "tf", "(", "fn", "[q", "[q", f"n:{t}", "]", "[q", "Any", "]", "[q", "n", "]", "]", ")", ";"] + a + ["tf"],
            [";", "def", "tf", "(", "fn", "[q", "[q", f"n:{t}", f"m:{t2}", "]", "[q", "Any", "]", "[q", "n", "m", "]", "]", ")", ";",
             "tf"] + a + b,
            [";", "def", "tf", "(", "fn", "[q", "[q", f"n:{t}", "]", "[q", "Any", "]", "[q", "n", "]", "]", ")", ";",
             "undef", t, ";", "tf"] + a + ["tf/v"],
            ["undef", t, ";", "typeq", t] + b + [";"] + a,
            # a typed container over the type's name, as a parameter's and as
            # a return's declaration; a VALUE that holds the type, as a
            # return's; and an argument that rebinds a type an earlier or a
            # later argument's shape names
            [";", "def", "tf", "(", "fn", "[q", "[q"] + rng.choice([["{:", t, "}"], ["[:", t, "]"]]) + ["]",
             "[q", "Any", "]", "[q", "9", "]", "]", ")", ";", "tf"] + a,
            [";", "def", "tf", "(", "fn", "[q", "[q", "n:Any", "]", "[q"] + rng.choice([["[:", t, "]"], ["{:", t, "}"]])
            + ["]", "[q", "n", "]", "]", ")", ";", "tf"] + a,
            [";", "def", "x", t, ";", "def", "tf", "(", "fn", "[q", "[q", "n:Any", "]", "[q", "x", "]", "[q", "n", "]",
             "]", ")", ";", "tf"] + a + ["tf/v"],
            [";", "def", "tf", "(", "fn", "[q", "[q", "n:Any", "m:Any", "]", "[q", "Any", "]", "[q", "n", "m", "]", "]",
             ")", ";", "tf"] + rng.choice([["[:", t, "]", "[", "typeq", t] + b + ["]"],
                                           ["[", "typeq", t] + b + ["]", "[:", t, "]"]]),
            # a MAP PATTERN whose field names the type: in a function, put
            # to a value; and in a shape, where the dump prints what the
            # reader holds
            [";", "def", "tf", "(", "fn", "[q", "[q"]
            + rng.choice([["{q", "a:", t, "}"], ["{q", "a:", "{q", "b:", t, "}", "}"], ["{q", "a:", t, "b:", t2, "}"],
                          ["{q", "a:", "[q", t, "]", "}"]])
            + ["]", "[q", "Any", "]", "[q", "9", "]", "]", ")", ";", "tf"] + a,
            ["fnsig", "[q", "[q"]
            + rng.choice([["{q", "a:", t, "}"], ["{:", t, "}"], [t], ["{q", "a:", "{q", "b:", t, "}", "c:", "zed", "}"],
                          ["[:", t, "]"]])
            + ["]", "[q", t2, "]", "]"],
            ["unifyq", "(", "fn", "[q", "[q", "{q", "a:", t, "}", "]", "[q", "Integer", "]", "[q", "1", "]", "]", ")",
             "(", "fnsig", "[q", "[q"] + rng.choice([["{q", "a:", t2, "}"], ["Map"], ["{q", "a:", "5", "}"]])
            + ["]", "[q", "Integer", "]", "]", ")"],
            # `make`: over the type, over a builtin, the arguments either
            # way round; and a record with a field of the type
            ["makeq", t] + a, ["makeq"] + a + b, ["makeq", t2] + a,
            # `make` as the word has it: the three-operand form with an
            # options map, the options before the source, a Node target,
            # and the operands in another order
            ["makeq", t] + a + rng.choice([["{q", "}"], ["{q", "base:", "true", "}"], ["{q", "base:", "true", "}"],
                                           ["{q", "base:", "false", "}"], ["5"], ["[q", "]"]]),
            ["makeq", t, "{q", "}"] + a, ["makeq"] + a + [t, "{q", "base:", "true", "}"],
            ["makeq", rng.choice(["Map", "List", "Node", "Xml", "Any", "None", "Resource"])] + a
            + rng.choice([[], [], ["{q", "}"]]),
            ["makeq", t, t2, "{q", "}"], ["makeq", t, rng.choice(["Any", "None", "Integer"]), "{q", "}"],
            # the typed bind under the type; and a value — a class among
            # them — bound under a plain name, which names a class
            ["tagq", t] + a, ["tagq", t] + a,
            [";", "def", "k"] + a + [";", "makeq", "k", "{q", "a:", "5", "}"],
            [";", "def", "k"] + a + [";", "meetq", "k"] + b,
            [";", "def", "k"] + a + [";", "def", "j", "k", ";", "j", "k"],
            [";", "def", "k"] + a + [";", "typeq", "Kk", "k", ";", "tagq", "Kk"] + b,
            ["makeq", "(", "recq", "[q", "{q", "a:", t, "}", "]", ")", "{q", "a:"] + (a if len(a) == 1 else ["5"]) + ["}"],
            ["recq", "[q", "{q", "a:", t, "b:", t2, "}", "]"],
            [";", "def", "tf", "(", "fn", "[q", "[q", "m:Any", "]", "[q", t, "]", "[q", "m", "]", "]", ")", ";", "tf"] + a,
            ["typeq", rng.choice(["Zed", "Foo/Bar", "Integer", "Lst/Foo", "zed", "Foo"])] + a + [";", "Zed"],
            ["patq"] + a, ["sumq"] + a + b, ["forq"] + a + ["[q", "i", "]"],
            ["ifq", "[q"] + a + ["]", "[q", "'y'", "]", "[q", "'n'", "]"],
        ]))
        # A TYPE PARAMETER read while it is bound — between `genq` and its
        # constructor: bounded by the type, against an operand, either way
        # round, and against a second parameter. No predicate is asked
        # there: the kernel's run of one takes the pending parameters
        # (NUR472), which the model does not follow.
        if rng.random() < 0.25 and not any("Pr" in tok or tok == "tf" for tok in a + b + [t]):
            entry = rng.choice([["T"], ["p(", "T", "extendsq", t, ")"], ["p(", "T", "extendsq", t, ")"],
                                ["p(", "T", "extendsq"] + b + [")"],
                                ["p(", "T", "extendsq", t, ")", "p(", "U", "extendsq", "T", ")"],
                                ["p(", "T", "extendsq", t, ")", "U"]])
            sides = rng.choice([["T"] + a, a + ["T"], ["T", "U"], ["U", "T"], ["[:", "T", "]"] + a, ["U"] + a])
            if "U" in sides and "U" not in entry:
                sides = ["T"] + a
            uses.append(["genq", "[q"] + entry + ["]", "def", "x", "(", rng.choice(["meetq", "unifyq"])] + sides
                        + [")", "recq", "[q", "{q", "a:", "T", "}", "]", ";", "x"])
    return uses


def gen_type_program(rng):
    """A program about TYPES and nothing else: every name is defined, then
    a few uses — so the answer is one about the types, not an error some
    unrelated token raised first."""
    toks = [";"]
    for name in USER_TYPES:
        # a definition that is REFUSED ends the program there, and with
        # two dozen names a few refused bodies each would end most
        # programs before their uses: draw one rarely
        bodies = TYPE_BODIES[name]
        if rng.random() >= 0.006:
            bodies = [b for b in bodies if b not in REFUSED_BODIES] or bodies
        toks += ["typeq", name] + rng.choice(bodies).split() + [";"]
    # a word for the surface's operation, and types that declare they
    # expose it
    # (a declaration that is refused ends the program too: most are drawn
    # to hold)
    if rng.random() < 0.6:
        param, ret, takers = rng.choice([("c:Cl", "Integer", ["Cl", "Sb"]), ("c:Cl", "Integer", ["Cl", "Sb"]),
                                         ("c:Any", "Integer", ["Cl", "Sb", "Integer", "Pos"])])
        if rng.random() < 0.04:
            param, ret = rng.choice(["n:Integer", "c:Sb"]), rng.choice(["String", "Any"])
        toks += ["def", "area", "(", "fn", "[q", "[q", param, "]", "[q", ret, "]", "[q", "1", "]", "]", ")", ";"]
        for _ in range(rng.randint(0, 2)):
            who = rng.choice(takers) if rng.random() >= 0.04 else rng.choice(["Integer", "Pos", "Sf", "5"])
            toks += ["exposesq", "Sf", who, ";"]
    for use in type_uses(rng):
        toks += use
    return "run " + " ".join(toks)


def gen_program(rng, max_len):
    if rng.random() < 0.25:
        return gen_type_program(rng)
    toks = []
    if rng.random() < 0.25:
        toks += ["def", "x"] + gen_value(rng, 1) + [";"]
    if rng.random() < 0.08:
        toks += ["def", "y"] + gen_value(rng, 1) + [";"]
    # `z`: a name bound to a function of no parameters — named (called
    # wherever it is stepped) or anonymous (data until applied)
    if rng.random() < 0.15:
        if rng.random() < 0.5:
            toks += ["def", "z", "fn(", "Any", "["] + rng.choice(["42", "1 2", "", "x", "depthq", "argsq"]).split() + ["]", ")", ";"]
        else:
            toks += [";", "def", "z", "(", "afn0q", "[q"] + rng.choice(["42", "x", "1 2", "", "afn0q [q 7 ]"]).split() + ["]", ")", ";"]
    # names bound to SPLICE MARKERS: `w` a data splice — a word that
    # collects it reads it as the group `(w)` — and `m` a code-bearing one,
    # a macro that runs against the live stack
    if rng.random() < 0.30:
        toks += ["def", "w", "s("] + rng.choice(["[q 1 2 ]", "[q 5 ]", "[q ]", "[q 1 2 3 ]", "5", "[q 'a' 7 ]",
                                                 "{q a: 1 }", "[q [q 1 ] ]"]).split() + [")", ";"]
    if rng.random() < 0.20:
        toks += ["def", "m", "s("] + rng.choice(["[q addq 1 ]", "[q negq ]", "[q x ]", "[q 1 addq ]", "[q def y 3 ]",
                                                 "[q w w ]", "[q dupq ]", "[q breakq ]", "p( addq 1 2 )",
                                                 "[q bindq y 4 ; ]", "[q m ]"]).split() + [")", ";"]
    # TYPES the program defines: a union, a singleton, a typed list, a map
    # shape, an alias — and now and then anything at all, a second
    # definition of a name, or an unbinding
    if rng.random() < 0.30:
        bodies = TYPE_BODIES
        toks += [";"]
        for name in rng.sample(USER_TYPES, rng.randint(1, 4)):
            body = rng.choice(bodies[name]).split() if rng.random() < 0.9 else gen_value(rng, 1)
            toks += ["typeq", name] + body + [";"]
            if rng.random() < 0.08:
                toks += rng.choice([["undef", name], ["typeq", name] + rng.choice(bodies[rng.choice(USER_TYPES)]).split() + [";"],
                                    ["def", name, "5", ";"], ["typeq", name.lower(), "1", ";"]])
    # a global named like the parameter every generated function takes: a
    # call shadows it, and must leave it bound
    if rng.random() < 0.10:
        toks += ["def", "n"] + gen_value(rng, 0) + [";"]
    # a STACK of bindings of one name: a conditional loop's body pops it,
    # so its condition changes from round to round
    if rng.random() < 0.20:
        for v in rng.sample(["false", "true", "1", "0", "'a'", "none", "true", "2", "Any", "[q 1 ]",
                             "d( )", "d( 1 2 )", "[: Integer ]", "List", "String", "''", "{q }", "null"],
                            rng.randint(1, 4)):
            toks += ["def", "c", v, ";"]
    # an ALIAS of a binding word, bound while the program runs: a function
    # VALUE whose body names it is asked at the call whether its frame
    # records, and finds the alias; an installed function was asked before
    if rng.random() < 0.08:
        target = rng.choice(["def/v", "def/v", "undef/v", "afn/v", "bindq/v", "negq/v"])
        toks += ["0", "def", "al", target, ";"]
        body = rng.choice(["al y 3 ; n", "al y 3 ; y", "bindq y 3 ; al z n", "al m [q addq m n ]",
                           "al n 9 ; n", "al y n ; { a: y }", "al x n ; x", "bindq y n ; al y", "al y"])
        toks += rng.choice([["afn", "n", "[q"] + body.split() + ["]", "5"],
                            ["bothq", "0", "(", "afn", "n", "[q"] + body.split() + ["]", "5", ")", "7"],
                            ["eachq", "[q", "1", "2", "]", "[q", "al", "y", "]"],
                            ["al", "y", "4", ";"]])
        if rng.random() < 0.7:
            toks += [rng.choice(["y", "x", "al/v", ";"])]
    # a function that BUILDS a closure in its frame, and calls of it
    if rng.random() < 0.10:
        inner = rng.choice(["addq n x", "x", "n", "addq n y", "afn m [q addq m x ]", "addq x 1", "n x"])
        toks += ["def", "outer", "fn(", "x", rng.choice(["Integer", "Any"]), "Any",
                 "[", "afn", "n", "[q"] + inner.split() + ["]", "]", ")", ";"]
        if rng.random() < 0.8:
            toks += rng.choice([["bothq", "1", "(", "outer", "10", ")"], ["outer", "10"], ["(", "outer", "10", ")"]])
    if rng.random() < 0.10:
        body = rng.choice(["[ addq n 1 ]", "[ n ]", "[ negq n ]", "[ n n ]", "[ ]", "[ 'a' ]", "[ dupq n ]",
                           "[ n breakq ]", "[ n contq ]", "[ forq 2 [q i breakq ] n ]", "[ [ n breakq ] ]",
                           "[ ifq [q n ] [q 1 ] [q 2 ] ]", "[ ifq [q n ] [q n ] [q breakq ] ]", "[ replayq [q n ] ]",
                           "[ argsq ]", "[ __pa argsq ]", "[ __pa n ]", "[ n argsq ]", "[ eachq [q 1 ] [q argsq ] ]",
                           "[ afn m [q argsq ] ]", "[ argsq breakq ]", "[ __pa afn m [q addq m n ] ]",
                           # BODY-LOCAL definitions: what the body binds, the frame's close
                           # unbinds — in a frame that took a snapshot
                           "[ def y 3 ; addq y n ]", "[ def n 9 ; n ]", "[ bindq y 3 ; y ]", "[ bindq n 9 ; n ]",
                           "[ undef n n ]", "[ undef n 7 ]", "[ undef x n ]", "[ undef x def x 2 ; n ]",
                           "[ def y n ; afn m [q addq m y ] ]", "[ def x 2 ; n breakq ]", "[ def c false ; n ]",
                           "[ forq 2 [q def y i ; ] y ]", "[ def y n ; [ y ] ]", "[ def y n ; { a: y } ]",
                           "[ bindq y 3 ; undef z y ]", "[ def inc 3 ; inc ]", "[ def y 3 ; outer n ]",
                           "[ def x n ; x ]", "[ bindq x n ; x ]", "[ def y 3 ; boomq 1 ]", "[ def y n ; p( y ) ]",
                           "[ def y 3 ; def y 4 ; y ]", "[ def y 3 ; undef y undef y n ]", "[ ( def y n ; ) y ]",
                           "[ eachq [q 1 2 ] [q def y ] n ]", "[ callq n [q def y ] y ]", "[ def n ; n ]",
                           "[ ifq [q n ] [q def y 1 ; ] [q 0 ] n ]", "[ def y 3 ; contq ]", "[ bindq y 3 ; n breakq ]",
                           # TAIL CALLS: the function calls itself last, through a branch.
                           # The kernel closes each frame before the next opens; the model
                           # nests them; the answers must be one. (No `undef n` among
                           # these: that is NUR407, where they are not.)
                           "[ ifq [q n ] [q ( addq n -1 ) inc/s ] [q 0 ] ]",
                           "[ ifq [q n ] [q ( addq n -1 ) inc/s ] [q argsq ] ]",
                           "[ ifq [q n ] [q ( addq n -1 ) inc/s ] [q depthq ] ]",
                           "[ ifq [q n ] [q ( addq n -1 ) inc/s ] [q x ] ]",
                           "[ ifq [q n ] [q ( addq n -1 ) inc/s ] [q breakq ] ]",
                           "[ ifq [q n ] [q ( addq n -1 ) inc/s ] [q 'a' ] ]",
                           "[ def y n ; ifq [q n ] [q ( addq n -1 ) inc/s ] [q y ] ]",
                           "[ bindq y n ; ifq [q n ] [q ( addq n -1 ) inc/s ] [q y ] ]",
                           "[ n ifq [q n ] [q ( addq n -1 ) inc/s sumq ] [q 0 ] ]",
                           "[ ifq [q n ] [q ( addq n -1 ) inc/s ] [q afn m [q addq m n ] ] ]",
                           "[ ifq [q n ] [q ( addq n -1 ) inc ] [q 0 ] ]",
                           "[ forq 1 [q ifq [q n ] [q ( addq n -1 ) inc/s ] [q 0 ] ] ]",
                           "[ outer n ]", "[ ( inc2 n ) ]", "[ inc2 n ]", "[ def y 3 ; inc2 n ]", "[ 7 inc2 n ]",
                           "[ al y 3 ; n ]", "[ al y n ; y ]"])
        toks += ["def", "inc", "fn(", "n", rng.choice(["Integer", "Any"]),
                 rng.choice(["Integer", "Any"])] + body.split() + [")", ";"]
        # a second function of the SAME parameter name, which `inc` may call
        # last: the kernel elides a tail call only when the callee binds
        # every name the caller's close removes
        if "inc2" in body or rng.random() < 0.2:
            body2 = rng.choice(["[ n ]", "[ addq n 1 ]", "[ argsq ]", "[ depthq ]", "[ y ]", "[ n n ]", "[ ]",
                                "[ def y n ; y ]", "[ 'a' ]", "[ boomq 1 ]", "[ n breakq ]", "[ x ]",
                                "[ afn m [q addq m n ] ]", "[ negq n ]"])
            toks += ["def", "inc2", "fn(", "n", rng.choice(["Integer", "Any"]),
                     rng.choice(["Integer", "Any"])] + body2.split() + [")", ";"]
        if rng.random() < 0.8:
            toks += rng.choice([["inc"], ["inc"], ["inc", "3"], ["inc", "2"], ["8", "inc", "1"]])
    # a function of UNNAMED parameters: its arguments are the frame's first
    # stack values, and up to that many values beneath its declared return
    # are let pass and dropped
    if rng.random() < 0.10:
        k = rng.randint(1, 2)
        body = rng.choice(["", "7", "7 8", "7 8 9", "negq/s", "negq/s 7", "dupq/s", "sumq", "depthq", "argsq",
                           "addq 1", "pairq/s", "( )", "[ 1 ]", "breakq", "x", "boomq", "fn( n Integer Integer [ n ] )",
                           "5 pairq/s", "__pa", "eachq [q 1 ] [q negq ]",
                           "def y ; y", "def y ;", "bindq y ; y", "def y 3 ;", "def x ; x x"])
        toks += ["def", "un", "fn("] + ["_", rng.choice(["Any", "Any", "Integer"])] * k + [
            rng.choice(["Any", "Any", "Integer"]), "["] + body.split() + ["]", ")", ";"]
        if rng.random() < 0.8:
            toks += [rng.choice(["un", "un", "un/u", "un/s", "un/v"])]
    # a function WRITTEN as a specification and bound by the program's own
    # `def`: the kernel's reader makes its signatures, and the install
    # compiles it under the name — optional parameters expanded, an older
    # definition it overlaps replaced
    if rng.random() < 0.18:
        toks += [";"]
        for _ in range(rng.choice([1, 1, 1, 2, 2, 3])):
            toks += ["def", "sf", "(", "fn"] + gen_spec(rng) + [")", ";"]
            if rng.random() < 0.3:
                toks += rng.choice([["sf", "5"], ["sf"], ["sf", "'a'"], ["sf/v"]])
        for _ in range(rng.randint(0, 3)):
            toks += rng.choice([["sf"], ["sf", "5"], ["sf", "'a'"], ["sf", "5", "6"], ["sf", "5", "'a'"], ["5", "sf"],
                                ["sf", "kw", "5"], ["sf", "hello"], ["sf/v"], ["sf/1", "5"], ["sf/s"], ["sf/u", "5", "6"],
                                ["sf", "true"], ["sf", "none"], ["sf", "7"], ["6", "sf", "5"], ["sf", "[q", "1", "]"],
                                ["undef", "sf"], ["def", "g", "sf/v", ";", "g", "5"], ["def", "g", "sf/v", ";", "g/v"],
                                ["sf", ";"], ["sf", "'a'", "5"], ["sf", "7", "7"]])
    if rng.random() < 0.04:
        # the function value as the reader leaves it, applied where it
        # stands — ONE signature of named scalar parameters. Beyond that the
        # kernel applies an uninstalled value by its legacy stack path
        # (NUR412: unnamed parameters read bottom-up, several signatures
        # tried in written order), which the model does not follow.
        ptype = rng.choice(["Integer", "Any", "String", "Scalar"])
        body = rng.choice(["n", "addq n 1", "7", "'a'", "n n", "", "argsq", "depthq", "def y n ; y"])
        ret = rng.choice([["Integer"], ["Any"], [], ["d(", "Integer", "String", ")"], ["7"]])
        toks += [";", "fn", "[q", "[q", f"n:{ptype}", "]", "[q"] + ret + ["]", "[q"] + body.split() + ["]", "]"]
        toks += rng.choice([["5"], [], ["'a'"], ["5", "6"], ["7"]])
    # a GENERIC function, bound by `def`: `genq [q G … ] fn [q … ]`. Each
    # call infers what its type parameters stand for and binds them for
    # the body. Not drawn: a parameter bounded by `Any` or `None` (beside
    # an `Any` slot the kernel crashes where the function is defined:
    # NUR491) and a generic function applied where it is written with
    # unnamed slots (NUR412).
    if rng.random() < 0.10:
        gens = rng.choice([["G"], ["G"], ["G", "H"], ["p(", "G", "extendsq", "Integer", ")"],
                           ["p(", "G", "extendsq", "Scalar", ")"], ["p(", "G", "extendsq", "d(", "Integer", "String", ")", ")"],
                           ["p(", "G", "defaultq", "Integer", ")"], ["G", "p(", "H", "extendsq", "G", ")"],
                           ["p(", "G", "extendsq", "Number", ")", "p(", "H", "defaultq", "G", ")"],
                           # a bound that holds its own parameter, inside a
                           # container; and one that comes back to it bare,
                           # which is refused (`bound_cycle`)
                           ["p(", "G", "extendsq", "[:", "G", "]", ")"], ["p(", "G", "extendsq", "{:", "G", "}", ")"],
                           ["p(", "G", "extendsq", "d(", "G", "Integer", ")", ")"]])
        spec = []
        for _ in range(rng.choice([1, 1, 1, 2])):
            params = rng.choice([["x:G"], ["x:G"], ["G"], ["x:G", "y:G"], ["x:G", "n:Integer"], ["{:", "G", "}"],
                                 ["x:Any"], ["x:G", "|", "y:G"], ["n:Integer"], ["x:G", "y:H"] if "H" in gens else ["x:G"]])
            body = rng.choice(["G", "x", "x G", "unifyq 7 G", "recq [q {q a: G } ]", "[: G ]", "[ G ]", "tagq G 7",
                               "argsq", "def k G ; k", "notq G", "ofq Type [q G ]", "", "G/v", "makeq G 7",
                               "unifyq [ 1 ] [: G ]", "H" if "H" in gens else "G", "meetq G Integer"])
            # (no body calls `gf`: a function that calls itself without
            # end would hold the probe)
            ret = rng.choice([["Any"], ["Any"], ["G"], [], ["Any", "Any"]])
            spec += ["[q"] + params + ["]", "[q"] + ret + ["]", "[q"] + body.split() + ["]"]
        toks += [";", "def", "gf", "(", "genq", "[q"] + gens + ["]", "fn", "[q"] + spec + ["]", ")", ";"]
        for _ in range(rng.randint(1, 3)):
            toks += rng.choice([["gf", "5"], ["gf", "'a'"], ["gf", "5", "6"], ["gf", "5", "'a'"], ["5", "gf"], ["gf", "true"],
                                ["gf", "none"], ["gf", "[", "1", "2", "]"], ["gf", "{", "a:", "1", "}"], ["gf/v"],
                                ["gf", "Integer"], ["gf/u", "5", "6"], ["gf", "{:", "Integer", "a:", "1", "}"],
                                ["gf", "foo"], ["gf", "12"], ["gf/v", "rawmq/s", "5"], ["gf", "5", ";", "G"],
                                ["gf", "(", "tagq", "Pos", "5", ")"] if "Pos" in toks else ["gf", "7"]])
    # a MACRO `mc`: applied to the form written after its word — the body
    # run for its template, the escapes resolved, the template's own
    # binder renamed, the code spliced where the call stood. (No template
    # calls `mc`: the expansion would be stepped without end. And at most
    # ONE `def` binder: the kernel numbers several in an order that
    # differs from run to run, NUR499.)
    if rng.random() < 0.12:
        tmpl = rng.choice(["[q [q unquote a ] ]", "[q [q addq unquote a 1 ] ]", "[q [q splice a ] ]",
                           "[q [q def t 7 addq t unquote a ] ]", "[q 7 ]", "[q ]", "[q [q [ unquote a ] ] ]",
                           "[q [q unquote p( dupq a ) ] ]", "[q [q {q k: [q unquote a ] } ] ]",
                           "[q [q unquote a unquote a ] ]", "[q a ]", "[q [q def unquote a 9 ] ]",
                           "[q [q negq unquote a ] ]", "[q [q x unquote a ] ]", "[q [q [: Integer 1 ] ] ]",
                           "[q [q p( addq unquote a 1 ) ] ]", "[q 1 [q unquote a ] ]", "[q [q unquote ] ]"])
        toks += [";", "def", "mc", "(", "macq", "[q", "[q", "a", "]"] + tmpl.split() + ["]", ")", ";"]
        for _ in range(rng.randint(1, 3)):
            toks += rng.choice([["mc", "5"], ["mc", "x"], ["mc", "(", "addq", "1", "2", ")"], ["mc", "[", "1", "2", "]"],
                                ["mc"], ["5", "mc"], ["mc/v"], ["mexq", "p(", "mc", "5", ")"], ["mc", "nosuchword"],
                                ["mc", "'a'"], ["addq", "1", "(", "mc", "5", ")"], ["mc", "w"], ["mc", "dupq"],
                                ["mc", "5", ";", "t"], ["mc", "zz", ";", "zz"], ["mc", "5", ";", "mc", "5"],
                                ["mexq", "[q", "mc", "5", "]"], ["mc", "[q", "1", "2", "]"], ["mc", "foo/q"]])
            toks += [";"]
    # a word with SEVERAL definitions, of one or two parameters: which one
    # a call takes is the dispatch order — more arguments first, then the
    # more specific type at the first position that differs, then the
    # newest definition
    overloaded = rng.random() < 0.15
    if overloaded:
        ptypes = ["Integer", "Any", "Scalar", "Number", "String", "Boolean", "List", "None"]
        for tag in range(1, rng.randint(2, 4) + 1):
            params = []
            for name in ["a", "b"][:rng.randint(1, 2)]:
                # `_` is an UNNAMED parameter: its argument enters the frame
                # as stack data instead of being bound
                params += [name if rng.random() < 0.8 else "_", rng.choice(ptypes)]
            body = rng.choice([[str(tag)], [str(tag)], ["a"], ["addq", "a", str(tag)], [], ["argsq"],
                               ["negq/s"], ["dupq/s"], ["depthq"], [str(tag), str(tag)], ["sumq"]])
            toks += ["def", "ov", "fn("] + params + ["Any", "["] + body + ["]", ")", ";"]
    items = [gen_item(rng, 2) for _ in range(rng.randint(1, max_len))]
    if "typeq" in toks and rng.random() < 0.5:
        items = type_uses(rng) + items[:rng.randint(0, 2)]
    if overloaded:
        for _ in range(rng.randint(1, 2)):
            items.insert(rng.randint(0, len(items)),
                         [rng.choice(["ov", "ov", "ov", "ov/s", "ov/u", "ov/v", "ov/1", "ov/2"])])
    # a function VALUE standing in the program: it dispatches where it stands
    if rng.random() < 0.08:
        body = rng.choice(["[ addq n 1 ]", "[ n ]", "[ negq n ]", "[ n n ]", "[ ]", "[ dupq n ]"])
        fnv = ["fn(", "n", rng.choice(["Integer", "Any"]), rng.choice(["Integer", "Any"])] + body.split() + [")"]
        items.insert(rng.randint(0, len(items)), fnv)
    # mostly keep the top-level paren MARKERS balanced: they are the
    # interesting shape. A `)` inside a bracket form is that form's own
    # closer and is never touched.
    if rng.random() < 0.8:
        depth, fixed = 0, []
        for it in items:
            if it == ["("]:
                depth += 1
            elif it == [")"]:
                if depth == 0:
                    continue
                depth -= 1
            fixed.append(it)
        items = fixed + [[")"]] * depth
    # a row's LEADING `def NAME item ;` clauses bind before the program
    # runs; a program that begins with the WORD needs something before it
    if items and items[0][:1] == ["def"]:
        items.insert(0, [rng.choice(LITS)])
    for it in items:
        toks += it
    return "run " + " ".join(toks)


ANON_CLASS = re.compile(r"T_[0-9a-f]+")
ANON_SURFACE = re.compile(r"Surface\(&\{.*?\}\)")


def store_dump(s):
    """Each balanced `Store(&{...})` dump of the kernel, as the model
    prints a store: `Store(…)`."""
    out, i = [], 0
    while True:
        j = s.find("Store(&{", i)
        if j < 0:
            out.append(s[i:])
            return "".join(out)
        out.append(s[i:j])
        k, depth = j + len("Store(&{"), 1
        while k < len(s) and depth > 0:
            if s[k] == "{":
                depth += 1
            elif s[k] == "}":
                depth -= 1
            k += 1
        if k < len(s) and s[k] == ")":
            k += 1
        out.append("Store(…)")
        i = k


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--n", type=int, default=2000)
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--max-len", type=int, default=8)
    ap.add_argument("--out", default="")
    ap.add_argument("--show", type=int, default=40)
    args = ap.parse_args()

    rng = random.Random(args.seed)
    progs = sorted({gen_program(rng, args.max_len) for _ in range(args.n)})
    tmp = tempfile.mkdtemp(prefix="boru-diff-")
    inp = os.path.join(tmp, "in.txt")
    with open(inp, "w") as f:
        f.write("\n".join(progs) + "\n")

    go_out = os.path.join(tmp, "go.txt")
    env = dict(os.environ, CORE_PROBE_IN=inp, CORE_PROBE_OUT=go_out)
    # (a program the KERNEL does not end — an instantiation that grows,
    # NUR474 — would hold the probe for ever: the test's own timeout ends
    # it, and the search then reports the probe failed)
    r = subprocess.run(["go", "test", "-run", "TestCoreProbe$", "-count=1", "-timeout", "300s", "."],
                       cwd=os.path.join(REPO, "core", "go"), env=env, capture_output=True, text=True)
    # a line the notation cannot read fails the probe's run, not its output
    if not os.path.exists(go_out):
        sys.stderr.write("go probe failed:\n" + r.stdout[-3000:] + r.stderr[-3000:])
        return 2
    go = open(go_out).read().split("\n")

    # The model nests every call, so a program that recurses without end
    # costs it a long tape before its budget runs out. The search reads
    # "ran out" as one answer whichever limit was met, so it gives the
    # model a smaller budget than the corpus runner's; a generated program
    # that terminates does so in a few hundred steps.
    lean_env = dict(os.environ, CORESPEC_FUEL=os.environ.get("CORESPEC_FUEL", "20000"))
    r = subprocess.run(["lake", "exe", "corespec", "--probe", inp], cwd=SPEC, capture_output=True, text=True,
                       env=lean_env)
    if r.returncode != 0:
        sys.stderr.write("lean probe failed:\n" + r.stdout[-3000:] + r.stderr[-3000:])
        return 2
    lean = r.stdout.split("\n")

    # A program that does not terminate ends on a RESOURCE limit, and which
    # one it meets first is the engine's accounting, not the language: the
    # kernel has a step budget and a tape ceiling, the model only fuel. The
    # two engines agree on such a program when both ran out.
    resource = ("ERROR:evaluation_limit", "ERROR:tape_exhausted")
    diffs, unmodelled, exhausted, malformed = [], 0, 0, 0
    for i, p in enumerate(progs):
        g = go[i] if i < len(go) else "<missing>"
        l = lean[i] if i < len(lean) else "<missing>"
        if l in ("ERROR:unmodelled",):
            unmodelled += 1
            continue
        if g in resource and l in resource:
            exhausted += 1
            continue
        # a program the notation cannot read is no program: each runner
        # says so in its own words
        if g.startswith("NOTATION") and l.startswith("NOTATION"):
            malformed += 1
            continue
        # a splice marker left on the stack prints as the kernel's debug
        # dump (NUR416), which the model states only for simple payloads:
        # compare what stands before the first one, and that there is one
        if "word()(" in g and "word()(" in l:
            g, l = g[:g.index("word()(")], l[:l.index("word()(")]
        # a class with no name prints an id the kernel draws at random
        # and the model counts: compare that there is one
        g, l = ANON_CLASS.sub("T_#", g), ANON_CLASS.sub("T_#", l)
        # a surface with no name prints as the kernel's dump of it, an
        # address among it (NUR464): compare that there is one
        g, l = ANON_SURFACE.sub("Surface(&{#})", g), ANON_SURFACE.sub("Surface(&{#})", l)
        # a STORE prints as the kernel's raw dump of its layer, addresses
        # and all, which the model does not state: compare that there is one
        g = store_dump(g)
        if g != l:
            diffs.append((p, g, l))
    print(f"seed {args.seed}: {len(progs)} programs, {len(diffs)} differ, {unmodelled} outside the model"
          + (f", {exhausted} ran out of a resource in both" if exhausted else "")
          + (f", {malformed} unreadable in both" if malformed else ""))
    diffs.sort(key=lambda d: len(d[0]))
    for p, g, l in diffs[:args.show]:
        print(f"  {p}\n     go   {g}\n     lean {l}")
    if args.out:
        with open(args.out, "w") as f:
            for p, g, l in diffs:
                f.write(f"{p}\t{g}\t{l}\n")
    return 1 if diffs else 0


if __name__ == "__main__":
    sys.exit(main())
