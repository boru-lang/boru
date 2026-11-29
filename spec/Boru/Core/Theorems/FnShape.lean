/-
  Boru.Core.Theorems.FnShape — the function shape.

  `fnsig` builds a FUNCTION SHAPE: a function minus its body. It is a
  type, and its members are the functions that SATISFY it — structural
  function subtyping: the same number of parameters and returns, inputs
  contravariant, returns covariant. Of a function with several
  signatures one must satisfy each entry of the shape.

  The meet of a shape with a member is the function. A name bound to a
  shape is a minted node whose members are the shape's: a slot and a
  return of it take a function of the shape.

  Four things the kernel does that the rule does not say are stated here
  as the kernel has them, and marked: NUR444 (a shape prints as the raw
  dump of its fields), NUR445 (a shape's meets with a type are not the
  lattice's — it has none with itself), NUR446 (`def name shape` binds
  nothing and removes a definition), NUR447 (the rule does not read a
  function's own pattern). One more is about a union of functions, which a
  shape is met with: NUR449 (two unions are the same where they print
  alike).

  A parameter's PATTERN is read with the specification: a field of a map
  pattern that names a type is that type's content from then on — stated
  here too, since a shape's print is where it shows.

  Discharged by `native_decide` over the stated domains: the unifier and
  the installer directly, and the machine over the corpus fixture —
  `fnsig` there is the kernel's own reader.
-/
import Boru.Core.Theorems.Predicate

namespace Boru.Core.FnShape
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Core.Negation (quot one refused node builtinTypes)
open Boru.Corespec (fixtureDefs)

/-! ## The domains -/

def TNumber : TypeId := "Scalar/Number"
def TFunction : TypeId := "Type/Function"
def TShape : TypeId := "Type/FunctionSignature"

/-- A signature of the given parameter and return types; its parameters
    have no names and its body is empty. -/
def sigOf (ps rs : List TypeId) : Sig :=
  .mk (ps.map fun t => .mk "" t none false false false {}) rs ps.length (.boru [] [] false none [] []) false

def shape (specs : List Sig) : Value := .fnShape specs
def fnOf (ident : Nat) (sigs : List Sig) : Value := .fn "" sigs ident false

/-- A chain, a sibling and the top. -/
def types : List TypeId := [TInteger, TNumber, "Scalar", TAny, TString]

def i2i : Value := shape [sigOf [TInteger] [TInteger]]
def named : Value := node "I2I" i2i

/-! ## The rule -/

/-- INPUTS ARE CONTRAVARIANT AND RETURNS COVARIANT. A signature of one
    parameter and one return satisfies an entry exactly when the ENTRY's
    parameter type is the signature's or under it, and the SIGNATURE's
    return type is the entry's or under it. A different number of
    parameters, or of returns, never does. -/
theorem inputs_are_contravariant_and_returns_covariant :
    ((types.all fun p => types.all fun r => types.all fun q => types.all fun s =>
        sigSatisfies (sigOf [p] [r]) (sigOf [q] [s]) == (conforms q p && conforms r s)) &&
     !sigSatisfies (sigOf [TInteger, TInteger] [TInteger]) (sigOf [TInteger] [TInteger]) &&
     !sigSatisfies (sigOf [TInteger] [TInteger, TInteger]) (sigOf [TInteger] [TInteger]) &&
     sigSatisfies (sigOf [] [TInteger]) (sigOf [] [TNumber])) = true := by
  native_decide

/-- A PARAMETER THE SHAPE LETS A CALLER OMIT, THE FUNCTION MUST LET IT
    OMIT; a function that lets one be omitted satisfies a shape that does
    not. -/
theorem an_optional_parameter_must_be_optional :
    (let opt (o : Bool) : Sig :=
       .mk [.mk "n" TInteger none false false o {}] [TInteger] 1 (.boru [] [] false none [] []) false
     sigSatisfies (opt true) (opt true) && sigSatisfies (opt true) (opt false) &&
     !sigSatisfies (opt false) (opt true) && sigSatisfies (opt false) (opt false)) = true := by
  native_decide

/-- A FUNCTION THAT SATISFIES THE SHAPE IS THE MEET — from either side —
    and one that does not has no meet with it. A value that is no
    function is no member. -/
theorem a_function_that_satisfies_the_shape_is_the_meet :
    ((types.all fun p => types.all fun r => types.all fun q => types.all fun s =>
        let f := fnOf 9601 [sigOf [p] [r]]
        let sh := shape [sigOf [q] [s]]
        let want := if conforms q p && conforms r s then some f else none
        unify sh f == want && unify f sh == want) &&
     unify i2i (.int 5) == none && unify i2i (.str "a") == none && unify i2i (quot [.int 1]) == none &&
     unify i2i (.typeLit TAny) == some i2i &&
     unify i2i (.negation (.typeLit TInteger)) == some i2i) = true := by
  native_decide

/-- OF SEVERAL SIGNATURES ONE MUST SATISFY EACH ENTRY. A function with an
    Integer signature and a String one is a member of the Integer shape,
    and of the shape that asks for both; a function with the Integer
    signature alone is no member of that one. -/
theorem of_several_signatures_one_must_satisfy_each_entry :
    (let intSig := sigOf [TInteger] [TInteger]
     let strSig := sigOf [TString] [TString]
     let both := fnOf 9602 [intSig, strSig]
     shapeAdmits [intSig] both && shapeAdmits [intSig, strSig] both &&
     !shapeAdmits [intSig, strSig] (fnOf 9603 [intSig]) &&
     shapeAdmits [] (fnOf 9603 [intSig]) && !shapeAdmits [intSig] (.int 5)) = true := by
  native_decide

/-- A UNION AGAINST A SHAPE: EVERY ALTERNATIVE THAT SATISFIES IT SURVIVES.
    A function shape is a type, not a plain value, so a union met with one
    gathers every meet there is — two functions of the shape come back as
    the union of the two — where one alone survives it is that function,
    and where none does there is no meet. -/
theorem every_alternative_that_satisfies_the_shape_survives :
    (let f1 := fnOf 9621 [sigOf [TInteger] [TInteger]]
     let f2 := fnOf 9622 [sigOf [TNumber] [TInteger]]
     let g := fnOf 9623 [sigOf [TString] [TString]]
     let both (r : Option Value) : Bool :=
       match r with
       | some (.disjunct alts) => alts.length == 2 && alts.contains f1 && alts.contains f2
       | _ => false
     !i2i.isPlain &&
     both (unify (.disjunct [f1, f2]) i2i) && both (unify i2i (.disjunct [f1, f2])) &&
     both (unify (.disjunct [f1, g, f2]) i2i) &&
     unify (.disjunct [f1, g]) i2i == some f1 && unify (.disjunct [g, f2]) i2i == some f2 &&
     unify (.disjunct [g, .int 5]) i2i == none) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR449): A UNION OF FUNCTIONS THAT PRINT ALIKE IS
    LEFT AS IT WAS WRITTEN. Where a union is stepped its alternatives are
    put in the total order — two functions by their canonical text — and
    the result replaces the union only where it differs from it. The
    kernel asks that of the engine's PRINT of the two, which summarises a
    function as its name and parameter types: so a union of two functions
    of the same parameter types, written out of order, is "unchanged" by
    ordering it, and stays as written — however many there are. A union
    whose alternatives print differently is ordered, and a meet builds
    its union anew. -/
