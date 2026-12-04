/-
  Boru.Core.Theorems.Generic — generic schemas, and their instantiations.

  `gen [T ...]` declares type parameters for the constructor that
  follows it; that constructor's answer, with a placeholder where each
  parameter stands, is a GENERIC SCHEMA. `Schema of [args]` instantiates
  one: the arguments stand where the placeholders stood, and the
  instantiation is a node under the schema's node — so the schema's bare
  name means any instantiation of it.

  Stated here: a schema of a record and of a class; parameters with a
  BOUND (`T extends C`) and a DEFAULT (`T default D`); and a DEFERRED
  instantiation — `Self of [T]`, an argument that is itself a parameter
  — which is made when the schema it stands in is instantiated, so that
  a schema may name itself; and the INFERENCE of a schema's arguments
  from a value. A schema may also be of a FUNCTION SHAPE, and a function
  shape may be a field of one.

  Things the kernel does that the rule does not say are stated as the
  kernel has them, and marked: NUR466 (a schema no program named prints
  as a dump of its payload), NUR467 (every instantiation of a class
  schema has the schema's class identity), NUR468 (a parameter inside a
  map shape is not substituted), NUR469 (an instantiation is remembered
  by the text of its arguments, and by a node every unnamed schema
  shares), NUR470 (a bound is satisfied by an argument that merely
  overlaps it), NUR471 (a bound that names an earlier parameter is not
  that parameter's argument), NUR473 (two parameters have a meet one
  way round and none the other), NUR475 (a schema no program named
  cannot be found again from its instantiation, nor from a deferred
  instantiation of it), NUR476 (the evidence a value gives is the node
  it sits at: a String's leaf, a type's parent), NUR477 (only a map
  gives evidence: not a list of values, not an instance), NUR478
  (`make` takes a schema met as itself for its target only where it is
  written first), NUR483 (a function shape's slot takes only an argument
  with a node) and NUR484 (the bare name of a function-shape schema
  admits nothing).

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
def param (name : String) (i : Nat) : Value := .named (mintedPath TTypeParam name i) (.typeParam name .none false)
/-- A parameter's spec with no bound and no default. -/
def gp (name : String) : Value := .genParam name .none false .none false ""
/-- A parameter's spec, as `extends` and `default` leave it: no `gen` has
    given it its node yet. -/
def gparam (name : String) (bound : Value) (hasBound : Bool) (dflt : Value) (hasDefault : Bool) : Value :=
  .genParam name bound hasBound dflt hasDefault ""
/-- The spec once `gen` has taken it: it has its placeholder's node. -/
def attached (i : Nat) : Value → Value
  | .genParam n b hb d hd _ => .genParam n b hb d hd (mintedPath TTypeParam n i)
  | v => v
def pT : Value := param "T" 1
def pA : Value := param "A" 2
def pB : Value := param "B" 3

/-- `Pair` — a record schema of two parameters — and `Box`, a class
    schema of one. -/
def pairPath : TypeId := mintedPath "Ideal/Record" "Pair" 4
def pair : Value := .schema pairPath 21 "Record/Pair" [gp "A", gp "B"] (.record [("fst", pA), ("snd", pB)]) 0
def boxPath : TypeId := mintedPath "Ideal/Class" "Box" 5
def boxBody : Value := .classType (mintedPath "Ideal/Class" "" 6) 31 "" "Class" [("value", pT)]
def box : Value := .schema boxPath 22 "Class/Box" [gp "T"] boxBody 1
def boxNode : Value := .named boxPath box

def inst (schema : Value) (args : List Value) : Except String Value :=
  match Generic.instantiate Oracle.silent fixtureDefs schema args with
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
     canon (.schema "Type" 9 "" [attached 1 (gp "T")] (.record [("value", pT)]) 0)
       == "Type(&{ [{T  false  false {0 0 } T}] record{value:T} 0 Type})") = true := by
  native_decide

/-! ## Instantiation -/

/-- A SCHEMA IS INSTANTIATED WITH AS MANY ARGUMENTS AS IT HAS PARAMETERS
    (where none has a default — `a_default_fills_a_missing_argument`):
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
    (let s (body : Value) : Value := .schema pairPath 21 "Record/G" [gp "T"] (.record [("a", body)]) 0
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
     let s : Value := .schema pairPath 21 "Record/G" [gp "T"] (.record [("a", shape)]) 0
     inst s [tInt] == .ok (.record [("a", shape)]) &&
     (match inst s [tInt] with
      | .ok r => canon r == "record{a:{x:word(T)}}"
      | .error _ => false)) = true := by
  native_decide

/-! ## Bounds and defaults -/

def tNum : Value := .typeLit "Scalar/Number"
def tAny : Value := .typeLit TAny
/-- `T extends bound`, as a schema keeps it; and its placeholder, which
    sits under the bound where the bound is a node. -/
def bounded (name : String) (bound : Value) : Value := .genParam name bound true .none false ""
def bparam (name : String) (i : Nat) (bound : Value) : Value :=
  .named (mintedPath ((Generic.boundNode? bound).getD TTypeParam) name i) (.typeParam name bound true)
/-- A record schema of one field per parameter. -/
def recOf (params : List Value) : Value :=
  .schema pairPath 21 "Record/G" params (.record (params.map fun p => (p.paramName.toLower, param p.paramName 1))) 0

/-- A PARAMETER'S SPEC is built inside its `gen` entry: `T extends C`
    gives it a bound, `T default D` a default, and `default` after
    `extends` both. The left side is the parameter's placeholder — the
    words mean something only where `gen` has bound one — and a bound is
    a type; a default is whatever was written. A spec has no print of
    its own: the kernel's dump of it, field by field (NUR466). -/
theorem a_parameters_spec :
    (let ext : Except String Value := (Generic.extendsOf tInt pT).mapError (·.code)
     ext == .ok (bounded "T" tInt) &&
     (Generic.extendsOf (.disjunct [tInt, tStr]) pT).toOption == some (bounded "T" (.disjunct [tInt, tStr])) &&
     (Generic.defaultOf tStr pT).toOption == some (gparam "T" .none false tStr true) &&
     (Generic.defaultOf (.int 5) (bounded "T" tInt)).toOption == some (gparam "T" tInt true (.int 5) true) &&
     ((Generic.extendsOf (.int 5) pT).mapError (·.code)) == .error "extends_error" &&
     ((Generic.extendsOf (.list [.int 1] false) pT).mapError (·.code)) == .error "extends_error" &&
     ((Generic.extendsOf tInt tInt).mapError (·.code)) == .error "extends_outside_gen" &&
     ((Generic.defaultOf tInt tInt).mapError (·.code)) == .error "default_outside_gen" &&
     canon (bounded "T" tInt) == "GenParam({T Integer true  false {0 0 } <nil>})" &&
     canon (gparam "T" tInt true (.int 5) true) == "GenParam({T Integer true 5 true {0 0 } <nil>})" &&
     canon (.schema "Type" 9 "" [attached 1 (bounded "T" tInt), attached 2 (gparam "U" .none false (.str "a") true)]
              (.record [("a", pT)]) 0)
       == "Type(&{ [{T Integer true  false {0 0 } T} {U  false 'a' true {0 0 } U}] record{a:T} 0 Type})" &&
     -- named, a schema prints its parameters' names alone
     canon (.schema pairPath 21 "Record/G" [bounded "T" tInt] (.record [("a", pT)]) 0) == "schema<Record/G>[T]") = true := by
  native_decide

