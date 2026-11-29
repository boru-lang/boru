/-
  Boru.Core.Macro — a macro's expansion.

  A MACRO is a function that is applied to CODE and answers code (core/go
  `macro_expand.go`). It has one signature, of named parameters that each
  take an operand FORM — the token as it is written, a paren group
  folded into one — and a body that is run for its TEMPLATE: the last
  value it leaves, a list of tokens. The template is then walked:

    * `unquote x` is replaced by what `x` resolves to — a parameter's
      operand form as it was written, or, for anything else, the last
      value of running `x` in the macro's scope;
    * `splice x` by the ELEMENTS of the list `x` resolves to;
    * an atom that an escape resolves to becomes a WORD: a name made for
      the generated code is an identifier in it, not data;
    * the walk goes into lists, paren expressions and map members.

  HYGIENE. A name the TEMPLATE binds with a literal `def name` is renamed,
  everywhere the template writes it, to a fresh name no program wrote
  (`tmp$g1`, `tmp$g2`, …), so an expansion cannot capture a variable of
  the place it is spliced into. A name that came in through an escape —
  an operand, or `def unquote x` — is the caller's, and is left.

  The binders are numbered in the order they first stand in the
  template. The kernel numbers them in the order a Go map hands them
  over, which differs from run to run (NUR499): the order here is one of
  the orders it takes, and the only one with one binder.

  The macro's scope — its parameters, its captures, and whatever the
  body binds — is live while the template is walked, and is gone after:
  the bindings are put back as they were.
-/
import Boru.Core.Match
import Boru.Core.Error

namespace Boru.Core
namespace Macro

/-- How an expansion runs a program: tokens, in bindings, to what they
    leave and the bindings left. -/
abbrev Run := List Value → Defs → Except BoruError (List Value × Defs)

def fail {α : Type} (detail : String) : Except BoruError α :=
  throw { code := "macro_error", detail := detail }

/-! ## The registry's counter and memo

Both ride in the binding table under names no program can write, as the
identity counter does. -/

def gensymKey : String := " gensym"
def cacheKey : String := " macro cache"

/-- THE NEXT FRESH NAME (core/go `Registry.NextGensym`). -/
def nextGensym (d : Defs) : String × Defs :=
  let n := match d.stack gensymKey with
    | .int k :: _ => k.toNat + 1
    | _ => 1
  ("tmp$g" ++ toString n, (gensymKey, [.int (Int.ofNat n)]) :: d.filter (fun (k, _) => k != gensymKey))

/-- AN EXPANSION IS REMEMBERED by the macro's name and its operand forms
    (core/go `macroOperandsKey`): the same call anywhere is expanded
    once, and the fresh names it drew are the ones every later one
    has. -/
def memoKey (name : String) (operands : List Value) : String :=
  operands.foldl (fun acc op => acc ++ "\x00" ++ canon op) name

def cached? (d : Defs) (key : String) : Option (List Value) :=
  (d.stack cacheKey).findSome? fun e =>
    match e with
    | .list [.str k, .list toks _] _ => if k == key then some toks else none
    | _ => none

def remember (d : Defs) (key : String) (toks : List Value) : Defs :=
  (cacheKey, .list [.str key, .list toks false] false :: d.stack cacheKey)
    :: d.filter (fun (k, _) => k != cacheKey)

/-- Building a macro forgets every remembered expansion (core/go
    `MacroCacheClear`): a macro defined again is expanded again. -/
def forget (d : Defs) : Defs := d.filter (fun (k, _) => k != cacheKey)

/-- THE BINDINGS PUT BACK (core/go `RestoreEntriesSnapshot`): every name a
    program can write is as it was before the expansion; what the
    registry keeps beside the bindings — its counters, the types it
    minted — is as the expansion left it. -/
def restore (before after : Defs) : Defs :=
  let hidden (k : String) : Bool := k.startsWith " "
  after.filter (fun (k, _) => hidden k) ++ before.filter (fun (k, _) => !hidden k)

/-! ## The template's binders -/

mutual
/-- The names a template binds with a literal `def name`, in the order
    they first stand in it (core/go `collectTemplateBinders`). A name
    that follows `def` as an ESCAPE — `def unquote x` — is the caller's. -/
def binders : List Value → List String → List String
  | [], acc => acc
  | t :: rest, acc =>
    let acc := match t, rest with
      | .word w, .word nm :: _ =>
        if w.name == "def" && nm.name != "unquote" && nm.name != "splice" && !acc.contains nm.name
        then acc ++ [nm.name] else acc
      | _, _ => acc
    binders rest (bindersIn t acc)
