/-
  Boru.Corespec.Notation — the corpus's parser-free notation.

  core/spec rows are not boru source: the kernel has no parser, so the
  corpus writes VALUES in a tiny whitespace-separated notation each
  runner implements independently (core/spec/README.md). This is the
  specification's reading of it.
-/
import Boru.Corespec.Fixture
import Boru.Core.Canon

namespace Boru.Corespec
open Boru.Core

def fields (s : String) : List String := (s.splitOn " ").filter (· != "")

/-- The seven type names the notation spells as type literals. -/
def typeLit? : String → Option TypeId
  | "Integer" => some TInteger
  | "String" => some TString
  | "Boolean" => some TBoolean
  | "List" => some TList
  | "Map" => some TMap
  | "Any" => some TAny
  | "None" => some TNone
  | _ => none

/-- A type a `fn(` parameter or return may declare: the seven, and the
    two nodes between Any and Integer, so a row can state a chain of
    three. -/
def fnType? : String → Option TypeId
  | "Number" => some "Scalar/Number"
  | "Scalar" => some "Scalar"
  | name => typeLit? name

def int? (s : String) : Option Int :=
  let cs := s.toList
  let (neg, ds) := match cs with
    | '-' :: rest => (true, rest)
    | '+' :: rest => (false, rest)
    | _ => (false, cs)
  if ds.isEmpty || !ds.all Char.isDigit then none
  else
    let n : Int := (ds.foldl (fun acc c => acc * 10 + (c.toNat - '0'.toNat)) 0 : Nat)
    let v := if neg then -n else n
    -- a signed 64-bit integer, or the token is a word
    if v < -(2 ^ 63 : Int) || v ≥ (2 ^ 63 : Int) then none else some v

/-- A hex digit's value. -/
def hexDigit? (c : Char) : Option Nat :=
  if c.isDigit then some (c.toNat - '0'.toNat)
  else if 'a' ≤ c && c ≤ 'f' then some (c.toNat - 'a'.toNat + 10)
  else if 'A' ≤ c && c ≤ 'F' then some (c.toNat - 'A'.toNat + 10)
  else none

/-- A `strx` row's argument, its escapes decoded — `\\`, `\n`, `\t`,
    `\r` and `\uXXXX` — so a row can hold a character a TSV line cannot
    carry raw. Any other escape is a broken row. -/
def unescapeRow : List Char → Except String (List Char)
  | [] => pure []
  | '\\' :: '\\' :: rest => ('\\' :: ·) <$> unescapeRow rest
  | '\\' :: 'n' :: rest => ('\n' :: ·) <$> unescapeRow rest
  | '\\' :: 't' :: rest => ('\t' :: ·) <$> unescapeRow rest
  | '\\' :: 'r' :: rest => ('\r' :: ·) <$> unescapeRow rest
  | '\\' :: 'u' :: a :: b :: c :: d :: rest =>
    match hexDigit? a, hexDigit? b, hexDigit? c, hexDigit? d with
    | some w, some x, some y, some z =>
      (Char.ofNat (((w * 16 + x) * 16 + y) * 16 + z) :: ·) <$> unescapeRow rest
    | _, _, _, _ => throw "strx: \\u needs four hex digits"
  | '\\' :: _ => throw "strx: unknown escape"
  | c :: rest => (c :: ·) <$> unescapeRow rest

/-- A word with call-site modifiers, in their one written order: `name/`
    then an optional forced arity N, at most one of `s` (stack only) or
    `f` (forward only), `u` (the bound function with its argument order
    reversed) and `v` (the bound VALUE, never a call). A slash whose
    suffix is not a modifier (`Scalar/String`) leaves the token a plain
    word. -/