/-- A BOUND IS CHECKED WHEN THE SCHEMA IS INSTANTIATED: the argument
    unifies with the bound, or the instantiation is refused. A type
    under the bound satisfies it, and so does a value of it; a type
    beside it does not, and neither does `None`. A bound may be any
    type: a union admits each alternative. Parameters are checked in
    order, each before the next one's argument is asked for — so a bad
    first argument is a violation even where a later one is missing. -/
theorem a_bound_is_checked_at_instantiation :
    (let s := recOf [bounded "T" tNum]
     let u := recOf [bounded "T" (.disjunct [tInt, tStr])]
     inst s [tInt] == .ok (.record [("t", tInt)]) &&
     inst s [tNum] == .ok (.record [("t", tNum)]) &&
     inst s [.int 5] == .ok (.record [("t", .int 5)]) &&
     inst s [tStr] == .error "constraint_violation" &&
     inst s [.str "a"] == .error "constraint_violation" &&
     inst s [.typeLit TNone] == .error "constraint_violation" &&
     inst u [tStr] == .ok (.record [("t", tStr)]) &&
     inst u [.typeLit TBoolean] == .error "constraint_violation" &&
     inst (recOf [bounded "T" tInt, gp "U"]) [tStr] == .error "constraint_violation" &&
     inst (recOf [bounded "T" tInt, gp "U"]) [tInt] == .error "arity_mismatch") = true := by
  native_decide

/-- NUR470, as the kernel has it. A BOUND IS SATISFIED BY AN ARGUMENT
    THAT MERELY OVERLAPS IT: the check is a unification, and a type ABOVE
    the bound unifies with it. `Any` — and `Number`, and `Scalar` — pass
    a bound of `Integer`; the instantiation holds the wider type. -/
theorem nur470_a_bound_is_satisfied_by_overlap :
    (let s := recOf [bounded "T" tInt]
     inst s [tAny] == .ok (.record [("t", tAny)]) &&
     inst s [tNum] == .ok (.record [("t", tNum)]) &&
     inst s [.typeLit "Scalar"] == .ok (.record [("t", .typeLit "Scalar")]) &&
     inst s [.disjunct [tInt, tStr]] == .ok (.record [("t", .disjunct [tInt, tStr])]) &&
     -- (what is beside the bound is still refused)
     inst s [tStr] == .error "constraint_violation") = true := by
  native_decide

/-- A DEFAULT FILLS A MISSING ARGUMENT: the parameters the argument list
    did not reach take their defaults, and a default may name an earlier
    parameter — it is that parameter's argument, written or defaulted. A
    parameter with neither an argument nor a default is refused, as more
    arguments than parameters are. A default is checked against its
    parameter's bound like any argument; and it names the instantiation
    as one. -/
theorem a_default_fills_a_missing_argument :
    (let dT : Value := gparam "T" .none false tInt true
     let dU : Value := gparam "U" .none false pT true
     inst (recOf [dT]) [] == .ok (.record [("t", tInt)]) &&
     inst (recOf [dT]) [tStr] == .ok (.record [("t", tStr)]) &&
     inst (recOf [dT, dU]) [] == .ok (.record [("t", tInt), ("u", tInt)]) &&
     inst (recOf [dT, dU]) [tStr] == .ok (.record [("t", tStr), ("u", tStr)]) &&
     inst (recOf [dT, dU]) [tStr, .typeLit TBoolean] == .ok (.record [("t", tStr), ("u", .typeLit TBoolean)]) &&
     inst (recOf [dT, gp "U"]) [tStr] == .error "arity_mismatch" &&
     inst (recOf [dT]) [tInt, tInt] == .error "arity_mismatch" &&
     inst (recOf [gparam "T" tInt true tStr true]) [] == .error "constraint_violation" &&
     inst (recOf [gparam "T" tInt true tInt true]) [] == .ok (.record [("t", tInt)]) &&
     -- a default that names its own parameter, or a later one, names nothing
     inst (recOf [gparam "T" .none false pT true]) [] == .error "of_error" &&
     -- the class it builds is named with the default
     (match inst (.schema boxPath 22 "Class/Box" [dT] boxBody 1) [] with
      | .ok c => canon c == "object<Box of [Integer]>{value:Integer}"
      | .error _ => false)) = true := by
  native_decide

