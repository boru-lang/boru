/-
  Boru.Core.Theorems.Sugar — sugar markers.

  Some syntax has no word of its own: the arrow, `Name<Args>`, `X/t`, a
  modifier written on a group, a minilang literal. The parser leaves a
  MARKER where it stood, and the kernel replaces the marker by the word
  the host bound to its role — when the marker is reached.

  This file states: what each kind lowers to, and that a role nobody
  bound is refused; the two forms of a generic's marker, and what
  chooses between them; where a marker is lowered — at the pointer, in a
  word's window before the word is matched, in a type slot — and where
  it is not: as data, and at a slot that captures what is written; how
  a marker prints; and that the words inside a marker are the body's.

  One thing is stated as the kernel has it and not as the rule, and is
  marked: a container whose only token to evaluate is a marker is put to
  a pattern unevaluated (NUR503).

  The theorems run the machine over the corpus fixture, whose role table
  binds `lambda` to `afn`, `gen-head` to `genq`, `gen-apply` to `ofiq`,
  `gen-default` to `defaultq`, `usurp` to `sumq`, `forward-args` to
  `addq`, `force-arity` to `negq` and `mini` to `qanyq`, and leaves
  `stack-args` unbound — and the lowering's own functions directly — and
  are discharged by `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.FnSpec

namespace Boru.Core.SugarThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.FnSpecThm (triple defn)

def quot (vs : List Value) : Value := .list vs false
def pend (vs : List Value) : Value := .list vs true

/-- A marker of a kind that carries nothing. -/
def sg (kind : String) : Value := .sugar kind 0 "" "" none "" []
def arity (n : Int) : Value := .sugar "force-arity" n "" "" none "" []
def mini (name src : String) : Value := .sugar "mini" 0 name src none "" []
def bound (items : List Value) : Value := .sugar "type-bound" 0 "" "" none "" items
/-- A generic's marker with a head. -/
def angle (name : String) (head : Value) (items : List Value) : Value :=
  .sugar "angle" 0 name "" (some head) "" items
/-- A generic's marker whose items are no parameter list. -/
def headless (name : String) (items : List Value) : Value :=
  .sugar "angle" 0 name "" none "no head" items

def fixture : Defs := Boru.Corespec.fixtureDefs

/-- What a marker lowers to, or nothing. -/
def lowered (d : Defs) (headForm : Bool) (v : Value) : Option (List Value) :=
  (Sugar.expansion d headForm v).toOption

/-- The code a marker is refused with, or nothing. -/
def refusal (d : Defs) (headForm : Bool) (v : Value) : Option String :=
  match Sugar.expansion d headForm v with
  | .error e => some e.code
  | .ok _ => none

def atomq (name : String) : Value := .atom name
def int (n : Int) : Value := .int n
def tInteger : Value := .typeLit TInteger
def tString : Value := .typeLit TString

/-- `; typeq Box ( genq [q T ] classq {q value: T } ) ;` -/
def defBox : List Value :=
  [.endMark, w "typeq", w "Box", .openParen, w "genq", quot [w "T"], w "classq",
   .map [("value", w "T")] false, .closeParen, .endMark]

/-- WHAT EACH KIND LOWERS TO. A kind that carries nothing is the word
    its role is bound to; `force-arity` its word and the arity after
    it; `mini` its word, the literal's kind as a WORD, and its source as
    a string; a type bound ONE group, `( Type <gen-apply> items… )`. -/
theorem a_marker_lowers_to_the_word_its_role_is_bound_to :
    (lowered fixture false (sg "lambda") == some [w "afn"] &&
     lowered fixture false (sg "usurp") == some [w "sumq"] &&
     lowered fixture false (sg "forward-args") == some [w "addq"] &&
     lowered fixture false (sg "gen-default") == some [w "defaultq"] &&
     lowered fixture false (arity 2) == some [w "negq", int 2] &&
     lowered fixture false (mini "re" "a+") == some [w "qanyq", w "re", .str "a+"] &&
     lowered fixture false (bound [quot [atomq "Integer"]])
       == some [.parenExpr [.typeLit TType, w "ofiq", quot [atomq "Integer"]]] &&
     -- every item is put in the group
     lowered fixture false (bound [int 1, int 2])
       == some [.parenExpr [.typeLit TType, w "ofiq", int 1, int 2]] &&
     -- the latest binding of a role stands
     lowered (Sugar.bind fixture "lambda" "negq") false (sg "lambda") == some [w "negq"]) = true := by
  native_decide

/-- A ROLE NOBODY BOUND IS REFUSED. A bare kernel binds none, so there
    every marker is; the fixture leaves `stack-args` unbound; an unknown
    kind is refused the same way — and `gen-head` and `gen-apply`, which
    are roles a generic's marker lowers THROUGH, are unknown as kinds. -/
theorem a_role_nobody_bound_is_refused :
    (["usurp", "stack-args", "forward-args", "lambda", "gen-default"].all
       (fun k => refusal [] false (sg k) == some "sugar_unbound") &&
     refusal [] false (arity 2) == some "sugar_unbound" &&
     refusal [] false (mini "re" "a") == some "sugar_unbound" &&
     refusal [] false (bound []) == some "sugar_unbound" &&
     refusal [] false (angle "Box" (quot [w "T"]) []) == some "sugar_unbound" &&
     refusal [] true (angle "Box" (quot [w "T"]) []) == some "sugar_unbound" &&
     refusal fixture false (sg "stack-args") == some "sugar_unbound" &&
     refusal fixture false (sg "bogus") == some "sugar_unbound" &&
     refusal fixture false (sg "gen-head") == some "sugar_unbound" &&
     refusal fixture false (sg "gen-apply") == some "sugar_unbound" &&
     out [sg "stack-args"] == "ERROR:sugar_unbound" &&
     out [pend [sg "stack-args"]] == "ERROR:sugar_unbound") = true := by
  native_decide

/-- A GENERIC'S MARKER HAS TWO FORMS. Its HEAD is three tokens — the
    receiver, the `gen-head` word, the parameter list — and drops the
    use-site arguments; its USE is one group, `( Name <gen-apply>
    [args] )`, the arguments in a list that is evaluated. A marker whose
    items are no parameter list carries the reason instead, and that is
    an error only where the head is the form chosen. -/
theorem a_generics_marker_has_a_head_and_a_use :
    (lowered fixture true (angle "Box" (quot [w "T"]) [tInteger])
       == some [w "Box", w "genq", quot [w "T"]] &&
     lowered fixture false (angle "Box" (quot [w "T"]) [tInteger])
       == some [.parenExpr [w "Box", w "ofiq", pend [tInteger]]] &&
     lowered fixture false (headless "Box" [tInteger, tString])
       == some [.parenExpr [w "Box", w "ofiq", pend [tInteger, tString]]] &&
     refusal fixture true (headless "Box" [tInteger]) == some "syntax_error" &&
     refusal fixture false (headless "Box" [tInteger]) == none) = true := by
  native_decide

/-- A MARKER IS LOWERED WHERE IT IS REACHED, and the word that takes its
    place is dispatched as if it had been written there: it takes from
    the stack, or collects what follows. In a group, and in a list that
    is evaluated, the same; and a splice that hands a marker to the tape
    hands over code. -/
theorem a_marker_is_lowered_where_it_is_reached :
    (out [int 1, int 2, sg "usurp"] == "3" &&
     out [int 1, int 2, int 3, sg "usurp"] == "1 5" &&
     out [sg "usurp"] == "ERROR:signature_error" &&
     out [sg "forward-args", int 1, int 2] == "3" &&
     out [int 1, sg "forward-args", int 2] == "3" &&
     out [arity 2] == "-2" &&
     out [arity 2, arity 3] == "-2 -3" &&
     out [.openParen, int 1, int 2, sg "usurp", .closeParen] == "3" &&
     out [pend [int 1, int 2, sg "usurp"]] == "[3]" &&
     out [pend [arity 2]] == "[-2]" &&
     out [.splice (quot [arity 2])] == "-2" &&
     out [.splice (arity 2)] == "-2" &&
     -- the literal's kind is a word: looked up, and undefined where it
     -- names nothing
     out [mini "re" "a+"] == "ERROR:undefined_word" &&
     out [mini "Integer" "b"] == "Integer 'b'") = true := by
  native_decide

/-- A MARKER IN A WORD'S WINDOW IS LOWERED BEFORE THE WORD IS MATCHED,
    once, where an overload still in play collects — and the word reads
    what the marker became. A function word is a boundary, so a marker
    that lowers to one is no operand; a slot that takes the word written
    takes the word it became; and a marker that cannot be lowered is a
    boundary itself: the word finds nothing after it and is the one
    refused — the unbound role is never reported. In a group written
    after the word, the marker is lowered when the group is evaluated. -/
theorem a_marker_in_a_window_is_lowered_before_the_match :
    (out [w "negq", arity 2] == "ERROR:signature_error" &&
     out [w "negq", w "negq", int 2] == "ERROR:signature_error" &&
     out [w "addq", int 1, sg "forward-args", int 2, int 3] == "ERROR:signature_error" &&
     out [w "qanyq", arity 2] == "-2" &&
     out [w "undef", arity 2] == "2" &&
     out [w "dupq", sg "stack-args"] == "ERROR:signature_error" &&
     out [w "addq", int 1, .openParen, arity 2, .closeParen] == "-1" &&
     -- a slot that keeps a LIST unevaluated does not keep a marker
     out [w "rawlq", arity 2] == "ERROR:signature_error") = true := by
  native_decide

/-- THE HEAD IS CHOSEN WHERE A NAME IS CAPTURED. In a window, a
    generic's marker lowers to its head when an overload still in play
    captures a name at that position — one such overload is enough,
    whichever would have run — and to its use otherwise; a head that
    cannot be written is then the program's error. `mk` has the shape of
    the shipped binder: a name, the `gen` word as a keyword, the
    parameter list. -/
theorem the_head_is_chosen_where_a_name_is_captured :
    (let mk := defn "mk" (triple [.pairs [("n", atomq "Atom")], .pairs [("k", atomq "genq")], .pairs [("ps", .typeLit TList)]]
                  [.typeLit TAny] [pend [w "n", w "ps"]])
     let two := defn "mk" (triple [.pairs [("a", tInteger)], .pairs [("n", atomq "Atom")]] [.typeLit TAny] [w "n"]
                  ++ triple [.pairs [("a", tString)], .pairs [("n", .typeLit TAny)]] [.typeLit TAny] [w "n"])
     out (mk ++ [w "mk", angle "Box" (quot [w "T"]) [tInteger]]) == "[Box/q (quote [T])]" &&
     out (mk ++ [w "mk", w "Box", w "genq", quot [w "T"]]) == "[Box/q (quote [T])]" &&
     out (mk ++ [w "mk", headless "Box" [tInteger]]) == "ERROR:syntax_error" &&
     out [w "undef", headless "Box" []] == "ERROR:syntax_error" &&
     out [w "qanyq", headless "Box" [tInteger]] == "ERROR:syntax_error" &&
     -- no name is captured: the use, and the reason is never read
     out [w "dupq", headless "Box" [tInteger]] == "ERROR:undefined_word" &&
     out [headless "Box" [tInteger]] == "ERROR:undefined_word" &&
     -- the overloads still in play are asked: after an Integer the
     -- name-capturing one is; after a String it has been ruled out
     out (two ++ [w "mk", int 1, headless "Integer" []]) == "ERROR:syntax_error" &&
     out (two ++ [w "mk", .str "a", headless "Integer" []]) == "ERROR:type_error") = true := by
  native_decide

/-- A GENERIC'S USE INSTANTIATES. The group it lowers to is run: the
    receiver is looked up, the argument list evaluated — a marker in it
    lowered in its turn — and the `gen-apply` word instantiates the
    schema. A type bound is the types under the bound. -/
theorem a_generics_use_instantiates :
    (out (defBox ++ [angle "Box" (quot [w "T"]) [tInteger]]) == "object<Box of [Integer]>{value:Integer}" &&
     out (defBox ++ [.openParen, w "Box", w "ofiq", pend [tInteger], .closeParen])
       == "object<Box of [Integer]>{value:Integer}" &&
     out (defBox ++ [headless "Box" [headless "Box" [tInteger]]])
       == "object<Box of [Box of [Integer]]>{value:object<Box of [Integer]>{value:Integer}}" &&
     out (defBox ++ [headless "Box" []]) == "ERROR:arity_mismatch" &&
     out (defBox ++ [w "makeq", headless "Box" [tInteger], .map [("value", int 3)] false])
       == "Box of [Integer]{value:3}" &&
     out [bound [quot [atomq "Integer"]]] == "Integer/t" &&
     out [bound [quot [atomq "Bogus"]]] == "ERROR:type_error" &&
     out [headless "Integer" []] == "ERROR:type_error") = true := by
  native_decide

/-- THE ARROW BUILDS A FUNCTION: its marker is the `lambda` role's word,
    which collects the parameter and the body written after it. -/
theorem the_arrow_is_the_word_that_builds_a_function :
    (out [sg "lambda", w "x", quot [w "addq", w "x", int 1]] == "fn [[x:Any][Any][addq x 1]]" &&
     out [int 5, sg "lambda", w "x", quot [w "addq", w "x", int 1]] == "6" &&
     out [sg "lambda"] == "ERROR:signature_error") = true := by
  native_decide

/-- A MARKER HELD AS DATA IS NOT LOWERED: in a list nothing evaluates,
    as a plain map's member, as an input a region is handed. A slot that
    captures WHATEVER is written captures a marker the window could not
    lower as it stands — but one it could lower was lowered first, and
    the slot holds the word it became. Data that reaches the tape is
    stepped: a word that hands a marker back hands back code. -/
theorem a_marker_held_as_data_is_not_lowered :
    (out [quot [sg "stack-args"]] == "[sugar(stack-args)]" &&
     out [.map [("a", sg "lambda")] false] == "{a:=>}" &&
     out [w "eachq", quot [arity 2], quot []] == "[sugar(force-arity 2)]" &&
     out [w "formq", sg "stack-args"] == "[sugar(stack-args)]" &&
     out [w "formq", sg "lambda"] == "[afn]" &&
     out [w "formq", arity 2] == "[negq] 2" &&
     out [w "rawpq", .parenExpr [sg "stack-args"]] == "[(sugar(stack-args))]" &&
     out [w "eachq", quot [arity 2], quot [w "dupq"]] == "[-2 -2]" &&
     out [w "eachq", quot [sg "stack-args"], quot [w "dupq"]] == "ERROR:sugar_unbound" &&
     out [w "spliceq", .openParen, w "formq", sg "stack-args", .closeParen] == "ERROR:sugar_unbound") = true := by
  native_decide

/-- HOW A MARKER PRINTS. As the source it was written as, where it has
    one: the arrow, a minilang literal, a type bound, a generic with its
    use-site arguments. A MODIFIER has none: it stands before its group
    and is written AFTER it, by the sequence that holds both — a list, a
    group, a body — and alone it is the engine's own print, as every
    marker with no spelling is. A group of exactly `A => B` is the
    arrow's fold, written without its parentheses. -/
theorem a_marker_prints_as_its_source :
    (canon (sg "lambda") == "=>" &&
     canon (mini "re" "a+") == "+re'a+'" &&
     canon (mini "r-2" "a\\") == "+r-2'a\\\\'" &&
     canon (mini "re" "a\\d") == "+re'a\\d'" &&
     canon (mini "re" "a b") == "+re'a\\ b'" &&
     canon (mini "Re" "a") == "sugar(mini Re 'a')" &&
     canon (bound [quot [atomq "Integer"]]) == "Integer/t" &&
     canon (bound [quot [atomq "Integer", atomq "String"]]) == "sugar(type-bound [[Integer String]])" &&
     canon (bound []) == "sugar(type-bound [])" &&
     canon (angle "Box" (quot [w "T"]) [tInteger, tString]) == "Box<Integer String>" &&
     canon (headless "Box" []) == "Box<>" &&
     canon (angle "Box" (quot [w "T"]) [.word { name := "x", forceVal := true }, .disjunct [tInteger, tString]])
       == "Box<x/v (Integer tor String)>" &&
     canon (sg "usurp") == "sugar(usurp)" &&
     canon (arity 2) == "sugar(force-arity 2)" &&
     canon (sg "gen-default") == "sugar(gen-default)" &&
     -- the sequence rule
     canon (quot [sg "usurp", int 1]) == "[1 /u]" &&
     canon (quot [arity 3, w "x", sg "stack-args"]) == "[x /3 sugar(stack-args)]" &&
     canon (quot [sg "usurp", sg "forward-args"]) == "[sugar(forward-args) /u]" &&
     canon (quot [arity (-3), int 1]) == "[1 /-3]" &&
     canon (quot [sg "forward-args"]) == "[sugar(forward-args)]" &&
     canon (.parenExpr [sg "usurp", .parenExpr [int 1, int 2], arity 3, w "x"]) == "((1 2) /u x /3)" &&
     canon (.typedList (sg "lambda") [sg "stack-args", int 5]) == "[:=> 5 /s]" &&
     -- the fold
     canon (.parenExpr [w "x", sg "lambda", quot [int 1]]) == "x => [1]" &&
     canon (.parenExpr [w "x", sg "lambda"]) == "(x =>)" &&
     canon (.parenExpr [sg "lambda"]) == "(=>)") = true := by
  native_decide

/-- A MARKER IN A TYPE SLOT IS LOWERED FIRST — to its use — and where
    that is ONE token the token is the annotation: the group a bound or
    a generic lowers to is run, and its value is the type; a role's word
    is read as any word in the slot is. A marker that lowers to more
    than one token, or cannot be lowered, stays as it is — and
    constrains nothing: the slot is `Any`, and an unbound role is never
    reported. -/
theorem a_marker_in_a_type_slot_is_lowered_first :
    (let f (t : Value) := defn "f" (triple [.pairs [("t", t)]] [.typeLit TAny] [w "t"])
     out (f (bound [quot [atomq "Integer"]]) ++ [.word { name := "f", forceVal := true }]) == "fn [[t:Type][Any][t]]" &&
     out (f (bound [quot [atomq "Integer"]]) ++ [w "f", tInteger]) == "Integer" &&
     out (f (bound [quot [atomq "Integer"]]) ++ [w "f", tString]) == "ERROR:signature_error" &&
     out (f (bound [quot [atomq "Bogus"]]) ++ [.word { name := "f", forceVal := true }]) == "ERROR:fn_invalid_spec" &&
     out (defBox ++ f (headless "Box" [tInteger]) ++ [.word { name := "f", forceVal := true }])
       == "fn [[t:Box of [Integer]][Any][t]]" &&
     out (f (sg "lambda") ++ [.word { name := "f", forceVal := true }]) == "fn [[t:Any][Any][t]]" &&
     out (f (arity 2) ++ [.word { name := "f", forceVal := true }]) == "fn [[t:Any][Any][t]]" &&
     out (f (sg "stack-args") ++ [w "f", int 5]) == "5") = true := by
  native_decide

/-- THE WORDS INSIDE A MARKER ARE THE BODY'S. A marker's parameter list
    and its arguments re-enter the body when it is lowered, so a closure
    captures a name they hold; and a body that holds a marker is judged
    by the word the marker's role is bound to — the arrow IS the
    construction of a function, so its frame keeps what a closure needs.
    A marker whose role is unbound builds nothing. -/
theorem the_words_inside_a_marker_are_the_bodys :
    (bodyWordsList [bound [pend [w "a"]], angle "Box" (quot [w "T"]) [w "b"]] == ["a", "T", "b"] &&
     bodySugarsList [quot [sg "lambda", angle "Box" (quot [sg "gen-default"]) [arity 2]]]
       == ["lambda", "angle", "gen-default", "force-arity"] &&
     bodyNeedsFrameState fixture [sg "lambda", w "x", quot [w "x"]] == true &&
     bodyNeedsFrameState fixture [arity 2] == false &&
     bodyNeedsFrameState fixture [sg "stack-args"] == false &&
     bodyNeedsFrameState [] [sg "lambda"] == false &&
     (let g := defn "g" (triple [w "a:Any"] [.typeLit TAny] [sg "lambda", w "x", quot [w "addq", w "x", w "a"]])
      out (g ++ [w "def", w "h", .openParen, w "g", int 10, .closeParen, .endMark, w "h", int 1]) == "11") &&
     (let g := defn "g" (triple [w "a:Any"] [.typeLit TAny] [w "afn", w "x", quot [bound [pend [w "a"]]]])
      out (g ++ [w "def", w "h", .openParen, w "g", tInteger, .closeParen, .endMark, w "h", int 1]) == "Integer/t")) = true := by
  native_decide

/-- As the kernel has it (NUR503): A CONTAINER WHOSE ONLY TOKEN TO
    EVALUATE IS A MARKER IS PUT TO A PATTERN UNEVALUATED. A pending list
    is evaluated before a pattern reads its contents when it holds a
    token evaluation changes — and a marker is not counted as one. So
    the pattern reads the marker, and refuses what the list alone
    evaluates to; beside a group the same list is evaluated, marker and
    all. -/
theorem nur503_a_list_of_one_marker_is_judged_unevaluated :
    ((pend [arity 2]).isPendingActive == false &&
     (pend [.parenExpr [w "negq", int 2]]).isPendingActive == true &&
     (pend [int 1, arity 2, .parenExpr [w "negq", int 3]]).isPendingActive == true &&
     (let f := defn "f" (triple [.pairs [("x", .typedList tInteger [])]] [.typeLit TAny] [w "x"])
      out [pend [arity 2]] == "[-2]" &&
      out (f ++ [w "f", pend [.parenExpr [w "negq", int 2]]]) == "(quote [-2])" &&
      out (f ++ [w "f", pend [arity 2]]) == "ERROR:signature_error" &&
      out (f ++ [pend [arity 2], w "f"]) == "ERROR:signature_error" &&
      out (f ++ [w "f", pend [int 1, arity 2, .parenExpr [w "negq", int 3]]]) == "(quote [1 -2 -3])")) = true := by
  native_decide

end Boru.Core.SugarThm
