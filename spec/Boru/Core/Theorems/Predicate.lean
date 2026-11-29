/-
  Boru.Core.Theorems.Predicate — the declared predicate.

  `fnpred` marks a function a PREDICATE, and a capitalised name bound to
  one is a TYPE: its members are the values the function accepts. Only
  running the function says which those are — so the unifier, which runs
  nothing, ASKS: it is handed an oracle, and the machine's oracle runs the
  predicate where the question stands.

  The statements here are of two kinds, and say so. Those about the
  UNIFIER are made with an oracle of their own — a predicate given by
  arithmetic — and say what the unifier does with the answers. Those
  about the MACHINE run the predicate, through the corpus fixture:
  `fnpredq f` is the mark, `typeq Name ( fnpredq f )` the type.

  A value is put to the predicate, and the meet is the predicate's
  OUTPUT. A type is settled by the lattice, where the node sits under the
  predicate's input type. A predicate's function, met inside a shape,
  stands for its type — where the unification was begun with the
  bindings in hand.

  Seven things the kernel does that the rule does not say are stated as
  the kernel has them, and marked: NUR437 (a Boolean verdict is a value
  where the input type takes a Boolean), NUR438 (the output is used by a
  unification and not by a slot or a return), NUR439 (an error in the
  body is a silent "no"), NUR440 (a predicate inside a shape is not asked
  at a slot), NUR441 (the name of a predicate type is taken for a
  function's), NUR442 (a type directly under Function is not bound),
  NUR443 (an atom names a type only where it is a predicate type), NUR448
  (a value tagged with a predicate type is put to its predicate again).

  Discharged by `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.Bounded

namespace Boru.Core.Predicate
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Core.Negation (quot one refused node defF builtinTypes)
open Boru.Corespec (fixtureDefs)

/-! ## A predicate given by arithmetic -/

/-- A declared predicate of one Integer parameter. Its body is never run
    here: the oracles below answer for it. -/
def predOf (ident : Nat) (input : TypeId) : Value :=
  .fn "" [Sig.mk [.mk "n" input none false false false {}] [TAny] 1 (.boru [] [] false none [] []) false]
    ident true

def posPred : Value := predOf 9501 TInteger
def posNode : Value := node "Pos" posPred

/-- THE ORACLE "the Integers above 0": the candidate itself for a member.
    It knows the type the function was installed as, and is armed. -/
def posOracle : Oracle :=
  { ask := fun p c =>
      if p == posPred then (match c with | .int n => if n > 0 then some c else none | _ => none) else none
    nodeOf := fun v => if v == posPred then some posNode else none
    armed := true }

/-- An oracle whose predicate ANSWERS n+1: a normaliser. -/
def incOracle : Oracle :=
  { ask := fun p c =>
      if p == posPred then (match c with | .int n => some (.int (n + 1)) | _ => none) else none
    nodeOf := fun v => if v == posPred then some posNode else none
    armed := true }

/-- An oracle that accepts everything. -/
def yesOracle : Oracle :=
  { ask := fun _ c => some c, nodeOf := fun v => if v == posPred then some posNode else none, armed := true }

def nums : List Int := [-3, 0, 1, 2, 5, 9, 10]

/-! ## The type -/

/-- A PREDICATE TYPE IS A NODE UNDER ITS INPUT TYPE. A capitalised name
    bound to a declared predicate mints a node whose content is the
    function; it renders as its name. The node is minted under the type
    EVERY signature declares for the value it tests — and under
    `Function` where that is `Any`, or the signatures disagree, or one
    takes nothing. A function that was not declared a predicate is no
    type's body. -/
theorem a_predicate_type_is_a_node_under_its_input :
    ((match posNode with
      | .named path body => body == posPred && mintedParent? path == some TInteger
      | _ => false) &&
     canon posNode == "Pos" && posPred.isPredicateFn && posPred.isFn &&
     (match node "Any5" (predOf 9502 TAny) with
      | .named path _ => mintedParent? path == some "Type/Function"
      | _ => false) &&
     (match posPred, predOf 9503 TString with
      | .fn _ s1 _ _, .fn _ s2 _ _ =>
        predicateInput? s1 == some TInteger && predicateInput? (s1 ++ s2) == none &&
        predicateInput? (s1 ++ s1) == some TInteger && predicateInput? [] == none
      | _, _ => false) &&
     -- not declared a predicate: refused, and by its own code
     (match TypeInstall.install fixtureDefs "K" (match posPred with | .fn n s i _ => .fn n s i false | v => v) with
      | .error (code, _) => code == "def_error"
      | .ok _ => false)) = true := by
  native_decide

/-! ## The unifier asks -/

/-- A VALUE IS PUT TO THE PREDICATE, and the unifier's answer is the
    oracle's — from either side. With an oracle that knows no predicate,
    nothing is a member: the unifier decides nothing itself. -/
theorem a_value_is_put_to_the_predicate :
    (nums.all fun n =>
      let want := if n > 0 then some (Value.int n) else none
      unifyO posOracle posNode (.int n) == want && unifyO posOracle (.int n) posNode == want &&
      unifyO Oracle.silent posNode (.int n) == none &&
      unifyO posOracle posNode (.str "a") == none) = true := by
  native_decide

/-- THE MEET IS THE PREDICATE'S OUTPUT, not the candidate: a predicate
    that answers n+1 unifies 5 to 6, and a typed list of it hands back
    each element's output. -/
theorem the_meet_is_the_predicates_output :
    (unifyO incOracle posNode (.int 5) == some (.int 6) &&
     unifyO incOracle (.int 5) posNode == some (.int 6) &&
     unifyO incOracle (.typedList posPred []) (quot [.int 1, .int 2]) == some (quot [.int 2, .int 3]) &&
     unifyO posOracle (.typedList posPred []) (quot [.int 1, .int 2]) == some (quot [.int 1, .int 2])) = true := by
  native_decide

/-- AGAINST A TYPE THE LATTICE ANSWERS — no question is asked, whatever
    the oracle would say: a type at or above the predicate's input type
    leaves the node standing, any other has no meet with it, and against
    itself the node is itself. (The roots rule before it, and are not in
    the domain.) -/
theorem against_a_type_the_lattice_answers :
    ([posOracle, yesOracle, Oracle.silent].all fun o =>
      ((builtinTypes.filter fun t => t != TNone && t != TNever && t != TAbsent).all fun t =>
        let want := if conforms TInteger t then some posNode else none
        unifyO o posNode (.typeLit t) == want && unifyO o (.typeLit t) posNode == want)
      && unifyO o posNode posNode == some posNode) = true := by
  native_decide

/-- A PREDICATE'S FUNCTION STANDS FOR ITS TYPE — WHERE THE UNIFICATION IS
    ARMED. Inside a shape a predicate type's name is its content, the
    function. Begun with the bindings in hand, a unification looks the
    function up and asks the type: a typed list of it admits a list of
    members, a union with it among its alternatives admits a member.
    Begun without them, the function is a function, and no value is one —
    only the union's other alternative is left. -/
theorem a_predicates_function_stands_for_its_type_when_armed :
    (let ps : Value := .typedList posPred []
     let u : Value := .disjunct [posPred, .typeLit TString]
     unifyO posOracle ps (quot [.int 1, .int 2]) == some (quot [.int 1, .int 2]) &&
     unifyO posOracle ps (quot [.int 1, .int 0]) == none &&
     unifyO posOracle u (.int 5) == some (.int 5) && unifyO posOracle u (.int 0) == none &&
     unifyO posOracle u (.str "a") == some (.str "a") &&
     unifyO posOracle.unarmed ps (quot [.int 1, .int 2]) == none &&
     unifyO posOracle.unarmed u (.int 5) == none &&
     unifyO posOracle.unarmed u (.str "a") == some (.str "a") &&
     -- the TYPE answers either way: it carries what it needs
     unifyO posOracle.unarmed posNode (.int 5) == some (.int 5)) = true := by
  native_decide

/-- A SLOT'S QUESTION: is this value a member. A value is first held to
    the predicate's input type — whatever the oracle would say of it —
    and then put to the predicate. A type is no member, but for the node
    itself. -/
theorem a_slots_question :
    ((nums.all fun n => memberMatchO posOracle posNode (.int n) == decide (n > 0)) &&
     !memberMatchO yesOracle posNode (.str "a") && memberMatchO yesOracle posNode (.int 0) &&
     !memberMatchO posOracle posNode (.typeLit TInteger) &&
     memberMatchO posOracle posNode posNode) = true := by
  native_decide

/-! ## The machine runs the predicate -/

/-- `( fnpredq ( fn [q [q inp ] [q ret ] [q body… ] ] ) )` and
    `; typeq Name … ;`, as tokens. -/
def predTok (inp ret : String) (body : List Value) : List Value :=
  [.openParen, w "fnpredq", .openParen, w "fn", quot [quot [w inp], quot [w ret], quot body], .closeParen, .closeParen]
def typeqPred (name inp : String) (body : List Value) : List Value :=
  [.endMark, w "typeq", w name] ++ predTok inp "Any" body ++ [.endMark]

/-- The body "n is above 0", and the same with the value convention. -/
def above0 : List Value := [w "unifyq", w "n", .openParen, w "gtq", .int 0, .typeLit TInteger, .closeParen]
def above0Value : List Value := [w "ifq", quot above0, quot [w "n"], quot [.none]]

def pos : List Value := typeqPred "Pos" "n:Integer" above0
def bool (b : Bool) : String := one (.bool b)

/-- MEMBERSHIP IS WHAT THE BODY ANSWERS. `true` and `false` are "a
    member" and "no member"; with the value convention the body hands the
    value back, or `none`. A value the parameter does not take is no
    member, and no body runs. The meet with a member is the member. A
    declared return is not enforced on the run: declared Integer, a
    `none` is the verdict. -/
theorem membership_is_what_the_body_answers :
    ((nums.all fun n =>
        out (pos ++ [w "unifyq", .int n, w "Pos"]) == bool (decide (n > 0)) &&
        out (typeqPred "Pos" "n:Integer" above0Value ++ [w "unifyq", .int n, w "Pos"]) == bool (decide (n > 0))) &&
     out (pos ++ [w "unifyq", .str "a", w "Pos"]) == bool false &&
     out (pos ++ [w "meetq", .int 5, w "Pos"]) == ints [5] &&
     out (pos ++ [w "meetq", w "Pos", .typeLit TInteger]) == "Pos" &&
     out (pos ++ [w "Pos"]) == "Pos" &&
     out ([.endMark, w "typeq", w "Pos"] ++ predTok "n:Integer" "Integer" above0Value
            ++ [.endMark, w "unifyq", .int 0, w "Pos"]) == bool false) = true := by
  native_decide

/-- A SLOT AND A RETURN OF A PREDICATE TYPE take a member and refuse what
    the predicate refuses; its overload is tried before its input type's.
    THE TYPED BIND runs the predicate and binds its output, tagged with
    the type: the value is still an Integer, and a member. -/
theorem a_slot_a_return_and_the_typed_bind :
    (out (pos ++ defF "n:Pos" "Any" ++ [w "f", .int 5]) == ints [5] &&
     out (pos ++ defF "n:Pos" "Any" ++ [w "f", .int 0]) == refused &&
     out (pos ++ defF "n:Pos" "Any" ++ [w "f", .str "a"]) == refused &&
     out (pos ++ defF "n:Any" "Pos" ++ [w "f", .int 5]) == ints [5] &&
     out (pos ++ defF "n:Any" "Pos" ++ [w "f", .int 0]) == "ERROR:type_error" &&
     out (pos ++ defF "n:Pos" "Pos" ++ [.word { name := "f", forceVal := true }]) == "fn [[n:Pos][Pos][n]]" &&
     out (pos ++ [w "tagq", w "Pos", .int 5]) == ints [5] &&
     out (pos ++ [w "tagq", w "Pos", .int 0]) == "ERROR:fixture_not_a_member" &&
     out (pos ++ [w "addq", .openParen, w "tagq", w "Pos", .int 5, .closeParen, .int 1]) == ints [6]) = true := by
  native_decide

/-- THE BODY READS THE BINDINGS OF THE MOMENT IT IS ASKED, and what it
    binds ends with the run. -/
theorem the_body_runs_against_the_bindings_of_the_moment :
    (let big := typeqPred "Big" "n:Integer" [w "unifyq", w "n", .openParen, w "gtq", w "lim", .typeLit TInteger, .closeParen]
     let lim (k : Int) : List Value := [.endMark, w "def", w "lim", .int k, .endMark]
     out (lim 3 ++ big ++ [w "unifyq", .int 5, w "Big"]) == bool true &&
     out (lim 3 ++ big ++ lim 10 ++ [w "unifyq", .int 5, w "Big"]) == bool false &&
     out ([.endMark, w "def", w "seen", .int 1] ++
          typeqPred "D" "n:Integer" [w "def", w "seen", w "n", .endMark, .bool true] ++
          [w "unifyq", .int 5, w "D", w "seen"]) == canonValues [.bool true, .int 1]) = true := by
  native_decide

/-- A FUNCTION PUT TO A PREDICATE IS DATA. The candidate reaches the body
    as it stands and nothing steps it: a predicate over functions accepts
    a function value without calling it — through a named parameter, and
    through an unnamed one, whose argument is the frame's stack data and
    is discarded at its close. -/
theorem a_function_put_to_a_predicate_is_data :
    (let negqV : List Value := [.openParen, .word { name := "negq", forceVal := true }, .closeParen]
     out (typeqPred "Pr" "n:Function" [.bool true] ++ [w "unifyq"] ++ negqV ++ [w "Pr"]) == bool true &&
     out (typeqPred "Pr" "n:Any" [.bool true] ++ [w "unifyq"] ++ negqV ++ [w "Pr"]) == bool true &&
     out (typeqPred "Pr" "Any" [.bool true] ++ [w "unifyq"] ++ negqV ++ [w "Pr"]) == bool true &&
     out (typeqPred "Pr" "n:Any" [.bool true]
            ++ [.endMark, w "def", w "f", .openParen, w "fn",
                quot [quot [w "n:Pr"], quot [w "Any"], quot [.str "in"]], .closeParen, .endMark,
                w "f", .word { name := "negq", forceVal := true }]) == one (.str "in")) = true := by
  native_decide

/-! ## As the kernel has it -/

/-- AS THE KERNEL HAS IT (NUR437): A BOOLEAN IS A VALUE WHERE THE INPUT
    TYPE TAKES ONE. `false` is "no member" only where the predicate's
    parameter does not admit a Boolean. Over `Any` the Boolean the body
    answers is its OUTPUT: every candidate is a member, the meet is the
    Boolean, and the typed bind binds it. Over Integer the same body
    refuses. With the value convention the predicate over `Any` refuses
    as it should. -/
theorem nur437_a_boolean_is_a_value_where_the_input_takes_one :
    (let isFive : List Value := [w "unifyq", w "n", .int 5]
     let any5 := typeqPred "Five" "n:Any" isFive
     let int5 := typeqPred "Five" "n:Integer" isFive
     out (any5 ++ [w "unifyq", .str "a", w "Five"]) == bool true &&
     out (any5 ++ [w "unifyq", .int 6, w "Five"]) == bool true &&
     out (any5 ++ [w "meetq", .int 6, w "Five"]) == bool false &&
     out (any5 ++ [w "tagq", w "Five", .int 5]) == bool true &&
     out (any5 ++ defF "n:Five" "Any" ++ [w "f", .int 6]) == ints [6] &&
     out (int5 ++ [w "unifyq", .int 6, w "Five"]) == bool false &&
     out (int5 ++ [w "unifyq", .int 5, w "Five"]) == bool true &&
     out (typeqPred "Five" "n:Any" [w "ifq", quot isFive, quot [w "n"], quot [.none]]
            ++ [w "unifyq", .str "a", w "Five"]) == bool false) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR438): THE OUTPUT IS USED BY A UNIFICATION AND
    NOT BY A SLOT. A predicate that answers n+1: the meet of 5 with its
    type is 6, the typed bind binds 6, a typed list of it hands back the
    outputs — and a slot of the type binds the ARGUMENT, and a return of
    it hands back the value as it was. At the unifier, the two questions
    are the two functions: the meet is the oracle's output, membership
    its yes. -/
theorem nur438_the_output_is_used_by_a_unification_and_not_by_a_slot :
    (let inc := typeqPred "Inc" "n:Integer" [w "addq", w "n", .int 1]
     out (inc ++ [w "meetq", .int 5, w "Inc"]) == ints [6] &&
     out (inc ++ [w "tagq", w "Inc", .int 5]) == ints [6] &&
     out (inc ++ [w "meetq", quot [.int 1, .int 2], .typedList (w "Inc") []]) == one (quot [.int 2, .int 3]) &&
     out (inc ++ defF "n:Inc" "Any" ++ [w "f", .int 5]) == ints [5] &&
     out (inc ++ defF "n:Any" "Inc" ++ [w "f", .int 5]) == ints [5] &&
     unifyO incOracle posNode (.int 5) == some (.int 6) && memberMatchO incOracle posNode (.int 5)) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR439): AN ERROR IN THE BODY IS A SILENT "NO".
    A predicate whose body raises refuses every value it is asked about —
    `false`, no meet, a signature that does not match — and only the
    typed bind reports the error. A body that leaves two values, or none,
    is an error of the run and is read the same way. -/
theorem nur439_an_error_in_the_body_is_a_silent_no :
    (let bad := typeqPred "Bad" "n:Integer" [w "boomq", .int 1]
     out (bad ++ [w "unifyq", .int 5, w "Bad"]) == bool false &&
     out (bad ++ [w "meetq", .int 5, w "Bad"]) == "ERROR:fixture_no_meet" &&
     out (bad ++ defF "n:Bad" "Any" ++ [w "f", .int 5]) == refused &&
     out (bad ++ [w "tagq", w "Bad", .int 5]) == "ERROR:fixture_boom" &&
     out (typeqPred "Two" "n:Integer" [w "n", w "n"] ++ [w "unifyq", .int 5, w "Two"]) == bool false &&
     out (typeqPred "Nil" "n:Integer" [] ++ [w "unifyq", .int 5, w "Nil"]) == bool false) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR440): A PREDICATE INSIDE A SHAPE IS NOT ASKED
    AT A SLOT. A slot's question is put without the bindings in hand, so
    a predicate's function inside a union or a typed list is not looked
    up. A named union over a predicate unifies with a member — and as a
    slot's or a return's declaration admits none; its other alternative
    is asked as ever. -/
theorem nur440_a_predicate_inside_a_shape_is_not_asked_at_a_slot :
    (let u := node "U" (.disjunct [posPred, .typeLit TString])
     let ps := node "Ps" (.typedList posPred [])
     unifyO posOracle u (.int 5) == some (.int 5) && !memberMatchO posOracle u (.int 5) &&
     memberMatchO posOracle u (.str "a") &&
     (unifyO posOracle ps (quot [.int 1, .int 2])).isSome && !memberMatchO posOracle ps (quot [.int 1, .int 2]) &&
     (let prog := pos ++ [w "typeq", w "U", .disjunct [w "Pos", .typeLit TString], .endMark]
      out (prog ++ [w "unifyq", .int 5, w "U"]) == bool true &&
      out (prog ++ defF "n:U" "Any" ++ [w "f", .int 5]) == refused &&
      out (prog ++ defF "n:U" "Any" ++ [w "f", .str "a"]) == one (.str "a") &&
      out (prog ++ defF "n:Any" "U" ++ [w "f", .int 5]) == "ERROR:type_error")) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR441): THE NAME OF A PREDICATE TYPE IS TAKEN
    FOR A FUNCTION'S. The kernel's dispatch lookup gathers the functions
    a name's bindings hold, and a predicate type's binding holds one. So
    the installer, which will not bind a function's name, refuses to
    define the type again — where a bounded scalar's name is redefined —
    and the plan walk stops at the name as at a function word: a group
    written after it is never evaluated, where the same group written
    before it is. -/
theorem nur441_the_name_of_a_predicate_type_is_taken_for_a_functions :
    (let group : List Value := [.openParen, w "addq", .int 2, .int 3, .closeParen]
     (let d : Defs := Boru.Core.Negation.installed "Pos" posPred
      Defs.looksUpAsFn d "Pos" && (Defs.lookup? d "Pos").isNone) &&
     out (pos ++ [w "typeq", w "Pos", .int 1, .endMark, w "Pos"]) == "ERROR:type_error" &&
     out (pos ++ pos) == "ERROR:type_error" &&
     out ([.endMark, w "typeq", w "Big", .openParen, w "gtq", .int 10, .typeLit TInteger, .closeParen, .endMark,
           w "typeq", w "Big", .openParen, w "gtq", .int 20, .typeLit TInteger, .closeParen, .endMark,
           w "unifyq", .int 15, w "Big"]) == bool false &&
     out (pos ++ [w "meetq"] ++ group ++ [w "Pos"]) == ints [5] &&
     out (pos ++ [w "meetq", w "Pos"] ++ group) == refused &&
     out (pos ++ [w "meetq", w "Pos", .parenExpr [w "addq", .int 2, .int 3]]) == ints [5]) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR442): A TYPE DIRECTLY UNDER `Function` IS NOT
    BOUND. The definition install tells a function by a value's PARENT;
    a bare type minted directly under `Function` — a newtype of it, a
    predicate type with no one input type — is taken for a function with
    nothing to install, and the name is not bound: the older binding still
    shows. A type one step further down is bound. A PARAMETER handed one
    is not bound either — the body reads the caller's variable, 2 — and
    the call's close unbinds a name it never bound: the caller's variable
    is 1 again. -/
theorem nur442_a_type_under_function_is_not_bound :
    (let fnType : List Value :=
       [.endMark, w "typeq", w "T", .openParen, w "refineq", .typeLit "Type/Function", .closeParen, .endMark]
     let x1 : List Value := [w "def", w "x", .int 1, .endMark]
     (Value.newtype (mintedPath "Type/Function" "T" 1)).bindsNothing &&
     !(Value.newtype (mintedPath TInteger "T" 1)).bindsNothing &&
     !(Value.newtype (mintedPath (mintedPath "Type/Function" "T" 1) "Q" 2)).bindsNothing &&
     (node "Any5" (predOf 9502 TAny)).bindsNothing && !posNode.bindsNothing &&
     !(Value.typeLit "Type/Function").bindsNothing &&
     out (fnType ++ [w "T"]) == "T" &&
     out (fnType ++ x1 ++ [w "def", w "x", w "T", .endMark, w "x"]) == ints [1] &&
     out (pos ++ x1 ++ [w "def", w "x", w "Pos", .endMark, w "x"]) == "Pos" &&
     out (fnType ++ [w "def", w "n", .int 1, .endMark] ++ defF "n:Any" "Any" ++ [w "f", w "T"]) == ints [1] &&
     out (fnType ++ [w "def", w "n", .int 1, .endMark, w "def", w "n", .int 2] ++ defF "n:Any" "Any"
            ++ [w "f", w "T", .endMark, w "n"]) == ints [2, 1]) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR443): AN ATOM NAMES A TYPE ONLY WHERE IT IS A
    PREDICATE TYPE. A shape resolved before a type is declared keeps the
    type's name as an atom. Where the unification is armed, an atom that
    names a predicate type is looked up and stands for it — alone, or
    inside a shape — and one that names any other type is an atom, which
    no Integer unifies with. Begun without the bindings, no atom is
    looked up. -/
theorem nur443_an_atom_names_only_a_predicate_type :
    (let atomOracle : Oracle :=
       { posOracle with nodeOf := fun v => if v == posPred || v == .atom "Pos" then some posNode else none }
     let bigDefs : Defs := Boru.Core.Negation.installed "Big" (.bounded TInteger (some (.int 10)) false none false)
     let posDefs : Defs := Boru.Core.Negation.installed "Pos" posPred
     unifyO atomOracle (.atom "Pos") (.int 5) == some (.int 5) &&
     unifyO atomOracle (.atom "Pos") (.int 0) == none &&
     unifyO atomOracle (quot [.atom "Pos"]) (quot [.int 5]) == some (quot [.int 5]) &&
     unifyO atomOracle (.atom "Other") (.int 5) == none &&
     unifyO atomOracle.unarmed (.atom "Pos") (.int 5) == none &&
     Defs.predicateNode? posDefs (.atom "Pos") == some posNode &&
     Defs.predicateNode? bigDefs (.atom "Big") == none &&
     Defs.predicateNode? posDefs (.atom "Nope") == none &&
     -- through the machine: a list resolved BEFORE the type was declared
     (let early : List Value :=
        [.endMark, w "def", w "a", .openParen, w "meetq", quot [w "Pos"], quot [w "Pos"], .closeParen, .endMark]
      out (early ++ [w "typeq", w "Pos"] ++ predTok "n:Integer" "Any" [.bool true]
             ++ [.endMark, w "unifyq", w "a", quot [.int 5]]) == bool true &&
      out (early ++ [w "typeq", w "Pos", .openParen, w "gtq", .int 0, .typeLit TInteger, .closeParen,
                     .endMark, w "unifyq", w "a", quot [.int 5]]) == bool false)) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR448): A VALUE TAGGED WITH A PREDICATE TYPE IS
    PUT TO ITS PREDICATE AGAIN. A value the typed bind tagged with a
    predicate type is a member of every type above it. Where it meets one
    — a bare type its own type is under, alone, among a union's
    alternatives, or as a typed list's child — the kernel walks from the
    MORE SPECIFIC type, the value's own, and that type's rule runs the
    predicate over the value: the answer is the predicate's output for
    what is already its output, and nothing where the predicate refuses
    it. `Any` folds first, and a value against a value is no membership
    question — which is how the rule reads a BOUNDED SCALAR too: the pair
    is settled by the lattice, the tagged value is the answer, and the
    bounds are never read. The node carries the rule, so the answer is the same
    whether or not the unification was begun with the bindings, and
    whatever became of the type's name. -/
theorem nur448_a_tagged_value_is_put_to_its_predicate_again :
    (let path : TypeId := match posNode with | .named p _ => p | _ => ""
     let tagged (n : Int) : Value := .tagged path (.int n)
     -- the oracles read the candidate's payload: it arrives tagged
     let at' (o : Oracle) : Oracle :=
       { o with ask := fun p c => (o.ask p c.untag).map fun r => if r == c.untag then c else r
                typeAt := fun p => if p == path then some posNode else none }
     -- a normaliser: n+1 again
     (nums.all fun n =>
        unifyO (at' incOracle) (tagged n) (.typeLit TInteger) == some (.int (n + 1)) &&
        unifyO (at' incOracle) (.typeLit TInteger) (tagged n) == some (.int (n + 1)) &&
        unifyO (at' incOracle) (tagged n) (.typeLit "Scalar/Number") == some (.int (n + 1)) &&
        unifyO (at' incOracle) (tagged n) (.disjunct [.typeLit TString, .typeLit TInteger]) == some (.int (n + 1)) &&
        unifyO (at' incOracle) (quot [tagged n]) (.typedList (.typeLit TInteger) []) == some (quot [.int (n + 1)]) &&
        -- armed or not
        unifyO (at' incOracle).unarmed (tagged n) (.typeLit TInteger) == some (.int (n + 1)) &&
        -- `Any` folds first; a value against a value asks nothing; a type
        -- the value's is not under has no meet
        unifyO (at' incOracle) (tagged n) (.typeLit TAny) == some (tagged n) &&
        unifyO (at' incOracle) (tagged n) (.int n) == some (tagged n) &&
        unifyO (at' incOracle) (tagged n) (.typeLit TString) == none &&
        -- against a bounded scalar over a type above it: the value, and
        -- the bounds are never read — every `n` here is below 100
        unifyO (at' incOracle) (tagged n) (.bounded TInteger (some (.int 100)) false none false) == some (tagged n) &&
        unifyO (at' incOracle) (.bounded TInteger (some (.int 100)) false none false) (tagged n) == some (tagged n) &&
        unifyO incOracle (tagged n) (.bounded TInteger (some (.int 100)) false none false) == none &&
        unifyO (at' incOracle) (tagged n) (.bounded TString (some (.str "a")) false none false) == none &&
        -- a predicate that refuses the value: no meet with its own base
        unifyO (at' posOracle) (tagged n) (.typeLit TInteger) == (if n > 0 then some (tagged n) else none) &&
        -- where no node is known at the path, the lattice answers
        unifyO incOracle (tagged n) (.typeLit TInteger) == some (tagged n) &&
        unifyO Oracle.silent (tagged n) (.typeLit TInteger) == some (tagged n)) &&
     -- the installer records the node, and unbinding the name keeps it
     (let d : Defs := Boru.Core.Negation.installed "Pos" posPred
      d.predicateAt? path == some posNode && (d.pop "Pos").predicateAt? path == some posNode &&
      (fixtureDefs.predicateAt? path).isNone) &&
     -- through the machine
     (let inc := [.endMark, w "typeq", w "Inc"] ++ predTok "n:Integer" "Any" [w "addq", w "n", .int 1] ++ [.endMark]
      let tag : List Value := [.openParen, w "tagq", w "Inc", .int 0, .closeParen]
      out (inc ++ [w "tagq", w "Inc", .int 0]) == ints [1] &&
      out (inc ++ [w "meetq"] ++ tag ++ [.typeLit TInteger]) == ints [2] &&
      out (inc ++ [w "meetq", .typeLit TInteger] ++ tag) == ints [2] &&
      out (inc ++ [w "meetq"] ++ tag ++ [.typeLit TAny]) == ints [1] &&
      out (inc ++ [.endMark, w "def", w "x"] ++ tag ++ [.endMark, w "undef", w "Inc", .endMark,
                   w "meetq", w "x", .typeLit TInteger]) == ints [2])) = true := by
  native_decide

end Boru.Core.Predicate
