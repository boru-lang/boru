/-
  Boru.Core.Theorems.Newtype — a nominal newtype, and the values tagged
  with it.

  `refine Base` mints an anonymous node under `Base`, and a capitalised
  name bound to it NAMES it. The node carries no content: where a
  singleton or a union decides its members by what it was declared with,
  a newtype's members are the values TAGGED with it — the same payload,
  sitting at the newtype's node instead of its own — and nothing else. A
  plain value of the base is not a member.

  So everything about a newtype is the lattice's. A slot of the newtype
  takes a value whose node is the newtype or under it; a tagged value is
  a member of every type above its newtype, and a word that reads a
  payload reads it; the meet of a newtype with a type above it is the
  newtype, and of a tagged value with such a type, the value.

  Four things the kernel does that the rule does not say are stated here
  as the kernel has them, and marked: NUR426 (a tagged value unifies with
  any value of a type above its newtype), NUR427 (a newtype unifies only
  with a value whose own type is its base), NUR428 (tagged with a newtype
  of a type above its own, a value loses its type) and NUR429 (a type
  defined under List, Map or None is true as a condition).

  Discharged by `native_decide` over the stated domains: the installer,
  the unifier and the order directly, and the machine over the corpus
  fixture — `refineq Base` mints the anonymous node, `typeq` names it,
  and `tagq T v` is the typed bind's construction.
-/
import Boru.Core.Theorems.Counted

namespace Boru.Core.Newtype
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Corespec (fixtureDefs)

def quot (vs : List Value) : Value := .list vs false
def one (v : Value) : String := canonValues [v]
def refused : String := "ERROR:signature_error"

/-! ## The domains -/

/-- The anonymous node `refine base` mints. -/
def prefab (base : TypeId) (ident : Nat := 7001) : Value := .newtype (mintedPath base "" ident)

/-- The bindings after `name` is bound to a fresh newtype of `base`, over
    the bindings `d`. -/
def bound (d : Defs) (name : String) (base : TypeId) (ident : Nat := 7001) : Defs :=
  match TypeInstall.install d name (prefab base ident) with
  | .ok d => d
  | .error _ => []

/-- The path of the newtype `name` is bound to. -/
def pathIn (d : Defs) (name : String) : TypeId := ((d.typeNode? name).getD .none).typeOf

/-- `Pos`, a newtype of `base`; and `Q`, a newtype of `Pos`. -/
def pos (base : TypeId) : TypeId := pathIn (bound fixtureDefs "Pos" base) "Pos"
def under (base : TypeId) : TypeId :=
  let d := bound fixtureDefs "Pos" base
  pathIn (bound d "Q" (pathIn d "Pos") 7002) "Q"

/-- A scalar family's node, with payloads that sit exactly at it. -/
def families : List (TypeId × List Value) :=
  [(TInteger, [.int 5, .int 0, .int (-3)]), (TBoolean, [.bool true, .bool false])]

def builtinTypes : List TypeId := (builtinDecls.filter (!·.internal)).map (·.path)

/-- `; typeq Pos ( refineq Base ) ;`, as tokens. -/
def typeqNew (name : String) (base : Value) : List Value :=
  [.endMark, w "typeq", w name, .openParen, w "refineq", base, .closeParen, .endMark]
def tagq (name : String) (v : Value) : List Value := [.openParen, w "tagq", w name, v, .closeParen]
def defF (param ret : String) : List Value :=
  [.endMark, w "def", w "f", .openParen, w "fn",
   quot [quot [w param], quot [w ret], quot [w "n"]], .closeParen, .endMark]

/-! ## The node -/

/-- A NEWTYPE IS A NODE WITH NO CONTENT. Named, it sits under its base
    with the same number it was minted with, renders as its name, and is
    a bare type: a slot that reads a payload refuses it as it refuses the
    base — a newtype is not exempt, as a type that carries content is.
    Until it is named it renders as nothing. And what the name was
    declared with is the node itself. -/
theorem a_newtype_is_a_node_with_no_content :
    (families.all fun (base, _) =>
      let d := bound fixtureDefs "Pos" base
      let p := pathIn d "Pos"
      d.typeNode? "Pos" == some (.newtype p) && d.typeBody? "Pos" == some (.newtype p)
        && mintedParent? p == some base && mintedIdent p == 7001
        && canon (.newtype p) == "Pos" && canon (prefab base) == ""
        && (Value.newtype p).isBareTypeNode && !(Value.newtype p).isConcrete
        && rejectsTypeLiteral (.newtype p) base && rejectsTypeLiteral (.typeLit base) base
        && conforms p base && !conforms base p) = true := by
  native_decide

