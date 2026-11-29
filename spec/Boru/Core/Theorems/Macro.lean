/-
  Boru.Core.Theorems.Macro — macros.

  A macro is a function applied to CODE. Its word is stepped; the forms
  written after it are handed to it as they stand; its body is run for a
  TEMPLATE; the template's `unquote` and `splice` are resolved; the names
  the template itself binds are made fresh; and the code that results is
  spliced where the call stood, and stepped.

  This file states: what a form is and where the scan for forms stops;
  that an operand is code, never a value; what the template is, and what
  each escape is replaced by; hygiene — which names are renamed, in what
  order, and which are the caller's; that the same call is expanded
  once; that a macro value is data unless the stack feeds it; and
  `macroexpand`.

  Two things are stated as the kernel has them and not as the rule, and
  are marked. The fresh names are numbered in the order the template's
  binders first stand in it, which is ONE of the orders the kernel takes
  — it numbers them by walking a Go map (NUR499). And a container the
  template wrote comes out of the walk plain: not pending, not typed
  (NUR500).

  The theorems run the machine over the corpus fixture — `macq` builds a
  macro, `mexq` is `macroexpand` — and the expansion's own functions
  directly, and are discharged by `native_decide` over the stated
  domains.
-/
import Boru.Core.Theorems.Counted

namespace Boru.Core.MacroThm
open Boru.Core
open Boru.Core.Counted (w ws outWith out ints)

def quot (vs : List Value) : Value := .list vs false
def pend (vs : List Value) : Value := .list vs true

/-- `; def name ( macq [ [params] body ] ) ;` -/
def defMacro (name : String) (params : List String) (body : Value) : List Value :=
  [.endMark, w "def", w name, .openParen, w "macq", quot [quot (params.map w), body], .closeParen, .endMark]

/-- A macro `m` of one parameter `a` whose body is the quoted template. -/
def m1 (template : List Value) : List Value := defMacro "m" ["a"] (quot [quot template])

def un (name : String) : List Value := [w "unquote", w name]

/-- A FORM IS ONE TOKEN AS IT IS WRITTEN, a paren group folded into one;
    the scan takes as many as the macro has parameters and stops at a
    boundary — an end, a closing paren. Fewer is the macro's refusal;
    and nothing is taken from the stack. -/
theorem a_macro_takes_the_forms_written_after_it :
    (let tape : List Value := [w "m", .int 5, .openParen, w "addq", .int 1, .int 2, .closeParen, .endMark, .int 9]
     scanMacroOperands tape 99 1 1 [] 0 == some ([.int 5], 1) &&
     scanMacroOperands tape 99 1 2 [] 0 == some ([.int 5, .parenExpr [w "addq", .int 1, .int 2]], 6) &&
     -- the end is a boundary: a third form is not there
     scanMacroOperands tape 99 1 3 [] 0 == none &&
     scanMacroOperands [w "m", .closeParen, .int 5] 99 1 1 [] 0 == none &&
     scanMacroOperands [w "m", .openParen, .int 5] 99 1 1 [] 0 == none &&
     out (m1 (un "a") ++ [w "m", .int 5]) == "5" &&
     out (m1 ([w "addq"] ++ un "a" ++ [.int 1]) ++ [w "m", .openParen, w "addq", .int 2, .int 3, .closeParen]) == "6" &&
     out (m1 (un "a") ++ [w "m"]) == "ERROR:macro_error" &&
     out (m1 (un "a") ++ [.int 5, w "m"]) == "ERROR:macro_error" &&
     out (m1 (un "a") ++ [w "m", .endMark, .int 5]) == "ERROR:macro_error") = true := by
  native_decide

/-- AN OPERAND IS CODE, NOT A VALUE. One the expansion does not use is
    never looked up; one it does is run where the expansion is spliced —
    a word operand is the word itself, which collects what follows the
    call; a list operand is inserted as written and evaluated there. And
    a macro word is a function word to a parked collection: a barrier,
    unless it stands in a group of its own. -/
theorem an_operand_is_code :
    (out (m1 [.int 1] ++ [w "m", w "nosuch"]) == "1" &&
     out (m1 (un "a") ++ [w "m", w "nosuch"]) == "ERROR:undefined_word" &&
     out (m1 (un "a") ++ [w "m", w "addq", .int 1, .int 2]) == "3" &&
     out (m1 (un "a") ++ [w "m", pend [.int 1, w "addq", .int 2]]) == "[3]" &&
     out (m1 (un "a") ++ [w "addq", .int 1, w "m", .int 5]) == "ERROR:signature_error" &&
     out (m1 (un "a") ++ [w "addq", .int 1, .openParen, w "m", .int 5, .closeParen]) == "6") = true := by
  native_decide

