/-
  Boru.Core.Theorems.Equal — the two equalities and the two orders.

  The kernel answers four questions about two values. EXACT equality
  (`eq`): are they the same value — which, for a container, an instance
  and a function, means the same ONE. DEEP equality (`deq`): do they hold
  the same. The order WITHIN A FAMILY (`cmp`): which comes first, refused
  where the two share no family. And the TOTAL order (`tcmp`), which
  answers for any two.

  This file states: that equality crosses no family and is never an
  error; that numbers are equal by magnitude across their leaves, and
  where that departs from the order's tie; that a bare type is no value;
  that the two equalities are one question off the containers; that a
  container is deeply equal to what holds the same and exactly equal only
  to itself — the part of that the model can state; that deep equality is
  an equivalence; that a word is its name; that the family order is the
  total order where it answers at all, and where it does not; and that a
  bounded scalar has no family's order.

  Four things the kernel does that the rule does not say are stated here
  as the kernel has them, and marked: NUR393 (two typed containers are
  equal where their child constraints are, whatever each retains), NUR505
  (a Float under a newtype of `Number` is read as zero), NUR506 (two
  values under a newtype of `Scalar` are compared by their print) and
  NUR507 (a bare type under `String`, `Boolean` or `Atom` is equal to
  the family's zero value).

  Discharged by `native_decide` over the stated domains: the equalities
  and the orders directly, and the machine over the corpus fixture —
  `eqq`, `neqq`, `deqq`, `cmpq` and `tcmpq` are the kernel's handlers
  behind `eq`, `neq`, `deq`, `cmp` and `tcmp`.
-/
import Boru.Core.Theorems.Interp
import Boru.Core.Theorems.Newtype

namespace Boru.Core.EqualThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.Newtype (typeqNew tagq)
open Boru.Core.Equal

def int (n : Int) : Value := .int n
def quot (vs : List Value) : Value := .list vs false
def flt (s : String) : Value := .float ((F64.ofString? s).getD (F64.zero false))
def nan : Value := flt "nan"
/-- `(base gte lo lte hi)`. -/
def between (base : TypeId) (lo hi : Value) : Value := .bounded base (some lo) true (some hi) true

/-- Scalars and bare types: one or two of each family. -/
def leaves : List Value :=
  [int 0, int 1, int (-3), flt "1.0", flt "1.5", flt "0.0", flt "-0.0", .str "", .str "a", .str "1",
   .bool true, .bool false, .atom "a", .atom "b", .none,
   .typeLit TInteger, .typeLit "Scalar/Number/Float", .typeLit "Scalar/Number", .typeLit TString,
   .typeLit TBoolean, .typeLit TAtom, .typeLit TList, .typeLit TMap, .typeLit TAny]

/-- Containers, plain and typed, and words held as data. -/
def holders : List Value :=
  [quot [], quot [int 1], quot [int 1, int 2], quot [int 2, int 1], quot [flt "1.0"], quot [quot [int 1]],
   .map [] false, .map [("a", int 1)] false, .map [("a", int 1), ("b", int 2)] false,
   .map [("b", int 2), ("a", int 1)] false, .pairs [("a", int 1)],
   .typedList (.typeLit TInteger) [int 1], .typedList (.typeLit TInteger) [int 2],
   .typedList (.typeLit TString) [int 1], .typedList (.typeLit TInteger) [],
   .typedMap (.typeLit TInteger) [("a", int 1)],
   quot [w "a"], quot [w "b"]]

def domain : List Value := leaves ++ holders

/-- The family a leaf of the domain is in, by name. -/
def family : Value → String
  | .int _ | .float _ => "number"
  | .str _ => "string"
  | .bool _ => "boolean"
  | .atom _ => "atom"
  | .none => "none"
  | _ => "type"

def concreteLeaves : List Value := leaves.filter (·.isConcrete)

/-! ## Exact equality -/

/-- EQUALITY CROSSES NO FAMILY, AND ASKING IS NEVER AN ERROR. Two
    concrete scalars of different families are not equal — the string of
    a number's digits is not the number, zero is not `false`, an atom is
    not the string of its name — and every value of the domain is equal
    to itself. -/
theorem equality_crosses_no_family :
    (concreteLeaves.all fun a => concreteLeaves.all fun b =>
      family a == family b || exactEqual a b == some false) = true ∧
    (leaves.all fun a => exactEqual a a == some true) = true ∧
    out [int 1, w "eqq", .str "1"] = "false" ∧
    out [int 0, w "eqq", .bool false] = "false" ∧
    out [.str "foo", w "eqq", .atom "foo"] = "false" ∧
    out [.none, w "eqq", int 0] = "false" := by
  native_decide

/-- TWO NUMBERS ARE EQUAL BY MAGNITUDE, WHATEVER THEIR LEAVES — and this
    is not the order's tie. The Integer and the Float of one magnitude
    are equal and tie. The two zeros are EQUAL and the order keeps them
    apart. A NaN ties with itself in the order and is EQUAL TO NOTHING,
    itself included. Two Integers are compared exactly beyond 2^53; an
    Integer against a Float is read as the Float nearest it. -/
theorem numbers_are_equal_by_magnitude :
    numbersEqual (int 1) (flt "1.0") = true ∧
    compareNumbers (int 1) (flt "1.0") = .eq ∧
    numbersEqual (int 1) (flt "1.5") = false ∧
    numbersEqual (flt "0.0") (flt "-0.0") = true ∧
    compareNumbers (flt "0.0") (flt "-0.0") = .gt ∧
    numbersEqual (int 0) (flt "-0.0") = true ∧
    numbersEqual nan nan = false ∧
    compareNumbers nan nan = .eq ∧
    numbersEqual (int 9007199254740993) (int 9007199254740992) = false ∧
    numbersEqual (int 9007199254740993) (flt "9007199254740992.0") = true ∧
    out [int 1, w "eqq", flt "1.0"] = "true" ∧
    out [flt "0.0", w "eqq", flt "-0.0"] = "true" ∧
    out [flt "0.0", w "cmpq", flt "-0.0"] = "1" := by
  native_decide

/-- A BARE TYPE IS NO VALUE. A type is equal to itself and to no other
    type; and a bare numeric type is equal to no number — the type
    `Integer` is not the value zero, under either equality. -/
theorem a_bare_type_is_no_value :
    (leaves.all fun a => leaves.all fun b =>
      !(a.isBareTypeNode && b.isBareTypeNode) || exactEqual a b == some (a.typeOf == b.typeOf)) = true ∧
    (leaves.all fun a => leaves.all fun b =>
      !(a.isBareTypeNode && b.isConcrete && b.typeOf != TNone) ||
        (exactEqual a b == some false && exactEqual b a == some false && !deq a b)) = true ∧
    out [.typeLit TInteger, w "eqq", int 0] = "false" ∧
    out [.typeLit TNone, w "eqq", .none] = "true" := by
  native_decide

/-- OFF THE CONTAINERS THE TWO EQUALITIES ARE ONE QUESTION: on every pair
    of scalars and bare types, exact and deep equality answer alike. -/
theorem the_two_equalities_agree_on_a_leaf :
    (leaves.all fun a => leaves.all fun b => exactEqual a b == some (deq a b)) = true := by
  native_decide

/-! ## Containers -/

/-- A CONTAINER IS DEEPLY EQUAL TO WHAT HOLDS THE SAME, AND EXACTLY EQUAL
    ONLY TO ITSELF. Deep equality reads two lists member by member and
    two maps key by key, whatever the order of a map's members. Exact
    equality asks whether the two are ONE container: two that hold
    different things are not, and two empty lists are — and of two that
    are the same value, part for part, the model states nothing, because
    which store a value is, is not part of a value here. A pair is not a
    container: it is type content, and equal as a type is. -/
theorem a_container_is_what_it_holds_and_is_itself :
    deq (quot [int 1, int 2]) (quot [int 1, int 2]) = true ∧
    deq (quot [int 1, int 2]) (quot [int 2, int 1]) = false ∧
    deq (quot [int 1]) (quot [flt "1.0"]) = true ∧
    deq (.map [("a", int 1), ("b", int 2)] false) (.map [("b", int 2), ("a", int 1)] false) = true ∧
    deq (.pairs [("a", int 1)]) (.map [("a", int 1)] false) = true ∧
    deq (quot [int 1]) (.map [("a", int 1)] false) = false ∧
    exactEqual (quot [int 1, int 2]) (quot [int 1, int 3]) = some false ∧
    exactEqual (quot [int 1, int 2]) (quot [int 1, int 2]) = none ∧
    -- two that are not the same value are two containers, deeply equal or not
    exactEqual (quot [int 1]) (quot [flt "1.0"]) = some false ∧
    exactEqual (.map [("a", int 1), ("b", int 2)] false) (.map [("b", int 2), ("a", int 1)] false) = some false ∧
    -- and a list is itself whatever it holds: one that holds a NaN is not
    -- deeply equal to itself, and may still be the one list
    deq (quot [nan]) (quot [nan]) = false ∧
    exactEqual (quot [nan]) (quot [nan]) = none ∧
    -- a pair is type content, equal as a type is: by what it holds
    exactEqual (.pairs [("a", int 1)]) (.pairs [("a", int 1)]) = some true ∧
    exactEqual (.pairs [("a", quot [int 1])]) (.pairs [("a", quot [int 1])]) = some true ∧
    exactEqual (.pairs [("a", int 1)]) (.pairs [("a", int 2)]) = some false ∧
    exactEqual (.pairs [("a", int 1)]) (.map [("a", int 1)] false) = some false ∧
    exactEqual (.map [("a", int 1)] false) (.map [("a", int 1)] false) = none ∧
    exactEqual (.map [("a", int 1)] false) (.map [("a", int 2)] false) = some false ∧
    exactEqual (quot []) (quot []) = some true ∧
    exactEqual (quot []) (.map [] false) = some false ∧
    -- a container the model cannot place is refused by the fixture word, not answered
    out [quot [int 1], w "eqq", quot [int 1]] = "ERROR:unmodelled" ∧
    out [quot [int 1], w "eqq", quot [int 2]] = "false" ∧
    out [quot [int 1], w "deqq", quot [int 1]] = "true" := by
  native_decide

/-- A TYPED CONTAINER, DEEPLY, IS WHAT IT HOLDS: it is deeply equal to
    the plain container of its members, and its child constraint is not
    asked — two typed lists of different children with the same members
    are deeply equal. -/
theorem deeply_a_typed_container_is_its_members :
    deq (.typedList (.typeLit TInteger) [int 1, int 2]) (quot [int 1, int 2]) = true ∧
    deq (.typedList (.typeLit TInteger) [int 1]) (.typedList (.typeLit TString) [int 1]) = true ∧
    deq (.typedList (.typeLit TInteger) [int 1]) (.typedList (.typeLit TInteger) [int 2]) = false ∧
    deq (.typedList (.typeLit TInteger) []) (quot []) = true ∧
    deq (.typedMap (.typeLit TInteger) [("a", int 1)]) (.map [("a", int 1)] false) = true ∧
    -- a typed map retains a key written twice, and is read as a map is:
    -- the last value written under it
    deq (.typedMap (.typeLit TInteger) [("a", int 1), ("a", int 2)]) (.map [("a", int 2)] false) = true ∧
    deq (.typedMap (.typeLit TInteger) [("a", int 1), ("a", int 2)]) (.map [("a", int 1)] false) = false ∧
    deq (.typedMap (.typeLit TInteger) [("a", int 1), ("a", int 2)])
      (.typedMap (.typeLit TInteger) [("a", int 1), ("a", int 2)]) = true ∧
    totalCompare (.typedMap (.typeLit TInteger) [("a", int 1), ("a", int 2)])
      (.map [("a", int 2), ("b", int 3)] false) = -1 := by
  native_decide

/-- NUR393, AS THE KERNEL HAS IT: EXACTLY, A TYPED CONTAINER IS ITS CHILD
    CONSTRAINT. What each retains is never read: `[:Integer 1]` and
    `[:Integer 2]` are exactly equal, where deep equality has them
    differ — and so they are ONE alternative of a union. And because
    resolution asks this equality whether an alternative changed, a
    union that was canonical already is left as written: the word a
    typed alternative retains is never resolved, where a plain list's
    is. -/
theorem nur393_exactly_a_typed_container_is_its_child :
    exactEqual (.typedList (.typeLit TInteger) [int 1]) (.typedList (.typeLit TInteger) [int 2]) = some true ∧
    deq (.typedList (.typeLit TInteger) [int 1]) (.typedList (.typeLit TInteger) [int 2]) = false ∧
    exactEqual (.typedList (.typeLit TInteger) [int 1]) (.typedList (.typeLit TString) [int 1]) = some false ∧
    exactEqual (.typedMap (.typeLit TInteger) [("a", int 1)]) (.typedMap (.typeLit TInteger) [("a", int 2)])
      = some true ∧
    out [.disjunct [.typedList (.typeLit TInteger) [int 1], .typedList (.typeLit TInteger) [int 2]]]
      = "[:Integer 1]" ∧
    out [.disjunct [.typedList (.typeLit TAny) [w "foo"]]] = "[:Any foo]" ∧
    out [.disjunct [quot [w "foo"]]] = "[foo/q]" ∧
    -- the same two alternatives, written in the other order, are resolved
    out [.disjunct [int 5, .typedList (.typeLit TAny) [w "foo"]]] = "5 tor [:Any foo]" ∧
    out [.disjunct [.typedList (.typeLit TAny) [w "foo"], int 5]] = "5 tor [:Any foo/q]" ∧
    -- an empty list is not "changed" by being rebuilt; a list that holds
    -- something is, and so is an empty map
    out [.disjunct [quot [], .typedList (.typeLit TAny) [w "foo"]]] = "[] tor [:Any foo]" ∧
    out [.disjunct [quot [int 1], .typedList (.typeLit TAny) [w "foo"]]] = "[1] tor [:Any foo/q]" ∧
    out [.disjunct [.map [] false, .typedList (.typeLit TAny) [w "foo"]]] = "[:Any foo/q] tor {}" := by
  native_decide

/-- DEEP EQUALITY IS AN EQUIVALENCE over the domain: every value is
    deeply equal to itself, the question is the same from either side,
    and two values deeply equal to a third are deeply equal. (A NaN is
    outside the domain: it is equal to nothing.) -/
theorem deep_equality_is_an_equivalence :
    (domain.all fun a => deq a a) = true ∧
    (domain.all fun a => domain.all fun b => deq a b == deq b a) = true ∧
    (domain.all fun a => domain.all fun b => domain.all fun c =>
      !(deq a b && deq b c) || deq a c) = true ∧
    deq nan nan = false := by
  native_decide

/-- WHERE EXACT EQUALITY ANSWERS, DEEP EQUALITY FOLLOWS IT — except for
    the typed containers of NUR393: over the rest of the domain, two
    values exactly equal are deeply equal. -/
theorem exactly_equal_is_deeply_equal :
    (domain.all fun a => domain.all fun b =>
      let typed : Value → Bool
        | .typedList _ _ | .typedMap _ _ => true
        | _ => false
      typed a || typed b || exactEqual a b != some true || deq a b) = true := by
  native_decide

/-- A WORD IS ITS NAME AND ITS MODIFIERS: held as data, a word is equal
    to the same word under both equalities, and `f/v` and `f` are two
    words. -/
theorem a_word_is_its_name_and_its_modifiers :
    exactEqual (w "a") (w "a") = some true ∧
    exactEqual (w "a") (w "b") = some false ∧
    exactEqual (.word { name := "f", forceVal := true }) (w "f") = some false ∧
    deq (quot [w "a"]) (quot [w "a"]) = true ∧
    deq (quot [.word { name := "f", forceVal := true }]) (quot [w "f"]) = false := by
  native_decide

/-! ## The two orders -/

/-- THE FAMILY ORDER IS THE TOTAL ORDER WHERE IT ANSWERS AT ALL. Two
    values share a family where a family's comparer owns their order, or
    where they are of one type; there the family order's answer is the
    total order's. Everywhere else it is refused — and the total order
    answers for every pair. -/
theorem the_family_order_is_the_total_order_or_refused :
    (domain.all fun a => domain.all fun b =>
      match orderedCompare a b with
      | .ok n => viaFamily a b && n == totalCompare a b
      | .error e => !viaFamily a b && e.code == "incomparable") = true ∧
    out [int 1, w "cmpq", .str "a"] = "ERROR:incomparable" ∧
    out [int 1, w "tcmpq", .str "a"] = "-1" ∧
    out [int 1, w "cmpq", flt "1.5"] = "-1" ∧
    out [.typeLit TInteger, w "cmpq", int 5] = "-1" ∧
    out [.typeLit TInteger, w "cmpq", .typeLit TString] = "ERROR:incomparable" := by
  native_decide

/-- TWO OF ONE FAMILY ARE ALWAYS ORDERED: over the scalars and types of
    the domain, two concrete values of one family, and two values of one
    type, share a family — numbers across their leaves. -/
theorem one_family_is_always_ordered :
    (concreteLeaves.all fun a => concreteLeaves.all fun b =>
      family a != family b || viaFamily a b) = true ∧
    (concreteLeaves.all fun a => concreteLeaves.all fun b =>
      family a == family b || !viaFamily a b) = true ∧
    (holders.all fun a => holders.all fun b => a.typeOf != b.typeOf || viaFamily a b) = true := by
  native_decide

/-- THE TOTAL ORDER READS THE SAME FROM EITHER SIDE: over the domain,
    `a` against `b` is the reverse of `b` against `a`, and every value
    ties with itself. -/
theorem the_total_order_reads_the_same_from_either_side :
    (domain.all fun a => domain.all fun b => totalCompare a b == -(totalCompare b a)) = true ∧
    (domain.all fun a => totalCompare a a == 0) = true := by
  native_decide

/-- A BOUNDED SCALAR HAS NO FAMILY'S ORDER. Every family's comparer
    declines it, so it is ordered only against what sits at its own
    base: an Integer, the type `Integer`, another bound of Integer — and
    not a Float, not `Number`, not a bound of another base, where two
    plain numbers are ordered across their leaves. A bound of String
    sits at `String`, where no string does: it is ordered against the
    type and against no string. -/
theorem a_bounded_scalar_has_no_familys_order :
    viaFamily (between TInteger (int 1) (int 5)) (int 1) = true ∧
    viaFamily (between TInteger (int 1) (int 5)) (.typeLit TInteger) = true ∧
    viaFamily (between TInteger (int 1) (int 5)) (between TInteger (int 1) (int 9)) = true ∧
    viaFamily (between TInteger (int 1) (int 5)) (flt "1.5") = false ∧
    viaFamily (between TInteger (int 1) (int 5)) (.typeLit "Scalar/Number") = false ∧
    viaFamily (between TInteger (int 1) (int 5)) (between "Scalar/Number" (int 1) (int 5)) = false ∧
    viaFamily (int 1) (flt "1.5") = true ∧
    viaFamily (between TString (.str "a") (.str "c")) (.typeLit TString) = true ∧
    viaFamily (between TString (.str "a") (.str "c")) (.str "a") = false ∧
    -- the total order answers every one of them
    totalCompare (between TInteger (int 1) (int 5)) (flt "1.5") = -1 := by
  native_decide

/-! ## Under a newtype -/

def typeNumber : Value := .typeLit "Scalar/Number"
def typeScalar : Value := .typeLit "Scalar"

/-- NUR507, AS THE KERNEL HAS IT: A BARE TYPE UNDER `String`, `Boolean` OR
    `Atom` IS READ AS THE FAMILY'S ZERO. The number arm of the scalar
    equality refuses a bare type; the other three read their operands
    and drop a failed read. So a newtype of `String` — the type, bare —
    is equal to the empty string, under both equalities and from either
    side, and to the empty string tagged with it; a newtype of `Boolean`
    is equal to `false`. `String` itself is not (it is asked as a
    `Scalar`), a newtype of `Integer` is not zero, and the order still
    has the type before the value. -/
theorem nur507_a_bare_type_under_a_scalar_family_is_its_zero :
    out (typeqNew "S" (.typeLit TString) ++ [w "S", w "eqq", .str ""]) = "true" ∧
    out (typeqNew "S" (.typeLit TString) ++ [.str "", w "eqq", w "S"]) = "true" ∧
    out (typeqNew "S" (.typeLit TString) ++ [w "S", w "deqq", .str ""]) = "true" ∧
    out (typeqNew "S" (.typeLit TString) ++ [w "S", w "eqq", .str "a"]) = "false" ∧
    out (typeqNew "S" (.typeLit TString) ++ [w "S", w "eqq"] ++ tagq "S" (.str "")) = "true" ∧
    out (typeqNew "S" (.typeLit TString) ++ [w "S", w "cmpq", .str ""]) = "-1" ∧
    out (typeqNew "B" (.typeLit TBoolean) ++ [w "B", w "eqq", .bool false]) = "true" ∧
    out (typeqNew "B" (.typeLit TBoolean) ++ [w "B", w "eqq", .bool true]) = "false" ∧
    out [.typeLit TString, w "eqq", .str ""] = "false" ∧
    out (typeqNew "N" (.typeLit TInteger) ++ [w "N", w "eqq", int 0]) = "false" := by
  native_decide

/-- UNDER A NEWTYPE OF ITS OWN TYPE A VALUE IS WHAT IT HOLDS: the tag is
    no part of either equality or of the order. -/
theorem under_a_newtype_of_its_own_type_a_value_is_what_it_holds :
    out (typeqNew "N" (.typeLit TInteger) ++ tagq "N" (int 1) ++ [w "eqq", int 1]) = "true" ∧
    out (typeqNew "N" (.typeLit TInteger) ++ tagq "N" (int 1) ++ [w "eqq", flt "1.0"]) = "true" ∧
    out (typeqNew "N" (.typeLit TInteger) ++ tagq "N" (int 10) ++ [w "cmpq"] ++ tagq "N" (int 9)) = "1" ∧
    out (typeqNew "N" (.typeLit TInteger) ++ tagq "N" (int 9007199254740993) ++ [w "eqq"]
      ++ tagq "N" (int 9007199254740992)) = "false" := by
  native_decide

/-- NUR505, AS THE KERNEL HAS IT: A NUMBER IS READ BY THE LEAF ITS TYPE
    SITS UNDER. A value under a newtype of `Number` itself is under no
    leaf: it is read as an Integer and then as the Float nearest it — so
    two Integers beyond 2^53 that differ are equal there — and a FLOAT is
    no Integer, the failed read is dropped, and the value is ZERO: it is
    not equal to the Float it holds, it is equal to zero and to every
    other Float so tagged, and it sorts before 1. -/
theorem nur505_a_float_under_a_newtype_of_number_is_read_as_zero :
    out (typeqNew "M" typeNumber ++ tagq "M" (int 5) ++ [w "eqq", int 5]) = "true" ∧
    out (typeqNew "M" typeNumber ++ tagq "M" (flt "1.5") ++ [w "eqq", flt "1.5"]) = "false" ∧
    out (typeqNew "M" typeNumber ++ tagq "M" (flt "1.5") ++ [w "eqq", int 0]) = "true" ∧
    out (typeqNew "M" typeNumber ++ tagq "M" (flt "1.5") ++ [w "eqq"] ++ tagq "M" (flt "2.5")) = "true" ∧
    out (typeqNew "M" typeNumber ++ tagq "M" (int 1) ++ [w "eqq"] ++ tagq "M" (flt "1.0")) = "false" ∧
    out (typeqNew "M" typeNumber ++ tagq "M" (flt "1.5") ++ [w "cmpq", int 1]) = "-1" ∧
    out (typeqNew "M" typeNumber ++ tagq "M" (int 9007199254740993) ++ [w "eqq"]
      ++ tagq "M" (int 9007199254740992)) = "true" := by
  native_decide

/-- NUR506, AS THE KERNEL HAS IT: TWO VALUES UNDER A NEWTYPE OF `Scalar`
    ARE COMPARED BY THEIR PRINT. No family's rule reads them, and the
    catch-all compares the engine's own dump of each — the type's name
    around the bare payload. So the String `'true'` and the Boolean are
    equal, as are `'1'`, `1` and `1.0`; the two zeros, equal as plain
    numbers, are not; and 10 sorts before 9, as text does. -/
theorem nur506_under_a_newtype_of_scalar_values_are_compared_by_their_print :
    out (typeqNew "S" typeScalar ++ tagq "S" (.str "true") ++ [w "eqq"] ++ tagq "S" (.bool true)) = "true" ∧
    out (typeqNew "S" typeScalar ++ tagq "S" (.str "1") ++ [w "eqq"] ++ tagq "S" (int 1)) = "true" ∧
    out (typeqNew "S" typeScalar ++ tagq "S" (int 1) ++ [w "eqq"] ++ tagq "S" (flt "1.0")) = "true" ∧
    out (typeqNew "S" typeScalar ++ tagq "S" (flt "0.0") ++ [w "eqq"] ++ tagq "S" (flt "-0.0")) = "false" ∧
    out (typeqNew "S" typeScalar ++ tagq "S" (int 1) ++ [w "eqq"] ++ tagq "S" (int 2)) = "false" ∧
    out (typeqNew "S" typeScalar ++ tagq "S" (int 10) ++ [w "cmpq"] ++ tagq "S" (int 9)) = "-1" ∧
    out (typeqNew "S" typeScalar ++ tagq "S" (int 10) ++ [w "tcmpq"] ++ tagq "S" (int 9)) = "-1" ∧
    -- against the plain value it holds: not equal, and no family's order
    out (typeqNew "S" typeScalar ++ tagq "S" (int 1) ++ [w "eqq", int 1]) = "false" ∧
    out (typeqNew "S" typeScalar ++ tagq "S" (int 1) ++ [w "cmpq", int 1]) = "ERROR:incomparable" := by
  native_decide

/-- THE DUMP OF A FLOAT is Go's `%v`: the shortest digits that read back,
    with no point on a whole number, and an exponent from a million up
    and below a ten-thousandth. -/
theorem the_dump_of_a_float :
    ((F64.ofString? "1.5").map F64.goV) = some "1.5" ∧
    ((F64.ofString? "1.0").map F64.goV) = some "1" ∧
    ((F64.ofString? "-0.0").map F64.goV) = some "-0" ∧
    ((F64.ofString? "100000.0").map F64.goV) = some "100000" ∧
    ((F64.ofString? "1000000.0").map F64.goV) = some "1e+06" ∧
    ((F64.ofString? "1234567.5").map F64.goV) = some "1.2345675e+06" ∧
    ((F64.ofString? "0.0001").map F64.goV) = some "0.0001" ∧
    ((F64.ofString? "0.00001").map F64.goV) = some "1e-05" ∧
    ((F64.ofString? "nan").map F64.goV) = some "NaN" ∧
    ((F64.ofString? "-inf").map F64.goV) = some "-Inf" := by
  native_decide

end Boru.Core.EqualThm
