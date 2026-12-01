/-
  Boru.Corespec.Fixture — the fixture vocabulary of core/spec.

  A bare kernel registry has no words. The corpus's runners register a
  handful — each one the smallest word that reaches one dispatch shape —
  so the step loop, matching and dispatch are exercised with no word
  library. This is the same vocabulary core/go/corespec_test.go and
  core/ts/src/corespec.test.ts declare, written a third time on purpose:
  the runners share no code, so a bug in one cannot hide in another.
-/
import Boru.Core.FnSpec
import Boru.Core.TypeInstall
import Boru.Core.Make
import Boru.Core.Generic
import Boru.Core.Equal

namespace Boru.Corespec
open Boru.Core

private def p (name : String) (type : TypeId) (pattern : Option Value := none)
    (quote : Bool := false) (typeArg : Bool := false) (raw : Raw := {}) : Param :=
  .mk name type pattern quote typeArg false raw

private def word (name : String) (params : List Param) (returns : List TypeId) (barrier : Nat)
    (fullStack : Bool := false) : String × Value :=
  (name, .fn name [.mk params returns barrier (.native name) fullStack] 0 false)

private def asInt (v : Value) : Int :=
  match v.untag with
  | .int n => n
  | _ => 0

/-- READ ONE KEY OF A RECEIVER (the fixture's `dot` and `dotr`): a map's
    member by name — an atom's, or a string — a list's element by
    index, and an INSTANCE's field by name. What is not there is `none`, or — strict — a refusal. -/
private def dotRead (word : String) (strict : Bool) (key recv : Value) : Except BoruError Value :=
  let missing : Except BoruError Value :=
    if strict then throw { code := "fixture_no_key", detail := word ++ ": nothing there" } else pure .none
  let name : String := match key.untag with
    | .atom n => n
    | .str s => s
    | _ => ""
  let found (entries : List (String × Value)) : Except BoruError Value :=
    match entries.lookup name with
    | some v => pure v
    | none => missing
  match recv.untag.unflex with
  | .list xs _ | .typedList _ xs =>
    (match key.untag with
     | .int i => if i < 0 then missing else (match xs[i.toNat]? with | some v => pure v | none => missing)
     | _ => missing)
  | .map entries _ | .pairs entries | .typedMap _ entries => found entries
  | .obj _ _ _ _ fields => found fields
  | _ => missing

/-- A STORE, READ FOR DEEP EQUALITY (core/go `storeDeepEqual`): in its
    place an instance of `Store` holding the entries the store answers
    for, read from its layers now — at every depth, inside every value
    deep equality reads into: a list, a map, a flexible or a typed
    container, an instance's fields. -/
def storeView (d : Defs) : Nat → Value → Value
  | 0, v => v
  | n + 1, v =>
    match v with
    | .store id => .obj "Ideal/Store" "Store" 0 0 ((Store.visible d id).map fun (k, x) => (k, storeView d n x))
    | .list es e => .list (es.map (storeView d n)) e
    | .map es e => .map (es.map fun (k, x) => (k, storeView d n x)) e
    | .pairs es => .pairs (es.map fun (k, x) => (k, storeView d n x))
    | .flex i x => .flex i (storeView d n x)
    | .typedList c es => .typedList c (es.map (storeView d n))
    | .typedMap c es => .typedMap c (es.map fun (k, x) => (k, storeView d n x))
    | .obj p nm c i fs => .obj p nm c i (fs.map fun (k, x) => (k, storeView d n x))
    | .quoted x => .quoted (storeView d n x)
    | v => v

/-- The fixture words, as bindings. -/
def fixtureDefs : Defs :=
  [ word "addq" [p "a" TInteger, p "b" TInteger] [TInteger] 2,
    word "negq" [p "a" TInteger] [TInteger] 1,
    word "pairq" [p "a" TInteger] [TInteger, TInteger] 1,
    -- STACK form: both operands come off the stack
    word "sumq" [p "a" TInteger, p "b" TInteger] [TInteger] 0,
    word "boomq" [p "a" TAny] [TAny] 1,
    -- a concrete-scalar PATTERN: matches the Integer 7 and nothing else
    word "patq" [p "n" TInteger (pattern := some (.int 7))] [TInteger] 1,
    word "dupq" [p "a" TAny] [TAny, TAny] 1,
    word "__pa" [] [] 0,
    -- `/q` over an Atom slot: the written word is captured as a name
    word "undef" [p "n" TAtom (quote := true)] [] 1,
    -- binds a name AT RUN TIME, so a function's body can make a
    -- definition of its own; and the same binding under a name the frame
    -- analysis does not know as a binding word
    word "def" [p "n" TAtom (quote := true), p "v" TAny] [] 2,
    -- the function a written specification describes, as the reader
    -- leaves it
    word "fn" [p "spec" TList] [TFunction] 1,
    word "bindq" [p "n" TAtom (quote := true), p "v" TAny] [] 2,
    -- `/q` over an Any slot: the raw word already fills the slot
    word "qanyq" [p "n" TAny (quote := true)] [TAny] 1,
    word "bothq" [p "a" TAny, p "b" TAny] [TAny] 2,
    -- a TYPE-ARG slot
    word "tyq" [p "t" TAny (typeArg := true)] [TAny] 1,
    -- the RAW-CAPTURE slots: a pending list handed over unevaluated, a
    -- pending map, a paren expression captured as code, any form captured
    -- as it stands; and the raw slot second of two
    word "rawlq" [p "x" TAny (raw := { list := true })] [TAny] 1,
    word "rawmq" [p "x" TAny (raw := { map := true })] [TAny] 1,
    word "rawpq" [p "x" TAny (raw := { paren := true })] [TList] 1,
    word "formq" [p "x" TAny (raw := { form := true })] [TList] 1,
    word "raw2q" [p "a" TAny, p "b" TAny (raw := { list := true })] [TList] 2,
    word "form2q" [p "a" TAny, p "b" TAny (raw := { form := true })] [TList] 2,
    -- a SPLICE MARKER of the argument: handed back, it is at the pointer
    -- with nothing waiting for it, and fires
    word "spliceq" [p "v" TAny] [TAny] 1,
    -- THE PATTERN'S PENDING OPERAND: a pattern that reads contents — a
    -- map that must hold a:1, a list of Integers — on an ordinary slot,
    -- and on a slot that takes its operand raw
    word "mpatq" [p "x" TMap (pattern := some (.map [("a", .int 1)] false))] [TAny] 1,
    word "rawmpatq" [p "x" TMap (pattern := some (.map [("a", .int 1)] false)) (raw := { map := true })] [TAny] 1,
    word "lpatq" [p "x" TList (pattern := some (.typedList (.typeLit TInteger) []))] [TAny] 1,
    word "rawlpatq" [p "x" TList (pattern := some (.typedList (.typeLit TInteger) [])) (raw := { list := true })] [TAny] 1,
    -- a TYPE-LITERAL pattern on a stack slot
    word "tpatq" [p "v" TAny (pattern := some (.typeLit TInteger))] [TInteger] 0,
    word "unifyq" [p "a" TAny, p "b" TAny] [TBoolean] 2,
    -- unifyq's VALUE half: the meet itself, or `fixture_no_meet`
    word "meetq" [p "a" TAny, p "b" TAny] [TAny] 2,
    -- the DRIVEN-LOOP fixture: an iteration per element, the element the
    -- region's one inert input, everything a region leaves collected
    word "eachq" [p "xs" TList, p "body" TList] [TList] 2,
    -- the CALL REGION fixture: a driven loop of one round whose residual
    -- is the word's own results
    word "callq" [p "x" TAny, p "body" TList] [] 2,
    -- the COUNTED and CONDITIONAL loop fixtures: a mark, a body, and a
    -- move that replays it — on the caller's own stack
    word "forq" [p "n" TInteger, p "body" TList] [] 2,
    word "rangeq" [p "start" TInteger, p "end" TInteger, p "step" TInteger, p "body" TList] [] 4,
    word "whileq" [p "cond" TList, p "body" TList] [] 2,
    -- the `if` continuation, and the plain mark and move
    word "ifq" [p "cond" TList, p "then" TList, p "else" TList] [] 3,
    word "replayq" [p "body" TList] [] 1,
    -- the ARGS STACK: the arguments of the call the word runs in
    word "argsq" [] [TList] 0,
    -- the FLOW SIGNALS: break and continue
    word "breakq" [] [] 0,
    word "contq" [] [] 0,
    -- the CLOSURE fixture: build an anonymous one-parameter function at
    -- run time, where the capture analysis runs
    word "afn" [p "param" TAtom (quote := true), p "body" TList] ["Type/Function"] 2,
    -- `macq [params] [body]` builds a MACRO, as the language layer's
    -- `macro` does; `mexq p( mac operand… )` is `macroexpand`
    word "macq" [p "spec" TList] ["Type/Function"] 1,
    word "mexq" [p "form" TAny (raw := { form := true })] [TList] 1,
    -- an anonymous function of NO parameters, and the application mark
    word "afn0q" [p "body" TList] ["Type/Function"] 1,
    word "applyq" [p "f" TAny] [TAny] 1,
    -- the FULL-STACK fixture
    word "depthq" [] [] 0 (fullStack := true),
    -- the TYPE installer: `typeq Name body` defines a type, as a
    -- capitalised `def` does in the language above the core
    word "typeq" [p "n" TAtom (quote := true), p "body" TAny] [] 2,
    -- the NOMINAL NEWTYPE: `refineq Base` mints the anonymous subtype a
    -- bare `refine Base` makes, and `tagq T v` is the typed bind's
    -- construction — the value, tagged with the newtype
    word "refineq" [p "base" TAny (typeArg := true)] [TAny] 1,
    word "tagq" [p "t" TAny (typeArg := true), p "v" TAny] [TAny] 2,
    -- the COMPLEMENT of a type: the kernel's `tnot`
    word "notq" [p "t" TAny] [TAny] 1,
    -- a FUNCTION SHAPE: input/output pairs
    word "fnsig" [p "spec" TList] [TAny] 1,
    word "recq" [p "fields" TList] [TAny] 1,
    word "tableq" [p "record" TAny] [TAny] 1,
    -- TYPE PARAMETERS for the constructor that follows, and the
    -- instantiation of the generic schema it builds
    word "genq" [p "params" TList] [] 1,
    word "ofq" [p "schema" TAny (typeArg := true), p "args" TList] [TAny] 2,
    -- a parameter's spec inside a `genq` entry: the bound, or the
    -- default, is collected forward; the placeholder — or the spec
    -- `extendsq` left — comes from the stack
    word "extendsq" [p "bound" TAny, p "param" TType (typeArg := true)] ["Type/GenParam"] 1,
    ("defaultq", .fn "defaultq"
      [.mk [p "d" TAny, p "spec" "Type/GenParam"] ["Type/GenParam"] 1 (.native "defaultq") false,
       .mk [p "d" TAny, p "param" TType (typeArg := true)] ["Type/GenParam"] 1 (.native "defaultq") false] 0 false),
    -- a SURFACE, and the declaration that a type exposes one
    word "surfq" [p "schema" TAny] [TAny] 1,
    word "exposesq" [p "surface" TAny, p "type" TAny] [] 2,
    -- `make`, as the shipped word registers it: the kernel's SIX
    -- handlers, each under its signature and in the shipped order — a
    -- scalar target with options, an Ideal target over a map, a Node
    -- target, a scalar target, the three-operand form with an options
    -- map, and the general dispatcher. The first four take a TYPE first
    ("makeq", .fn "makeq"
      [.mk [p "" "Scalar" (typeArg := true), p "" TMap, p "" TAny] [TAny] 3 (.native "makeq.scalarOpts") false,
       .mk [p "" "Ideal" (typeArg := true), p "" TMap] [TAny] 2 (.native "makeq.obj") false,
       .mk [p "" TNode (typeArg := true), p "" TAny] [TAny] 2 (.native "makeq.node") false,
       .mk [p "" "Scalar" (typeArg := true), p "" TAny] [TAny] 2 (.native "makeq.scalar") false,
       .mk [p "" TAny, p "" TAny, p "" TMap] [TAny] 3 (.native "makeq.opts") false,
       .mk [p "" TAny, p "" TAny] [TAny] 2 (.native "makeq") false] 0 false),
    word "classq" [p "fields" TAny] [TAny] 1,
    word "subq" [p "fields" TAny, p "parent" TAny] [TAny] 2,
    -- a function DECLARED a predicate: `fnpred`'s mark
    word "fnpredq" [p "f" TAny] [TAny] 1,
    -- the BOUNDED-SCALAR constructors: a bound and a scalar type — the
    -- dependent signature the shipped `gt`, `gte`, `lt` and `lte` carry,
    -- whose two parameters have no names — and `between`, both bounds at
    -- once
    word "gtq" [p "" "Scalar", p "" "Scalar" (typeArg := true)] ["Scalar"] 2,
    word "gteq" [p "" "Scalar", p "" "Scalar" (typeArg := true)] ["Scalar"] 2,
    word "ltq" [p "" "Scalar", p "" "Scalar" (typeArg := true)] ["Scalar"] 2,
    word "lteq" [p "" "Scalar", p "" "Scalar" (typeArg := true)] ["Scalar"] 2,
    word "betweenq" [p "lo" "Scalar", p "hi" "Scalar", p "t" "Scalar" (typeArg := true)] ["Scalar"] 3,
    -- `ofq` in the shipped word's own shape — `Box of [Integer]`: the
    -- argument list forward, the schema from the stack — which is the
    -- shape the sugar markers lower to
    word "ofiq" [p "args" TList, p "schema" TAny (typeArg := true)] [TAny] 1,
    -- `dot` and `dotr`: the two words a REACH lowers to, by the names the
    -- kernel itself writes — `m.a` is `( m dot a )`, `m!.a` is `( m dotr
    -- a )`. The key forward, a bare word there taken as the NAME it is;
    -- the receiver from the stack: a map read by name, a list by index
    -- THE TWO EQUALITIES AND THE ORDER, over the kernel's own handlers
    -- (`EqHandler`, `NeqHandler`, `DeqHandler`, `CmpHandler`,
    -- `TcmpHandler`), with the shipped words' signature: two operands of
    -- any type, both collectable forward
    word "eqq" [p "b" TAny, p "a" TAny] [TBoolean] 2,
    word "neqq" [p "b" TAny, p "a" TAny] [TBoolean] 2,
    word "deqq" [p "b" TAny, p "a" TAny] [TBoolean] 2,
    word "cmpq" [p "b" TAny, p "a" TAny] [TInteger] 2,
    word "tcmpq" [p "b" TAny, p "a" TAny] [TInteger] 2,
    ("dot", .fn "dot"
      [.mk [p "key" TAtom (quote := true), p "recv" TMap] [TAny] 1 (.native "dot") false,
       .mk [p "key" TString, p "recv" TMap] [TAny] 1 (.native "dot") false,
       .mk [p "key" TInteger, p "recv" TList] [TAny] 1 (.native "dot") false,
       -- an INSTANCE's field by name: a class's, a resource's
       .mk [p "key" TAtom (quote := true), p "recv" "Ideal"] [TAny] 1 (.native "dot") false,
       .mk [p "key" TString, p "recv" "Ideal"] [TAny] 1 (.native "dot") false] 0 false),
    ("dotr", .fn "dotr"
      [.mk [p "key" TAtom (quote := true), p "recv" TMap] [TAny] 1 (.native "dotr") false,
       .mk [p "key" TString, p "recv" TMap] [TAny] 1 (.native "dotr") false,
       .mk [p "key" TInteger, p "recv" TList] [TAny] 1 (.native "dotr") false,
       -- an INSTANCE's field by name: a class's, a resource's
       .mk [p "key" TAtom (quote := true), p "recv" "Ideal"] [TAny] 1 (.native "dotr") false,
       .mk [p "key" TString, p "recv" "Ideal"] [TAny] 1 (.native "dotr") false] 0 false),
    -- `enum [a b c]`: an enumeration of a list's elements
    word "enumq" [p "members" TList] [TAny] 1,
    -- the two flexible-container conversions: `flex` and `node`
    word "flexq" [p "v" TAny] [TAny] 1,
    word "nodeq" [p "v" TAny] [TAny] 1,
    -- THE STORES (lang's `context`, and `set`, `del`, `get` and `convert
    -- Map` on a Store, over the kernel's primitives): the current context
    -- store; a copy-on-write write and delete; a key's value, `none` where
    -- absent; the keys and values a store answers for; its keys alone
    word "ctxq" [] ["Ideal/Store"] 0,
    ("ssetq", .fn "ssetq"
      [.mk [p "key" TAtom (quote := true), p "val" TAny, p "store" "Ideal/Store"] [TAny] 3 (.native "ssetq") false,
       .mk [p "key" TString, p "val" TAny, p "store" "Ideal/Store"] [TAny] 3 (.native "ssetq") false,
       .mk [p "key" TInteger, p "val" TAny, p "store" "Ideal/Store"] [TAny] 3 (.native "ssetq") false] 0 false),
    ("sdelq", .fn "sdelq"
      [.mk [p "key" TAtom (quote := true), p "store" "Ideal/Store"] [TAny] 2 (.native "sdelq") false,
       .mk [p "key" TString, p "store" "Ideal/Store"] [TAny] 2 (.native "sdelq") false,
       .mk [p "key" TInteger, p "store" "Ideal/Store"] [TAny] 2 (.native "sdelq") false] 0 false),
    ("sgetq", .fn "sgetq"
      [.mk [p "key" TAtom (quote := true), p "store" "Ideal/Store"] [TAny] 2 (.native "sgetq") false,
       .mk [p "key" TString, p "store" "Ideal/Store"] [TAny] 2 (.native "sgetq") false,
       .mk [p "key" TInteger, p "store" "Ideal/Store"] [TAny] 2 (.native "sgetq") false] 0 false),
    word "smapq" [p "store" "Ideal/Store"] [TAny] 1,
    word "skeysq" [p "store" "Ideal/Store"] [TAny] 1,
    -- THE TWO RESOURCE TYPES the base layer predefines (basic's
    -- `InstallResourceTypes`): `Resource`, with `kind`, and `Entity`
    -- under it, which adds `spec` and `entity`. Each is bound under the
    -- hidden key, so the bare name still evaluates to the type
    (Make.resourceKey "Resource",
      .classType "Ideal/Resource" 36 "Resource" "" [("kind", .typeLit TString)]),
    (Make.resourceKey "Entity",
      .classType "Ideal/Resource/Entity" 37 "Entity" "Resource"
        [("kind", .typeLit TString), ("spec", .typeLit TString), ("entity", .typeLit TString)])
  ].zipIdx.map (fun ((n, v), i) =>
    -- each fixture word is one function, with an identity of its own
    (n, [match v with
         | .fn name sigs _ pred => .fn name sigs (i + 1) pred
         | v => v]))
  -- the kernel's ROOT CONTEXT, which the fixture's registry is given
  ++ Store.rootContext
  -- THE SUGAR ROLES. Which word a marker lowers to is the host's to say,
  -- and a bare kernel says nothing. The generic roles and the lambda are
  -- bound to the fixture's twins of the shipped words; the modifier
  -- roles and the minilang literal to words whose shape lets a row read
  -- the lowering off — a stack-form word, a forward-form one, a
  -- one-argument one (the arity follows it) and a word that hands back
  -- the word written after it (so the literal's kind is seen to arrive
  -- as a WORD, its source as a string after it). `stack-args` is left
  -- UNBOUND, as every role of a bare kernel is
  ++ [("lambda", "afn"), ("gen-head", "genq"), ("gen-apply", "ofiq"), ("gen-default", "defaultq"),
      ("usurp", "sumq"), ("forward-args", "addq"), ("force-arity", "negq"), ("mini", "qanyq")].map
    (fun (kind, w) => (Sugar.roleKey kind, [Value.word { name := w }]))

/-- BUILD A CLASS (the shipped `refine Class {...}`): each field resolved
    by the kernel's rule for one, under a fresh anonymous node — the
    parent class's, or `Class`. A field the parent has may only be
    narrowed: the two must unify. The class holds ALL its fields, the
    parent's first, an override in the parent's place. -/
private def classOf (word : String) (d : Defs) (fieldsVal : Value) (parent : Option Value) :
    Except BoruError (List Value × Defs) := do
  let entries ← match fieldsVal.unquote.asMap with
    | .map es _ => pure es
    | _ => throw { code := "classq_invalid_spec", detail := word ++ ": the fields must be a map" }
  let own ← entries.foldlM (init := ([] : List (String × Value))) fun acc (k, v) =>
    match FnSpec.resolveFieldType d v with
    | .ok t => pure (Make.setKey acc k t)
    | .error _ => throw { code := "unmodelled", detail := word ++ ": a field outside the model" }
  let (ppath, stem, inherited) : TypeId × String × List (String × Value) := match parent with
    | some (.classType p _ n _ fs) => (p, n, fs)
    | _ => ("Ideal/Class", "Class", [])
  match own.find? (fun (k, child) => (inherited.lookup k).any fun pc => (unify pc child).isNone) with
  | some (k, _) => throw { code := "classq_invalid_spec", detail := word ++ ": field " ++ k ++ " cannot expand the parent's" }
  | none => pure ()
  let all := own.foldl (fun acc (k, v) => Make.setKey acc k v) inherited
  let (ident, d) := d.freshIdent
  pure ([.classType (mintedPath ppath "" ident) ident "" stem all], d)

/-- `Schema of [args]` (basic's `OfHandler`, its schema arm): a name in
    the argument list is what it is bound to, and the schema is
    instantiated with the arguments. `Self of [...]` is always DEFERRED:
    it is made when the schema it stands in is instantiated. And `Type
    of [B]` is the type of the types under `B`. -/
private def ofSchema (o : Oracle) (d : Defs) (head args : Value) : Except BoruError (List Value × Defs) := do
  let elems ← match args.unquote with
    | .list xs _ | .flex _ (.list xs _) => pure xs
    | .typedList _ (x :: xs) => pure (x :: xs)
    | _ => throw { code := "type_error", detail := "ofq: a concrete list of type arguments" }
  let bound (name : String) (v : Value) : Value := (d.top? name).getD (resolveWordsDeep v)
  let argv := elems.map fun v =>
    match v with
    | .word w => bound w.name v
    | .atom n => bound n v
    | v => v
  match head.unquote with
  | .typeLit "Type/Self" => pure ([.instRef (.typeLit "Type/Self") argv], d)
  -- `Type of [B]` (the handler's `Type` arm): the type of the TYPES
  -- under a bound, which is ONE node. A NAME is read before it is
  -- resolved — a type a program defined, content and all, or a builtin
  -- — and anything else must be a bare type
  | .typeLit "Type" =>
    (match elems, argv with
     | [raw], [arg] =>
       let name : String := match raw with
         | .word w => w.name
         | .atom n => n
         | _ => ""
       let byName : Option Value :=
         if name.isEmpty then none
         else if d.isType name then d.top? name
         else (resolveTypeName? name).map Value.typeLit
       (match byName with
        -- a NAMED type with content carries its content along (core/go
        -- `NewBoundedTypeBody`, the content retagged at the node). For a
        -- union, a complement, a typed container, a class, a surface
        -- and a schema that is the content, as it unifies anywhere. For
        -- a literal, a bounded scalar, a record, an options or a table
        -- type, a function shape, a predicate and another `Type of`,
        -- the retagged content is a value of mixed kind, which unifies
        -- as neither does: not specified
        | some (.named p body) =>
          (match body with
           | .typeParam _ _ _ => pure ([.typesUnder (.named p body) false], d)
           | .disjunct _ | .negation _ | .typedList _ _ | .typedMap _ _
           | .classType _ _ _ _ _ | .surface _ _ _ _ | .schema _ _ _ _ _ _ =>
             pure ([.typesUnder (.named p body) true], d)
           | _ => throw { code := "unmodelled", detail := "of: Type of a named type whose content is retagged" })
        | some b => pure ([.typesUnder b false], d)
        | none =>
          if arg.isBareTypeNode then pure ([.typesUnder arg false], d)
          else throw { code := "type_error", detail := "ofq: Type bound must be a named type" })
     | _, _ => throw { code := "type_error", detail := "ofq: Type takes exactly one bound" })
  | h => do
    let schema ← match h with
      | .named _ (.schema p i n ps b k) => pure (Value.schema p i n ps b k)
      | .schema p i n ps b k => pure (Value.schema p i n ps b k)
      | _ => throw { code := "type_error", detail := "ofq: not a generic schema" }
    let (made, d) ← Generic.instantiate o d schema argv
    pure ([made], d)

/-- A FUNCTION SHAPE read from input/output pairs, as `fnsig` reads it. -/
private def shapeWith (word : String) (run : Option FnSpec.Run) (d : Defs) (elems : List Value) :
    Except BoruError (Value × Defs) := do
  if elems.isEmpty || elems.length % 2 != 0 then
    throw { code := "fnsig_invalid_spec", detail := word ++ ": list length must be a non-zero multiple of 2" }
  let rec triples : List Value → List Value
    | i :: o :: rest => i :: o :: Value.list [] false :: triples rest
    | _ => []
  match FnSpec.parseTriplesWith run d (triples elems) with
  | .ok (sigs, d) => pure (.fnShape sigs, d)
  | .error "unmodelled" => throw { code := "unmodelled", detail := word ++ ": a specification outside the model" }
  | .error e => throw { code := "fnsig_invalid_spec", detail := e }

/-- The same, with nothing to run an annotation by. -/
private def shapeOf (word : String) (d : Defs) (elems : List Value) : Except BoruError Value := do
  if elems.isEmpty || elems.length % 2 != 0 then
    throw { code := "fnsig_invalid_spec", detail := word ++ ": list length must be a non-zero multiple of 2" }
  let rec triples : List Value → List Value
    | i :: o :: rest => i :: o :: Value.list [] false :: triples rest
    | _ => []
  match FnSpec.parseTriples d (triples elems) with
  | .ok sigs => pure (.fnShape sigs)
  | .error "unmodelled" => throw { code := "unmodelled", detail := word ++ ": a specification outside the model" }
  | .error e => throw { code := "fnsig_invalid_spec", detail := e }

/-- BUILD A SURFACE (the shipped `surface {...}`): a map of operation
    name to the shape a conforming type must have a function for. A
    member written as a list is read as `fnsig` reads it. A schema of no
    operations, and a member that is no shape, are refused. -/
private def surfaceOf (d : Defs) (schema : Value) : Except BoruError (List Value × Defs) := do
  let bad : BoruError := { code := "surface_error", detail := "surfq: a map of at least one operation shape" }
  -- a typed map, and a typed list, are read as what they hold
  let entries ← match schema.unquote.asMap with
    | .map es _ => if es.isEmpty then throw bad else pure es
    | .typedMap _ es => if es.isEmpty then throw bad else pure es
    | _ => throw bad
  let required ← entries.mapM fun (k, v) =>
    match v.unquote with
    | .list elems _ => do pure (k, ← shapeOf "surfq" d elems)
    | .typedList _ (e :: es) => do pure (k, ← shapeOf "surfq" d (e :: es))
    | .fnShape sigs => pure (k, Value.fnShape sigs)
    | _ => throw bad
  let (ident, d) := d.freshIdent
  pure ([.surface "Ideal/Surface" ident "" required], d)

/-- `Type exposes Surface` (the shipped `exposes`): for every operation
    the surface requires, and every entry of its shape, the word of that
    name must have a signature satisfying the entry with `Self` the
    candidate type — all of them, or the declaration is refused. Then the
    type is in the surface's conformance set. A type already there is
    left there, unasked. -/
private def exposesOf (o : Oracle) (d : Defs) (surf cand : Value) : Except BoruError (List Value × Defs) := do
  let (ident, required) ← match surf.unquote with
    | .named _ (.surface _ i _ req) => pure (i, req)
    | .surface _ i _ req => pure (i, req)
    | _ => throw { code := "exposes_error", detail := "exposesq: the first argument must be a surface type" }
  let node ← match cand.unquote with
    | .typeLit t => pure t
    | .named path _ => pure path
    | .newtype path => pure path
    | .classType path _ _ _ _ => pure path
    | _ => throw { code := "exposes_error", detail := "exposesq: the second argument must be a named type" }
  if d.exposes? ident node then pure ([], d)
  else
    let self (t : TypeId) : TypeId := if t == "Type/Self" then node else t
    let satisfied := required.all fun (op, shape) =>
      match shape with
      | .fnShape specs =>
        let sigs := (d.stack op).flatMap fun v => match v with | .fn _ ss _ _ => ss | _ => []
        specs.all fun spec =>
          match spec with
          | .mk ps rs b impl full =>
            let want := Sig.mk (ps.map fun p => match p with
              | .mk n t pat q ta opt extra => Param.mk n (self t) pat q ta opt extra) (rs.map self) b impl full
            -- two patterns are met without the bindings — but a surface
            -- inside one still answers from its conformance set
            sigs.any fun sig => sigSatisfiesWith (fun x y => (unifyO o.unarmed x y).isSome) sig want
      | _ => false
    if satisfied then pure ([], d.exposeSurface ident node)
    else throw { code := "surface_unsatisfied", detail := "exposesq: an operation has no signature that satisfies its shape" }

/-- The elements a fixture reads from a List-typed argument: a plain
    list's, or the ones a typed list retains. A typed list that retains
    none is a type, not a sequence: it fills a List slot and has nothing
    to read. -/
private def elemsOf (word : String) (v : Value) : Except BoruError (List Value) :=
  match v.unquote with
  | .list xs _ => pure xs
  | .typedList _ (x :: xs) => pure (x :: xs)
  | .flex _ (.list xs _) => pure xs
  | _ => throw { code := "fixture_not_a_list", detail := word ++ ": no elements to read" }

/-- A counted loop's first round (basic's `RunForLoop`): an empty range
    runs nothing, a zero step is refused; otherwise the index is bound as
    `i` and the body stands between a mark and the move that counts. -/
private def counted (word : String) (start stop step : Int) (body : Value) (d : Defs) :
    Except BoruError (List Value × Defs) := do
  let toks ← elemsOf word body
  if step == 0 then
    throw { code := "fixture_zero_step", detail := word ++ ": the step cannot be zero" }
  else if (step > 0 && start ≥ stop) || (step < 0 && start ≤ stop) then pure ([], d)
  else
    let d := d.push "i" (.int start)
    let (id, d) := d.freshMark
    pure (.mark id :: toks ++ [.move id (.counted "i" start stop step toks [] (d.depth "i"))], d)

/-- One of the four one-bound constructors. -/
private def boundedWord (word : String) (lower incl : Bool) (a : List Value) (d : Defs) :
    Except BoruError (List Value × Defs) :=
  match boundedOf word lower incl (a.getD 0 .none) (a.getD 1 .none).unquote with
  | .ok v => pure ([v], d)
  | .error msg => throw { code := "non_boru:" ++ msg, detail := msg }

/-- The fixture handlers. -/
def fixtureNatives : Natives :=
  [ ("addq", .plain fun a d => pure ([.int (wrapInt64 (asInt (a.getD 0 .none) + asInt (a.getD 1 .none)))], d)),
    ("negq", .plain fun a d => pure ([.int (wrapInt64 (-(asInt (a.getD 0 .none))))], d)),
    ("pairq", .plain fun a d => pure ([a.getD 0 .none, a.getD 0 .none], d)),
    ("sumq", .plain fun a d => pure ([.int (wrapInt64 (asInt (a.getD 0 .none) + asInt (a.getD 1 .none)))], d)),
    ("boomq", .plain fun _ _ => throw { code := "fixture_boom", detail := "the fixture word always raises" }),
    ("patq", .plain fun _ d => pure ([.int 1], d)),
    ("dupq", .plain fun a d => pure ([a.getD 0 .none, a.getD 0 .none], d)),
    -- the frame's args-and-baseline pop, as a word: what the close does,
    -- so a body that calls it has the close pop a second time (NUR405)
    ("__pa", .plain fun _ d => pure ([], d.popArgs.popBaseline)),
    ("argsq", .plain fun _ d =>
      match d.topArgs? with
      | some args => pure ([args], d)
      | none => throw { code := "fixture_no_args", detail := "argsq: not inside a function" }),
    ("undef", .plain fun a d =>
      match a.getD 0 .none with
      | .atom n => pure ([], d.pop n)
      | _ => throw { code := "type_error", detail := "undef: not an atom" }),
    -- the kernel's definition INSTALL: a plain value is bound, a
    -- function is compiled under the name
    ("def", .plain fun a d =>
      match a.getD 0 .none with
      | .atom n => pure ([], FnSpec.install d n (a.getD 1 .none))
      | _ => throw { code := "type_error", detail := "def: not an atom" }),
    ("fn", .running fun _ run a d => do
      -- TYPE PARAMETERS a `genq` left pending make this a GENERIC
      -- function: the specification is read while they are bound, so a
      -- slot `x:T` is typed by the placeholder
      let pending := d.pendingGen?
      let d := d.clearPendingGen
      let elems ← elemsOf "fn" (a.getD 0 .none)
      if elems.isEmpty || elems.length % 3 != 0 then
        throw { code := "fn_invalid_spec", detail := "fn: list length must be a non-zero multiple of 3" }
      -- (a type written as an expression is RUN where the specification
      -- is read: the reader is handed the machine)
      match FnSpec.parseTriplesWith (some run) d elems with
      | .ok (sigs, d) =>
        let (sigs, d) := Generic.genericFn pending sigs d
        let (ident, d) := d.freshIdent
        pure ([.fn "" sigs ident false], d)
      | .error "unmodelled" => throw { code := "unmodelled", detail := "fn: a specification outside the model" }
      | .error e => throw { code := "fn_invalid_spec", detail := e }),
    -- `recq` builds a RECORD TYPE from a list of field maps, each field's
    -- type resolved by the kernel's rule for one
    ("recq", .plain fun a d => Generic.wrapSchema d.pendingGen? 0 <| do
      let d := d.clearPendingGen
      let elems ← elemsOf "recq" (a.getD 0 .none)
      if elems.isEmpty then
        throw { code := "recq_invalid_spec", detail := "recq: list must have at least one field" }
      let setField (acc : List (String × Value)) (k : String) (v : Value) : List (String × Value) :=
        if (acc.lookup k).isSome then acc.map (fun (k', v') => if k' == k then (k', v) else (k', v'))
        else acc ++ [(k, v)]
      let fields ← elems.foldlM (init := ([] : List (String × Value))) fun acc elem =>
        match elem.unquote.asMap with
        | .map entries _ =>
          entries.foldlM (init := acc) fun acc (k, v) =>
            match FnSpec.resolveFieldType d v with
            | .ok t => pure (setField acc k t)
            | .error _ => throw { code := "unmodelled", detail := "recq: a field outside the model" }
        | _ => throw { code := "recq_invalid_spec", detail := "recq: each element must be a map of fields" }
      pure ([.record fields], d)),
    -- `surfq` builds a SURFACE, and `exposesq` declares that a type
    -- exposes one
    ("surfq", .plain fun a d => surfaceOf d (a.getD 0 .none)),
    ("exposesq", .asking fun o _ a d => exposesOf o d (a.getD 0 .none) (a.getD 1 .none)),
    -- `tableq R` builds a TABLE TYPE of a record type — or of a name
    -- bound to one
    ("tableq", .plain fun a d =>
      match (a.getD 0 .none).unquote with
      | .record fields => pure ([.table fields], d)
      | .named _ (.record fields) => pure ([.table fields], d)
      | _ => throw { code := "tableq_invalid_spec", detail := "tableq: argument must be a record type" }),
    -- `make`: the kernel's dispatcher, the type first and then the source
    -- `flex` and `node` (lang's `flexHandler`, `nodeHandler`, over the
    -- kernel's `FlexDeepCopy` and `NodeDeepCopy`): what is no concrete
    -- value is refused before either runs
    ("flexq", .plain fun a d =>
      let v := a.getD 0 .none
      if !v.unquote.isConcrete then throw { code := "flex_error", detail := "flexq: expected a concrete map or list" }
      else match Flex.flex d v with
        | .ok (out, d) => pure ([out], d)
        | .error "unmodelled" => throw { code := "unmodelled", detail := "flexq: a flexible element" }
        | .error msg => throw { code := "flex_error", detail := msg }),
    ("nodeq", .plain fun a d =>
      let v := a.getD 0 .none
      if !v.unquote.isConcrete then throw { code := "node_error", detail := "nodeq: expected a concrete map or list" }
      else pure ([Flex.node v], d)),
    ("makeq", .asking fun o _ a d =>
      match Generic.make o d (a.getD 0 .none) (a.getD 1 .none) with
      | .ok (v, d) => pure ([v], d)
      | .error e => throw e),
    ("makeq.scalar", .asking fun o _ a d =>
      match Generic.make o d (a.getD 0 .none) (a.getD 1 .none) with
      | .ok (v, d) => pure ([v], d)
      | .error e => throw e),
    -- (the Ideal handler resolves its target before it hands the two
    -- to the general dispatcher — so a generic schema, whose content does
    -- not look like a type, changes places with a source that does)
    ("makeq.obj", .asking fun o _ a d =>
      match Generic.make o d (Make.resolveTarget d (a.getD 0 .none).unquote) (a.getD 1 .none) with
      | .ok (v, d) => pure ([v], d)
      | .error e => throw e),
    ("makeq.node", .asking fun o _ a d =>
      match Generic.makeNode o d (a.getD 0 .none) (a.getD 1 .none) with
      | .ok (v, d) => pure ([v], d)
      | .error e => throw e),
    ("makeq.scalarOpts", .asking fun o _ a d =>
      match Generic.makeScalarOpts o d (a.getD 0 .none) (a.getD 1 .none) (a.getD 2 .none) with
      | .ok (v, d) => pure ([v], d)
      | .error e => throw e),
    ("makeq.opts", .asking fun o _ a d =>
      match Generic.makeWithOpts o d a with
      | .ok (v, d) => pure ([v], d)
      | .error e => throw e),
    -- `classq` builds a CLASS from a map of field declarations; `subq`
    -- one that extends a parent class
    ("classq", .plain fun a d => Generic.wrapSchema d.pendingGen? 1 (classOf "classq" d.clearPendingGen (a.getD 0 .none) none)),
    -- `genq` declares type parameters, and `ofq` instantiates a schema
    ("genq", .running fun _ run a d => Generic.genList run d (a.getD 0 .none)),
    ("ofq", .asking fun o _ a d => ofSchema o d (a.getD 0 .none) (a.getD 1 .none)),
    ("ofiq", .asking fun o _ a d => ofSchema o d (a.getD 1 .none) (a.getD 0 .none)),
    ("eqq", .plain fun a d =>
      match Equal.exactEqual (a.getD 0 .none) (a.getD 1 .none) with
      | some r => pure ([.bool r], d)
      | none => throw { code := "unmodelled", detail := "eqq: which container a value is, is outside the model" }),
    ("neqq", .plain fun a d =>
      match Equal.exactEqual (a.getD 0 .none) (a.getD 1 .none) with
      | some r => pure ([.bool (!r)], d)
      | none => throw { code := "unmodelled", detail := "neqq: which container a value is, is outside the model" }),
    -- (a STORE is compared by the entries it answers for, read from its
    -- layers now: so a handle is put in its place as an instance of
    -- `Store` holding them — equal to another of the same entries, and to
    -- no map)
    ("deqq", .plain fun a d =>
      let depth := (a.getD 0 .none).size + (a.getD 1 .none).size + Store.heapSize d + 2
      pure ([.bool (Equal.deq (storeView d depth (a.getD 0 .none)) (storeView d depth (a.getD 1 .none)))], d)),
    ("ctxq", .plain fun _ d =>
      match Store.top? d with
      | some id => pure ([.store id], d)
      | none => throw { code := "context_error", detail := "ctxq: no active context" }),
    ("ssetq", .plain fun a d =>
      match (a.getD 2 .none).unquote with
      | .store id =>
        if Store.writeNeverReturns d id (a.getD 1 .none) then
          throw { code := "unmodelled", detail := "ssetq: a store written into itself, or into a store it holds — the kernel never returns (NUR527)" }
        else pure ([], Store.cowSet d id (Store.key (a.getD 0 .none)) (a.getD 1 .none))
      | _ => throw { code := "type_error", detail := "ssetq: expected a Store" }),
    ("sdelq", .plain fun a d =>
      match (a.getD 1 .none).unquote with
      | .store id => pure ([], Store.cowDel d id (Store.key (a.getD 0 .none)))
      | _ => throw { code := "type_error", detail := "sdelq: expected a Store" }),
    ("sgetq", .plain fun a d =>
      match (a.getD 1 .none).unquote with
      | .store id => pure ([(Store.lookup d id (Store.key (a.getD 0 .none))).getD .none], d)
      | _ => throw { code := "type_error", detail := "sgetq: expected a Store" }),
    ("smapq", .plain fun a d =>
      match (a.getD 0 .none).unquote with
      | .store id => pure ([.map (Store.visible d id) false], d)
      | _ => throw { code := "type_error", detail := "smapq: expected a Store" }),
    ("skeysq", .plain fun a d =>
      match (a.getD 0 .none).unquote with
      | .store id => pure ([.list ((Store.visible d id).map fun (k, _) => .str k) false], d)
      | _ => throw { code := "type_error", detail := "skeysq: expected a Store" }),
    ("cmpq", .plain fun a d => do pure ([.int (← Equal.orderedCompare (a.getD 1 .none) (a.getD 0 .none))], d)),
    ("tcmpq", .plain fun a d => pure ([.int (Equal.totalCompare (a.getD 1 .none) (a.getD 0 .none))], d)),
    -- `enumq [a b c]` (lang's `enumHandler`, over the kernel's `NewEnum`):
    -- the list's elements, in the order they were written, are the
    -- alternatives — a word among them read as the atom of its name. A
    -- list that carries a child constraint has each element checked
    -- against it first (`IsValueOfType`): against a builtin type that
    -- is conformance; against a type a program named, membership;
    -- against a union, a complement, a bounded scalar or a group left
    -- unevaluated, unification — a child that is a container or a shape
    -- is not stated
    ("enumq", .asking fun o _ a d =>
      let asAtom : Value → Value
        | .word w => .atom w.name
        | v => v
      let refused : BoruError := { code := "type_error", detail := "enum: an element does not satisfy the child type" }
      -- (an enumeration of STRUCTURE TOKENS — a quoted list that holds a
      -- paren or an end — is not stated: the kernel finds such a token
      -- unequal to itself, reduces the enumeration, and prints the token
      -- as nothing)
      let structural (vs : List Value) : Bool := vs.any fun v => match v with
        | .openParen | .closeParen | .endMark | .frameOpen _ | .reachOpen | .dispatchMod _ => true
        | _ => false
      match (a.getD 0 .none).unquote.unflex with
      | .list elems _ =>
        if structural elems then
          throw { code := "unmodelled", detail := "enumq: an enumeration of structure tokens" }
        else pure ([.enumOf (elems.map asAtom)], d)
      | .typedList (.typeLit t) elems =>
        let alts := elems.map asAtom
        if alts.all fun e => conforms e.typeOf t then pure ([.enumOf alts], d) else throw refused
      | .typedList (.named path body) elems =>
        let alts := elems.map asAtom
        if alts.all fun e => memberMatchO o (.named path body) e then pure ([.enumOf alts], d) else throw refused
      -- a union, an enumeration, a complement or a bounded scalar as the
      -- child: the element must unify with it
      | .typedList child elems =>
        (match child with
         | .disjunct _ | .enumOf _ | .negation _ | .bounded _ _ _ _ _ | .parenExpr _ =>
           let alts := elems.map asAtom
           if alts.all fun e => unifiesO o e child then pure ([.enumOf alts], d) else throw refused
         | _ => throw { code := "unmodelled", detail := "enumq: a child constraint that is a container or a shape" })
      | _ => throw { code := "type_error", detail := "enum: argument must be a concrete list" }),
    ("dot", .plain fun a d => do pure ([← dotRead "dot" false (a.getD 0 .none) (a.getD 1 .none)], d)),
    ("dotr", .plain fun a d => do pure ([← dotRead "dotr" true (a.getD 0 .none) (a.getD 1 .none)], d)),
    -- `extendsq` and `defaultq` build a parameter's spec
    ("extendsq", .plain fun a d => do pure ([← Generic.extendsOf (a.getD 0 .none) (a.getD 1 .none)], d)),
    ("defaultq", .plain fun a d => do pure ([← Generic.defaultOf (a.getD 0 .none) (a.getD 1 .none)], d)),
    ("subq", .plain fun a d =>
      match (a.getD 1 .none).unquote with
      | .named _ (.classType p i n s f) => classOf "subq" d (a.getD 0 .none) (some (.classType p i n s f))
      | .classType p i n s f => classOf "subq" d (a.getD 0 .none) (some (.classType p i n s f))
      | _ => throw { code := "classq_invalid_spec", detail := "subq: the parent must be a class type" }),
    -- `fnsig` reads PAIRS — a function minus its body — by the reader
    -- `fn` reads triples with
    -- (type parameters a `genq` left pending are taken once the shape
    -- is read — the placeholders were bound while it was — and the
    -- shape is then a generic schema of a function shape)
    ("fnsig", .running fun _ run a d => do
      let elems ← elemsOf "fnsig" (a.getD 0 .none)
      -- (the parameters are taken AFTER the shape is read, as the
      -- kernel's handler takes them: an annotation that is run sees
      -- them pending, and a constructor inside one takes them first)
      let (shape, d) ← shapeWith "fnsig" (some run) d elems
      Generic.wrapSchema d.pendingGen? 2 (pure ([shape], d.clearPendingGen))),
    ("bindq", .plain fun a d =>
      match a.getD 0 .none with
      -- it binds as `def` does — a function is installed — and differs
      -- from it only in the name the frame analysis reads
      | .atom n => pure ([], FnSpec.install d n (a.getD 1 .none))
      | _ => throw { code := "type_error", detail := "bindq: not an atom" }),
    ("qanyq", .plain fun a d => pure ([a.getD 0 .none], d)),
    -- the raw-capture words hand back what they were handed: a list or a
    -- map as it is, a captured paren or form inside a one-element list —
    -- bare, it would re-enter the tape and run
    ("spliceq", .plain fun a d => pure ([.splice (a.getD 0 .none)], d)),
    ("mpatq", .plain fun a d => pure ([a.getD 0 .none], d)),
    ("rawmpatq", .plain fun a d => pure ([a.getD 0 .none], d)),
    ("lpatq", .plain fun a d => pure ([a.getD 0 .none], d)),
    ("rawlpatq", .plain fun a d => pure ([a.getD 0 .none], d)),
    ("rawlq", .plain fun a d => pure ([a.getD 0 .none], d)),
    ("rawmq", .plain fun a d => pure ([a.getD 0 .none], d)),
    ("rawpq", .plain fun a d => pure ([.list [a.getD 0 .none] false], d)),
    ("formq", .plain fun a d => pure ([.list [a.getD 0 .none] false], d)),
    ("raw2q", .plain fun a d => pure ([.list [a.getD 0 .none, a.getD 1 .none] false], d)),
    ("form2q", .plain fun a d => pure ([.list [a.getD 0 .none, a.getD 1 .none] false], d)),
    ("bothq", .plain fun a d => pure ([a.getD 1 .none], d)),
    ("tyq", .plain fun a d => pure ([a.getD 0 .none], d)),
    ("tpatq", .plain fun a d => pure ([a.getD 0 .none], d)),
    -- unification with the bindings in hand: a name inside a shape that
    -- the program bound to a type is that type's content
    ("unifyq", .asking fun o _ a d =>
      pure ([.bool (unifyWithO o d.typeBody? (a.getD 0 .none) (a.getD 1 .none)).isSome], d)),
    ("meetq", .asking fun o _ a d =>
      match unifyWithO o d.typeBody? (a.getD 0 .none) (a.getD 1 .none) with
      | some meet => pure ([meet], d)
      | none => throw { code := "fixture_no_meet", detail := "the two values do not unify" }),
    ("eachq", .driven {
      next := fun a it => do
        let xs ← elemsOf "eachq" (a.getD 0 .none)
        -- a body with elements to read is its tokens; anything else is
        -- the one token it is
        let body := match elemsOf "eachq" (a.getD 1 .none) with
          | .ok toks => toks
          | .error _ => [a.getD 1 .none]
        pure ((xs[it]?).map fun x => ([x], body))
      collect := fun _ _ acc residual => pure (acc ++ residual)
      finish := fun _ acc => pure [.list acc false] }),
    ("callq", .driven {
      next := fun a it =>
        -- one round: the input, inert, and then the body
        let body := match elemsOf "callq" (a.getD 1 .none) with
          | .ok toks => toks
          | .error _ => [a.getD 1 .none]
        pure (if it == 0 then some ([a.getD 0 .none], body) else none)
      -- what the round left IS what the word answers: stepped where it stood
      collect := fun _ _ _ residual => pure residual
      finish := fun _ acc => pure acc }),
    ("forq", .plain fun a d => do
      counted "forq" 0 (asInt (a.getD 0 .none)) 1 (a.getD 1 .none) d),
    ("rangeq", .plain fun a d => do
      counted "rangeq" (asInt (a.getD 0 .none)) (asInt (a.getD 1 .none)) (asInt (a.getD 2 .none))
        (a.getD 3 .none) d),
    ("whileq", .plain fun a d => do
      let test ← elemsOf "whileq" (a.getD 0 .none)
      let body ← elemsOf "whileq" (a.getD 1 .none)
      let (id, d) := d.freshMark
      pure (.mark id :: test ++ [.move id (.cond test body [] false)], d)),
    ("ifq", .plain fun a d => do
      let test ← elemsOf "ifq" (a.getD 0 .none)
      let thenB ← elemsOf "ifq" (a.getD 1 .none)
      let elseB ← elemsOf "ifq" (a.getD 2 .none)
      -- each branch a paren group of its own, as basic's `if` lays it out
      let group (b : List Value) : List Value := .openParen :: b ++ [.closeParen]
      let (id, d) := d.freshMark
      pure (.mark id :: test ++ [.move id (.branch (group thenB) (group elseB))], d)),
    ("replayq", .plain fun a d => do
      let body ← elemsOf "replayq" (a.getD 0 .none)
      let (id, d) := d.freshMark
      pure (.mark id :: body ++ [.move id (.replay body)], d)),
    ("breakq", .plain fun _ d => pure ([], d.raiseFlow true)),
    ("contq", .plain fun _ d => pure ([], d.raiseFlow false)),
    ("afn", .plain fun a d =>
      match a.getD 0 .none with
      | .atom name => do
        let body ← elemsOf "afn" (a.getD 1 .none)
        -- a new function each time one is built, capturing what the
        -- enclosing frame has bound
        let (ident, d) := d.freshIdent
        let sig := Sig.mk [.mk name TAny none false false false {}] [TAny] 1
          (.boru body (computeCaptures d [name] body) true none [] []) false
        pure ([.fn "" [sig] ident false], d)
      | _ => throw { code := "type_error", detail := "afn: the parameter is a name" }),
    -- A MACRO (lang's `macroHandler`): one signature of named `Any`
    -- parameters, each a raw FORM capture, and the body that is run for
    -- the template. Building one forgets the remembered expansions
    ("macq", .plain fun a d => do
      let bad (detail : String) : BoruError := { code := "macro_error", detail := "macq: " ++ detail }
      let elems ← elemsOf "macq" (a.getD 0 .none)
      match elems with
      | [ps, bodyV] =>
        let names ← match ps.unquote with
          | .list xs _ => xs.mapM fun (x : Value) =>
              match x with
              | .word w => pure w.name
              | _ => throw (bad "each param must be a bare name")
          | _ => throw (bad "params must be a list of names")
        if names.isEmpty then throw (bad "needs at least one parameter")
        else
          let body := match bodyV.unquote with
            | .list xs _ => xs
            | _ => [bodyV]
          let params := names.map fun n => Param.mk n TAny none false false false { list := true, map := true, form := true }
          let (ident, d) := d.freshIdent
          let sig := Sig.mk params [TAny] params.length (.macro body (computeCaptures d names body)) false
          pure ([.fn "" [sig] ident false], Macro.forget d)
      | _ => throw (bad "expected [[params] [body]]")),
    ("mexq", .running fun _ run a d => do
      let (toks, d) ← Macro.expandForm run d (a.getD 0 .none)
      pure ([.quoted (.list toks false)], d)),
    ("afn0q", .plain fun a d => do
      let body ← elemsOf "afn0q" (a.getD 0 .none)
      let (ident, d) := d.freshIdent
      let sig := Sig.mk [] [TAny] 0 (.boru body (computeCaptures d [] body) true none [] []) false
      pure ([.fn "" [sig] ident false], d)),
    -- THE APPLICATION MARK (core/go `MarkApplied`): on an anonymous
    -- function whose every signature takes nothing; any other value is
    -- handed back as it is
    ("applyq", .plain fun a d =>
      let v := a.getD 0 .none
      let marks := match v with
        | .fn _ sigs _ _ =>
          !sigs.isEmpty && sigs.all fun s => s.arity == 0 &&
            (match s.impl with | .boru _ _ true _ _ _ => true | _ => false)
        | _ => false
      pure ([if marks then .applied v else v], d)),
    ("depthq", .fullStack fun _ stack => pure (stack ++ [.int stack.length])),
    ("typeq", .plain fun a d =>
      match a.getD 0 .none with
      | .atom n =>
        match TypeInstall.install d n (a.getD 1 .none) with
        | .ok d => pure ([], d)
        | .error (code, detail) => throw { code := code, detail := detail }
      | _ => throw { code := "type_error", detail := "typeq: not an atom" }),
    -- the shipped `refine`'s body: a bare type that carries no content
    -- gets an anonymous newtype under it; one that carries content
    -- answers the content; any other type body answers itself
    ("refineq", .plain fun a d =>
      let mint (base : TypeId) : Except BoruError (List Value × Defs) :=
        let (ident, d) := d.freshIdent
        pure ([.newtype (mintedPath base "" ident)], d)
      match (a.getD 0 .none).unquote with
      | .typeLit t => mint t
      | .newtype path => mint path
      | .named _ body => pure ([body], d)
      | v => pure ([v], d)),
    -- THE TYPED BIND (basic's `def x:T v`). For a newtype: the value is
    -- unified with the newtype's nearest BUILTIN ancestor and, where that
    -- holds, handed back tagged with the newtype. For a class a map is
    -- made into an instance. For any other type the answer is the
    -- unification's
    ("tagq", .asking fun o run a d => do
      -- (a pair is a map to the typed bind, as it is to `make`)
      let v := (a.getD 1 .none).plainPairs
      let refused : BoruError := { code := "fixture_not_a_member", detail := "tagq: the value does not unify with the type" }
      -- A GENERIC SCHEMA's typed bind (basic's `DefTypedHandler`, its
      -- schema arm, which comes first): the schema's arguments are
      -- INFERRED from the value, and the bind is under that instantiation
      let (t, d) ← match (a.getD 0 .none).unquote with
        | .named _ (.schema p i n ps b k) | .schema p i n ps b k =>
          Generic.inferAndInstantiate o d (.schema p i n ps b k) v
        | t => pure (t, d)
      match t with
      | .newtype path =>
        let root := (path.splitOn mintSep).headD path
        -- (met without the bindings — but a surface, and a predicate
        -- type, still answer from what their own node carries)
        if (unifyO o.unarmed v (.typeLit root)).isNone then throw refused
        else match v.untag with
          | .int _ | .float _ | .str _ | .bool _ | .atom _ | .pathon _ _ _ => pure ([.tagged path v.untag], d)
          -- an INSTANCE carries its node itself: retagged, it is the
          -- same instance at the newtype's node
          | .obj _ name cls ident fields => pure ([.obj path name cls ident fields], d)
          -- a tagged container, a tagged type, and a tagged scalar the
          -- corpus notation cannot write (a big number) are not specified
          | _ => throw { code := "unmodelled", detail := "tagq: a scalar the corpus can write is tagged here" }
      -- A DECLARED PREDICATE's typed bind (basic's `defFnPredicateBind`):
      -- the predicate is run over the value — an error of its body is
      -- the bind's — and its OUTPUT is bound: tagged with the predicate
      -- type, where the predicate declares an input type
      | .named path (.fn n sg i true) => do
        -- a plain error of the run is reported under the bind's name, as
        -- the kernel's fixture wraps it
        let ran ← match run (.fn n sg i true) v with
          | .error e =>
            if e.code.startsWith "non_boru:" then
              throw { e with code := "non_boru:tagq: predicate type: " ++ (e.code.drop 9).toString }
            else throw e
          | .ok r => pure r
        match ran with
        | none => throw refused
        | some out =>
          if (predicateInput? sg).isNone then pure ([out], d)
          else match out.untag with
            | .int _ | .float _ | .bool _ => pure ([.tagged path out.untag], d)
            -- A value of a predicate type prints as the engine's DEBUG
            -- print has its payload, which for a String that needs an
            -- escape, and for an atom, is no source (NUR514): those two
            -- prints are not stated
            | .str s =>
              if canon (.str s) == "'" ++ s ++ "'" then pure ([.tagged path out.untag], d)
              else throw { code := "unmodelled", detail := "tagq: the print of a predicate-typed String that needs an escape" }
            | _ => throw { code := "unmodelled", detail := "tagq: a number, a String or a Boolean is tagged here" }
      -- A RESOURCE TYPE's typed bind (basic's `DefTypedHandler`, its
      -- resource arm): the schema is found by the type's name; a map is
      -- MADE into an instance, an instance of that very type is bound as
      -- it is, and anything else goes on to be unified with the type —
      -- as it is under any other builtin
      | .typeLit rt =>
        let unified : Except BoruError (List Value × Defs) :=
          match unifyWithO o d.typeBody? v (.typeLit rt) with
          | some u => pure ([u], d)
          | none => throw refused
        match Make.resourceType? d rt with
        | some (.classType path i name _ fields) =>
          if v.unquote.parentType? == some TMap then
            match Make.classInstance o d path i name fields v with
            | .ok (made, d) => pure ([made], d)
            | .error e => throw e
          else match v with
            | .obj _ _ cls _ _ => if cls == i then pure ([v], d) else unified
            | _ => unified
        | _ => unified
      | _ =>
        -- A CLASS's typed bind (basic's `DefTypedHandler`, its class
        -- arm): the handler reads the class the name is bound to, so a
        -- plain map is MADE into an instance, an instance of that very
        -- class is bound as it is, and anything else is unified with the
        -- class
        let cls : Option Value := match t with
          | .named _ (.classType p i n s f) => some (.classType p i n s f)
          | .classType p i n s f => some (.classType p i n s f)
          | _ => none
        match cls with
        | some (.classType path i name s fields) =>
          let c := Value.classType path i name s fields
          if v.unquote.parentType? == some TMap then
            match Make.classInstance o d path i name fields v with
            | .ok (made, d) => pure ([made], d)
            | .error e => throw e
          else match v with
            -- "of that very class" is the class's IDENTITY, which a
            -- class copied by a bare `refine` shares with its original
            -- (NUR459)
            | .obj _ _ cls _ _ =>
              if cls == i then pure ([v], d)
              else match unifyWithO o d.typeBody? v c with
                | some u => pure ([u], d)
                | none => throw refused
            | _ =>
              match unifyWithO o d.typeBody? v c with
              | some u => pure ([u], d)
              | none => throw refused
        | _ =>
          match unifyWithO o d.typeBody? v t with
          | some u => pure ([u], d)
          | none => throw refused),
    -- `fnpredq f` DECLARES a function a predicate: the mark `fnpred` puts
    -- on the function it builds
    ("fnpredq", .plain fun a d =>
      match a.getD 0 .none with
      | .fn n sg i _ => pure ([.fn n sg i true], d)
      | v => pure ([v], d)),
    ("notq", .plain fun a d => pure ([negateType (a.getD 0 .none).unquote], d)),
    -- a refusal of a bounded-scalar constructor is the handler's own
    -- message, outside the error taxonomy: the runners print it whole
    ("gtq", .plain fun a d => boundedWord "gtq" true false a d),
    ("gteq", .plain fun a d => boundedWord "gteq" true true a d),
    ("ltq", .plain fun a d => boundedWord "ltq" false false a d),
    ("lteq", .plain fun a d => boundedWord "lteq" false true a d),
    ("betweenq", .plain fun a d =>
      match betweenOf (a.getD 0 .none) (a.getD 1 .none) (a.getD 2 .none).unquote with
      | .ok v => pure ([v], d)
      | .error msg => throw { code := "non_boru:" ++ msg, detail := msg })
  ]

end Boru.Corespec
