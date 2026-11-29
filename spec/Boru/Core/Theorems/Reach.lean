/-
  Boru.Core.Theorems.Reach — reaches.

  A reach is the dot-access node `m.a!.b`: ONE value, holding the tokens
  of the expression reached into and one segment per step. The parser's
  reach is run where it is stepped: it lowers to a group holding the
  receiver and, for each segment, the word `dot` — or `dotr`, the strict
  one — and the key. The names are the kernel's; the words are the
  host's.

  This file states: what a reach lowers to; that it is run where it is
  reached and is data where it is inert, quoted, or captured as written;
  that in a word's window it is a navigation, not a boundary; the rule
  for a FUNCTION a reach resolves to — not called inside the reach's
  group, called where the group collapses, a property where it takes no
  argument, a call head in another word's window when it would claim
  what follows; what the marker `/v` after a reach says; a modifier's
  operand; a dotted type in a specification; how a reach prints; and
  what a reach names for a closure.

  One thing is stated as the kernel has it and not as the rule, and is
  marked: a dotted type is read among a specification's parameters and
  not among its returns (NUR504).

  The theorems run the machine over the corpus fixture — whose `dot` and
  `dotr` read a map by name and a list by index, answering `none`, or
  refusing, for what is not there — and are discharged by `native_decide`
  over the stated domains.
-/
import Boru.Core.Theorems.Sugar

namespace Boru.Core.ReachThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.FnSpecThm (triple defn)
open Boru.Core.SugarThm (quot pend sg arity)

/-- The parser's reach over lenient steps. -/
def reach (recv : List Value) (keys : List Value) : Value :=
  .reach recv (keys.map fun _ => false) keys true
/-- An inert reach. -/
def lens (recv : List Value) (keys : List Value) : Value :=
  .reach recv (keys.map fun _ => false) keys false
/-- `m.key` -/
def dotOf (key : String) : Value := reach [w "m"] [w key]
def v (name : String) : Value := .word { name := name, forceVal := true }
def int (n : Int) : Value := .int n
def marker : Value := .dispatchMod true

/-- `def m {q a: 1 b: {q c: 2 } l: [q 10 20 ] } ;` at run time. -/
def defM : List Value :=
  [.endMark, w "def", w "m",
   .map [("a", int 1), ("b", .map [("c", int 2)] false), ("l", quot [int 10, int 20])] false, .endMark]

/-- `m` holding a function of one parameter (`f`), one of none (`g`) and
    a number. -/
def defF : List Value :=
  let f : Value := .fn "f" [.mk [.mk "n" TInteger none false false false {}] [TAny] 1
    (.boru [w "addq", w "n", int 1] [] false none [] []) false] 901 false
  let g : Value := .fn "g" [.mk [] [TAny] 0 (.boru [int 42] [] false none [] []) false] 902 false
  [.endMark, w "def", w "m", .map [("f", f), ("g", g), ("a", int 1)] false, .endMark]

/-- WHAT A REACH LOWERS TO: a group, its open paren carrying the reach's
    tag, holding the receiver's tokens and for each segment `dot` — or
    `dotr` — and the key; a computed key is the paren expression it is. -/
theorem a_reach_lowers_to_its_dot_chain :
    (lowerReach [w "m"] [false] [w "a"] == [.reachOpen, w "m", w "dot", w "a", .closeParen] &&
     lowerReach [w "m"] [false, true] [w "a", w "b"]
       == [.reachOpen, w "m", w "dot", w "a", w "dotr", w "b", .closeParen] &&
     lowerReach [int 5, w "m"] [false] [.parenExpr [w "k"]]
       == [.reachOpen, int 5, w "m", w "dot", .parenExpr [w "k"], .closeParen] &&
     lowerReach [] [false] [w "a"] == [.reachOpen, w "dot", w "a", .closeParen] &&
     -- the tagged open is an open paren to everything
     Value.reachOpen.isOpenParen) = true := by
  native_decide

/-- A REACH IS RUN WHERE IT IS REACHED. Each segment reads one key of
    what the last left: a name is that NAME, whatever it is bound to; a
    computed key is run; a lenient step answers `none` for what is not
    there and a strict one refuses. An INERT reach, and one held where
    nothing evaluates it, is data. -/