theorem nur449_a_union_of_functions_that_print_alike_is_left_as_written :
    (let f1 := fnOf 9631 [sigOf [TInteger] [TInteger]]
     let f2 := fnOf 9632 [sigOf [TInteger] [TString]]
     let g := fnOf 9633 [sigOf [TString] [TString]]
     let f3 := fnOf 9634 [sigOf [TInteger] [TInteger]]
     -- the order: by canonical text, where the total order has none
     simplifyDisjunctAlts [f2, f1] == [f1, f2] && simplifyDisjunctAlts [g, f1] == [f1, g] &&
     -- the same parameter types: one print, and the union stays as written
     debugValue f1 == debugValue f2 && debugValue f1 != debugValue g &&
     resolveInert fixtureDefs (.disjunct [f2, f1]) == .disjunct [f2, f1] &&
     resolveInert fixtureDefs (.disjunct [f2, f1, f3]) == .disjunct [f2, f1, f3] &&
     resolveInert fixtureDefs (.typedList (.disjunct [f2, f1]) []) == .typedList (.disjunct [f2, f1]) [] &&
     -- different prints: ordered
     resolveInert fixtureDefs (.disjunct [g, f1]) == .disjunct [f1, g] &&
     resolveInert fixtureDefs (.disjunct [f2, .int 5, f1]) == .disjunct [.int 5, f1, f2] &&
     resolveInert fixtureDefs (.disjunct [.int 5, .int 1]) == .disjunct [.int 1, .int 5] &&
     -- a meet builds the union anew
     unify (.disjunct [f2, f1]) (.typeLit TAny) == some (.disjunct [f1, f2])) = true := by
  native_decide

