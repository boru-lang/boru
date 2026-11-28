/-
  Boru.Core.Theorems.Bounded — the bounded scalar.

  `T gt b` — and `gte`, `lt`, `lte` — is the type of the values of a
  scalar base on one side of a bound, and `between lo hi T` the type of
  those within two. A bounded scalar is a value NODE: it sits at its base
  and carries its bounds, and it prints in the comparison vocabulary.

  Its own rules are two. A VALUE of the base is a member exactly when it
  is within the bounds, and the meet is the value. Two bounded scalars of
  one base meet as the INTERSECTION of their bounds — the bounds are
  compared, not the values between them. Everything else is the
  lattice's: a type at or above the base leaves it standing, and any
  other has no meet with it.

  Its complement is taken within the base — the other side of each bound,
  inclusiveness flipped — and joined with the complement of the base.

  A name bound to a bounded scalar is a minted node under the base whose
  members are the values within the bounds.

  Four things the kernel does that the rule does not say are stated here
  as the kernel has them, and marked: NUR433 (the comparison words build
  over the BOUND's base and drop the type they were given), NUR434 (a
  bounded scalar passes for a value of its base), NUR435 (a named one does
  not meet a union or a complement that its bounds meet), and NUR411,
  which it shares with a union and a complement. A fifth was found beside
  them, in the complement: NUR436 (the complement of a type directly
  under `Any` is `Never`).

  And three rules the search for these found the model without, each
  stated at the end: a map pattern is judged when the call completes; an
  anonymous newtype is false as a condition; a singleton of `none` is
  taken for the value.

  Discharged by `native_decide` over the stated domains: the unifier and
  the installer directly, and the machine over the corpus fixture —
  `gtq b T` is the kernel's dependent signature, `betweenq` its `between`.
-/
import Boru.Core.Theorems.Negation

namespace Boru.Core.Bounded
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Core.Negation (quot one refused node notq defF builtinTypes)
open Boru.Corespec (fixtureDefs)

/-! ## The domains -/

def TNumber : TypeId := "Scalar/Number"

/-- The Integers on one side of a bound, and between two. -/
def above (b : Int) (incl : Bool) : Value := .bounded TInteger (some (.int b)) incl none false
def below (b : Int) (incl : Bool) : Value := .bounded TInteger none false (some (.int b)) incl
def within (lo hi : Int) : Value := .bounded TInteger (some (.int lo)) true (some (.int hi)) true

def bounds : List Int := [1, 5, 10, 20]

/-- Every ray over the bounds, strict and inclusive, and three intervals —
    one of them a single point. -/
def scalars : List Value :=
  (bounds.flatMap fun b => [above b false, above b true, below b false, below b true])
    ++ [within 1 5, within 5 20, within 10 10]

def nums : List Int := [-3, 0, 1, 2, 5, 6, 9, 10, 11, 15, 20, 21]

/-- What the bounds MEAN, as arithmetic. -/
def member (t : Value) (n : Int) : Bool :=
  match t with
  | .bounded _ lo li hi hInc =>
    (match lo with
     | some (.int l) => if li then l ≤ n else l < n
     | _ => true)
    && (match hi with
     | some (.int h) => if hInc then n ≤ h else n < h
     | _ => true)
  | _ => false

def built (e : Except String Value) : Option Value := e.toOption

/-- `( gtq b T )` and its siblings, `; typeq Big ( gtq 10 Integer ) ;`, as
    tokens. -/
def call (word : String) (b : Int) (t : TypeId) : List Value :=
  [.openParen, w word, .int b, .typeLit t, .closeParen]
def typeqBig : List Value := [.endMark, w "typeq", w "Big"] ++ call "gtq" 10 TInteger ++ [.endMark]
def big : Value := node "Big" (above 10 false)

/-! ## The type -/

/-- A BOUNDED SCALAR IS A TYPE AT ITS BASE. It is a type with a payload —
    no bare node — whose lattice position is its base, and it prints as
    the base and its bounds in the comparison vocabulary. The constructors
    make it of a bound and a scalar type; `between` with its low bound
    above its high one is `Never`. The base is the nearest type above the
    one given that declares itself a base. -/