theorem a_reach_is_run_where_it_is_reached :
    (out (defM ++ [dotOf "a"]) == "1" &&
     out (defM ++ [.openParen, w "m", w "dot", w "a", .closeParen]) == "1" &&
     out (defM ++ [reach [w "m"] [w "b", w "c"]]) == "2" &&
     out (defM ++ [reach [w "m"] [w "l", int 1]]) == "20" &&
     out (defM ++ [reach [w "m"] [.str "a"]]) == "1" &&
     out (defM ++ [dotOf "z"]) == "none" &&
     out (defM ++ [.reach [w "m"] [true] [w "z"] true]) == "ERROR:fixture_no_key" &&
     -- the key is the name, not what the name is bound to
     out (defM ++ [.endMark, w "def", w "a", .str "b", .endMark, dotOf "a"]) == "1" &&
     out (defM ++ [.endMark, w "def", w "k", .str "a", .endMark, reach [w "m"] [.parenExpr [w "k"]]]) == "1" &&
     out [reach [w "nosuch"] [w "a"]] == "ERROR:undefined_word" &&
     -- data
     out (defM ++ [lens [w "m"] [w "a"]]) == "m.a" &&
     out (defM ++ [quot [dotOf "a"]]) == "[m.a]" &&
     out (defM ++ [pend [dotOf "a"]]) == "[1]" &&
     out (defM ++ [.map [("k", dotOf "a")] true]) == "{k:1}") = true := by
  native_decide

/-- IN A WORD'S WINDOW A REACH IS A NAVIGATION, NOT A BOUNDARY: it is
    lowered, evaluated as a group is, and its value is the operand — at
    any position, whatever the slot. A slot that keeps a group as code,
    or takes whatever is written, keeps the reach as written. -/
theorem a_reach_in_a_window_is_an_operand :
    (out (defM ++ [w "addq", int 1, dotOf "a"]) == "2" &&
     out (defM ++ [w "addq", dotOf "a", reach [w "m"] [w "b", w "c"]]) == "3" &&
     out (defM ++ [dotOf "a", w "addq", int 1]) == "2" &&
     out (defM ++ [w "dupq", dotOf "a"]) == "1 1" &&
     out (defM ++ [w "qanyq", dotOf "a"]) == "1" &&
     out (defM ++ [w "rawlq", dotOf "l"]) == "[10 20]" &&
     out (defM ++ [w "rawpq", dotOf "a"]) == "[m.a]" &&
     out (defM ++ [w "formq", dotOf "a"]) == "[m.a]") = true := by
  native_decide

/-- A DOT-READ OF A FUNCTION IS A CALL. Alone inside the reach's group
    the function is not called — its arguments are outside — and when
    the group collapses it is stepped again where they are; a group the
    program wrote PLACES the function it collapses to, and so does one
    written around the reach. A function of NO parameters is a
    PROPERTY: called inside the group, which yields its result. -/
theorem a_dot_read_of_a_function_is_a_call :
    (out (defF ++ [dotOf "f", int 5]) == "6" &&
     out (defF ++ [int 5, dotOf "f"]) == "6" &&
     out (defF ++ [.openParen, w "m", w "dot", w "f", .closeParen, int 5]) == "fn [[n:Integer][Any][addq n 1]] 5" &&
     out (defF ++ [.openParen, dotOf "f", .closeParen, int 5]) == "fn [[n:Integer][Any][addq n 1]] 5" &&
     out (defF ++ [dotOf "f"]) == "fn [[n:Integer][Any][addq n 1]]" &&
     out (defF ++ [dotOf "f", .str "a"]) == "ERROR:uncalled_function" &&
     out (defF ++ [dotOf "g"]) == "42" &&
     out (defF ++ [w "addq", int 1, dotOf "g"]) == "43" &&
     out (defF ++ [pend [dotOf "f", int 5]]) == "[6]") = true := by
  native_decide

/-- IN ANOTHER WORD'S WINDOW A REACHED FUNCTION THAT WOULD CLAIM THE
    TOKEN AFTER IT IS A CALL HEAD — a boundary, as a function word is,
    so the word finds no operand there. One with nothing to claim is an
    operand: the reference. The claim is asked of the function's first
    forward slot and what the next token would contribute; a group or a
    reach is taken to be claimable. -/
