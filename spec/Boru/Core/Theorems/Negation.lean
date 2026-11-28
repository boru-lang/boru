/-
  Boru.Core.Theorems.Negation — the complement of a type.

  `tnot T` is a type: its members are the values `T` does not admit. The
  complement of `Never` is `Any`, and of `Any` `Never`; the complement of
  a complement is the type it began with.

  A VALUE is a member exactly when it does not unify with the inner type,
  and the meet is then the value. A TYPE cannot be carved: one wholly
  inside the inner type has no meet with the complement, and any other is
  handed back whole. `Any` leaves the complement standing.

  A name bound to a complement is a minted node, like a union's: its
  members and its meets are the complement's.

  Four things the kernel does that the rule does not say are stated here
  as the kernel has them, and marked: NUR430 (two complements have no
  meet of their own), NUR431 (the complement of a literal excludes its
  whole type from a type), NUR432 (a name inside a complement is neither
  resolved nor rendered) and NUR411, which a complement shares with a
  union (a lowercase name bound to one, as a declaration, constrains
  nothing).

  Discharged by `native_decide` over the stated domains: the unifier and
  the installer directly, and the machine over the corpus fixture —
  `notq T` is the kernel's `tnot`.
-/
import Boru.Core.Theorems.Counted

namespace Boru.Core.Negation
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Corespec (fixtureDefs)

def quot (vs : List Value) : Value := .list vs false
def one (v : Value) : String := canonValues [v]
def refused : String := "ERROR:signature_error"

/-! ## The domains -/

/-- Inner types: bare types, literals, a union, a typed list. -/
def inners : List Value :=
  [.typeLit TInteger, .typeLit TString, .typeLit "Scalar/Number", .typeLit TNone, .int 5, .str "a",
   .disjunct [.typeLit TInteger, .typeLit TString], .typedList (.typeLit TInteger) []]

/-- The inner types that are a bare builtin. -/
def bareInners : List TypeId := [TInteger, TString, "Scalar/Number", TBoolean, TList]

def values : List Value :=
  [.int 5, .int 6, .str "a", .str "", .bool true, .none, quot [.int 1], quot [.str "x"], quot [],
   .map [("a", .int 1)] false]

def builtinTypes : List TypeId := (builtinDecls.filter (!·.internal)).map (·.path)

/-- The bindings after `name` is installed as a type over `body`, and the
    node it is bound to. -/
def installed (name : String) (body : Value) : Defs :=
  match TypeInstall.install fixtureDefs name body with
  | .ok d => d
  | .error _ => []
def node (name : String) (body : Value) : Value := ((installed name body).typeNode? name).getD .none

/-- `( notq v )`, `; typeq Name body ;` and `; def f ( fn … ) ;`, as
    tokens. -/
def notq (v : Value) : List Value := [.openParen, w "notq", v, .closeParen]
def typeqNot (name : String) (inner : Value) : List Value :=
  [.endMark, w "typeq", w name] ++ notq inner ++ [.endMark]
def defF (param ret : String) : List Value :=
  [.endMark, w "def", w "f", .openParen, w "fn",
   quot [quot [w param], quot [w ret], quot [w "n"]], .closeParen, .endMark]

/-! ## The complement -/

/-- THE COMPLEMENT OF A TYPE IS A TYPE. It renders as `tnot` and the inner
    type — a compound inner type in parentheses — and it is a type with a
    payload, under `Type/Negation`. The complement of `Never` is `Any` and
    of `Any` `Never`; a double negation is the inner type; and the
    complement of a NAMED type that carries content is the complement of
    the content. -/
theorem the_complement_of_a_type_is_a_type :
    (negateType (.typeLit TNever) == .typeLit TAny && negateType (.typeLit TAny) == .typeLit TNever &&
     (inners.all fun i =>
        let n := negateType i
        n == .negation i && n.isType && n.isConcrete && !n.isPlain && n.typeOf == "Type/Negation"
          && negateType n == i
          && negateType (node "Foo" i) == n) &&
     canon (negateType (.typeLit TInteger)) == "tnot Integer" &&
     canon (negateType (.int 5)) == "tnot 5" &&
     canon (negateType (.disjunct [.typeLit TInteger, .typeLit TString])) == "tnot (Integer tor String)" &&
     canon (.negation (.negation (.typeLit TInteger))) == "tnot (tnot Integer)" &&
     coerceBoolean (negateType (.typeLit TInteger))) = true := by
  native_decide