/-- NUR471, as the kernel has it. A BOUND THAT NAMES AN EARLIER PARAMETER
    IS THAT PARAMETER'S PLACEHOLDER, NOT ITS ARGUMENT: `[T (U extends
    T)]` instantiated with `[Integer String]` is accepted — `U` is asked
    only what `T`'s own bound asks, and `T` has none. Where `T` is
    bounded, `U` answers to THAT bound: under `[(T extends Integer) (U
    extends T)]`, `[Integer Integer]` passes and `[Integer String]` does
    not. -/
theorem nur471_a_bound_naming_a_parameter_is_not_its_argument :
    (let free := recOf [gp "T", bounded "U" pT]
     let tB := bparam "T" 1 tInt
     let tied := recOf [bounded "T" tInt, bounded "U" tB]
     inst free [tInt, tStr] == .ok (.record [("t", tInt), ("u", tStr)]) &&
     inst free [tInt, .int 5] == .ok (.record [("t", tInt), ("u", .int 5)]) &&
     inst tied [tInt, tInt] == .ok (.record [("t", tInt), ("u", tInt)]) &&
     inst tied [tInt, tStr] == .error "constraint_violation") = true := by
  native_decide

/-- A BOUNDED PARAMETER SITS UNDER ITS BOUND, where the bound is a node —
    a builtin type, a named type, a class: it conforms to all the bound
    conforms to. A bound that is no node — a union written in place, a
    typed container — leaves it under `Type/TypeParam`. And a parameter
    reads as its name wherever it is printed. -/
theorem a_bounded_parameter_sits_under_its_bound :
    (let tB := bparam "T" 1 tInt
     let uB := bparam "U" 2 tB
     conforms tB.typeOf TInteger && conforms tB.typeOf "Scalar/Number" &&
     conforms uB.typeOf tB.typeOf && conforms uB.typeOf TInteger &&
     !conforms pT.typeOf TInteger && conforms pT.typeOf TTypeParam &&
     conforms (bparam "T" 1 (.disjunct [tInt, tStr])).typeOf TTypeParam &&
     Generic.boundNode? (.disjunct [tInt, tStr]) == none &&
     Generic.boundNode? (.typedList tInt []) == none &&
     Generic.boundNode? boxNode == some boxPath &&
     canon tB == "T" && canon uB == "U" && canon pT == "T") = true := by
  native_decide

/-- WHAT A PARAMETER ADMITS, where it is unified — as a typed
    container's child is, element by element. With no bound: anything.
    With a bound that is a node: a VALUE of the bound's type, and a TYPE
    at the bound or under it. With any other bound: what unifies with
    it. The meet is the other side; against itself, itself; `Any` leaves
    it standing.

    `None` has no meet with a parameter, bounded or not: its own rule
    comes first, and takes only `None` and `Any`. -/
theorem what_a_parameter_admits :
    (let tB := bparam "T" 1 tInt
     let tU := bparam "T" 1 (.disjunct [tInt, tStr])
     let tL := bparam "T" 1 (.typedList tInt [])
     -- no bound
     unify pT (.int 5) == some (.int 5) && unify (.str "a") pT == some (.str "a") &&
     unify pT tInt == some tInt && unify pT pT == some pT &&
     unify pT tAny == some pT && unify tAny pT == some pT &&
     unify pT (.typeLit TNone) == none && unify (.typeLit TNone) pT == none &&
     -- a bound that is a node
     unify tB (.int 5) == some (.int 5) && unify (.int 5) tB == some (.int 5) &&
     unify tB (.str "a") == none &&
     unify tB tInt == some tInt && unify tInt tB == some tInt &&
     unify tB tStr == none && unify tB tNum == none &&
     unify tB tB == some tB && unify tAny tB == some tB &&
     unify tB (.typeLit TNone) == none &&
     -- a union of types rules first, and puts the parameter to each alternative
     unify tB (.disjunct [tInt, tStr]) == some tInt &&
     -- a bound that is no node
     unify tU (.int 5) == some (.int 5) && unify tU (.str "a") == some (.str "a") &&
     unify tU tStr == some tStr && unify tU (.bool true) == none &&
     unify tL (.list [.int 1] false) == some (.list [.int 1] false) &&
     unify tL (.int 1) == none &&
     -- element by element
     unify (.typedList tB []) (.list [.int 1, .int 2] false) == some (.list [.int 1, .int 2] false) &&
     unify (.typedList tB []) (.list [.int 1, .str "a"] false) == none &&
     unify (.typedList pT []) (.list [.int 1, .str "a"] false) == some (.list [.int 1, .str "a"] false)) = true := by
  native_decide

/-- NUR473, as the kernel has it. TWO PARAMETERS HAVE A MEET ONE WAY ROUND
    AND NONE THE OTHER: where both sides are parameters only the LEFT
    one's rule is asked. A bounded `T` does not admit the unbounded `U`
    — a type that is not under `T`'s bound — so `T` against `U` has no
    meet; `U`, which admits anything, against `T` is `T`. And of a
    parameter and the one bounded by it, the meet is whichever stands on
    the right. -/
theorem nur473_two_parameters_meet_one_way_round :
    (let tB := bparam "T" 1 tInt
     let pU := param "U" 2
     let uT := bparam "U" 2 tB
     unify tB pU == none && unify pU tB == some tB &&
     unify tB uT == some uT && unify uT tB == some tB &&
     -- two unbounded ones: the right one, either way
     unify pT pU == some pU && unify pU pT == some pT &&
     -- two bounded apart have none
     unify tB (bparam "U" 2 tStr) == none) = true := by
  native_decide

/-! ## A deferred instantiation -/

def tSelf : Value := .typeLit "Type/Self"
/-- `Self of [args]`, and `Box of [args]` deferred. -/
def selfOf (args : List Value) : Value := .instRef tSelf args
def boxRef (args : List Value) : Value := .instRef boxNode args
/-- A NAMED record schema of one parameter, with the given fields. -/
def named (fields : List (String × Value)) : Value := .schema pairPath 21 "Record/G" [gp "T"] (.record fields) 0
def gNode (text : String) : Value := .typeLit (mintedPath pairPath ("G of [" ++ text ++ "]") 21)

/-- AN INSTANTIATION IS DEFERRED where an argument still holds a type
    parameter, or `Self` — at the argument itself, or inside it: the
    answer is a value that holds the schema's node and the arguments. It
    is a value at `Type`, and no type: it unifies with itself and with
    one of the same head and arguments, `Any` leaves it standing, and it
    has no meet with anything else. It has no print of its own (NUR466). -/
theorem an_instantiation_is_deferred :
    (inst box [pT] == .ok (boxRef [pT]) &&
     inst box [tSelf] == .ok (boxRef [tSelf]) &&
     inst box [.disjunct [tInt, pT]] == .ok (boxRef [.disjunct [tInt, pT]]) &&
     inst box [.typedList pT []] == .ok (boxRef [.typedList pT []]) &&
     inst box [selfOf [tInt]] == .ok (boxRef [selfOf [tInt]]) &&
     -- the arity and the bounds are not asked yet
     inst box [pT, pT] == .ok (boxRef [pT, pT]) &&
     -- a schema no program named has the node they all share for its head
     inst (.schema "Type" 9 "" [gp "T"] (.record [("a", pT)]) 0) [pT] == .ok (.instRef (.typeLit "Type") [pT]) &&
     (selfOf [tInt]).typeOf == "Type" && !(selfOf [tInt]).isBareTypeNode && !TypeInstall.isTypeBody (selfOf [tInt]) &&
     coerceBoolean (selfOf [tInt]) &&
     unify (selfOf [tInt]) (selfOf [tInt]) == some (selfOf [tInt]) &&
     unify (selfOf [tInt]) (selfOf [tStr]) == none &&
     unify (selfOf [tInt]) tInt == none && unify (selfOf [tInt]) (.int 5) == none &&
     unify tAny (selfOf [tInt]) == some (selfOf [tInt]) &&
     canon (selfOf [tInt]) == "Type({Self [Integer]})" &&
     canon (selfOf [tInt, .str "a", .list [.int 1] false]) == "Type({Self [Integer 'a' [1]]})" &&
     canon (boxRef [pT]) == "Type({Box [T]})") = true := by
  native_decide

/-- A DEFERRED INSTANTIATION IS MADE WHEN THE SCHEMA IT STANDS IN IS
    INSTANTIATED: its arguments are rewritten first, and then it is the
    instantiation of the schema its head names — the same one a program
    would get by writing it out. The inner schema's arity and bounds are
    asked then, and not before. -/
theorem a_deferred_instantiation_is_made :
    (let w := named [("a", boxRef [pT])]
     inst w [tInt] == .ok (.record [("a", boxOf tInt "Integer")]) &&
     inst w [tStr] == .ok (.record [("a", boxOf tStr "String")]) &&
     -- two of the same are one
     inst (named [("a", boxRef [pT]), ("b", boxRef [pT])]) [tInt]
       == .ok (.record [("a", boxOf tInt "Integer"), ("b", boxOf tInt "Integer")]) &&
     -- nested: the argument of one is another
     inst (named [("a", boxRef [boxRef [pT]])]) [tInt]
       == .ok (.record [("a", boxOf (boxOf tInt "Integer") "Box of [Integer]")]) &&
     -- the inner schema's arity, and its bound
     inst (named [("a", .instRef (.named pairPath pair) [pT])]) [tInt] == .error "arity_mismatch" &&
     inst (named [("a", .instRef (.named boxPath (.schema boxPath 22 "Class/Box" [bounded "T" tInt] boxBody 1)) [pT])]) [tStr]
       == .error "constraint_violation" &&
     -- a head that names no schema
     inst (named [("a", .instRef tInt [pT])]) [tInt] == .error "of_error") = true := by
  native_decide

/-- A SCHEMA MAY NAME ITSELF. An instantiation is remembered — as its
    bare NODE — before its body is built, so inside it `Self of [T]`, and
    `Self` bare, are that node: the node reads as the instantiation's
    name, and an instance of a class instantiation sits at it. `Self of
    [...]` with OTHER arguments is another instantiation of the same
    schema, made inside this one — which names itself in turn. It is held
    to the schema's arity and bounds when it is made. Outside any
    instantiation `Self` is only itself. -/
theorem a_schema_names_itself :
    (inst (named [("v", pT), ("next", selfOf [pT])]) [tInt] == .ok (.record [("v", tInt), ("next", gNode "Integer")]) &&
     inst (named [("next", tSelf)]) [tInt] == .ok (.record [("next", gNode "Integer")]) &&
     inst (named [("next", .word { name := "Self" })]) [tInt] == .ok (.record [("next", gNode "Integer")]) &&
     canon (gNode "Integer") == "G of [Integer]" &&
     -- other arguments: another instantiation, inside
     inst (named [("v", pT), ("other", selfOf [tStr])]) [tInt]
       == .ok (.record [("v", tInt), ("other", .record [("v", tStr), ("other", gNode "String")])]) &&
     inst (named [("v", pT), ("other", selfOf [tStr])]) [tStr] == .ok (.record [("v", tStr), ("other", gNode "String")]) &&
     -- the arity, when it is made
     inst (named [("next", selfOf [pT, pT])]) [tInt] == .error "arity_mismatch" &&
     inst (named [("next", selfOf [])]) [tInt] == .error "arity_mismatch" &&
     -- a class: the field's type is the node its own instances sit at
     (match inst (.schema boxPath 22 "Class/Box" [gp "T"]
                    (.classType (mintedPath "Ideal/Class" "" 6) 31 "" "Class" [("value", pT), ("next", selfOf [pT])]) 1) [tInt] with
      | .ok c => canon c == "object<Box of [Integer]>{value:Integer next:Box of [Integer]}" && conforms anInt.typeOf c.typeOf
      | .error _ => false) &&
     -- a default is read with no instantiation in hand
     inst (recOf [gparam "T" .none false (selfOf [tInt]) true]) [] == .error "of_error" &&
     inst (recOf [gparam "T" .none false tSelf true]) [] == .ok (.record [("t", tSelf)])) = true := by
  native_decide

/-- NUR475, as the kernel has it. A SCHEMA NO PROGRAM NAMED CANNOT BE
    FOUND AGAIN from its instantiation's node — which sits under `Type`,
    where every such schema sits. Inside one, `Self of [...]` is the
    instantiation being built WHATEVER the arguments: they are not read,
    and not counted. And a deferred instantiation OF one names nothing
    that can be made. -/
theorem nur475_an_unnamed_schema_is_not_found_again :
    (let anon (fields : List (String × Value)) : Value := .schema "Type" 9 "" [gp "T"] (.record fields) 0
     let node : Value := .typeLit (mintedPath "Type" "Type of [Integer]" 9)
     inst (anon [("v", pT), ("b", selfOf [pT])]) [tInt] == .ok (.record [("v", tInt), ("b", node)]) &&
     inst (anon [("v", pT), ("b", selfOf [tStr])]) [tInt] == .ok (.record [("v", tInt), ("b", node)]) &&
     inst (anon [("v", pT), ("b", selfOf [pT, pT, pT])]) [tInt] == .ok (.record [("v", tInt), ("b", node)]) &&
     canon node == "Type of [Integer]" &&
     -- (a named one reads them)
     inst (named [("v", pT), ("b", selfOf [pT, pT, pT])]) [tInt] == .error "arity_mismatch" &&
     -- a deferred instantiation of an unnamed schema
     inst (named [("a", .instRef (.typeLit "Type") [pT])]) [tInt] == .error "of_error") = true := by
  native_decide

/-- NUR474, as the kernel has it — and here only as far as it can be
    stated: A SCHEMA WHOSE BODY INSTANTIATES ITSELF WITH A GROWING
    ARGUMENT has no end. `Self of [[:T]]` asks for `G of [[:Integer]]`,
    which asks for `G of [[:[:Integer]]]`, and so on. The kernel bounds
    the descent only by the value bound (NUR535), and refuses with this
    error about a minute and a half on. The model has a bound of its own
    on the descent, and refuses at once. -/
theorem nur474_a_growing_instantiation_does_not_end :
    (inst (named [("v", pT), ("other", selfOf [.typedList pT []])]) [tInt] == .error "evaluation_limit") = true := by
  native_decide

/-! ## Inference -/

/-- A map, as a program hands one to `make`. -/
def m (entries : List (String × Value)) : Value := .map entries false
def bindings (schema src : Value) : List (String × Value) :=
  match schema with
  | .schema _ _ _ params body _ => Generic.inferBindings params body src
  | _ => []
def made (schema src : Value) : Except String Value :=
  match Generic.make Oracle.silent fixtureDefs schema src with
  | .ok (v, _) => .ok v
  | .error e => .error e.code
/-- `Lst` — a class schema with a typed list of its parameter — and `Two`,
    a record schema with its one parameter at two fields. -/
def lstS : Value := .schema boxPath 22 "Class/Lst" [gp "T"]
  (.classType (mintedPath "Ideal/Class" "" 6) 31 "" "Class" [("items", .typedList pT [])]) 1
def twoS : Value := .schema pairPath 21 "Record/Two" [gp "T"] (.record [("a", pT), ("b", pT)]) 0

/-- A SCHEMA'S ARGUMENTS ARE INFERRED FROM A MAP: each field whose type is
    a parameter is evidence of its value's type — the node the value sits
    at — and a typed container of a parameter of its elements' types; a
    typed container handed as the value gives its child. A field the map
    leaves out, and a field the schema does not have, give none. -/
theorem arguments_are_inferred_from_a_map :
    (bindings box (m [("value", .int 42)]) == [("T", tInt)] &&
     bindings box (m [("value", .bool true)]) == [("T", .typeLit TBoolean)] &&
     bindings box (m [("value", .list [.int 1] false)]) == [("T", .typeLit TList)] &&
     bindings box (m [("value", anInt)]) == [("T", .typeLit anInt.typeOf)] &&
     bindings pair (m [("fst", .int 1), ("snd", .bool true)]) == [("A", tInt), ("B", .typeLit TBoolean)] &&
     bindings pair (m [("snd", .bool true)]) == [("B", .typeLit TBoolean)] &&
     bindings box (m []) == [] && bindings box (m [("other", .int 1)]) == [] &&
     -- a typed container of the parameter
     bindings lstS (m [("items", .list [.int 1, .int 2] false)]) == [("T", tInt)] &&
     bindings lstS (m [("items", .typedList tStr [.str "a"])]) == [("T", tStr)] &&
     bindings lstS (m [("items", .list [] false)]) == [] &&
     bindings lstS (m [("items", .int 5)]) == []) = true := by
  native_decide

/-- EVIDENCE FROM SEVERAL PLACES IS A UNION: one parameter at two fields,
    or at a field and a container, is the union of what each says — in a
    union's own order — and the same type from both is that type. Nothing
    is refused for disagreeing: the value is taken. -/
theorem evidence_from_several_places_is_a_union :
    (bindings twoS (m [("a", .int 1), ("b", .int 2)]) == [("T", tInt)] &&
     bindings twoS (m [("a", .int 1), ("b", .bool true)]) == [("T", .disjunct [.typeLit TBoolean, tInt])] &&
     bindings twoS (m [("a", .bool true), ("b", .int 1)]) == [("T", .disjunct [.typeLit TBoolean, tInt])] &&
     bindings lstS (m [("items", .list [.int 1, .bool true, .int 2] false)])
       == [("T", .disjunct [.typeLit TBoolean, tInt])] &&
     made twoS (m [("a", .int 1), ("b", .bool true)]) == .ok (m [("a", .int 1), ("b", .bool true)]) &&
     made twoS (m [("a", .int 1), ("b", .int 2)]) == .ok (m [("a", .int 1), ("b", .int 2)])) = true := by
  native_decide

/-- A SCHEMA WHERE A TYPE IS WANTED IS INSTANTIATED FOR THE VALUE: its
    arguments inferred, the schema instantiated with them, and the
    instantiation then taking `make`'s ordinary path — the instance is of
    that instantiation, and a member of the schema. A parameter with no
    evidence is refused: nothing is taken to be `Any`. One with a DEFAULT
    and no evidence ends the list there, unless a later parameter has
    evidence. An inferred argument is held to its parameter's bound. -/
theorem a_schema_is_instantiated_for_a_value :
    (let dflt (params : List Value) : Value := .schema pairPath 21 "Record/D" params (.record [("a", pT), ("b", pB)]) 0
     let dT : Value := gparam "T" .none false tStr true
     (match Generic.make Oracle.silent fixtureDefs box (m [("value", .int 42)]) with
      | .ok (v, _) => canon v == "Box of [Integer]{value:42}" && (unify boxNode v).isSome && (unify (boxOf tInt "Integer") v).isSome
      | .error _ => false) &&
     -- the operands change places, as for any type that is a node
     (match Generic.make Oracle.silent fixtureDefs (m [("value", .int 42)]) boxNode with
      | .ok (v, _) => canon v == "Box of [Integer]{value:42}"
      | .error _ => false) &&
     -- NUR478, as the kernel has it: a schema met as ITSELF is a target
     -- only where it is written first
     made box (m [("value", .int 42)]) != .error "make_error" &&
     ((Generic.make Oracle.silent fixtureDefs (m [("value", .int 42)]) box).toOption.map (·.1)) == none &&
     !Make.isTypeLike box && Make.isTypeLike boxNode &&
     made pair (m [("fst", .int 1), ("snd", .bool true)]) == .ok (m [("fst", .int 1), ("snd", .bool true)]) &&
     made box (m []) == .error "unbound_param" &&
     made box (m [("other", .int 1)]) == .error "unbound_param" &&
     made pair (m [("fst", .int 1)]) == .error "unbound_param" &&
     -- a default: it yields to evidence, fills where there is none, and is refused before a later one's evidence
     made (dflt [gp "T", gparam "B" .none false tStr true]) (m [("a", .int 1), ("b", .int 5)])
       == .ok (m [("a", .int 1), ("b", .int 5)]) &&
     made (dflt [dT, gp "B"]) (m [("b", .int 1)]) == .error "unbound_param" &&
     made (dflt [dT, gp "B"]) (m [("a", .int 1)]) == .error "unbound_param" &&
     (Generic.inferredArgs [dT, gparam "B" .none false tInt true] []).toOption == some [] &&
     -- the bound
     made (.schema boxPath 22 "Class/Box" [bounded "T" tInt] boxBody 1) (m [("value", .bool true)])
       == .error "constraint_violation") = true := by
  native_decide

/-- NUR476, as the kernel has it. THE EVIDENCE IS THE NODE THE VALUE SITS
    AT. A String sits at `ProperString` — the empty one at `EmptyString` —
    so `make Box {value:"a"}` is a `Box of [ProperString]`: no member of
    `Box of [String]`, and of another type than the Box of the empty
    String. And a bare TYPE handed as the value is evidence of the node
    ABOVE it: `Integer` infers `Number`. -/
theorem nur476_the_evidence_is_the_node_a_value_sits_at :
    (bindings box (m [("value", .str "a")]) == [("T", .typeLit "Scalar/String/ProperString")] &&
     bindings box (m [("value", .str "")]) == [("T", .typeLit "Scalar/String/EmptyString")] &&
     bindings box (m [("value", tInt)]) == [("T", tNum)] &&
     bindings box (m [("value", .none)]) == [("T", .typeLit TNone)] &&
     bindings lstS (m [("items", .list [.str "a", .str ""] false)])
       == [("T", .disjunct [.typeLit "Scalar/String/EmptyString", .typeLit "Scalar/String/ProperString"])] &&
     (match Generic.make Oracle.silent fixtureDefs box (m [("value", .str "a")]) with
      | .ok (v, _) =>
        canon v == "Box of [ProperString]{value:'a'}" &&
        (unify (boxOf tStr "String") v).isNone && (unify boxNode v).isSome
      | .error _ => false) &&
     (match Generic.make Oracle.silent fixtureDefs box (m [("value", tInt)]) with
      | .ok (v, _) => canon v == "Box of [Number]{value:Integer}"
      | .error _ => false)) = true := by
  native_decide

/-- NUR477, as the kernel has it. ONLY A MAP GIVES EVIDENCE. A list of
    values — which `make` takes for a record, in the fields' order, once
    the instantiation is written out — gives none; and neither does an
    INSTANCE of the schema's own instantiation, which is a member of the
    schema and is refused where the schema is the type it is bound
    under. -/
theorem nur477_only_a_map_gives_evidence :
    (bindings pair (.list [.int 1, .str "x"] false) == [] &&
     made pair (.list [.int 1, .str "x"] false) == .error "unbound_param" &&
     (match inst pair [tInt, tStr] with
      | .ok r => (Generic.make Oracle.silent fixtureDefs r (.list [.int 1, .str "x"] false)).toOption.map (·.1)
                   == some (m [("fst", .int 1), ("snd", .str "x")])
      | .error _ => false) &&
     bindings box anInt == [] && bindings box (.int 5) == [] &&
     (unify boxNode anInt).isSome &&
     ((Generic.inferAndInstantiate Oracle.silent fixtureDefs box anInt).toOption.map (·.1)) == none) = true := by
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
       (Generic.instantiate Oracle.silent d s args).toOption
     let anon (field : String) (i : Nat) : Value := .schema "Type" i "" [gp "T"] (.record [(field, pT)]) 0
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
        (made d (.schema boxPath 22 "Record/Other" [gp "A", gp "B"] (.record [("x", pA)]) 0) [tInt, tStr]).map (·.1))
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

/-- A `gen` entry in parentheses: the parameter's name, then its spec. -/
def entry (name : String) (rest : List Value) : Value := .parenExpr (w name :: rest)
def genOf (entries : List Value) : List Value := [w "genq", quot entries]
def typeqOf (name : String) (entries : List Value) (fields : List (String × String)) : List Value :=
  [.endMark, w "typeq", w name, .openParen] ++ genOf entries
    ++ [w "recq", quot (fields.map fun (k, t) => Value.map [(k, w t)] false), .closeParen, .endMark]

/-- BOUNDS AND DEFAULTS THROUGH THE MACHINE: an entry in parentheses is
    RUN, its parameter's name already bound — so it reads `T extends C`
    as written, and may name the parameters before it. `(T)` is the bare
    parameter. An entry that does not begin with a parameter's name, or
    leaves something that is no spec, is refused; so is a bound that is
    no type; and `extends` with no parameter on its left matches no
    signature. -/
theorem bounds_and_defaults_through_the_machine :
    (let tInt' : Value := .typeLit TInteger
     let tStr' : Value := .typeLit TString
     let ext := entry "T" [w "extendsq", tInt']
     let dfl := entry "T" [w "defaultq", tInt']
     let both := entry "T" [w "extendsq", tInt', w "defaultq", tInt']
     out (genOf [ext] ++ [w "recq", quot [.map [("a", w "T")] false]])
       == "Type(&{ [{T Integer true  false {0 0 } T}] record{a:T} 0 Type})" &&
     out (genOf [both] ++ [w "recq", quot [.map [("a", w "T")] false]])
       == "Type(&{ [{T Integer true Integer true {0 0 } T}] record{a:T} 0 Type})" &&
     out (genOf [entry "T" []] ++ [w "recq", quot [.map [("a", w "T")] false]])
       == "Type(&{ [{T  false  false {0 0 } T}] record{a:T} 0 Type})" &&
     out (typeqOf "B" [ext] [("a", "T")] ++ [w "ofq", w "B", quot [tInt']]) == "record{a:Integer}" &&
     out (typeqOf "B" [ext] [("a", "T")] ++ [w "ofq", w "B", quot [tStr']]) == "ERROR:constraint_violation" &&
     out (typeqOf "B" [ext] [("a", "T")] ++ [w "ofq", w "B", quot []]) == "ERROR:arity_mismatch" &&
     out (typeqOf "B" [dfl] [("a", "T")] ++ [w "ofq", w "B", quot []]) == "record{a:Integer}" &&
     out (typeqOf "B" [dfl, entry "U" [w "defaultq", w "T"]] [("a", "T"), ("b", "U")] ++ [w "ofq", w "B", quot [tStr']])
       == "record{a:String b:String}" &&
     -- a later parameter bounded by an earlier one (NUR471)
     out (typeqOf "B" [ext, entry "U" [w "extendsq", w "T"]] [("a", "T"), ("b", "U")]
            ++ [w "ofq", w "B", quot [tInt', tStr']]) == "ERROR:constraint_violation" &&
     out (typeqOf "B" [w "T", entry "U" [w "extendsq", w "T"]] [("a", "T"), ("b", "U")]
            ++ [w "ofq", w "B", quot [tInt', tStr']]) == "record{a:Integer b:String}" &&
     -- what an entry may not be
     out (genOf [.parenExpr []] ++ [w "recq", quot [.map [("a", tInt')] false]]) == "ERROR:gen_error" &&
     out (genOf [.parenExpr [.int 5]] ++ [w "recq", quot [.map [("a", tInt')] false]]) == "ERROR:gen_error" &&
     out (genOf [entry "T" [.int 5]] ++ [w "recq", quot [.map [("a", tInt')] false]]) == "ERROR:gen_error" &&
     out (genOf [entry "T" [w "extendsq", .int 5]] ++ [w "recq", quot [.map [("a", tInt')] false]]) == "ERROR:extends_error" &&
     out [tInt', w "extendsq", tInt'] == "ERROR:signature_error" &&
     -- a spec is a value while its parameter is bound
     out (genOf [w "T"] ++ [w "T", w "extendsq", tInt', .endMark, w "recq", quot [.map [("a", w "T")] false]])
       == "GenParam({T Integer true  false {0 0 } <nil>}) Type(&{ [{T  false  false {0 0 } T}] record{a:T} 0 Type})") = true := by
  native_decide

/-- A CLASS AS A TYPE ARGUMENT stands in the instantiation as its bare
    NODE — what its name evaluates to. `make` puts a field whose type is
    a bare class node to its rule for a bare type: an instance of the
    class is taken as it is, and anything else goes to the scalar
    conversion, which has none for a class. -/
theorem a_class_as_a_type_argument :
    (let defs : List Value :=
       [.endMark, w "typeq", w "Cl", .openParen, w "classq", .map [("a", .int 1)] false, .closeParen, .endMark,
        w "def", w "cv", .openParen, w "makeq", w "Cl", .map [] false, .closeParen, .endMark]
         ++ typeqOf "G" [w "T"] [("f", "T")]
     let made (field : Value) : List Value :=
       [w "makeq", .openParen, w "ofq", w "G", quot [w "Cl"], .closeParen, field]
     out (defs ++ [w "ofq", w "G", quot [w "Cl"]]) == "record{f:Cl}" &&
     out (defs ++ made (.map [("f", w "cv")] true)) == "{f:Class/Cl{a:1}}" &&
     out (defs ++ made (.map [("f", .str "y")] false)) == "ERROR:unsupported" &&
     out (defs ++ made (.map [("f", .map [] false)] false)) == "ERROR:unsupported") = true := by
  native_decide

/-! ## A schema of a function shape -/

/-- `genq [params] fnsig [[ins] [outs] ...]`, each a list of names. -/
def genShape (params : List String) (pairs : List (List String × List String)) : List Value :=
  [w "genq", quot (params.map w), w "fnsig",
   quot (pairs.foldr (fun (ins, outs) acc => quot (ins.map w) :: quot (outs.map w) :: acc) [])]
def typeqShape (name : String) (params : List String) (pairs : List (List String × List String)) : List Value :=
  [.endMark, w "typeq", w name, .openParen] ++ genShape params pairs ++ [.closeParen, .endMark]
/-- `def idf fn [[n:Integer] [Integer] [n]]`. -/
def defIdf : List Value :=
  [.endMark, w "def", w "idf", .openParen, w "fn",
   quot [quot [w "n:Integer"], quot [w "Integer"], quot [w "n"]], .closeParen, .endMark]
def ofF (args : List Value) : List Value := [.openParen, w "ofq", w "F", quot args, .closeParen]
/-- `idf/v`: the function, as a value. -/
def idfV : Value := .word { name := "idf", forceVal := true }

/-- A SCHEMA MAY BE OF A FUNCTION SHAPE: `fnsig` takes the type parameters
    a `gen` left pending, as a record's and a class's constructors do. A
    name bound to one is a node under `FunctionSignature`. Instantiated,
    each slot typed by a parameter, and each return, is typed by the
    argument — in every signature of the shape — and `Self` in a slot is
    the instantiation's node. The instantiation is the function shape, a
    structural type. The arity is the schema's. -/
theorem a_schema_of_a_function_shape :
    (let tInt' : Value := .typeLit TInteger
     let tStr' : Value := .typeLit TString
     out (genShape ["T"] [(["T"], ["T"])])
       == "Type(&{ [{T  false  false {0 0 } T}] FunctionSignature({[{[{ T <nil> false false}] [T]}]}) 2 Type})" &&
     out (typeqShape "F" ["T"] [(["T"], ["T"])] ++ [w "makeq", w "String", .openParen, w "refineq", w "F", .closeParen])
       == "'schema<FunctionSignature/F>[T]'" &&
     out (typeqShape "F" ["T"] [(["T"], ["T"])] ++ [w "ofq", w "F", quot [tInt']])
       == "FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})" &&
     out (typeqShape "F" ["T", "U"] [(["T"], ["U"])] ++ [w "ofq", w "F", quot [tInt', tStr']])
       == "FunctionSignature({[{[{ Integer <nil> false false}] [String]}]})" &&
     out (typeqShape "F" ["T"] [(["x:T"], ["T"])] ++ [w "ofq", w "F", quot [tInt']])
       == "FunctionSignature({[{[{x Integer <nil> false false}] [Integer]}]})" &&
     out (typeqShape "F" ["T"] [(["T"], ["T"]), (["String"], ["T"])] ++ [w "ofq", w "F", quot [tInt']])
       == "FunctionSignature({[{[{ Integer <nil> false false}] [Integer]} {[{ String <nil> false false}] [Integer]}]})" &&
     out (typeqShape "F" ["T"] [(["Self"], ["T"])] ++ [w "ofq", w "F", quot [tInt']])
       == "FunctionSignature({[{[{ F of [Integer] <nil> false false}] [Integer]}]})" &&
     out (typeqShape "F" ["T"] [(["T"], ["T"])] ++ [w "ofq", w "F", quot []]) == "ERROR:arity_mismatch" &&
     -- a shape that cannot be read: an input list with no output list
     out [w "genq", quot [w "T"], w "fnsig", quot [quot [w "T"]]] == "ERROR:fnsig_invalid_spec") = true := by
  native_decide

/-- A FUNCTION IS A MEMBER OF THE INSTANTIATION IT SATISFIES — the
    instantiation is a function shape like any other — and of no other
    instantiation. NUR484, as the kernel has it: the schema's BARE NAME
    admits nothing — no function, and none of its own instantiations —
    because an instantiation of a function-shape schema is a structural
    type, at no node under the schema's; where a class schema's bare name
    admits an instance of any instantiation. -/
theorem nur484_a_shape_schemas_bare_name_admits_nothing :
    (let tInt' : Value := .typeLit TInteger
     let f := typeqShape "F" ["T"] [(["T"], ["T"])] ++ defIdf
     out (f ++ [w "unifyq"] ++ ofF [tInt'] ++ [idfV]) == "true" &&
     out (f ++ [w "unifyq"] ++ ofF [.typeLit TString] ++ [idfV]) == "false" &&
     out (f ++ [w "unifyq", w "F", idfV]) == "false" &&
     out (f ++ [w "unifyq", w "F"] ++ ofF [tInt']) == "false" &&
     -- a class schema
     out (typeqBox ++ [w "unifyq", w "Box", .openParen, w "makeq"] ++ ofBox "Integer"
            ++ [.map [("value", .int 1)] false, .closeParen]) == "true") = true := by
  native_decide

/-- NUR483, as the kernel has it. A FUNCTION SHAPE'S SLOT TAKES ONLY AN
    ARGUMENT WITH A NODE — a builtin, a named type, a newtype, a class:
    a slot's type is a node. A value, a union written in place and a
    typed container — each an argument a record schema takes — are
    refused, in a slot and in a return alike. -/
theorem nur483_a_slot_takes_an_argument_with_a_node :
    ((Generic.slotOf (.typeLit TInteger)).toOption == some (TInteger, none) &&
     (Generic.slotOf (.newtype (mintedPath TInteger "Pos" 7))).toOption == some (mintedPath TInteger "Pos" 7, none) &&
     (Generic.slotOf boxNode).toOption == some (boxPath, some boxNode) &&
     (Generic.slotOf (.int 5)).toOption == none &&
     (Generic.slotOf (.disjunct [.typeLit TInteger, .typeLit TString])).toOption == none &&
     (Generic.slotOf (.typedList (.typeLit TInteger) [])).toOption == none &&
     (let f := typeqShape "F" ["T"] [(["T"], ["T"])]
      out (f ++ [w "ofq", w "F", quot [.int 5]]) == "ERROR:of_error" &&
      out (f ++ [w "ofq", w "F", quot [.disjunct [.typeLit TInteger, .typeLit TString]]]) == "ERROR:of_error" &&
      out (typeqShape "F" ["T"] [(["Integer"], ["T"])] ++ [w "ofq", w "F", quot [.int 5]]) == "ERROR:of_error") &&
     -- a record schema takes the value
     out (typeqOf "R" [w "T"] [("a", "T")] ++ [w "ofq", w "R", quot [.int 5]]) == "record{a:5}") = true := by
  native_decide

/-- A SLOT'S NODE IS A PLACEHOLDER BY WHAT IT IS — not by where it sits,
    and not by its name. A BOUNDED parameter sits under its bound, and is
    rewritten in a return as any parameter is. A type a program put under
    `TypeParam` is no parameter: a slot typed by it is left, and a shape
    that returns it holds none — so an instantiation it is an argument of
    is not deferred. And a parameter NAMED as a builtin's path is not
    that builtin: slots typed `Integer` stay `Integer`. -/
theorem a_slots_node_is_a_placeholder_by_what_it_is :
    (let tInt' : Value := .typeLit TInteger
     let tStr' : Value := .typeLit TString
     let zz : List Value := [.endMark, w "typeq", w "Zz", .openParen, w "refineq", w "TypeParam", .closeParen, .endMark]
     let shape (ins outs : List Value) : List Value := [w "fnsig", quot [quot ins, quot outs]]
     -- a bounded parameter in a return
     out ([.endMark, w "typeq", w "F", .openParen, w "genq", quot [entry "T" [w "extendsq", tInt']]]
            ++ shape [tInt'] [w "T"] ++ [.closeParen, .endMark, w "ofq", w "F", quot [tInt']])
       == "FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})" &&
     -- a type under `TypeParam`
     out (zz ++ typeqShape "F" ["T"] [(["Zz"], ["T"])] ++ [w "ofq", w "F", quot [tInt']])
       == "FunctionSignature({[{[{ Zz <nil> false false}] [Integer]}]})" &&
     out (zz ++ typeqOf "R" [w "A"] [("value", "A")]
            ++ [w "ofq", w "R", .list ([.openParen] ++ shape [] [w "Zz"] ++ [.closeParen]) true])
       == "record{value:FunctionSignature({[{[] [Zz]}]})}" &&
     -- a parameter named as a builtin's path
     out (typeqShape "F" ["Scalar/Number/Integer"] [(["Integer"], ["Integer"])] ++ [w "ofq", w "F", quot [tStr']])
       == "FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})" &&
     out (typeqShape "F" ["Scalar/Number/Integer", "T"] [(["Integer"], ["T"])]
            ++ [w "ofq", w "F", quot [tStr', .typeLit TBoolean]])
       == "FunctionSignature({[{[{ Integer <nil> false false}] [Boolean]}]})" &&
     -- the registry: a node is a placeholder where `gen` minted it as one
     (let d := Defs.registerParam fixtureDefs "x" "T"
      d.paramName? "x" == some "T" && d.paramName? TInteger == none)) = true := by
  native_decide

/-! ## A bound that holds its own parameter -/

/-- `T extends [:T]`, as the kernel holds it: ONE parameter, whose bound
    was written with the parameter in it before the bound was attached. -/
def fPath : TypeId := mintedPath TTypeParam "T" 1
def fBound : Value := .typedList (param "T" 1) []
def fParam : Value := .named fPath (.typeParam "T" fBound true)
/-- A record schema of that one parameter. -/
def fSchema : Value :=
  .schema pairPath 21 "Record/G" [.genParam "T" fBound true .none false fPath] (.record [("a", param "T" 1)]) 0

/-- A BOUND MAY HOLD ITS OWN PARAMETER (an F-bound). The parameter met
    inside the bound is the parameter whose bound it is, and admits what
    that one does — the question asked again, one level in. So
    `T extends [:T]` is the lists of what `T` admits: the empty list, a
    list of such lists to any depth, and nothing that holds a member
    that is no list. The two references — the one that carries the
    bound, and the one inside it — are one parameter. -/
theorem a_bound_may_hold_its_own_parameter :
    (let l (xs : List Value) : Value := .list xs false
     let deep := l [l [], l [l [], l [l []]]]
     unify fParam (l []) == some (l []) &&
     unify fParam (l [l []]) == some (l [l []]) &&
     unify fParam deep == some deep &&
     unify fParam (l [.int 1]) == none &&
     unify fParam (l [l [], .int 1]) == none &&
     unify fParam (l [l [.int 1]]) == none &&
     unify fParam (.int 5) == none &&
     -- one parameter, whichever reference is asked
     unify fParam (param "T" 1) == some fParam &&
     -- a union inside the container: a number, or a list of such
     (let u : Value := .named fPath (.typeParam "T" (.typedList (.disjunct [param "T" 1, tInt]) []) true)
      unify u (l [.int 1, l [l [.int 1]]]) == some (l [.int 1, l [l [.int 1]]]) &&
      unify u (l [.str "x"]) == none)) = true := by
  native_decide

/-- AND IT IS CHECKED AT INSTANTIATION AS ANY BOUND IS: the argument is
    put to the bound, with the parameter inside it known for the
    parameter it is. `List` meets the typed list; a list of lists is a
    list of what `T` admits; a list of Integers is not, `Integer` being
    no list. Through the machine the same, and from a value at `make`
    and at a generic function's slot. -/
theorem an_f_bound_is_checked_at_instantiation :
    (let tList : Value := .typeLit TList
     let b := [Value.endMark, w "typeq", w "B", .openParen, w "genq", quot [entry "T" [w "extendsq", .typedList (w "T") []]],
               w "recq", quot [.map [("a", w "T")] false], .closeParen, .endMark]
     let f := [Value.endMark, w "def", w "f", .openParen, w "genq", quot [entry "T" [w "extendsq", .typedList (w "T") []]],
               w "fn", quot [quot [w "x:T"], quot [.typeLit TAny], quot [w "T"]], .closeParen, .endMark]
     (inst fSchema [tList]).toOption.isSome &&
     (inst fSchema [.typedList tList []]).toOption.isSome &&
     (inst fSchema [.typedList (.typedList tList []) []]).toOption.isSome &&
     inst fSchema [tInt] == .error "constraint_violation" &&
     inst fSchema [.typedList tInt []] == .error "constraint_violation" &&
     out (b ++ [w "ofq", w "B", quot [tList]]) == "record{a:List}" &&
     out (b ++ [w "ofq", w "B", quot [.typedList tInt []]]) == "ERROR:constraint_violation" &&
     out (b ++ [w "makeq", w "B", .map [("a", .list [] false)] false]) == "{a:[]}" &&
     out (b ++ [w "makeq", w "B", .map [("a", .int 5)] false]) == "ERROR:constraint_violation" &&
     out (f ++ [w "f", .list [.list [] false] false]) == "List" &&
     out (f ++ [w "f", .list [.int 1] false]) == "ERROR:signature_error") = true := by
  native_decide

/-- A BOUND THAT COMES BACK TO ITS OWN PARAMETER IS REFUSED WHERE IT IS
    DECLARED (`bound_cycle`). One that REACHES the parameter with no
    container in between — the parameter itself, a union with it among
    the alternatives, a complement of it, a named type whose content is
    one of these, another parameter whose own bound is, to any depth of
    them — is a question with no end: asking the bound asks the
    parameter, which asks the bound. One whose node is UNDER the
    parameter — a newtype of it — would make the parameter its own
    ancestor. The kernel answered the first by overflowing its stack and
    the second by never answering (NUR498, resolved); `gen` refuses both
    before the bound is attached. A typed container in between ends the
    reach, and so does a newtype among a union's alternatives: a newtype
    is asked by its tag alone. -/
theorem a_bound_that_comes_back_to_its_parameter_is_refused :
    (let t := param "T" 1
     let u (bound : Value) : Value := .named (mintedPath TTypeParam "U" 2) (.typeParam "U" bound true)
     let under : Value := .newtype (mintedPath fPath "" 3)
     let gen (bound : Value) := [Value.endMark, w "typeq", w "B", .openParen, w "genq", quot [entry "T" [w "extendsq", bound]],
               w "recq", quot [.map [("a", w "T")] false], .closeParen, .endMark, w "B"]
     -- the reach
     Generic.reachesUnguarded fPath t &&
     Generic.reachesUnguarded fPath (.disjunct [t, tInt]) &&
     Generic.reachesUnguarded fPath (.enumOf [tInt, t]) &&
     Generic.reachesUnguarded fPath (.negation t) &&
     Generic.reachesUnguarded fPath (.disjunct [tInt, .negation (.disjunct [tStr, t])]) &&
     Generic.reachesUnguarded fPath (.named pairPath (.disjunct [t, tInt])) &&
     Generic.reachesUnguarded fPath (u t) &&
     Generic.reachesUnguarded fPath (u (.disjunct [t, tInt])) &&
     Generic.reachesUnguarded fPath (.disjunct [tStr, u (.negation t)]) &&
     -- and what ends it
     !Generic.reachesUnguarded fPath (.typedList t []) &&
     !Generic.reachesUnguarded fPath (.typedList (.disjunct [t, tInt]) []) &&
     !Generic.reachesUnguarded fPath (.disjunct [tInt, tStr]) &&
     !Generic.reachesUnguarded fPath (param "U" 2) &&
     !Generic.reachesUnguarded fPath (u (.typedList t [])) &&
     !Generic.reachesUnguarded fPath (.named pairPath (.record [("a", t)])) &&
     !Generic.reachesUnguarded fPath (.disjunct [under, tInt]) &&
     -- a bound under the parameter
     Generic.boundUnder fPath under &&
     Generic.boundUnder fPath (.newtype (mintedPath (mintedPath fPath "" 3) "" 4)) &&
     !Generic.boundUnder fPath tInt &&
     !Generic.boundUnder fPath (param "U" 2) &&
     !Generic.boundUnder fPath (.disjunct [under, tInt]) &&
     !Generic.boundUnder fPath (.typedList t []) &&
     -- through the machine
     out (gen (w "T")) == "ERROR:bound_cycle" &&
     out (gen (.disjunct [w "T", tInt])) == "ERROR:bound_cycle" &&
     out (gen (.typedList (w "T") [])) == "B") = true := by
  native_decide

end Boru.Core.GenericT