/-- NAMING IS IN PLACE. A binding that held the anonymous node, a value
    tagged with it, a function declared with it — each holds the NAMED
    node once it is named: there is one node, and it has a name now. A
    second name bound to it afterwards is an alias, and renames
    nothing. -/
theorem naming_is_in_place :
    (families.all fun (base, payloads) =>
      let node := prefab base
      let returning : Value :=
        .fn "g" [.mk [] [node.typeOf] 0 (.boru [] [] false none [] []) false] 9401 false
      let d0 := ((fixtureDefs.push "p" node).push "x" (.tagged node.typeOf (payloads.headD .none))).push "g" returning
      match TypeInstall.install d0 "A" node with
      | .ok d =>
        let a := pathIn d "A"
        d.top? "p" == some (.newtype a)
          && d.top? "x" == some (.tagged a (payloads.headD .none))
          && (match d.top? "g" with
              | some (.fn _ [s] _ _) => s.returns == [a]
              | _ => false)
          && leafOf a == "A"
          && (match TypeInstall.install d "B" (.newtype a) with
              | .ok d2 => pathIn d2 "B" == a && d2.top? "p" == some (.newtype a)
              | .error _ => false)
      | .error _ => false) = true := by
  native_decide

/-! ## Membership is the tag -/

/-- MEMBERSHIP IS THE TAG. A value tagged with the newtype is a member; a
    plain value of the base, of the same payload, is not. The tagged value
    is a member of everything above its newtype too — its base, and every
    type its base is under — and of no sibling newtype over the same
    base. Under a newtype OF the newtype, a value is a member of the upper
    one, and not the other way round. -/
theorem membership_is_the_tag :
    (families.all fun (base, payloads) => payloads.all fun v =>
      let p := pos base
      let q := under base
      let sibling := pathIn (bound (bound fixtureDefs "Pos" base) "Qos" base 7003) "Qos"
      (Value.tagged p v).is p && !v.is p
        && (builtinTypes.all fun t => (Value.tagged p v).is t == conforms base t)
        && !(Value.tagged sibling v).is p && !(Value.tagged p v).is sibling
        && (Value.tagged q v).is p && !(Value.tagged p v).is q) = true := by
  native_decide

/-- A TAGGED VALUE IS ITS PAYLOAD TO WHAT READS IT: it renders as the
    payload, is as true as the payload, and is equal to the payload in the
    total order. Through the machine: a word that takes an Integer takes
    one tagged with a newtype of Integer, reads its payload, and answers a
    plain Integer. -/
theorem a_tagged_value_is_its_payload :
    ((families.all fun (base, payloads) => payloads.all fun v =>
        let t : Value := .tagged (pos base) v
        canon t == canon v && coerceBoolean t == coerceBoolean v && cmp t v == .eq) &&
     ([5, 0, -3].all fun (n : Int) =>
        let prog := typeqNew "Pos" (.typeLit TInteger)
        out (prog ++ tagq "Pos" (.int n)) == ints [n] &&
        out (prog ++ [w "addq"] ++ tagq "Pos" (.int n) ++ [.int 1]) == ints [n + 1] &&
        out (prog ++ [w "negq"] ++ tagq "Pos" (.int n)) == ints [-n])) = true := by
  native_decide

/-- THROUGH THE MACHINE: a function whose parameter is of the newtype
    takes a tagged value and refuses the plain one; a function whose
    return is of the newtype hands a tagged value back and raises on the
    plain one; and the typed bind refuses a value that is not of the
    base. -/
theorem a_slot_and_a_return_of_a_newtype :
    (let prog := typeqNew "Pos" (.typeLit TInteger)
     out (prog ++ defF "n:Pos" "Any" ++ [w "f"] ++ tagq "Pos" (.int 5)) == ints [5] &&
     out (prog ++ defF "n:Pos" "Any" ++ [w "f", .int 5]) == refused &&
     out (prog ++ defF "n:Pos" "Any" ++ [w "f", w "Pos"]) == refused &&
     out (prog ++ defF "n:Any" "Pos" ++ [w "f"] ++ tagq "Pos" (.int 5)) == ints [5] &&
     out (prog ++ defF "n:Any" "Pos" ++ [w "f", .int 5]) == "ERROR:type_error" &&
     out (prog ++ defF "n:Pos" "Pos" ++ [.word { name := "f", forceVal := true }]) == "fn [[n:Pos][Pos][n]]" &&
     out (prog ++ tagq "Pos" (.str "a")) == "ERROR:fixture_not_a_member") = true := by
  native_decide

