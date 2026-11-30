/-
  Boru.Core.FnSpec — a function's specification, read and installed.

  A function is WRITTEN as a list of triples — parameters, returns, body,
  one triple per overload — and this file is what the kernel makes of it
  (core/go `fn_def.go`, `fn_params.go`, and the install in
  `core_helpers.go`).

  THE READER. A parameter list is read left to right. A word `name:Type`
  is a named parameter, `name?:Type` an optional one, `name:Type/q` one
  that captures a written word as a name; a bare type name is an unnamed
  parameter; an Integer or a String written there is an unnamed parameter
  that admits exactly that value; `|` sets the forward barrier where it
  stands; `?` makes the parameter before it optional. A return is a type,
  or MORE than a type — a union, a literal — and then the type is what
  the lattice can say of it and the rest is a PATTERN the returned value
  must unify with.

  THE INSTALL. Binding a function by name COMPILES it: every optional
  parameter becomes extra signatures that call the function by that name
  with the parameter's type's base value in its place; each body is asked
  then, against the bindings of that moment, whether its frames record
  their entry state; and an older definition of the name whose parameter
  types it repeats is taken off first — a redefinition REPLACES, where two
  definitions of different types stack.

  What is here is what the corpus notation reaches. The reader's other
  arms — a `{name: Type}` pair written by the parser, a parenthesised
  annotation that has to be RUN, a type a program defined, a dotted
  annotation, generics — are not, and an input that needs one is answered
  `unmodelled` rather than guessed at.
-/
import Boru.Core.Engine
import Boru.Core.TypeInstall

namespace Boru.Core
namespace FnSpec

/-- The reader refuses with a reason; `unmodelled` marks an input outside
    what is specified here. -/
abbrev R := Except String

def unmodelled : R α := throw "unmodelled"

/-- THE WORD-NAME RULE (core/go `ValidateWordName`): not empty, not all
    `$`, not all `-`; the first character one of `a-z _ - $`, the rest
    `a-z 0-9 - _ $`. A parameter's name must meet it. -/
def validName (name : String) : Bool :=
  let cs := name.toList
  let lower (c : Char) : Bool := 'a' ≤ c && c ≤ 'z'
  let rest (c : Char) : Bool := lower c || ('0' ≤ c && c ≤ '9') || c == '-' || c == '_' || c == '$'
  match cs with
  | [] => false
  | first :: more =>
    !(cs.all (· == '$')) && !(cs.all (· == '-')) &&
    (lower first || first == '_' || first == '-' || first == '$') && more.all rest

/-- The parameter and return TYPE NAMES the single-word forms accept
    (core/go `lookupTypeNameInRegistry`): a builtin node's name. -/
def typeNamed (name : String) : R TypeId :=
  match resolveTypeName? name with
  | some t => pure t
  | none => throw s!"unknown type {name}"

/-- A name has the SHAPE of a type name when every `/`-part begins with a
    capital (core/go `looksLikeTypeName`): a misspelled type is an error,
    where a string that could never be one is a literal. -/
def looksLikeTypeName (name : String) : Bool :=
  !name.isEmpty && (name.splitOn "/").all fun part =>
    match part.toList with
    | c :: _ => c.isUpper
    | [] => false

/-- A NAME BOUND TO A TYPE (core/go `LookupDefType`, `ResolveDefType`).
    Bound to a bare type, the name is that type. Bound to any other type
    body — a union, a typed container, a function — it is `Any` with NO
    pattern: the binding is accepted as a declaration and enforces
    nothing (NUR411, as the kernel has it; the same union written in
    place is enforced). Bound to a value that is no type, or not bound,
    it names nothing. -/
def boundType (d : Defs) (name : String) : Option (TypeId × Option Value) :=
  match d.top? name with
  | some (.typeLit t) => some (t, none)
  | some (.newtype path) => some (path, none)
  -- a VALUE binding that holds a type a program minted names that type
  -- too: the node, with its membership rule
  | some (.named path body) => some (path, some (.named path body))
  | some (.disjunct _) | some (.enumOf _) | some (.negation _) | some (.bounded _ _ _ _ _) | some (.typedList _ _)
  | some (.typedMap _ _) | some (.fn _ _ _ _) => some (TAny, none)
  | _ => none

