/-
  Boru.Core.Theorems.Enum — an enumeration.

  `enum [a b c]` builds a value at `Type/Disjunct/Enum`: a union whose
  alternatives are the list's elements AS THEY WERE WRITTEN — in that
  order, a repeat kept, a word among them read as the atom of its name.

  Everything in the kernel that asks "is this a union" asks only that
  the value sit under `Disjunct`, so an enumeration is met, matched and
  printed as the union of its alternatives. What tells the two apart is
  the node: an enumeration is not equal to the union of the same
  alternatives, sorts after it, and — the one rule written for it — is
  not put in canonical order when it is resolved.

  This file states: what an enumeration holds; the check a list's child
  constraint makes; that it is met as a union, and that what a meet
  leaves is a plain union; that the order and the repeats are part of
  the value; that a name bound to one is a type whose members are its
  alternatives; and how a union that names one prints.

  One thing the kernel does that the rule does not say is stated here as
  the kernel has it, and marked: NUR508 (an enumeration that holds a
  list or a map is sorted and loses its repeats).

  Discharged by `native_decide` over the stated domains: the machine
  over the corpus fixture — `enumq` is `enum` — and the equalities and
  the order directly.
-/
import Boru.Core.Theorems.Equal

namespace Boru.Core.EnumThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.Newtype (tagq)
open Boru.Core.Equal

def int (n : Int) : Value := .int n
def quot (vs : List Value) : Value := .list vs false
def atoms (names : List String) : List Value := names.map Value.atom
/-- `( enumq [elems] )`, as tokens. -/
def enumq (elems : List Value) : List Value := [.openParen, w "enumq", quot elems, .closeParen]
/-- `; typeq Name ( enumq [elems] ) ;`. -/
def named (name : String) (elems : List Value) : List Value :=
  [.endMark, w "typeq", w name] ++ enumq elems ++ [.endMark]
def colour : List Value := named "Color" [w "red", w "green", w "blue"]

/-- AN ENUMERATION HOLDS WHAT WAS WRITTEN: the list's elements in their
    order, a repeat kept, a word read as the atom of its name — bound or
    not, with a modifier or not. It sits at `Enum`, under `Disjunct`,
    and prints as the union it is. -/
theorem an_enumeration_holds_what_was_written :
    out (enumq [w "c", w "b", w "a"]) = "c tor b tor a" ∧
    out (enumq [int 2, int 1, int 2]) = "2 tor 1 tor 2" ∧
    out (enumq [w "negq", .word { name := "negq", forceVal := true }]) = "negq tor negq" ∧
    out (enumq [.typeLit TInteger, int 5]) = "Integer tor 5" ∧
    out (enumq []) = "" ∧
    (Value.enumOf (atoms ["b", "a"])).typeOf = "Type/Disjunct/Enum" ∧
    conforms (Value.enumOf []).typeOf "Type/Disjunct" = true ∧
    canon (.enumOf (atoms ["b", "a"])) = "b tor a" ∧
    canon (quot [.enumOf (atoms ["b", "a"])]) = "[(b tor a)]" ∧
    out [w "enumq", int 5] = "ERROR:signature_error" := by
  native_decide

/-- A LIST'S CHILD CONSTRAINT IS CHECKED FIRST: each element — a word
    already the atom — must satisfy it, or the enumeration is refused. -/
theorem a_child_constraint_is_checked_first :
    out [w "enumq", .typedList (.typeLit TInteger) [int 2, int 1]] = "2 tor 1" ∧
    out [w "enumq", .typedList (.typeLit TInteger) [int 2, .str "a"]] = "ERROR:type_error" ∧
    out [w "enumq", .typedList (.typeLit TAtom) [w "a", w "b"]] = "a tor b" ∧
    out [w "enumq", .typedList (.typeLit TString) [w "a"]] = "ERROR:type_error" ∧
    out [w "enumq", .typedList (.disjunct [int 1, int 2]) [int 2, int 1]] = "2 tor 1" ∧
    out [w "enumq", .typedList (.disjunct [int 1, int 2]) [int 3]] = "ERROR:type_error" := by
  native_decide

/-- NUR508, AS THE KERNEL HAS IT: AN ENUMERATION THAT HOLDS A LIST OR A
    MAP IS REDUCED. Resolution leaves an enumeration as written where no
    alternative changed — and a plain container is rebuilt by it, which
    counts as a change. So with one among its alternatives the
    enumeration is sorted and its repeats dropped, as a union's are; a
    typed list is not rebuilt, and changes nothing. Two enumerations
    that differ only in their order are therefore EQUAL when each holds
    a list, and not otherwise. -/