def bindersIn : Value → List String → List String
  | .list elems _, acc => binders elems acc
  | .typedList _ elems, acc => binders elems acc
  | .parenExpr items, acc => binders items acc
  | .map entries _, acc => bindersOf entries acc
  | .typedMap _ entries, acc => bindersOf entries acc
  | .quoted v, acc => bindersIn v acc
  | _, acc => acc
def bindersOf : List (String × Value) → List String → List String
  | [], acc => acc
  | (_, v) :: es, acc => bindersOf es (bindersIn v acc)
end

/-- Each binder with the fresh name it is given. -/
def renamesFor (names : List String) (d : Defs) : List (String × String) × Defs :=
  names.foldl (fun (acc, d) name =>
    let (g, d) := nextGensym d
    (acc ++ [(name, g)], d)) ([], d)

/-! ## The walk -/

/-- A value an escape resolved to, as it enters the code (core/go
    `asTemplateNode`): an atom is the word of its name. -/
def asNode (v : Value) : Value :=
  match v.unquote with
  | .atom name => .word { name := name }
  -- a word is code, held quoted or not
  | .word w => .word w
  | _ => v

/-- WHAT AN ESCAPE'S OPERAND RESOLVES TO (core/go `resolveTemplateEscape`):
    a parameter's name is the operand form it was handed, as written and
    never run; anything else is RUN in the macro's scope, and its last
    value is the answer. -/
def resolveEscape (run : Run) (bindings : List (String × Value)) (d : Defs) (operand : Value) :
    Except BoruError (Value × Defs) :=
  let direct := match operand with
    | .word w => bindings.lookup w.name
    | _ => none
  match direct with
  | some form => pure (asNode form, d)
  | none => do
    let (res, d) ← run [operand] d
    match res.getLast? with
    | some v => pure (asNode v, d)
    | none => fail "unquote/splice operand produced no value"

/-- The elements of a list a `splice` resolved to — a typed list's
    members among them. -/
def spliceElems? (v : Value) : Option (List Value) :=
  match v.unquote with
  | .list elems _ => some elems
  | .typedList _ elems => some elems
  | _ => none

mutual
/-- WALK A TEMPLATE (core/go `expandTemplate`). -/
def expandTemplate (run : Run) (bindings : List (String × Value)) (renames : List (String × String)) :
    Nat → Defs → List Value → Except BoruError (List Value × Defs)
  | 0, _, _ => throw { code := "evaluation_limit", detail := "macro: the template did not end" }
  | _ + 1, d, [] => pure ([], d)
  | fuel + 1, d, t :: rest =>
    -- a token that is not a list is CODE whether or not it was held
    -- quoted — an operand form the body handed back as it was bound is
    -- the word, the group or the map it was written as. Only a list
    -- keeps its quote: that is what makes it data
    let t := match t with
      | .quoted (.list _ _) | .quoted (.typedList _ _) => t
      | .quoted v => v
      | _ => t
    match t with
    | .word w =>
      if w.name == "unquote" || w.name == "splice" then
        match rest with
        | [] => fail (w.name ++ ": missing operand in template")
        | operand :: rest => do
          -- the escape's operand is the CALLER's: resolved in the macro's
          -- scope, and never renamed
          let (val, d) ← resolveEscape run bindings d operand
          let here ← if w.name == "splice" then
              (match spliceElems? val with
               | some elems => pure elems
               | none => fail "splice: operand did not evaluate to a list")
            else pure [val]
          let (tail, d) ← expandTemplate run bindings renames fuel d rest
          pure (here ++ tail, d)
      else do
        -- a word the template wrote that names one of its own binders
        let here : Value := match renames.lookup w.name with
          | some g => .word { name := g }
          | none => t
        let (tail, d) ← expandTemplate run bindings renames fuel d rest
        pure (here :: tail, d)
    | _ => do
      let (here, d) ← expandNested run bindings renames fuel d t
      let (tail, d) ← expandTemplate run bindings renames fuel d rest
      pure (here :: tail, d)

/-- The walk, into a container (core/go `expandNested`): a list, a paren
    expression, and each member of a map.

    A CONTAINER THE TEMPLATE WROTE IS REBUILT PLAIN (NUR500, as the
    kernel has it): the list or map that comes out is a new one, which
    is not pending — a literal the template wrote is not evaluated where
    the expansion runs, as the same literal written there would be — and
    is not typed: `[: Integer 1 2 ]` comes out `[1 2]`, and `[: Integer ]`,
    a type, comes out the empty list. A list keeps its quote. A typed map
    with no members is left as it is. -/