/-- A NAME THAT IS A TYPE BINDING (core/go `Registry.LookupTypeName`): the
    slot's type is the binding's NODE. For an alias that is the node it
    adopted; for a type the program minted it is the minted node, which
    the slot carries whole — its path as the type, and the node itself
    where a pattern would stand (`Sig.named?`). -/
def typeBound (d : Defs) (name : String) : Option (TypeId × Option Value) :=
  match d.typeNode? name with
  | some (.typeLit t) => some (t, none)
  -- a newtype is nominal: its path is the whole of the slot's type
  | some (.newtype path) => some (path, none)
  | some (.named path body) => some (path, some (.named path body))
  | _ => none

/-- A NAME IN A PATTERN, RESOLVED WHEN THE SPECIFICATION IS READ (the
    cascade core/go `ResolveSigChildParam` and `resolveSigFieldType`
    share). A type binding gives its declared content — but only where
    that content is itself a TYPE (a bare node, a union, a complement, a
    bounded scalar, a typed container, a function shape, a predicate). A
    name bound to a SINGLETON or to a list or map literal is left a name,
    and the pattern then admits nothing the type admits: as the kernel
    has it (NUR425). A builtin's name is the builtin. Any other name is
    left the WORD it was written as: the unifier's own resolution reads
    it, where the pattern is asked. -/
def resolveSigName (d : Defs) (w : WordInfo) : Value :=
  let builtin : Value := match resolveTypeName? w.name with | some t => .typeLit t | none => .word w
  match d.typeBody? w.name with
  | some body => if TypeInstall.isTypeBody body then body else builtin
  | none => builtin

/-- THE CHILD OF A TYPED CONTAINER IN A DECLARATION (core/go
    `ResolveSigChildParam`). A child written as a name is resolved when
    the specification is read (`resolveSigName`); a typed container as
    the child is read the same way; any other child stands as written. -/
def resolveSigChild (d : Defs) : Nat → Value → Value
  | 0, v => v
  | fuel + 1, v =>
    let child (c : Value) : Value :=
      match c with
      | .word w => resolveSigName d w
      | .typedList _ _ | .typedMap _ _ => resolveSigChild d fuel c
      | c => c
    match v with
    | .typedList c elems => .typedList (child c) elems
    | .typedMap c entries => .typedMap (child c) entries
    | v => v

/-- THE FIELDS OF A MAP PATTERN IN A DECLARATION (core/go
    `ResolveSigRecordFields`). A field written as a name is resolved when
    the specification is read (`resolveSigName`), and a map as the field
    is read the same way. Anything else — a literal value, a list, a
    typed container, a name that names no type — stands as written. -/
def resolveSigFields (d : Defs) : Nat → Value → Value
  | 0, v => v
  | fuel + 1, v =>
    match v with
    | .word w => resolveSigName d w
    | .map entries ev => .map (entries.map fun (k, x) => (k, resolveSigFields d fuel x)) ev
    | v => v

/-- A NAME BOUND TO A RECORD TYPE, AS A DECLARATION (core/go
    `ResolveSigType`, by `ResolveDefType`): the slot is `Map`, and the
    record's fields ride as the pattern — a plain map of the field types.
    A record type is nominal as a VALUE (nothing but a record unifies
    with it); as a declaration it is the shape of its instances. -/
def recordBound (d : Defs) (name : String) : Option (TypeId × Option Value) :=
  match d.typeBody? name with
  | some (.record fields) => some (TMap, some (.map fields false))
  -- an OPTIONS type: `Map`, and the options type itself as the pattern
  | some (.options fields) => some (TMap, some (.options fields))
  | _ => none

/-- THE TYPE OF A RECORD'S FIELD, AS IT IS WRITTEN (core/go
    `ResolveFieldType`). A capitalised name — a word, a string or an
    atom — bound to a type is that type's content where the content is
    itself a type, and the type's node where it is not (a singleton, a
    list or map literal's type); a WORD that names a builtin is the
    builtin; any other name stands as written. A union and a typed
    container have their names resolved. A plain list is RUN as code,
    which is not specified here. Anything else stands as written. -/
