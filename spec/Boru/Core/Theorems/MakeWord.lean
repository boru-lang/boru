/-
  Boru.Core.Theorems.MakeWord — `make`, as the word has it.

  The shipped `make` is SIX handlers of the kernel under one name, and
  the kernel's dispatch picks one by what the operands are:

    * a scalar type, an options map and a source;
    * an Ideal type and a map;
    * a Node type and anything;
    * a scalar type and anything;
    * any two operands and an options map;
    * any two operands.

  The first four take a TYPE in their first slot. The last is the
  general dispatcher (`Theorems/Record.lean`, `Theorems/Class.lean`,
  `Theorems/Float.lean` state it), and the scalar and the Ideal handlers
  answer as it does for the operands their signatures admit. What is
  new here is the Node handler and the two forms with an options map.

  This file states: which handler takes the operands; that `make` over
  `Map`, `List` and `Xml` hands back a source of the family and refuses
  any other; the `base` option, and each type's base value; and how the
  three operands of the options form are sorted.

  Four things the kernel does that the rule does not say are stated
  here as the kernel has them, and marked: NUR517 (with an options map a
  source that looks like a type changes roles with the target), NUR518
  (a resource type is read as the source), NUR519 (a root type — `Any`,
  `None`, `Never` — is replaced by the operand after it), and NUR520 (a
  slot of `Map` takes a generic record schema — which is how one comes
  to be read as an options map).

  Discharged by `native_decide` over the stated domains: the handlers
  directly, and the machine over the corpus fixture, whose `makeq` is
  the six signatures in the shipped order.
-/
import Boru.Core.Theorems.Resource

namespace Boru.Core.MakeWord
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Corespec (fixtureDefs)

def TNumber : TypeId := "Scalar/Number"
def m (entries : List (String × Value)) : Value := .map entries false
def l (elems : List Value) : Value := .list elems false
def lit (t : TypeId) : Value := .typeLit t
/-- A handler's answer: the value, or the refusal's code. -/
def ans (e : Except BoruError (Value × Defs)) : Except String Value :=
  match e with
  | .ok (v, _) => .ok v
  | .error e => .error e.code
instance : BEq (Except String Value) where
  beq
    | .ok a, .ok b => a == b
    | .error a, .error b => a == b
    | _, _ => false
def node (t src : Value) : Except String Value := ans (Generic.makeNode Oracle.silent fixtureDefs t src)
def opts (args : List Value) : Except String Value := ans (Generic.makeWithOpts Oracle.silent fixtureDefs args)
def two (t src : Value) : Except String Value := ans (Generic.make Oracle.silent fixtureDefs t src)
/-- A record type of an Integer and a String field, and one of a single
    field. -/
def rec2 : Value := .record [("a", lit TInteger), ("b", lit TString)]
def rec1 (t : Value) : Value := .record [("a", t)]
def base : Value := m [("base", .bool true)]
def a1 : Value := m [("a", .int 1)]

/-! ## The Node handler -/

/-- `make Map v`, `make List v` AND `make Xml v` HAND BACK A SOURCE OF
    THE FAMILY — the very value: a plain container, a typed one, a
    record type (a value at `Map`), a table type (a value at `List`), an
    element. Any other source is REFUSED: a scalar, the other family,
    the bare type. A target that is not this handler's goes to the
    general dispatcher — `Node` itself, of which a list is already one,
    and a newtype of `List`, which has no conversion. -/
