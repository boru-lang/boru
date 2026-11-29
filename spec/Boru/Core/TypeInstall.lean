/-
  Boru.Core.TypeInstall — a type a program defines.

  A name that begins with a capital, bound to a type body, is a TYPE
  (core/go/core_type.go `InstallType`). What the body is decides what the
  name becomes:

    * a bare type — `Integer`, or a name already bound to a type — makes
      an ALIAS: the name ADOPTS that node. No new type exists; the name
      is the other type, everywhere;
    * a UNION mints a new node under `Type/Disjunct`, whose members are
      the values its alternatives admit;
    * a LITERAL — a number, a string, `none`, a list, a map — or a typed
      container mints a new node under the node the body itself sits at
      (`1` under Integer, `[: Integer ]` under List), whose members are
      the values that unify with the body. A literal is a SINGLETON type;
    * the anonymous NEWTYPE `refine Base` made is NAMED: the node it
      already is takes the name, and is bound to it. Its members are the
      values tagged with it — a nominal type, with no content to ask.

  A minted node is a bare type like a builtin: it has no payload, it sits
  in the lattice, and it carries the content that decides its members.
  Nothing is ever TAGGED with it — a member keeps its own type — so
  membership is never a walk up the lattice: it is the node's own rule
  (`memberMatch`, `unifyNamed` in `Boru.Core.Unify`).

  The installer's other arms — a class, a schema, a surface, a declared
  predicate, a refinement, a negation, a bounded scalar, a function
  shape — are not here: nothing the core's corpus can write reaches them.
-/
import Boru.Core.Match

namespace Boru.Core
namespace TypeInstall

/-- A refusal: the error's code, and what it says. `unmodelled` marks an
    input outside what is specified here. -/
abbrev R := Except (String × String)

/-- A type name begins with an ASCII capital (core/go
    `IsCapitalisedName`): the first BYTE, so a capital of another script
    is not one. -/
def isCapitalised (name : String) : Bool :=
  match name.toList with
  | c :: _ => 'A' ≤ c && c ≤ 'Z'
  | [] => false

/-! ## Name parts

Every part of every type's path is RESERVED: a new type may not be named
by one (core/go `ValidateTypeNameParts`, `Registry.IsKnownPart`). The
builtin table's parts are reserved from the start; a type a program
defines reserves its own name — each part of it, where it is written
with slashes — and the reservation is never given back:
unbinding the type does not release its name (NUR418). -/

/-- The reserved parts ride in the binding table, under a key no word can
    spell. -/
def partsKey : String := Defs.partsKey

def builtinParts : List String := (builtinDecls.flatMap fun d => d.path.splitOn "/").eraseDups

def isKnownPart (d : Defs) (part : String) : Bool :=
  builtinParts.contains part || (d.stack partsKey).contains (.str part)

def registerPart (d : Defs) (part : String) : Defs := d.registerPart part

/-! ## What may be a type's body -/

/-- A TYPE body (core/go `IsTypeBody`): a bare node, a union, a typed
    container, a function. -/
def isTypeBody : Value → Bool
  | .typeLit _ | .named _ _ | .newtype _ | .disjunct _ | .enumOf _ | .negation _ | .bounded _ _ _ _ _ | .fnShape _ | .record _ | .options _ | .table _ | .surface _ _ _ _ | .schema _ _ _ _ _ _ | .classType _ _ _ _ _
  | .typedList _ _ | .typedMap _ _ | .fn _ _ _ _ | .typesUnder _ _ => true
  | _ => false

/-- A LITERAL body (core/go `IsLiteralTypeBody`): a scalar, `none`, a
    list or a map — the type whose members are the values that unify with
    it. -/
def isLiteralBody : Value → Bool
  | .none | .int _ | .bigInt _ | .bigDec _ | .float _ | .str _ | .bool _ | .atom _
  | .pathon _ _ _ | .list _ _ | .map _ _ => true
  -- a tagged scalar is a literal where its newtype still sits under a
  -- scalar family — the Micron family, a path's, among them; tagged with
  -- a newtype of a type above them, it is not
  | .tagged path _ =>
    ["Scalar/Number", TString, TBoolean, TAtom, "Scalar/Micron"].any (conforms path ·)
  | _ => false

/-- The path of an anonymous newtype, given its name: the same node — the
    same parent, the same number. -/
def namedPath (path : TypeId) (name : String) : TypeId :=
  match (path.splitOn mintSep).reverse with
  | ident :: _ :: parent => mintSep.intercalate (parent.reverse ++ [name, ident])
  | _ => path

/-- NAME A NODE IN PLACE: every binding that holds the node — as a value,
    as a tag, in a signature — holds it under its name from now on. What
    stands on the tape while the node is named is not reached, and keeps
    the nameless path: the kernel, which names the one node, has no such
    exception. -/
def renameNode (d : Defs) (old new : TypeId) : Defs :=
  d.map fun (k, vs) => (k, vs.map (·.mapTypes fun p => p.replace old new))

/-- THE NAME CHECKS every type binding passes (core/go
    `validateTypeName`), in this order: the name begins with a capital;
    unless the name is ALREADY a type — a redefinition — it is no reserved
    part — a name may be written with slashes, and then no part of it
    is; it is no function's name; and it is no value's. -/