/-! ## A named shape -/

/-- A NAMED SHAPE IS A NODE WHOSE CONTENT IS THE SHAPE. It is minted under
    `FunctionSignature` and renders as its name. Its members are the
    functions the shape admits: a function is one exactly when it
    satisfies the shape, and the meet is then the function. A value that
    is no function is no member; a type is none, but for the node itself;
    and against itself the node is itself. -/
theorem a_named_shape :
    ((match named with
      | .named path body => body == i2i && mintedParent? path == some TShape
      | _ => false) &&
     canon named == "I2I" &&
     (types.all fun p => types.all fun r =>
        let f := fnOf 9604 [sigOf [p] [r]]
        let ok := conforms TInteger p && conforms r TInteger
        memberMatch named f == ok && unify named f == (if ok then some f else none)
          && unify f named == (if ok then some f else none)) &&
     !memberMatch named (.int 5) && unify named (.int 5) == none &&
     !memberMatch named (.typeLit TFunction) && memberMatch named named &&
     unify named named == some named) = true := by
  native_decide

/-! ## Through the machine -/

/-- `( fnsig [q [q in… ] [q out… ] ] )`, `; typeq I2I … ;`, a function of
    one parameter, and a function `h` of one slot, as tokens. -/
def fnsigTok (ins outs : List TypeId) : List Value :=
  [.openParen, w "fnsig", quot [quot (ins.map Value.typeLit), quot (outs.map Value.typeLit)], .closeParen]
def typeqI2I : List Value := [.endMark, w "typeq", w "I2I"] ++ fnsigTok [TInteger] [TInteger] ++ [.endMark]
def fnTok (param : String) (ret : TypeId) (body : List Value) : List Value :=
  [.openParen, w "fn", quot [quot [w param], quot [.typeLit ret], quot body], .closeParen]
def defH (param ret : String) (body : List Value) : List Value :=
  [.endMark, w "def", w "h", .openParen, w "fn", quot [quot [w param], quot [w ret], quot body], .closeParen,
   .endMark]
def negqV : Value := .word { name := "negq", forceVal := true }
def addqV : Value := .word { name := "addq", forceVal := true }
/-- A function that takes only the Integer 5: `( fn [q [q 5 ] [q Integer ] [q 1 ] ] )`. -/
def fnTok5 : List Value :=
  [.openParen, w "fn", quot [quot [.int 5], quot [.typeLit TInteger], quot [.int 1]], .closeParen]
def ints5 : List Int := [-2, -1, 0, 1, 2, 5, 100]

/-- THROUGH THE MACHINE: `fnsig` reads pairs; a function of the shape
    unifies with it and one that is not does not — a host word's function
    among them; and a slot and a return declared as a named shape take a
    function of the shape and refuse any other. -/
theorem a_slot_and_a_return_of_a_named_shape :
    (out ([w "unifyq"] ++ fnTok "n:Integer" TInteger [w "n"] ++ fnsigTok [TInteger] [TInteger]) == one (.bool true) &&
     out ([w "unifyq"] ++ fnTok "n:Number" TInteger [.int 1] ++ fnsigTok [TInteger] [TInteger]) == one (.bool true) &&
     out ([w "unifyq"] ++ fnTok "n:Integer" TNumber [w "n"] ++ fnsigTok [TInteger] [TInteger]) == one (.bool false) &&
     out ([w "unifyq", .openParen, negqV, .closeParen] ++ fnsigTok [TInteger] [TInteger]) == one (.bool true) &&
     out ([w "unifyq", .openParen, addqV, .closeParen] ++ fnsigTok [TInteger] [TInteger]) == one (.bool false) &&
     out [w "fnsig", quot [quot [.typeLit TInteger]]] == "ERROR:fnsig_invalid_spec" &&
     out (typeqI2I ++ [w "I2I"]) == "I2I" &&
     out (typeqI2I ++ defH "g:I2I" "Any" [.str "took"] ++ [w "h", negqV]) == one (.str "took") &&
     out (typeqI2I ++ defH "g:I2I" "Any" [.str "took"] ++ [w "h", addqV]) == refused &&
     out (typeqI2I ++ defH "g:I2I" "Any" [.str "took"] ++ [w "h", .int 5]) == refused &&
     out (typeqI2I ++ defH "g:I2I" "Any" [w "g", .int 5] ++ [w "h", negqV]) == ints [-5] &&
     out (typeqI2I ++ defH "g:Any" "I2I" [.word { name := "g", forceVal := true }] ++ [w "h", addqV])
       == "ERROR:type_error") = true := by
  native_decide

