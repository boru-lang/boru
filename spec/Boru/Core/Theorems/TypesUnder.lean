/-
  Boru.Core.Theorems.TypesUnder — `Type of [B]`: the type of the types
  under a bound.

  `Type of [B]` — what `B/t` and `Type<B>` are — is a value at `Type`,
  and a type, whose members are TYPES: the bare types at the bound's node
  or under it, and a type's body that is a member of the bound. It is
  the first of the unifier's folds: only a named type's own rule comes
  before it.

  Four things the kernel does that the rule does not say are stated as
  the kernel has them, and marked: NUR479 (a name bound to `Type of [B]`
  admits no type), NUR480 (`Any` and `None` have no meet with it),
  NUR481 (a bound written as the name of a type with content carries the
  content along, and admits what unifies with it) and NUR482 (a named
  type with a rule of its own is not within the types under itself).

  Discharged by `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.Generic

namespace Boru.Core.TypesUnderT
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.Negation (quot)

/-! ## The domains -/

def tInt : Value := .typeLit TInteger
def tStr : Value := .typeLit TString
def tAny : Value := .typeLit TAny
def tNone : Value := .typeLit TNone
def tNum : Value := .typeLit "Scalar/Number"
/-- `Type of [B]`, the bound written as an evaluated type. -/
def under (b : Value) : Value := .typesUnder b false
/-- A newtype of Integer, a named union and a named bounded scalar. -/
def pos : Value := .newtype (mintedPath TInteger "Pos" 1)
def unPath : TypeId := mintedPath "Type/Disjunct" "Un" 2
def un : Value := .named unPath (.disjunct [tInt, tStr])
def big : Value := .named (mintedPath TInteger "Big" 3) (.bounded TInteger (some (.int 10)) false none false)

/-! ## The type -/

/-- `Type of [B]` IS A TYPE, AT `Type`. It reads as the suffix sugar
    `B/t`; it is true as a condition and no plain value; a program may
    name it. Two of them are EQUAL where their bounds are one node. -/
theorem types_under_is_a_type :
    ((under tInt).typeOf == "Type" && (under tInt).isType && TypeInstall.isTypeBody (under tInt) &&
     !(under tInt).isBareTypeNode && !(under tInt).isPlain && coerceBoolean (under tInt) &&
     canon (under tInt) == "Integer/t" && canon (under tAny) == "Any/t" &&
     canon (under pos) == "Pos/t" && canon (under un) == "Un/t" &&
     valuesEqual 8 (under tInt) (under tInt) && !valuesEqual 8 (under tInt) (under tStr) &&
     -- however each was written
     valuesEqual 8 (under un) (.typesUnder un true)) = true := by
  native_decide

/-! ## Its members -/

/-- ITS MEMBERS ARE THE TYPES WITHIN THE BOUND: the bound itself and a
    type under it are the meet, from either side. A type above the
    bound, or beside it, is not; a VALUE is not — not of the bound's
    type, not an instance of a class that is the bound. A type's body
    that is a member of the bound is within it — a bounded scalar over
    `Integer`, under `Integer` — and a union written in place, which has
    no node, is within `Any` alone. -/
theorem its_members_are_the_types_within_the_bound :
    (unify (under tInt) tInt == some tInt && unify tInt (under tInt) == some tInt &&
     unify (under tInt) pos == some pos && unify (under tNum) tInt == some tInt &&
     unify (under pos) tInt == none && unify (under tInt) tNum == none &&
     unify (under tInt) tStr == none &&
     unify (under tInt) (.int 5) == none && unify (.int 5) (under tInt) == none &&
     unify (under (.typeLit TMap)) (.map [("a", .int 1)] false) == none &&
     unify (under tAny) (.typeLit TList) == some (.typeLit TList) &&
     unify (under tAny) (.disjunct [tInt, tStr]) == some (.disjunct [tInt, tStr]) &&
     unify (under tInt) (.disjunct [tInt, tStr]) == none &&
     (let b : Value := .bounded TInteger (some (.int 10)) false none false
      unify (under tInt) b == some b && unify (under tStr) b == none)) = true := by
  native_decide

/-- TWO OF THEM MEET AS THEIR BOUNDS DO: the one with the narrower bound,
    whichever side it is on; and two bounds neither of which is under the
    other have no meet. -/
theorem two_meet_as_their_bounds_do :
    (unify (under tInt) (under tAny) == some (under tInt) &&
     unify (under tAny) (under tInt) == some (under tInt) &&
     unify (under pos) (under tInt) == some (under pos) &&
     unify (under tInt) (under tInt) == some (under tInt) &&
     unify (under tInt) (under tStr) == none) = true := by
  native_decide

/-- NUR480, as the kernel has it. `Any` HAS NO MEET WITH `Type of [B]`:
    its rule comes before the roots' and `Any`'s, and puts each to the
    bound as it puts any type — and `Any` is no type under `Integer`. So
    `Integer/t` is the one type `Any` does not leave standing. `None`
    likewise; each is within the types under itself. -/
theorem nur480_any_has_no_meet_with_types_under :
    (unify (under tInt) tAny == none && unify tAny (under tInt) == none &&
     unify tAny tInt == some tInt &&
     unify (under tAny) tAny == some tAny &&
     unify (under tInt) tNone == none && unify tNone (under tInt) == none &&
     unify (under tNone) tNone == some tNone) = true := by
  native_decide

/-- NUR479, as the kernel has it. A NAME BOUND TO `Type of [B]` ADMITS NO
    TYPE. It is a named type whose content is that value, and such a
    type asks whether a VALUE unifies with its content; a type is left
    to the lattice, where the name sits apart. Against the unnamed `Type
    of [B]` — a value, to that rule — it unifies with its content. -/
theorem nur479_a_named_types_under_admits_no_type :
    (let t : Value := .named (mintedPath "Type" "T" 4) (under tInt)
     unify t tInt == none && unify tInt t == none && unify t pos == none &&
     unify t t == some t &&
     unify t (under tInt) == some (under tInt) &&
     -- the unnamed one admits them
     unify (under tInt) tInt == some tInt && unify (under tInt) pos == some pos) = true := by
  native_decide

/-- NUR482, as the kernel has it. A NAMED TYPE WITH A RULE OF ITS OWN IS
    NOT WITHIN THE TYPES UNDER ITSELF. A union, a bounded scalar: its
    rule speaks before `Type of [B]`'s does, and puts that to its
    alternatives or its bounds — which it is not. A newtype, which has
    no rule, is within the types under itself. -/
theorem nur482_a_ruled_type_is_not_within_itself :
    (unify un (under un) == none && unify (under un) un == none &&
     unify big (under big) == none && unify (under big) big == none &&
     unify pos (under pos) == some pos && unify (under pos) pos == some pos &&
     unify tInt (under tInt) == some tInt) = true := by
  native_decide

/-- NUR481, as the kernel has it. A BOUND WRITTEN AS THE NAME OF A TYPE
    WITH CONTENT CARRIES THE CONTENT ALONG — `Un/t`, where `Type of [Un]`
    with the type evaluated is the node alone. The two are equal and
    print alike, and are two behaviours: by the node, `Integer` is no
    type under the union; by the content, it unifies with the union and
    is within the bound — as the union is itself. What is in neither
    alternative is within neither. -/
theorem nur481_a_named_bound_carries_its_content :
    (let byNode := under un
     let byContent : Value := .typesUnder un true
     valuesEqual 8 byNode byContent && canon byNode == canon byContent &&
     unify byNode tInt == none && unify byContent tInt == some tInt &&
     unify byNode tStr == none && unify byContent tStr == some tStr &&
     unify byContent (.typeLit TBoolean) == none &&
     unify byNode un == none && (unify byContent un).isSome) = true := by
  native_decide

/-! ## Through the machine -/

/-- THROUGH THE MACHINE: `Type of [B]` is built from ONE bound, which is a
    type with a node — a builtin or a type a program named. Two bounds,
    none, a value, a union written in place and a name bound to nothing
    are refused. -/
theorem types_under_through_the_machine :
    (let tInt' : Value := .typeLit TInteger
     let ofType (args : List Value) : List Value := [w "ofq", w "Type", quot args]
     out (ofType [tInt']) == "Integer/t" &&
     out ([w "meetq", .openParen] ++ ofType [tInt'] ++ [.closeParen, tInt']) == "Integer" &&
     out ([w "unifyq", .openParen] ++ ofType [tInt'] ++ [.closeParen, .int 5]) == "false" &&
     out ([w "unifyq", .openParen] ++ ofType [tInt'] ++ [.closeParen, .typeLit TAny]) == "false" &&
     out (ofType [tInt', .typeLit TString]) == "ERROR:type_error" &&
     out (ofType []) == "ERROR:type_error" &&
     out (ofType [.int 5]) == "ERROR:type_error" &&
     out (ofType [.disjunct [tInt', .typeLit TString]]) == "ERROR:type_error" &&
     out (ofType [w "Nope"]) == "ERROR:type_error" &&
     -- a name: the newtype's node; the union's content rides along
     out ([.endMark, w "typeq", w "Un", .disjunct [tInt', .typeLit TString], .endMark,
           w "meetq", .openParen] ++ ofType [w "Un"] ++ [.closeParen, tInt']) == "Integer" &&
     out ([.endMark, w "typeq", w "Un", .disjunct [tInt', .typeLit TString], .endMark]
           ++ ofType [w "Un"]) == "Un/t") = true := by
  native_decide

end Boru.Core.TypesUnderT
