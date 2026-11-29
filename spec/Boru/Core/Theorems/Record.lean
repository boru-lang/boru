/-
  Boru.Core.Theorems.Record — the record type, and `make`.

  A RECORD TYPE is named fields, each with the type its value must be of,
  in the order they were written. It is a value at `Map` and a type. As a
  value it is EXCLUSIVE: it unifies with another record — the same fields
  in the same order, the field types meeting pairwise — and with nothing
  else. As a return's declaration it is `Map` with its fields as the
  pattern.

  `make` builds a value of a type from a source. Over a record type it
  builds an INSTANCE: a plain map of exactly the record's fields, in the
  record's order. Over a bare type a source of the type is itself, and
  any other is converted.

  AN OPTIONS TYPE — what `make Options {...}` builds — is a map's schema
  with defaults: a field that is a bare type is required, and a field
  that is a value is the default where the map leaves it out. Its meet
  with a plain map is the map, checked and filled.

  Five things the kernel does that the rule does not say are stated as
  the kernel has them, and marked: NUR450 (`make` reads a type handed as
  its source by the node above it), NUR451 (a record's newtype field
  leaves a plain value untagged), NUR453 (a number field refuses what
  every other scalar field converts), NUR454 (a record type has no
  members but at a parameter and a return), NUR456 (an options field is
  a default wherever it is not a bare type).

  Discharged by `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.FnShape
import Boru.Core.Make

namespace Boru.Core.Record
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Core.Negation (quot one refused node installed builtinTypes)
open Boru.Corespec (fixtureDefs)

/-! ## The domains -/

def TNumber : TypeId := "Scalar/Number"

def rec (fields : List (String × Value)) : Value := .record fields
def ab : Value := rec [("a", .typeLit TInteger), ("b", .typeLit TString)]
def inst : Value := .map [("a", .int 5), ("b", .str "x")] false

/-- Field types: a chain, a sibling, the top, a value, a union. -/
def fieldTypes : List Value :=
  [.typeLit TInteger, .typeLit TNumber, .typeLit TString, .typeLit TAny, .int 5, .str "x",
   .disjunct [.typeLit TInteger, .typeLit TString]]

/-- `make` with nothing to ask, over the fixture's bindings. -/
def mk (t src : Value) : Except String Value :=
  match Make.make Oracle.silent fixtureDefs t src with
  | .ok (v, _) => .ok v
  | .error e => .error e.code
def mkIn (d : Defs) (t src : Value) : Except String Value :=
  match Make.make Oracle.silent d t src with
  | .ok (v, _) => .ok v
  | .error e => .error e.code
instance : BEq (Except String Value) where
  beq
    | .ok a, .ok b => a == b
    | .error a, .error b => a == b
    | _, _ => false

/-! ## The record type -/

/-- A RECORD TYPE IS A VALUE AT MAP, AND A TYPE. It sits at `Map`, is true
    as a condition, is no plain value, and prints as the engine prints
    it: its fields, each as the engine prints a value. -/
theorem a_record_type_is_a_value_at_map :
    (ab.typeOf == TMap && coerceBoolean ab && !ab.isPlain && ab.isType && TypeInstall.isTypeBody ab &&
     canon ab == "record{a:Integer b:String}" &&
     canon (rec []) == "record{}" &&
     canon (rec [("a", .word { name := "foo" })]) == "record{a:word(foo)}" &&
     canon (rec [("a", .disjunct [.typeLit TInteger, .typeLit TString])]) == "record{a:Integer tor String}" &&
     canon (.typedList ab []) == "[:record{a:Integer b:String}]") = true := by
  native_decide

/-- A RECORD AGAINST A RECORD: THE FIELDS MEET PAIRWISE. Two records of
    one field unify exactly when the two field types do, and the meet is
    the record of the meet. A different field name, a different number of
    fields, and the same fields in another ORDER have no meet. -/
theorem the_fields_of_two_records_meet_pairwise :
    ((fieldTypes.all fun s => fieldTypes.all fun t =>
        unify (rec [("a", s)]) (rec [("a", t)]) == (unify s t).map (fun m => rec [("a", m)])) &&
     (fieldTypes.all fun s => fieldTypes.all fun t =>
        unify (rec [("a", s)]) (rec [("b", t)]) == none &&
        unify (rec [("a", s)]) (rec [("a", s), ("b", t)]) == none) &&
     unify ab ab == some ab &&
     unify ab (rec [("b", .typeLit TString), ("a", .typeLit TInteger)]) == none &&
     unify (rec []) (rec []) == some (rec [])) = true := by
  native_decide

/-- A RECORD TYPE IS EXCLUSIVE. Against anything that is no record it has
    no meet: not a map that has its fields, not a typed map, not `Map` —
    the type it sits at — nor any builtin type but `Any`, which leaves it
    standing. Its complement admits the map that has its fields. -/
theorem a_record_type_meets_only_a_record :
    (unify ab inst == none && unify inst ab == none &&
     unify ab (.typedMap (.typeLit TAny) []) == none &&
     unify ab (.int 5) == none && unify ab (quot [.int 1]) == none &&
     (builtinTypes.all fun t =>
        let got := unify ab (.typeLit t)
        if t == TAny then got == some ab else got == none || t == "Never" || t == "None" || t == "Absent") &&
     unify ab (.typeLit TMap) == none && unify (.typeLit TMap) ab == none &&
     unify (.negation ab) inst == some inst &&
     unify (.negation ab) ab == none) = true := by
  native_decide

/-- A NAMED RECORD is a node minted under `Map` whose content is the
    record. Against a type it is settled by the lattice — it is under
    `Map` — and against its own content it is the content. As a RETURN's
    declaration the name is `Map` with the record's fields as the
    pattern; as a field of another record it is the record. -/
theorem a_named_record :
    (let r := node "R" ab
     let d := installed "R" ab
     (match r with
      | .named path body => body == ab && mintedParent? path == some TMap
      | _ => false) &&
     canon r == "R" &&
     unify r (.typeLit TMap) == some r && unify r r == some r && unify r ab == some ab &&
     FnSpec.recordBound d "R" == some (TMap, some (.map [("a", .typeLit TInteger), ("b", .typeLit TString)] false)) &&
     FnSpec.recordBound d "Nope" == none &&
     FnSpec.resolveFieldType d (.word { name := "R" }) == .ok ab &&
     FnSpec.resolveFieldType d (.str "R") == .ok ab &&
     FnSpec.resolveFieldType d (.word { name := "Integer" }) == .ok (.typeLit TInteger) &&
     FnSpec.resolveFieldType d (.str "Integer") == .ok (.str "Integer") &&
     FnSpec.resolveFieldType d (.word { name := "foo" }) == .ok (.word { name := "foo" }) &&
     -- a singleton's name is its NODE: the content is no type
     (let one := installed "One" (.int 1)
      FnSpec.resolveFieldType one (.word { name := "One" }) == .ok (node "One" (.int 1)))) = true := by
  native_decide

/-! ## A record instance -/

/-- A RECORD INSTANCE IS A PLAIN MAP OF THE RECORD'S FIELDS, IN THE
    RECORD'S ORDER — from a map of the fields in any order, from a list
    of the values in order, and from a list of field maps (where a field
    given twice takes the later value). A name bound to the record type
    stands for it, and the type may be written second. -/
theorem a_record_instance_is_a_plain_map_of_the_fields :
    (mk ab inst == .ok inst &&
     mk ab (.map [("b", .str "x"), ("a", .int 5)] false) == .ok inst &&
     mk ab (quot [.int 5, .str "x"]) == .ok inst &&
     mk ab (quot [.map [("a", .int 5)] false, .map [("b", .str "x")] false]) == .ok inst &&
     mk ab (quot [.map [("a", .int 1)] false, .map [("a", .int 5)] false, .map [("b", .str "x")] false]) == .ok inst &&
     mk inst ab == .ok inst &&
     mkIn (installed "R" ab) (node "R" ab) inst == .ok inst &&
     -- the instance is a plain map: nothing marks it
     (match mk ab inst with | .ok (.map _ false) => true | _ => false)) = true := by
  native_decide

/-- WHAT IS REFUSED: a field left out, a field the record does not have,
    a list of too few values or too many, named and positional fields
    mixed, and a source that is no list or map. A field whose type admits
    `None` may be left out, and is `None`. -/
theorem what_a_record_instance_refuses :
    (mk ab (.map [("a", .int 5)] false) == .error "make_error" &&
     mk ab (.map [("a", .int 5), ("b", .str "x"), ("c", .int 1)] false) == .error "make_error" &&
     mk ab (quot [.int 5]) == .error "make_error" &&
     mk ab (quot [.int 5, .str "x", .int 1]) == .error "make_error" &&
     mk ab (quot [.map [("a", .int 5)] false, .str "x"]) == .error "make_error" &&
     mk ab (.int 5) == .error "make_error" &&
     mk ab (.typedMap (.typeLit TInteger) []) == .error "make_error" &&
     mk (rec [("a", .disjunct [.typeLit TInteger, .typeLit TNone]), ("b", .typeLit TString)])
        (.map [("b", .str "x")] false) == .ok (.map [("a", .typeLit TNone), ("b", .str "x")] false) &&
     mk (rec [("a", .typeLit TAny)]) (.map [] false) == .ok (.map [("a", .typeLit TNone)] false)) = true := by
  native_decide

/-- A FIELD'S VALUE IS MADE TO ITS FIELD TYPE. A value of the type is
    itself. A String field takes any value as its text, a Boolean field
    any value as its truth. A field whose type is a union, a value or a
    shape takes what UNIFIES with it — the meet — and refuses the rest. -/
theorem a_fields_value_is_made_to_its_type :
    (let one (t v : Value) := mk (rec [("a", t)]) (.map [("a", v)] false)
     let got (v : Value) : Except String Value := .ok (.map [("a", v)] false)
     one (.typeLit TInteger) (.int 5) == got (.int 5) &&
     one (.typeLit TNumber) (.int 5) == got (.int 5) &&
     one (.typeLit TString) (.int 7) == got (.str "7") &&
     one (.typeLit TString) (.bool true) == got (.str "true") &&
     one (.typeLit TBoolean) (.int 7) == got (.bool true) &&
     one (.typeLit TBoolean) (.int 0) == got (.bool false) &&
     one (.typeLit TAtom) (.str "k") == got (.atom "k") &&
     one (.disjunct [.typeLit TInteger, .typeLit TString]) (.int 5) == got (.int 5) &&
     one (.disjunct [.typeLit TInteger, .typeLit TString]) (.bool true) == .error "type_error" &&
     one (.int 5) (.int 5) == got (.int 5) && one (.int 5) (.int 6) == .error "type_error" &&
     one (.map [("x", .typeLit TInteger)] false) (.map [("x", .int 5)] false) == got (.map [("x", .int 5)] false) &&
     one (.map [("x", .typeLit TInteger)] false) (.map [("x", .int 5), ("y", .int 6)] false) == .error "type_error") = true := by
  native_decide

/-! ## A conversion -/

def texts : List Int := [-1000000, -42, -1, 0, 1, 7, 42, 1000, 9223372036854775807, -9223372036854775808]

/-- A NUMBER'S TEXT READS AS THE NUMBER. An Integer's digits — signed or
    not, with leading zeros or not — are that Integer; any other text is
    read as a Float is, and the Float's whole part, toward zero, is the
    Integer (`Theorems/Float.lean` states the forms); a text that is no
    number at all is refused. -/
theorem a_numbers_text_reads_as_the_number :
    ((texts.all fun n => mk (.typeLit TInteger) (.str (toString n)) == .ok (.int n)) &&
     (texts.all fun n => mk (.typeLit TNumber) (.str (toString n)) == .ok (.int n)) &&
     mk (.typeLit TInteger) (.str "+8") == .ok (.int 8) &&
     mk (.typeLit TInteger) (.str "007") == .ok (.int 7) &&
     mk (.typeLit TInteger) (.str "1.5") == .ok (.int 1) &&
     mk (.typeLit TInteger) (.str "-1.5") == .ok (.int (-1)) &&
     mk (.typeLit TInteger) (.str "-0.5") == .ok (.int 0) &&
     mk (.typeLit TInteger) (.str ".5") == .ok (.int 0) &&
     mk (.typeLit TInteger) (.str "5.") == .ok (.int 5) &&
     (["abc", "", " 1", ".", "+", "-", "1.2.3", "1 2", "five"].all fun t =>
        mk (.typeLit TInteger) (.str t) == .error "type_error") &&
     mk (.typeLit TInteger) (.bool true) == .error "type_error" &&
     mk (.typeLit TInteger) (.str "1e2") == .ok (.int 100) &&
     mk (.typeLit TInteger) (.str "1_000") == .ok (.int 1000) &&
     mk (.typeLit TInteger) (.str "1.0000000000000001") == .ok (.int 1) &&
     mk (.typeLit TInteger) (.str "0x10") == .error "type_error" &&
     -- a Float with no whole part within sixty-four bits: the kernel's
     -- answer is the processor's, and is not specified here (NUR452)
     (["inf", "nan", "99999999999999999999"].all fun t =>
        mk (.typeLit TInteger) (.str t) == .error "unmodelled")) = true := by
  native_decide

/-- A SOURCE OF THE TYPE IS ITSELF, AND ANY OTHER IS CONVERTED: to a
    String its text, to a Boolean its truth, to an Atom the atom its text
    names. A target with no conversion is refused, and so is a first
    argument that is no type. Over a NEWTYPE of a scalar the source is
    converted to the newtype's base and handed back TAGGED. -/
theorem a_source_is_itself_or_is_converted :
    ((texts.all fun n =>
        mk (.typeLit TInteger) (.int n) == .ok (.int n) &&
        mk (.typeLit TNumber) (.int n) == .ok (.int n) &&
        mk (.typeLit TAny) (.int n) == .ok (.int n) &&
        mk (.typeLit TString) (.int n) == .ok (.str (toString n)) &&
        mk (.typeLit TBoolean) (.int n) == .ok (.bool (n != 0))) &&
     mk (.typeLit TString) (.bool true) == .ok (.str "true") &&
     mk (.typeLit TString) (quot [.int 1, .int 2]) == .ok (.str "[1 2]") &&
     mk (.typeLit TBoolean) (.str "x") == .ok (.bool true) &&
     mk (.typeLit TBoolean) (.str "") == .ok (.bool false) &&
     mk (.typeLit TAtom) (.str "k") == .ok (.atom "k") &&
     mk (.typeLit TList) (.int 5) == .error "unsupported" &&
     mk (.int 5) (.int 6) == .error "make_error" &&
     mk (.typeLit "Ideal/Record") (.map [] false) == .error "make_error" &&
     -- a newtype of Integer
     (let pos : TypeId := mintedPath TInteger "Pos" 1
      mk (.newtype pos) (.str "7") == .ok (.tagged pos (.int 7)) &&
      mk (.newtype pos) (.int 7) == .ok (.tagged pos (.int 7)) &&
      mk (.newtype pos) (.tagged pos (.int 7)) == .ok (.tagged pos (.int 7)) &&
      mk (.newtype pos) (.str "abc") == .error "type_error" &&
      mk (.typeLit TInteger) (.tagged pos (.int 3)) == .ok (.tagged pos (.int 3)) &&
      mk (.typeLit TString) (.tagged pos (.int 3)) == .ok (.str "3"))) = true := by
  native_decide

/-! ## As the kernel has it -/

/-- AS THE KERNEL HAS IT (NUR450): `make` READS A TYPE HANDED AS ITS SOURCE
    BY THE NODE ABOVE IT. A bare type as the source is "of" the type its
    PARENT is, or is under: `Integer` is handed back for `Number` and
    `Scalar`, and for `Integer` itself it is not — its name is converted,
    and is no number. For `String` the conversion is the name. -/
theorem nur450_make_reads_a_type_by_the_node_above_it :
    (mk (.typeLit TInteger) (.typeLit TInteger) == .error "type_error" &&
     mk (.typeLit TNumber) (.typeLit TInteger) == .ok (.typeLit TInteger) &&
     mk (.typeLit "Scalar") (.typeLit TInteger) == .ok (.typeLit TInteger) &&
     mk (.typeLit TString) (.typeLit TString) == .ok (.str "String") &&
     mk (.typeLit TString) (.typeLit TInteger) == .ok (.str "Integer") &&
     Make.sourceType (.typeLit TInteger) == some TNumber &&
     Make.sourceType (.int 5) == some TInteger &&
     Make.sourceType (.typeLit TAny) == none &&
     -- a root has no node above it: it is of `Any` alone
     mk (.typeLit TAny) (.typeLit TAny) == .ok (.typeLit TAny) &&
     mk (.typeLit TAny) (.typeLit "Never") == .ok (.typeLit "Never") &&
     mk (.typeLit TString) (.typeLit TAny) == .ok (.str "Any")) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR451): A RECORD'S NEWTYPE FIELD LEAVES A PLAIN
    VALUE UNTAGGED. `make` over the newtype tags; the same value made to a
    record's field of the newtype is converted to the newtype's family
    and left plain — so the field holds a value that is no member of its
    own type. A value already tagged is kept as it is. -/
theorem nur451_a_newtype_field_leaves_a_plain_value_untagged :
    (let pos : TypeId := mintedPath TInteger "Pos" 1
     let r := rec [("a", .newtype pos)]
     mk (.newtype pos) (.int 5) == .ok (.tagged pos (.int 5)) &&
     mk r (.map [("a", .int 5)] false) == .ok (.map [("a", .int 5)] false) &&
     mk r (.map [("a", .tagged pos (.int 5))] false) == .ok (.map [("a", .tagged pos (.int 5))] false) &&
     mk r (.map [("a", .str "x")] false) == .error "type_error" &&
     -- the plain 5 is no member of the newtype; the tagged one is
     !conforms (Value.int 5).typeOf pos && conforms (Value.tagged pos (.int 5)).typeOf pos) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR453): A NUMBER FIELD REFUSES WHAT EVERY OTHER
    SCALAR FIELD CONVERTS. `make Integer '7'` is 7, and a record's Integer
    field refuses the text '7' — and a Boolean — where its String field
    makes 7 into '7' and its Boolean field makes it `true`. -/
theorem nur453_a_number_field_refuses_what_other_fields_convert :
    (let one (t v : Value) := mk (rec [("a", t)]) (.map [("a", v)] false)
     mk (.typeLit TInteger) (.str "7") == .ok (.int 7) &&
     one (.typeLit TInteger) (.str "7") == .error "type_error" &&
     one (.typeLit TNumber) (.str "7") == .error "type_error" &&
     one (.typeLit TInteger) (.bool true) == .error "type_error" &&
     one (.typeLit TString) (.int 7) == .ok (.map [("a", .str "7")] false) &&
     one (.typeLit TBoolean) (.int 7) == .ok (.map [("a", .bool true)] false)) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR454): A RECORD TYPE HAS NO MEMBERS BUT AT A
    PARAMETER AND A RETURN. An instance — the very map `make` built — has
    no meet with its record type, named or not, and is no member of it at
    a slot spelt as the name, in a typed list, or as another record's
    field. A RETURN declared as the name reads it as `Map` with the
    fields as the pattern, and admits a map of exactly the fields. -/
theorem nur454_a_record_type_has_no_members_but_at_a_return :
    (let r := node "R" ab
     let d := installed "R" ab
     mk ab inst == .ok inst &&
     unify ab inst == none && unify r inst == none && unify inst r == none &&
     !memberMatch r inst &&
     unify (.typedList ab []) (quot [inst]) == none &&
     mkIn d (rec [("r", ab)]) (.map [("r", inst)] false) == .error "type_error" &&
     -- through the machine: the return admits the instance, and refuses a
     -- field missing and a field too many
     (let typeq : List Value := [.endMark, w "typeq", w "R", ab, .endMark]
      let defF (param ret : String) : List Value :=
        [.endMark, w "def", w "f", .openParen, w "fn",
         quot [quot [w param], quot [w ret], quot [w "m"]], .closeParen, .endMark]
      out (typeq ++ defF "m:Any" "R" ++ [w "f", inst]) == one inst &&
      out (typeq ++ defF "m:Any" "R" ++ [w "f", .map [("a", .int 5)] false]) == "ERROR:type_error" &&
      out (typeq ++ defF "m:Any" "R"
             ++ [w "f", .map [("a", .int 5), ("b", .str "x"), ("c", .int 1)] false]) == "ERROR:type_error" &&
      out (typeq ++ defF "m:R" "Any" ++ [w "f", inst]) == refused)) = true := by
  native_decide

/-! ## The options type -/

def opt (fields : List (String × Value)) : Value := .options fields
/-- `a` has the default 1; `b` is a required Integer. -/
def o1 : Value := opt [("a", .int 1), ("b", .typeLit TInteger)]
def m (entries : List (String × Value)) : Value := .map entries false

/-- AN OPTIONS TYPE AGAINST A MAP: THE MAP IS CHECKED, AND ITS MISSING
    FIELDS FILLED. A field that is a VALUE is the default where the map
    leaves it out, and takes any value of the default's own type where
    the map gives one; a field that is a bare TYPE is required, and is
    unified with what the map gives. A key the options type does not have
    is refused. The meet is the filled map, in the options' order —
    whichever side the options type is on. -/
theorem an_options_type_fills_a_map :
    (unify o1 (m [("b", .int 2)]) == some (m [("a", .int 1), ("b", .int 2)]) &&
     unify (m [("b", .int 2)]) o1 == some (m [("a", .int 1), ("b", .int 2)]) &&
     unify o1 (m [("b", .int 2), ("a", .int 5)]) == some (m [("a", .int 5), ("b", .int 2)]) &&
     unify o1 (m []) == none &&
     unify o1 (m [("b", .str "x")]) == none &&
     unify o1 (m [("a", .str "x"), ("b", .int 2)]) == none &&
     unify o1 (m [("a", .int 5), ("b", .int 2), ("c", .int 3)]) == none &&
     -- every default is its own, and takes its own type
     ([Value.int 1, .str "d", .bool true, .map [("x", .int 1)] false].all fun dflt =>
        unify (opt [("a", dflt)]) (m []) == some (m [("a", dflt)]) &&
        optionsDefault dflt == some dflt) &&
     (texts.all fun n => unify (opt [("a", .int 1)]) (m [("a", .int n)]) == some (m [("a", .int n)])) &&
     -- a bare type has no default
     optionsDefault (.typeLit TInteger) == none && optionsDefault (.typeLit TAny) == none &&
     optionsDefault (.typeLit TNone) == some (.typeLit TNone)) = true := by
  native_decide

/-- WHAT AN OPTIONS TYPE MEETS BESIDE A MAP. `Map` and `Node` leave it
    standing, as `Any` does. A typed map, a record type and anything that
    is no map have no meet with it. Two options types meet by NAME — the
    order does not matter, and the left one's is kept: as many fields,
    each a field of the other, the pairs meeting. -/
theorem what_an_options_type_meets :
    (unify o1 (.typeLit TMap) == some o1 && unify (.typeLit TMap) o1 == some o1 &&
     unify o1 (.typeLit "Node") == some o1 && unify o1 (.typeLit TAny) == some o1 &&
     unify o1 (.typedMap (.typeLit TInteger) []) == none &&
     unify o1 ab == none && unify o1 (.int 5) == none && unify o1 (.typeLit TString) == none &&
     unify o1 o1 == some o1 &&
     unify o1 (opt [("b", .typeLit TInteger), ("a", .int 1)]) == some o1 &&
     unify (opt [("b", .typeLit TInteger), ("a", .int 1)]) o1 == some (opt [("b", .typeLit TInteger), ("a", .int 1)]) &&
     unify o1 (opt [("a", .typeLit TInteger), ("b", .int 5)]) == some (opt [("a", .int 1), ("b", .int 5)]) &&
     unify o1 (opt [("a", .int 2), ("b", .typeLit TInteger)]) == none &&
     unify o1 (opt [("a", .int 1)]) == none &&
     o1.typeOf == TMap && canon o1 == "options{a:1 b:Integer}" && !o1.isPlain) = true := by
  native_decide

/-- A UNION AS A FIELD. `None` among the alternatives makes the field
    optional: left out, it is `None`. Otherwise the first alternative
    that is a value is the default. Given, the field is the map's value
    where an alternative takes it. -/
theorem a_union_as_an_options_field :
    (let optNone := opt [("a", .disjunct [.typeLit TInteger, .typeLit TNone])]
     let orDflt := opt [("a", .disjunct [.typeLit TInteger, .str "dflt"])]
     unify optNone (m []) == some (m [("a", .typeLit TNone)]) &&
     unify optNone (m [("a", .int 5)]) == some (m [("a", .int 5)]) &&
     unify optNone (m [("a", .str "x")]) == none &&
     unify orDflt (m []) == some (m [("a", .str "dflt")]) &&
     unify orDflt (m [("a", .int 5)]) == some (m [("a", .int 5)]) &&
     unify orDflt (m [("a", .str "q")]) == some (m [("a", .str "q")]) &&
     unify orDflt (m [("a", .bool true)]) == none) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR456): AN OPTIONS FIELD IS A DEFAULT WHEREVER
    IT IS NOT A BARE TYPE. A union of two VALUES is two defaults: the
    field takes any value of their type — `3` for `1 tor 2`, which the
    union itself refuses. A bounded scalar and a typed container are
    defaults too: the map's value need only be of the base type, and
    where the map leaves the field out the field IS the type. -/
theorem nur456_an_options_field_is_a_default_wherever_it_is_not_a_bare_type :
    (let oneOrTwo : Value := .disjunct [.int 1, .int 2]
     let big : Value := .bounded TInteger (some (.int 10)) false none false
     let ints : Value := .typedList (.typeLit TInteger) []
     unify oneOrTwo (.int 3) == none &&
     unify (opt [("a", oneOrTwo)]) (m [("a", .int 3)]) == some (m [("a", .int 3)]) &&
     unify (opt [("a", oneOrTwo)]) (m [("a", .str "x")]) == none &&
     unify (opt [("a", oneOrTwo)]) (m []) == some (m [("a", .int 1)]) &&
     unify big (.int 5) == none &&
     unify (opt [("a", big)]) (m [("a", .int 5)]) == some (m [("a", .int 5)]) &&
     unify (opt [("a", big)]) (m []) == some (m [("a", big)]) &&
     unify ints (quot [.str "x"]) == none &&
     unify (opt [("a", ints)]) (m [("a", quot [.str "x"])]) == some (m [("a", quot [.str "x"])]) &&
     unify (opt [("a", ints)]) (m []) == some (m [("a", ints)]) &&
     optionsBase big == TInteger && optionsBase ints == TList) = true := by
  native_decide

/-- `make Options` BUILDS AN OPTIONS TYPE from a map, each field resolved
    as a record's is; an options type is no type `make` builds over. A
    name bound to one is a node under `Map`; as a return's declaration it
    is `Map` with the options type as the pattern. -/
theorem make_options_builds_an_options_type :
    (mk (.typeLit "Ideal/Options") (m [("a", .int 1), ("b", .word { name := "Integer" })]) == .ok o1 &&
     mk (.typeLit "Ideal/Options") (.int 5) == .error "make_error" &&
     mk (.typeLit "Ideal/Options") (.typedMap (.typeLit TInteger) []) == .error "make_error" &&
     mk o1 (m [("b", .int 2)]) == .error "make_error" &&
     (let d := installed "O" o1
      let named := node "O" o1
      (match named with
       | .named path body => body == o1 && mintedParent? path == some TMap
       | _ => false) &&
      unify named (m [("b", .int 2)]) == some (m [("a", .int 1), ("b", .int 2)]) &&
      unify named (.typeLit TMap) == some named &&
      FnSpec.recordBound d "O" == some (TMap, some o1) &&
      mkIn d (rec [("o", o1)]) (m [("o", m [("b", .int 2)])]) == .ok (m [("o", m [("a", .int 1), ("b", .int 2)])]))) = true := by
  native_decide

end Boru.Core.Record
