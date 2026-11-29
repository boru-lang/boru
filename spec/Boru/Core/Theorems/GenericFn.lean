/-
  Boru.Core.Theorems.GenericFn — a generic function, and its calls.

  `gen [T ...] fn [...]`: `fn` takes the type parameters a `gen` left
  pending. The specification is read while they are bound, so a slot
  `x:T` is typed by the parameter's placeholder; then they are unbound,
  and the parameters ride the function. A slot of a parameter takes what
  the parameter's BOUND takes — with no bound, any value.

  EACH CALL INFERS WHAT ITS PARAMETERS STAND FOR, from its arguments, and
  binds each as a type for the body. The frame's close unbinds them.

  The theorems state that, and beside it what the kernel does that a
  reader would not expect — each marked with its record, as the kernel
  has it and not as it should be:

  * NUR485 — evidence that disagrees binds the parameter to the type
    `Disjunct`;
  * NUR486 — a slot of a parameter with no bound refuses a type;
  * NUR487 — a parameter with no evidence is not bound, and its default
    is never used;
  * NUR488 — a function that was never bound is applied without its
    type parameters;
  * NUR489 — a type shape a body leaves is resolved after its frame;
  * NUR490 — a signature with a parameter's slot is tried first;
  * NUR492 — a typed container at a typed-container slot arrives empty.

  One the specification does not reproduce: NUR491, a crash.

  They run the machine over the corpus fixture and are discharged by
  `native_decide`.
-/
import Boru.Core.Theorems.Generic

namespace Boru.Core.GenericFn
open Boru.Core
open Boru.Core.Counted (w ws outWith out)
open Boru.Core.Negation (quot)
open Boru.Core.GenericT (entry)

/-! ## The programs -/

def tAny : Value := .typeLit TAny
def tInt : Value := .typeLit TInteger

/-- One signature of a specification: parameters, returns, a body. -/
def sig (params returns body : List Value) : List Value := [quot params, quot returns, quot body]

/-- `def name ( genq [q params ] fn [q spec ] ) ;` — a generic function,
    bound. -/
def defGen (name : String) (params spec : List Value) : List Value :=
  [w "def", w name, .openParen, w "genq", quot params, w "fn", quot spec, .closeParen, .endMark]

/-- `def name ( fn [q spec ] ) ;` — a function that is not generic. -/
def defFn (name : String) (spec : List Value) : List Value :=
  [w "def", w name, .openParen, w "fn", quot spec, .closeParen, .endMark]

/-- `typeq T ( refineq Integer ) ;` — a type named as a parameter is. -/
def outerT : List Value :=
  [w "typeq", w "T", .openParen, w "refineq", tInt, .closeParen, .endMark]

/-- `ty` answers what its call inferred: `gen [T] fn [[x:T] [Any] [T]]`. -/
def ty : List Value := defGen "ty" [w "T"] (sig [w "x:T"] [tAny] [w "T"])

/-- A function of one slot `x:T` under a bound, answering `T`. -/
def bd (bound : Value) : List Value :=
  defGen "bd" [entry "T" [w "extendsq", bound]] (sig [w "x:T"] [tAny] [w "T"])

/-- Two slots of one parameter, and a body. -/
def pr (body : List Value) (returns : List Value := [tAny]) : List Value :=
  defGen "pr" [w "T"] (sig [w "x:T", w "y:T"] returns body)

def tyName (t : TypeId) : String := canon (.typeLit t)

/-! ## The call -/

/-- A GENERIC FUNCTION TAKES ANY VALUE at a slot of a parameter with no
    bound, and renders with the parameter's name where a type would
    stand. -/
theorem a_generic_function :
    (let idf := defGen "idf" [w "T"] (sig [w "x:T"] [w "T"] [w "x"])
     out (idf ++ [w "idf", .int 5, w "idf", .str "a"]) == canonValues [.int 5, .str "a"] &&
     out (idf ++ [.word { name := "idf", forceVal := true }]) == "fn [[x:T][T][x]]") = true := by
  native_decide

/-- THE CALL BINDS THE PARAMETER, AS A TYPE, FOR THE BODY: what it
    stands for is the argument's type. Named or unnamed, forward or from
    the stack, the slot is evidence; and the binding ends with the frame
    — a type of the same name is shadowed in the body and read again
    after it. -/
theorem a_call_infers_its_parameters :
    (out (ty ++ [w "ty", .int 5]) == tyName TInteger &&
     out (ty ++ [w "ty", .list [.int 1] false]) == tyName TList &&
     out (ty ++ [w "ty", .map [("a", .int 1)] false]) == tyName TMap &&
     out (ty ++ [.int 5, w "ty"]) == tyName TInteger &&
     out (defGen "un" [w "T"] (sig [w "T"] [tAny, tAny] [w "T"]) ++ [w "un", .int 5])
       == canonValues [.int 5, .typeLit TInteger] &&
     out (ty ++ [w "ty", .int 5, .endMark, w "T"]) == "ERROR:undefined_word" &&
     out (outerT ++ ty ++ [w "ty", .int 5, w "T"]) == "Integer T") = true := by
  native_decide