def resolveFieldType (d : Defs) (v : Value) : R Value :=
  let named (name : String) (isWord : Bool) : Value :=
    if !TypeInstall.isCapitalised name then v
    else
      match d.typeBody? name with
      | some body => if TypeInstall.isTypeBody body then body else (d.typeNode? name).getD v
      | none =>
        if isWord then (match resolveTypeName? name with | some t => .typeLit t | none => v) else v
  match v with
  | .word w => pure (named w.name true)
  | .str s => pure (named s false)
  | .atom s => pure (named s false)
  | .disjunct _ | .enumOf _ | .typedList _ _ | .typedMap _ _ => pure (resolveWordsDeepWith d.typeBody? v)
  | .list _ _ => unmodelled
  | v => pure v

/-- WHAT A DECLARATION RESOLVES TO (core/go `ResolveSigType`): the slot's
    type, and a pattern where the declaration says more than a type.

    A type is itself. A NAME is the type it names — a builtin, or a name
    bound to a type. A scalar is its family, and the scalar the pattern. A
    union is `Any`, and the union the pattern: no node of the lattice
    names it, so the pattern is the whole contract. A list or a map is
    its family with itself as the pattern. -/
def resolveSigType (d : Defs) : Value → R (TypeId × Option Value)
  | .typeLit t => pure (t, none)
  | .newtype path => pure (path, none)
  | v@(.named path _) => pure (path, some v)
  | .record fields => pure (TMap, some (.map fields false))
  | .options fields => pure (TMap, some (.options fields))
  | .word w =>
    match recordBound d w.name <|> typeBound d w.name with
    | some r => pure r
    | none =>
      match resolveTypeName? w.name with
      | some t => pure (t, none)
      | none =>
        match boundType d w.name with
        | some r => pure r
        -- a word is always a NAME: one that names no type is an error
        | none => throw s!"unknown type {w.name}"
  | .str s =>
    match recordBound d s <|> typeBound d s with
    | some r => pure r
    | none =>
      match resolveTypeName? s with
      | some t => pure (t, none)
      | none =>
        match boundType d s with
        | some r => pure r
        | none =>
          if looksLikeTypeName s then throw s!"unknown type {s}"
          else pure (TString, some (.str s))
  | .disjunct alts => pure (TAny, some (.disjunct alts))
  -- an enumeration the same: `Any`, with itself as the pattern
  | v@(.enumOf _) => pure (TAny, some v)
  -- a complement, like a union, is `Any` with itself as the pattern
  | v@(.negation _) => pure (TAny, some v)
  -- a bounded scalar written in place: the slot is its BASE, and the
  -- bounds ride as the pattern
  | v@(.bounded base _ _ _ _) => pure (base, some v)
  | .int n => pure (TInteger, some (.int n))
  | .float f => pure (TFloat, some (.float f))
  | .bool b => pure (TBoolean, some (.bool b))
  | v@(.list _ _) => pure (TList, some v)
  -- an XML ELEMENT written in place is no type the reader knows: `Any`,
  -- with no pattern — it constrains nothing (the same tail as a
  -- function shape's, NUR493)
  | .xml _ _ _ => pure (TAny, none)
  -- AN INSTANCE — of a class, of a resource type — written in place is
  -- no type the reader knows either: `Any`, with no pattern (the same
  -- tail)
  | .obj _ _ _ _ _ => pure (TAny, none)
  -- and so is a FLEXIBLE CONTAINER: where the plain list of the same
  -- members is a pattern at a `List` slot, the flexible one sits under
  -- `List`, is nothing the reader has an arm for, and constrains
  -- nothing (the same tail)
  | .flex _ _ => pure (TAny, none)
  -- and a PATH: a value the reader has no arm for (the same tail)
  | .pathon _ _ _ => pure (TAny, none)
  -- and a STORE
  | .store _ => pure (TAny, none)
  -- THE TYPES UNDER A BOUND, written in place (`Type of [Map]`): the
  -- slot is `Type`, and the bound rides as the pattern
  | v@(.typesUnder _ _) => pure (TType, some v)
  -- a TABLE TYPE written in place sits at `List`: the slot is `List`,
  -- and the table type rides as the pattern
  | v@(.table _) => pure (TList, some v)
  | v@(.typedList _ _) => pure (TList, some (resolveSigChild d (v.size + 1) v))
  | v@(.typedMap _ _) => pure (TMap, some (resolveSigChild d (v.size + 1) v))
  | v@(.map _ _) => pure (TMap, some (resolveSigFields d (v.size + 1) v))
  | .none => pure (TAny, none)
  -- A FUNCTION SHAPE, and a DEFERRED INSTANTIATION, written in place —
  -- what an annotation that is run may leave — are types the reader
  -- does not know: the slot is `Any`, with no pattern, and constrains
  -- nothing (core/go `ResolveSigType`'s tail; NUR493, as the kernel has
  -- it). Under a NAME the same shape is the slot's type and is asked.
  | .fnShape _ => pure (TAny, none)
  | .instRef _ _ => pure (TAny, none)
  -- a CLASS met as itself — an instantiation of a class schema an
  -- annotation left — is the slot's type: its instances are taken
  | .classType path _ _ _ _ => pure (path, none)
  -- a SUGAR MARKER that was not lowered to a type is no type the reader
  -- knows: `Any`, with no pattern (the same tail)
  | .sugar _ _ _ _ _ _ _ => pure (TAny, none)
  -- A REACH is not run here and is no type the reader knows: `Any`, by
  -- the same tail. A dotted type is read where it is a parameter list's
  -- own element (`parseParamsWith`) — and nowhere else: among the returns
  -- it constrains nothing (NUR504, as the kernel has it)
  | .reach _ _ _ _ => pure (TAny, none)
  -- a TEMPLATE is not run here either, and is no type: `Any`, the tail
  | .interp _ => pure (TAny, none)
  | .xmlInterp _ _ _ _ => pure (TAny, none)
  | _ => unmodelled

/-- One element of a parameter list as it is read, with the state the
    list carries: the parameters so far, newest last, and the barrier. -/
structure Params where
  params : List Param := []
  barrier : Option Nat := none

/-- Split `name:Type` at its first colon — a colon that is not the first
    character. -/
def splitColon (s : String) : Option (String × String) :=
  match s.splitOn ":" with
  | name :: rest@(_ :: _) => if name.isEmpty then none else some (name, ":".intercalate rest)
  | _ => none

def stripSuffix (s suffix : String) : Option String :=
  if s.endsWith suffix then some (String.ofList (s.toList.take (s.length - suffix.length))) else none

/-- HOW A SPECIFICATION RUNS AN EXPRESSION: a program, in the bindings
    it is read under, to what it leaves and the bindings it left. -/
abbrev Run := List Value → Defs → Except BoruError (List Value × Defs)

/-- A TYPE WRITTEN AS AN EXPRESSION IS RUN (core/go `EvalSigTypeExpr`).
    A paren expression in a pair's type slot, or among the returns, is
    run as the group it is, where the specification is read — so it may
    instantiate a schema, or build a union — and must leave ONE value:
    the type. An error in it, and any other count of values, is the
    specification's error. Anything else is the type as written. With
    nothing to run it by, an expression is outside the model.

    A SUGAR MARKER in the slot — `t:Map/t`, `b:Box<Integer>` — is lowered
    first, to its use, and where that is ONE token the token is the
    annotation: the paren expression a bound and a generic lower to is
    then run, and a role's word is read as any word is. A marker that
    lowers to more than one token, or cannot be lowered, stays as it is —
    and constrains nothing (`resolveSigType`). -/
def evalAnnotation (run : Option Run) (d : Defs) (v : Value) : R (Value × Defs) :=
  let v := match v with
    | .sugar _ _ _ _ _ _ _ => (match Sugar.expansion d false v with | .ok [tok] => tok | _ => v)
    | v => v
  match v with
  | .parenExpr items =>
    match run with
    | none => unmodelled
    | some run =>
      match run (.openParen :: items ++ [.closeParen]) d with
      | .ok ([v], d') => pure (v, d')
      | .ok _ => throw "type annotation must produce one type"
      | .error e => if e.code == "unmodelled" then unmodelled else throw s!"invalid type: {e.code}"
  | v => pure (v, d)

/-- READ A PARAMETER LIST (core/go `ParseFnParams`). The bindings are
    threaded through: an annotation that is run may leave them changed. -/
def parseParamsWith (run : Option Run) (d : Defs) : List Value → Params → R (Params × Defs)
  | [], acc => pure (acc, d)
  | elem :: rest, acc =>
    let add (p : Param) : R (Params × Defs) := parseParamsWith run d rest { acc with params := acc.params ++ [p] }
    match elem with
    | .word w =>
      if w.name == "?" then
        -- the parameter BEFORE it is optional
        let ps := match acc.params.reverse with
          | .mk n t pat q ta _ raw :: before => (Param.mk n t pat q ta true raw :: before).reverse
          | [] => []
        parseParamsWith run d rest { acc with params := ps }
      else if w.name == "|" || w.name == "__SB" then
        parseParamsWith run d rest { acc with barrier := some acc.params.length }
      else
        match splitColon w.name with
        | some (rawName, rawType) =>
          let (name, optional) := match stripSuffix rawName "?" with
            | some n => (n, true)
            | none => (rawName, false)
          let (typeName, quote) := match stripSuffix rawType "/q" with
            | some t => (t, true)
            | none => (rawType, false)
          if !validName name then throw s!"invalid parameter name {name}"
          else
            -- a builtin's name, or a name the program bound as a TYPE
            match (resolveTypeName? typeName).map (·, none) <|> typeBound d typeName with
            | some (t, node) => add (.mk name t node quote false optional {})
            | none =>
              -- `name:kw/q`, where `kw` names no type: a KEYWORD slot — it
              -- admits exactly the written word `kw`
              if quote then add (.mk name TAtom (some (.atom typeName)) true false optional {})
              else throw s!"unknown type {typeName}"
        | none =>
          -- a bare type name: an unnamed parameter
          match (resolveTypeName? w.name).map (·, none) <|> typeBound d w.name with
          | some (t, node) => add (.mk "" t node false false false {})
          | none => throw s!"unknown type {w.name}"
    | .typeLit t => add (.mk "" t none false false false {})
    | .int n => add (.mk "" TInteger (some (.int n)) false false false {})
    | .bool b => add (.mk "" TBoolean (some (.bool b)) false false false {})
    | .str s => add (.mk "" TString (some (.str s)) false false false {})
    -- a map written here is an unnamed Map parameter with the map as its
    -- pattern (the parser's own `{name: Type}` pair is another thing, and
    -- is not reached)
    | v@(.map _ _) | v@(.typedMap _ _) => do
      let (t, pat) ← resolveSigType d v
      add (.mk "" t pat false false false {})
    -- THE PAIR `name: Type` — the parser's own form of a named
    -- parameter, of which the word `name:Type` is the spelling a
    -- tokenizer without pairs hands over. Its type may be more than a
    -- name: a typed container, a map shape, a union, a value the slot
    -- admits exactly. A name ending in `?` is OPTIONAL; and so is a
    -- parameter whose type is a union with `None` among its
    -- alternatives, which is then typed by the first that is not. A
    -- type written as an EXPRESSION is run first (`evalAnnotation`).
    | .pairs [(rawName, rawType)] => do
      let (name, optional) := match stripSuffix rawName "?" with
        | some n => (n, true)
        | none => (rawName, false)
      let (typeVal, d) ← evalAnnotation run d rawType
      -- AN OPTIONAL PARAMETER TYPED BY A UNION KEEPS ONE ALTERNATIVE:
      -- the first that is not `None` — whether `None` among them made it
      -- optional, or the name's `?` did. The others are dropped, and the
      -- parameter no longer takes them (NUR495, as the kernel has it)
      let (typeVal, optional) := match typeVal with
        | .disjunct alts | .enumOf alts =>
          if optional || alts.any (fun (a : Value) => a.isNoneShape) then
            ((alts.find? fun (a : Value) => !a.isNoneShape).getD typeVal, true)
          else (typeVal, optional)
        | v => (v, optional)
      match typeVal with
      | .parenExpr _ => unmodelled
      -- `name: Type/q` — a CAPTURED NAME, as the word `name:Type/q` is:
      -- the slot takes the word written there as an atom; and where the
      -- atom names no type, `name: kw/q` is a KEYWORD slot, which admits
      -- exactly the word `kw`
      | .atom typeName =>
        if !validName name then throw s!"invalid parameter name {name}"
        else
          let p : Param := match (resolveTypeName? typeName).map (·, none) <|> typeBound d typeName with
            | some (t, node) => .mk name t node true false optional {}
            | none => .mk name TAtom (some (.atom typeName)) true false optional {}
          parseParamsWith run d rest { acc with params := acc.params ++ [p] }
      | v => do
        let (t, pat) ← resolveSigType d v
        if !validName name then throw s!"invalid parameter name {name}"
        parseParamsWith run d rest { acc with params := acc.params ++ [.mk name t pat false false optional {}] }
    | .pairs _ => throw "parameter map must have exactly one key"
    -- AN ATOM WITH NO NAME BEFORE IT (`Type/q`, `kw/q`) is the same two
    -- slots unnamed: one that captures the word written there, typed by
    -- the type the atom names; or, where it names none, a keyword slot
    | .atom typeName =>
      match (resolveTypeName? typeName).map (·, none) <|> typeBound d typeName with
      | some (t, node) => add (.mk "" t node true false false {})
      | none => add (.mk "" TAtom (some (.atom typeName)) true false false {})
    -- an expression with no name before it is not run: it is refused
    -- (NUR409, as the kernel has it)
    -- A DOTTED TYPE (core/go `dottedParamType`): a reach whose receiver
    -- is one word — or one pair, `name: word`, a NAMED parameter — and
    -- whose keys are all written out. The word's binding is reached into
    -- by the same chain a bare `m.a.b` runs, and what is reached must be
    -- a bare type: the parameter's. Anything else is no parameter.
    | .reach [recv] strict keys _ =>
      let computed := keys.any fun k => match k with | .parenExpr _ => true | _ => false
      let who : Option (String × String) := match recv with
        | .word w => some ("", w.name)
        | .pairs [(k, .word w)] => if validName k then some (k, w.name) else none
        | _ => none
      match who, keys.isEmpty || computed with
      | some (pname, baseWord), false =>
        match d.top? baseWord, run with
        | none, _ => throw "invalid parameter"
        | some _, none => unmodelled
        | some base, some run =>
          let chain := (strict.zip keys).flatMap fun (st, k) =>
            [Value.word { name := if st then "dotr" else "dot" }, k]
          match run (.openParen :: base :: chain ++ [.closeParen]) d with
          | .ok (vs, _) =>
            (match vs.getLast? with
             | some v =>
               (match v.bareType? with
                | some t => if v.isTypeLiteral then add (.mk pname t none false false false {}) else throw "invalid parameter"
                | none => throw "invalid parameter")
             | none => throw "invalid parameter")
          | .error e => if e.code == "unmodelled" then unmodelled else throw "invalid parameter"
      | _, _ => throw "invalid parameter"
    | _ => throw "invalid parameter"

/-- THE ELEMENTS OF A LIST-FAMILY VALUE (core/go `AsList`): a list's
    elements, and a TYPED list's retained ones. Every part of a
    specification that may be a list is read through this: `[: Integer 7 ]`
    as a body is the body `7`, and as a parameter list the one parameter
    `7`. -/
def listElems? : Value → Option (List Value)
  | .list elems _ => some elems
  | .typedList _ elems => some elems
  | .quoted v => listElems? v
  | _ => none

/-- A named return — `name:Type` — is its type (core/go
    `unwrapNamedReturn`). -/
def unwrapNamedReturn : Value → R Value
  | .word w =>
    match splitColon w.name with
    | some (name, type) =>
      if validName name then pure (.word { name := type }) else throw s!"invalid return name {name}"
    | none => pure (.word w)
  -- the pair `name: Type` is its type too
  | .pairs [(name, inner)] => if validName name then pure inner else throw s!"invalid return name {name}"
  | .pairs _ => throw "return map must have exactly one key"
  | v => pure v

/-- The parameter list, read with nothing to run an annotation by. -/
def parseParams (d : Defs) (elems : List Value) (acc : Params) : R Params :=
  (·.1) <$> parseParamsWith none d elems acc

/-- READ THE RETURNS (core/go `ParseFnReturns`): a list of declarations,
    or one declaration standing alone. A declaration written as an
    expression is run, as a parameter's type is. -/
def parseReturnsWith (run : Option Run) (d : Defs) (output : Value) :
    R ((List TypeId × List (Option Value)) × Defs) :=
  let slots : List Value := (listElems? output).getD [output]
  do
    let (resolved, d) ← slots.foldlM (init := (([] : List (TypeId × Option Value)), d)) fun (acc, d) slot => do
      let v ← unwrapNamedReturn slot
      let (v, d) ← evalAnnotation run d v
      match v with
      | .parenExpr _ => unmodelled
      | v => do pure (acc ++ [← resolveSigType d v], d)
    let pats := resolved.map (·.2)
    pure ((resolved.map (·.1), if pats.all Option.isNone then [] else pats), d)

/-- READ A SPECIFICATION (core/go `ParseFnDef`): triples of parameters,
    returns and a body, one signature each. A part that is not a list
    stands for the list of itself. -/
def parseTriplesWith (run : Option Run) (d : Defs) : List Value → R (List Sig × Defs)
  | input :: output :: body :: rest => do
    let inputElems := (listElems? input).getD [input]
    let (ps, d) ← parseParamsWith run d inputElems {}
    let ((returns, pats), d) ← parseReturnsWith run d output
    let bodyElems := (listElems? body).getD [body]
    let sig := Sig.mk ps.params returns (ps.barrier.getD ps.params.length)
      (.boru bodyElems [] false none pats []) false
    let (sigs, d) ← parseTriplesWith run d rest
    pure (sig :: sigs, d)
  | _ => pure ([], d)

/-- The specification, read with nothing to run an annotation by. -/
def parseTriples (d : Defs) (elems : List Value) : R (List Sig) :=
  (·.1) <$> parseTriplesWith none d elems

/-! ## The install -/

/-- A TYPE'S BASE VALUE (core/go `BaseValue`): what an omitted optional
    parameter is given. A type with none cannot be omitted. -/
def baseValue (t : TypeId) : Option Value :=
  if conforms t TInteger then some (.int 0)
  else if conforms t "Scalar/Number/Float" then some (.float (F64.zero false))
  else if conforms t "Scalar/Number" then some (.int 0)
  else if conforms t TString then some (.str "")
  else if conforms t TBoolean then some (.bool false)
  else if conforms t TList then some (.list [] false)
  else if conforms t TMap then some (.map [] false)
  else if conforms t TNone then some (.typeLit TNone)
  else if conforms t TAtom then some (.atom "")
  else none

/-- Every way of choosing which of `n` things to leave out, but for
    leaving none out — in the kernel's order: the choices counted in
    binary, the first thing the lowest bit. -/
def omissions (n : Nat) : List (List Bool) :=
  (List.range (2 ^ n - 1)).map fun i =>
    (List.range n).map fun bit => ((i + 1) / 2 ^ bit) % 2 == 1

/-- EXPAND THE OPTIONAL PARAMETERS (core/go `ExpandOptionalSigs`). The
    signature stays; and for every choice of optional parameters to leave
    out there is one more, of the remaining parameters, whose body CALLS
    THE FUNCTION BY NAME: each parameter left out is its type's base
    value, each one kept is read back — by its name, or, unnamed, from
    the args list by position. A choice whose base value the parameter's
    own pattern refuses, or whose type has no base value, adds nothing. -/
def expandOptional (name : String) (s : Sig) : List Sig :=
  match s with
  | .mk params returns barrier (.boru _ captured anonymous _ rpats gen) full =>
    let optIdx := (params.zipIdx.filter fun (p, _) => p.optional).map (·.2)
    let extra := (omissions optIdx.length).filterMap fun choice =>
      let omitted (i : Nat) : Bool :=
        ((optIdx.zip choice).any fun (j, out) => j == i && out)
      let kept := (params.zipIdx.filter fun (_, i) => !omitted i).map (·.1)
      -- the call's arguments, in the signature's order
      let rec args : List (Param × Nat) → Nat → Option (List Value)
        | [], _ => some []
        | (p, i) :: more, present =>
          if omitted i then
            match baseValue p.type with
            | some v =>
              -- a parameter of a NAMED type is given its type's base value
              -- unasked: the type's own rule is not consulted (NUR420)
              if (match p.pattern with
                  | some (.named _ _) => true
                  | some pat => unifies v pat
                  | none => true) then
                (args more present).map (v :: ·)
              else none
            | none => none
          else
            let here : List Value :=
              if !p.name.isEmpty then [.word { name := p.name }]
              else [.openParen, .word { name := "args" }, .atom (toString present),
                    .word { name := "dot" }, .closeParen]
            (args more (present + 1)).map (here ++ ·)
      match args params.zipIdx 0 with
      | some call =>
        some (Sig.mk (kept.map fun p => .mk p.name p.type p.pattern false false false {}) returns
          (min barrier kept.length)
          (.boru (.word { name := name } :: call) captured anonymous none rpats gen) full)
      | none => none
    s :: extra
  | s => [s]

/-- Two definitions OVERLAP when some signature of one has the parameter
    types of some signature of the other, position by position (core/go
    `FnDefsOverlap`). Names, returns and bodies do not enter into it. -/
def overlap (a b : List Sig) : Bool :=
  a.any fun sa => b.any fun sb =>
    sa.arity == sb.arity && (sa.params.zip sb.params).all fun (pa, pb) => pa.type == pb.type

/-- INSTALL A DEFINITION (core/go `InstallDef`). A value that is not a
    function is bound — a class under the binding's name (`bindValue`). A function is COMPILED under the name: an older
    definition of the name that it overlaps is taken off — unless it is a
    host word's, which is locked and stays — its optional
    parameters are expanded, and each body is asked — now — whether its
    frames record their entry state. A host function is bound under the
    name as it is. -/
def install (d : Defs) (name : String) : Value → Defs
  | .fn _ sigs ident pred =>
    let isBoru (s : Sig) : Bool := match s with | .mk _ _ _ (.boru _ _ _ _ _ _) _ => true | _ => false
    -- a redefinition REPLACES: the entries of the name it overlaps go —
    -- but for a HOST word's, whose signatures are locked (core/go
    -- `hasLockedSig`): a function defined over a host word of the same
    -- parameter types stacks on it, and unbinding it shows the word
    let locked (oldSigs : List Sig) : Bool :=
      oldSigs.any fun s => match s with | .mk _ _ _ (.native _) _ => true | _ => false
    let kept := (d.stack name).filter fun old =>
      match old with
      | .fn _ oldSigs _ _ => locked oldSigs || !(overlap oldSigs sigs)
      | _ => true
    let d := if kept.length == (d.stack name).length then d
      else kept.reverse.foldl (fun acc v => acc.push name v) (d.popTo name 0)
    let compiled := (sigs.flatMap fun s => if isBoru s then expandOptional name s else [s]).map fun s =>
      match s with
      | .mk ps rs b (.boru body captured anonymous _ rpats gen) full =>
        Sig.mk ps rs b (.boru body captured anonymous (some (bodyNeedsFrameState d body)) rpats gen) full
      | s => s
    d.push name (.fn name compiled ident pred)
  -- A FUNCTION SHAPE is no value to bind: `def name shape` REMOVES — for
  -- each entry of the shape, the most recent definition of the name with
  -- a signature of exactly those parameter and return types goes (core/go
  -- `UninstallFnSigs`). A host word's definition is locked, and stays
  | .fnShape specs => specs.foldl (fun d spec => d.removeMatching name spec) d
  -- a type directly under Function is taken for a function with nothing
  -- to install: the name is NOT bound (NUR442, as the kernel has it)
  | v => if v.bindsNothing then d else d.bindValue name v

end FnSpec
end Boru.Core