theorem a_bounded_scalar_is_a_type_at_its_base :
    ((scalars.all fun t => t.isType && t.isConcrete && !t.isBareTypeNode && t.typeOf == TInteger) &&
     canon (above 10 false) == "(Integer gt 10)" && canon (above 10 true) == "(Integer gte 10)" &&
     canon (below 10 false) == "(Integer lt 10)" && canon (below 10 true) == "(Integer lte 10)" &&
     canon (within 1 5) == "(Integer gte 1 lte 5)" &&
     canon (.bounded TString (some (.str "m")) false none false) == "(String gt 'm')" &&
     built (boundedOf "gtq" true false (.int 10) (.typeLit TInteger)) == some (above 10 false) &&
     built (boundedOf "gteq" true true (.int 10) (.typeLit TInteger)) == some (above 10 true) &&
     built (boundedOf "ltq" false false (.int 10) (.typeLit TInteger)) == some (below 10 false) &&
     built (boundedOf "lteq" false true (.int 10) (.typeLit TInteger)) == some (below 10 true) &&
     built (betweenOf (.int 1) (.int 5) (.typeLit TInteger)) == some (within 1 5) &&
     built (betweenOf (.int 5) (.int 1) (.typeLit TInteger)) == some (.typeLit TNever) &&
     -- a bound that is no value of the base, and a type that has no base
     built (boundedOf "gtq" true false (.str "a") (.typeLit TInteger)) == none &&
     built (boundedOf "gtq" true false (.int 1) (.typeLit TString)) == none &&
     built (boundedOf "gtq" true false (.int 1) (.typeLit "Scalar")) == none &&
     built (betweenOf (.int 1) (.str "a") (.typeLit TInteger)) == none &&
     refinementBase? "Scalar/String/ProperString" == some TString &&
     refinementBase? (mintedPath TInteger "Pos" 1) == some TInteger &&
     refinementBase? TList == none) = true := by
  native_decide

/-! ## The meet -/

/-- A VALUE WITHIN THE BOUNDS IS A MEMBER, and the meet is the value —
    from either side. A strict bound excludes the bound itself and an
    inclusive one admits it: membership is the arithmetic. A value of
    another type is no member. -/
theorem a_value_within_the_bounds_is_a_member :
    (scalars.all fun t =>
      (nums.all fun n =>
        let want := if member t n then some (Value.int n) else none
        unify t (.int n) == want && unify (.int n) t == want)
      && unify t (.str "a") == none && unify t (.bool true) == none && unify t .none == none
      && unify t (quot [.int 11]) == none) = true := by
  native_decide

/-- TWO BOUNDED SCALARS OF ONE BASE MEET AS THE INTERSECTION OF THEIR
    BOUNDS. The members of the meet are exactly the values in both, and
    where the bounds cross — or touch with either side strict — there is
    no meet. The meet does not depend on the order. Of two different
    bases there is none. -/
theorem two_bounded_scalars_meet_as_the_intersection :
    ((scalars.all fun a => scalars.all fun b =>
        unify a b == unify b a &&
        nums.all fun n =>
          (match unify a b with
           | some m => member m n
           | none => false) == (member a n && member b n)) &&
     unify (above 10 false) (below 20 false)
       == some (.bounded TInteger (some (.int 10)) false (some (.int 20)) false) &&
     unify (above 10 false) (above 15 false) == some (above 15 false) &&
     unify (above 10 false) (above 10 true) == some (above 10 false) &&
     unify (above 10 true) (below 10 true) == some (within 10 10) &&
     unify (above 10 false) (below 10 true) == none &&
     unify (above 10 false) (below 5 false) == none &&
     unify (above 10 false) (.bounded TString (some (.str "a")) false none false) == none) = true := by
  native_decide

/-- THE BOUNDS ARE COMPARED, NOT THE VALUES BETWEEN THEM: the Integers
    strictly between 1 and 2 are a type — one with no member. -/
theorem the_bounds_are_compared_not_the_values_between :
    (let gap : Value := .bounded TInteger (some (.int 1)) false (some (.int 2)) false
     unify (above 1 false) (below 2 false) == some gap &&
     nums.all fun n => unify gap (.int n) == none) = true := by
  native_decide

/-- AGAINST A TYPE THE LATTICE ANSWERS, where the bounded scalar is a
    value of its base: a type at or above the base leaves it standing,
    and any other has no meet with it — from either side. (The roots
    `None`, `Never` and `Absent` rule before it, and are not in the
    domain.) -/
theorem against_a_type_the_lattice_answers :
    (scalars.all fun t =>
      (builtinTypes.filter fun ty => ty != TNone && ty != TNever && ty != TAbsent).all fun ty =>
        let want := if conforms TInteger ty then some t else none
        unify t (.typeLit ty) == want && unify (.typeLit ty) t == want) = true := by
  native_decide