theorem the_node_handler_hands_back_a_source_of_the_family :
    (node (lit TMap) a1 == .ok a1 &&
     node (lit TMap) (.typedMap (lit TInteger) [("a", .int 1)]) == .ok (.typedMap (lit TInteger) [("a", .int 1)]) &&
     node (lit TMap) rec2 == .ok rec2 &&
     node (lit TMap) (.options [("a", .int 1)]) == .ok (.options [("a", .int 1)]) &&
     node (lit TMap) (.int 5) == .error "make_error" &&
     node (lit TMap) (l [.int 1]) == .error "make_error" &&
     node (lit TMap) (.xml "p" [] []) == .error "make_error" &&
     node (lit TMap) (lit TMap) == .error "make_error" &&
     node (lit TList) (l [.int 1, .int 2]) == .ok (l [.int 1, .int 2]) &&
     node (lit TList) (.typedList (lit TInteger) [.int 1]) == .ok (.typedList (lit TInteger) [.int 1]) &&
     node (lit TList) (.table [("a", lit TInteger)]) == .ok (.table [("a", lit TInteger)]) &&
     node (lit TList) (.int 5) == .error "make_error" &&
     node (lit TList) (.str "abc") == .error "make_error" &&
     node (lit TList) a1 == .error "make_error" &&
     node (lit "Node/Xml") (.xml "p" [] [.str "a"]) == .ok (.xml "p" [] [.str "a"]) &&
     node (lit "Node/Xml") (.int 5) == .error "make_error" &&
     -- not this handler's
     node (lit TNode) (l [.int 1]) == .ok (l [.int 1]) &&
     node (lit TNode) (.int 5) == .error "unsupported" &&
     node (.newtype (mintedPath TList "L2" 1)) (l [.int 1]) == .error "unsupported" &&
     -- the flexible forms of the two families are `Theorems/Flex.lean`'s;
     -- the flexible ELEMENT and the weak forms are not specified
     node (lit "Node/Xml/FlexXml") (.xml "p" [] []) == .error "unmodelled" &&
     node (lit "Node/Map/FlexMap/WeakFlexMap") a1 == .error "unmodelled") = true := by
  native_decide

/-! ## The options form -/

/-- UNDER `base`, A RECORD'S FIELD LEFT OUT IS ITS TYPE'S BASE VALUE:
    zero, the empty string, `false`, the empty list and map, `None`, the
    atom of no name; a newtype's is its base's, untagged; a union's is
    that of its first alternative that is a type — `None` passed over —
    and `None` where it has none. A type with no base value, and a field
    that is no bare type and no union, are refused. Without the option a
    field left out is `None` where its type admits it, and refused
    otherwise; and nothing but `true` asks. -/
theorem under_base_a_field_left_out_is_its_types_base_value :
    (opts [rec2, a1, base] == .ok (m [("a", .int 1), ("b", .str "")]) &&
     opts [rec2, m [], base] == .ok (m [("a", .int 0), ("b", .str "")]) &&
     opts [rec2, a1, m []] == .error "make_error" &&
     opts [rec2, a1, m [("base", .bool false)]] == .error "make_error" &&
     opts [rec2, a1, m [("base", .int 1)]] == .error "make_error" &&
     opts [rec2, l [a1], base] == .ok (m [("a", .int 1), ("b", .str "")]) &&
     opts [rec2, l [.int 1], base] == .error "make_error" &&
     opts [rec1 (lit "Scalar/Number/Float"), m [], base] == .ok (m [("a", .float (F64.zero false))]) &&
     opts [rec1 (lit TNumber), m [], base] == .ok (m [("a", .int 0)]) &&
     opts [rec1 (lit TBoolean), m [], base] == .ok (m [("a", .bool false)]) &&
     opts [rec1 (lit TList), m [], base] == .ok (m [("a", l [])]) &&
     opts [rec1 (lit TMap), m [], base] == .ok (m [("a", m [])]) &&
     opts [rec1 (lit TAtom), m [], base] == .ok (m [("a", .atom "")]) &&
     opts [rec1 (lit TNone), m [], base] == .ok (m [("a", lit TNone)]) &&
     opts [rec1 (lit TAny), m [], base] == .error "type_error" &&
     opts [rec1 (lit "Scalar"), m [], base] == .error "type_error" &&
     opts [rec1 (.newtype (mintedPath TInteger "Pos" 1)), m [], base] == .ok (m [("a", .int 0)]) &&
     opts [rec1 (.disjunct [lit TInteger, lit TString]), m [], base] == .ok (m [("a", .int 0)]) &&
     opts [rec1 (.disjunct [lit TNone, lit TString]), m [], base] == .ok (m [("a", .str "")]) &&
     opts [rec1 (.disjunct [.int 1, .int 2]), m [], base] == .ok (m [("a", lit TNone)]) &&
     opts [rec1 (.typedList (lit TInteger) []), m [], base] == .error "type_error" &&
     opts [rec1 (.int 5), m [], base] == .error "type_error" &&
     -- a field that admits `None`: `None` without the option, its base value with it
     opts [.record [("a", .disjunct [lit TString, lit TNone])], m [], m []] == .ok (m [("a", lit TNone)]) &&
     opts [.record [("a", .disjunct [lit TString, lit TNone])], m [], base] == .ok (m [("a", .str "")])) = true := by
  native_decide

