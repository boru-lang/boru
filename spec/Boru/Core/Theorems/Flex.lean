/-
  Boru.Core.Theorems.Flex — the flexible containers.

  A FLEXIBLE container is a list or a map that a word of the language
  layer may change in place. The core changes none. What it has is:

    * the two CONVERSIONS — `flex`, a fresh mutable copy, deep; and
      `node`, the way back — which `make FlexList`, `make FlexMap`,
      `make List` and `make Map` also are;
    * IDENTITY: a flexible container is one container, and exact
      equality is which one; deep equality, the order and truth read
      what it holds, flexible or not;
    * the two flexible TYPES, which are nominal;
    * what the unifier makes of a flexible VALUE: the value itself
      against a bare type, a plain container against anything it is met
      with member by member, a new flexible one against a typed
      container;
    * a slot, which takes a flexible container as the container it is
      and binds that very one;
    * and the rule that a DEFAULT that is mutable — a flexible
      container, an instance — is handed out fresh to each thing made.

  Five things the kernel does that the rules do not say are stated here
  as the kernel has them, and marked: NUR521 (the unifier hands out an
  options type's own mutable default, where a slot hands out a fresh
  one), NUR522 (`FlexList` and `List` have no meet), NUR523 (the
  unifier's answer for a flexible container is the container, a plain
  one or a new flexible one, by the arm), NUR524 (a typed-container slot
  whose child is a newtype leaves a flexible list's members untagged),
  NUR525 (`make` with an options map converts nothing).

  Not specified: the flexible XML element (`FlexXml`), the weak forms,
  and a container tagged with a newtype of `List` or of `FlexList`.

  Discharged by `native_decide` over the stated domains: the
  conversions, the equalities and the unifier directly, and the machine
  over the corpus fixture.
-/
import Boru.Core.Theorems.MakeWord
import Boru.Core.Theorems.Resource

namespace Boru.Core.FlexThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.Equal
open Boru.Corespec (fixtureDefs)

def TFlexList : TypeId := "Node/List/FlexList"
def TFlexMap : TypeId := "Node/Map/FlexMap"
def l (elems : List Value) : Value := .list elems false
def m (entries : List (String × Value)) : Value := .map entries false
def lit (t : TypeId) : Value := .typeLit t
/-- A flexible list and a flexible map, under an identity. -/
def fl (ident : Nat) (elems : List Value) : Value := .flex ident (l elems)
def fm (ident : Nat) (entries : List (String × Value)) : Value := .flex ident (m entries)
/-- `flex v` over the fixture's bindings: the copy, or the refusal. -/
def flexOf (v : Value) : Except String Value := (Flex.flex fixtureDefs v).map (·.1)
instance : BEq (Except String Value) where
  beq
    | .ok a, .ok b => a == b
    | .error a, .error b => a == b
    | _, _ => false
/-- The same container, its identities aside — at every depth. -/
def plain (v : Value) : Value := Flex.node v
/-- Every identity a flexible tree carries, outermost first. -/
def idents : Nat → Value → List Nat
  | 0, _ => []
  | fuel + 1, .flex i inner => i :: idents fuel inner
  | fuel + 1, .list es _ => es.flatMap (idents fuel)
  | fuel + 1, .map es _ => es.flatMap fun (_, v) => idents fuel v
  | _ + 1, _ => []
def identsOf (v : Value) : List Nat := idents (v.size + 2) v
def distinct (xs : List Nat) : Bool := xs.eraseDups.length == xs.length
/-- `; def name ( flexq v ) ;`, and `; def name ( fn [[param] [ret]
    [body]] ) ;`. -/
def defFlex (name : String) (v : Value) : List Value :=
  [.endMark, w "def", w name, .openParen, w "flexq", v, .closeParen, .endMark]
def defFn (name : String) (param : Value) (ret : String) (body : List Value) : List Value :=
  [.endMark, w "def", w name, .openParen, w "fn",
   .list [.list [param] false, .list [w ret] false, .list body false] false, .closeParen, .endMark]
def typeqPos : List Value :=
  [.endMark, w "typeq", w "Pos", .openParen, w "refineq", .typeLit TInteger, .closeParen, .endMark]
def grp (toks : List Value) : Value := .parenExpr toks

/-! ## The two conversions -/

/-- `flex` IS A FRESH COPY, FLEXIBLE ALL THE WAY DOWN (core/go
    `FlexDeepCopy`). A list becomes a flexible list and a map a flexible
    map; every container inside is converted too — a pair, and the
    members a typed container was written with, among them; and each
    has an identity of its own. What it holds is what the source held:
    `node` of the copy is the source. A flexible container converted
    again is another copy. -/
theorem flex_is_a_fresh_deep_copy :
    (let nested : Value := l [l [.int 1], m [("a", .int 1)], .str "x"]
     out [w "flexq", l [.int 1, .int 2]] == "(flex [1 2])" &&
     out [w "flexq", m [("a", .int 1)]] == "(flex {a:1})" &&
     out [w "flexq", l []] == "(flex [])" &&
     out [w "flexq", nested] == "(flex [(flex [1]) (flex {a:1}) 'x'])" &&
     out [w "flexq", .typedList (lit TInteger) [.int 1, .int 2]] == "(flex [1 2])" &&
     out [w "flexq", l [.pairs [("a", .int 1)]]] == "(flex [(flex {a:1})])" &&
     -- every container in the copy has an identity, and no two the same
     (match flexOf nested with
      | .ok c => (identsOf c).length == 3 && distinct (identsOf c) && (identsOf c).all (· != 0)
                   && plain c == nested
      | _ => false) &&
     -- converted again: another copy of the same members
     (match flexOf (fl 7 [.int 1]) with
      | .ok (.flex i inner) => i != 7 && inner == l [.int 1]
      | _ => false)) = true := by
  native_decide

/-- WHAT IS NO CONTAINER IS ITSELF, AND A TYPE WITH NO MEMBERS IS
    REFUSED. A scalar, `none`, a union, an instance: `flex` hands each
    back, and inside a container each rides along as it is — a bare type
    too. But a value of the list or the map family with no members to
    copy has no flexible copy: a bare type handed over on its own, a
    typed container written bare, a record, an options and a table type
    — and one of those inside a container refuses the whole. -/
theorem what_flex_leaves_and_what_it_refuses :
    (let inst : Value := .obj "Ideal/Class/C" "C" 9 4 [("a", .int 1)]
     flexOf (.int 5) == .ok (.int 5) && flexOf (.str "x") == .ok (.str "x") &&
     flexOf .none == .ok .none && flexOf inst == .ok inst &&
     flexOf (.disjunct [lit TInteger, lit TString]) == .ok (.disjunct [lit TInteger, lit TString]) &&
     (match flexOf (l [inst, lit TInteger]) with
      | .ok (.flex _ inner) => inner == l [inst, lit TInteger]
      | _ => false) &&
     out [w "flexq", lit TInteger] == "ERROR:flex_error" &&
     flexOf (.typedList (lit TInteger) []) == .error "flex: cannot make a flex copy of a type" &&
     flexOf (.typedMap (lit TInteger) []) == .error "flex: cannot make a flex copy of a type" &&
     flexOf (.record [("a", lit TInteger)]) == .error "flex: cannot make a flex copy of a type" &&
     flexOf (.options [("a", .int 1)]) == .error "flex: cannot make a flex copy of a type" &&
     flexOf (.table [("a", lit TInteger)]) == .error "flex: cannot make a flex copy of a type" &&
     flexOf (l [.typedList (lit TInteger) []]) == .error "flex: cannot make a flex copy of a type" &&
     -- a typed map is copied as a reader has it: a key written twice is
     -- the last value written under it
     (match flexOf (.typedMap (lit TInteger) [("a", .int 1), ("a", .int 2)]) with
      | .ok (.flex _ inner) => inner == m [("a", .int 2)]
      | _ => false) &&
     -- the flexible element is not specified
     flexOf (.xml "p" [] []) == .error "unmodelled") = true := by
  native_decide

/-- `node` IS THE WAY BACK (core/go `NodeDeepCopy`): a flexible
    container is a plain one, at every depth. And a value that holds no
    flexible container is handed back AS IT IS — a plain tree, a typed
    container, a scalar, an instance: there is nothing to convert. -/
theorem node_is_the_way_back :
    (let inst : Value := .obj "Ideal/Class/C" "C" 9 4 [("a", fl 3 [.int 1])]
     Flex.node (fl 1 [.int 1, .int 2]) == l [.int 1, .int 2] &&
     Flex.node (fm 1 [("a", fl 2 [.int 1])]) == m [("a", l [.int 1])] &&
     Flex.node (l [fl 1 [.int 1], .int 2]) == l [l [.int 1], .int 2] &&
     Flex.node (l [.int 1, l [.int 2]]) == l [.int 1, l [.int 2]] &&
     Flex.node (.typedList (lit TInteger) [.int 1]) == .typedList (lit TInteger) [.int 1] &&
     Flex.node (.int 5) == .int 5 &&
     -- an instance is no container to the conversion: its fields are
     -- not looked into
     Flex.node inst == inst && !Flex.holdsFlex 9 inst &&
     out [w "nodeq", lit TInteger] == "ERROR:node_error" &&
     out [w "nodeq", grp [w "flexq", l [.int 1, l [.int 2]]]] == "[1 [2]]") = true := by
  native_decide

/-- `make` CONVERTS (core/go `MakeNodeHandler`): `make FlexList v` and
    `make FlexMap v` are `flex` of a source of the family, `make List v`
    and `make Map v` are `node` of one. A source of the other family, a
    scalar and a bare type are refused. -/
theorem make_converts :
    (let node (t src : Value) : Except String Value :=
       MakeWord.ans (Generic.makeNode Oracle.silent fixtureDefs t src)
     (match node (lit TFlexList) (l [.int 1, l [.int 2]]) with
      | .ok c => distinct (identsOf c) && (identsOf c).length == 2 && plain c == l [.int 1, l [.int 2]]
      | _ => false) &&
     (match node (lit TFlexMap) (m [("a", .int 1)]) with
      | .ok (.flex i inner) => i != 0 && inner == m [("a", .int 1)]
      | _ => false) &&
     node (lit TList) (fl 1 [.int 1, fl 2 [.int 2]]) == .ok (l [.int 1, l [.int 2]]) &&
     node (lit TMap) (fm 1 [("a", .int 1)]) == .ok (m [("a", .int 1)]) &&
     -- a flexible copy of a flexible container: another
     (match node (lit TFlexList) (fl 7 [.int 1]) with
      | .ok (.flex i _) => i != 7
      | _ => false) &&
     node (lit TFlexList) (fm 1 [("a", .int 1)]) == .error "make_error" &&
     node (lit TFlexMap) (fl 1 [.int 1]) == .error "make_error" &&
     node (lit TFlexList) (.int 5) == .error "make_error" &&
     node (lit TFlexList) (lit TList) == .error "make_error" &&
     node (lit TList) (fm 1 [("a", .int 1)]) == .error "make_error") = true := by
  native_decide

/-- NUR525, AS THE KERNEL HAS IT: `make` WITH AN OPTIONS MAP CONVERTS
    NOTHING. The options form does not come through the handler that
    converts; it asks only whether the source is already of the target's
    type. So `make List f {}` is the flexible list `f` itself — a
    flexible list is a List — where `make List f` is a plain copy; `make
    FlexList f {}` is `f` itself, where `make FlexList f` is another;
    and `make FlexList [1] {}` is refused outright, where `make FlexList
    [1]` makes one. -/
theorem nur525_with_options_make_converts_nothing :
    (let opts (args : List Value) : Except String Value :=
       MakeWord.ans (Generic.makeWithOpts Oracle.silent fixtureDefs args)
     let f := fl 7 [.int 1]
     opts [lit TList, f, m []] == .ok f &&
     opts [lit TMap, fm 8 [("a", .int 1)], m []] == .ok (fm 8 [("a", .int 1)]) &&
     opts [lit TFlexList, f, m []] == .ok f &&
     opts [lit TFlexList, l [.int 1], m []] == .error "unsupported" &&
     opts [lit TFlexMap, m [("a", .int 1)], m []] == .error "unsupported") = true := by
  native_decide

/-! ## Identity -/

/-- A FLEXIBLE CONTAINER IS ONE CONTAINER (core/go `ExactEqual`,
    `sameContainer`). It is equal to itself and to no other: not to a
    copy, not to another that is empty too — where two empty plain lists
    are one — and not to the plain container of the same members. One
    the unifier built is none of those a conversion made. DEEP equality
    reads what is held: a copy, and the plain container, are deeply
    equal, at every depth. -/
theorem a_flexible_container_is_one_container :
    ((exactEqual (fl 1 [.int 1]) (fl 1 [.int 1]) == some true) &&
     (exactEqual (fl 1 [.int 1]) (fl 2 [.int 1]) == some false) &&
     (exactEqual (fl 1 []) (fl 2 []) == some false) &&
     (exactEqual (l []) (l []) == some true) &&
     (exactEqual (fl 1 [.int 1]) (l [.int 1]) == some false) &&
     (exactEqual (l [.int 1]) (fl 1 [.int 1]) == some false) &&
     (exactEqual (fm 1 [("a", .int 1)]) (fm 1 [("a", .int 1)]) == some true) &&
     (exactEqual (fl 1 []) (fm 2 []) == some false) &&
     (exactEqual (fl 0 [.int 1]) (fl 1 [.int 1]) == some false) &&
     (exactEqual (fl 0 [.int 1]) (fl 0 [.int 2]) == some false) &&
     -- two the unifier built, that hold the same: not stated
     (exactEqual (fl 0 [.int 1]) (fl 0 [.int 1]) == none) &&
     deq (fl 1 [.int 1]) (fl 2 [.int 1]) && deq (fl 1 [.int 1]) (l [.int 1]) &&
     deq (fm 1 [("a", fl 2 [.int 1])]) (m [("a", l [.int 1])]) &&
     !deq (fl 1 [.int 1]) (l [.int 2]) &&
     -- through the machine: read back out of a list, it is the same
     out (defFlex "f" (l [.int 1]) ++ [.openParen, .list [w "f"] true, w "dot", .int 0, .closeParen, w "eqq", w "f"])
       == "true" &&
     out (defFlex "f" (l [.int 1]) ++ [.openParen, w "flexq", w "f", .closeParen, w "eqq", w "f"]) == "false") =
    true := by
  native_decide

/-- THE ORDER AND TRUTH READ WHAT IS HELD. A flexible container is
    ordered as the plain one of its family (core/go
    `compareValuesClassified`, which folds a concrete value's type to
    its family): it ties with the plain list of the same members, and is
    ordered against another member by member. A BARE type is not folded:
    a flexible list sorts after the type `List`, as any list does, and
    before the type `FlexList`, which sorts after `List`. An empty
    flexible container is false, and one that holds anything true. -/
theorem the_order_and_truth_read_what_is_held :
    (totalCompare (fl 1 [.int 1, .int 2]) (l [.int 1, .int 2]) == 0 &&
     totalCompare (fl 1 [.int 1, .int 2]) (fl 2 [.int 1, .int 2]) == 0 &&
     totalCompare (fl 1 [.int 1, .int 2]) (l [.int 1, .int 3]) == -1 &&
     totalCompare (fl 1 [.int 1, .int 2]) (l [.int 9]) == 1 &&
     totalCompare (fm 1 [("a", .int 1)]) (m [("a", .int 1)]) == 0 &&
     totalCompare (fl 1 [.int 1]) (lit TList) == 1 &&
     totalCompare (fl 1 [.int 1]) (lit TFlexList) == -1 &&
     totalCompare (lit TList) (lit TFlexList) == -1 &&
     (orderedCompare (fl 1 [.int 1]) (l [.int 1]) matches .ok 0) &&
     !truthOf (fl 1 []) && !truthOf (fm 1 []) && truthOf (fl 1 [.int 0]) && truthOf (fm 1 [("a", .none)])) =
    true := by
  native_decide

/-! ## The unifier -/

/-- THE TWO FLEXIBLE TYPES ARE NOMINAL (core/go `unifyFlexLiteral`).
    `FlexList` meets itself, a flexible list — which is the meet — and
    nothing else: not a plain list, not a typed list, not the other
    family. `Node` and `Any`, above both, meet it at itself.

    NUR522, AS THE KERNEL HAS IT: and not `List`, the type it sits
    DIRECTLY under — where `Integer` and `Number` meet at `Integer`, and
    `FlexList` and `Node`, two levels apart, at `FlexList`. -/
theorem the_flexible_types_are_nominal :
    ((unify (lit TFlexList) (lit TFlexList) == some (lit TFlexList)) &&
     (unify (lit TFlexMap) (lit TFlexMap) == some (lit TFlexMap)) &&
     (unify (lit TFlexList) (fl 1 [.int 1]) == some (fl 1 [.int 1])) &&
     (unify (fm 1 [("a", .int 1)]) (lit TFlexMap) == some (fm 1 [("a", .int 1)])) &&
     (unify (lit TFlexList) (l [.int 1]) == none) &&
     (unify (lit TFlexList) (l []) == none) &&
     (unify (lit TFlexMap) (m [("a", .int 1)]) == none) &&
     (unify (lit TFlexList) (.typedList (lit TInteger) []) == none) &&
     (unify (lit TFlexList) (fm 1 []) == none) &&
     (unify (lit TFlexList) (lit TFlexMap) == none) &&
     (unify (lit TFlexList) (.int 5) == none) &&
     (unify (lit TFlexList) (lit TNode) == some (lit TFlexList)) &&
     (unify (lit TNode) (lit TFlexMap) == some (lit TFlexMap)) &&
     (unify (lit TFlexList) (lit TAny) == some (lit TFlexList)) &&
     -- NUR522
     conforms TFlexList TList && conforms TFlexMap TMap &&
     (unify (lit TFlexList) (lit TList) == none) &&
     (unify (lit TList) (lit TFlexList) == none) &&
     (unify (lit TFlexMap) (lit TMap) == none) &&
     (unify (lit TInteger) (lit "Scalar/Number") == some (lit TInteger))) = true := by
  native_decide

/-- A FLEXIBLE VALUE AGAINST A BARE TYPE IS THE VALUE — the very
    container, its identity with it: against `List` for a flexible list
    and `Map` for a flexible map, against `Node`, `Any`, and its own
    type. The other family has no meet; and a flexible list IS a List,
    so the complement of `List` refuses it, as the complement of
    `FlexList` does — which a plain list passes. -/
theorem a_flexible_value_against_a_bare_type_is_the_value :
    (let f := fl 7 [.int 1]
     let g := fm 8 [("a", .int 1)]
     (unify f (lit TList) == some f) && (unify (lit TList) f == some f) &&
     (unify g (lit TMap) == some g) && (unify f (lit TNode) == some f) &&
     (unify g (lit TNode) == some g) && (unify f (lit TAny) == some f) &&
     (unify f (lit TFlexList) == some f) &&
     (unify (.disjunct [lit TFlexList, lit TInteger]) f == some f) &&
     (unify f (lit TMap) == none) && (unify g (lit TList) == none) &&
     (unify (.negation (lit TList)) f == none) &&
     (unify (.negation (lit TFlexList)) f == none) &&
     (unify (.negation (lit TFlexList)) (l [.int 1]) == some (l [.int 1])) &&
     (unify (.negation (lit TMap)) f == some f)) = true := by
  native_decide

/-- NUR523, AS THE KERNEL HAS IT: WHAT THE UNIFIER MAKES OF A FLEXIBLE
    CONTAINER DEPENDS ON THE ARM. Against a bare type it is the
    container (above). Against another container, met member by member,
    it is a PLAIN container — against a plain list, a list pattern,
    another flexible list, and itself. And against a TYPED container it
    is flexible again, and a NEW container — not the one handed — whose
    members are met with the child, so a newtype child tags them. (That
    a list met with itself is not itself holds of a plain list too.) -/
theorem nur523_the_unifiers_answer_depends_on_the_arm :
    (let f := fl 7 [.int 1, .int 2]
     (unify f (l [.int 1, .int 2]) == some (l [.int 1, .int 2])) &&
     (unify f (l [lit TInteger, lit TInteger]) == some (l [.int 1, .int 2])) &&
     (unify (fm 8 [("a", .int 1)]) (m [("a", lit TInteger)]) == some (m [("a", .int 1)])) &&
     (unify f (fl 9 [.int 1, .int 2]) == some (l [.int 1, .int 2])) &&
     (unify f f == some (l [.int 1, .int 2])) &&
     (unify f (l [.int 1, .int 3]) == none) &&
     -- a typed container: flexible, and not the one handed
     (unify f (.typedList (lit TInteger) []) == some (fl 0 [.int 1, .int 2])) &&
     (unify (.typedList (lit TInteger) []) f == some (fl 0 [.int 1, .int 2])) &&
     (unify (fm 8 [("a", .int 1)]) (.typedMap (lit TInteger) []) == some (fm 0 [("a", .int 1)])) &&
     (exactEqual (fl 0 [.int 1, .int 2]) f == some false) &&
     (unify f (.typedList (lit TString) []) == none) &&
     (let pos := mintedPath TInteger "Pos" 1
      unify (.typedList (.newtype pos) []) (fl 7 [.int 1]) == some (fl 0 [.tagged pos (.int 1)]))) = true := by
  native_decide

/-- AN OPTIONS TYPE READS A FLEXIBLE MAP AS THE MAP IT IS (core/go
    `unifyOptionsFamily`): a key the type does not have is refused, a
    field left out is its default, and the meet is the filled map — a
    PLAIN one. A default that is a flexible list takes a flexible list
    and no plain one: a default takes a value of its own type. A record
    type has no meet with a flexible map.

    NUR521, AS THE KERNEL HAS IT: the default the unifier fills in is
    the TYPE'S OWN VALUE — the very container the options type was
    written with — where an argument at an options slot is handed a
    fresh one (`a_mutable_default_is_handed_out_fresh`). -/
theorem an_options_type_reads_a_flexible_map :
    (let opts : Value := .options [("a", .int 1), ("b", lit TInteger)]
     let f := fl 7 [.int 1]
     (unify opts (fm 3 [("b", .int 2)]) == some (m [("a", .int 1), ("b", .int 2)])) &&
     (unify (fm 3 [("b", .int 2)]) opts == some (m [("a", .int 1), ("b", .int 2)])) &&
     (unify opts (fm 3 [("c", .int 2)]) == none) &&
     (unify opts (fm 3 []) == none) &&
     (unify (.options [("a", f)]) (m [("a", fl 9 [.int 2])]) == some (m [("a", fl 9 [.int 2])])) &&
     (unify (.options [("a", f)]) (m [("a", l [.int 2])]) == none) &&
     (unify (.record [("a", lit TInteger)]) (fm 3 [("a", .int 1)]) == none) &&
     -- NUR521: the type's own container
     (unify (.options [("a", f)]) (m []) == some (m [("a", f)])) &&
     (match unify (.options [("a", f)]) (m []) with
      | some (.map [(_, v)] _) => exactEqual v f == some true
      | _ => false)) = true := by
  native_decide

/-! ## A slot -/

/-- A SLOT TAKES A FLEXIBLE CONTAINER AS THE CONTAINER IT IS, AND BINDS
    THAT VERY ONE. A `List` slot takes a flexible list and a `Map` slot
    a flexible map; a `FlexList` slot takes one and refuses a plain
    list. At a typed-container slot the members are checked against the
    child, and the frame binds the container handed — its identity with
    it — where a plain list arrives as its meet with the slot (core/go
    `RetagTypedContainerValue`). A return declared `FlexList` passes a
    flexible list and refuses a plain one.

    NUR524, AS THE KERNEL HAS IT: so a child that is a NEWTYPE, which
    tags a plain list's members as they are bound, leaves a flexible
    list's alone — the slot took the list, and inside, its member is no
    `Pos`. -/
theorem a_slot_binds_the_very_container :
    (let f := defFlex "f" (l [.int 1])
     let typedOf (t : String) : Value := .pairs [("m", .typedList (w t) [])]
     out (defFn "h" (w "m:List") "Any" [w "m"] ++ [w "h", grp [w "flexq", l [.int 1]]]) == "(flex [1])" &&
     out (defFn "h" (w "m:Map") "Any" [w "m"] ++ [w "h", grp [w "flexq", m [("a", .int 1)]]]) == "(flex {a:1})" &&
     out (defFn "h" (w "m:Map") "Any" [w "m"] ++ [w "h", grp [w "flexq", l [.int 1]]]) == "ERROR:signature_error" &&
     out (defFn "h" (w "m:FlexList") "Any" [w "m"] ++ [w "h", grp [w "flexq", l [.int 1]]]) == "(flex [1])" &&
     out (defFn "h" (w "m:FlexList") "Any" [w "m"] ++ [w "h", l [.int 1]]) == "ERROR:signature_error" &&
     out (f ++ defFn "h" (typedOf "Integer") "Any" [w "m", w "eqq", w "f"] ++ [w "h", w "f"]) == "true" &&
     out (defFn "h" (typedOf "String") "Any" [w "m"] ++ [w "h", grp [w "flexq", l [.int 1]]])
       == "ERROR:signature_error" &&
     out (defFn "h" (w "m:Any") "FlexList" [w "m"] ++ [w "h", grp [w "flexq", l [.int 1]]]) == "(flex [1])" &&
     out (defFn "h" (w "m:Any") "FlexList" [w "m"] ++ [w "h", l [.int 1]]) == "ERROR:type_error" &&
     -- NUR524
     (let isp := defFn "isp" (w "n:Pos") "Any" [.str "pos"]
      let h := defFn "h" (typedOf "Pos") "Any" [w "isp", .openParen, w "m", w "dot", .int 0, .closeParen]
      out (typeqPos ++ isp ++ h ++ [w "h", l [.int 1]]) == "'pos'" &&
      out (typeqPos ++ isp ++ h ++ [w "h", grp [w "flexq", l [.int 1]]]) == "ERROR:signature_error")) = true := by
  native_decide

/-- A FLEXIBLE CONTAINER WRITTEN AS A DECLARATION CONSTRAINS NOTHING
    (NUR493's tail, as the kernel has it). Where a plain list written as
    a parameter's type is a pattern at a `List` slot, the flexible list
    of the same members is nothing the reader has an arm for: the slot
    is `Any`, with no pattern. -/
theorem a_flexible_container_as_a_declaration_constrains_nothing :
    ((match FnSpec.resolveSigType {} (fl 1 [.int 1]) with
      | .ok (t, none) => t == TAny
      | _ => false) &&
     (match FnSpec.resolveSigType {} (fm 1 [("a", .int 1)]) with
      | .ok (t, none) => t == TAny
      | _ => false) &&
     (match FnSpec.resolveSigType {} (l [.int 1]) with
      | .ok (t, some p) => t == TList && p == l [.int 1]
      | _ => false)) = true := by
  native_decide

/-! ## A default that is mutable -/

/-- A DEFAULT THAT IS MUTABLE IS HANDED OUT FRESH (core/go
    `FreshenDefault`). A flexible container in a default is another
    container each time — the same members, an identity of its own, at
    every depth — and so is an instance; a plain container that holds
    one is rebuilt around the fresh one. A default that holds neither is
    the value itself. -/
theorem a_mutable_default_is_handed_out_fresh :
    (let fresh (v : Value) : Value := (Flex.freshen fixtureDefs v).1
     let inst : Value := .obj "Ideal/Class/C" "C" 9 4 [("a", fl 5 [.int 1])]
     -- the same members, other identities
     plain (fresh (fl 1 [.int 1, fl 2 [.int 2]])) == l [.int 1, l [.int 2]] &&
     (match fresh (fl 1 [.int 1, fl 2 [.int 2]]) with
      | .flex i (.list [_, .flex j _] _) => i != 1 && j != 2 && i != j && i != 0 && j != 0
      | _ => false) &&
     (match fresh (m [("k", fl 1 [.int 1])]) with
      | .map [(_, .flex i inner)] _ => i != 1 && inner == l [.int 1]
      | _ => false) &&
     (match fresh inst with
      | .obj p n c i [(_, .flex j _)] => p == "Ideal/Class/C" && n == "C" && c == 9 && i != 4 && j != 5
      | _ => false) &&
     -- nothing mutable inside: itself — and a RESOURCE's instance is no
     -- mutable state: it keeps its identity
     fresh (l [.int 1, m [("a", .str "x")]]) == l [.int 1, m [("a", .str "x")]] &&
     (let r : Value := .obj "Ideal/Resource" "Resource" 36 4 [("kind", .str "k")]
      fresh r == r && !Flex.holdsMutable 9 r &&
      (match fresh (l [r, fl 1 []]) with
       | .list [r', .flex j _] _ => r' == r && j != 1
       | _ => false)) &&
     fresh (.int 5) == .int 5 &&
     Flex.holdsMutable 9 inst && Flex.holdsMutable 9 (l [fl 1 []]) && !Flex.holdsMutable 9 (l [.int 1])) =
    true := by
  native_decide

/-- EACH THING MADE HAS ITS OWN. Two instances of a class whose field's
    default is a flexible list hold two lists, and neither holds the one
    the class was written with — where a value GIVEN for the field is
    held as the very container it is. An argument at an OPTIONS slot is
    completed the same way: the default added is fresh, and a flexible
    map handed in arrives flexible and complete — a new container where
    something was added, the one handed where nothing was (core/go
    `FillConcreteOptionDefaults`). -/
theorem each_thing_made_has_its_own :
    (let f := defFlex "f" (l [.int 1])
     let k : List Value := [.endMark, w "typeq", w "K", .openParen, w "classq", .map [("a", grp [w "f"])] true,
       .closeParen, .endMark]
     let mk (name : String) (src : Value) : List Value :=
       [.endMark, w "def", w name, .openParen, w "makeq", w "K", src, .closeParen, .endMark]
     let fieldOf (name : String) : Value := grp [w name, w "dot", w "a"]
     out (f ++ k ++ mk "k1" (m []) ++ mk "k2" (m []) ++ [fieldOf "k1", w "eqq", fieldOf "k2"]) == "false" &&
     out (f ++ k ++ mk "k1" (m []) ++ [fieldOf "k1", w "eqq", fieldOf "k1"]) == "true" &&
     out (f ++ k ++ mk "k1" (m []) ++ [fieldOf "k1", w "eqq", w "f"]) == "false" &&
     out (f ++ k ++ mk "k1" (m []) ++ [fieldOf "k1", w "deqq", w "f"]) == "true" &&
     out (f ++ k ++ mk "k1" (.map [("a", grp [w "f"])] true) ++ [fieldOf "k1", w "eqq", w "f"]) == "true" &&
     -- an options slot
     (let fields : List (String × Value) := [("a", .int 1), ("b", lit TInteger)]
      let filled (v : Value) : Value := (Flex.fillOptions fixtureDefs fields v).1
      filled (m [("b", .int 2)]) == m [("b", .int 2), ("a", .int 1)] &&
      (match filled (fm 3 [("b", .int 2)]) with
       | .flex i inner => i != 3 && i != 0 && inner == m [("b", .int 2), ("a", .int 1)]
       | _ => false) &&
      filled (fm 3 [("a", .int 5), ("b", .int 2)]) == fm 3 [("a", .int 5), ("b", .int 2)] &&
      (match (Flex.fillOptions fixtureDefs [("a", fl 7 [.int 1])] (m [])).1 with
       | .map [(_, .flex i inner)] _ => i != 7 && inner == l [.int 1]
       | _ => false))) = true := by
  native_decide

/-! ## Read as its family -/

/-- `make` READS A FLEXIBLE SOURCE AS THE CONTAINER IT IS, and what it
    makes is plain: a record of a flexible map, of a flexible list by
    position, and of a flexible list of field maps — themselves
    flexible; a table of flexible rows; an instance of a class of a
    flexible map. A member that is a container stays the flexible one it
    is. `make Options` wants a plain map. -/
theorem make_reads_a_flexible_source :
    (let two (t src : Value) : Except String Value := MakeWord.ans (Generic.make Oracle.silent fixtureDefs t src)
     let rec1 : Value := .record [("a", lit TInteger)]
     two rec1 (fm 1 [("a", .int 1)]) == .ok (m [("a", .int 1)]) &&
     two rec1 (fl 1 [.int 1]) == .ok (m [("a", .int 1)]) &&
     two (.record [("a", lit TInteger), ("b", lit TString)]) (fl 1 [fm 2 [("a", .int 1)], fm 3 [("b", .str "x")]])
       == .ok (m [("a", .int 1), ("b", .str "x")]) &&
     two (.record [("a", lit TList)]) (fm 1 [("a", fl 2 [.int 1])]) == .ok (m [("a", fl 2 [.int 1])]) &&
     two (.table [("a", lit TInteger)]) (fl 1 [fl 2 [.int 1], fl 3 [.int 2]])
       == .ok (l [m [("a", .int 1)], m [("a", .int 2)]]) &&
     two (lit "Ideal/Options") (fm 1 [("a", .int 1)]) == .error "make_error" &&
     out [.endMark, w "typeq", w "C", .openParen, w "classq", m [("a", lit TInteger)], .closeParen, .endMark,
          w "makeq", w "C", grp [w "flexq", m [("a", .int 1)]]] == "Class/C{a:1}") = true := by
  native_decide

/-- THE WORDS THAT READ A CONTAINER READ A FLEXIBLE ONE: an element by
    index and a member by name — a member that is a container is
    flexible, the tree being flexible all the way down; a driven loop
    walks one, and one is a body like any list; an enumeration takes its
    elements; an XML hole splices them; and as text it is the container
    it holds. But a function's specification, a record's fields and a
    class's are read from a PLAIN container. -/
theorem a_flexible_container_is_read_as_its_family :
    (let f (v : Value) : Value := grp [w "flexq", v]
     out [f (l [.int 1, .int 2]), w "dot", .int 1] == "2" &&
     out [f (m [("a", .int 7)]), w "dot", w "a"] == "7" &&
     out [f (l [l [.int 1]]), w "dot", .int 0] == "(flex [1])" &&
     out [w "eachq", f (l [.int 1, .int 2]), l [w "negq"]] == "[-1 -2]" &&
     out [w "eachq", l [.int 1, .int 2], f (l [w "negq"])] == "[-1 -2]" &&
     out [w "enumq", f (l [w "a", w "b"])] == "a tor b" &&
     out [.interp [.str "v=", grp [w "flexq", l [.int 1, .int 2]]]] == "'v=[1 2]'" &&
     out [w "fn", f (l [l [w "m:Any"], l [w "Any"], l [w "m"]])] == "ERROR:fn_invalid_spec" &&
     out [w "recq", f (l [m [("a", lit TInteger)]])] == "ERROR:recq_invalid_spec" &&
     -- `make`'s options, `of`'s arguments
     out [w "makeq", lit TList, l [.int 1], f (m [])] == "[1]" &&
     out [w "ofq", lit "Type", f (l [lit TInteger])] == "Integer/t" &&
     out [w "classq", f (m [("a", lit TInteger)])] == "ERROR:classq_invalid_spec") = true := by
  native_decide

/-! ## A pattern that reads contents -/

/-- A RECORD, AN OPTIONS AND A TABLE TYPE WRITTEN AS A PATTERN READ
    THEIR OPERAND'S CONTENTS (core/go `patternReadsContents`: a pattern
    that has content and sits at `Map` or at `List`), as a map shape and
    a typed container do — so a pending literal at such a slot is
    evaluated before it is judged (NUR235). A flexible container sits
    UNDER those, and is not one. -/
theorem a_record_and_an_options_pattern_read_contents :
    (patternReadsContents (.options [("a", .int 1)]) && patternReadsContents (.record [("a", lit TInteger)]) &&
     patternReadsContents (.table [("a", lit TInteger)]) && patternReadsContents (m [("a", lit TInteger)]) &&
     patternReadsContents (.typedList (lit TInteger) []) &&
     !patternReadsContents (fl 1 [.int 1]) && !patternReadsContents (lit TMap) &&
     (let h (pat : List Value) : List Value :=
        defFn "h" (.pairs [("m", grp pat)]) "Any" [w "m"]
      let opts := [w "makeq", lit "Ideal/Options", m [("a", .int 1)]]
      let recd := [w "recq", l [m [("a", lit TInteger)]]]
      let pending (toks : List Value) : Value := .map [("a", grp toks)] true
      out (h opts ++ [w "h", pending [w "negq", .int 5]]) == "{a:-5}" &&
      out (h opts ++ [w "h", pending [w "dupq", .str "x"]]) == "ERROR:signature_error" &&
      out (h opts ++ [w "h", pending [w "boomq", .int 1]]) == "ERROR:fixture_boom" &&
      out (h recd ++ [w "h", pending [w "negq", .int 5]]) == "{a:-5}" &&
      out (h recd ++ [w "h", pending [w "dupq", .str "x"]]) == "ERROR:signature_error")) = true := by
  native_decide

end Boru.Core.FlexThm