/-- A UNION AND A COMPLEMENT RULE BEFORE IT: against a union the
    alternatives are asked, each against the bounded scalar; against a
    complement it is handed back where the inner type is one it is
    outside of. -/
theorem a_union_and_a_complement_rule_before_it :
    (unify (above 10 false) (.disjunct [.int 5, .int 15]) == some (.int 15) &&
     unify (.disjunct [.int 5, .int 15]) (above 10 false) == some (.int 15) &&
     unify (above 10 false) (.disjunct [.typeLit TInteger, .typeLit TString]) == some (above 10 false) &&
     unify (above 10 false) (.negation (.typeLit TString)) == some (above 10 false)) = true := by
  native_decide

/-! ## The complement -/

/-- THE COMPLEMENT IS TAKEN WITHIN THE BASE: the other side of each bound,
    with its inclusiveness flipped, joined with everything that is not of
    the base at all. Its members are exactly the values the bounded scalar
    refuses — an Integer outside the bounds, and anything that is no
    Integer. -/
theorem the_complement_is_taken_within_the_base :
    (let notInt : Value := .negation (.typeLit TInteger)
     negateType (above 10 false) == .disjunct [below 10 true, notInt] &&
     negateType (below 10 true) == .disjunct [above 10 false, notInt] &&
     negateType (within 1 5) == .disjunct [above 5 false, below 1 false, notInt] &&
     canon (negateType (above 10 false)) == "(Integer lte 10) tor tnot Integer" &&
     (scalars.all fun t =>
        (nums.all fun n => unifies (negateType t) (.int n) == !member t n)
        && unifies (negateType t) (.str "a") && unifies (negateType t) (quot [.int 11])) &&
     -- against the base only the bounded part survives
     unify (negateType (above 10 false)) (.typeLit TInteger) == some (below 10 true)) = true := by
  native_decide

/-! ## Order and truth -/

/-- IT IS ORDERED BY ITS BASE. Against a value or a type of another node
    the lattice decides, as it does for the base. At its own node the bare
    type comes first, then the bounded scalar, then a value — by the
    canonical text — and two bounded scalars are ordered by their text.
    AS A CONDITION it is what its base's bare type is. -/
theorem it_is_ordered_by_its_base :
    (cmp (.typeLit TInteger) (above 10 false) == .lt && cmp (above 10 false) (.typeLit TInteger) == .gt &&
     cmp (above 10 false) (.int 5) == .lt && cmp (.int 5) (above 10 false) == .gt &&
     cmp (above 10 false) (above 5 false) == compare "(Integer gt 10)" "(Integer gt 5)" &&
     cmp (above 10 false) (above 10 false) == .eq &&
     cmp (above 10 false) (.str "a") == cmp (.int 0) (.str "a") &&
     cmp (above 10 false) (quot [.int 1]) == cmp (.int 0) (quot [.int 1]) &&
     coerceBoolean (above 10 false) == coerceBoolean (.typeLit TInteger) &&
     !coerceBoolean (above 10 false) &&
     coerceBoolean (.bounded TString (some (.str "m")) false none false) == coerceBoolean (.typeLit TString) &&
     coerceBoolean (.bounded TString (some (.str "m")) false none false) &&
     !coerceBoolean (.bounded TBoolean (some (.bool true)) false none false)) = true := by
  native_decide

/-! ## A named bounded scalar -/

/-- A NAMED BOUNDED SCALAR IS A NODE WHOSE CONTENT IS THE BOUNDS. It is
    minted under the base and renders as its name. Its members are the
    values within the bounds; a type is not one. Against its base, and
    every type above, it is the narrower — itself, by name; against
    another bounded scalar the answer is the intersection, as bounds. -/
theorem a_named_bounded_scalar :
    ((match big with
      | .named path body => body == above 10 false && mintedParent? path == some TInteger
      | _ => false) &&
     canon big == "Big" &&
     (nums.all fun n =>
        memberMatch big (.int n) == member (above 10 false) n &&
        unify big (.int n) == (if member (above 10 false) n then some (Value.int n) else none)) &&
     !memberMatch big (.str "a") && !memberMatch big (.typeLit TInteger) &&
     unify big (.typeLit TInteger) == some big && unify big (.typeLit TNumber) == some big &&
     unify big (.typeLit TAny) == some big && unify big (.typeLit TString) == none &&
     unify big (below 20 false)
       == some (.bounded TInteger (some (.int 10)) false (some (.int 20)) false) &&
     negateType big == negateType (above 10 false)) = true := by
  native_decide