def modifiedWord? (tok : String) : Option WordInfo :=
  let cs := tok.toList
  let suffix := (cs.reverse.takeWhile (· != '/')).reverse
  let name := cs.take (cs.length - suffix.length - 1)
  if suffix.length == cs.length || name.isEmpty || suffix.isEmpty then none
  else
    let digits := suffix.takeWhile Char.isDigit
    let rest := suffix.drop digits.length
    let argCount : Option Nat :=
      if digits.isEmpty then none
      else some (digits.foldl (fun acc c => acc * 10 + (c.toNat - '0'.toNat)) 0)
    let (forceStack, rest) := if rest.head? == some 's' then (true, rest.drop 1) else (false, rest)
    let (forceForward, rest) :=
      if !forceStack && rest.head? == some 'f' then (true, rest.drop 1) else (false, rest)
    let (forceUsurp, rest) := if rest.head? == some 'u' then (true, rest.drop 1) else (false, rest)
    let (forceVal, rest) := if rest.head? == some 'v' then (true, rest.drop 1) else (false, rest)
    if rest.isEmpty then
      some { name := String.ofList name, argCount, forceStack, forceForward, forceUsurp, forceVal }
    else none

/-- A Float token of a `run` row: digits, a point, digits — `1.5`,
    `-0.25`. -/
def floatToken? (tok : String) : Option F64 :=
  let cs := tok.toList
  let body := if cs.head? == some '-' then cs.drop 1 else cs
  let whole := body.takeWhile Char.isDigit
  let rest := body.drop whole.length
  let frac := rest.drop 1
  if !whole.isEmpty && rest.head? == some '.' && !frac.isEmpty && frac.all Char.isDigit then
    F64.ofString? tok
  else none

/-- One plain token. -/
def token (tok : String) : Value :=
  let cs := tok.toList
  if cs.length ≥ 2 && cs.head? == some '\'' && cs.getLast? == some '\'' then
    .str (String.ofList ((cs.drop 1).take (cs.length - 2)))
  else match int? tok with
    | some n => .int n
    | none =>
      match typeLit? tok with
      | some t => .typeLit t
      | none =>
        -- a decimal with a point is a Float, as the parser reads one
        if let some f := floatToken? tok then .float f
        else if tok == "(" then .openParen
        else if tok == ")" then .closeParen
        else if tok == ";" then .endMark
        -- a DISPATCH-MODIFIER MARKER on its own: what the parser leaves
        -- after a GROUP written with the suffix — `(f)/v`, `m.f/v`
        else if tok == "/v" then .dispatchMod true
        else if tok == "/q" then .dispatchMod false
        -- `name/q` is the ATOM `name`, as the parser reads the suffix; a
        -- token with a colon (`n:Atom/q`) stays the word it is
        else if tok.endsWith "/q" && tok.length > 2 && !tok.contains ':' then
          .atom (String.ofList (cs.take (cs.length - 2)))
        else match modifiedWord? tok with
          | some w => .word w
          | none => .word { name := tok }

/-- A plain map is built by SETTING each key in turn: a repeated key
    keeps its first position and takes the last value. (A typed map's
    retained entries are a list and keep every one.) -/
def setEntries (entries : List (String × Value)) : List (String × Value) :=
  entries.foldl (fun acc (k, v) =>
    if acc.any (·.1 == k) then acc.map (fun (k', v') => if k' == k then (k', v) else (k', v'))
    else acc ++ [(k, v)]) []

/-- THE CONSTANT ELEMENT of a skeleton with no hole: each attribute its
    text — a name written twice keeps the last — adjacent text one text
    node and empty text none, as the engine builds an element. -/
