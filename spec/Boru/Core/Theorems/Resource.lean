/-
  Boru.Core.Theorems.Resource — a resource type and its instances.

  `Resource` and `Entity` are two of the kernel's own nodes, `Entity`
  under `Resource`: the flat object types a host's SDK builds on. To the
  lattice they are types like any other. What makes them more is a
  SCHEMA — a list of fields — that a registry binds for each under a
  hidden key, so that the bare name still evaluates to the type: `make`,
  and the typed bind, recover the schema from the bindings by the node's
  name, and build a FLAT INSTANCE exactly as they do of a class — from a
  map, every field made to its type, with an identity of its own.

  So a resource type is held as a class's content is, and its instance
  as a class's instance is (`Value.classType`, `Value.obj`); nothing in
  the rules below is new but the lookup.

  This file states: where the schema is, and what has none; what `make`
  builds and refuses; that an instance is itself alone to exact equality
  and to the unifier, and its type and fields to deep equality; what it
  meets; the typed bind; that an argument at a typed-container slot is
  its meet with the slot; and that an instance written as a declaration
  constrains nothing.

  One thing the kernel does that the rule does not say is stated here as
  the kernel has it, and marked: NUR515 (a Resource meets `Entity`, the
  type under its own, and a typed container of `Entity` turns the
  Resource it is handed into an Entity).

  Discharged by `native_decide` over the stated domains: `make` and the
  unifier directly, and the machine over the corpus fixture, whose
  bindings hold the two schemas as the base layer installs them.
-/
import Boru.Core.Theorems.Class
import Boru.Core.Theorems.Equal

namespace Boru.Core.ResourceThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.Equal
open Boru.Core.Record (mk)
open Boru.Corespec (fixtureDefs)

def TResource : TypeId := "Ideal/Resource"
def TEntity : TypeId := "Ideal/Resource/Entity"
def m (entries : List (String × Value)) : Value := .map entries false
def kindOnly : List (String × Value) := [("kind", .str "k")]
def allThree : List (String × Value) := [("kind", .str "k"), ("spec", .str "s"), ("entity", .str "e")]
/-- A Resource, and an Entity, as `make` builds them. -/
def res (ident : Nat) (kind : String := "k") : Value := .obj TResource "Resource" 36 ident [("kind", .str kind)]
def ent (ident : Nat) : Value := .obj TEntity "Entity" 37 ident allThree
/-- Did `make` build this instance — its identity aside? -/
def built (e : Except String Value) (path : TypeId) (name : String) (cls : Nat)
    (fields : List (String × Value)) : Bool :=
  match e with
  | .ok (.obj p n c _ f) => p == path && n == name && c == cls && f == fields
  | _ => false
def code (e : Except String Value) : String :=
  match e with
  | .ok _ => "ok"
  | .error c => c

/-! ## The type -/

/-- A RESOURCE TYPE IS A NODE, AND ITS SCHEMA IS HIDDEN. The two names
    evaluate to their types, `Entity` under `Resource`, and meet as
    types do. The schema of each is found by its node's name under the
    hidden key — `Entity`'s holds its parent's field first — and nothing
    else has one: not another builtin, and not a newtype of `Resource`,
    which is another node. -/
theorem a_resource_type_is_a_node_whose_schema_is_hidden :
    out [.typeLit TResource] = "Resource" ∧ out [.typeLit TEntity] = "Entity" ∧
    conforms TEntity TResource = true ∧ conforms TResource TEntity = false ∧
    conforms TResource TMap = false ∧
    (unify (.typeLit TEntity) (.typeLit TResource) == some (.typeLit TEntity)) = true ∧
    (unify (.typeLit TResource) (.typeLit TMap) == none) = true ∧
    Make.resourceKey "Entity" = "__resource:Entity" ∧
    (Make.resourceType? fixtureDefs TResource
       == some (.classType TResource 36 "Resource" "" [("kind", .typeLit TString)])) = true ∧
    (Make.resourceType? fixtureDefs TEntity
       == some (.classType TEntity 37 "Entity" "Resource"
            [("kind", .typeLit TString), ("spec", .typeLit TString), ("entity", .typeLit TString)])) = true ∧
    (Make.resourceType? fixtureDefs TInteger).isNone = true ∧
    (Make.resourceType? fixtureDefs (mintedPath TResource "R2" 1)).isNone = true ∧
    (Make.resourceType? [] TResource).isNone = true := by
  native_decide