/-- THROUGH THE MACHINE: the constructors build the type — written infix
    it is the same call — and a slot and a return declared as a named one
    take a member and refuse a value outside the bounds. The comparison
    words' signature has two parameters without names, and a bounded
    scalar is not accepted where a type argument is read. -/
theorem a_slot_and_a_return_of_a_named_bounded_scalar :
    (out (call "gtq" 10 TInteger) == "(Integer gt 10)" &&
     out [.typeLit TInteger, w "gtq", .int 10] == "(Integer gt 10)" &&
     out (call "lteq" 10 TInteger) == "(Integer lte 10)" &&
     out [w "betweenq", .int 1, .int 5, .typeLit TInteger] == "(Integer gte 1 lte 5)" &&
     out [w "betweenq", .int 5, .int 1, .typeLit TInteger] == "Never" &&
     out [w "gtq", .int 10, .typeLit TList] == refused &&
     out [w "gtq", .int 10, .int 5] == refused &&
     out ([w "tyq"] ++ call "gtq" 10 TInteger) == refused &&
     out [.word { name := "gtq", forceVal := true }] == "fn [[:Scalar :Scalar][Scalar][]]" &&
     out (typeqBig ++ [w "Big"]) == "Big" &&
     out (typeqBig ++ defF "n:Big" "Any" ++ [w "f", .int 11]) == ints [11] &&
     out (typeqBig ++ defF "n:Big" "Any" ++ [w "f", .int 5]) == refused &&
     out (typeqBig ++ defF "n:Big" "Any" ++ [w "f", .str "a"]) == refused &&
     out (typeqBig ++ defF "n:Any" "Big" ++ [w "f", .int 11]) == ints [11] &&
     out (typeqBig ++ defF "n:Any" "Big" ++ [w "f", .int 5]) == "ERROR:type_error" &&
     out (typeqBig ++ defF "n:Big" "Big" ++ [.word { name := "f", forceVal := true }])
       == "fn [[n:Big][Big][n]]") = true := by
  native_decide

/-- AN UNBOUND NAME WHERE THE TYPE SHOULD STAND IS AN UNDEFINED WORD, not
    a signature that did not match: the slot claims the name as the atom
    it would be — an atom's type conforms to `Scalar` — and the name,
    stepped in its turn, is what fails. A VALUE there is refused by the
    signature. -/
theorem an_unbound_name_at_a_type_argument_slot_is_undefined :
    (out [w "gtq", .int 0, w "Zed"] == "ERROR:undefined_word" &&
     out [w "betweenq", .int 1, .int 5, w "nosuchword"] == "ERROR:undefined_word" &&
     out [w "gtq", .int 0, .int 5] == refused &&
     out [w "gtq", .int 0, .str "a"] == refused) = true := by
  native_decide

/-! ## As the kernel has it -/

/-- AS THE KERNEL HAS IT (NUR433): THE BASE IS THE BOUND'S, NOT THE
    TYPE'S. A comparison word checks its bound against the base of the
    type it was given — and builds the result over the base of the BOUND.
    So over `Number` with an Integer bound the result is over Integer,
    where `between` keeps Number; the two do not meet. And the type
    contributes nothing else: over a named bounded scalar that type's own
    bounds are gone — 3 is a member of `Big lt 5`, and no member of `Big`
    — and over a newtype the newtype is gone. -/
theorem nur433_the_base_is_the_bounds :
    (let overNumber : Value := .bounded TNumber (some (.int 1)) true (some (.int 5)) true
     built (boundedOf "gtq" true false (.int 10) (.typeLit TNumber)) == some (above 10 false) &&
     built (betweenOf (.int 1) (.int 5) (.typeLit TNumber)) == some overNumber &&
     unify overNumber (above 2 false) == none &&
     unify (within 1 5) (above 2 false)
       == some (.bounded TInteger (some (.int 2)) false (some (.int 5)) true) &&
     built (boundedOf "ltq" false false (.int 5) big) == some (below 5 false) &&
     unify (below 5 false) (.int 3) == some (.int 3) && !memberMatch big (.int 3) &&
     built (boundedOf "gtq" true false (.int 10) (.newtype (mintedPath TInteger "Pos" 1)))
       == some (above 10 false)) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR434): A BOUNDED SCALAR PASSES FOR A VALUE OF
    ITS BASE. It has a payload, so the refusal of a type literal does not
    see it; it sits at its base, so an Integer slot takes it — and the
    word reads the zero it does not hold, where the type `Integer` is
    refused. It is accepted as a BOUND. A slot whose pattern is 7 takes
    the Integers above 5, because the type unifies with 7. And a
    complement tests it as a value: against the complement of 11 it has no
    meet, though 12 is a member of both. -/