def expandNested (run : Run) (bindings : List (String × Value)) (renames : List (String × String)) :
    Nat → Defs → Value → Except BoruError (Value × Defs)
  | 0, _, _ => throw { code := "evaluation_limit", detail := "macro: the template did not end" }
  | fuel + 1, d, t =>
    match t with
    | .list elems _ | .typedList _ elems => do
      let (inner, d) ← expandTemplate run bindings renames fuel d elems
      pure (.list inner false, d)
    | .quoted (.list elems _) | .quoted (.typedList _ elems) => do
      let (inner, d) ← expandTemplate run bindings renames fuel d elems
      pure (.quoted (.list inner false), d)
    | .parenExpr items => do
      let (inner, d) ← expandTemplate run bindings renames fuel d items
      pure (.parenExpr inner, d)
    | .map entries _ => do
      let (out, d) ← expandMembers run bindings renames fuel d entries
      pure (.map out false, d)
    | .typedMap child entries =>
      if entries.isEmpty then pure (t, d)
      else do
        let _ := child
        let (out, d) ← expandMembers run bindings renames fuel d entries
        pure (.map out false, d)
    | _ => pure (t, d)

def expandMembers (run : Run) (bindings : List (String × Value)) (renames : List (String × String)) :
    Nat → Defs → List (String × Value) → Except BoruError (List (String × Value) × Defs)
  | 0, _, _ => throw { code := "evaluation_limit", detail := "macro: the template did not end" }
  | _ + 1, d, [] => pure ([], d)
  | fuel + 1, d, (k, v) :: es => do
    let (v, d) ← expandNested run bindings renames fuel d v
    let (rest, d) ← expandMembers run bindings renames fuel d es
    pure ((k, v) :: rest, d)
end

/-! ## The expansion -/

/-- EXPAND A MACRO OVER ITS OPERAND FORMS (core/go `expandMacroWith`): the
    parameters are bound to the forms, quoted, and the captures beneath
    them; the body is run and its LAST value is the template — a list's
    elements, or the one value; the template's own binders are given
    fresh names; the template is walked; and the bindings are put back. -/
def expand (run : Run) (params : List Param) (body : List Value) (captured : List (String × Value))
    (operands : List Value) (d0 : Defs) : Except BoruError (List Value × Defs) := do
  let pairs := (params.zip operands).filter fun (p, _) => !p.name.isEmpty
  -- (of two parameters of one name the LATER is the one an escape reads)
  let bindings := pairs.reverse.map fun (p, op) => (p.name, op)
  -- (a WORD operand is bound as the word: a quote holds a list as data,
  -- and does nothing to a word — the body that reads the parameter where
  -- a word collects it hands the word on, and a word handed back to the
  -- tape is stepped)
  let held (op : Value) : Value := match op.unquote with
    | .word w => .word w
    | v => .quoted v
  let d := pairs.foldl (fun d (p, op) => d.bindValue p.name (held op)) d0
  let d := captured.foldl (fun d (nm, v) => d.push nm v) d
  let (res, d) ← run body d
  let template ← match res.getLast? with
    | some v => pure v
    | none => fail "template produced no value"
  let tmpl := match template.unquote with
    | .list elems _ => elems
    | .typedList _ elems => elems
    | _ => [template]
  let (renames, d) := renamesFor (binders tmpl []) d
  let size := tmpl.foldl (fun n v => n + v.size) 0
  let (expanded, d) ← expandTemplate run bindings renames (2 * size + 8) d tmpl
  pure (expanded, restore d0 d)

/-! ## A macro, by its name; and the whole expansion -/

/-- The one signature of a macro: its parameters, its body and what it
    captured. -/
def macroSig? (sigs : List Sig) : Option (List Param × List Value × List (String × Value)) :=
  match sigs with
  | [.mk params _ _ (.macro body captured) _] => some (params, body, captured)
  | _ => none

/-- The macro a name is bound to (core/go `macroByName`): its ACTIVE
    binding — the newest — where that is a macro, with the signature that
    binding was built with. A function of the same name bound beneath it
    is no part of this. -/
def named? (d : Defs) (name : String) : Option (List Param × List Value × List (String × Value)) :=
  match (d.stack name).head? with
  | some (.fn _ sigs _ _) => macroSig? sigs
  | _ => none

/-- WHAT A MACRO WORD IS APPLIED THROUGH, WHERE ITS WORD IS STEPPED
    (core/go `execMacro`, `fnDef.Signatures[0]`): the FIRST signature, in
    dispatch order, of EVERY definition of the name — which is the
    macro's own where the name has no other.

    Where a function of the same name was defined before the macro and
    comes first in that order, the word is still a macro — the newest
    binding is one — and it is applied through the FUNCTION's signature:
    as many forms as the function has parameters, and the function's
    body run for the template (NUR502, as the kernel has it). -/