partial def xmlConst : Value → Value
  | .xmlInterp tag attrs kids _ =>
    let text (v : Value) : String := match v with
      | .interp parts => String.join (parts.map fun p => match p with | .str s => s | _ => "")
      | .str s => s
      | _ => ""
    let built := attrs.foldl (fun acc (k, v) =>
      if acc.any (·.1 == k) then acc.map (fun (k', v') => if k' == k then (k, Value.str (text v)) else (k', v'))
      else acc ++ [(k, Value.str (text v))]) []
    let children := kids.foldl (fun acc kid =>
      match kid with
      | .str lit =>
        if lit.isEmpty then acc
        else (match acc.reverse with
          | .str last :: before => (Value.str (last ++ lit) :: before).reverse
          | _ => acc ++ [Value.str lit])
      | kid => acc ++ [xmlConst kid]) []
    .xml tag built children
  | v => v

mutual

/-- Read ONE item from the token list. -/
partial def item : List String → Except String (Value × List String)
  | [] => throw "unexpected end of expression"
  | "[" :: rest => do
    let (elems, rest) ← itemsUntil "]" rest
    pure (.list elems true, rest)
  | "[q" :: rest => do
    let (elems, rest) ← itemsUntil "]" rest
    pure (.list elems false, rest)
  | "p(" :: rest => do
    let (elems, rest) ← itemsUntil ")" rest
    pure (.parenExpr elems, rest)
  | "s(" :: rest => do
    -- `s( item )`: a SPLICE MARKER wrapping one item
    let (payload, rest) ← item rest
    match rest with
    | ")" :: rest => pure (.splice payload, rest)
    | _ => throw "s( wants one item and a closing )"
  | "i(" :: rest => do
    -- `i( PART… )`: an INTERPOLATED STRING — each part a string, literal
    -- text, or a `p( … )`, a hole
    let (parts, rest) ← itemsUntil ")" rest
    if parts.all (fun v => match v with | .str _ | .parenExpr _ => true | _ => false) then
      pure (.interp parts, rest)
    else throw "i( takes strings and p( … ) holes"
  | "x(" :: rest => do
    -- `x( TAG name: ITEM … CHILD … )`: an XML LITERAL — a skeleton where
    -- it interpolates, a constant element where it does not
    let (tmpl, holes, rest) ← xmlItem rest
    pure (if holes then tmpl else xmlConst tmpl, rest)
  | "r(" :: rest => reachItem true rest
  | "rq(" :: rest => reachItem false rest
  | "g(" :: kind :: rest => do
    -- `g( KIND item… )`: a SUGAR MARKER. `mini` and `angle` are followed
    -- by a name; then the kind's payload — an arity, a literal's source,
    -- a bound's tokens, or a head (a parameter list, or a string: the
    -- reason there is none) and the use-site arguments
    if kind == ")" then throw "g( wants a kind" else
    let (name, rest) ← match kind == "mini" || kind == "angle", rest with
      | false, rest => pure ("", rest)
      | true, n :: rest => if n == ")" then throw "g( wants a name" else pure (n, rest)
      | true, [] => throw "g( wants a name"
    let (items, rest) ← itemsUntil ")" rest
    match kind, items with
    | "force-arity", [.int n] => pure (.sugar kind n "" "" none "" [], rest)
    | "force-arity", _ => throw "g( force-arity wants one integer"
    | "mini", [.str src] => pure (.sugar kind 0 name src none "" [], rest)
    | "mini", _ => throw "g( mini NAME wants one string"
    | "type-bound", items => pure (.sugar kind 0 "" "" none "" items, rest)
    | "angle", .str why :: items =>
      if why.isEmpty then throw "g( angle NAME wants a reason there is no head"
      else pure (.sugar kind 0 name "" none why items, rest)
    | "angle", head :: items => pure (.sugar kind 0 name "" (some head) "" items, rest)
    | "angle", [] => throw "g( angle NAME wants a head: a list, or a string"
    | _, [] => pure (.sugar kind 0 "" "" none "" [], rest)
    | _, _ => throw "g( of this kind takes no items"
  | "d(" :: rest => do
    let (elems, rest) ← itemsUntil ")" rest
    pure (.disjunct elems, rest)
  | "[:" :: rest => do
    let (child, rest) ← item rest
    let (elems, rest) ← itemsUntil "]" rest
    pure (.typedList child elems, rest)
  | "{:" :: rest => do
    let (child, rest) ← item rest
    let (entries, rest) ← entriesUntil rest
    pure (.typedMap child entries, rest)
  | "{" :: rest => do
    let (entries, rest) ← entriesUntil rest
    pure (.map (setEntries entries) true, rest)
  | "{q" :: rest => do
    let (entries, rest) ← entriesUntil rest
    pure (.map (setEntries entries) false, rest)
  | "fn(" :: rest => do
    -- fn( NAME PTYPE … RTYPE [ body ] ): the parameters in signature
    -- order, then the one return
    let spec := rest.takeWhile fun t => t != "[" && t != "[q"
    let rest := rest.drop spec.length
    -- `fn( RTYPE [ body ] )`, the return alone, is a function of NO
    -- parameters
    if spec.length % 2 == 0 then
      throw "fn( wants NAME PTYPE … RTYPE before its body"
    let rec params : List String → Except String (List Param)
      | name :: ty :: more@(_ :: _) =>
        match fnType? ty with
        -- `_` declares an UNNAMED parameter
        | some t => do pure (.mk (if name == "_" then "" else name) t none false false false {} :: (← params more))
        | none => throw "fn( types must be corpus-known type names"
      | _ => pure []
    let ps ← params spec
    match fnType? (spec.getLastD "") with
    | some rt =>
      let (body, rest) ← item rest
      match body, rest with
      | .list elems _, ")" :: rest =>
        -- a function written here is ONE function: its identity is the
        -- place it was written
        -- its frame-state question is answered when the row is read
        -- (`install`, below): the item itself does not know the bindings
        pure (.fn "__corespec_fn" [.mk ps [rt] ps.length (.boru elems [] false none [] []) false]
                (1000 + rest.length) false, rest)
      | _, _ => throw "fn( body must be a list closed by )"
    | none => throw "fn( types must be corpus-known type names"
  -- `name: ITEM`, outside a map, is a PAIR: the one-key map the parser
  -- makes of `name:Type` written in a list
  | tok :: rest =>
    -- (a `name:` with nothing after it but a closing bracket is the word
    -- it was before)
    if tok.length > 1 && tok.endsWith ":" && !rest.isEmpty
        && !(["]", "}", ")"].contains (rest.headD "")) then do
      let (v, rest) ← item rest
      pure (.pairs [(String.ofList (tok.toList.take (tok.length - 1)), v)], rest)
    else pure (token tok, rest)