/-- THE TEMPLATE IS THE LAST VALUE THE BODY LEAVES — a list's elements,
    or the one value — and a body that leaves nothing has none. What the
    body binds ends with the expansion. `unquote x` is replaced by a
    parameter's operand form, or by the last value of RUNNING `x` in the
    macro's scope; `splice x` by the elements of the list it resolves
    to; an atom an escape resolves to is a word; and the walk goes into
    lists, paren expressions and map members. -/
theorem the_template_and_its_escapes :
    (let run : Macro.Run := fun toks d => .ok (toks, d)
     let walk (tmpl : List Value) : Option (List Value) :=
       match Macro.expandTemplate run [("a", .int 5), ("xs", quot [.int 1, .int 2])] [] 99 Boru.Corespec.fixtureDefs tmpl with
       | .ok (toks, _) => some toks
       | .error _ => none
     walk (un "a") == some [.int 5] &&
     walk ([w "addq"] ++ un "a" ++ un "a") == some [w "addq", .int 5, .int 5] &&
     walk [w "splice", w "xs"] == some [.int 1, .int 2] &&
     walk [w "splice", w "a"] == none &&
     walk [w "unquote"] == none &&
     -- an escape that is no parameter is run (here: left as it stands), and an atom is a word
     walk [w "unquote", .atom "foo"] == some [w "foo"] &&
     -- into a list, a paren expression, a map's member
     walk [quot (un "a")] == some [quot [.int 5]] &&
     walk [.parenExpr (un "a")] == some [.parenExpr [.int 5]] &&
     walk [.map [("k", quot (un "a"))] false] == some [.map [("k", quot [.int 5])] false] &&
     -- through the machine
     out (defMacro "m" ["a"] (quot [.int 7]) ++ [w "m", .int 5]) == "7" &&
     out (defMacro "m" ["a"] (quot [.int 1, quot (un "a")]) ++ [w "m", .int 5]) == "5" &&
     out (defMacro "m" ["a"] (quot []) ++ [w "m", .int 5]) == "ERROR:macro_error" &&
     out (m1 [w "unquote", .parenExpr [w "addq", .int 1, .int 2]] ++ [w "m", .int 5]) == "3" &&
     out ([.endMark, w "def", w "side", .int 0, .endMark]
            ++ defMacro "m" ["a"] (quot [w "def", w "side", .int 1, quot (un "a")])
            ++ [w "m", .int 5, .endMark, w "side"]) == "5 0") = true := by
  native_decide

/-- HYGIENE. A name the TEMPLATE binds with a literal `def name` is
    renamed to a fresh one wherever the template writes it, so the
    expansion cannot capture a variable of the place it runs in; a name
    that came in through an escape — an operand, `def unquote x` — is
    the caller's and is left. The fresh names are `tmp$g1`, `tmp$g2`, …,
    in the order the binders first stand in the template (NUR499: one of
    the orders the kernel takes). -/
theorem the_templates_own_binders_are_renamed :
    (let tmpl := [w "def", w "t", .int 7, w "addq", w "t"] ++ un "a"
     Macro.binders tmpl [] == ["t"] &&
     Macro.binders [w "def", w "u", .int 1, quot [w "def", w "t", .int 2], w "def", w "u", .int 3] [] == ["u", "t"] &&
     -- `def unquote x` binds what the caller named: no binder of the template's
     Macro.binders ([w "def"] ++ un "a" ++ [.int 9]) [] == [] &&
     (Macro.renamesFor ["u", "t"] Boru.Corespec.fixtureDefs).1 == [("u", "tmp$g1"), ("t", "tmp$g2")] &&
     out (m1 tmpl ++ [w "m", .int 5]) == "12" &&
     out (m1 tmpl ++ [w "def", w "t", .int 100, .endMark, w "m", w "t", .endMark, w "t"]) == "107 100" &&
     out (m1 tmpl ++ [w "mexq", .parenExpr [w "m", .int 5]]) == "(quote [def tmp$g1 7 addq tmp$g1 5])" &&
     out (m1 ([w "def"] ++ un "a" ++ [.int 9]) ++ [w "m", w "zz", .endMark, w "zz"]) == "9") = true := by
  native_decide

