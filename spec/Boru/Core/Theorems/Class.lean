/-
  Boru.Core.Theorems.Class — the class, and its instances.

  A CLASS is a nominal type with fields. A program names it, and the name
  is a node under `Class` — or under the class it extends. Its members
  are the values at that node or under it: its instances, and its
  subclasses' instances. Nothing else is one — not a map that has its
  fields.

  `make` over a class builds an INSTANCE from a map of field values: a
  value at the class's node, holding every field — the parent's first.
  A field that is a value is its default; a field that is a bare type is
  required. An instance has an identity of its own.

  A name bound UNDER a class — the typed bind — takes a map, made into
  an instance, or an instance of the class. A class bound AS A VALUE is
  named after the binding.

  Five things the kernel does that the rule does not say are stated as
  the kernel has them, and marked: NUR456 (a field left out is its type,
  wherever the type is not a bare one), NUR457 (two equal instances do
  not unify), NUR458 (a newtype field holds the newtype, not the value),
  NUR459 (a class copied under another type name keeps the original's
  identity, which is all the typed bind asks) and NUR460 (every binding
  renames a class, a parameter included, and reserves the name it gives).

  Discharged by `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.Record

namespace Boru.Core.Class
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Core.Negation (quot one refused builtinTypes)
open Boru.Corespec (fixtureDefs)

/-! ## The domains -/

def TClass : TypeId := "Ideal/Class"

/-- The class `C` — `a` a required Integer, `b` the default 'dflt' — as a
    program that named it holds it, and a subclass `D` with one field
    more. -/
def cPath : TypeId := mintedPath TClass "C" 1
def dPath : TypeId := mintedPath cPath "D" 2
def cFields : List (String × Value) := [("a", .typeLit TInteger), ("b", .str "dflt")]
def dFields : List (String × Value) := cFields ++ [("c", .typeLit TBoolean)]
def cType : Value := .classType cPath 11 "Class/C" "Class" cFields
def dType : Value := .classType dPath 12 "Class/C/D" "Class/C" dFields
def cNode : Value := .named cPath cType
def dNode : Value := .named dPath dType

def m (entries : List (String × Value)) : Value := .map entries false

/-- `make` with nothing to ask: the value, or the error's code. -/
def mk (t src : Value) : Except String Value :=
  match Make.make Oracle.silent fixtureDefs t src with
  | .ok (v, _) => .ok v
  | .error e => .error e.code
instance : BEq (Except String Value) where
  beq
    | .ok a, .ok b => a == b
    | .error a, .error b => a == b
    | _, _ => false

/-- An instance of `C` and one of `D`, as `make` builds them. -/
def cInst (ident : Nat) (a : Int) : Value := .obj cPath "Class/C" 11 ident [("a", .int a), ("b", .str "dflt")]
def dInst (ident : Nat) : Value :=
  .obj dPath "Class/C/D" 12 ident [("a", .int 5), ("b", .str "dflt"), ("c", .bool true)]

/-! ## The class -/

/-- A CLASS IS A NOMINAL TYPE. Named, it is a node under `Class` — a
    subclass under its parent — that reads as its name; its content
    prints as `object<Name>{fields}`. It is true as a condition, a type,
    and no plain value. It is settled against a type by the lattice: it
    is under `Class` and `Ideal`, and NOT under `Map`; and a map that has
    its fields has no meet with it. -/
theorem a_class_is_a_nominal_type :
    (canon cNode == "C" && canon cType == "object<Class/C>{a:Integer b:'dflt'}" &&
     canon dType == "object<Class/C/D>{a:Integer b:'dflt' c:Boolean}" &&
     mintedParent? cPath == some TClass && mintedParent? dPath == some cPath &&
     coerceBoolean cType && cType.isType && !cType.isPlain && TypeInstall.isTypeBody cType &&
     unify cNode cNode == some cNode &&
     unify cNode (.typeLit TClass) == some cNode && unify cNode (.typeLit "Ideal") == some cNode &&
     unify cNode (.typeLit TAny) == some cNode &&
     unify cNode (.typeLit TMap) == none &&
     unify cNode (m [("a", .int 5), ("b", .str "x")]) == none &&
     !memberMatch cNode (m [("a", .int 5), ("b", .str "x")]) &&
     -- two declarations of the same fields are two classes
     unify cType (.classType (mintedPath TClass "E" 3) 13 "Class/E" "Class" cFields) == none &&
     unify cType cType == some cType) = true := by
  native_decide

/-- AN INSTANCE IS A MEMBER OF ITS CLASS, AND OF EVERY CLASS ABOVE IT. It
    sits at its class's node: the meet with the class — named, or as its
    content — is the instance, and so is the meet with `Class` and `Any`.
    An instance of a subclass is a member of the parent; an instance of
    the parent is no member of the subclass. An instance is no Map, and
    has no meet with the map of its fields. -/
theorem an_instance_is_a_member_of_its_class :
    (let x := cInst 21 5
     let y := dInst 22
     memberMatch cNode x && memberMatch cNode y && memberMatch dNode y && !memberMatch dNode x &&
     unify cNode x == some x && unify x cNode == some x && unify cType x == some x &&
     unify x (.typeLit TClass) == some x && unify x (.typeLit TAny) == some x &&
     unify cNode y == some y && unify cType y == some y &&
     unify dType x == none &&
     unify x (.typeLit TMap) == none &&
     unify x (m [("a", .int 5), ("b", .str "dflt")]) == none &&
     unify (.negation cType) x == none &&
     x.typeOf == cPath && y.typeOf == dPath && conforms dPath cPath && !conforms cPath dPath &&
     canon x == "Class/C{a:5 b:'dflt'}" && canon y == "Class/C/D{a:5 b:'dflt' c:true}" &&
     coerceBoolean x) = true := by
  native_decide

/-- THE MEET OF A CLASS AND ITS SUBCLASS IS THE SUBCLASS; and an instance
    of the PARENT, unified with the subclass, is the subclass TYPE — the
    unification's swap, as a plain value against a newtype is the
    newtype. -/
theorem a_class_and_its_subclass :
    (unify cNode dNode == some dNode && unify dNode cNode == some dNode &&
     unify dNode (cInst 21 5) == some dNode && unify (cInst 21 5) dNode == some dNode) = true := by
  native_decide

/-! ## Making an instance -/

/-- AN INSTANCE IS MADE FROM A MAP OF FIELD VALUES. It holds every field
    of the class, in the class's order — the parent's first. A field that
    is a value is its DEFAULT where the map leaves it out; a field that
    is a bare type is REQUIRED. A field the class does not have is
    refused, and so is a source that is no map. -/
theorem an_instance_is_made_from_a_map :
    ((match mk cType (m [("a", .int 5)]) with
      | .ok (.obj p n _ _ fs) => p == cPath && n == "Class/C" && fs == [("a", .int 5), ("b", .str "dflt")]
      | _ => false) &&
     (match mk cType (m [("b", .str "x"), ("a", .int 5)]) with
      | .ok (.obj _ _ _ _ fs) => fs == [("a", .int 5), ("b", .str "x")]
      | _ => false) &&
     (match mk dType (m [("a", .int 5), ("c", .bool true)]) with
      | .ok (.obj p n _ _ fs) => p == dPath && n == "Class/C/D" && fs == [("a", .int 5), ("b", .str "dflt"), ("c", .bool true)]
      | _ => false) &&
     (match mk cNode (m [("a", .int 5)]) with | .ok (.obj p _ _ _ _) => p == cPath | _ => false) &&
     mk cType (m []) == .error "make_error" &&
     mk cType (m [("a", .int 5), ("z", .int 1)]) == .error "make_error" &&
     mk dType (m [("a", .int 5)]) == .error "make_error" &&
     mk cType (quot [.int 5]) == .error "make_error" &&
     mk cType (cInst 21 5) == .error "make_error") = true := by
  native_decide

/-- A CLASS FIELD'S VALUE. A field that is a bare type, a union or a typed
    container is UNIFIED with the value. A DEFAULT takes a value of its
    own type. A field that is a class takes an instance of that class or
    of one under it. Nothing is converted: a String field refuses 7,
    which a record's String field makes into '7' (NUR453). -/
theorem a_class_fields_value :
    (let k (t : Value) : Value := .classType (mintedPath TClass "K" 4) 14 "Class/K" "Class" [("a", t)]
     let field (t v : Value) : Except String Value :=
       match mk (k t) (m [("a", v)]) with
       | .ok (.obj _ _ _ _ fs) => .ok ((fs.lookup "a").getD .none)
       | .ok _ => .error "not an instance"
       | .error e => .error e
     field (.typeLit TInteger) (.int 5) == .ok (.int 5) &&
     field (.typeLit TInteger) (.str "x") == .error "type_error" &&
     field (.typeLit TString) (.int 7) == .error "type_error" &&
     field (.int 1) (.int 2) == .ok (.int 2) && field (.int 1) (.str "x") == .error "type_error" &&
     field (.str "d") (.str "y") == .ok (.str "y") && field (.str "d") (.int 7) == .error "type_error" &&
     field (.disjunct [.typeLit TInteger, .typeLit TString]) (.str "x") == .ok (.str "x") &&
     field (.disjunct [.typeLit TInteger, .typeLit TString]) (.bool true) == .error "type_error" &&
     field (.typedList (.typeLit TInteger) []) (quot [.int 1, .int 2]) == .ok (quot [.int 1, .int 2]) &&
     field (.typedList (.typeLit TInteger) []) (quot [.str "x"]) == .error "type_error" &&
     -- a field that is a class
     field cType (cInst 21 5) == .ok (cInst 21 5) && field cNode (cInst 21 5) == .ok (cInst 21 5) &&
     field cType (dInst 22) == .ok (dInst 22) && field dType (cInst 21 5) == .error "type_error" &&
     field cType (m [("a", .int 5), ("b", .str "x")]) == .error "type_error") = true := by
  native_decide

/-! ## As the kernel has it -/

/-- AS THE KERNEL HAS IT (NUR456): A FIELD LEFT OUT IS ITS TYPE, WHEREVER
    THE TYPE IS NOT A BARE ONE. A field that is a union or a typed
    container is a "default" to the instance: left out, the field's value
    IS the union, the typed container. A value GIVEN for it is unified
    with the type. -/
theorem nur456_a_class_field_left_out_is_its_type :
    (let k (t : Value) : Value := .classType (mintedPath TClass "K" 4) 14 "Class/K" "Class" [("a", t)]
     let leftOut (t : Value) : Option Value :=
       match mk (k t) (m []) with
       | .ok (.obj _ _ _ _ fs) => fs.lookup "a"
       | _ => none
     let union : Value := .disjunct [.typeLit TInteger, .typeLit TString]
     let ints : Value := .typedList (.typeLit TInteger) []
     leftOut union == some union && leftOut ints == some ints &&
     leftOut cType == some cType &&
     -- a bare type is required
     leftOut (.typeLit TInteger) == none && leftOut cNode == none) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR457): TWO EQUAL INSTANCES DO NOT UNIFY. An
    instance has an identity, and is equal to itself alone: with itself
    it unifies, and with another instance of the same class and the same
    field values it has no meet. `make` gives each instance an identity
    of its own. -/
theorem nur457_two_equal_instances_do_not_unify :
    (unify (cInst 21 5) (cInst 21 5) == some (cInst 21 5) &&
     unify (cInst 21 5) (cInst 22 5) == none &&
     unify (cInst 21 5) (cInst 22 6) == none &&
     (match Make.make Oracle.silent fixtureDefs cType (m [("a", .int 5)]) with
      | .ok (x, d) =>
        (match Make.make Oracle.silent d cType (m [("a", .int 5)]) with
         | .ok (y, _) => x != y && unify x y == none && unify x x == some x
         | .error _ => false)
      | .error _ => false)) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR458): A NEWTYPE FIELD HOLDS THE NEWTYPE, NOT
    THE VALUE. A plain value of the newtype's base, unified with the
    newtype, is the newtype — the unification's swap — and the instance
    stores that: the value is gone. A value tagged with the newtype is
    kept. -/
theorem nur458_a_newtype_field_holds_the_newtype :
    (let pos : TypeId := mintedPath TInteger "Pos" 5
     let k : Value := .classType (mintedPath TClass "K" 4) 14 "Class/K" "Class" [("a", .newtype pos)]
     let field (v : Value) : Option Value :=
       match mk k (m [("a", v)]) with
       | .ok (.obj _ _ _ _ fs) => fs.lookup "a"
       | _ => none
     unify (.newtype pos) (.int 5) == some (.newtype pos) &&
     field (.int 5) == some (.newtype pos) &&
     field (.tagged pos (.int 5)) == some (.tagged pos (.int 5)) &&
     field (.str "x") == none) = true := by
  native_decide

/-! ## Through the machine -/

/-- `; typeq C ( classq {q a: Integer b: 'dflt' } ) ;` and a subclass, as
    tokens. -/
def typeqC : List Value :=
  [.endMark, w "typeq", w "C", .openParen, w "classq", m cFields, .closeParen, .endMark]
def typeqD : List Value :=
  [.endMark, w "typeq", w "D", .openParen, w "subq", m [("c", .typeLit TBoolean)], w "C", .closeParen, .endMark]
def makeC (a : Int) : List Value := [.openParen, w "makeq", w "C", m [("a", .int a)], .closeParen]

/-- THROUGH THE MACHINE: a class is built, named and instantiated; a slot
    and a return declared as it take an instance and refuse a map; a
    subclass's instance is a member of the parent; a field the parent has
    may only be narrowed; and an instance outlives its class's name. -/
theorem a_class_through_the_machine :
    (let defF (param ret : String) : List Value :=
       [.endMark, w "def", w "f", .openParen, w "fn",
        quot [quot [w param], quot [w ret], quot [.str "hit"]], .closeParen, .endMark]
     out (typeqC ++ [w "C"]) == "C" &&
     out (typeqC ++ makeC 5) == "Class/C{a:5 b:'dflt'}" &&
     out (typeqC ++ [w "makeq", w "C", m []]) == "ERROR:make_error" &&
     out (typeqC ++ defF "m:C" "Any" ++ [w "f"] ++ makeC 5) == one (.str "hit") &&
     out (typeqC ++ defF "m:C" "Any" ++ [w "f", m [("a", .int 5), ("b", .str "x")]]) == refused &&
     out (typeqC ++ typeqD ++ [w "D"]) == "D" &&
     out (typeqC ++ typeqD ++ [w "makeq", w "D", m [("a", .int 5), ("c", .bool true)]])
       == "Class/C/D{a:5 b:'dflt' c:true}" &&
     out (typeqC ++ typeqD ++ defF "m:C" "Any"
            ++ [w "f", .openParen, w "makeq", w "D", m [("a", .int 5), ("c", .bool true)], .closeParen])
       == one (.str "hit") &&
     out (typeqC ++ typeqD ++ defF "m:D" "Any" ++ [w "f"] ++ makeC 5) == refused &&
     out (typeqC ++ [.endMark, w "typeq", w "D", .openParen, w "subq", m [("a", .typeLit TString)], w "C",
                     .closeParen, .endMark, w "D"]) == "ERROR:classq_invalid_spec" &&
     out (typeqC ++ [.endMark, w "def", w "x"] ++ makeC 1 ++ [.endMark, w "undef", w "C", .endMark, w "x"])
       == "Class/C{a:1 b:'dflt'}" &&
     out (typeqC ++ [w "meetq"] ++ makeC 5 ++ makeC 5) == "ERROR:fixture_no_meet") = true := by
  native_decide

/-! ## A name bound under a class, and a class bound under a name -/

def typeqX : List Value :=
  [.endMark, w "typeq", w "X", .openParen, w "refineq", w "C", .closeParen, .endMark]
def defK : List Value :=
  [.endMark, w "def", w "k", .openParen, w "classq", m [("a", .int 1)], .closeParen, .endMark]
def makeOf (c : String) (es : List (String × Value)) : List Value :=
  [.openParen, w "makeq", w c, m es, .closeParen]
def defFn (param : String) (body : List Value) : List Value :=
  [.endMark, w "def", w "f", .openParen, w "fn",
   quot [quot [w param], quot [w "Any"], quot body], .closeParen, .endMark]

/-- THE TYPED BIND UNDER A CLASS (`def x:C v`, the corpus's `tagq`). A
    map is MADE into an instance, and refused as `make` refuses it. An
    instance of the class is bound as it is, and so is a subclass's — it
    is a member. An instance of the parent is no member of the subclass,
    and a value that is no map and no instance is refused. A subclass
    put to the class is the subclass; the class put to its subclass is
    refused. -/
theorem a_name_bound_under_a_class :
    (out (typeqC ++ [w "tagq", w "C", m [("a", .int 5)]]) == "Class/C{a:5 b:'dflt'}" &&
     out (typeqC ++ [w "tagq", w "C", m [("a", .int 5), ("zz", .int 1)]]) == "ERROR:make_error" &&
     out (typeqC ++ [w "tagq", w "C"] ++ makeC 5) == "Class/C{a:5 b:'dflt'}" &&
     out (typeqC ++ typeqD ++ [w "tagq", w "C"] ++ makeOf "D" [("a", .int 5), ("c", .bool true)])
       == "Class/C/D{a:5 b:'dflt' c:true}" &&
     out (typeqC ++ typeqD ++ [w "tagq", w "D"] ++ makeC 5) == "ERROR:fixture_not_a_member" &&
     out (typeqC ++ [w "tagq", w "C", .int 5]) == "ERROR:fixture_not_a_member" &&
     out (typeqC ++ typeqD ++ [w "tagq", w "C", w "D"]) == "D" &&
     out (typeqC ++ typeqD ++ [w "tagq", w "D", w "C"]) == "ERROR:fixture_not_a_member") = true := by
  native_decide

/-- NUR459, as the kernel has it. A bare `refine` of a class is a class
    of the same fields at a node of its own — BESIDE the original, not
    under it: the two have no meet, an instance of one is no member of
    the other, and a slot declared as the copy refuses the original's
    instance. But the copy has the original's IDENTITY, and the typed
    bind asks only that: it binds one's instance under the other's name,
    either way round. -/
theorem nur459_a_copied_class_has_the_originals_identity :
    (out (typeqC ++ typeqX ++ makeOf "X" [("a", .int 1)]) == "Class/X{a:1 b:'dflt'}" &&
     out (typeqC ++ typeqX ++ [w "meetq", w "X", w "C"]) == "ERROR:fixture_no_meet" &&
     out (typeqC ++ typeqX ++ [w "meetq", w "X"] ++ makeC 1) == "ERROR:fixture_no_meet" &&
     out (typeqC ++ typeqX ++ defFn "m:X" [.str "hit"] ++ [w "f"] ++ makeC 1) == refused &&
     -- the typed bind takes it all the same
     out (typeqC ++ typeqX ++ [w "tagq", w "X"] ++ makeC 1) == "Class/C{a:1 b:'dflt'}" &&
     out (typeqC ++ typeqX ++ [w "tagq", w "C"] ++ makeOf "X" [("a", .int 1)]) == "Class/X{a:1 b:'dflt'}") = true := by
  native_decide

/-- A CLASS BOUND AS A VALUE IS NAMED AFTER THE BINDING — and, NUR460 as
    the kernel has it, by EVERY binding: a class a plain name is bound to
    is `Ideal/name` (a subclass, its parent's name and then `name`), and
    its instances print under that. Bound again under another name it is
    named again, the first binding keeping the first name — one class
    under two names, an instance made under one a member under the other.
    A function's parameter names it too: the class a function hands back
    carries the callee's parameter name. Installed under a TYPE name it
    is a class of that name, under `Class`. Any other value — a name
    that stands for a class among them — is bound as it is. -/
theorem nur460_a_binding_renames_a_class :
    ((match cType.boundAs "k" with | .classType p i n _ _ => p == cPath && i == 11 && n == "Ideal/k" | _ => false) &&
     (match dType.boundAs "j" with | .classType _ _ n _ _ => n == "Class/C/j" | _ => false) &&
     (Value.int 5).boundAs "k" == .int 5 &&
     cNode.boundAs "k" == cNode &&
     out (defK ++ [w "k"]) == "object<Ideal/k>{a:1}" &&
     out (defK ++ makeOf "k" []) == "Ideal/k{a:1}" &&
     out (defK ++ [.endMark, w "def", w "j", w "k", .endMark, w "j"]) == "object<Ideal/j>{a:1}" &&
     out (defK ++ [.endMark, w "def", w "j", w "k", .endMark] ++ makeOf "k" []) == "Ideal/k{a:1}" &&
     out (defK ++ [.endMark, w "def", w "j", w "k", .endMark, w "meetq"] ++ makeOf "j" [] ++ [w "k"]) == "Ideal/j{a:1}" &&
     -- a parameter
     out (defFn "n:Any" [w "n"] ++ [w "f", .openParen, w "classq", m [("a", .int 1)], .closeParen])
       == "object<Ideal/n>{a:1}" &&
     out (defK ++ defFn "n:Any" [w "makeq", w "n", m []] ++ [w "f", w "k"]) == "Ideal/n{a:1}" &&
     -- a type name
     out (defK ++ [.endMark, w "typeq", w "K", w "k", .endMark] ++ makeOf "K" []) == "Class/K{a:1}") = true := by
  native_decide

/-! ## A default's type, and the name a binding reserves -/

def typeqPr : List Value :=
  [.endMark, w "typeq", w "Pr", .openParen, w "fnpredq", .openParen, w "fn",
   quot [quot [w "n:Integer"], quot [w "Any"], quot [w "n"]], .closeParen, .closeParen, .endMark]
def typeqPos : List Value :=
  [.endMark, w "typeq", w "Pos", .openParen, w "refineq", w "Integer", .closeParen, .endMark]
/-- `K`: a class whose one field's default is 5 TAGGED with the type `t`. -/
def classOver (t : String) : List Value :=
  [.endMark, w "def", w "dv", .openParen, w "tagq", w t, .int 5, .closeParen, .endMark,
   w "typeq", w "K", .openParen, w "classq", .map [("a", w "dv")] true, .closeParen, .endMark]

/-- A DEFAULT TAKES A VALUE OF THE DEFAULT'S OWN TYPE, AND THE TYPE'S OWN
    RULE DECIDES. A default tagged with a declared predicate puts a value
    to the predicate: a plain Integer it takes is the field's value, as
    it was given, and a String is refused. A default tagged with a
    newtype is nominal: a plain Integer is no member. Left out, the field
    is the default either way. -/
theorem a_default_of_a_declared_type :
    (out (typeqPr ++ classOver "Pr" ++ makeOf "K" []) == "Class/K{a:5}" &&
     out (typeqPr ++ classOver "Pr" ++ makeOf "K" [("a", .int 2)]) == "Class/K{a:2}" &&
     out (typeqPr ++ classOver "Pr" ++ makeOf "K" [("a", .str "x")]) == "ERROR:type_error" &&
     out (typeqPos ++ classOver "Pos" ++ makeOf "K" []) == "Class/K{a:5}" &&
     out (typeqPos ++ classOver "Pos" ++ makeOf "K" [("a", .int 2)]) == "ERROR:type_error") = true := by
  native_decide

/-- NUR460, its other half: THE NAME A BINDING GIVES A CLASS IS RESERVED,
    part by part, as a type's name is — no later type name may have one
    of the parts. The reservation outlives the binding, and a parameter a
    class was bound to reserves its name too. A name bound to any other
    value reserves nothing. -/
theorem nur460_a_class_binding_reserves_its_name :
    (out (defK ++ [.endMark, w "typeq", w "Zed/k", .int 1, .endMark]) == "ERROR:type_error" &&
     out (defK ++ [.endMark, w "undef", w "k", .endMark, w "typeq", w "Zed/k", .int 1, .endMark])
       == "ERROR:type_error" &&
     out (defFn "n:Any" [w "n"]
            ++ [.endMark, w "def", w "x", .openParen, w "f", .openParen, w "classq", m [("a", .int 1)],
                .closeParen, .closeParen, .endMark, w "typeq", w "Zed/n", .int 1, .endMark])
       == "ERROR:type_error" &&
     out ([.endMark, w "def", w "k", .int 5, .endMark, w "typeq", w "Zed/k", .int 1, .endMark, w "Zed/k"])
       == "Zed/k") = true := by
  native_decide

end Boru.Core.Class