theorem nur434_a_bounded_scalar_passes_for_a_value :
    (!rejectsTypeLiteral (above 10 false) TInteger && rejectsTypeLiteral (.typeLit TInteger) TInteger &&
     out ([w "addq"] ++ call "gtq" 10 TInteger ++ [.int 1]) == ints [1] &&
     out ([w "negq"] ++ call "gtq" 10 TInteger) == ints [0] &&
     out [w "addq", .typeLit TInteger, .int 1] == refused &&
     out ([w "gtq"] ++ call "gtq" 10 TInteger ++ [.typeLit TInteger]) == "(Integer gt (Integer gt 10))" &&
     out ([.endMark, w "def", w "b"] ++ call "gtq" 5 TInteger ++ [.endMark, w "patq", w "b"]) == ints [1] &&
     out ([.endMark, w "def", w "b"] ++ call "gtq" 10 TInteger ++ [.endMark, w "patq", w "b"]) == refused &&
     unify (above 10 false) (.negation (.int 11)) == none &&
     unify (.int 12) (.negation (.int 11)) == some (.int 12) &&
     unify (.int 12) (above 10 false) == some (.int 12) &&
     -- a named one, by NUR421's exemption
     out (typeqBig ++ [w "addq", w "Big", .int 1]) == ints [1]) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR435): A NAMED BOUNDED SCALAR DOES NOT MEET
    WHAT ITS BOUNDS MEET. A named type's own rule is asked before a
    union's or a complement's, and a named bounded scalar's knows only a
    bounded scalar, a value of its base and the lattice. So against a
    union, and against a complement it is outside of, it has no meet —
    where its bounds written in place have one; against a NAMED union the
    answer depends on which is asked first; and against itself it answers
    its bounds, where every other named type answers its name. -/
theorem nur435_a_named_bounded_scalar_misses_the_union :
    (let u : Value := .disjunct [.int 5, .int 15]
     let notStr : Value := .negation (.typeLit TString)
     let foo := node "Foo" (.disjunct [.typeLit TInteger, .typeLit TString])
     unify (above 10 false) u == some (.int 15) &&
     unify big u == none && unify u big == none &&
     unify (above 10 false) notStr == some (above 10 false) &&
     unify big notStr == none && unify notStr big == none &&
     unify foo big == some big && unify big foo == none &&
     unify big big == some (above 10 false) &&
     unify foo foo == some foo) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR436): THE COMPLEMENT OF A TYPE DIRECTLY UNDER
    `Any` IS `Never`. `tnot Any` is `Never`, and the kernel's test for
    "this is Any" reads a type literal's PARENT. So among the builtin
    types the complement is `Never` exactly for `Any` and for the types
    whose parent it is — `Scalar`, `Node`, `Word`, `Type`, `Ideal` — and a
    list, which is no Scalar, is no member of Scalar's complement; the
    double negation of Scalar is `Any`. A newtype of `Any` the same, and a
    newtype of THAT is negated as it stands. -/
theorem nur436_the_complement_under_the_top_is_never :
    ((["Scalar", "Node", "Word", "Type", "Ideal"].all fun t =>
        negateType (.typeLit t) == .typeLit TNever) &&
     ((builtinTypes.filter fun t => t != TNever).all fun t =>
        (negateType (.typeLit t) == .typeLit TNever) == (t == TAny || (typeChain t).drop 1 == [TAny])) &&
     negateType (.typeLit TList) == .negation (.typeLit TList) &&
     unify (negateType (.typeLit "Scalar")) (quot [.int 1]) == none &&
     unify (negateType (.typeLit TNumber)) (quot [.int 1]) == some (quot [.int 1]) &&
     negateType (negateType (.typeLit "Scalar")) == .typeLit TAny &&
     (let t := mintedPath TAny "T" 1
      negateType (.newtype t) == .typeLit TNever &&
      negateType (.newtype (mintedPath t "Q" 2)) == .negation (.newtype (mintedPath t "Q" 2))) &&
     out (notq (.typeLit "Scalar")) == "Never" &&
     out ([.openParen, w "notq"] ++ notq (.typeLit "Scalar") ++ [.closeParen]) == "Any" &&
     out (notq (.typeLit TList)) == "tnot List") = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR411): A LOWERCASE NAME BOUND TO A BOUNDED
    SCALAR, AS A DECLARATION, CONSTRAINS NOTHING. Read as a return's
    declaration such a name is `Any` with no pattern — where the bounds
    under a TYPE's name are enforced. -/