/-- TWO PARAMETERS, each from its own slot, bound in the order they were
    declared — whichever slot each is read from. -/
theorem each_parameter_from_its_slot :
    (let two (ps : List Value) := defGen "pr" [w "T", w "U"] (sig ps [tAny, tAny] [w "T", w "U"])
     out (two [w "x:T", w "y:U"] ++ [w "pr", .int 5, .bool true]) == "Integer Boolean" &&
     out (two [w "x:U", w "y:T"] ++ [w "pr", .int 5, .bool true]) == "Boolean Integer") = true := by
  native_decide

/-- IN THE BODY THE PARAMETER IS THE TYPE IT STANDS FOR: it unifies as
    that type, and a definition holds it. EVERY CALL HAS ITS OWN
    BINDING: a generic function called from another's body binds the
    name anew, and the caller's is read again after it. -/
theorem the_body_reads_the_parameter_as_a_type :
    (let un := defGen "un" [w "T"] (sig [w "x:T"] [tAny] [w "unifyq", .int 7, w "T"])
     let a := defGen "a" [w "T"] (sig [w "x:T"] [tAny, tAny] [w "b", .bool true, w "T"])
     let b := defGen "b" [w "T"] (sig [w "x:T"] [tAny] [w "T"])
     out (un ++ [w "un", .int 5]) == "true" &&
     out (un ++ [w "un", .bool true]) == "false" &&
     out (defGen "k" [w "T"] (sig [w "x:T"] [tAny] [w "def", w "y", w "T", .endMark, w "y"]) ++ [w "k", .int 5])
       == tyName TInteger &&
     out (a ++ b ++ [w "a", .int 5]) == "Boolean Integer") = true := by
  native_decide

/-! ## Evidence -/

/-- EVIDENCE FROM A TYPED CONTAINER OF THE PARAMETER: each member's type
    — and of a typed container handed as the argument, its child. -/
theorem evidence_from_a_typed_container :
    (let ms := defGen "ms" [w "T"] (sig [.typedMap (w "T") []] [tAny, tAny] [w "T"])
     out (ms ++ [w "ms", .map [("a", .int 1), ("b", .int 2)] false]) == "{a:1 b:2} Integer" &&
     out (ms ++ [w "ms", .typedMap tInt [("a", .int 1)]]) == "{:Integer} Integer") = true := by
  native_decide

/-- EVIDENCE FROM SEVERAL SLOTS that agrees is that type.

    NUR485, AS THE KERNEL HAS IT: evidence that DISAGREES is a union —
    nothing is refused — but the name is bound to the node a union sits
    at. The body reads `T` as the type `Disjunct`, of which neither of
    the values the call was made on is a member; only a reader of what
    the name was DECLARED with — a record's field — gets the union. -/
theorem nur485_evidence_that_disagrees_is_the_type_disjunct :
    (out (pr [w "T"] ++ [w "pr", .int 5, .int 6]) == tyName TInteger &&
     out (pr [w "T"] ++ [w "pr", .int 5, .bool true]) == "Disjunct" &&
     out (pr [w "unifyq", .int 7, w "T", w "unifyq", .bool false, w "T"] [tAny, tAny] ++ [w "pr", .int 5, .bool true])
       == "false false" &&
     out (pr [w "recq", quot [Value.map [("a", w "T")] false]] ++ [w "pr", .int 5, .bool true])
       == "record{a:Boolean tor Integer}") = true := by
  native_decide

/-- NUR487, AS THE KERNEL HAS IT: a parameter with no evidence is NOT
    BOUND — its default is not used. The body reads whatever the name is
    bound to outside: a type of the same name, or nothing at all. -/
theorem nur487_a_parameter_with_no_evidence_is_not_bound :
    (let ne (params : List Value) := defGen "ne" params (sig [w "x:Any"] [tAny] [w "T"])
     let dflt := entry "T" [w "defaultq", tInt]
     out (ne [w "T"] ++ [w "ne", .int 5]) == "ERROR:undefined_word" &&
     out (ne [dflt] ++ [w "ne", .int 5]) == "ERROR:undefined_word" &&
     out (outerT ++ ne [w "T"] ++ [w "ne", .int 5]) == "T" &&
     out (outerT ++ ne [dflt] ++ [w "ne", .int 5]) == "T") = true := by
  native_decide

/-! ## The slot -/