partial def itemsUntil (close : String) : List String → Except String (List Value × List String)
  | [] => throw s!"unclosed bracket, wanted {close}"
  | tok :: rest =>
    if tok == close then pure ([], rest)
    else do
      let (v, rest) ← item (tok :: rest)
      let (vs, rest) ← itemsUntil close rest
      pure (v :: vs, rest)

partial def entriesUntil : List String → Except String (List (String × Value) × List String)
  | [] => throw "unclosed {"
  | "}" :: rest => pure ([], rest)
  | key :: rest =>
    if !key.endsWith ":" then throw s!"map key {key} must end with ':'"
    else do
      let k := String.ofList (key.toList.take (key.length - 1))
      let (v, rest) ← item rest
      let (es, rest) ← entriesUntil rest
      pure ((k, v) :: es, rest)

/-- One `x( … )`, read after its opening token: the skeleton, and whether
    anything in it is a hole. After the tag come the attributes — each
    `name:` and one item, a string or an `i( … )` — then the children: a
    string is literal text, an `x( … )` a child, a `p( … )` a hole. -/
partial def xmlItem : List String → Except String (Value × Bool × List String)
  | [] | ")" :: _ => throw "x( wants a tag"
  | tag :: rest => do
    -- which literal this is: one number per `x(` written in the row (the
    -- count of tokens after it, which no other occurrence shares)
    let ident := rest.length
    let (attrs, kids, holes, rest) ← xmlParts rest
    pure (.xmlInterp tag attrs kids ident, holes, rest)

partial def xmlParts : List String → Except String (List (String × Value) × List Value × Bool × List String)
  | [] => throw "unclosed x("
  | ")" :: rest => pure ([], [], false, rest)
  | "x(" :: rest => do
    let (child, childHoles, rest) ← xmlItem rest
    let (attrs, kids, holes, rest) ← xmlParts rest
    pure (attrs, child :: kids, holes || childHoles, rest)
  | tok :: rest =>
    if tok.endsWith ":" && tok.length > 1 then do
      let (v, rest) ← item rest
      let (parts, partHoles) ← match v with
        | Value.interp parts => pure (parts, parts.any fun p => match p with | Value.parenExpr _ => true | _ => false)
        | Value.str s => pure ([Value.str s], false)
        | _ => throw "an x( attribute takes a string or an i( … )"
      let (attrs, kids, holes, rest) ← xmlParts rest
      pure ((String.ofList (tok.toList.take (tok.length - 1)), Value.interp parts) :: attrs, kids, holes || partHoles, rest)
    else do
      let (v, rest) ← item (tok :: rest)
      let (attrs, kids, holes, rest) ← xmlParts rest
      match v with
      | Value.parenExpr _ => pure (attrs, v :: kids, true, rest)
      | Value.str _ => pure (attrs, v :: kids, holes, rest)
      | _ => throw "x( takes attributes, strings, x( … ) children and p( … ) holes"

