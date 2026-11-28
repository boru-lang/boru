/-
  Boru.Core.Theorems.Generic — generic schemas, and their instantiations.

  `gen [T ...]` declares type parameters for the constructor that
  follows it; that constructor's answer, with a placeholder where each
  parameter stands, is a GENERIC SCHEMA. `Schema of [args]` instantiates
  one: the arguments stand where the placeholders stood, and the
  instantiation is a node under the schema's node — so the schema's bare
  name means any instantiation of it.

  Stated here: a schema of a record and of a class, parameters with no
  bound and no default, arguments that hold no parameter of their own.

  Four things the kernel does that the rule does not say are stated as
  the kernel has them, and marked: NUR466 (a schema no program named
  prints as a dump of its payload), NUR467 (every instantiation of a
  class schema has the schema's class identity), NUR468 (a parameter
  inside a map shape is not substituted) and NUR469 (an instantiation is
  remembered by the text of its arguments, and by a node every unnamed
  schema shares).

  Discharged by `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.Surface
import Boru.Core.Generic

namespace Boru.Core.GenericT
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Core.Negation (quot one refused builtinTypes)
open Boru.Corespec (fixtureDefs)

/-! ## The domains -/

def TTypeParam : TypeId := "Type/TypeParam"
def param (name : String) (i : Nat) : Value := .named (mintedPath TTypeParam name i) (.typeParam name)
def pT : Value := param "T" 1
def pA : Value := param "A" 2
def pB : Value := param "B" 3

/-- `Pair` — a record schema of two parameters — and `Box`, a class
    schema of one. -/
def pairPath : TypeId := mintedPath "Ideal/Record" "Pair" 4
def pair : Value := .schema pairPath 21 "Record/Pair" ["A", "B"] (.record [("fst", pA), ("snd", pB)]) 0
def boxPath : TypeId := mintedPath "Ideal/Class" "Box" 5
def boxBody : Value := .classType (mintedPath "Ideal/Class" "" 6) 31 "" "Class" [("value", pT)]
def box : Value := .schema boxPath 22 "Class/Box" ["T"] boxBody 1
def boxNode : Value := .named boxPath box

def inst (schema : Value) (args : List Value) : Except String Value :=
  match Generic.instantiate fixtureDefs schema args with
  | .ok (v, _) => .ok v
  | .error e => .error e.code
instance : BEq (Except String Value) where
  beq
    | .ok a, .ok b => a == b
    | .error a, .error b => a == b
    | _, _ => false

def tInt : Value := .typeLit TInteger
def tStr : Value := .typeLit TString
/-- `Box of [Integer]` and `Box of [String]`, as instantiation builds
    them. -/
def boxOf (arg : Value) (text : String) : Value :=
  .classType (mintedPath boxPath ("Box of [" ++ text ++ "]") 22) 31 ("Box of [" ++ text ++ "]") "Class" [("value", arg)]
def anInt : Value := .obj (mintedPath boxPath "Box of [Integer]" 22) "Box of [Integer]" 31 99 [("value", .int 42)]

/-! ## The schema -/

/-- A GENERIC SCHEMA IS A TYPE. Named, it prints its name — under the
    kind it builds — and its parameters; it is true as a condition and
    no plain value. NUR466: one no program named prints as the kernel's
    dump of it. -/
theorem a_schema_is_a_type :
    (canon pair == "schema<Record/Pair>[A B]" &&
     canon box == "schema<Class/Box>[T]" &&
     canon boxNode == "Box" &&
     coerceBoolean box && !box.isPlain && box.isType && TypeInstall.isTypeBody box &&
     canon (.schema "Type" 9 "" ["T"] (.record [("value", pT)]) 0)
       == "Type(&{ [{T  false  false {0 0 } T}] record{value:T} 0 Type})") = true := by
  native_decide

/-! ## Instantiation -/

/-- A SCHEMA IS INSTANTIATED WITH AS MANY ARGUMENTS AS IT HAS PARAMETERS:
    each stands where its placeholder stood. A record schema's
    instantiation is the record; a class schema's is a class, named for
    the schema and its arguments, at a node under the schema's. The same
    arguments give the same instantiation. More arguments, or fewer, are
    refused, and so is what is no schema. -/
theorem a_schema_is_instantiated :
    (inst pair [tInt, tStr] == .ok (.record [("fst", tInt), ("snd", tStr)]) &&
     inst pair [tStr, tStr] == .ok (.record [("fst", tStr), ("snd", tStr)]) &&
     inst box [tInt] == .ok (boxOf tInt "Integer") &&
     inst box [tStr] == .ok (boxOf tStr "String") &&
     inst box [tInt] == inst box [tInt] &&
     (match inst box [tInt] with
      | .ok c => canon c == "object<Box of [Integer]>{value:Integer}" && conforms c.typeOf boxPath
      | .error _ => false) &&
     inst pair [tInt] == .error "arity_mismatch" &&
     inst box [tInt, tStr] == .error "arity_mismatch" &&
     inst box [] == .error "arity_mismatch" &&
     inst tInt [tInt] == .error "type_error") = true := by
  native_decide

/-- AN ARGUMENT STANDS WHEREVER A TYPE STANDS: at a field, as a typed
    container's child, as a union's alternative, inside a complement. It
    need be no type — a value stands there as well — and it names the
    instantiation by its canonical text: a builtin and a newtype by
    name, a named union by its content. -/
theorem an_argument_stands_where_its_parameter_stood :
    (let s (body : Value) : Value := .schema pairPath 21 "Record/G" ["T"] (.record [("a", body)]) 0
     inst (s (.typedList pT [])) [tInt] == .ok (.record [("a", .typedList tInt [])]) &&
     inst (s (.typedMap pT [])) [tInt] == .ok (.record [("a", .typedMap tInt [])]) &&
     inst (s (.disjunct [.typeLit TNone, pT])) [tInt] == .ok (.record [("a", .disjunct [.typeLit TNone, tInt])]) &&
     inst (s (.negation pT)) [tInt] == .ok (.record [("a", .negation tInt)]) &&
     inst (s tStr) [tInt] == .ok (.record [("a", tStr)]) &&
     inst (s pT) [.int 5] == .ok (.record [("a", .int 5)]) &&
     -- the names of instantiations
     Generic.canonTypeArg tInt == "Integer" &&
     Generic.canonTypeArg (.int 5) == "5" &&
     Generic.canonTypeArg (.typedList tInt []) == "[:Integer]" &&
     Generic.canonTypeArg (.named "x" (.disjunct [tInt, tStr])) == "Integer tor String" &&
     Generic.canonTypeArg (.newtype (mintedPath TInteger "P" 8)) == "P") = true := by
  native_decide

/-- NUR468, as the kernel has it. A PARAMETER INSIDE A MAP SHAPE STAYS:
    substitution does not enter a plain map, and the instantiation holds
    what was written. -/
theorem nur468_a_parameter_inside_a_map_shape_stays :
    (let shape : Value := .map [("x", .word { name := "T" })] false
     let s : Value := .schema pairPath 21 "Record/G" ["T"] (.record [("a", shape)]) 0
     inst s [tInt] == .ok (.record [("a", shape)]) &&
     (match inst s [tInt] with
      | .ok r => canon r == "record{a:{x:word(T)}}"
      | .error _ => false)) = true := by
  native_decide

/-! ## A schema and its instantiations -/

/-- A SCHEMA'S MEMBERS ARE ITS INSTANTIATIONS' INSTANCES: an instance of
    `Box of [Integer]` is a member of `Box`, from either side, and of its
    own instantiation — and no member of `Box of [String]`. A slot
    declared as the schema takes it. An Integer is no member. The schema
    is itself against itself, sits under `Class`, and has no meet with
    its instantiation met as a class. -/
theorem a_schemas_members_are_its_instantiations :
    (unify boxNode anInt == some anInt &&
     unify anInt boxNode == some anInt &&
     unify (boxOf tInt "Integer") anInt == some anInt &&
     memberMatchO Oracle.silent boxNode anInt &&
     !memberMatchO Oracle.silent boxNode (.int 5) &&
     unify boxNode (.int 5) == none &&
     unify boxNode boxNode == some boxNode &&
     unify boxNode (.typeLit "Ideal/Class") == some boxNode &&
     unify boxNode (boxOf tInt "Integer") == none &&
     -- the instance sits at the instantiation's node, under the schema's
     conforms anInt.typeOf boxPath) = true := by
  native_decide

/-- NUR467, as the kernel has it. EVERY INSTANTIATION OF A CLASS SCHEMA
    HAS THE SCHEMA'S CLASS IDENTITY: `Box of [Integer]` and `Box of
    [String]` are different nodes — an instance of one is no member of
    the other — and yet the two classes unify, as one class does with
    itself. -/
theorem nur467_instantiations_share_the_schemas_class :
    (let bi := boxOf tInt "Integer"
     let bs := boxOf tStr "String"
     bi.typeOf != bs.typeOf &&
     unify bs anInt == none &&
     unify bi bs == some bi &&
     unify bs bi == some bs) = true := by
  native_decide

/-- NUR469, as the kernel has it. AN INSTANTIATION IS REMEMBERED BY THE
    TEXT OF ITS ARGUMENTS, under the schema's node — and handed back
    when it is asked for again. So the same schema with the same
    arguments is one instantiation; and two different arguments that
    read alike — the singleton type `U`, declared as 5, and the value 5
    — are one too, the first one's: asked for with the value after the
    type, the field is the type. And every schema no program named sits
    at the one node `Type`: after one was instantiated, another with
    arguments that read alike is the first one's instantiation. -/
theorem nur469_an_instantiation_is_remembered_by_text :
    (let u : Value := .named (mintedPath TInteger "U" 40) (.int 5)
     let made (d : Defs) (s : Value) (args : List Value) : Option (Value × Defs) :=
       (Generic.instantiate d s args).toOption
     let anon (field : String) (i : Nat) : Value := .schema "Type" i "" ["T"] (.record [(field, pT)]) 0
     -- alone, each is its own
     (made fixtureDefs box [.int 5]).map (·.1) == some (boxOf (.int 5) "5") &&
     (made fixtureDefs box [u]).map (·.1) == some (boxOf u "5") &&
     -- the value after the type: the type's instantiation
     ((made fixtureDefs box [u]).bind fun (_, d) => (made d box [.int 5]).map (·.1)) == some (boxOf u "5") &&
     -- the type after the value: the value's
     ((made fixtureDefs box [.int 5]).bind fun (_, d) => (made d box [u]).map (·.1)) == some (boxOf (.int 5) "5") &&
     -- two schemas no program named
     (made fixtureDefs (anon "b" 2) [tInt]).map (·.1) == some (.record [("b", tInt)]) &&
     ((made fixtureDefs (anon "a" 1) [tInt]).bind fun (_, d) => (made d (anon "b" 2) [tInt]).map (·.1))
       == some (.record [("a", tInt)]) &&
     -- two NAMED schemas have a node each
     ((made fixtureDefs pair [tInt, tStr]).bind fun (_, d) =>
        (made d (.schema boxPath 22 "Record/Other" ["A", "B"] (.record [("x", pA)]) 0) [tInt, tStr]).map (·.1))
       == some (.record [("x", tInt)])) = true := by
  native_decide

/-! ## Through the machine -/

def gen (names : List String) : List Value := [w "genq", quot (names.map w)]
def typeqBox : List Value :=
  [.endMark, w "typeq", w "Box", .openParen] ++ gen ["T"]
    ++ [w "classq", .map [("value", w "T")] false, .closeParen, .endMark]
def typeqPair : List Value :=
  [.endMark, w "typeq", w "Pair", .openParen] ++ gen ["A", "B"]
    ++ [w "recq", quot [.map [("fst", w "A")] false, .map [("snd", w "B")] false], .closeParen, .endMark]
def ofBox (arg : String) : List Value := [.openParen, w "ofq", w "Box", quot [w arg], .closeParen]

/-- THROUGH THE MACHINE: type parameters are declared, a constructor
    takes them, and the schema it answers is named and instantiated. The
    parameter's name is bound only while the constructor builds.
    Parameters no constructor took are refused when the program ends,
    and by a second `gen`; a name must begin with a capital and be
    written once. -/
theorem generics_through_the_machine :
    (out (typeqPair ++ [w "Pair"]) == "Pair" &&
     out (typeqPair ++ [w "ofq", w "Pair", quot [w "Integer", w "String"]]) == "record{fst:Integer snd:String}" &&
     out (typeqPair ++ [w "ofq", w "Pair", quot [w "Integer"]]) == "ERROR:arity_mismatch" &&
     out (typeqBox ++ [w "makeq"] ++ ofBox "Integer" ++ [.map [("value", .int 42)] false])
       == "Box of [Integer]{value:42}" &&
     out (typeqBox ++ [w "makeq"] ++ ofBox "Integer" ++ [.map [("value", .str "x")] false]) == "ERROR:type_error" &&
     out (typeqBox ++ [w "meetq", w "Box", .openParen, w "makeq"] ++ ofBox "Integer"
            ++ [.map [("value", .int 42)] false, .closeParen]) == "Box of [Integer]{value:42}" &&
     out (typeqBox ++ [w "unifyq"] ++ ofBox "Integer" ++ ofBox "String") == "true" &&
     out (typeqBox ++ [w "T"]) == "ERROR:undefined_word" &&
     out (gen ["T"]) == "ERROR:gen_without_constructor" &&
     out (gen ["T"] ++ gen ["U"] ++ [w "recq", quot [.map [("a", w "T")] false]]) == "ERROR:gen_without_constructor" &&
     out (gen ["t"] ++ [w "recq", quot [.map [("a", .typeLit TInteger)] false]]) == "ERROR:gen_error" &&
     out (gen ["T", "T"] ++ [w "recq", quot [.map [("a", w "T")] false]]) == "ERROR:gen_error") = true := by
  native_decide

end Boru.Core.GenericT