/-! ## The meet -/

/-- THE MEET WITH A NEWTYPE IS THE LATTICE'S. Against a builtin type the
    newtype is the meet where its base is under that type — it is the
    narrower — and there is none otherwise. A newtype under a newtype
    meets it as the lower; two newtypes over one base are two types, with
    no meet. -/
theorem the_meet_with_a_newtype_is_the_lattices :
    (families.all fun (base, _) =>
      let p : Value := .newtype (pos base)
      let q : Value := .newtype (under base)
      let sibling : Value :=
        .newtype (pathIn (bound (bound fixtureDefs "Pos" base) "Qos" base 7003) "Qos")
      (builtinTypes.all fun t =>
        let want := if conforms base t then some p else none
        unify p (.typeLit t) == want && unify (.typeLit t) p == want)
      && unify q p == some q && unify p q == some q && unify p p == some p
      && unify p sibling == none) = true := by
  native_decide

/-- THE MEET OF A TAGGED VALUE with its newtype, or with any type above
    it, is the value; with a type it is not under, nothing. Two values of
    one newtype meet as values do — equal payloads meet, different ones do
    not — and the same payload under two sibling newtypes does not. -/
theorem the_meet_of_a_tagged_value :
    (families.all fun (base, payloads) => payloads.all fun v =>
      let p := pos base
      let t : Value := .tagged p v
      let sibling := pathIn (bound (bound fixtureDefs "Pos" base) "Qos" base 7003) "Qos"
      unify t (.newtype p) == some t && unify (.newtype p) t == some t
        && (builtinTypes.all fun b => unify t (.typeLit b) == (if conforms base b then some t else none))
        && (payloads.all fun u => (unify t (.tagged p u)).isSome == (u == v))
        && unify t (.tagged sibling v) == none) = true := by
  native_decide

/-- THE SWAP, AND ITS UNDOING. A plain value of the base against the
    newtype is the NEWTYPE — a type, where a value went in: the value is
    not a member, and the narrower of the two types is the answer. Inside
    a typed container that answer is undone: the element is handed back
    TAGGED with the newtype, never replaced by it — so a list met with a
    typed list of the newtype is a list of members. -/
theorem the_swap_and_its_undoing :
    (families.all fun (base, payloads) =>
      let p := pos base
      (payloads.all fun v => unify v (.newtype p) == some (.newtype p)
        && retagNarrowed v (.newtype p) == .tagged p v)
      && unify (quot payloads) (.typedList (.newtype p) []) == some (quot (payloads.map (Value.tagged p ·)))
      && (payloads.map (Value.tagged p ·)).all (fun (t : Value) => t.is p)
      -- a value of another family fails the whole
      && unify (quot (payloads ++ [.str "zz"])) (.typedList (.newtype p) []) == none) = true := by
  native_decide

/-! ## Dispatch order -/

def slotSig (t : TypeId) : Sig :=
  .mk [.mk "n" t none false false false {}] [TAny] 1 (.boru [] [] false none [] []) false

/-- A NEWTYPE'S OVERLOAD IS TRIED BEFORE ITS BASE'S, and before every
    builtin of its branch; and of a newtype and one under it, the deeper
    is tried first. -/
theorem a_newtypes_overload_is_tried_first :
    (families.all fun (base, _) =>
      let p := pos base
      let q := under base
      (builtinTypes.all fun t =>
        !(t == TAny || (t.splitOn "/").headD "" == "Scalar") || Sig.order (slotSig p) (slotSig t) == .lt)
      && Sig.order (slotSig q) (slotSig p) == .lt) = true := by
  native_decide

/-! ## As the kernel has it -/

/-- AS THE KERNEL HAS IT (NUR426): A TAGGED VALUE UNIFIES WITH ANY VALUE
    OF A TYPE ABOVE ITS NEWTYPE. Two values of different types unify when
    one type is strictly under the other, and the answer is the narrower
    one's value: the payloads are not compared. So a `Pos` holding 5
    unifies with the Integer 7 — to 5 — and a slot whose pattern is 7
    takes it. Two values of ONE type are compared, as they should be. -/
