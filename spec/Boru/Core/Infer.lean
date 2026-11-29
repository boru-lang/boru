/-
  Boru.Core.Infer — what a type parameter stands for, inferred from values.

  A generic schema's arguments are inferred from the value it is made
  over, and a generic FUNCTION's from the arguments of each call
  (core/go/generics_unify.go). Both read the same evidence, and both take
  the union of evidence that disagrees: nothing is refused for an
  inconsistent parameter.

  This file holds the evidence and the call's half. The schema's half is
  in `Generic.lean`, with instantiation.

  THE CALL (core/go `InferGenBindings`, `InstallGenBindingMap`). Each
  parameter of the signature is read beside its argument. A slot TYPED BY
  a type parameter gives the argument's type as evidence for it; a slot
  that is a typed container OF a type parameter gives each element's
  type, or — of a typed container handed as the argument — its child.
  Then each type parameter that has evidence is bound, in the order the
  parameters were declared, as a TYPE under its name, for the body: the
  frame's close unbinds it with everything else the body bound.

  As the kernel has it, in three places a reader would not expect:

  * the evidence a value gives is the node it sits at — `'a'` is evidence
    of `ProperString`, not of `String` (NUR476);
  * a parameter with NO evidence is not bound at all. Its DEFAULT is not
    used — the body's read of the name is an undefined word (NUR487);
  * evidence that disagrees is a union, and the name is bound to the
    NODE of that union: the type `Disjunct` itself. The body reads the
    name as `Disjunct`, of which no value the call was made on is a
    member; only a reader that asks what the name was DECLARED with — a
    record's or a class's field — gets the union (NUR485).
-/
import Boru.Core.Match

namespace Boru.Core
namespace Generic

/-- THE UNION OF TWO PIECES OF EVIDENCE (core/go `UnionType`): their
    alternatives together, reduced as a union is. -/
def unionType (a b : Value) : Value :=
  let alts (v : Value) : List Value := match v with | .disjunct xs | .enumOf xs => xs | x => [x]
  match simplifyDisjunctAlts (alts a ++ alts b) with
  | [] => .typeLit TNever
  | [x] => x
  | xs => .disjunct xs

/-- THE TYPE A VALUE IS EVIDENCE OF (core/go `NewTypeLiteral(v.Parent())`):
    the node the value sits at. As the kernel has it: a String is
    evidence of `ProperString` — or `EmptyString` — not of `String`; and
    a bare TYPE, handed where a value was expected, is evidence of the
    node ABOVE it (NUR476). -/
def evidence (v : Value) : Option Value := v.parentType?.map Value.typeLit

/-- Evidence gathered so far, by parameter name, in the order it was
    first met. -/
abbrev Evidence := List (String × Value)

/-- ONE MORE PIECE OF EVIDENCE for a parameter: the first stands; a later
    one is united with what is held. -/
def addEvidence (acc : Evidence) (n : String) (t : Option Value) : Evidence :=
  match t with
  | none => acc
  | some t =>
    match acc.lookup n with
    | some prev => acc.map fun (k, v) => if k == n then (k, unionType prev t) else (k, v)
    | none => acc ++ [(n, t)]

/-- The type parameter a constraint NAMES (core/go `paramNameOf`): the
    placeholder, or the bare word of a parameter's name. -/
def paramOf : Value → String
  | .named _ (.typeParam n _ _) => n
  | .word w => w.name
  | _ => ""

/-- EVIDENCE FROM A TYPED CONTAINER OF A PARAMETER (core/go
    `inferFromChildPattern`): of a typed container handed as the value,
    its child — the child itself when it is a bare type, the node it sits
    at otherwise; of a list or a map, each element's type. -/
def childEvidence (acc : Evidence) (n : String) : Value → Evidence
  | .typedList vc _ | .typedMap vc _ => addEvidence acc n (if vc.isBareTypeNode then some vc else evidence vc)
  | .list elems _ => elems.foldl (fun acc el => addEvidence acc n (evidence el)) acc
  | .map entries _ => entries.foldl (fun acc (_, el) => addEvidence acc n (evidence el)) acc
  | _ => acc

/-- A CALL'S EVIDENCE (core/go `InferGenBindings`): the signature's
    parameters read beside the call's arguments. Only a name the function
    declares as a type parameter is given evidence. -/
def inferCall (gen : List Value) (params : List Param) (args : List Value) : Evidence :=
  let isParam (n : String) : Bool := !n.isEmpty && gen.any (·.paramName == n)
  (params.zip args).foldl (init := []) fun acc (p, arg) =>
    match p.pattern with
    | some (.named _ (.typeParam n _ _)) => if isParam n then addEvidence acc n (evidence arg) else acc
    | some (.typedList ch _) | some (.typedMap ch _) =>
      if isParam (paramOf ch) then childEvidence acc (paramOf ch) arg.unquote else acc
    | _ => acc

/-- THE BINDING OF AN INFERRED PARAMETER (core/go `InstallGenBindingMap`):
    a TYPE binding of the node the evidence denotes. Evidence that is a
    union denotes no node of its own, and the binding is of the node a
    union sits at — `Disjunct` — with the union as what it was declared
    with (`Defs.top?` against `Defs.typeBody?`; NUR485). -/
def inferredBinding : Value → Value
  | .disjunct alts => .typeBind (.named (Value.disjunct alts).typeOf (.disjunct alts)) true
  | t => .typeBind t false

/-- A node a stored value IS, if it is the one at `path`. -/
def nodeHeld (path : TypeId) : Value → Option Value
  | .typeBind (.named p b) _ => if p == path then some (.named p b) else none
  | .typeBind (.newtype p) _ => if p == path then some (.newtype p) else none
  | .named p b => if p == path then some (.named p b) else none
  | .newtype p => if p == path then some (.newtype p) else none
  | .classType p i n st fs => if p == path then some (.classType p i n st fs) else none
  | _ => none

end Generic

/-- THE NODE AT A PATH, AS A TYPE: the evidence a value gives is its
    node, and a node a program minted carries its content — the class an
    instance is of, the newtype a tagged value sits at. It is found where
    the program bound it. A builtin's node, and a minted one no name
    holds, is the bare node. -/
def Defs.nodeAt (d : Defs) (path : TypeId) : Value :=
  if (mintedParent? path).isNone then .typeLit path
  else (d.findSome? fun (_, vs) => vs.findSome? (Generic.nodeHeld path)).getD (.typeLit path)

/-- Evidence, with every node in it as the bindings hold it. -/
def Defs.asNodes (d : Defs) : Value → Value
  | .typeLit p => d.nodeAt p
  | .disjunct alts => .disjunct (alts.map fun a => match a with | .typeLit p => d.nodeAt p | a => a)
  | v => v

/-- BIND WHAT A CALL INFERRED, in the order the function declared its
    type parameters. One with no evidence is not bound (NUR487). -/
def Defs.bindInferred (d : Defs) (gen : List Value) (params : List Param) (args : List Value) : Defs :=
  let found := Generic.inferCall gen params args
  gen.foldl (init := d) fun d g =>
    match found.lookup g.paramName with
    | some t => d.push g.paramName (Generic.inferredBinding (d.asNodes t))
    | none => d

end Boru.Core