/-- THE THREE OPERANDS ARE SORTED, NOT READ BY POSITION. The first that
    looks like a type is the target, wherever it stands; of the others
    the first is the source and the second the options — so options
    written before the source are taken for the source. A list after a
    map is the source, and the map the options: the two change places.
    The options must be a plain map. A class is made here as with two
    operands, `base` being no option of its; and any other target goes
    on to the general dispatcher. -/
theorem the_operands_of_the_options_form_are_sorted :
    (let made : Except String Value := .ok (m [("a", .int 1), ("b", .str "")])
     opts [rec2, a1, base] == made && opts [a1, rec2, base] == made && opts [a1, base, rec2] == made &&
     opts [rec2, base, a1] == .error "make_error" &&
     opts [base, l [a1], rec2] == made &&
     opts [rec2, rec2, base] == .error "make_error" &&
     opts [rec2, a1, .typedMap (lit TBoolean) [("base", .bool true)]] == .error "make_error" &&
     opts [rec2, a1] == .error "make_error" &&
     opts [.table [("a", lit TInteger)], l [l [.int 1]], m []] == .ok (l [m [("a", .int 1)]]) &&
     opts [lit TMap, a1, m []] == .ok a1 &&
     opts [lit TInteger, .str "7", m []] == .ok (.int 7) &&
     opts [.int 5, .str "x", m []] == .error "unsupported") = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR517): WITH AN OPTIONS MAP, A SOURCE THAT
    LOOKS LIKE A TYPE CHANGES ROLES WITH THE TARGET. What the options
    form does not make itself it hands to the general dispatcher with
    the SOURCE FIRST — and that dispatcher takes its first operand for
    the target wherever it looks like a type. So `make Integer String`
    refuses (the name `String` is no number) and `make Integer String
    {}` is the String `'Integer'`; and the other way round. -/
theorem nur517_with_options_a_type_as_the_source_changes_roles :
    (two (lit TInteger) (lit TString) == .error "type_error" &&
     opts [lit TInteger, lit TString, m []] == .ok (.str "Integer") &&
     two (lit TString) (lit TInteger) == .ok (.str "Integer") &&
     opts [lit TString, lit TInteger, m []] == .error "type_error") = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR518): A RESOURCE TYPE IS READ AS THE SOURCE.
    The options form asks of each operand, once its name is resolved,
    whether it looks like a type — and a resource type resolves to its
    schema, which is not on that list. So the type is the source, the
    map after it the options' predecessor, and nothing is left to make
    it of: `make Resource {kind:'k'} {}` is refused, where two operands
    make a Resource. -/
theorem nur518_with_options_a_resource_type_is_read_as_the_source :
    ((match two (lit "Ideal/Resource") (m [("kind", .str "k")]) with
      | .ok (.obj p _ _ _ f) => p == "Ideal/Resource" && f == [("kind", .str "k")]
      | _ => false) &&
     opts [lit "Ideal/Resource", m [("kind", .str "k")], m []] == .error "make_error" &&
     opts [lit "Ideal/Resource/Entity",
           m [("kind", .str "k"), ("spec", .str "s"), ("entity", .str "e")], m []] == .error "make_error" &&
     Make.isResourceSchema (Make.resolveTarget fixtureDefs (lit "Ideal/Resource")) &&
     !Make.isResourceSchema (Make.resolveTarget fixtureDefs (lit TInteger))) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR519): A ROOT TYPE IS REPLACED BY THE OPERAND
    AFTER IT. The options form asks "is the target found yet" — and "is
    the source" — of the operand's PARENT TYPE, and a root, `Any`,
    `None` or `Never`, has none. So a root taken as the source is
    replaced by the next operand, the options map, and none is left:
    `make String None {}` is refused, where `make String None` is the
    String `'None'`. A root taken as the target is replaced by the next
    operand that looks like a type. Where nothing replaces it, it
    stays. -/