/-- A BOUND IS WHAT THE SLOT TAKES, and a declared return of the
    parameter is checked against the PLACEHOLDER — its bound, or nothing
    — not against what the call inferred. -/
theorem a_bound_is_what_the_slot_takes :
    (let rt (params : List Value) (v : Value) := defGen "rt" params (sig [w "x:T"] [w "T"] [v])
     let bInt := entry "T" [w "extendsq", tInt]
     out (bd tInt ++ [w "bd", .int 5]) == tyName TInteger &&
     out (bd tInt ++ [w "bd", .str "a"]) == "ERROR:signature_error" &&
     out (rt [w "T"] (.str "a") ++ [w "rt", .int 5]) == canon (.str "a") &&
     out (rt [bInt] (.int 6) ++ [w "rt", .int 5]) == "6" &&
     out (rt [bInt] (.str "a") ++ [w "rt", .int 5]) == "ERROR:type_error") = true := by
  native_decide

/-- NUR486, AS THE KERNEL HAS IT: a slot of a parameter with no bound
    refuses a TYPE — the one value an `Any` slot takes and it does not. -/
theorem nur486_an_unbounded_slot_refuses_a_type :
    (out (defGen "idf" [w "T"] (sig [w "x:T"] [w "T"] [w "x"]) ++ [w "idf", tInt]) == "ERROR:signature_error" &&
     out (defFn "ida" (sig [w "x:Any"] [tAny] [w "x"]) ++ [w "ida", tInt]) == tyName TInteger) = true := by
  native_decide

/-- THE PLAN'S PROBE — the stand-in for what a word written after the
    function will be — is taken as the slot's BOUND takes it. With no
    bound the slot claims an unbound word, and the word, stepped, is what
    fails; under an Integer bound it claims neither that nor `true`, and
    no signature matches; a Boolean bound claims `true`. A slot typed
    `Type` claims an unbound word too: a value with no payload is a
    type. -/
theorem the_probe_is_taken_as_the_bound_takes_it :
    (out (ty ++ [w "ty", w "foo"]) == "ERROR:undefined_word" &&
     out (ty ++ [w "ty", w "true"]) == tyName TBoolean &&
     out (bd tInt ++ [w "bd", w "foo"]) == "ERROR:signature_error" &&
     out (bd tInt ++ [w "bd", w "true"]) == "ERROR:signature_error" &&
     out (bd (.typeLit TBoolean) ++ [w "bd", w "true"]) == tyName TBoolean &&
     out (defFn "f" (sig [w "t:Type"] [tAny] [.int 1]) ++ [w "f", w "foo"]) == "ERROR:undefined_word" &&
     out (defFn "f" (sig [w "n:Integer"] [tAny] [.int 1]) ++ [w "f", w "foo"]) == "ERROR:signature_error") = true := by
  native_decide

/-- NUR490, AS THE KERNEL HAS IT: a signature with a parameter's slot is
    TRIED FIRST — before a more specific slot in its place, and before a
    literal pattern, in whichever order they are written — where two
    types are ordered the more specific first. Between two parameters'
    slots the name decides. -/
theorem nur490_a_parameters_slot_is_tried_first :
    (let one := sig [w "x:T"] [] [.int 1]
     let two (p : Value) := sig [p] [] [.int 2]
     out (defGen "f" [w "T"] (one ++ two (w "n:Integer")) ++ [w "f", .int 5]) == "1" &&
     out (defGen "f" [w "T"] (two (w "n:Integer") ++ one) ++ [w "f", .int 5]) == "1" &&
     out (defGen "f" [entry "T" [w "extendsq", tInt]] (one ++ two (.int 5)) ++ [w "f", .int 5]) == "1" &&
     out (defFn "f" (sig [w "x:Scalar"] [] [.int 1] ++ two (w "n:Integer")) ++ [w "f", .int 5]) == "2" &&
     out (defGen "f" [w "T", w "U"] (one ++ two (w "y:U")) ++ [w "f", .int 5]) == "2") = true := by
  native_decide

/-! ## A function that was never bound, and what a body leaves -/

/-- NUR488, AS THE KERNEL HAS IT: a function value applied where it was
    written, never bound, is applied WITHOUT its type parameters — the
    slot takes the argument, and the body's read of the parameter is
    whatever the name is bound to outside. Bound as a named parameter
    and called by that name, it has them. -/
theorem nur488_a_function_never_bound_has_no_type_parameters :
    (let lit (body : List Value) : List Value := [w "genq", quot [w "T"], w "fn", quot (sig [w "x:T"] [tAny] body)]
     out (lit [w "x"] ++ [.int 5]) == "5" &&
     out (lit [w "T"] ++ [.int 5]) == "ERROR:undefined_word" &&
     out (outerT ++ lit [w "T"] ++ [.int 5]) == "T" &&
     out (defFn "g" (sig [w "h:Any"] [tAny] [w "h", .int 5]) ++ [w "g", .openParen] ++ lit [w "T"] ++ [.closeParen])
       == tyName TInteger) = true := by
  native_decide