/-! ## A pattern's names -/

/-- `; typeq U d( Integer String ) ;` and `; def f ( fn [q [q {q a: NAME } ]
    [q Any ] [q 'hit' ] ] ) ;`, as tokens. -/
def union : Value := .disjunct [.typeLit TInteger, .typeLit TString]
def typeqTok (name : String) (body : Value) : List Value := [.endMark, w "typeq", w name, body, .endMark]
def defF (field : Value) : List Value :=
  [.endMark, w "def", w "f", .openParen, w "fn",
   quot [quot [.map [("a", field)] false], quot [.typeLit TAny], quot [.str "hit"]], .closeParen, .endMark]
def callF (v : Value) : List Value := [w "f", .map [("a", v)] false]
def hit : String := one (.str "hit")

/-- A MAP PATTERN'S FIELD THAT NAMES A TYPE IS READ WHEN THE FUNCTION IS
    BUILT. A name bound to a type gives the type's content — a union its
    alternatives, an alias the type it names — and a builtin's name the
    builtin; a map as the field is read the same way. The pattern holds
    what was read: redefining the name afterwards does not reach it, and
    a name that named no type then is left a word. A LIST in a field is
    not read. As the kernel has it (NUR425), a name bound to a singleton
    or to a map literal's type is left a name too, and the pattern then
    admits nothing. -/
theorem a_map_patterns_field_that_names_a_type :
    (let u := typeqTok "U" union
     out (u ++ defF (w "U") ++ callF (.int 5)) == hit &&
     out (u ++ defF (w "U") ++ callF (.str "x")) == hit &&
     out (u ++ defF (w "U") ++ callF (.bool true)) == refused &&
     -- read once: a later redefinition is not seen
     out (u ++ defF (w "U") ++ typeqTok "U" (.typeLit TBoolean) ++ callF (.int 5)) == hit &&
     out (u ++ defF (w "U") ++ typeqTok "U" (.typeLit TBoolean) ++ callF (.bool true)) == refused &&
     out (defF (w "U") ++ typeqTok "U" (.typeLit TBoolean) ++ callF (.bool true)) == refused &&
     -- a map in a field is read; a list is not
     out (u ++ defF (.map [("b", w "U")] false) ++ callF (.map [("b", .str "x")] false)) == hit &&
     out (u ++ defF (quot [w "U"]) ++ callF (quot [.int 5])) == refused &&
     -- an alias, and a builtin's own name
     out (typeqTok "Al" (.typeLit TString) ++ defF (w "Al") ++ callF (.str "x")) == hit &&
     out (defF (w "Integer") ++ callF (.int 5)) == hit &&
     out (defF (w "Integer") ++ callF (.str "x")) == refused &&
     -- NUR425: a singleton's name, and a map literal's
     out (typeqTok "One" (.int 1) ++ defF (w "One") ++ callF (.int 1)) == refused &&
     out (typeqTok "Sh" (.map [("x", .typeLit TInteger)] false) ++ defF (w "Sh")
            ++ callF (.map [("x", .int 5)] false)) == refused &&
     -- what the reader holds
     FnSpec.resolveSigFields ((Negation.installed "U" union)) 9 (.map [("a", w "U"), ("b", w "zed")] false)
       == .map [("a", union), ("b", w "zed")] false) = true := by
  native_decide

/-! ## As the kernel has it -/

/-- AS THE KERNEL HAS IT (NUR444): A FUNCTION SHAPE PRINTS AS THE RAW DUMP
    OF ITS FIELDS — each signature's parameters and returns, and of a
    parameter its name, its type, its pattern, whether it is optional,
    and whether it captures a word as a name (`/q`). A named shape reads
    as its name, and as the dump wherever its content is shown. -/