/-- THE SAME CALL IS EXPANDED ONCE: an expansion is remembered by the
    macro's name and its operand forms, so a second call of the same
    forms draws no fresh name; another operand is another expansion;
    `macroexpand` expands anew each time; and building a macro forgets
    what was remembered. -/
theorem the_same_call_is_expanded_once :
    (let tmpl := [w "def", w "t", .int 7, w "addq", w "t"] ++ un "a"
     let m := m1 tmpl
     let call (n : Int) : List Value := [w "m", .int n, .endMark]
     let show' (n : Int) : List Value := [w "mexq", .parenExpr [w "m", .int n]]
     Macro.memoKey "m" [.int 5] != Macro.memoKey "m" [.int 6] &&
     Macro.memoKey "m" [.int 5] != Macro.memoKey "n" [.int 5] &&
     out (m ++ call 5 ++ call 5 ++ show' 6) == "12 12 (quote [def tmp$g2 7 addq tmp$g2 6])" &&
     out (m ++ call 5 ++ call 6 ++ show' 7) == "12 13 (quote [def tmp$g3 7 addq tmp$g3 7])" &&
     out (m ++ show' 5 ++ [.endMark] ++ show' 5)
       == "(quote [def tmp$g1 7 addq tmp$g1 5]) (quote [def tmp$g2 7 addq tmp$g2 5])" &&
     out (m1 (un "a") ++ call 5 ++ m1 [.int 9] ++ call 5) == "5 9") = true := by
  native_decide

/-- NUR500, AS THE KERNEL HAS IT: a container the TEMPLATE wrote comes
    out of the walk plain. A list is not pending — it is not evaluated
    where the expansion runs, as the same list written there would be —
    and a typed container is not typed: `[: Integer ]`, a type, comes out
    the empty list. The same containers handed in by the CALLER are
    inserted as written. (A typed map with no members is left as it
    was.) -/
theorem nur500_a_container_the_template_wrote_is_rebuilt_plain :
    (let tInt : Value := .typeLit TInteger
     out (m1 [w "def", w "t", .int 1, pend [w "t", w "t"]] ++ [w "m", .int 0]) == "[tmp$g1 tmp$g1]" &&
     out (m1 [pend [w "addq", .int 1, .int 2]] ++ [w "m", .int 0]) == "[addq 1 2]" &&
     out (m1 [.typedList tInt [.int 1, .int 2]] ++ [w "m", .int 0]) == "[1 2]" &&
     out (m1 [.typedList tInt []] ++ [w "m", .int 0]) == "[]" &&
     out (m1 [.typedMap tInt [("k", .int 1)]] ++ [w "m", .int 0]) == "{k:1}" &&
     out (m1 [.typedMap tInt []] ++ [w "m", .int 0]) == "{:Integer}" &&
     -- the caller's own
     out (m1 (un "a") ++ [w "m", pend [w "addq", .int 1, .int 2]]) == "[3]" &&
     out (m1 (un "a") ++ [w "m", .typedList tInt []]) == "[:Integer]") = true := by
  native_decide

/-- A MACRO IS A FUNCTION VALUE — one signature, a parameter of `Any`
    for each name — and is applied to code only by NAME: bound under
    another name it is that name's macro. One that was never bound
    collects nothing, and is data beside what follows it. A macro has at
    least one parameter, each a bare name. -/
theorem a_macro_is_applied_by_name :
    (let spec := quot [quot [w "a"], quot [quot (un "a")]]
     out [w "macq", spec] == "fn [[a:Any][Any][[unquote a]]]" &&
     out (m1 (un "a") ++ [.word { name := "m", forceVal := true }]) == "fn [[a:Any][Any][[unquote a]]]" &&
     out (m1 (un "a") ++ [w "def", w "g", .openParen, .word { name := "m", forceVal := true }, .closeParen, .endMark,
            w "g", .int 5]) == "5" &&
     out [w "macq", quot [quot [w "a"], quot [.int 7]], .int 5] == "fn [[a:Any][Any][7]] 5" &&
     out [w "macq", quot [quot [], quot [.int 1]]] == "ERROR:macro_error" &&
     out [w "macq", quot [quot [.int 5], quot [.int 1]]] == "ERROR:macro_error" &&
     out [w "macq", quot [quot [w "a"]]] == "ERROR:macro_error") = true := by
  native_decide

/-- `macroexpand`: the expansion of a form as a list of tokens, neither
    spliced nor run — the macro's own, and then every macro call in it,
    inside its containers too. The form begins with a macro's word; a
    macro that expands to a call of itself is refused past a depth. -/
theorem macroexpand_is_the_whole_expansion :
    (let mu := m1 (un "a")
     let m2 := defMacro "m2" ["z"] (quot [quot ([w "m"] ++ un "z")])
     let rec' := defMacro "r" ["a"] (quot [quot ([w "r"] ++ un "a")])
     let form (toks : List Value) : List Value := [w "mexq", .parenExpr toks]
     out (mu ++ form [w "m", .int 5]) == "(quote [5])" &&
     out (mu ++ [w "mexq", quot [w "m", .int 5]]) == "(quote [5])" &&
     out (mu ++ m2 ++ form [w "m2", .int 5]) == "(quote [5])" &&
     out (mu ++ m2 ++ [w "m2", .int 5]) == "5" &&
     out (mu ++ form [w "m", .int 5, .int 6]) == "(quote [5])" &&
     out (mu ++ form [w "addq", .int 1, .int 2]) == "ERROR:macroexpand_error" &&
     out (mu ++ form [w "zz", .int 1]) == "ERROR:macroexpand_error" &&
     out (mu ++ form [.int 5, w "m"]) == "ERROR:macroexpand_error" &&
     out (mu ++ [w "mexq", .int 5]) == "ERROR:macroexpand_error" &&
     out (rec' ++ form [w "r", .int 5]) == "ERROR:macroexpand_error") = true := by
  native_decide

/-- A NAME IS A MACRO WHERE ITS NEWEST BINDING IS ONE, and `macroexpand`
    reads that binding's own signature: a macro defined over a function
    of the same name is the macro; a function, or a value, bound over a
    macro is none. A form may be a typed list; and a typed list a body
    handed back quoted keeps its quote, as a plain one does. -/
theorem macroexpand_reads_the_newest_binding :
    (let mu := m1 (un "a")
     let f2 := [Value.endMark, w "def", w "m", .openParen, w "fn",
                 quot [quot [w "x:Integer", w "y:Integer"], quot [.typeLit TAny], quot [.str "fn2"]], .closeParen, .endMark]
     let form := [w "mexq", Value.parenExpr [w "m", .int 5]]
     out (f2 ++ mu ++ form) == "(quote [5])" &&
     out (mu ++ f2 ++ form) == "ERROR:macroexpand_error" &&
     out (mu ++ [w "def", w "m", .int 7, .endMark] ++ form) == "ERROR:macroexpand_error" &&
     out (mu ++ [w "mexq", .typedList (.typeLit TAny) [w "m", .int 5]]) == "(quote [5])" &&
     out (mu ++ [w "mexq", .typedList (.typeLit TAny) []]) == "ERROR:macroexpand_error" &&
     out (defMacro "m" ["a"] (quot [w "eachq", quot [.int 1], quot [w "a"]])
            ++ [w "m", .typedList (.typeLit TInteger) [.int 1]]) == "1 (quote [1])") = true := by
  native_decide

/-- NUR502, AS THE KERNEL HAS IT: where a macro's WORD is stepped it is
    applied through the first signature, in dispatch order, of every
    definition of the name. With a function of two parameters defined
    before a macro of one, the word is a macro of TWO forms whose
    template is the function's body — the macro's own call is refused
    for want of a form, and no type is asked of a form. With the macro
    defined first the word is a function, and the macro's signature one
    of its overloads: its body is run as a function's, and the template
    is the answer. -/
theorem nur502_a_macro_over_a_function_is_applied_through_the_functions_signature :
    (let mu := m1 (un "a")
     let fnOf (body : Value) := [Value.endMark, w "def", w "m", .openParen, w "fn",
                 quot [quot [w "x:Integer", w "y:Integer"], quot [.typeLit TAny], quot [body]], .closeParen, .endMark]
     let f2 := fnOf (.str "fn2")
     out (f2 ++ mu ++ [w "m", .int 5]) == "ERROR:macro_error" &&
     out (f2 ++ mu ++ [w "m", .str "a", .str "b"]) == "'fn2'" &&
     out (fnOf (w "x") ++ mu ++ [w "m", .openParen, w "addq", .int 1, .int 2, .closeParen, .int 9]) == "3" &&
     out (mu ++ f2 ++ [w "m", .int 5]) == "[unquote a]" &&
     out (mu ++ f2 ++ [w "m", .int 1, .int 2]) == "'fn2'") = true := by
  native_decide

end Boru.Core.MacroThm
