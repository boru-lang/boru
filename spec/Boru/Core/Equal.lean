/-
  Boru.Core.Equal — the two equalities, and the order within a family.

  Mirrors core/go/compare.go (`ExactEqual`, `DeepEqual`,
  `scalarFamilyEqual`, `compareValuesClassified`, `orderedCompare`).

  The kernel has TWO equalities. EXACT equality (`eq`) is the same value
  for a scalar, the same type for a type, the same FUNCTION for a
  function, and the same CONTAINER for a list, a map and an instance:
  two lists that hold the same elements are two lists. DEEP equality
  (`deq`) is structure all the way down: the same elements, the same
  members whatever their order, the same fields of the same class, the
  same function text.

  A scalar leaf is compared the same way by both, so the two never
  disagree on one.

  The model holds values, not stores: a list here has no identity. So
  exact equality of two containers is answered where the answer does
  not depend on which store each is — two that differ in structure are
  two containers; two empty lists are one — and is OUTSIDE the model
  where two containers hold the same things. An instance and a function
  carry an identity, and are answered.

  The ORDER within a family (`cmp`) is the total order (`Compare.lean`),
  refused where the two operands share no family: a pair the total
  order ranks only by where their types sit is `incomparable`.
-/
import Boru.Core.TypeInstall
import Boru.Core.Error

namespace Boru.Core
namespace Equal

/-- The type a value's FAMILY is asked by (core/go `Value.Parent`): a
    concrete value's own type — and for a bare type node, the node's
    PARENT. So the literal `Integer` is asked as a `Number`, and the
    literal `String` as a `Scalar`. -/
def familyOf (v : Value) : TypeId :=
  if v.isBareTypeNode then ((typeChain v.typeOf).drop 1).headD "" else v.typeOf

/-- TWO NUMBERS ARE EQUAL BY MAGNITUDE, across their leaves (core/go
    `scalarFamilyEqual`, its number arm) — and this is NOT the order's
    tie. Two Integers are compared exactly. Where either is a big number
    the two are compared as exact rationals, and a Float that is not
    finite is equal to nothing. Otherwise the two are read as Floats and
    compared as Floats are: an Integer is the Float nearest it, the two
    zeros are equal, and a NaN is equal to nothing — itself included.
    The order ties two NaNs and separates the two zeros. -/
def numbersEqual (a b : Value) : Bool :=
  let isBig : Value → Bool
    | .bigInt _ | .bigDec _ => true
    | _ => false
  let rat? : Value → Option Rat'
    | .int n => some (intRat n)
    | .bigInt n => some (intRat n)
    | .bigDec d => some d.toRat
    | .float f => if f.isNaN || f.isInf then none else some f.toRat
    | _ => none
  if isBig a || isBig b then
    match rat? a, rat? b with
    | some x, some y => ratCmp x y == .eq
    | _, _ => false
  else match a, b with
    | .int x, .int y => x == y
    | _, _ =>
      let asFloat : Value → F64
        | .int n => F64.ofInt n
        | .float f => f
        | _ => F64.zero false
      let fa := asFloat a
      let fb := asFloat b
      !fa.isNaN && !fb.isNaN && F64.cmp fa fb == .eq

/-- THE SCALAR-LEAF EQUALITY both equalities share (core/go
    `scalarFamilyEqual`), or nothing where the two are no scalar pair.
    Two numbers are equal by MAGNITUDE, whatever their leaves; a bare
    numeric type is equal to the same type and to no number. Two
    strings, two Booleans and two atoms are equal by what they hold. -/