/-! ## `make` -/

/-- `make` BUILDS A FLAT INSTANCE FROM A MAP: every field of the schema,
    in the schema's order whatever the map's, each value UNIFIED with
    its field's type — nothing is converted. It sits at its type's node
    and prints as the type's name and its fields. The operands may stand
    either way round. -/
theorem make_builds_a_flat_instance :
    built (mk (.typeLit TResource) (m kindOnly)) TResource "Resource" 36 kindOnly = true ∧
    built (mk (.typeLit TEntity) (m allThree)) TEntity "Entity" 37 allThree = true ∧
    built (mk (.typeLit TEntity) (m allThree.reverse)) TEntity "Entity" 37 allThree = true ∧
    built (mk (m kindOnly) (.typeLit TResource)) TResource "Resource" 36 kindOnly = true ∧
    built (mk (.typeLit TResource) (m [("kind", .str "")])) TResource "Resource" 36 ([("kind", .str "")]) = true ∧
    (res 1).typeOf = TResource ∧ (ent 1).typeOf = TEntity ∧
    canon (res 1) = "Resource{kind:'k'}" ∧ canon (ent 1) = "Entity{kind:'k' spec:'s' entity:'e'}" ∧
    coerceBoolean (res 1) = true ∧ valToString (res 1) = "Resource{kind:'k'}" := by
  native_decide

/-- WHAT `make` REFUSES. A field left out — none of these has a default
    — and a field the type does not have; a value that does not unify
    with its field's type; and a source that is no plain map: a list, a
    scalar, a typed map, the type `Map` — and an INSTANCE, of the type
    or of another. The schema is asked before anything else, so there
    is no "a Resource is a Resource already". A newtype of `Resource`
    has no schema, and nothing to make. -/
theorem what_make_of_a_resource_refuses :
    code (mk (.typeLit TEntity) (m [("kind", .str "k"), ("spec", .str "s")])) = "make_error" ∧
    code (mk (.typeLit TResource) (m [])) = "make_error" ∧
    code (mk (.typeLit TEntity) (m (allThree ++ [("x", .int 1)]))) = "make_error" ∧
    code (mk (.typeLit TResource) (m [("kind", .int 1)])) = "type_error" ∧
    code (mk (.typeLit TResource) (m [("kind", .typeLit TNone)])) = "type_error" ∧
    code (mk (.typeLit TEntity) (.list [.int 1, .int 2, .int 3] false)) = "make_error" ∧
    code (mk (.typeLit TEntity) (.int 5)) = "make_error" ∧
    code (mk (.typeLit TResource) (.typedMap (.typeLit TString) kindOnly)) = "make_error" ∧
    code (mk (.typeLit TResource) (.typeLit TMap)) = "make_error" ∧
    code (mk (.typeLit TResource) (res 1)) = "make_error" ∧
    code (mk (.typeLit TEntity) (res 1)) = "make_error" ∧
    code (mk (.typeLit TResource) (ent 1)) = "make_error" ∧
    code (mk (.newtype (mintedPath TResource "R2" 1)) (m kindOnly)) = "unsupported" ∧
    -- (as a class's field does, a field takes the TYPE itself: the meet
    -- of a type with itself)
    built (mk (.typeLit TResource) (m [("kind", .typeLit TString)])) TResource "Resource" 36 ([("kind", .typeLit TString)]) = true := by
  native_decide

/-! ## The instance -/