theorem nur411_a_value_bound_to_a_bounded_scalar_constrains_nothing :
    (FnSpec.boundType (fixtureDefs.push "b" (above 10 false)) "b" == some (TAny, none) &&
     (let prog := [.endMark, w "def", w "b"] ++ call "gtq" 10 TInteger ++ defF "n:Any" "b"
      out (prog ++ [w "f", .int 5]) == ints [5] &&
      out (prog ++ [.word { name := "f", forceVal := true }]) == "fn [[n:Any][Any][n]]")) = true := by
  native_decide

/-! ## Found beside it

Three rules the search over bounded scalars found the model without. None
is about a bounded scalar. -/

/-- A MAP PATTERN IS JUDGED WHEN THE CALL COMPLETES. A map pattern — a map
    shape, a typed map — never rules a WRITTEN map out of the plan: the
    overload claims it, and the pattern is judged with the map on the
    stack. So of two overloads, one of a String and one of a map of
    Integers, called with a string on the stack and a map written after:
    a map of Integers is taken; a map of anything else is the call's
    error — the String overload, which the stack would satisfy, is not
    reached. A value NO overload claims is left where it stands, and the
    String overload takes the stack. -/
theorem a_map_pattern_is_judged_when_the_call_completes :
    (let spec : Value := quot
       [quot [w "n:String"], quot [w "Any"], quot [.str "one"],
        quot [.typedMap (.typeLit TInteger) []], quot [w "Any"], quot [.int 9]]
     let prog := [.endMark, w "def", w "tf", .openParen, w "fn", spec, .closeParen, .endMark, .str "x", w "tf"]
     out (prog ++ [.map [("a", .int 1)] false]) == canonValues [.str "x", .int 9] &&
     out (prog ++ [.map [("a", .str "q")] false]) == refused &&
     out (prog ++ [.int 5]) == canonValues [.str "one", .int 5] &&
     -- the pair the plan does not judge: a map pattern against a written
     -- map — and not a list pattern against a list
     mapPatternPair (.typedMap (.typeLit TInteger) []) (.map [("a", .str "q")] false) &&
     mapPatternPair (.map [("a", .int 1)] false) (.map [("a", .str "q")] false) &&
     !mapPatternPair (.typedList (.typeLit TInteger) []) (quot [.str "q"])) = true := by
  native_decide

/-- AN ANONYMOUS NEWTYPE IS FALSE AS A CONDITION, whatever it is under: it
    renders as the empty text, and what renders empty is false. Named, a
    newtype under String is true. -/
theorem an_anonymous_newtype_is_false :
    (!coerceBoolean (.newtype (mintedPath TString "" 1)) &&
     !coerceBoolean (.newtype (mintedPath TList "" 1)) &&
     coerceBoolean (.newtype (mintedPath TString "Pos" 1)) &&
     canon (.newtype (mintedPath TString "" 1)) == "") = true := by
  native_decide

/-- A SINGLETON OF `none` IS TAKEN FOR THE VALUE. A union's membership
    sets a type aside — the type itself is no inhabitant — except `None`,
    which it takes as the value a missing member reads as; and the test
    reads a bare node's PARENT, so a type minted directly under `None` is
    taken for the value too. So a singleton of `none` is a member of a
    union that names `None`, where a singleton of 1 is no member of one
    that names `Integer`. -/
theorem a_singleton_of_none_is_taken_for_the_value :
    (let nil := node "One" .none
     let uno := node "One" (.int 1)
     let foo := node "Foo" (.disjunct [.typeLit TInteger, .typeLit TNone])
     !nil.isTypeLiteral && uno.isTypeLiteral && nil.isBareTypeNode &&
     memberMatch foo nil && !memberMatch foo uno) = true := by
  native_decide

end Boru.Core.Bounded