def scalarFamilyEqual (a b : Value) : Option Bool :=
  let pa := familyOf a
  let pb := familyOf b
  let both (t : TypeId) : Bool := conforms pa t && conforms pb t
  if both "Scalar/Number" then
    if a.isBareTypeNode || b.isBareTypeNode then
      some (a.isBareTypeNode && b.isBareTypeNode && a.typeOf == b.typeOf)
    else some (numbersEqual (numRead a) (numRead b))
  else if both TString then
    some (match a.untag, b.untag with | .str x, .str y => x == y | _, _ => false)
  else if both TBoolean then
    some (match a.untag, b.untag with | .bool x, .bool y => x == y | _, _ => false)
  else if both TAtom then
    some (match a.untag, b.untag with | .atom x, .atom y => x == y | _, _ => false)
  else
    -- two values of ONE scalar type that is none of those families — a
    -- newtype of `Scalar` itself — are equal where the engine PRINTS
    -- them alike (core/go `scalarSemanticEqual`, by the comparer the type
    -- inherits, which orders such a pair by its print): the String
    -- `'true'` and the Boolean, `1` and `1.0` and `'1'` — and not the two
    -- zeros, which every other number has equal (NUR506)
    match a, b with
    | .tagged ta _, .tagged tb _ =>
      if ta == tb && conforms ta "Scalar" then some (debugValue a == debugValue b) else none
    | _, _ => none

/-- The elements of a value of the list family. -/
def listElems? : Value → Option (List Value)
  | .list xs _ => some xs
  | .typedList _ xs => some xs
  | _ => none

/-- The members of a value of the map family. -/
def mapEntries? : Value → Option (List (String × Value))
  | .map es _ => some es
  | .pairs es => some es
  | .typedMap _ es => some es
  | _ => none

/-- The captured bindings a function's signatures carry. -/
def captures (sigs : List Sig) : List (String × Value) :=
  sigs.flatMap fun s => match s.impl with
    | .boru _ captured _ _ _ _ => captured
    | .macro _ captured => captured
    | _ => []

mutual
/-- DEEP EQUALITY (core/go `DeepEqual`): `none` is `none`; two bounded
    scalars and two bare types are equal as types; a scalar pair by the
    shared leaf rule; two lists element by element — a typed list by its
    elements, whatever its tag; two maps member by member, whatever
    their order; two instances of the SAME class field by field; two
    functions by what they are — the same function, or the same captured
    values and the same text, the name left out; two type bodies as
    types. Anything else is not equal. -/
def deepEqual : Nat → Value → Value → Bool
  | 0, _, _ => false
  | fuel + 1, a, b =>
    let a := a.unquote
    let b := b.unquote
    if a.typeOf == TNone && b.typeOf == TNone then true
    else match a, b with
    | .bounded _ _ _ _ _, .bounded _ _ _ _ _ => a.typeOf == b.typeOf && valuesEqual (a.size + b.size + 4) a b
    | .bounded _ _ _ _ _, _ | _, .bounded _ _ _ _ _ => false
    | _, _ =>
      if a.isBareTypeNode && b.isBareTypeNode then a.typeOf == b.typeOf
      else match scalarFamilyEqual a b with
      | some r => r
      | none =>
        match listElems? a, listElems? b with
        | some xs, some ys => deepEqualList fuel xs ys
        | _, _ =>
          match mapEntries? a, mapEntries? b with
          | some ea, some eb => ea.length == eb.length && deepEqualEntries fuel ea eb
          | _, _ =>
            match a, b with
            | .obj pa _ _ _ fa, .obj pb _ _ _ fb =>
              pa == pb && fa.length == fb.length && deepEqualEntries fuel fa fb
            | .fn _ sa ia _, .fn _ sb ib _ =>
              ia == ib || (deepEqualEntries fuel (captures sa) (captures sb)
                && (captures sa).length == (captures sb).length && canon a == canon b)
            -- a WORD is its name and its modifiers, and nothing else
            | .word wa, .word wb => wa == wb
            | _, _ =>
              TypeInstall.isTypeBody a && TypeInstall.isTypeBody b && familyOf a == familyOf b
                && valuesEqual (a.size + b.size + 4) a b
def deepEqualList : Nat → List Value → List Value → Bool
  | 0, _, _ => false
  | _ + 1, [], [] => true
  | fuel + 1, x :: xs, y :: ys => deepEqual fuel x y && deepEqualList fuel xs ys
  | _ + 1, _, _ => false
def deepEqualEntries : Nat → List (String × Value) → List (String × Value) → Bool
  | 0, _, _ => false
  | _ + 1, [], _ => true
  | fuel + 1, (k, v) :: rest, other =>
    (match other.lookup k with
     | some w => deepEqual fuel v w
     | none => false) && deepEqualEntries fuel rest other
