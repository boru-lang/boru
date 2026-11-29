/-
  Boru.Core.Theorems.Interp — interpolated strings.

  An interpolated string is the template the parser makes of a backtick
  string: literal text and HOLES. It is an expression, not a value — it
  is evaluated where it is stepped, and the String takes its place.

  This file states: what a template evaluates to — its text as it is,
  each hole run as a region of its own and every value it leaves written
  as text; how a value is written; that in a word's window a template is
  evaluated before the word is matched, where an overload still in play
  collects; that held as data it is not evaluated; how it prints; and
  that a hole is code a closure reads.

  The theorems run the machine over the corpus fixture, and the
  evaluation's own functions directly, and are discharged by
  `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.Reach

namespace Boru.Core.InterpThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.FnSpecThm (triple defn)
open Boru.Core.SugarThm (quot pend)

def int (n : Int) : Value := .int n
/-- A hole. -/
def hole (toks : List Value) : Value := .parenExpr toks
/-- A template. -/
def tmpl (parts : List Value) : Value := .interp parts

/-- A TEMPLATE IS EVALUATED WHERE IT IS STEPPED: its literal text as it
    is, each hole run, and what the hole left written in its place. A
    hole that leaves nothing writes nothing; one that leaves several
    values writes each, one after another. -/
theorem a_template_is_its_text_and_what_its_holes_leave :
    (out [tmpl [.str "x=", hole [w "addq", int 1, int 2], .str "!"]] == "'x=3!'" &&
     out [tmpl [.str "a"]] == "'a'" &&
     out [tmpl [.str "a", .str "b"]] == "'ab'" &&
     out [tmpl []] == "''" &&
     out [tmpl [hole []]] == "''" &&
     out [tmpl [.str "a", hole [], .str "b"]] == "'ab'" &&
     out [tmpl [hole [int 1, int 2]]] == "'12'" &&
     out [tmpl [hole [w "dupq", int 1], .str "-", hole [w "pairq", int 2]]] == "'11-22'" &&
     out [tmpl [hole [tmpl [.str "in", hole [int 1]]], .str "out"]] == "'in1out'" &&
     -- an error in a hole is the template's
     out [tmpl [hole [w "nosuch"]]] == "ERROR:undefined_word" &&
     out [tmpl [hole [w "boomq", int 1]]] == "ERROR:fixture_boom") = true := by
  native_decide

/-- A HOLE IS A REGION OF ITS OWN: it sees nothing of the stack the
    template stands on; what it binds stays bound. -/
theorem a_hole_is_a_region_of_its_own :
    (out [int 1, int 2, tmpl [hole [w "depthq"]]] == "1 2 '0'" &&
     out [int 1, int 2, tmpl [hole [w "sumq"]]] == "ERROR:signature_error" &&
     out [tmpl [hole [w "def", w "q", int 5], .str "k"], w "q"] == "'k' 5") = true := by
  native_decide

/-- A VALUE IS WRITTEN AS TEXT: a string is its text, an atom and a word
    their name, a number and a Boolean as they are written; `none`, a
    type, a container and a function as the engine's own print has them. -/
theorem a_value_is_written_as_text :
    (valToString (.str "q") == "q" &&
     valToString (.atom "foo") == "foo" &&
     valToString (int (-5)) == "-5" &&
     valToString (.bool true) == "true" &&
     valToString .none == "none" &&
     valToString (.typeLit TInteger) == "Integer" &&
     valToString (quot [int 1, .str "a"]) == "[1 'a']" &&
     valToString (.map [("a", int 1)] false) == "{a:1}" &&
     valToString (.disjunct [int 1, int 2]) == "1 tor 2" &&
     out [tmpl [hole [.str "q"], hole [.atom "foo"], hole [w "true"], hole [int 5]]] == "'qfootrue5'" &&
     -- the type a value carries chooses: a tag under the payload's own
     -- family is written as the payload; a tag above it is not
     (let tagged (base : TypeId) (payload : Value) : List Value :=
        [.endMark, w "typeq", w "N", .openParen, w "refineq", .typeLit base, .closeParen, .endMark,
         tmpl [hole [w "tagq", w "N", payload]]]
      out (tagged TInteger (int 5)) == "'5'" &&
      out (tagged "Scalar/Number" (int 5)) == "'N({5})'" &&
      out (tagged "Scalar" (.str "a")) == "'N({a})'" &&
      out (tagged TString (.str "a")) == "'a'") &&
     out [tmpl [hole [pend [w "addq", int 1, int 2]]]] == "'[3]'" &&
     out [tmpl [hole [.word { name := "negq", forceVal := true }]]] == "'fn negq(Integer)'") = true := by
  native_decide

/-- IN A WORD'S WINDOW A TEMPLATE IS AN EXPRESSION: where an overload
    still in play collects at its position it is evaluated in place, and
    the String is what the slot is asked — at any slot, one that captures
    what is written included. Past the word's last position it is not
    the word's. -/
theorem a_template_in_a_window_is_evaluated_before_the_match :
    (out [w "dupq", tmpl [.str "a", hole [int 5]]] == "'a5' 'a5'" &&
     out [w "bothq", tmpl [.str "a"], tmpl [.str "b"]] == "'b'" &&
     out [w "unifyq", .str "a5", tmpl [.str "a", hole [int 5]]] == "true" &&
     out [w "addq", int 1, tmpl [.str "a"]] == "ERROR:signature_error" &&
     out [w "negq", tmpl [hole [int 5]]] == "ERROR:signature_error" &&
     out [w "qanyq", tmpl [.str "a", hole [int 5]]] == "'a5'" &&
     out [w "formq", tmpl [.str "a", hole [int 5]]] == "['a5']" &&
     out [w "rawpq", tmpl [.str "a", hole [int 5]]] == "['a5']" &&
     out [w "addq", int 1, int 2, tmpl [.str "c"]] == "3 'c'") = true := by
  native_decide

/-- A SPLICE THAT HOLDS A TEMPLATE — OR A REACH — IS CODE, NOT DATA
    (core/go `spliceIsData`): a name bound to it is not read as the
    group `(x)` where another word collects, so what it holds is run
    each time the splice fires and never once before the call. -/
theorem a_splice_that_holds_a_template_is_code :
    (spliceIsData (quot [tmpl [.str "a"]]) == false &&
     spliceIsData (tmpl [.str "a"]) == false &&
     spliceIsData (quot [.reach [w "m"] [false] [w "a"] true]) == false &&
     spliceIsData (quot [int 5]) == true &&
     (let bind (payload : Value) : List Value := [.endMark, w "def", w "x", .splice payload, .endMark]
      out (bind (quot [int 5]) ++ [w "addq", int 1, w "x"]) == "6" &&
      out (bind (quot [tmpl [.str "a"]]) ++ [w "addq", int 1, w "x"]) == "ERROR:signature_error" &&
      out (bind (quot [tmpl [.str "a"]]) ++ [w "x"]) == "'a'")) = true := by
  native_decide

/-- HELD AS DATA A TEMPLATE IS NOT EVALUATED — in a list nothing
    evaluates, as a plain map's member, as an input a region is handed —
    and it is evaluated in a list or a map that is. -/
theorem a_template_held_as_data_is_not_evaluated :
    (out [quot [tmpl [.str "a", hole [w "x"]]]] == "[`a${x}`]" &&
     out [.map [("k", tmpl [.str "a", hole [int 5]])] false] == "{k:`a${5}`}" &&
     out [w "eachq", quot [tmpl [.str "a", hole [int 5]]], quot []] == "[`a${5}`]" &&
     out [pend [tmpl [.str "a", hole [int 5]]]] == "['a5']" &&
     out [.map [("k", tmpl [.str "a", hole [int 5]])] true] == "{k:'a5'}" &&
     out [.splice (quot [tmpl [.str "a", hole [int 5]]])] == "'a5'") = true := by
  native_decide

/-- HOW A TEMPLATE PRINTS: between backticks, each hole `${…}` over its
    tokens; a hole with no tokens prints nothing. Its literal text is
    escaped — a backslash, a backtick, and a `$` where `{` follows it in
    the same text. -/
theorem a_template_prints_as_it_was_written :
    (canon (tmpl [.str "a", hole [w "x"]]) == "`a${x}`" &&
     canon (tmpl [.str "a", hole []]) == "`a`" &&
     canon (tmpl []) == "``" &&
     canon (tmpl [hole [.word { name := "x", forceVal := true }, int 1]]) == "`${x/v 1}`" &&
     canon (tmpl [.str "`", .str "\\"]) == "`\\`\\\\`" &&
     canon (tmpl [.str "${"]) == "`\\${`" &&
     -- a `$` and a `{` in two texts are not an opening
     canon (tmpl [.str "$", .str "{x}"]) == "`${x}`" &&
     canon (tmpl [.str "a\nb"]) == "`a\\nb`") = true := by
  native_decide

/-- A HOLE IS CODE: the words in it are the body's, and a closure
    captures a name it holds. A signal a hole lets out ends the walk —
    the parts after it are not run. -/
theorem a_hole_is_code :
    (bodyWordsList [tmpl [.str "a", hole [w "y", w "z"], hole [w "k"]]] == ["y", "z", "k"] &&
     (let g := defn "g" (triple [w "y:Any"] [.typeLit TAny] [w "afn", w "v", quot [tmpl [.str "y=", hole [w "y"]]]])
      out (g ++ [w "def", w "hh", .openParen, w "g", int 1, .closeParen, .endMark, w "hh", int 2]) == "'y=1'") &&
     out [tmpl [hole [w "breakq"], .str "z"]] == "ERROR:flow_error" &&
     out [w "forq", int 3, quot [tmpl [.str "a", hole [w "breakq"], .str "z"]]] == "") = true := by
  native_decide

end Boru.Core.InterpThm