def applied? (d : Defs) (name : String) : Option (List Param × List Value × List (String × Value)) :=
  if (named? d name).isNone then none
  else match (d.lookup? name).bind List.head? with
    | some (.mk params _ _ (.macro body captured) _) => some (params, body, captured)
    | some (.mk params _ _ (.boru body captured _ _ _ _) _) => some (params, body, captured)
    | _ => none

def tooDeep : BoruError :=
  { code := "macroexpand_error", detail := "macroexpand: expansion too deep (recursive macro?)" }

mutual
/-- EXPAND EVERY MACRO CALL IN A TOKEN LIST (core/go `expandAllMacros`):
    a word that names a macro, with as many tokens after it as the macro
    has parameters, is replaced by its expansion — itself expanded — and
    the walk goes into lists, paren expressions and map members. A macro
    that expands to a call of itself is refused past 256 levels. -/
def expandAll (run : Run) : Nat → Nat → Defs → List Value → Except BoruError (List Value × Defs)
  | 0, _, _, _ => throw tooDeep
  | _ + 1, _, d, [] => pure ([], d)
  | fuel + 1, depth, d, t :: rest =>
    if depth > 256 then throw tooDeep
    else
      let call := match t with
        | .word w => (named? d w.name).bind fun m => if m.1.length ≤ rest.length then some m else none
        | _ => none
      match call with
      | some (params, body, captured) => do
        let (exp, d) ← expand run params body captured (rest.take params.length) d
        let (inner, d) ← expandAll run fuel (depth + 1) d exp
        let (tail, d) ← expandAll run fuel depth d (rest.drop params.length)
        pure (inner ++ tail, d)
      | none => do
        let (here, d) ← expandAllIn run fuel depth d t
        let (tail, d) ← expandAll run fuel depth d rest
        pure (here :: tail, d)

def expandAllIn (run : Run) : Nat → Nat → Defs → Value → Except BoruError (Value × Defs)
  | 0, _, _, _ => throw tooDeep
  | fuel + 1, depth, d, t =>
    match t with
    | .list elems _ | .typedList _ elems => do
      let (inner, d) ← expandAll run fuel (depth + 1) d elems
      pure (.list inner false, d)
    | .quoted (.list elems _) | .quoted (.typedList _ elems) => do
      let (inner, d) ← expandAll run fuel (depth + 1) d elems
      pure (.quoted (.list inner false), d)
    | .parenExpr items => do
      let (inner, d) ← expandAll run fuel (depth + 1) d items
      pure (.parenExpr inner, d)
    | .map entries _ => do
      let (out, d) ← expandAllMembers run fuel depth d entries
      pure (.map out false, d)
    | .typedMap _ entries =>
      if entries.isEmpty then pure (t, d)
      else do
        let (out, d) ← expandAllMembers run fuel depth d entries
        pure (.map out false, d)
    | _ => pure (t, d)

def expandAllMembers (run : Run) :
    Nat → Nat → Defs → List (String × Value) → Except BoruError (List (String × Value) × Defs)
  | 0, _, _, _ => throw tooDeep
  | _ + 1, _, d, [] => pure ([], d)
  | fuel + 1, depth, d, (k, v) :: es => do
    let (v, d) ← expandAllIn run fuel depth d v
    let (rest, d) ← expandAllMembers run fuel depth d es
    pure ((k, v) :: rest, d)
end

/-- `macroexpand` (core/go `ExpandMacroForm`): the expansion of a
    `(mac operand…)` form — the macro's own, and then every macro call
    in it — as a list of tokens, neither spliced nor run. The form is a
    paren expression or a list — a typed list's members among them —
    that begins with a macro's word. -/
def expandForm (run : Run) (d : Defs) (form : Value) : Except BoruError (List Value × Defs) := do
  let bad (detail : String) : BoruError := { code := "macroexpand_error", detail := "macroexpand: " ++ detail }
  let toks ← match form.unquote with
    | .parenExpr items => pure items
    | .list xs _ => pure xs
    | .typedList _ xs => pure xs
    | _ => throw (bad "expected a (macro operand…) form")
  match toks with
  | .word w :: operands =>
    if (d.top? w.name).isNone then throw (bad ("undefined macro " ++ w.name))
    else match named? d w.name with
      | none => throw (bad (w.name ++ " is not a macro"))
      | some (params, body, captured) => do
        let (first, d) ← expand run params body captured operands d
        expandAll run 100000 0 d first
  | _ => throw (bad "form must start with a macro word")

end Macro
end Boru.Core