theorem nur444_a_function_shape_prints_as_a_dump :
    (canon i2i == "FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})" &&
     canon (shape [sigOf [TInteger, TString] [TInteger]])
       == "FunctionSignature({[{[{ Integer <nil> false false} { String <nil> false false}] [Integer]}]})" &&
     canon (shape [sigOf [TInteger] [TInteger], sigOf [TString] [TString]])
       == "FunctionSignature({[{[{ Integer <nil> false false}] [Integer]} {[{ String <nil> false false}] [String]}]})" &&
     canon (shape [.mk [.mk "n" TInteger none false false true {}] [TInteger] 1 (.boru [] [] false none [] []) false])
       == "FunctionSignature({[{[{n Integer <nil> true false}] [Integer]}]})" &&
     canon (shape [sigOf [] [TInteger]]) == "FunctionSignature({[{[] [Integer]}]})" &&
     canon (shape [.mk [.mk "n" TAtom none true false false {}] [TAtom] 1 (.boru [] [] false none [] []) false])
       == "FunctionSignature({[{[{n Atom <nil> false true}] [Atom]}]})" &&
     canon (.typedList i2i []) == "[:FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})]" &&
     canon named == "I2I" && coerceBoolean i2i) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR445): A SHAPE'S MEETS WITH A TYPE ARE NOT THE
    LATTICE'S. An unnamed shape has no meet with anything that is no
    function: not with itself, not with a shape its members satisfy, not
    with `Function`. A NAMED shape, against a bare type, reads the type's
    PARENT: the type is admitted — and is the answer — exactly where its
    parent is `Any`, is `FunctionSignature`, or is `Function` or under it.
    So it "meets" `Scalar` and `Type`, as themselves; meets another named
    shape that shares no member with it; and has no meet with `Any` or
    with `Function`. -/
theorem nur445_a_shapes_meets_with_a_type_are_not_the_lattices :
    (unify i2i i2i == none &&
     unify i2i (shape [sigOf [TNumber] [TInteger]]) == none &&
     unify i2i (.typeLit TFunction) == none && unify i2i (.typeLit TShape) == none &&
     (builtinTypes.all fun t =>
        let parent := ((typeChain t).drop 1).head?
        let admitted := parent.any fun p => conforms p TFunction || p == TAny || p == TShape
        unify named (.typeLit t) == (if admitted then some (.typeLit t) else none)
          && unify (.typeLit t) named == (if admitted then some (.typeLit t) else none)) &&
     unify named (.typeLit "Scalar") == some (.typeLit "Scalar") &&
     unify named (.typeLit TAny) == none && unify named (.typeLit TFunction) == none &&
     (let other := node "J2J" (shape [sigOf [TString] [TString]])
      unify named other == some other && unify other named == some named)) = true := by
  native_decide

/-- AS THE KERNEL HAS IT (NUR446): `def` OVER A SHAPE REMOVES A DEFINITION.
    The definition install does not bind a function shape. For each entry
    of the shape it takes off the most recent definition of the name with
    a signature of EXACTLY those types — the whole definition, with every
    signature it was written with; where none matches exactly nothing
    happens, and a value the name is bound to stays. A NAMED shape, whose
    node has no entries to read, binds nothing and removes nothing. And a
    PARAMETER handed a shape is not bound: the body reads the caller's
    variable — and at the call's close one definition of the CALLER's
    name is taken off, as if the parameter had been bound. -/