theorem a_reached_function_that_would_claim_is_a_call_head :
    (out (defF ++ [w "dupq", dotOf "f", int 5]) == "ERROR:signature_error" &&
     out (defF ++ [w "bothq", dotOf "f", int 5]) == "ERROR:signature_error" &&
     out (defF ++ [w "bothq", int 5, dotOf "f"]) == "fn [[n:Integer][Any][addq n 1]]" &&
     out (defF ++ [w "tyq", dotOf "f"]) == "fn [[n:Integer][Any][addq n 1]]" &&
     -- the probe
     (let fsigs : List Sig := [.mk [.mk "n" TInteger none false false false {}] [TAny] 1 (.native "x") false]
      let o : Oracle := Oracle.silent
      reachWouldClaim o [int 5] [] fsigs 0 == true &&
      reachWouldClaim o [.str "a"] [] fsigs 0 == false &&
      reachWouldClaim o [] [] fsigs 0 == false &&
      reachWouldClaim o [.endMark] [] fsigs 0 == false &&
      reachWouldClaim o [.parenExpr [int 1]] [] fsigs 0 == true &&
      reachWouldClaim o [lens [] [w "a"]] [] fsigs 0 == true &&
      reachWouldClaim o [w "nosuch"] [] fsigs 0 == false &&
      -- a function that collects nothing forward claims nothing
      reachWouldClaim o [int 5] [] [.mk [.mk "n" TInteger none false false false {}] [TAny] 0 (.native "x") false] 0 == false)) = true := by
  native_decide

/-- `m.f/v` IS THE REFERENCE. The marker after a reach's group says the
    function is data: at the pointer it is not applied, and a property
    read yields to it; in a window it is taken off, and the function is
    an operand whatever it would claim — handed to the word unquoted. A
    marked function no slot takes stays where it stood, quoted. On a
    value that is no function the marker is dropped; a list it
    qualifies in a window is handed on quoted. -/
theorem a_marker_after_a_reach_says_reference :
    (out (defF ++ [dotOf "f", marker, int 5]) == "fn [[n:Integer][Any][addq n 1]] 5" &&
     out (defF ++ [dotOf "g", marker]) == "fn [[][Any][42]]" &&
     out (defF ++ [dotOf "a", marker]) == "1" &&
     out (defF ++ [w "applyq", dotOf "f", marker, int 5]) == "6" &&
     out (defF ++ [w "applyq", dotOf "g", marker]) == "42" &&
     out (defF ++ [w "bothq", dotOf "f", marker, int 5]) == "5" &&
     out (defF ++ [w "eachq", quot [int 1], quot [w "pairq", dotOf "f", .dispatchMod false]])
       == "[1 1 fn [[n:Integer][Any][addq n 1]]]" &&
     out [w "addq", .openParen, int 1, .closeParen, marker, int 2] == "3" &&
     out [w "dupq", .openParen, quot [int 1, int 2], .closeParen, marker] == "(quote [1 2]) (quote [1 2])" &&
     -- on its own
     out [int 1, marker] == "1" &&
     out [w "dupq", marker] == "") = true := by
  native_decide

/-- A MODIFIER'S OPERAND: a reach written right after a modifier marker
    is put in a group of its own when the marker is lowered, so a
    function it reaches is placed by that group and a property is the
    group's value. -/
theorem a_reach_after_a_modifier_is_its_own_group :
    (out (defM ++ [arity 2, dotOf "a"]) == "-2 1" &&
     out (defF ++ [arity 2, dotOf "f"]) == "-2 fn [[n:Integer][Any][addq n 1]]" &&
     out (defF ++ [sg "forward-args", dotOf "g", int 5]) == "47") = true := by
  native_decide

/-- A DOTTED TYPE: a reach in a parameter list — its receiver one word,
    or one pair for a NAMED parameter, its keys all written out — is the
    type its receiver's binding holds there. What is reached must be a
    bare type; anything else is no parameter. -/
theorem a_reach_in_a_parameter_list_is_a_dotted_type :
    (let defT : List Value :=
       [.endMark, w "def", w "m", .map [("T", .typeLit TInteger), ("n", int 5)] false, .endMark]
     let f (param : Value) := defT ++ defn "f" (triple [param] [.typeLit TAny] [int 1])
     let named (key : Value) : Value := reach [.pairs [("x", w "m")]] [key]
     out (f (named (w "T")) ++ [v "f"]) == "fn [[x:Integer][Any][1]]" &&
     out (f (named (w "T")) ++ [w "f", int 7]) == "1" &&
     out (f (named (w "T")) ++ [w "f", .str "a"]) == "ERROR:signature_error" &&
     out (f (dotOf "T") ++ [v "f"]) == "fn [[:Integer][Any][1]]" &&
     out (f (named (w "n")) ++ [v "f"]) == "ERROR:fn_invalid_spec" &&
     out (f (named (w "zz")) ++ [v "f"]) == "ERROR:fn_invalid_spec" &&
     out (f (named (.parenExpr [.str "T"])) ++ [v "f"]) == "ERROR:fn_invalid_spec" &&
     out (f (reach [.pairs [("x", w "nosuch")]] [w "T"]) ++ [v "f"]) == "ERROR:fn_invalid_spec") = true := by
  native_decide