/-! ## The meet -/

/-- A VALUE IS A MEMBER EXACTLY WHEN THE INNER TYPE REFUSES IT, and the
    meet with a member is the value — from either side. -/
theorem a_value_is_a_member_exactly_when_the_inner_type_refuses_it :
    (inners.all fun i => values.all fun v =>
      let want := if unifies i v then none else some v
      unify (.negation i) v == want && unify v (.negation i) == want) = true := by
  native_decide

/-- A TYPE IS NOT CARVED. Against a bare builtin type, the complement of a
    bare builtin has no meet where the type is the inner type or under
    it; any other type — one outside it, one above it, one that only
    overlaps it — is handed back whole. `Any` leaves the complement
    standing; `None` and `Never` are outside every such inner type, and
    the complement rules before the roots do. From either side. -/
theorem a_type_is_not_carved :
    (bareInners.all fun i => builtinTypes.all fun t =>
      let neg : Value := .negation (.typeLit i)
      let want : Option Value :=
        if t == TAny then some neg else if conforms t i then none else some (.typeLit t)
      unify neg (.typeLit t) == want && unify (.typeLit t) neg == want) = true := by
  native_decide

/-- AGAINST A UNION THE UNION'S RULE COMES FIRST: alternative by
    alternative, each against the complement — so the alternatives the
    inner type refuses survive. And against the complement of a UNION a
    type is not tested for being inside it: it passes whole. -/
theorem against_a_union_the_unions_rule_comes_first :
    (let u : Value := .disjunct [.typeLit TInteger, .typeLit TString]
     unify (.negation (.typeLit TInteger)) u == some (.typeLit TString) &&
     unify u (.negation (.typeLit TInteger)) == some (.typeLit TString) &&
     unify (.negation (.typeLit TBoolean)) u == some u &&
     builtinTypes.all (fun t => t == TAny || unify (.negation u) (.typeLit t) == some (.typeLit t))) = true := by
  native_decide

/-! ## A named complement -/

/-- A NAMED COMPLEMENT IS A NODE WHOSE CONTENT IS THE COMPLEMENT. It is
    minted under `Type/Negation` and renders as its name. A value is a
    member exactly when it is a member of the complement; a type is not,
    but for the node itself. Its meet with a value or a builtin type is
    the complement's — so the answer never carries the name — and with
    itself it is itself. -/
theorem a_named_complement :
    (inners.all fun i =>
      let neg : Value := .negation i
      let n := node "NotInt" neg
      (match n with
       | .named path body => body == neg && mintedParent? path == some "Type/Negation"
       | _ => false)
      && canon n == "NotInt"
      && (values.all fun v => memberMatch n v == (unify neg v).isSome)
      && memberMatch n n && (builtinTypes.all fun t => t == TNone || !memberMatch n (.typeLit t))
      && ((values ++ builtinTypes.map Value.typeLit).all fun x =>
            unify n x == unify neg x && unify x n == unify neg x)
      && unify n n == some n) = true := by
  native_decide

/-- THROUGH THE MACHINE: `notq` builds the complement; a function whose
    parameter is of a named complement takes a member and refuses a value
    of the inner type; and a function whose return is of it hands a member
    back and raises on a value of the inner type. -/
theorem a_slot_and_a_return_of_a_named_complement :
    (let prog := typeqNot "NotInt" (.typeLit TInteger)
     out (notq (.typeLit TInteger)) == "tnot Integer" &&
     out (notq (.typeLit TAny)) == "Never" &&
     out ([.openParen, w "notq"] ++ notq (.typeLit TInteger) ++ [.closeParen]) == "Integer" &&
     out (prog ++ [w "NotInt"]) == "NotInt" &&
     out (prog ++ defF "n:NotInt" "Any" ++ [w "f", .str "a"]) == one (.str "a") &&
     out (prog ++ defF "n:NotInt" "Any" ++ [w "f", .int 5]) == refused &&
     out (prog ++ defF "n:Any" "NotInt" ++ [w "f", .str "a"]) == one (.str "a") &&
     out (prog ++ defF "n:Any" "NotInt" ++ [w "f", .int 5]) == "ERROR:type_error" &&
     out (prog ++ defF "n:NotInt" "NotInt" ++ [.word { name := "f", forceVal := true }])
       == "fn [[n:NotInt][NotInt][n]]") = true := by
  native_decide