theorem nur446_def_over_a_shape_removes_a_definition :
    (let intSig := sigOf [TInteger] [TInteger]
     let strSig := sigOf [TString] [TString]
     let two : Defs := (fixtureDefs.push "f" (fnOf 9611 [intSig])).push "f" (fnOf 9612 [strSig])
     let one' : Defs := fixtureDefs.push "f" (fnOf 9613 [intSig, strSig])
     let valued : Defs := fixtureDefs.push "f" (.int 7)
     -- of two definitions the matching one goes; of one with two
     -- signatures, the whole
     (FnSpec.install two "f" i2i).stack "f" == [fnOf 9612 [strSig]] &&
     (FnSpec.install one' "f" i2i).stack "f" == [] &&
     -- no exact match: nothing; a value: left as it was
     (FnSpec.install one' "f" (shape [sigOf [TNumber] [TInteger]])).stack "f" == one'.stack "f" &&
     (FnSpec.install valued "f" i2i).stack "f" == [.int 7] &&
     -- a named shape binds nothing
     (FnSpec.install valued "f" named).stack "f" == [.int 7] && named.bindsNothing &&
     Defs.sigMatchesExactly intSig intSig && !Defs.sigMatchesExactly (sigOf [TNumber] [TInteger]) intSig &&
     -- through the machine
     out ([.endMark, w "def", w "f", .int 7, .endMark, w "def", w "f"] ++ fnsigTok [TInteger] [TInteger]
            ++ [.endMark, w "f"]) == ints [7] &&
     out ([.endMark, w "def", w "n", .int 1] ++ defH "n:Any" "Any" [w "n"] ++ [w "h"]
            ++ fnsigTok [TInteger] [TInteger]) == ints [1] &&
     out ([.endMark, w "def", w "n", .int 9, .endMark, w "def", w "n", .int 8]
            ++ defH "n:Any" "Any" [.str "in"] ++ [w "h"] ++ fnsigTok [TInteger] [TInteger]
            ++ [.endMark, w "n"]) == canonValues [.str "in", .int 9]) = true := by
  native_decide

/-- A signature of one parameter that carries a pattern. -/
def sigPat (t : TypeId) (pattern : Value) : Sig :=
  .mk [.mk "" t (some pattern) false false false {}] [TInteger] 1 (.boru [] [] false none [] []) false

/-- AS THE KERNEL HAS IT (NUR447): THE SHAPE RULE DOES NOT READ A
    FUNCTION'S OWN PATTERN. Where both parameters carry a pattern the two
    must unify. Where the shape's has none, the function's is not looked
    at: a function that takes only `5` satisfies a shape that hands it any
    Integer — and a slot declared as the shape hands its body a function
    that refuses `7`. And two patterns need only MEET: a function of maps
    of Integers satisfies a shape that hands it maps of any Number. The
    dump of a shape prints a pattern as the engine prints a value. -/
theorem nur447_the_shape_rule_does_not_read_a_functions_own_pattern :
    (let plain := sigOf [TInteger] [TInteger]
     let lit (n : Int) := sigPat TInteger (.int n)
     let mapOf (t : TypeId) := sigPat TMap (.typedMap (.typeLit t) [])
     -- both carry one: they must unify
     sigSatisfies (lit 5) (lit 5) && !sigSatisfies (lit 6) (lit 5) &&
     -- the shape's alone: nothing is asked of the function
     sigSatisfies plain (lit 5) &&
     -- the function's alone: not read
     sigSatisfies (lit 5) plain &&
     (ints5.all fun n => sigSatisfies (lit n) plain) &&
     -- two patterns need only meet
     sigSatisfies (mapOf TInteger) (mapOf TNumber) && sigSatisfies (mapOf TNumber) (mapOf TInteger) &&
     !sigSatisfies (mapOf TString) (mapOf TInteger) &&
     -- at any depth, and where a field is a union: `{a:{b:{c: Integer tor String}}}`
     (let deep (v : Value) := sigPat TMap (.map [("a", .map [("b", .map [("c", v)] false)] false)] false)
      sigSatisfies (deep union) (deep (.int 5)) && sigSatisfies (deep (.int 5)) (deep union) &&
      !sigSatisfies (deep union) (deep (.bool true)) &&
      sigSatisfies (deep union) (deep (.bounded TInteger none false (some (.int 20)) false))) &&
     -- through the machine: the slot takes it, and the body's call fails
     out (typeqI2I ++ defH "g:I2I" "Any" [w "g", .int 5] ++ [w "h"] ++ fnTok5) == ints [1] &&
     out (typeqI2I ++ defH "g:I2I" "Any" [w "g", .int 7] ++ [w "h"] ++ fnTok5) == refused &&
     -- the print of a pattern in a shape
     canon (shape [lit 5]) == "FunctionSignature({[{[{ Integer 5 false false}] [Integer]}]})" &&
     canon (shape [sigPat TMap (.typedMap (.disjunct [.typeLit TInteger, .typeLit TString]) [])])
       == "FunctionSignature({[{[{ Map {:Integer tor String} false false}] [Integer]}]})" &&
     canon (shape [sigPat TMap (.map [("a", w "foo")] false)])
       == "FunctionSignature({[{[{ Map {a:word(foo)} false false}] [Integer]}]})") = true := by
  native_decide

end Boru.Core.FnShape