/-- NUR489, AS THE KERNEL HAS IT: a TYPE SHAPE a body leaves is not
    resolved in its frame. The name inside it is read after the frame
    has unbound it, and the container is of the NAME — where a pending
    list is evaluated in the frame and holds the type, and a shape
    consumed in the body is resolved where it is consumed. No generic is
    needed: a type the body defined, in a frame that unbinds what its
    body bound, is left the same way. -/
theorem nur489_a_type_shape_is_resolved_after_the_frame :
    (let f (body : List Value) := defGen "f" [w "T"] (sig [w "x:T"] [tAny] body)
     out (f [.typedList (w "T") []] ++ [w "f", .int 1]) == "[:T/q]" &&
     out (f [.typedMap (w "T") []] ++ [w "f", .int 1]) == "{:T/q}" &&
     out (f [.list [w "T"] true] ++ [w "f", .int 1]) == "[Integer]" &&
     out (f [w "unifyq", .list [.int 1, .int 2] true, .typedList (w "T") []] ++ [w "f", .int 1]) == "true" &&
     out (defFn "g" (sig [w "x:Any"] [tAny]
            [w "def", w "y", .int 1, .endMark, w "typeq", w "K", tInt, .endMark, .typedList (w "K") []])
          ++ [w "g", .int 1]) == "[:K/q]") = true := by
  native_decide

/-- NUR492, AS THE KERNEL HAS IT: an argument at a typed-container slot
    is its MEET with the slot. A plain map is the map; a TYPED map
    handed as the argument arrives without its members — in the frame
    and in the args list — with the narrower child of the two. A slot
    that is no typed container hands it on whole. -/
theorem nur492_a_typed_container_arrives_empty :
    (let f (body : List Value) := defFn "f" (sig [.typedMap tInt []] [tAny] body)
     let typed (child : TypeId) : Value := .typedMap (.typeLit child) [("a", .int 1)]
     out (f [] ++ [w "f", .map [("a", .int 1)] false]) == "{a:1}" &&
     out (f [] ++ [w "f", typed TInteger]) == "{:Integer}" &&
     out (f [] ++ [w "f", typed "Scalar/Number"]) == "{:Integer}" &&
     out (f [w "argsq"] ++ [w "f", typed TInteger]) == "[{:Integer}]" &&
     out (defFn "g" (sig [w "m:Map"] [tAny] [w "m"]) ++ [w "g", typed TInteger]) == "{:Integer a:1}") = true := by
  native_decide

/-! ## A slot written as a pair -/

/-- A NAMED SLOT THAT IS A TYPED LIST OF A PARAMETER — written as the
    pair `xs: [: T ]` — gives each element's type as evidence, and of a
    typed list handed as the argument its child.

    NUR494, AS THE KERNEL HAS IT: a slot typed by a SCHEMA of the
    parameter (which is `Any`: NUR493), and one typed by a map shape of
    it, give no evidence — the parameter is not bound, and the body reads
    whatever the name is bound to outside. -/
theorem nur494_a_schema_of_the_parameter_gives_no_evidence :
    (let f (slot : Value) (body : List Value := [w "T"]) :=
       defGen "f" [w "T"] (sig [Value.pairs [("x", slot)]] [tAny] body)
     let typeqBox := [w "typeq", w "Box", .openParen, w "genq", quot [w "V"], w "classq",
       Value.map [("value", w "V")] false, .closeParen, .endMark]
     let boxOfT : Value := .parenExpr [w "ofq", w "Box", quot [w "T"]]
     let aBox := [Value.openParen, w "makeq", .openParen, w "ofq", w "Box", quot [tInt], .closeParen,
       .map [("value", .int 1)] true, .closeParen]
     out (f (.typedList (w "T") []) ++ [w "f", .list [.int 1, .int 2] true]) == tyName TInteger &&
     out (f (.typedList (w "T") []) ++ [w "f", .typedList tInt [.int 1]]) == tyName TInteger &&
     -- a schema of the parameter: the slot takes anything, and infers nothing
     out (typeqBox ++ f boxOfT [.int 7] ++ [w "f", .int 5]) == "7" &&
     out (outerT ++ typeqBox ++ f boxOfT ++ [w "f"] ++ aBox) == "T" &&
     out (outerT ++ f (.map [("a", w "T")] false) ++ [w "f", .map [("a", .int 1)] true]) == "T") = true := by
  native_decide

end Boru.Core.GenericFn