theorem nur426_a_tagged_value_unifies_with_any_value_above_it :
    (([5, 0, -3].all fun (a : Int) => [5, 7, 0].all fun (b : Int) =>
        let t : Value := .tagged (pos TInteger) (.int a)
        unify t (.int b) == some t && unify (.int b) t == some t
          && (unify t (.tagged (pos TInteger) (.int b))).isSome == (a == b)) &&
     out (typeqNew "Pos" (.typeLit TInteger) ++ [w "patq"] ++ tagq "Pos" (.int 5)) == ints [1] &&
     out [w "patq", .int 5] == refused) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR427): A NEWTYPE UNIFIES ONLY WITH A VALUE
    WHOSE OWN TYPE IS ITS BASE. A plain value meets a newtype when the
    newtype is under the VALUE's type. A string sits at ProperString or
    EmptyString, under String: a newtype of String is under neither, so
    no string meets it — though the typed bind, which asks the builtin
    ancestor, tags one. An Integer does not meet a newtype of Number. And
    a newtype of List meets `Node`, above List, and not `List` itself. -/
theorem nur427_a_newtype_unifies_only_with_a_value_at_its_base :
    (let s : Value := .newtype (pos TString)
     let n : Value := .newtype (pos "Scalar/Number")
     let l : Value := .newtype (pos TList)
     [Value.str "a", .str ""].all (fun v => unify v s == none && (unify v (.typeLit TString)).isSome) &&
     unify (quot [.str "a"]) (.typedList s []) == none &&
     unify (.tagged s.typeOf (.str "a")) (.str "a") == none &&
     unify (.int 5) n == none && (unify (.int 5) (.typeLit "Scalar/Number")).isSome &&
     unify l (.typeLit TNode) == some l && unify l (.typeLit TList) == none &&
     unify (quot [.int 1]) l == none &&
     out (typeqNew "S" (.typeLit TString) ++ tagq "S" (.str "a")) == one (.str "a")) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR428): TAGGED WITH A NEWTYPE OF A TYPE ABOVE
    ITS OWN, A VALUE LOSES ITS TYPE. The typed bind asks only the builtin
    ancestor, so an Integer can be tagged with a newtype of Number. It
    then sits under Number and not under Integer: it is no Integer, no
    Integer slot takes it, and nothing on the way up renders it — it
    prints as the kernel's debug dump. Under a newtype of Number it is
    still a number to a condition; under a newtype of a type above every
    scalar family nothing reads its payload at all, and it is TRUE
    whatever it holds — zero, `false`, the empty string. -/
theorem nur428_tagged_above_its_own_type_a_value_loses_it :
    (let n := pos "Scalar/Number"
     let t : Value := .tagged n (.int 5)
     canon t == "Pos({5})" && !t.is TInteger && t.is "Scalar/Number" &&
     unify t (.typeLit TInteger) == none &&
     !coerceBoolean (.tagged n (.int 0)) && coerceBoolean t &&
     (["Any", "Scalar"].all fun top =>
        [Value.int 0, .bool false, .str ""].all fun v =>
          !coerceBoolean v && coerceBoolean (.tagged (pos top) v)) &&
     -- under a newtype of its own family, the payload is read
     !coerceBoolean (.tagged (pos TInteger) (.int 0)) &&
     !coerceBoolean (.tagged (pos TBoolean) (.bool false)) &&
     !coerceBoolean (.tagged (pos TString) (.str "")) &&
     out (typeqNew "N" (.typeLit "Scalar/Number") ++ tagq "N" (.int 5)) == "N({5})" &&
     out (typeqNew "N" (.typeLit "Scalar/Number") ++ [w "addq"] ++ tagq "N" (.int 5) ++ [.int 1]) == refused &&
     out (typeqNew "T" (.typeLit TAny) ++ tagq "T" (.int 5)) == "T({5})") = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR429): A TYPE DEFINED UNDER LIST, MAP OR NONE
    IS TRUE AS A CONDITION. A bare type has no payload to be present, and
    `Integer`, `Boolean`, `List`, `Map` and `None` are false. A newtype
    under a number or Boolean is false with them; but the test for List,
    Map and None is for the builtin node itself, and a newtype of one of
    them is true. -/
theorem nur429_a_type_defined_under_list_is_true :
    ([TInteger, TBoolean, "Scalar/Number"].all (fun base =>
        !coerceBoolean (.typeLit base) && !coerceBoolean (.newtype (pos base))) &&
     [TList, TMap, TNone].all (fun base =>
        !coerceBoolean (.typeLit base) && coerceBoolean (.newtype (pos base)))) = true := by
  native_decide

end Boru.Core.Newtype