/-- As the kernel has it (NUR504): A DOTTED TYPE IS READ AMONG THE
    PARAMETERS AND NOT AMONG THE RETURNS. A reach in a return slot is
    not run and is no type the reader knows: the return is `Any`, and
    checks nothing — where the same reach in a group is run, and
    enforced. -/
theorem nur504_a_dotted_return_checks_nothing :
    (let defT : List Value := [.endMark, w "def", w "m", .map [("T", .typeLit TInteger)] false, .endMark]
     let f (ret : Value) := defT ++ defn "f" (triple [w "x:Any"] [ret] [w "x"])
     out (f (dotOf "T") ++ [w "f", .str "a"]) == "'a'" &&
     out (f (dotOf "T") ++ [v "f"]) == "fn [[x:Any][Any][x]]" &&
     out (f (.pairs [("r", dotOf "T")]) ++ [w "f", .str "a"]) == "'a'" &&
     out (f (.parenExpr [dotOf "T"]) ++ [w "f", .str "a"]) == "ERROR:type_error" &&
     out (f (.parenExpr [dotOf "T"]) ++ [w "f", int 5]) == "5") = true := by
  native_decide

/-- HOW A REACH PRINTS: as the dot-chain it was. Its receiver — `$`
    where it has none, one token as it is, several in parentheses — then
    each segment, `.` or `!.`, and its key: a name, a string, a number,
    or a computed key in parentheses. A modifier marker before it is
    written after it. -/
theorem a_reach_prints_as_its_dot_chain :
    (canon (dotOf "a") == "m.a" &&
     canon (.reach [w "m"] [false, true, false, false] [w "a", w "b", .str "c", int 3] false) == "m.a!.b.'c'.3" &&
     canon (reach [w "m"] [.parenExpr [w "addq", int 1, int 2]]) == "m.(addq 1 2)" &&
     canon (lens [] [w "a"]) == "$.a" &&
     canon (lens [] []) == "$" &&
     canon (reach [.parenExpr [w "f", int 1]] [w "k"]) == "(f 1).k" &&
     canon (reach [w "m", w "x"] [w "a"]) == "(m x).a" &&
     canon (reach [dotOf "a"] [w "b"]) == "m.a.b" &&
     canon (.quoted (dotOf "a")) == "(codequote m.a)" &&
     canon (quot [arity 2, dotOf "a"]) == "[m.a /2]" &&
     canon (.typedList (dotOf "a") [int 1]) == "[:m.a 1]") = true := by
  native_decide

/-- A REACH'S RECEIVER IS CODE, and so is a computed key: the words in
    them are the body's, and a closure captures them. A key written as a
    name is a field's name, not a reference. -/
theorem a_reach_names_its_receiver_and_its_computed_keys :
    (bodyWordsList [reach [w "k"] [w "a"]] == ["k"] &&
     bodyWordsList [reach [w "m"] [.parenExpr [w "k"]]] == ["m", "k"] &&
     bodyWordsList [reach [w "m"] [w "a", .parenExpr [w "i", w "j"], w "b"]] == ["m", "i", "j"] &&
     bodySugarsList [reach [sg "lambda"] [.parenExpr [arity 2]]] == ["lambda", "force-arity"] &&
     (let defA : List Value := [.endMark, w "def", w "m", .map [("a", int 10)] false, .endMark]
      let g := defn "g" (triple [w "k:Any"] [.typeLit TAny] [w "afn", w "x", quot [w "addq", w "x", reach [w "k"] [w "a"]]])
      out (defA ++ g ++ [w "def", w "h", .openParen, w "g", w "m", .closeParen, .endMark, w "h", int 1]) == "11")) = true := by
  native_decide

end Boru.Core.ReachThm