theorem nur508_an_enumeration_that_holds_a_container_is_reduced :
    out (enumq [w "c", w "b", w "a"]) = "c tor b tor a" ∧
    out (enumq [w "c", w "b", w "a", quot [int 9]]) = "a tor b tor c tor [9]" ∧
    out (enumq [w "c", w "b", w "a", .map [("k", int 1)] false]) = "a tor b tor c tor {k:1}" ∧
    out (enumq [int 2, quot [int 9], int 1, int 2]) = "1 tor 2 tor [9]" ∧
    -- every empty list is the same list: one among the alternatives changes nothing
    out (enumq [w "c", w "b", w "a", quot []]) = "c tor b tor a tor []" ∧
    out (enumq [w "c", w "b", w "a", .map [] false]) = "a tor b tor c tor {}" ∧
    out (enumq [.typedList (.typeLit TInteger) [int 1], int 2, int 1, int 2]) = "[:Integer 1] tor 2 tor 1 tor 2" ∧
    out (enumq [w "c", w "b", w "a"] ++ [w "eqq"] ++ enumq [w "a", w "b", w "c"]) = "false" ∧
    out (enumq [w "c", w "b", w "a", quot [int 9]] ++ [w "eqq"] ++ enumq [w "a", w "b", w "c", quot [int 9]])
      = "true" := by
  native_decide

/-- AN ENUMERATION IS MET AS THE UNION OF ITS ALTERNATIVES: a value
    unifies with it where it unifies with one of them, from either side,
    and the meet is that alternative. What a meet with a TYPE leaves is a
    plain union — sorted, a repeat dropped: no enumeration. The empty
    enumeration admits nothing, `Any` included. -/
theorem an_enumeration_is_met_as_a_union :
    out ([w "meetq"] ++ enumq [w "b", w "a"] ++ [.atom "a"]) = "a/q" ∧
    out ([w "meetq", .atom "a"] ++ enumq [w "b", w "a"]) = "a/q" ∧
    out ([w "meetq"] ++ enumq [w "b", w "a"] ++ [.atom "c"]) = "ERROR:fixture_no_meet" ∧
    out ([w "meetq"] ++ enumq [w "b", w "a"] ++ [.str "a"]) = "ERROR:fixture_no_meet" ∧
    out ([w "meetq"] ++ enumq [w "b", w "a"] ++ [.typeLit TAtom]) = "a tor b" ∧
    out ([w "meetq"] ++ enumq [w "b", w "a"] ++ [.typeLit TAny]) = "a tor b" ∧
    out ([w "meetq"] ++ enumq [int 2, int 1, int 2] ++ [.typeLit TInteger]) = "1 tor 2" ∧
    out ([w "meetq"] ++ enumq [int 1, .str "a"] ++ [.typeLit TInteger]) = "1" ∧
    out ([w "meetq"] ++ enumq [w "b", w "a"] ++ enumq [w "a", w "c"]) = "a/q" ∧
    out ([w "meetq"] ++ enumq [w "b", w "a"] ++ [.disjunct [.atom "a", .atom "c"]]) = "a/q" ∧
    out ([w "meetq"] ++ enumq [] ++ [int 5]) = "ERROR:fixture_no_meet" ∧
    out ([w "meetq"] ++ enumq [] ++ [.typeLit TAny]) = "ERROR:fixture_no_meet" := by
  native_decide

/-- THE ORDER AND THE REPEATS ARE PART OF THE VALUE, AND THE NODE IS TOO.
    Two enumerations are equal where they were written the same; the same
    alternatives in another order, or with a repeat, are another value.
    And an enumeration is not the union of its alternatives: the two sit
    at different nodes, so they are not equal under either equality,
    share no family's order, and the enumeration sorts after the union. -/
theorem an_enumeration_is_its_order_and_its_node :
    exactEqual (.enumOf (atoms ["b", "a"])) (.enumOf (atoms ["b", "a"])) = some true ∧
    exactEqual (.enumOf (atoms ["b", "a"])) (.enumOf (atoms ["a", "b"])) = some false ∧
    exactEqual (.enumOf [int 2, int 1, int 2]) (.enumOf [int 2, int 1]) = some false ∧
    deq (.enumOf (atoms ["b", "a"])) (.enumOf (atoms ["a", "b"])) = false ∧
    exactEqual (.enumOf (atoms ["a", "b"])) (.disjunct (atoms ["a", "b"])) = some false ∧
    deq (.enumOf (atoms ["a", "b"])) (.disjunct (atoms ["a", "b"])) = false ∧
    exactEqual (.enumOf []) (.disjunct []) = some false ∧
    viaFamily (.enumOf (atoms ["a", "b"])) (.disjunct (atoms ["a", "b"])) = false ∧
    viaFamily (.enumOf (atoms ["a", "b"])) (.enumOf (atoms ["b", "a"])) = true ∧
    totalCompare (.enumOf (atoms ["a", "b"])) (.disjunct (atoms ["a", "b"])) = 1 ∧
    totalCompare (.enumOf (atoms ["a", "b"])) (.enumOf (atoms ["b", "a"])) = -1 := by
  native_decide

