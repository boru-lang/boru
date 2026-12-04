/-
  Boru.Core.Generic — generic schemas: instantiation.

  `gen [T ...]` declares TYPE PARAMETERS for the constructor that follows
  it. Each is a placeholder node, bound under the parameter's name while
  the constructor builds its body; the constructor's answer, with the
  placeholders in it, is wrapped as a GENERIC SCHEMA. `Schema of [args]`
  INSTANTIATES one: the arguments stand where the placeholders stood
  (core/go/generics.go, generics_instantiate.go).

  What is specified here is a schema of a record and of a class, with
  parameters that may carry a BOUND (`T extends C`) and a DEFAULT (`T
  default D`), and a DEFERRED instantiation — `Self of [T]`, and any
  `Schema of [...]` whose arguments still hold a parameter — which is
  made when the schema it stands in is instantiated — and the INFERENCE
  of a schema's arguments from a value (`make Schema {...}`, the typed
  bind under a schema) — of a record, of a class and of a FUNCTION
  SHAPE — and the generic FUNCTION a `gen` before `fn` makes, whose
  calls infer its parameters (`Infer.lean`, and the frame in
  `Engine.lean`). A bound that names its own parameter is not.
-/
import Boru.Core.TypeInstall
import Boru.Core.Engine
import Boru.Core.Make
import Boru.Core.Infer
import Boru.Core.Flex

namespace Boru.Core
namespace Generic

/-- DOES A TYPE STILL HOLD A TYPE PARAMETER (core/go `containsTypeParam`):
    a placeholder, or `Self`, at the type itself or inside a record's or
    class's fields, a typed container's child, a union or a complement.
    An instantiation with such an argument is DEFERRED. -/
def holdsParam (isParam : TypeId → Bool) : Nat → Value → Bool
  | 0, _ => false
  | fuel + 1, v =>
    match v with
    | .named _ (.typeParam _ _ _) => true
    | .typeLit t => t == "Type/Self"
    | .record fs => fs.any fun (_, x) => holdsParam isParam fuel x
    | .classType _ _ _ _ fs => fs.any fun (_, x) => holdsParam isParam fuel x
    | .typedList c _ => holdsParam isParam fuel c
    | .typedMap c _ => holdsParam isParam fuel c
    | .disjunct alts | .enumOf alts => alts.any (holdsParam isParam fuel)
    | .negation inner => holdsParam isParam fuel inner
    | .instRef head args => holdsParam isParam fuel head || args.any (holdsParam isParam fuel)
    -- a function shape: a slot's type or pattern, or a return. A slot
    -- holds a NODE, and a node is a placeholder by what it is
    -- (`isParam`), wherever it sits
    | .fnShape sigs =>
      sigs.any fun sig =>
        sig.params.any (fun p =>
          p.type == "Type/Self" || isParam p.type
          || (match p.pattern with
              | some (.named _ (.typeParam _ _ _)) => true
              | some pat => holdsParam isParam fuel pat
              | none => false))
        || sig.returns.any (fun r => r == "Type/Self" || isParam r)
    | _ => false

/-- A TYPE ARGUMENT'S CANONICAL TEXT (core/go `canonTypeArg`), which names
    the instantiation: a name stands for what it was declared with; a
    type that is a node — a builtin, a newtype, a class, a surface — is
    its node's name; anything else is its canonical form. -/
def canonTypeArg (arg : Value) : String :=
  let a := match arg with
    | .named _ body => body
    | a => a
  match a with
  | .typeLit t => leafOf t
  | .newtype p => leafOf p
  | .classType p _ _ _ _ => if (leafOf p).isEmpty then canon a else leafOf p
  | .surface p _ _ _ => leafOf p
  | _ => canon a

/-- The name a schema's instantiations are named with: the last part of
    its own; for one no program named, its node's — `Type`. -/
def shortName (path : TypeId) (name : String) : String :=
  if name.isEmpty then leafOf path else (name.splitOn "/").getLastD name

/-! ## Declaring parameters -/

/-- THE NODE A BOUND IS, where it is one (core/go `boundNode`): a bare
    type — a builtin, a named type, a newtype — and a class or a named
    surface met as itself. A union written in place, a typed container
    and every other compound bound is no node. -/
def boundNode? : Value → Option TypeId
  | .typeLit t => some t
  | .named p _ => some p
  | .newtype p => some p
  | .classType p _ _ _ _ => some p
  | .surface p _ name _ => if name.isEmpty then none else some p
  | _ => none

/-- DOES A BOUND REACH THE PARAMETER AT `path` WITHOUT PASSING THROUGH A
    CONTAINER (core/go `boundReachesParam`): the bound is the parameter;
    or a union with it among the alternatives; or a complement of it; or
    a named type whose content is one of these; or ANOTHER parameter
    whose own bound is — to any depth of them. Asking such a bound
    whether it admits a value asks the parameter about that same value,
    which asks the bound: a question with no end. A typed container, a
    record, a class or a function shape in between ends it — each step in
    takes a part of the value, and a value has finitely many — so
    `T extends [:T]` is a bound that can be asked. A newtype of the
    parameter ends it too: a newtype is asked by its tag alone. -/