theorem nur519_with_options_a_root_type_is_replaced :
    (two (lit TString) (lit TNone) == .ok (.str "None") &&
     opts [lit TString, lit TNone, m []] == .error "make_error" &&
     opts [lit TInteger, lit TAny, m []] == .error "make_error" &&
     opts [lit TAny, lit TInteger, m []] == .error "make_error" &&
     opts [lit TNone, lit TNone, m []] == .error "make_error" &&
     opts [lit TAny, .int 5, a1] == .ok (.int 5) &&
     -- a type that is no root stays where it was put
     opts [lit TInteger, lit TInteger, m []] == .error "type_error") = true := by
  native_decide

/-! ## Which handler -/

/-- THE DISPATCH PICKS THE HANDLER BY WHAT THE OPERANDS ARE. A third
    operand is the word's only where it is a MAP — the options — and
    otherwise stays where it was. Over a scalar type the options may
    stand before the source, so of two maps after a scalar type the
    second is the source. A Node type goes to the Node handler, which
    refuses what the general dispatcher would try to convert; and with
    the source written first no handler that wants a type first takes
    the call, and the general one finds the type. -/
theorem the_dispatch_picks_the_handler :
    (out [w "makeq", lit TInteger, .str "7"] == "7" &&
     out [w "makeq", .str "7", lit TInteger] == "7" &&
     out [w "makeq", lit TInteger, .str "7", m []] == "7" &&
     out [w "makeq", lit TInteger, .str "7", .int 5] == "7 5" &&
     out [w "makeq", lit TInteger, .str "7", l []] == "7 []" &&
     out [w "makeq", lit TInteger, m [], .str "7"] == "7" &&
     out [w "makeq", lit TBoolean, m [], m []] == "false" &&
     out [w "makeq", lit TString, m [("a", .int 1)], .int 5] == "'5'" &&
     out [w "makeq", m [], lit TInteger, .str "7"] == "ERROR:type_error" &&
     out [w "makeq", lit TList, .int 5] == "ERROR:make_error" &&
     out [w "makeq", lit TNode, .int 5] == "ERROR:unsupported" &&
     out [w "makeq", l [.int 1, .int 2], lit TList] == "[1 2]" &&
     out [w "makeq", rec2, a1, base] == "{a:1 b:''}" &&
     out [w "makeq", lit "Ideal/Resource", m [("kind", .str "k")]] == "Resource{kind:'k'}" &&
     out [w "makeq", lit "Ideal/Resource", m [("kind", .str "k")], m []] == "ERROR:make_error") = true := by
  native_decide

/-- A named generic record schema, and a named generic class schema, as
    the installer leaves them: nodes under `Record` and under `Class`. -/
def recSchema : Value :=
  let path := mintedPath "Ideal/Record" "Gr" 1
  .named path (.schema path 2 "Record/Gr" [] (.record [("a", .word { name := "T" })]) 0)
def clsSchema : Value :=
  let path := mintedPath "Ideal/Class" "Gb" 1
  .named path (.schema path 2 "Class/Gb" [] (.classType path 3 "" "Class" []) 1)

/-- AS THE KERNEL HAS IT (NUR520): A SLOT OF `Map` TAKES A GENERIC RECORD
    SCHEMA. The slot matcher's last arm takes whatever has a parent type
    under `Record` or `Options` at a slot `Map` conforms to — written
    for the check pass's stand-in for a record value. At run time what
    sits under `Record` is a bare node: a generic record schema a
    program named. So a slot of `Map`, of `Node` and of `Any` takes that
    type, and one of `List` does not; a class schema, a builtin type and
    a plain value under no such parent are not taken by this arm. -/
theorem nur520_a_map_slot_takes_a_generic_record_schema :
    (recordFamilyAtMapSlot recSchema TMap && recordFamilyAtMapSlot recSchema TNode &&
     recordFamilyAtMapSlot recSchema TAny &&
     !recordFamilyAtMapSlot recSchema TList && !recordFamilyAtMapSlot recSchema TInteger &&
     !recordFamilyAtMapSlot clsSchema TMap &&
     !recordFamilyAtMapSlot (lit TInteger) TMap && !recordFamilyAtMapSlot (lit TMap) TMap &&
     !recordFamilyAtMapSlot (.int 5) TMap && !recordFamilyAtMapSlot a1 TMap &&
     -- the schema is no member of `Map` to the lattice, and does not meet it
     !conforms recSchema.typeOf TMap && (unify recSchema (lit TMap) == none)) = true := by
  native_decide

end Boru.Core.MakeWord