/-- AN INSTANCE IS ITSELF ALONE to exact equality, which is identity,
    and to the unifier (NUR457, as the kernel has it for a class's);
    DEEP equality is the type and the fields, so two made alike are
    deeply equal, an Entity is never deeply equal to a Resource, and a
    map of the same fields is no instance. The order within one type is
    by what they print as — two that print alike tie — and across types
    the node decides: a type before its instances, a Resource before an
    Entity, an instance after a map. -/
theorem an_instance_is_itself_alone :
    exactEqual (res 1) (res 1) = some true ∧ exactEqual (res 1) (res 2) = some false ∧
    deepEqual 16 (res 1) (res 2) = true ∧ deepEqual 16 (res 1) (res 2 "j") = false ∧
    deepEqual 16 (ent 1) (ent 2) = true ∧ deepEqual 16 (res 1) (ent 2) = false ∧
    deepEqual 16 (res 1) (m kindOnly) = false ∧
    (unify (res 1) (res 1) == some (res 1)) = true ∧ (unify (res 1) (res 2) == none) = true ∧
    totalCompare (res 1 "a") (res 2 "b") = -1 ∧ totalCompare (res 1) (res 2) = 0 ∧
    totalCompare (res 1 "z") (ent 2) = -1 ∧ totalCompare (res 1) (.typeLit TResource) = 1 ∧
    totalCompare (res 1) (m kindOnly) = 1 := by
  native_decide

/-- AN INSTANCE MEETS ITS TYPE AND EVERY TYPE ABOVE IT, and the meet is
    the instance: a Resource meets `Resource` and `Any`, an Entity meets
    `Resource` too. It is no map — it meets neither `Map` nor the map of
    its fields. A union that holds its type takes it, the complement of
    its type refuses it, and a typed list of `Resource` takes a Resource
    and an Entity as they are. -/
theorem an_instance_meets_its_type_and_those_above :
    ((unify (res 1) (.typeLit TResource) == some (res 1)) &&
     (unify (.typeLit TResource) (res 1) == some (res 1)) &&
     (unify (ent 1) (.typeLit TResource) == some (ent 1)) &&
     (unify (ent 1) (.typeLit TEntity) == some (ent 1)) &&
     (unify (res 1) (.typeLit TAny) == some (res 1)) &&
     (unify (res 1) (.typeLit TMap) == none) &&
     (unify (res 1) (m kindOnly) == none) &&
     (unify (.disjunct [.typeLit TInteger, .typeLit TResource]) (ent 1) == some (ent 1)) &&
     (unify (.negation (.typeLit TResource)) (res 1) == none) &&
     (match unify (.typedList (.typeLit TResource) []) (.list [res 1, ent 2] false) with
      | some v => canon v == "[Resource{kind:'k'} Entity{kind:'k' spec:'s' entity:'e'}]"
      | none => false)) = true := by
  native_decide

/-- `; def r ( makeq Resource {kind:'k'} ) ;`, and what follows it. -/
def defR : List Value :=
  [.endMark, w "def", w "r", .openParen, w "makeq", .typeLit TResource, m kindOnly, .closeParen, .endMark]
/-- `( meetq [:Entity] [r] ) dot 0`: the element a typed list of `Entity`
    made of `r`. -/
def laundered : List Value :=
  [.openParen, .openParen, w "meetq", .typedList (.typeLit TEntity) [], .list [w "r"] true, .closeParen,
   w "dot", .int 0, .closeParen]
/-- `; def h ( fn [[x:T] [Any] ['took']] ) ;`. -/
def defH (t : String) : List Value :=
  [.endMark, w "def", w "h", .openParen, w "fn",
   .list [.list [w ("x:" ++ t)] false, .list [w "Any"] false, .list [.str "took"] false] false,
   .closeParen, .endMark]

/-- AS THE KERNEL HAS IT (NUR515): A RESOURCE MEETS `Entity`, THE TYPE
    UNDER ITS OWN. The unifier's subtype arm answers the narrower side
    without looking at a payload (NUR426), and a Resource instance is a
    value whose type has a type under it. So the meet of a Resource with
    `Entity` is the TYPE `Entity` — though a Resource is no Entity, and
    a slot of `Entity` refuses it; the complement of `Entity` refuses a
    Resource, which is in it; and the typed bind under `Entity` hands
    back the type where an instance went in.

    A TYPED CONTAINER undoes the swap by retagging its element — and so
    turns the Resource it is handed into an Entity: the same instance,
    still equal to the one it was, printing as the Resource it was made,
    with a Resource's one field — at `Entity`'s node, where a slot of
    `Entity` takes it. It is exactly equal to the original and not
    deeply equal to it. -/
theorem nur515_a_resource_meets_the_type_under_it :
    ((unify (res 1) (.typeLit TEntity) == some (.typeLit TEntity)) &&
     (unify (.typeLit TEntity) (res 1) == some (.typeLit TEntity)) &&
     (unify (.negation (.typeLit TEntity)) (res 1) == none) &&
     !conforms (res 1).typeOf TEntity &&
     -- the retag: the same instance at the narrower node
     retagNarrowed (res 1) (.typeLit TEntity) == .obj TEntity "Resource" 36 1 kindOnly &&
     canon (retagNarrowed (res 1) (.typeLit TEntity)) == "Resource{kind:'k'}" &&
     exactEqual (retagNarrowed (res 1) (.typeLit TEntity)) (res 1) == some true &&
     !deepEqual 16 (retagNarrowed (res 1) (.typeLit TEntity)) (res 1) &&
     totalCompare (retagNarrowed (res 1) (.typeLit TEntity)) (res 1) == 1 &&
     (match unify (.typedList (.typeLit TEntity) []) (.list [res 1] false) with
      | some v => canon v == "[Resource{kind:'k'}]"
      | none => false) &&
     -- through the machine
     out [w "tagq", .typeLit TEntity, .parenExpr [w "makeq", .typeLit TResource, m kindOnly]] == "Entity" &&
     out (defR ++ defH "Entity" ++ [w "h", w "r"]) == "ERROR:signature_error" &&
     out (defR ++ defH "Entity" ++ [w "h"] ++ laundered) == "'took'" &&
     out (defR ++ laundered) == "Resource{kind:'k'}" &&
     out (defR ++ laundered ++ [w "eqq", w "r"]) == "true" &&
     out (defR ++ laundered ++ [w "deqq", w "r"]) == "false") = true := by
  native_decide

/-! ## The typed bind, and a slot -/

/-- THE TYPED BIND UNDER A RESOURCE TYPE (`tagq T v`): a map is MADE
    into an instance, with the make's refusals; an instance of that very
    type is bound as it is; and anything else is unified with the type,
    as under any other builtin — an Entity is a Resource, a number is
    not. A slot and a return of `Resource` take a Resource and an
    Entity, and no map of the fields. -/
theorem the_typed_bind_and_a_slot_of_a_resource_type :
    (out [w "tagq", .typeLit TResource, m kindOnly] == "Resource{kind:'k'}" &&
     out [w "tagq", .typeLit TEntity, m allThree] == "Entity{kind:'k' spec:'s' entity:'e'}" &&
     out [w "tagq", .typeLit TEntity, m kindOnly] == "ERROR:make_error" &&
     out [w "tagq", .typeLit TResource, m [("kind", .int 5)]] == "ERROR:type_error" &&
     out (defR ++ [w "tagq", .typeLit TResource, w "r"]) == "Resource{kind:'k'}" &&
     out [w "tagq", .typeLit TResource, .parenExpr [w "makeq", .typeLit TEntity, m allThree]]
       == "Entity{kind:'k' spec:'s' entity:'e'}" &&
     out [w "tagq", .typeLit TResource, .int 5] == "ERROR:fixture_not_a_member" &&
     out (defR ++ defH "Resource" ++ [w "h", w "r"]) == "'took'" &&
     out (defH "Resource" ++ [w "h", .parenExpr [w "makeq", .typeLit TEntity, m allThree]]) == "'took'" &&
     out (defH "Resource" ++ [w "h", m kindOnly]) == "ERROR:signature_error") = true := by
  native_decide

/-- `; typeq Pos ( refineq Integer ) ;`, and `; def name ( fn [[param]
    [ret] [body]] ) ;`. -/
def typeqPos : List Value :=
  [.endMark, w "typeq", w "Pos", .openParen, w "refineq", .typeLit TInteger, .closeParen, .endMark]
def defFn (name : String) (param : Value) (ret : String) (body : List Value) : List Value :=
  [.endMark, w "def", w name, .openParen, w "fn",
   .list [.list [param] false, .list [w ret] false, .list body false] false, .closeParen, .endMark]
/-- `x: [: T ]` and `x: {: T }` as a parameter, and `g ( x dot key )` as
    a body. -/
def listOf (t : String) : Value := .pairs [("x", .typedList (w t) [])]
def mapOf (t : String) : Value := .pairs [("x", .typedMap (w t) [])]
def gOfFirst (key : Value) : List Value := [w "g", .openParen, w "x", w "dot", key, .closeParen]

/-- AN ARGUMENT AT A TYPED-CONTAINER SLOT IS ITS MEET WITH THE SLOT
    (core/go `RetagTypedContainerArgs`). A slot of a newtype refuses a
    plain value of its base; but a plain list handed to `x:[:Pos]` is
    bound with each member met with the child — the 5 TAGGED — so
    inside, a slot and a return of `Pos` take it. A typed map slot the
    same. A child the member is already of tags nothing; a map PATTERN
    is no typed container, and binds the argument as it came; and the
    caller's own list is untouched.

    It is also where a Resource handed in a list to `x:[:Entity]`
    arrives an Entity (NUR515). -/
theorem an_argument_at_a_typed_container_slot_is_its_meet :
    (let g := defFn "g" (w "v:Pos") "Any" [.str "pos"]
     let five : Value := .list [.int 5] false
     out (typeqPos ++ g ++ [w "g", .int 5]) == "ERROR:signature_error" &&
     out (typeqPos ++ g ++ defFn "h" (listOf "Pos") "Any" (gOfFirst (.int 0)) ++ [w "h", five]) == "'pos'" &&
     out (typeqPos ++ g ++ defFn "h" (listOf "Pos") "Pos" [w "x", w "dot", .int 0] ++ [w "h", five]) == "5" &&
     out (typeqPos ++ g ++ defFn "h" (mapOf "Pos") "Any" (gOfFirst (w "a"))
            ++ [w "h", m [("a", .int 5)]]) == "'pos'" &&
     out (typeqPos ++ g ++ defFn "h" (listOf "Integer") "Any" (gOfFirst (.int 0)) ++ [w "h", five])
       == "ERROR:signature_error" &&
     out (typeqPos ++ g ++ defFn "h" (.pairs [("x", m [("a", w "Pos")])]) "Any" (gOfFirst (w "a"))
            ++ [w "h", m [("a", .int 5)]]) == "ERROR:signature_error" &&
     out (typeqPos ++ g ++ [.endMark, w "def", w "l", five, .endMark]
            ++ defFn "h" (listOf "Pos") "Any" [.int 1] ++ [w "h", w "l", .endMark, w "g", .openParen, w "l", w "dot",
                 .int 0, .closeParen]) == "ERROR:signature_error" &&
     -- a Resource, at a slot of a list of `Entity`
     (let ge := defFn "g" (w "v:Entity") "Any" [.str "ent"]
      out (defR ++ ge ++ defFn "h" (listOf "Entity") "Any" (gOfFirst (.int 0)) ++ [w "h", .list [w "r"] true])
        == "'ent'" &&
      out (defR ++ ge ++ [w "g", w "r"]) == "ERROR:signature_error")) = true := by
  native_decide

/-- AN INSTANCE WRITTEN AS A DECLARATION CONSTRAINS NOTHING. An instance
    — of a resource type, of a class — where a type goes is no type the
    reader knows: the slot is `Any`, with no pattern (the reader's tail,
    as for a function shape: NUR493). -/
theorem an_instance_as_a_declaration_constrains_nothing :
    ((match FnSpec.resolveSigType {} (res 1) with
      | .ok (t, none) => t == TAny
      | _ => false) &&
     (match FnSpec.resolveSigType {} (Class.cInst 1 5) with
      | .ok (t, none) => t == TAny
      | _ => false)) = true := by
  native_decide

end Boru.Core.ResourceThm
