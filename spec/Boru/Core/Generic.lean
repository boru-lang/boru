/-
  Boru.Core.Generic — generic schemas: instantiation.

  `gen [T ...]` declares TYPE PARAMETERS for the constructor that follows
  it. Each is a placeholder node, bound under the parameter's name while
  the constructor builds its body; the constructor's answer, with the
  placeholders in it, is wrapped as a GENERIC SCHEMA. `Schema of [args]`
  INSTANTIATES one: the arguments stand where the placeholders stood
  (core/go/generics.go, generics_instantiate.go).

  What is specified here is a schema of a record and of a class, with
  parameters that carry no bound and no default, instantiated with
  arguments that hold no parameter of their own. A bound (`extends`), a
  default, a deferred instantiation (`Self of [T]`, an argument that is
  itself a parameter), the inference of arguments from a value, and a
  schema of a function or a function shape are not.
-/
import Boru.Core.TypeInstall
import Boru.Core.Engine

namespace Boru.Core
namespace Generic

/-- DOES A TYPE STILL HOLD A TYPE PARAMETER (core/go `containsTypeParam`):
    a placeholder, or `Self`, at the type itself or inside a record's or
    class's fields, a typed container's child, a union or a complement.
    An instantiation with such an argument is DEFERRED. -/
def holdsParam : Nat → Value → Bool
  | 0, _ => false
  | fuel + 1, v =>
    match v with
    | .named _ (.typeParam _) => true
    | .typeLit t => t == "Type/Self"
    | .record fs => fs.any fun (_, x) => holdsParam fuel x
    | .classType _ _ _ _ fs => fs.any fun (_, x) => holdsParam fuel x
    | .typedList c _ => holdsParam fuel c
    | .typedMap c _ => holdsParam fuel c
    | .disjunct alts => alts.any (holdsParam fuel)
    | .negation inner => holdsParam fuel inner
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

/-- PUT THE ARGUMENTS WHERE THE PARAMETERS STOOD (core/go
    `SubstituteTypeParams`): a placeholder — and a bare word that names a
    parameter — is its argument; a record's and a class's fields, a typed
    container's child, a union's alternatives and a complement's inner
    type are rewritten. Nothing else is entered: a parameter written
    inside a map shape, a list or an options type stays as it was
    written (NUR468, as the kernel has it). A typed container keeps its
    child and none of the elements it held. -/
def subst (bind : List (String × Value)) : Nat → Value → Except String Value
  | 0, v => pure v
  | fuel + 1, v =>
    match v with
    | .word w => pure ((bind.lookup w.name).getD v)
    | .named _ (.typeParam n) =>
      (match bind.lookup n with
       | some b => pure b
       | none => throw ("unbound type parameter " ++ n))
    | .record fs => do pure (.record (← fs.mapM fun (k, x) => do pure (k, ← subst bind fuel x)))
    | .classType p i n s fs => do
      pure (.classType p i n s (← fs.mapM fun (k, x) => do pure (k, ← subst bind fuel x)))
    | .typedList c _ => do pure (.typedList (← subst bind fuel c) [])
    | .typedMap c _ => do pure (.typedMap (← subst bind fuel c) [])
    | .disjunct alts => do pure (.disjunct (← alts.mapM (subst bind fuel)))
    | .negation inner => do pure (.negation (← subst bind fuel inner))
    | v => pure v

/-- The name a schema's instantiations are named with: the last part of
    its own; for one no program named, its node's — `Type`. -/
def shortName (path : TypeId) (name : String) : String :=
  if name.isEmpty then leafOf path else (name.splitOn "/").getLastD name

/-- INSTANTIATE A SCHEMA (core/go `InstantiateSchema`). As many arguments
    as it has parameters — more, or fewer, is refused. The instantiation
    is named `Schema of [args]`, the arguments in their canonical text,
    and is a node UNDER the schema's node: the same schema with the same
    arguments is the same instantiation. A CLASS schema's instantiation
    is a class at that node, under that name; a record's is the record —
    a structural type, which the node only names.

    An instantiation is made ONCE, and remembered under the schema's node
    and the arguments' canonical text; asked for again, it is handed
    back. So it hands back the bindings too.

    As the kernel has it: the class an instantiation is has the
    IDENTITY of the schema's own class, so every instantiation of one
    schema is "the same class" to the unifier (NUR467). And what is
    remembered is keyed by the TEXT of the arguments and the schema's
    NODE: two different arguments that read alike — a singleton type and
    its value, a named union and the union written out — are one
    instantiation, the first one's; and every schema no program named
    sits at the one node `Type`, so two of them, given arguments that
    read alike, are one instantiation too (NUR469). -/
def instantiate (d : Defs) (schema : Value) (args : List Value) : Except BoruError (Value × Defs) :=
  match schema with
  | .schema path ident name params body kind =>
    if args.any (fun a => holdsParam (a.size + 1) a) then
      throw { code := "unmodelled", detail := "of: a deferred instantiation" }
    else if args.length != params.length then
      throw { code := "arity_mismatch", detail := "of: the number of type arguments is not the number of parameters" }
    else
      let canonArgs := " ".intercalate (args.map canonTypeArg)
      match d.genMemo? path canonArgs with
      | some made => pure (made, d)
      | none =>
        let display := shortName path name ++ " of [" ++ canonArgs ++ "]"
        let node := mintedPath path display ident
        match subst (params.zip args) (body.size + 1) body with
        | .error e => throw { code := "of_error", detail := "of: " ++ e }
        | .ok made =>
          if kind == 1 then
            match made with
            | .classType _ ci _ stem fs =>
              let cls := Value.classType node ci display stem fs
              pure (cls, d.setGenMemo path canonArgs cls)
            | _ => throw { code := "of_error", detail := "of: a class schema's body is no class" }
          else pure (made, d.setGenMemo path canonArgs made)
  | _ => throw { code := "type_error", detail := "of: not a generic schema" }

end Generic
end Boru.Core