end

/-- `a deq b`. -/
def deq (a b : Value) : Bool := deepEqual (2 * (a.size + b.size) + 8) a b

/-- EXACT EQUALITY (core/go `ExactEqual`), or nothing where the answer
    is which store a container is — outside the model.

    `none` is `none`. Two bounded scalars are equal as types. A function
    is equal to itself and to no other. Two type bodies are equal as
    types. A scalar pair by the shared leaf rule. Two lists, and two
    maps, are equal when they are ONE container: so two that differ in
    what they hold are not, two EMPTY lists are, and of two that hold
    the same things nothing can be said here. An instance is equal to
    itself. Anything else is not equal. -/
def exactEqual (a b : Value) : Option Bool :=
  let a := a.unquote
  let b := b.unquote
  if a.typeOf == TNone && b.typeOf == TNone then some true
  else match a, b with
  | .bounded _ _ _ _ _, .bounded _ _ _ _ _ => some (a.typeOf == b.typeOf && valuesEqual (a.size + b.size + 4) a b)
  | .bounded _ _ _ _ _, _ | _, .bounded _ _ _ _ _ => some false
  | .fn _ _ ia _, .fn _ _ ib _ => some (ia == ib)
  | .fn _ _ _ _, _ => some false
  | _, _ =>
    if TypeInstall.isTypeBody a && TypeInstall.isTypeBody b then
      some (familyOf a == familyOf b && valuesEqual (a.size + b.size + 4) a b)
    else match scalarFamilyEqual a b with
    | some r => some r
    | none =>
      match a, b with
      | .list xs _, .list ys _ =>
        if !deq a b then some false
        else if xs.isEmpty && ys.isEmpty then some true
        else none
      | .map _ _, .map _ _ | .pairs _, .pairs _ | .map _ _, .pairs _ | .pairs _, .map _ _ =>
        if !deq a b then some false else none
      | .obj _ _ _ ia _, .obj _ _ _ ib _ => some (ia == ib)
      -- a WORD is its name and its modifiers: the one code value with
      -- nothing behind it to be the same or another
      | .word wa, .word wb => some (wa == wb)
      | _, _ => some false

/-- IS THE ORDER OF TWO VALUES THEIR FAMILY'S (core/go
    `compareValuesClassified`, `viaFamily`): a comparer on the walk up
    from their common ancestor owns it — other than the catch-all at
    `Scalar`, which orders two scalars of different families — or the
    two are of one type.

    A BOUNDED SCALAR has no family's order: every comparer on the way up
    declines it, and the catch-all is what answers. So it is ordered
    against what sits at its own base — `(Integer gte 1 lte 5)` against
    an Integer, against the type `Integer`, against another bound of
    Integer — and against nothing else: not a Float, not `Number`, not a
    value tagged with a newtype of Integer. A bound of String sits at
    `String`, where no string does (a string is at one of its two
    leaves), so it is ordered against the type and against no string. -/
def viaFamily (a b : Value) : Bool :=
  let a := a.unquote
  let b := b.unquote
  let ta := if a.isConcrete then nodeFamily a.typeOf else a.typeOf
  let tb := if b.isConcrete then nodeFamily b.typeOf else b.typeOf
  let isBounded : Value → Bool
    | .bounded _ _ _ _ _ => true
    | _ => false
  if isBounded a || isBounded b then ta == tb
  else match comparerFamily? ta tb with
    | some f => ta == tb || f != "Scalar"
    | none => ta == tb

/-- THE ORDER WITHIN A FAMILY (core/go `orderedCompare`): -1, 0 or 1, or
    `incomparable` where the two share no family. -/
def orderedCompare (a b : Value) : Except BoruError Int :=
  if viaFamily a b then
    pure (match cmp a b with | .lt => -1 | .eq => 0 | .gt => 1)
  else throw { code := "incomparable", detail := "cannot order values of different families" }

/-- THE TOTAL ORDER as a word answers it (core/go `TcmpHandler`). -/
def totalCompare (a b : Value) : Int :=
  match cmp a b with | .lt => -1 | .eq => 0 | .gt => 1

end Equal
end Boru.Core