def validateName (d : Defs) (name : String) : R Unit :=
  if !isCapitalised name then
    throw ("type_error", "type " ++ name ++ ": type names must start with a capital letter")
  else if !d.isType name && (name.splitOn "/").any (isKnownPart d) then
    throw ("type_error", "type: a part of " ++ name ++ " conflicts with an existing type name")
  else if d.looksUpAsFn name then
    throw ("type_error", "type " ++ name ++ ": name clash — already a registered function")
  else if (d.top? name).isSome && !d.isType name then
    throw ("type_error", "type " ++ name ++ ": name clash — already a def'd value")
  else pure ()

/-- INSTALL A TYPE (core/go `InstallType`): the body is checked, then the
    name, then the name is bound — to the node it adopts, or to one minted
    for it — and reserved.

    A redefinition STACKS: the name's older binding is beneath the new
    one, and unbinding shows it again. A function, a slot or a value that
    took the older NODE keeps it. -/
def install (d : Defs) (name : String) (body : Value) : R Defs := do
  -- (a body written as a pair is the map shape of its entries)
  let body := body.unquote.asMap
  -- a typed container whose child is still an expression has it run
  -- first: not specified here
  match body with
  | .typedList (.parenExpr _) _ | .typedMap (.parenExpr _) _ => throw ("unmodelled", "a child type expression")
  | _ => pure ()
  if !(isTypeBody body || isLiteralBody body) then
    throw ("type_error", "type: body must be a type value or literal")
  validateName d name
  let d ← match body with
    | .fn _ sigs _ true =>
      -- A DECLARED PREDICATE (core/go `InstallType`, the predicate arm):
      -- a new node whose content is the function, minted under the
      -- predicate's INPUT type — so a value bound under it keeps what its
      -- base can do — or, where it declares none, under `Function`
      let (ident, d) := d.freshIdent
      let parent := (predicateInput? sigs).getD "Type/Function"
      let node : Value := .named (mintedPath parent name ident) body
      pure ((d.registerPredicate node).push name (.typeBind node true))
    | .fn _ _ _ false =>
      -- a function is a type only as a declared predicate
      throw ("def_error", "def " ++ name ++ ": a capitalised name declares a type, and a function is a type only as a declared predicate")
    | .newtype path =>
      if leafOf path == "" then
        -- THE NEWTYPE IS NAMED: the anonymous node takes the name
        let named := namedPath path name
        pure ((renameNode d path named).push name (.typeBind (.newtype named) true))
      else
        -- a newtype that has its name already is aliased, like any type
        pure (d.push name (.typeBind body false))
    | .typeLit _ | .named _ _ =>
      -- ALIAS: the name adopts the node
      pure (d.push name (.typeBind body false))
    | .classType path ident _ stem fields =>
      -- A CLASS (core/go `InstallType`, the class arm): a NEW node, under
      -- the node of the class it extends — or under `Class` — and the
      -- class takes its name: `Class/Name`, or the parent's name and then
      -- its own. The node is its instances' type
      let (ident2, d) := d.freshIdent
      -- (a class that extends none — an instantiation of a generic class
      -- among them, whose own node sits under its schema's — is under
      -- `Class`)
      let parent := if stem == "Class" then "Ideal/Class" else (mintedParent? path).getD "Ideal/Class"
      let npath := mintedPath parent name ident2
      pure (d.push name (.typeBind (.named npath (.classType npath ident (stem ++ "/" ++ name) stem fields)) true))
    | .schema _ _ _ params sbody kind =>
      -- A GENERIC SCHEMA (core/go `InstallType`, the schema arm): a new
      -- node where the type it builds would sit — under `Class`, under
      -- `Record`, or under `FunctionSignature` — named for that place and
      -- its own name; the
      -- schema installed is one of its own. Its instantiations are
      -- nodes UNDER it, so the bare name means "any instantiation"
      let (ident2, d) := d.freshIdent
      let (ident3, d) := d.freshIdent
      let (parent, stem) :=
        if kind == 1 then ("Ideal/Class", "Class")
        else if kind == 2 then ("Type/FunctionSignature", "FunctionSignature")
        else ("Ideal/Record", "Record")
      let npath := mintedPath parent name ident2
      let d := if kind == 1 then registerPart d "Class" else d
      pure (d.push name (.typeBind (.named npath (.schema npath ident3 (stem ++ "/" ++ name) params sbody kind)) true))
    | .surface _ ident _ required =>
      -- A SURFACE (core/go `InstallType`, the surface arm): a new node
      -- under `Surface`, named `Surface/Name`; the surface installed is
      -- one of its OWN, with a conformance set of its own seeded from
      -- the declaration's — one declaration bound under two names is two
      -- surfaces. `Surface` and the name are reserved as name parts
      let (ident2, d) := d.freshIdent
      let (ident3, d) := d.freshIdent
      let npath := mintedPath "Ideal/Surface" name ident2
      let d := d.seedSurface ident ident3
      let d := ("Surface" :: name.splitOn "/").foldl registerPart d
      pure (d.push name (.typeBind (.named npath (.surface npath ident3 ("Surface/" ++ name) required)) true))
    | _ =>
      -- a new node, under the node the body sits at
      let (ident, d) := d.freshIdent
      pure (d.push name (.typeBind (.named (mintedPath body.typeOf name ident) body) true))
  pure ((name.splitOn "/").foldl registerPart d)

end TypeInstall
end Boru.Core
