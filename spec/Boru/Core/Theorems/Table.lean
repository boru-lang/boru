/-
  Boru.Core.Theorems.Table — the table type, and the tables made of it.

  A TABLE TYPE is a record type's fields, as the type of a list of rows:
  a value node at `List`, and a type. It is exclusive — two tables meet
  as their records do, and nothing else meets one.

  `make` over a table type builds a TABLE: a plain list of rows, each a
  plain map of exactly the table's fields. A row is a list — the field
  values in order, or field maps — and each value is made to its field
  as a record's is.

  Three things the kernel does that the rule does not say are stated as
  the kernel has them, and marked: NUR461 (a table type's canonical form
  is the empty list, and it is read as one where rows are asked for),
  NUR462 (a table type has no members where its type is asked — the
  table `make` built of it among them) and NUR463 (a record, an options
  and a table type are equal to another of the same fields in any
  order, though order is part of what they are).

  Discharged by `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.Class

namespace Boru.Core.Table
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Core.Negation (quot one refused builtinTypes)
open Boru.Corespec (fixtureDefs)

/-! ## The domains -/

def TNumber : TypeId := "Scalar/Number"

def abF : List (String × Value) := [("a", .typeLit TInteger), ("b", .typeLit TString)]
def nbF : List (String × Value) := [("a", .typeLit TNumber), ("b", .typeLit TString)]
/-- The table of rows `{a:Integer b:String}`. -/
def tab : Value := .table abF
def row (a : Int) (b : String) : Value := .map [("a", .int a), ("b", .str b)] false
def rows (vs : List Value) : Value := .list vs false
def pos (a : Int) (b : String) : Value := rows [.int a, .str b]

def mk (t src : Value) : Except String Value := Record.mk t src

/-! ## The table type -/

/-- A TABLE TYPE IS A VALUE AT LIST, AND A TYPE. It sits at `List`, is
    true as a condition, is no plain value, and the engine prints it as
    its schema. -/
theorem a_table_type_is_a_value_at_list :
    (tab.typeOf == TList && coerceBoolean tab && !tab.isPlain && tab.isType && TypeInstall.isTypeBody tab &&
     debugValue tab == "table{a:Integer b:String}" &&
     -- a record's field that is one shows it so
     canon (.record [("c", tab)]) == "record{c:table{a:Integer b:String}}") = true := by
  native_decide

/-- NUR461, as the kernel has it. A TABLE TYPE'S CANONICAL FORM IS THE
    EMPTY LIST: on its own, as an element, as a typed list's child and —
    bound to a parameter, which quotes it as it quotes a list — quoted.
    And `make` over a table type, handed a table type as its rows, reads
    it as that empty list: the empty table. -/
theorem nur461_a_table_type_reads_as_the_empty_list :
    (canon tab == "[]" &&
     canon (rows [tab]) == "[[]]" &&
     canon (.typedList tab []) == "[:[]]" &&
     canon (.quoted tab) == "(quote [])" &&
     canon tab == canon (rows []) &&
     mk tab tab == .ok (rows []) &&
     mk tab (.table nbF) == .ok (rows [])) = true := by
  native_decide

/-- A TABLE TYPE IS EXCLUSIVE. Two tables meet as their records do —
    the same fields, in the same order, each the narrower type — and the
    meet is the table of that record, from either side. Tables of
    different fields, or of the same fields in another order, have no
    meet. `Any` leaves a table type standing. -/
theorem a_table_type_meets_only_a_table :
    (unify tab tab == some tab &&
     unify tab (.table nbF) == some tab &&
     unify (.table nbF) tab == some tab &&
     unify tab (.table [("a", .typeLit TInteger)]) == none &&
     unify tab (.table abF.reverse) == none &&
     unify tab (.table [("a", .typeLit TString), ("b", .typeLit TString)]) == none &&
     unify tab (.typeLit TAny) == some tab &&
     unify (.typeLit TAny) tab == some tab &&
     -- nothing that is no table: not its own record, not a scalar
     unify tab (.record abF) == none &&
     unify tab (.int 5) == none &&
     unify tab (.typeLit TMap) == none &&
     unify tab (.typeLit "Ideal/Table") == none) = true := by
  native_decide

/-! ## A table made of rows -/

/-- A TABLE IS MADE OF ROWS: each row the field values in order, or
    field maps in any order — and the table is a plain list of plain
    maps, the fields in the table's order. No rows make the empty table.
    A value is made to its field as a record's is: 2 for a String field
    is '2'. A typed list hands over the elements it holds. -/
theorem a_table_is_made_of_rows :
    (mk tab (rows [pos 1 "x", pos 2 "y"]) == .ok (rows [row 1 "x", row 2 "y"]) &&
     mk tab (rows [rows [.map [("a", .int 1)] false, .map [("b", .str "x")] false]]) == .ok (rows [row 1 "x"]) &&
     mk tab (rows [rows [.map [("b", .str "x")] false, .map [("a", .int 1)] false]]) == .ok (rows [row 1 "x"]) &&
     mk tab (rows []) == .ok (rows []) &&
     mk tab (rows [rows [.int 1, .int 2]]) == .ok (rows [.map [("a", .int 1), ("b", .str "2")] false]) &&
     mk tab (.typedList (.typeLit TInteger) [pos 1 "x"]) == .ok (rows [row 1 "x"]) &&
     -- the two arguments either way round
     mk (rows [pos 1 "x"]) tab == .ok (rows [row 1 "x"])) = true := by
  native_decide

/-- WHAT IS REFUSED. A row must be a list: a map of the fields is not
    one, where a record takes one. A row of the wrong length, a field
    left out of a named row, a field the table does not have, and named
    and positional values mixed are refused; one bad row refuses the
    table. The source must be a list — not a scalar, a map, or the type
    `List`. The bare `Table` makes nothing.

    A field's own refusal is `make`'s error here, where a record reports
    a type error for the same source. And a named row fills nothing in:
    a field left out is refused even where its type admits `None`, which
    a record fills. -/
theorem what_a_table_refuses :
    (let refuse (src : Value) : Bool := mk tab src == .error "make_error"
     refuse (rows [row 1 "x"]) &&
     refuse (rows [.int 5]) &&
     refuse (rows [rows [.int 1]]) &&
     refuse (rows [rows [.int 1, .str "x", .int 2]]) &&
     refuse (rows [rows [.map [("a", .int 1)] false]]) &&
     refuse (rows [rows [.map [("a", .int 1)] false, .map [("b", .str "x")] false, .map [("c", .int 2)] false]]) &&
     refuse (rows [rows [.map [("a", .int 1)] false, .str "x"]]) &&
     refuse (rows [pos 1 "x", rows [.int 2]]) &&
     refuse (.int 5) &&
     refuse (row 1 "x") &&
     refuse (.typeLit TList) &&
     mk (.typeLit "Ideal/Table") (rows [pos 1 "x"]) == .error "make_error" &&
     -- a field's refusal: `make`'s own error for a table, a type error
     -- for a record
     mk tab (rows [rows [.str "7", .str "x"]]) == .error "make_error" &&
     mk (.record abF) (rows [.str "7", .str "x"]) == .error "type_error" &&
     -- a named row fills nothing in; a record does
     (let opt : List (String × Value) :=
        [("a", .disjunct [.typeLit TInteger, .typeLit TNone]), ("b", .typeLit TString)]
      mk (.table opt) (rows [rows [.map [("b", .str "x")] false]]) == .error "make_error" &&
      mk (.record opt) (rows [.map [("b", .str "x")] false])
        == .ok (.map [("a", .typeLit TNone), ("b", .str "x")] false))) = true := by
  native_decide

/-- NUR462, as the kernel has it. THE TABLE `make` BUILT IS NO MEMBER OF
    ITS TYPE: it is a plain list, and a table type meets nothing that is
    no table — not that list, not a list of rows that have its fields,
    not the empty list, not a typed list, not `List`. A typed list of
    the row's shape takes the table, as it takes any such list. -/
theorem nur462_a_made_table_is_no_member_of_its_type :
    (match mk tab (rows [pos 1 "x"]) with
     | .ok t =>
       t == rows [row 1 "x"] &&
       unify tab t == none && unify t tab == none &&
       (unify t (.typedList (.map abF false) [])).isSome
     | .error _ => false) &&
    (unify tab (rows [row 1 "x"]) == none &&
     unify tab (rows []) == none &&
     unify tab (.typedList (.typeLit TAny) []) == none &&
     unify tab (.typeLit TList) == none &&
     unify (.typeLit TList) tab == none) = true := by
  native_decide

/-- A TYPED LIST HANDS OVER THE ELEMENTS IT HOLDS, as a list does: as a
    table's rows, as one row — values or field maps — and as a record's
    values. Its child type is not asked: a record is made of a typed
    list of Integers that holds a String. One that holds nothing is no
    values at all. -/
theorem a_typed_list_hands_over_its_elements :
    (let tl (child : TypeId) (es : List Value) : Value := .typedList (.typeLit child) es
     mk tab (rows [tl TAny [.int 1, .str "x"]]) == .ok (rows [row 1 "x"]) &&
     mk tab (rows [tl TAny [.map [("a", .int 1)] false, .map [("b", .str "x")] false]]) == .ok (rows [row 1 "x"]) &&
     mk tab (tl TAny [tl TAny [.int 1, .str "x"]]) == .ok (rows [row 1 "x"]) &&
     mk tab (rows [tl TAny [.int 1]]) == .error "make_error" &&
     mk tab (rows [tl TAny []]) == .error "make_error" &&
     mk (.record abF) (tl TAny [.int 1, .str "x"]) == .ok (row 1 "x") &&
     mk (.record abF) (tl TInteger [.int 1, .str "x"]) == .ok (row 1 "x") &&
     mk (.record abF) (tl TAny []) == .error "make_error") = true := by
  native_decide

/-- NUR463, as the kernel has it. FIELD ORDER IS NOTHING TO EQUALITY: a
    record type, an options type and a table type are compared as the
    map of their fields, so two that differ only in the order of their
    fields are equal — and a union of the two keeps the first — though
    two such records, and two such tables, do not unify. Types of
    different fields, and a table beside its record, stay two. -/
theorem nur463_field_order_is_nothing_to_equality :
    (let baF := abF.reverse
     valuesEqual 50 (.record abF) (.record baF) &&
     valuesEqual 50 (.table abF) (.table baF) &&
     valuesEqual 50 (.options abF) (.options baF) &&
     !valuesEqual 50 (.table abF) (.table nbF) &&
     unify (.record abF) (.record baF) == none &&
     unify (.table abF) (.table baF) == none &&
     simplifyDisjunctAlts [.record abF, .record baF] == [.record abF] &&
     simplifyDisjunctAlts [.record baF, .record abF] == [.record baF] &&
     simplifyDisjunctAlts [.table abF, .table baF] == [.table abF] &&
     simplifyDisjunctAlts [.options abF, .options baF] == [.options abF] &&
     (simplifyDisjunctAlts [.record abF, .record nbF]).length == 2 &&
     (simplifyDisjunctAlts [.table abF, .record abF]).length == 2) = true := by
  native_decide

/-! ## Through the machine -/

/-- `; typeq Row ( recq [...] ) ; typeq T ( tableq Row ) ;` as tokens. -/
def typeqT : List Value :=
  [.endMark, w "typeq", w "Row", .openParen, w "recq",
   quot [.map [("a", .typeLit TInteger)] false, .map [("b", .typeLit TString)] false], .closeParen, .endMark,
   w "typeq", w "T", .openParen, w "tableq", w "Row", .closeParen, .endMark]
def makeT (rs : List Value) : List Value := [.openParen, w "makeq", w "T", rows rs, .closeParen]
def defF (param ret : String) (body : List Value) : List Value :=
  [.endMark, w "def", w "f", .openParen, w "fn",
   quot [quot [w param], quot [w ret], quot body], .closeParen, .endMark]

/-- THROUGH THE MACHINE: a table type is built of a named record, named,
    and made into a table. Named, it is a node under `List` — the lattice
    settles it against a type — and reads as its name. NUR462: a slot, a
    return and a typed bind declared as it refuse the table `make` built
    and take the type itself; a slot declared `List` takes a table type,
    which `List` has no meet with. -/
theorem a_table_through_the_machine :
    (out (typeqT ++ [w "T"]) == "T" &&
     out (typeqT ++ makeT [pos 1 "x", pos 2 "y"]) == "[{a:1 b:'x'} {a:2 b:'y'}]" &&
     out (typeqT ++ makeT [rows [.int 1]]) == "ERROR:make_error" &&
     out (typeqT ++ [w "meetq", w "T", w "List"]) == "T" &&
     out (typeqT ++ [w "meetq", w "T", w "Table"]) == "ERROR:fixture_no_meet" &&
     out (typeqT ++ [w "meetq", w "T"] ++ makeT [pos 1 "x"]) == "ERROR:fixture_no_meet" &&
     out ([w "tableq", .int 5]) == "ERROR:tableq_invalid_spec" &&
     -- a slot, a return, the typed bind
     out (typeqT ++ defF "t:T" "Any" [.str "hit"] ++ [w "f"] ++ makeT [pos 1 "x"]) == refused &&
     out (typeqT ++ defF "t:T" "Any" [.str "hit"] ++ [w "f", w "T"]) == one (.str "hit") &&
     out (typeqT ++ defF "t:Any" "T" [w "t"] ++ [w "f"] ++ makeT [pos 1 "x"]) == "ERROR:type_error" &&
     out (typeqT ++ [w "tagq", w "T"] ++ makeT [pos 1 "x"]) == "ERROR:fixture_not_a_member" &&
     -- a table type at a `List` slot, bound quoted
     out (defF "m:List" "Any" [w "m"]
            ++ [w "f", .openParen, w "tableq", .openParen, w "recq",
                quot [.map [("a", .typeLit TInteger)] false], .closeParen, .closeParen])
       == "(quote [])") = true := by
  native_decide

end Boru.Core.Table