/-- A NAME BOUND TO AN ENUMERATION IS A TYPE WHOSE MEMBERS ARE ITS
    ALTERNATIVES. It prints as its name; a parameter of it takes a member
    and refuses anything else; a typed bind takes a member and binds it
    as it is — an enumeration tags nothing; and it is not the enumeration
    it was declared as. -/
theorem a_named_enumeration_is_a_type_of_its_alternatives :
    out (colour ++ [w "Color"]) = "Color" ∧
    out (colour ++ [w "meetq", w "Color", .atom "red"]) = "red/q" ∧
    out (colour ++ [w "meetq", w "Color", .atom "pink"]) = "ERROR:fixture_no_meet" ∧
    out (colour ++ [w "meetq", w "Color", .str "red"]) = "ERROR:fixture_no_meet" ∧
    out (colour ++ tagq "Color" (.atom "green")) = "green/q" ∧
    out (colour ++ tagq "Color" (.atom "pink")) = "ERROR:fixture_not_a_member" ∧
    out (colour ++ [w "meetq", w "Color", .typeLit TAny]) = "blue tor green tor red" ∧
    out (colour ++ [w "Color", w "eqq"] ++ enumq [w "red", w "green", w "blue"]) = "false" ∧
    out (colour ++ [w "Color", w "eqq", w "Color"]) = "true" := by
  native_decide

/-- A UNION THAT NAMES AN ENUMERATION HOLDS IT AS ONE ALTERNATIVE — it is
    not taken apart — and prints it with no grouping. So the print can
    show a value twice, or out of order, where the union holds two
    alternatives: the value, and the enumeration that also has it. -/
theorem a_union_prints_a_named_enumeration_with_no_grouping :
    out (colour ++ [.disjunct [w "Color"]]) = "red tor green tor blue" ∧
    out (colour ++ [.disjunct [w "Color", int 5]]) = "5 tor red tor green tor blue" ∧
    out (colour ++ [.disjunct [w "Color", .atom "red"]]) = "red tor red tor green tor blue" ∧
    out (named "One" [int 5] ++ [.disjunct [w "One", int 5]]) = "5 tor 5" ∧
    out (named "One" [int 5] ++ [.disjunct [w "One", int 6]]) = "6 tor 5" ∧
    out (named "E" [int 2, int 1, int 2] ++ [.disjunct [w "E", int 5]]) = "5 tor 2 tor 1 tor 2" := by
  native_decide

/-- WHEREVER A UNION HAS A RULE OF ITS OWN, AN ENUMERATION HAS THE SAME
    ONE. Its complement is a union's: a type is not tested for being
    inside it, and passes — the type `Enum` too. As an options field its
    default is the first alternative it was WRITTEN with, where a
    union's is the first in the total order, and a value of that
    alternative's type is taken. Written as a parameter's type it is a
    pattern over `Any`. And a name bound to one is handed back as the
    node it is: its meet with itself is equal to it. -/
theorem an_enumeration_has_a_unions_rules :
    out ([w "meetq", .openParen, w "notq"] ++ enumq [w "a", w "b"] ++ [.closeParen, .typeLit "Type/Disjunct/Enum"])
      = "Enum" ∧
    out ([w "meetq", .openParen, w "notq"] ++ enumq [w "a", w "b"] ++ [.closeParen, .typeLit TAtom]) = "Atom" ∧
    out (colour ++ [w "meetq", .openParen, w "notq", w "Color", .closeParen, .typeLit "Type/Disjunct/Enum"])
      = "Enum" ∧
    out (colour ++ [w "meetq", .openParen, w "notq", w "Color", .closeParen, w "Color"]) = "ERROR:fixture_no_meet" ∧
    (optionsDefault (.enumOf [int 2, int 1]) == some (int 2)) = true ∧
    (optionsDefault (.disjunct (simplifyDisjunctAlts [int 2, int 1])) == some (int 1)) = true ∧
    out (named "E" [int 2, int 1] ++ [w "meetq", .openParen, w "makeq", .typeLit TOptions,
      .map [("a", w "E")] false, .closeParen, .map [] false]) = "{a:2}" ∧
    out (named "E" [int 2, int 1] ++ [w "meetq", .openParen, w "makeq", .typeLit TOptions,
      .map [("a", w "E")] false, .closeParen, .map [("a", int 3)] false]) = "{a:3}" ∧
    out (named "E" [int 2, int 1] ++ [w "meetq", .openParen, w "makeq", .typeLit TOptions,
      .map [("a", w "E")] false, .closeParen, .map [("a", .str "x")] false]) = "ERROR:fixture_no_meet" ∧
    out (colour ++ [.openParen, w "meetq", w "Color", w "Color", .closeParen, w "eqq", w "Color"]) = "true" := by
  native_decide

end Boru.Core.EnumThm