/-- `r( RECEIVER… . key !. key … )`: a REACH. The receiver's tokens, up
    to the first step; then one segment per `.` (lenient) or `!.`
    (strict), each followed by ONE item — its key as written, or a
    `p( … )`, which is a computed key. `r(` is the parser's reach, which
    evaluates; `rq(` the inert one a constructor builds. -/
partial def reachItem (eval : Bool) (toks : List String) : Except String (Value × List String) := do
  let (recv, rest) ← reachRecv toks
  let (strict, keys, rest) ← reachSegs rest
  match rest with
  | ")" :: rest => pure (.reach recv strict keys eval, rest)
  | _ => throw "unclosed reach"

partial def reachRecv : List String → Except String (List Value × List String)
  | [] => throw "unclosed reach"
  | toks@(t :: _) =>
    if t == ")" || t == "." || t == "!." then pure ([], toks)
    else do
      let (v, rest) ← item toks
      let (vs, rest) ← reachRecv rest
      pure (v :: vs, rest)

partial def reachSegs : List String → Except String (List Bool × List Value × List String)
  | op :: rest =>
    if op == "." || op == "!." then
      match rest with
      | [] | ")" :: _ => throw "a reach segment has no key"
      | _ => do
        let (key, rest) ← item rest
        let (strict, keys, rest) ← reachSegs rest
        pure ((op == "!.") :: strict, key :: keys, rest)
    else pure ([], [], op :: rest)
  | [] => pure ([], [], [])

end

partial def assemble (toks : List String) : Except String (List Value) :=
  match toks with
  | [] => pure []
  | _ => do
    let (v, rest) ← item toks
    let vs ← assemble rest
    pure (v :: vs)

mutual
/-- INSTALL the functions a row writes with `fn(`. Such a function is made
    — as the kernel's `InstallFnDef` makes it — when the row is read,
    before the program runs, and is asked THEN whether its frames record
    their entry state: against the bindings the row has made so far, and
    none the program will make. Every `fn(` in the item is installed,
    whatever holds it. -/
partial def install (defs : Defs) : Value → Value
  | .fn name sigs ident pred => .fn name (sigs.map (installSig defs)) ident pred
  | .list elems ev => .list (elems.map (install defs)) ev
  | .quoted v => .quoted (install defs v)
  | .map entries ev => .map (entries.map fun (k, v) => (k, install defs v)) ev
  | .parenExpr items => .parenExpr (items.map (install defs))
  | .splice payload => .splice (install defs payload)
  | .sugar kind n name src head headErr items =>
    .sugar kind n name src (head.map (install defs)) headErr (items.map (install defs))
  | .reach recv strict keys ev => .reach (recv.map (install defs)) strict (keys.map (install defs)) ev
  | .interp parts => .interp (parts.map (install defs))
  | .xml tag attrs kids => .xml tag attrs (kids.map (install defs))
  | .xmlInterp tag attrs kids ident =>
    .xmlInterp tag (attrs.map fun (k, v) => (k, install defs v)) (kids.map (install defs)) ident
  | .disjunct alts => .disjunct (alts.map (install defs))
  | .typedList child elems => .typedList (install defs child) (elems.map (install defs))
  | .typedMap child entries => .typedMap (install defs child) (entries.map fun (k, v) => (k, install defs v))
  | v => v
partial def installSig (defs : Defs) : Sig → Sig
  | .mk ps rs b (.boru body captured anonymous none rpats gen) full =>
    let body := body.map (install defs)
    .mk ps rs b (.boru body captured anonymous (some (bodyNeedsFrameState defs body)) rpats gen) full
  | s => s
end