def reachesUnguarded (path : TypeId) : Value → Bool
  | .named p (.typeParam _ b hb) => p == path || (hb && reachesUnguarded path b)
  | .named _ body => reachesUnguarded path body
  | .disjunct alts | .enumOf alts => anyReaches path alts
  | .negation inner => reachesUnguarded path inner
  | _ => false
where
  anyReaches (path : TypeId) : List Value → Bool
    | [] => false
    | v :: vs => reachesUnguarded path v || anyReaches path vs

/-- IS A BOUND'S NODE THE PARAMETER AT `path`, OR A TYPE UNDER IT — a
    newtype of the parameter, to any depth. A parameter is placed under
    its bound's node (`genEntry`); under such a bound it would be its own
    ancestor. -/
def boundUnder (path : TypeId) (bound : Value) : Bool :=
  (boundNode? bound).any (conforms · path)

/-- `T extends C` (basic's `ExtendsHandler`): a parameter's spec with a
    BOUND. The left side is a placeholder — so the word means something
    only where `gen` has bound one — and the bound is a type. -/
def extendsOf (bound ph : Value) : Except BoruError Value :=
  let bound := resolveWordValue bound.unquote
  match ph.unquote with
  | .named _ (.typeParam n _ _) =>
    if TypeInstall.isTypeBody bound then pure (.genParam n bound true .none false "")
    else throw { code := "extends_error", detail := "extends: the bound is a type" }
  | _ => throw { code := "extends_outside_gen", detail := "extends: the left side is a type parameter" }

/-- `T default D` and `T extends C default D` (basic's two `default`
    handlers): a parameter's spec with a DEFAULT — from a bare
    placeholder, or from the spec `extends` built. The default is
    whatever was written: nothing asks that it be a type. -/
def defaultOf (dflt left : Value) : Except BoruError Value :=
  let dflt := resolveWordValue dflt.unquote
  match left.unquote with
  | .genParam n b hb _ _ node => pure (.genParam n b hb dflt true node)
  | .named _ (.typeParam n _ _) => pure (.genParam n .none false dflt true "")
  | _ => throw { code := "default_outside_gen", detail := "default: the left side is a type parameter" }

/-- The machine, as `gen` needs it: a token list run to its end, over the
    bindings it is given (core/go `New(r).Run(toks)`). -/
abbrev Runner := List Value → Defs → Except BoruError (List Value × Defs)

/-- ONE ENTRY OF A `gen` LIST (basic's `GenHandler`). A bare capitalised
    name is a parameter with no bound and no default. A paren expression
    that BEGINS with such a name is RUN with that name's placeholder
    already bound — so it may name every parameter before it — and what
    it leaves is the parameter's spec (`extends`, `default`), or the bare
    placeholder (`(T)`).

    The placeholder is a node under `Type/TypeParam`. Once its entry has
    run, a bound that IS a node becomes its PARENT (core/go
    `AttachGenBound`): a parameter bounded by a class sits under the
    class, and so is all a type under the class is — it conforms to what
    the class exposes.

    A bound may hold ITS OWN parameter — an F-bound, `(T extends [:T])`:
    the entry is run with the placeholder already bound for that reason.
    The bound is then no node, the placeholder stays where it is, and
    the reference inside the bound is the parameter itself
    (`paramAdmits`).

    A BOUND THAT COMES BACK TO ITS OWN PARAMETER IS REFUSED
    (`bound_cycle`), before anything is attached: one that reaches the
    parameter with no container in between (`reachesUnguarded`) — asking
    it would never end — and one whose node is under the parameter
    (`boundUnder`) — the parameter would be its own ancestor.

    Answers the name bound, the spec, and the bindings. Not specified
    (`unmodelled`): a bound that is a node and holds its parameter, and
    an entry that binds its placeholder under another name before it is
    bounded. -/
def genEntry (run : Runner) (d : Defs) (seen : List String) (entry : Value) :
    Except BoruError (String × Value × Defs) := do
  let bad (detail : String) : BoruError := { code := "gen_error", detail := "gen: " ++ detail }
  let (head, toks) ← match entry with
    | .parenExpr [] => throw (bad "a parenthesised entry begins with the parameter's name")
    | .parenExpr (h :: rest) => pure (h, some (h :: rest))
    | e => pure (e, none)
  let name ← match head with
    | .word w =>
      if TypeInstall.isCapitalised w.name && !seen.contains w.name then pure w.name
      else throw (bad "a type parameter is a capitalised name, written once")
    | _ => throw (bad "a type parameter is a capitalised name, written once")
  let (i, d) := d.freshIdent
  let provPath := mintedPath "Type/TypeParam" name i
  -- (bound as a name that ADOPTS the node: the name's content is the
  -- placeholder itself, wherever it is read)
  let d := (d.push name (.typeBind (.named provPath (.typeParam name .none false)) false)).registerParam provPath name
  match toks with
  | none => pure (name, .genParam name .none false .none false provPath, d)
  | some toks => do
    -- (a PLAIN error of the entry's run — one with no code of its own —
    -- is reported under the word and the parameter's name, as the binder
    -- wraps it; an error that has a code keeps it)
    let (out, d) ← match run toks d with
      | .ok r => pure r
      | .error e =>
        if e.code.startsWith "non_boru:" then
          throw { e with code := "non_boru:genq: parameter " ++ name ++ ": " ++ (e.code.drop 9).toString }
        else throw e
    match out with
    | [.named _ (.typeParam n _ _)] =>
      if n == name then pure (name, .genParam name .none false .none false provPath, d)
      else throw (bad "a parenthesised entry uses `extends` or `default`")
    | [.genParam n b hb df hd _] =>
      if !hb && n == name then pure (name, .genParam n b hb df hd provPath, d)
      else if hb && reachesUnguarded provPath b then
        throw { code := "bound_cycle", detail := "gen: parameter " ++ n ++ ": its bound reaches " ++ n ++ " itself" }
      else if hb && boundUnder provPath b then
        throw { code := "bound_cycle", detail := "gen: parameter " ++ n ++ ": its bound is a type under " ++ n }
      else
        let finPath := match (if hb then boundNode? b else none) with
          | some bp => mintedPath bp name i
          | none => provPath
        let mentions (v : Value) : Bool := v.mapTypes (fun p => if p == provPath then "" else p) != v
        -- A BOUND THAT HOLDS ITS OWN PARAMETER — an F-bound — is kept as
        -- written where the parameter's node stays where it is (the
        -- bound is no node to sit under): the reference inside it is
        -- the parameter, found when the bound is walked
        -- (`Oracle.walking`). Not specified: a bound that is a node and
        -- holds the parameter, and a placeholder bound under another
        -- name before its bound is attached
        if (mentions b && finPath != provPath)
            || (d.pop name).any (fun (k, vs) => k != Defs.paramsKey && vs.any mentions) then
          throw { code := "unmodelled", detail := "gen: a placeholder held elsewhere when its bound is attached" }
        else
          pure (name, .genParam n b hb df hd finPath,
            ((d.pop name).push name (.typeBind (.named finPath (.typeParam n b hb)) false)).registerParam finPath n)
    | _ => throw (bad "a parenthesised entry leaves one parameter spec")

/-- `gen [...]` (basic's `GenHandler`): every entry read in turn — each
    with the parameters before it bound — and the specs left PENDING for
    the constructor that follows, each with the name it is bound under.
    There is at least one entry; a second `gen` before a constructor took
    the first is refused. -/
def genList (run : Runner) (d : Defs) (params : Value) : Except BoruError (List Value × Defs) := do
  let bad : BoruError := { code := "gen_error", detail := "gen: a list of at least one type parameter" }
  let elems ← match params.unquote with
    | .list xs _ | .flex _ (.list xs _) => pure xs
    | .typedList _ xs => pure xs
    | _ => throw bad
  if elems.isEmpty then throw bad
  let (entries, d) ← elems.foldlM (init := (([] : List (String × Value)), d)) fun (acc, d) entry => do
    let (name, spec, d) ← genEntry run d (acc.map (·.1)) entry
    pure (acc ++ [(name, spec)], d)
  if d.pendingGen?.isSome then
    throw { code := "gen_without_constructor", detail := "gen: the previous gen was not consumed by a constructor" }
  pure ([], d.setPendingGen (entries.map fun (name, spec) => Value.list [.str name, spec] false))

/-- FINISH A CONSTRUCTOR A `gen` CAME BEFORE (basic's `GenWrapSchema`):
    the placeholders the parameters were bound to are unbound, and what
    the constructor built — with them in it — is wrapped as a generic
    schema of its kind. With no parameters pending the constructor's
    answer stands. -/
def wrapSchema (spec : Option (List Value)) (kind : Nat) (built : Except BoruError (List Value × Defs)) :
    Except BoruError (List Value × Defs) :=
  match spec, built with
  | none, r => r
  | some entries, built =>
    let names := entries.filterMap fun e => match e with | .list [.str n, _] _ => some n | _ => none
    let specs := entries.filterMap fun e => match e with | .list [_, s] _ => some s | _ => none
    match built with
    | .error e => .error e
    | .ok (vs, d) =>
      let d := names.reverse.foldl (fun d n => d.pop n) d
      let (ident, d) := d.freshIdent
      .ok ([.schema "Type" ident "" specs (vs.headD .none) kind], d)

/-- FINISH A FUNCTION A `gen` CAME BEFORE (basic's `FnConstruct`): the
    placeholders the parameters were bound to are unbound, and the specs
    ride every signature of the function — a GENERIC function, whose
    calls infer what the parameters stand for (`Defs.bindInferred`). With
    no parameters pending the function is as it was read. -/
def genericFn (spec : Option (List Value)) (sigs : List Sig) (d : Defs) : List Sig × Defs :=
  match spec with
  | none => (sigs, d)
  | some entries =>
    let names := entries.filterMap fun e => match e with | .list [.str n, _] _ => some n | _ => none
    let specs := entries.filterMap fun e => match e with | .list [_, s] _ => some s | _ => none
    (sigs.map fun s => match s with
      | .mk ps rs b (.boru body captured anonymous frameState rpats _) full =>
        .mk ps rs b (.boru body captured anonymous frameState rpats specs) full
      | s => s,
     names.reverse.foldl (fun d n => d.pop n) d)

/-! ## Instantiation -/

/-- The descent an instantiation is given: far more than any schema a
    program writes needs. One whose body instantiates the same schema
    with a GROWING argument ends in the kernel only at the value bound,
    about a minute and a half on (NUR474); here it ends when this runs
    out. -/
def instFuel : Nat := 1000

/-- THE SLOT A TYPE ARGUMENT FILLS in a function shape (core/go
    `typeArgNode`, as `substituteParamNode` reads it): its node — and,
    for a type a program named with content, the node where a pattern
    would stand, as the reader leaves a parameter declared as it. An
    argument with no node cannot fill a slot. -/
def slotOf (arg : Value) : Except BoruError (TypeId × Option Value) :=
  match arg with
  | .typeLit t => pure (t, none)
  | .newtype p => pure (p, none)
  | .named p body => pure (p, some (.named p body))
  | .classType p _ _ _ _ => pure (p, none)
  | .surface p _ _ _ => pure (p, none)
  | _ => throw { code := "of_error", detail := "of: a function shape's slot needs a NAMED type argument" }

/-- WHAT A SLOT'S NODE BECOMES (core/go `substituteParamNode`): a node
    that is a PLACEHOLDER — by what it is, not by its name or where it
    sits — is the argument its parameter was given, which must fill a
    slot; a placeholder whose parameter was given none is refused; any
    other node is left as it is, a builtin or a type under `Type/TypeParam`
    alike. -/
def paramSlot (d : Defs) (bind : List (String × Value)) (node : TypeId) : Except BoruError (TypeId × Option Value) :=
  match d.paramName? node with
  | none => pure (node, none)
  | some name =>
    match bind.lookup name with
    | some b => slotOf b
    | none => throw { code := "of_error", detail := "of: unbound type parameter " ++ name }

private def notASchema : BoruError :=
  { code := "of_error", detail := "of: head does not resolve to a generic schema" }

mutual

/-- PUT THE ARGUMENTS WHERE THE PARAMETERS STOOD (core/go
    `SubstituteTypeParams`): a placeholder — and a bare word that names a
    parameter — is its argument; a record's and a class's fields, a typed
    container's child, a union's alternatives and a complement's inner
    type are rewritten. Nothing else is entered: a parameter written
    inside a map shape, a list or an options type stays as it was
    written (NUR468, as the kernel has it). A typed container keeps its
    child and none of the elements it held.

    `self` is the instantiation being built — its node, and its schema:
    `Self`, bare, is that node. And a DEFERRED INSTANTIATION is made
    here, its head and arguments rewritten first: of the schema its head
    names; or, where the head is `Self`, of the schema being
    instantiated — with the arguments written, which need not be this
    instantiation's own. A schema no program named cannot be reached
    from its instantiation's node: there `Self of [...]` is the node,
    whatever the arguments, and a deferred instantiation OF such a schema
    names nothing that can be found again (as the kernel has it). -/
def subst (o : Oracle) (self : Option (TypeId × Value)) (bind : List (String × Value)) :
    Nat → Defs → Value → Except BoruError (Value × Defs)
  | 0, _, _ => throw { code := "evaluation_limit", detail := "of: the instantiation did not end" }
  | fuel + 1, d, v =>
    match v with
    | .word w =>
      (match bind.lookup w.name, self with
       | some b, _ => pure (b, d)
       | none, some (node, _) => if w.name == "Self" then pure (.typeLit node, d) else pure (v, d)
       | none, none => pure (v, d))
    | .named _ (.typeParam n _ _) =>
      (match bind.lookup n with
       | some b => pure (b, d)
       | none => throw { code := "of_error", detail := "of: unbound type parameter " ++ n })
    | .typeLit t =>
      (match self with
       | some (node, _) => if t == "Type/Self" then pure (.typeLit node, d) else pure (v, d)
       | none => pure (v, d))
    | .instRef head args => do
      let (head, d) ← subst o self bind fuel d head
      let (args, d) ← substList o self bind fuel d args
      match head with
      | .named _ (.schema p i n ps b k) => instantiateAt o fuel d (.schema p i n ps b k) args
      | .schema p i n ps b k => instantiateAt o fuel d (.schema p i n ps b k) args
      | .typeLit t =>
        (match self with
         | some (node, schema) =>
           if t != node then throw notASchema
           else (match schema with
             | .schema "Type" _ _ _ _ _ => pure (.typeLit node, d)
             | _ => instantiateAt o fuel d schema args)
         | none => throw notASchema)
      | _ => throw notASchema
    | .record fs => do
      let (fs, d) ← substEntries o self bind fuel d fs
      pure (.record fs, d)
    | .classType p i n st fs => do
      let (fs, d) ← substEntries o self bind fuel d fs
      pure (.classType p i n st fs, d)
    | .typedList c _ => do
      let (c, d) ← subst o self bind fuel d c
      pure (.typedList c [], d)
    | .typedMap c _ => do
      let (c, d) ← subst o self bind fuel d c
      pure (.typedMap c [], d)
    | .disjunct alts => do
      let (alts, d) ← substList o self bind fuel d alts
      pure (.disjunct alts, d)
    | .enumOf alts => do
      let (alts, d) ← substList o self bind fuel d alts
      pure (.enumOf alts, d)
    | .negation inner => do
      let (inner, d) ← subst o self bind fuel d inner
      pure (.negation inner, d)
    -- A FUNCTION SHAPE (the `FnUndef` arm): each parameter's type and
    -- pattern, and each return
    | .fnShape sigs => do
      let (sigs, d) ← substSigs o self bind fuel d sigs
      pure (.fnShape sigs, d)
    | v => pure (v, d)

/-- A FUNCTION SHAPE'S SIGNATURES, REWRITTEN (core/go
    `SubstituteTypeParams`, the `FnUndef` arm; `substituteParamNode`). A
    parameter typed by a placeholder is typed by the argument — which
    must be a type with a NODE, since a slot's type is a node: a builtin,
    a named type, a newtype, a class. A value, a union written in place
    and a typed container are refused there. A parameter's PATTERN is
    rewritten as any type is — so a map shape keeps the parameter it
    names (NUR468). `Self` is the instantiation's node. A return is
    rewritten as a parameter's type is. -/
def substSigs (o : Oracle) (self : Option (TypeId × Value)) (bind : List (String × Value)) :
    Nat → Defs → List Sig → Except BoruError (List Sig × Defs)
  | 0, _, _ => throw { code := "evaluation_limit", detail := "of: the instantiation did not end" }
  | _ + 1, d, [] => pure ([], d)
  | fuel + 1, d, .mk params returns barrier impl fullStack :: rest => do
    let (params, d) ← substParams o self bind fuel d params
    let returns ← returns.mapM fun r =>
      match self, d.paramName? r with
      | some (node, _), _ => if r == "Type/Self" then pure node else paramSlot d bind r |>.map (·.1)
      | none, _ => paramSlot d bind r |>.map (·.1)
    let (rest, d) ← substSigs o self bind fuel d rest
    pure (.mk params returns barrier impl fullStack :: rest, d)

def substParams (o : Oracle) (self : Option (TypeId × Value)) (bind : List (String × Value)) :
    Nat → Defs → List Param → Except BoruError (List Param × Defs)
  | 0, _, _ => throw { code := "evaluation_limit", detail := "of: the instantiation did not end" }
  | _ + 1, d, [] => pure ([], d)
  | fuel + 1, d, .mk name type pattern quote typeArg optional raw :: rest => do
    let isSelf : Bool := type == "Type/Self" && self.isSome
    let (type, pattern, d) ←
      if isSelf then pure ((self.map (·.1)).getD type, none, d)
      else if (d.paramName? type).isSome then do
        let (t, pat) ← paramSlot d bind type
        pure (t, pat, d)
      else match pattern with
        | some (.named _ _) | none => pure (type, pattern, d)
        | some pat => do
          let (pat, d) ← subst o self bind fuel d pat
          pure (type, some pat, d)
    let (rest, d) ← substParams o self bind fuel d rest
    pure (.mk name type pattern quote typeArg optional raw :: rest, d)

def substList (o : Oracle) (self : Option (TypeId × Value)) (bind : List (String × Value)) :
    Nat → Defs → List Value → Except BoruError (List Value × Defs)
  | 0, _, _ => throw { code := "evaluation_limit", detail := "of: the instantiation did not end" }
  | _ + 1, d, [] => pure ([], d)
  | fuel + 1, d, v :: vs => do
    let (v, d) ← subst o self bind fuel d v
    let (vs, d) ← substList o self bind fuel d vs
    pure (v :: vs, d)

def substEntries (o : Oracle) (self : Option (TypeId × Value)) (bind : List (String × Value)) :
    Nat → Defs → List (String × Value) → Except BoruError (List (String × Value) × Defs)
  | 0, _, _ => throw { code := "evaluation_limit", detail := "of: the instantiation did not end" }
  | _ + 1, d, [] => pure ([], d)
  | fuel + 1, d, (k, v) :: es => do
    let (v, d) ← subst o self bind fuel d v
    let (es, d) ← substEntries o self bind fuel d es
    pure ((k, v) :: es, d)

/-- THE ARGUMENTS A SCHEMA IS INSTANTIATED WITH, parameter by parameter
    (core/go `InstantiateSchema`, its loop): an argument written, or —
    where the list ran out — the parameter's DEFAULT, with the arguments
    so far put where it names an earlier parameter; a parameter with
    neither is refused. Then its BOUND is checked: the argument UNIFIES
    with the bound.

    As the kernel has it: the check is a unification, so an argument
    satisfies a bound it merely OVERLAPS — `Any`, and every type above
    the bound, pass a bound of `Integer` (NUR470). And a bound that names
    an earlier parameter is that parameter's PLACEHOLDER, not its
    argument: it admits what the earlier parameter's own bound admits
    (NUR471). -/
def fillArgs (o : Oracle) :
    Nat → Defs → List Value → List Value → List (String × Value) →
      Except BoruError (List (String × Value) × List Value × Defs)
  | 0, _, _, _, _ => throw { code := "evaluation_limit", detail := "of: the instantiation did not end" }
  | _ + 1, d, [], _, bind => pure (bind, [], d)
  | fuel + 1, d, .genParam n b hb dflt hd node :: ps, args, bind => do
    let (arg, rest, d) ← match args with
      | a :: rest => pure (a, rest, d)
      | [] =>
        if hd then
          match subst o none bind fuel d dflt with
          | .ok (v, d) => pure (v, [], d)
          | .error e =>
            if e.code == "of_error" then
              throw { code := "of_error", detail := "of: default for " ++ n ++ ": " ++ e.detail }
            else throw e
        else throw { code := "arity_mismatch", detail := "of: no argument, and no default, for " ++ n }
    -- (a bound that holds its own parameter is walked with the
    -- parameter known: `Oracle.walking`)
    if hb && (unifyWithO (o.walking node (.named node (.typeParam n b true))) d.typeBody? b arg).isNone then
      throw { code := "constraint_violation", detail := "of: a type argument does not satisfy the bound of " ++ n }
    let (bind, full, d) ← fillArgs o fuel d ps rest (bind.filter (·.1 != n) ++ [(n, arg)])
    pure (bind, arg :: full, d)
  | fuel + 1, d, _ :: ps, args, bind => fillArgs o fuel d ps args bind

/-- INSTANTIATE A SCHEMA (core/go `InstantiateSchema`). An argument that
    still holds a type parameter — or `Self` — DEFERS it: the answer is
    the deferred instantiation, the schema's node its head. Otherwise:
    no more arguments than it has parameters; each parameter takes its
    argument or its default, and the argument satisfies the parameter's
    bound (`fillArgs`). The instantiation is named `Schema of [args]`,
    the arguments — defaults among them — in their canonical text, and
    is a node UNDER the schema's node: the same schema with the same
    arguments is the same instantiation. A CLASS schema's instantiation
    is a class at that node, under that name; a record's is the record —
    a structural type, which the node only names.

    An instantiation is made ONCE, and remembered under the schema's node
    and the arguments' canonical text; asked for again, it is handed
    back. So it hands back the bindings too. And it is remembered BEFORE
    its body is built — as its bare node — so a reference to it from
    inside its own body is that node: a schema may name itself.

    As the kernel has it: the class an instantiation is has the
    IDENTITY of the schema's own class, so every instantiation of one
    schema is "the same class" to the unifier (NUR467). And what is
    remembered is keyed by the TEXT of the arguments and the schema's
    NODE: two different arguments that read alike — a singleton type and
    its value, a named union and the union written out — are one
    instantiation, the first one's; and every schema no program named
    sits at the one node `Type`, so two of them, given arguments that
    read alike, are one instantiation too (NUR469). -/
def instantiateAt (o : Oracle) : Nat → Defs → Value → List Value → Except BoruError (Value × Defs)
  | 0, _, _, _ => throw { code := "evaluation_limit", detail := "of: the instantiation did not end" }
  | fuel + 1, d, schema, args =>
    match schema with
    | .schema path ident name params body kind =>
      if args.any (fun a => holdsParam (fun p => (d.paramName? p).isSome) (a.size + 1) a) then
        pure (.instRef (if path == "Type" then .typeLit "Type" else .named path schema) args, d)
      else if args.length > params.length then
        throw { code := "arity_mismatch", detail := "of: more type arguments than parameters" }
      else do
        let (bind, full, d) ← fillArgs o fuel d params args []
        let canonArgs := " ".intercalate (full.map canonTypeArg)
        match d.genMemo? path canonArgs with
        | some made => pure (made, d)
        | none =>
          let display := shortName path name ++ " of [" ++ canonArgs ++ "]"
          let node := mintedPath path display ident
          let (made, d) ← subst o (some (node, schema)) bind fuel (d.setGenMemo path canonArgs (.typeLit node)) body
          if kind == 1 then
            match made with
            | .classType _ ci _ stem fs =>
              let cls := Value.classType node ci display stem fs
              pure (cls, d.setGenMemo path canonArgs cls)
            | _ => throw { code := "of_error", detail := "of: a class schema's body is no class" }
          else pure (made, d.setGenMemo path canonArgs made)
    | _ => throw { code := "type_error", detail := "of: not a generic schema" }

end

/-- Instantiate a schema (`instantiateAt`, with the descent it is given). -/
def instantiate (o : Oracle) (d : Defs) (schema : Value) (args : List Value) : Except BoruError (Value × Defs) :=
  instantiateAt o instFuel d schema args

/-! ## Inference -/

/-- A PARAMETER'S BINDINGS, INFERRED FROM A VALUE (core/go
    `InferSchemaBindings`). Only a MAP gives evidence. Each field of the
    schema's body the map has a value for is read: where the field's
    type is a parameter, the value's type is evidence for it; where it
    is a typed container of a parameter, each element's type is — or,
    of a typed container handed as the value, its child. Evidence for
    one parameter from several places is their UNION: nothing is refused
    for disagreeing. -/
def inferBindings (params : List Value) (body src : Value) : List (String × Value) :=
  let fields : List (String × Value) := match body with
    | .record fs => fs
    | .classType _ _ _ _ fs => fs
    | _ => []
  let isParam (n : String) : Bool := !n.isEmpty && params.any (·.paramName == n)
  match src with
  | .map entries _ =>
    fields.foldl (init := ([] : Evidence)) fun acc (fname, c) =>
      match entries.lookup fname with
      | none => acc
      | some v =>
        if isParam (paramOf c) then addEvidence acc (paramOf c) (evidence v)
        else
          let child : Option Value := match c with
            | .typedList ch _ | .typedMap ch _ => some ch
            | _ => none
          match child with
          | none => acc
          | some ch => if isParam (paramOf ch) then childEvidence acc (paramOf ch) v else acc
  | _ => []

/-- THE ARGUMENTS INFERENCE GIVES (core/go `InferAndInstantiateSchema`),
    in the parameters' order: each parameter's evidence. A parameter with
    no evidence and a DEFAULT ends the list there — the defaults fill the
    rest — unless a later parameter has evidence, which would then stand
    in the wrong place; and a parameter with neither is refused: nothing
    is inferred to be `Any`. -/
def inferredArgs : List Value → List (String × Value) → Except BoruError (List Value)
  | [], _ => pure []
  | p :: ps, bind =>
    match bind.lookup p.paramName, p with
    | some b, _ => do pure (b :: (← inferredArgs ps bind))
    | none, .genParam _ _ _ _ true _ =>
      if ps.any (fun q => (bind.lookup q.paramName).isSome) then
        throw { code := "unbound_param", detail := "a parameter could not be inferred, and a later one could" }
      else pure []
    | none, _ => throw { code := "unbound_param", detail := "a type parameter cannot be inferred from the value" }

/-- A SCHEMA INSTANTIATED FOR A VALUE: its arguments inferred from the
    value, and the schema instantiated with them. -/
def inferAndInstantiate (o : Oracle) (d : Defs) (schema src : Value) : Except BoruError (Value × Defs) :=
  match schema with
  | .schema _ _ _ params body _ => do
    let args ← inferredArgs params (inferBindings params body src.unquote)
    instantiate o d schema args
  | _ => throw { code := "type_error", detail := "not a generic schema" }

/-- `make` WITH A GENERIC SCHEMA AS ITS TARGET (core/go `MakeHandler`,
    its schema arm) — `make Box {value:42}`: the schema's arguments are
    inferred from the source and the schema instantiated; the
    instantiation then takes `make`'s ordinary path. Any other target is
    `Make.make`'s. -/
def make (o : Oracle) (d : Defs) (a b : Value) : Except BoruError (Value × Defs) :=
  let ua := a.unquote.plainPairs
  let ub := b.unquote.plainPairs
  let (target, src) := if !Make.isTypeLike ua && Make.isTypeLike ub then (ub, ua) else (ua, ub)
  match (match target with | .named _ body => body | t => t) with
  | .schema p i n ps body k => do
    let (inst, d) ← inferAndInstantiate o d (.schema p i n ps body k) src
    Make.make o d inst src
  | _ => Make.make o d a b

/-! ## `make`, as the word has it

The shipped `make` is SIX handlers of the kernel under one name
(lang/go `native_make.go`), and the kernel's dispatch picks one by what
the operands are: a scalar type with an options map and a source; an
Ideal type and a map; a Node type and anything; a scalar type and
anything; any two operands and an options map; any two operands. The
first four take a TYPE in their first slot. `make` above is the last —
and the scalar and the Ideal handlers answer as it does for the operands
their signatures admit, having no rule of their own but the order of
their checks. The Node handler and the two options forms are below. -/

/-- THE NODE-TARGETED `make` (core/go `MakeNodeHandler`): `make Map v`,
    `make List v` and `make Xml v` are the CONVERSION TO AN IMMUTABLE
    NODE — a source of the family is handed back, and it is the very
    container it was: with no flexible node inside there is nothing to
    convert. A source that is not a concrete value of the family — a
    scalar, the other family, the bare type — is refused. A target that
    is no bare node, or a Node type this handler does not own (`Node`
    itself, a newtype of `List`), is the general dispatcher's.

    `make FlexMap v` and `make FlexList v` are the conversion the other
    way (`Flex.flex`): a FRESH flexible copy of a source of the family,
    at every depth.

    Not specified here: the flexible element (`FlexXml`) and the weak
    forms. -/
def makeNode (o : Oracle) (d : Defs) (target src : Value) : Except BoruError (Value × Defs) :=
  let t := Make.resolveTarget d target.unquote
  let refuse (fam : TypeId) : Except BoruError (Value × Defs) :=
    throw { code := "make_error", detail := "make: the source must be a concrete " ++ leafOf fam }
  let ofFamily (fam : TypeId) : Bool :=
    let s := src.unquote
    conforms s.typeOf fam && s.isConcrete
  -- the conversion to a plain node: the source itself where it holds no
  -- flexible container, and a plain copy where it does
  let plain (fam : TypeId) : Except BoruError (Value × Defs) :=
    if ofFamily fam then pure (Flex.node src, d) else refuse fam
  -- the conversion to a flexible one: always a fresh copy
  let flexible (fam : TypeId) : Except BoruError (Value × Defs) :=
    if !ofFamily fam then refuse fam
    else match Flex.flex d src with
      | .ok r => pure r
      | .error "unmodelled" => throw { code := "unmodelled", detail := "make: a flexible element" }
      | .error msg => throw { code := "make_error", detail := "make: " ++ msg }
  match t with
  | .typeLit path =>
    if path == TMap then plain TMap
    else if path == TList then plain TList
    else if path == "Node/Xml" then plain "Node/Xml"
    else if path == "Node/Map/FlexMap" then flexible TMap
    else if path == "Node/List/FlexList" then flexible TList
    else if conforms path "Node/Map/FlexMap" || conforms path "Node/List/FlexList"
        || conforms path "Node/Xml/FlexXml" then
      throw { code := "unmodelled", detail := "make: a weak container, or a flexible element, as the target" }
    else make o d t src
  | _ => make o d t src

/-- `make` WITH AN OPTIONS MAP (core/go `MakeWithOpts`): three operands.

    The operands are SORTED, not read by position: the first that looks
    like a type — once a name is resolved to its content — is the
    TARGET; of the others the first is the SOURCE and the second the
    OPTIONS. (A list as the options beside a map as the source change
    places.) The options must be a concrete map; `base: true` asks that
    a record's field left out be its type's BASE VALUE.

    A class and a record target are made here — the record under the
    option. Any other target goes to the general dispatcher WITH THE
    SOURCE FIRST, so where the source looks like a type too, the two
    change roles: `make Integer String {}` makes the String `'Integer'`,
    where `make Integer String` refuses (NUR517, as the kernel has it).
    And a RESOURCE type, whose resolved schema is not on the list of
    what looks like a type, is taken for the source — so `make Resource
    {kind:'k'} {}` is refused where `make Resource {kind:'k'}` makes one
    (NUR518, as the kernel has it). And a ROOT type — `Any`, `None`,
    `Never` — is no operand that stays: it is replaced by the next, so
    `make Integer Any {}` has no options left, and is refused (NUR519,
    as the kernel has it).

    A `Pathon` target is made here too, the `abs` option read
    (`Make.pathon`). Not specified here: a type's own constructor (the
    `Maker` capability, which the language layer's `behave` installs),
    which every handler asks first. -/
def makeWithOpts (o : Oracle) (d : Defs) (args : List Value) : Except BoruError (Value × Defs) :=
  -- "not yet found" is asked of the operand's PARENT TYPE, and a root —
  -- `Any`, `None`, `Never` — has none: so a root taken as the target is
  -- REPLACED by the next operand that looks like a type, and a root taken
  -- as the source by the next operand of any kind (NUR519, as the kernel
  -- has it)
  let unset (v : Option Value) : Bool := match v with
    | none => true
    | some v => v.isBareTypeNode && v.parentType?.isNone
  let (target?, src?, opts?) := args.foldl (fun (acc : Option Value × Option Value × Option Value) a =>
    let (t, s, op) := acc
    let resolved := Make.resolveTarget d a.unquote.plainPairs
    if unset t && Make.isTypeLike resolved && !Make.isResourceSchema resolved then (some resolved, s, op)
    else if unset s then (t, some a, op)
    else (t, s, some a)) (none, none, none)
  let src := (src?.getD .none).unquote.plainPairs
  let opts := (opts?.getD .none).unquote.plainPairs
  -- a list as the options beside a map as the source: the two change places
  let (src, opts) :=
    if conforms opts.typeOf TList && conforms src.typeOf TMap && src.isConcrete then (opts, src) else (src, opts)
  let bad (detail : String) : Except BoruError (Value × Defs) := throw { code := "make_error", detail := detail }
  if opts?.isNone || !conforms opts.typeOf TMap then bad "make: options must be a map"
  else
    -- (a flexible map is options as the map it is)
    match opts.unflex with
    | .map entries _ =>
      let useBase := match (entries.lookup "base").map resolveWordValue with
        | some (.bool true) => true
        | _ => false
      match target? with
      | none =>
        -- NO OPERAND LOOKS LIKE A TYPE once its name is resolved. The
        -- general dispatcher is handed the source and NOTHING: where the
        -- source is a name whose content is no type to `make` — a
        -- resource type's schema, a union, a singleton — that name is
        -- its target, with nothing to make it of, and it is refused as
        -- that target refuses; any other source is converted to no
        -- type at all, which is `unsupported`
        (match src with
         | .typeLit t =>
           if (Make.resourceType? d t).isSome then bad "make: resource values must be a map"
           else throw { code := "unmodelled", detail := "make: options, and a bare type that is no target" }
         | .named _ (.schema _ _ _ _ _ _) =>
           throw { code := "unmodelled", detail := "make: options, and a generic schema with nothing to infer from" }
         | .named _ _ | .newtype _ => bad "make: first argument must be a type literal or record type"
         | _ => throw { code := "unsupported", detail := "make: unsupported target type" })
      | some target =>
        match target with
        | .classType path cls name _ fields => Make.classInstance o d path cls name fields src
        | .record fields =>
          (match Make.record o d fields src useBase with
           | .ok v => pure (v, d)
           | .error e => throw e)
        -- a PATH is made here, the `abs` option read
        | .typeLit t =>
          if t == "Scalar/Micron/Pathon" then
            (match Make.pathon src (Make.absOption entries) with
             | .ok v => pure (v, d)
             | .error e => throw e)
          else make o d src target
        | _ => make o d src target
    | _ => bad "make: expected concrete options map"

/-- `make` OVER A SCALAR TYPE, WITH OPTIONS (core/go
    `MakeScalarOptsHandler`): the type, the options map, the source.
    The options are `Pathon`'s — `abs` — and the path is made here; for
    any other scalar target they are not read, and the type and the
    source are made as two operands are. -/
def makeScalarOpts (o : Oracle) (d : Defs) (target opts src : Value) : Except BoruError (Value × Defs) :=
  match target.unquote with
  | .typeLit t =>
    if t == "Scalar/Micron/Pathon" then
      -- (the options as a reader has them: a typed map's retained
      -- entries, a key written twice the last value written under it)
      let entries := match opts.unquote.plainPairs.unflex with
        | .map es _ => es
        | .typedMap _ es => Equal.lastWins es
        | _ => []
      match Make.pathon src (Make.absOption entries) with
      | .ok v => pure (v, d)
      | .error e => throw e
    else make o d target src
  | _ => make o d target src

end Generic
end Boru.Core