/-! ## As the kernel has it -/

/-- AS THE KERNEL HAS IT (NUR430): TWO COMPLEMENTS HAVE NO MEET OF THEIR
    OWN. A complement is a VALUE to another complement's rule — it has a
    payload — and is tested for unifying with the other's inner type. It
    does, as a type outside that type, and so the pair has no meet:
    `tnot Integer` and `tnot String` do not unify, though `true` is a
    member of both. Only against ITSELF does a complement meet — there
    the inner type refuses it. -/
theorem nur430_two_complements_have_no_meet_of_their_own :
    (let a : Value := .negation (.typeLit TInteger)
     let b : Value := .negation (.typeLit TString)
     unify a b == none && unify b a == none &&
     unify a (.bool true) == some (.bool true) && unify b (.bool true) == some (.bool true) &&
     unify a a == some a && unify b b == some b) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR431): THE COMPLEMENT OF A LITERAL EXCLUDES
    ITS WHOLE TYPE FROM A TYPE. A type is refused when it is inside the
    inner type, and "inside" is read off the inner type's NODE. A
    literal's node is its type's; a typed list's is List. So the
    complement of 5 has no meet with `Integer` — though it admits every
    Integer but one — and the complement of a list of Integers has none
    with `List`. A type above the literal's passes. -/
theorem nur431_the_complement_of_a_literal_excludes_its_whole_type :
    (let notFive : Value := .negation (.int 5)
     let notInts : Value := .negation (.typedList (.typeLit TInteger) [])
     unify notFive (.typeLit TInteger) == none &&
     unify notFive (.int 6) == some (.int 6) && unify notFive (.int 5) == none &&
     unify notFive (.typeLit "Scalar/Number") == some (.typeLit "Scalar/Number") &&
     unify notInts (.typeLit TList) == none &&
     unify notInts (quot [.str "x"]) == some (quot [.str "x"])) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR432): A NAME INSIDE A COMPLEMENT IS NEITHER
    RESOLVED NOR RENDERED. The names inside two shapes are resolved before
    the shapes are unified — a type's name to the type, any other to an
    atom — and the resolution does not enter a complement. So the
    complement of a list that holds a name still holds the WORD, which no
    resolved list unifies with: the list is a member of its own
    complement, as `[5]` is of the complement of `[Number]` written with
    the name. And a complement prints its inner type as the engine's
    debug print does: the name reads `word(foo)`. -/
theorem nur432_a_name_inside_a_complement_is_not_resolved :
    (let foo : Value := quot [w "foo"]
     let num : Value := quot [w "Number"]
     -- the list unifies with itself, and with its own complement
     (unify foo foo).isSome && (unify (.negation foo) foo).isSome &&
     (unify num (quot [.int 5])).isSome && (unify (.negation num) (quot [.int 5])).isSome &&
     -- where nothing is left to resolve, the complement refuses it
     unify (.negation (quot [.typeLit "Scalar/Number"])) (quot [.int 5]) == none &&
     unify (.negation (quot [.int 1])) (quot [.int 1]) == none &&
     canon (.negation foo) == "tnot [word(foo)]" &&
     canon (.negation (quot [.int 1, .str "a"])) == "tnot [1 'a']") = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR411): A LOWERCASE NAME BOUND TO A COMPLEMENT,
    AS A DECLARATION, CONSTRAINS NOTHING. Read as a return's declaration,
    such a name is `Any` with no pattern — where the complement under a
    TYPE's name is enforced. -/
theorem nur411_a_value_bound_to_a_complement_constrains_nothing :
    (let neg : Value := .negation (.typeLit TInteger)
     FnSpec.boundType (fixtureDefs.push "nt" neg) "nt" == some (TAny, none) &&
     (let prog := [.endMark, w "def", w "nt"] ++ notq (.typeLit TInteger) ++ defF "n:Any" "nt"
      out (prog ++ [w "f", .int 5]) == ints [5] &&
      out (prog ++ [.word { name := "f", forceVal := true }]) == "fn [[n:Any][Any][n]]")) = true := by
  native_decide

end Boru.Core.Negation