/-- Leading `def NAME <item> ;` clauses bind names before the program. -/
partial def defClauses (defs : Defs) : List String → Except String (Defs × List String)
  | "def" :: name :: rest => do
    let (v, rest) ← item rest
    match rest with
    | ";" :: rest => defClauses (defs.push name (install defs v)) rest
    | _ => throw s!"def clause for {name} must end with ';'"
  | toks => pure (defs, toks)

def renderResult : Except BoruError (List Value) → String
  | .ok vs => canonValues vs
  | .error e => "ERROR:" ++ e.code

/-- A `run` row's program, run over the fixture bindings; with a count, on
    a run bounded at that many steps (`runsteps`, NUR529). -/
def runRow (arg : String) (steps : Option Nat) (fuel : Nat) : Except String String := do
  let (defs, toks) ← defClauses fixtureDefs (fields arg)
  let program ← assemble toks
  -- the program's own `fn(` functions are made before it runs too
  let program := program.map (install defs)
  let defs := match steps with
    | some n => defs.withRunSteps n
    | none => defs
  pure (renderResult (run fixtureNatives defs program fuel))

/-- Evaluate one row's expression to the string its `expected` column
    is compared with. -/
def eval (expr : String) (fuel : Nat := defaultFuel) : Except String String :=
  let (kind, arg) := match expr.splitOn " " with
    | [] => ("", "")
    | k :: rest => (k, " ".intercalate rest)
  match kind with
  | "int" => (int? arg).elim (throw s!"int {arg}") (fun n => pure (canon (.int n)))
  | "bigint" =>
    let cs := arg.toList
    let (neg, ds) := match cs with | '-' :: r => (true, r) | _ => (false, cs)
    if ds.isEmpty || !ds.all Char.isDigit then throw s!"bigint {arg}"
    else
      let n : Int := (ds.foldl (fun acc c => acc * 10 + (c.toNat - '0'.toNat)) 0 : Nat)
      pure (canon (.bigInt (if neg then -n else n)))
  | "bigdec" => (Decimal.ofString? arg).elim (throw s!"bigdec {arg}") (fun d => pure (canon (.bigDec d)))
  | "float" => (F64.ofString? arg).elim (throw s!"float {arg}") (fun f => pure (canon (.float f)))
  | "str" => pure (canon (.str arg))
  | "strx" => do
    let cs ← unescapeRow arg.toList
    pure (canon (.str (String.ofList cs)))
  | "atomx" => do
    let cs ← unescapeRow arg.toList
    pure (canon (.atom (String.ofList cs)))
  | "bool" => pure (canon (.bool (arg == "true")))
  | "none" => pure (canon .none)
  | "end" => pure (canon .endMark)
  | "closeparen" => pure (canon .closeParen)
  | "dispatchmod" => pure (canon (.dispatchMod (arg == "v")))
  | "typelit" => (typeLit? arg).elim (throw s!"typelit {arg}") (fun t => pure (canon (.typeLit t)))
  | "typedlist" =>
    match fields arg with
    | child :: elems => pure (canon (.typedList (token child) (elems.map token)))
    | [] => throw "typedlist needs a child"
  | "typedmap" =>
    match fields arg with
    | child :: entries =>
      let es := entries.map fun tok =>
        match tok.splitOn ":" with
        | k :: rest => (k, token (":".intercalate rest))
        | [] => (tok, Value.none)
      pure (canon (.typedMap (token child) es))
    | [] => throw "typedmap needs a child"
  | "list" => do
    let vs ← assemble (fields arg)
    pure (canon (.list vs false))
  | "run" => runRow arg none fuel
  | "runsteps" =>
    -- `runsteps N <program>`: the `run` row's program, on a run the host
    -- bounds at N steps, every scope's together (NUR529)
    match arg.splitOn " " with
    | n :: rest =>
      match n.toNat? with
      | some k =>
        if k == 0 then throw s!"runsteps {n}: the count must be a positive integer"
        else runRow (" ".intercalate rest) (some k) fuel
      | none => throw s!"runsteps {n}: the count must be a positive integer"
    | [] => throw "runsteps needs a count"
  | k => throw s!"unknown expression kind {k}"

end Boru.Corespec
