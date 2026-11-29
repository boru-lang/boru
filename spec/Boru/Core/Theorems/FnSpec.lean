/-
  Boru.Core.Theorems.FnSpec — a function's specification, read and
  installed.

  THE READER turns a written list — parameters, returns, a body, a triple
  per overload — into signatures. Each element of a parameter list says
  one thing: a name and a type, a type alone, a value the slot admits
  exactly, where the forward barrier stands, that the parameter before it
  may be left out. A declared return is a type, or more than a type, and
  then what the lattice cannot say is a pattern the returned value must
  unify with.

  THE INSTALL is what binding a function by name does to it. Optional
  parameters become signatures, a redefinition of the same parameter
  types replaces, and every body is asked then whether its frames record.

  Three things are stated as the kernel has them, and marked: the reader
  takes fewer declarations where no name is written (NUR409); an optional
  parameter whose type has no base value is silently not optional
  (NUR410); and the value `none` in a declaration constrains nothing
  (NUR408).

  The first theorems read the reader's own output; the rest run the
  machine over the corpus fixture — `fn spec` answers the function as the
  reader leaves it, `def name value` installs — and all are discharged by
  `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.Tail

namespace Boru.Core.FnSpecThm
open Boru.Core
open Boru.Core.Counted (w ws outWith ints)

/-- A written triple. -/
def triple (params returns body : List Value) : List Value :=
  [.list params false, .list returns false, .list body false]

/-- The signatures the reader makes of a specification, or nothing. -/
def read (spec : List Value) : List Sig :=
  match FnSpec.parseTriples Boru.Corespec.fixtureDefs spec with
  | .ok sigs => sigs
  | .error _ => []

def refused (spec : List Value) : Bool :=
  match FnSpec.parseTriples Boru.Corespec.fixtureDefs spec with
  | .ok _ => false
  | .error _ => true

/-- `; def name ( fn spec ) ;` -/
def defn (name : String) (spec : List Value) : List Value :=
  [.endMark, w "def", w name, .openParen, w "fn", .list spec false, .closeParen, .endMark]

def out (tape : List Value) : String := outWith Boru.Corespec.fixtureDefs tape

def names (s : Sig) : List String := s.params.map Param.name
def types (s : Sig) : List TypeId := s.params.map Param.type
def patterns (s : Sig) : List (Option String) := s.params.map fun p => p.pattern.map canon
def optionals (s : Sig) : List Bool := s.params.map Param.optional
def quotes (s : Sig) : List Bool := s.params.map Param.quote

/-! ## The reader -/

/-- A PARAMETER LIST IS READ ELEMENT BY ELEMENT. `name:Type` is a named
    parameter; `|` sets the barrier where it stands — with none, every
    parameter is forward; `name?:Type` and a `?` after a parameter both
    make it optional; `/q` after the type makes it capture a name. -/
theorem a_parameter_list_is_read_element_by_element :
    (let s := (read (triple [w "n:Integer", w "|", w "m?:String", w "k:Atom/q", w "?"] [] [])).headD
        (.mk [] [] 0 (.native "") false)
     names s == ["n", "m", "k"] &&
     types s == [TInteger, TString, TAtom] &&
     s.barrier == 1 &&
     optionals s == [false, true, true] &&
     quotes s == [false, false, true] &&
     -- with no `|`, all forward; a leading one, none
     ((read (triple [w "n:Integer", w "m:Integer"] [] [])).map Sig.barrier) == [2] &&
     ((read (triple [w "|", w "n:Integer", w "m:Integer"] [] [])).map Sig.barrier) == [0]) = true := by
  native_decide

/-- A BARE TYPE IS AN UNNAMED PARAMETER, AND A VALUE IS A PARAMETER THAT
    ADMITS EXACTLY IT: the value's family is the slot's type and the value
    its pattern. A keyword — `/q` after a name that is no type — is an
    Atom slot whose pattern is that name. -/
theorem a_type_or_a_value_alone_is_an_unnamed_parameter :
    (let s := (read (triple [.typeLit TInteger, w "Number", .int 7, .str "a", w "kw:on/q"] [] [])).headD
        (.mk [] [] 0 (.native "") false)
     names s == ["", "", "", "", "kw"] &&
     types s == [TInteger, "Scalar/Number", TInteger, TString, TAtom] &&
     patterns s == [none, none, some "7", some "'a'", some "on/q"]) = true := by
  native_decide

/-- A DECLARATION IS A TYPE AND, WHERE IT SAYS MORE, A PATTERN
    (`ResolveSigType`). A type is itself; a name the type it names; a
    scalar its family with itself as the pattern; a union `Any` with the
    union as the pattern; a string that could never name a type the
    string, and one shaped like a type name that names none an error. -/
theorem a_declaration_is_a_type_and_perhaps_a_pattern :
    (let r (v : Value) : Option (TypeId × Option String) :=
       match FnSpec.resolveSigType Boru.Corespec.fixtureDefs v with
       | .ok (t, p) => some (t, p.map canon)
       | .error _ => none
     r (.typeLit TString) == some (TString, none) &&
     r (w "Integer") == some (TInteger, none) &&
     r (.str "Integer") == some (TInteger, none) &&
     r (.int 7) == some (TInteger, some "7") &&
     r (.bool true) == some (TBoolean, some "true") &&
     r (.str "ok") == some (TString, some "'ok'") &&
     r (.disjunct [.typeLit TInteger, .typeLit TString]) == some (TAny, some "Integer tor String") &&
     r (.list [.int 1] false) == some (TList, some "[1]") &&
     r (.str "Nosuch") == none &&
     r (w "nosuch") == none) = true := by
  native_decide

/-- A PART THAT IS NOT A LIST STANDS FOR THE LIST OF ITSELF, several
    triples are several signatures, and a list that is no whole number of
    triples reads as the whole ones it holds. -/
theorem triples_and_their_short_forms :
    (canon (.fn "" (read [w "n:Integer", .typeLit TInteger, w "n"]) 0 false)
        == canon (.fn "" (read (triple [w "n:Integer"] [.typeLit TInteger] [w "n"])) 0 false) &&
      (read (triple [w "n:Integer"] [] [.int 1] ++ triple [w "n:String"] [] [.int 2])).length == 2 &&
      (read (triple [w "n:Integer"] [] [.int 1] ++ [.list [] false])).length == 1) = true := by
  native_decide

/-- A TYPED LIST IS READ AS THE LIST OF ITS RETAINED ELEMENTS, in every
    part of a specification that may be a list (core/go `AsList`): as the
    parameters, as the returns and as the body it reads exactly as the
    plain list of the same elements does — and with nothing retained it is
    the empty list. -/
theorem a_typed_list_is_the_list_of_its_elements :
    (let typed (elems : List Value) : Value := .typedList (.typeLit TInteger) elems
     let same (a b : List Value) : Bool :=
       canon (.fn "" (read a) 0 false) == canon (.fn "" (read b) 0 false) && (read a).length == 1
     same [typed [w "n:Integer"], .list [.typeLit TInteger] false, .list [w "n"] false]
          (triple [w "n:Integer"] [.typeLit TInteger] [w "n"]) &&
     same [.list [w "n:Integer"] false, typed [.typeLit TInteger], .list [w "n"] false]
          (triple [w "n:Integer"] [.typeLit TInteger] [w "n"]) &&
     same [.list [w "n:Integer"] false, .list [.typeLit TInteger] false, typed [w "n"]]
          (triple [w "n:Integer"] [.typeLit TInteger] [w "n"]) &&
     same [typed [], typed [], typed []] (triple [] [] [])) = true := by
  native_decide

/-- NUR409, AS THE KERNEL HAS IT — recorded, not the rule. WITHOUT A NAME
    THE READER TAKES LESS. A union, a list and `none` are declarations —
    `resolveSigType` reads each — and a parameter list refuses each where
    no name is written before it. -/
theorem an_unnamed_parameter_is_read_by_a_shorter_list :
    ([Value.disjunct [.typeLit TInteger, .typeLit TString], .list [.int 1] false, .none].all fun v =>
      (match FnSpec.resolveSigType Boru.Corespec.fixtureDefs v with | .ok _ => true | .error _ => false) &&
      refused (triple [v] [] [])) = true := by
  native_decide

/-- NUR408, AS THE KERNEL HAS IT — recorded, not the rule. THE VALUE
    `none` IN A DECLARATION CONSTRAINS NOTHING: it resolves to `Any` with
    no pattern, where every other scalar is its family and itself. -/
theorem the_value_none_constrains_nothing :
    ((match FnSpec.resolveSigType Boru.Corespec.fixtureDefs .none with
      | .ok (t, p) => t == TAny && p.isNone
      | .error _ => false) &&
     (match FnSpec.resolveSigType Boru.Corespec.fixtureDefs (.typeLit TNone) with
      | .ok (t, p) => t == TNone && p.isNone
      | .error _ => false)) = true := by
  native_decide

/-- NUR411, AS THE KERNEL HAS IT — recorded, not the rule. A NAME BOUND
    TO A TYPE BODY THAT IS NOT A BARE TYPE IS A WILDCARD. Bound to a bare
    type the name is that type; bound to a union — which constrains when
    it is written in place — it is `Any` with no pattern; bound to a
    value that is no type it names nothing. -/
theorem a_name_bound_to_a_union_constrains_nothing :
    (let union := Value.disjunct [.typeLit TInteger, .typeLit TString]
     let r (bound : Value) : Option (TypeId × Bool) :=
       match FnSpec.resolveSigType (Boru.Corespec.fixtureDefs.push "x" bound) (w "x") with
       | .ok (t, p) => some (t, p.isSome)
       | .error _ => none
     r (.typeLit TInteger) == some (TInteger, false) &&
     r union == some (TAny, false) &&
     r (.typedList (.typeLit TInteger) []) == some (TAny, false) &&
     r (.int 5) == none &&
     -- written in place, the union is the pattern
     (match FnSpec.resolveSigType Boru.Corespec.fixtureDefs union with
      | .ok (t, p) => t == TAny && p.isSome
      | .error _ => false)) = true := by
  native_decide

/-! ## What the signatures do -/

/-- A VALUE WRITTEN AS A PARAMETER ADMITS EXACTLY THAT VALUE. -/
theorem a_literal_parameter_admits_exactly_it :
    ([0, 7, -3].all fun (k : Int) =>
      let f := defn "f" (triple [.int k] [.typeLit TInteger] [])
      out (f ++ [w "f", .int k]) == ints [k] &&
      out (f ++ [w "f", .int (k + 1)]) == "ERROR:signature_error") = true := by
  native_decide

/-- A RETURN THAT IS MORE THAN A TYPE IS CHECKED AGAINST ITS PATTERN. A
    union's type is `Any`, which admits everything: the union is the
    check. A literal return admits exactly the literal. -/
theorem a_return_pattern_is_checked :
    (let union := defn "f" (triple [w "n:Any"] [.disjunct [.typeLit TInteger, .typeLit TString]] [w "n"])
     let lit := defn "f" (triple [w "n:Any"] [.int 7] [w "n"])
     out (union ++ [w "f", .int 5]) == ints [5] &&
     out (union ++ [w "f", .str "a"]) == canonValues [.str "a"] &&
     out (union ++ [w "f", .bool true]) == "ERROR:type_error" &&
     out (lit ++ [w "f", .int 7]) == ints [7] &&
     out (lit ++ [w "f", .int 8]) == "ERROR:type_error") = true := by
  native_decide

/-- SEVERAL RETURNS ARE CHECKED BY POSITION, and none declared is none
    checked. -/
theorem several_returns_by_position :
    (let two := defn "f" (triple [w "n:Integer"] [.typeLit TInteger, .typeLit TString] [w "n", .str "a"])
     let swapped := defn "f" (triple [w "n:Integer"] [.typeLit TInteger, .typeLit TString] [.str "a", w "n"])
     let none := defn "f" (triple [w "n:Integer"] [] [w "n", w "n", w "n"])
     out (two ++ [w "f", .int 5]) == canonValues [.int 5, .str "a"] &&
     out (swapped ++ [w "f", .int 5]) == "ERROR:type_error" &&
     out (none ++ [w "f", .int 5]) == ints [5, 5, 5]) = true := by
  native_decide

/-! ## The install -/

/-- The signatures a name dispatches over. -/
def sigsOf (tape : List Value) (name : String) : List Sig :=
  match runDefs Boru.Corespec.fixtureNatives Boru.Corespec.fixtureDefs tape with
  | some d => (d.lookup? name).getD []
  | none => []

/-- How many bindings a name holds after a program. -/
def depthOf (tape : List Value) (name : String) : Nat :=
  match runDefs Boru.Corespec.fixtureNatives Boru.Corespec.fixtureDefs tape with
  | some d => d.depth name
  | none => 0

/-- OPTIONAL PARAMETERS BECOME SIGNATURES AT THE INSTALL. The function as
    the reader leaves it has the one signature that was written. Installed,
    it has one for every way of leaving optional parameters out — two,
    four, eight — and a call that leaves one out is given its type's base
    value. -/
theorem optional_parameters_become_signatures :
    ([1, 2, 3].all fun k =>
      let params := (["n?:Integer", "m?:String", "k?:Boolean"].take k).map w
      (read (triple params [] [])).length == 1 &&
      (sigsOf (defn "f" (triple params [] [])) "f").length == 2 ^ k) &&
    (let f := defn "f" (triple [w "n?:Integer", w "m?:String"] [] [.list [w "n", w "m"] true])
     out (f ++ [w "f"]) == canonValues [.list [.int 0, .str ""] false] &&
     out (f ++ [w "f", .int 5]) == canonValues [.list [.int 5, .str ""] false] &&
     out (f ++ [w "f", .str "a"]) == canonValues [.list [.int 0, .str "a"] false] &&
     out (f ++ [w "f", .int 5, .str "a"]) == canonValues [.list [.int 5, .str "a"] false]) = true := by
  native_decide

/-- THE ADDED SIGNATURE CALLS THE FUNCTION BY THE NAME IT WAS INSTALLED
    UNDER: its body is the name and the arguments, the one left out as its
    base value. -/
theorem the_added_signature_calls_by_name :
    (["f", "g", "area"].all fun name =>
      out (defn name (triple [w "n?:Integer"] [.typeLit TInteger] [w "n"]) ++ [.word { name := name, forceVal := true }])
        == s!"fn [[n:Integer][Integer][n] [][Integer][{name} 0]]") = true := by
  native_decide

/-- NUR410, AS THE KERNEL HAS IT — recorded, not the rule. A TYPE WITH NO
    BASE VALUE MAKES `?` DO NOTHING: no signature is added, and the call
    that leaves the parameter out matches nothing. So does a literal the
    base value is not. -/
theorem an_optional_without_a_base_value_adds_nothing :
    ([w "n?:Any", w "n?:Function", w "n?:Scalar"].all fun p =>
      (sigsOf (defn "f" (triple [p] [] [w "n"])) "f").length == 1 &&
      out (defn "f" (triple [p] [] [w "n"]) ++ [w "f"]) == "ERROR:signature_error") = true := by
  native_decide

/-- A REDEFINITION REPLACES; OTHER PARAMETER TYPES STACK. Installed twice
    with the same parameter types — whatever the names, returns and body —
    the name holds one definition; with different types, two; and a value
    that is no function is simply bound over what is there. -/
theorem a_redefinition_replaces :
    (let a := defn "f" (triple [w "n:Integer"] [] [.int 1])
     let same := defn "f" (triple [w "m:Integer"] [.typeLit TInteger] [.int 2])
     let other := defn "f" (triple [w "n:String"] [] [.int 3])
     depthOf (a ++ same) "f" == 1 &&
     out (a ++ same ++ [w "f", .int 5]) == ints [2] &&
     depthOf (a ++ other) "f" == 2 &&
     out (a ++ other ++ [w "f", .int 5, w "f", .str "x"]) == ints [1, 3] &&
     depthOf (a ++ [w "def", w "f", .int 7, .endMark]) "f" == 2) = true := by
  native_decide

/-- A HOST WORD IS LOCKED: the install's replacement passes over it. A
    function defined over a host word with the word's own parameter types
    stacks on it — the name holds both, the function is tried first, and
    unbinding the function shows the word again. A second function of
    those types replaces the first, and the word is still beneath. -/
theorem a_host_word_survives_a_redefinition :
    (let over := defn "negq" (triple [w "n:Integer"] [.typeLit TInteger] [.int 7])
     let again := defn "negq" (triple [w "m:Integer"] [.typeLit TInteger] [.int 8])
     depthOf over "negq" == 2 &&
     out (over ++ [w "negq", .int 5]) == ints [7] &&
     out (over ++ [w "undef", w "negq", w "negq", .int 5]) == ints [-5] &&
     depthOf (over ++ again) "negq" == 2 &&
     out (over ++ again ++ [w "negq", .int 5, w "undef", w "negq", w "negq", .int 5]) == ints [8, -5]) = true := by
  native_decide

/-- A BODY IS ASKED AT THE INSTALL whether its frames record: the reader
    leaves the question open — a function value is asked at each call —
    and the install answers it for every signature it compiles. -/
theorem the_install_answers_the_frame_question :
    (let open? (s : Sig) : Bool := match s with
       | .mk _ _ _ (.boru _ _ _ fs _ _) _ => fs.isNone
       | _ => false
     let spec := triple [w "n?:Integer"] [] [w "def", w "y", w "n", .endMark, w "y"]
     (read spec).all open? &&
     (sigsOf (defn "f" spec) "f").all (fun s => !open? s) &&
     -- and the answer is the body's: this one binds
     out (defn "f" spec ++ [w "f", .int 5, w "y"]) == "ERROR:undefined_word") = true := by
  native_decide

/-! ## The pair -/

/-- `name: item` — the pair. -/
def pr (name : String) (v : Value) : Value := .pairs [(name, v)]

/-- A PAIR IS THE MAP OF ITS ENTRIES to every word: it prints as one,
    unifies as one — with a map of the same entry, and with no other —
    and a pair of a type is a shape a map is held to. What sets it apart
    is that it is a map SHAPE, a type: a type-arg slot takes it, where it
    refuses the map of the same entry — handed through a word or bound to
    a name, it is still a pair. -/
theorem a_pair_is_the_map_of_its_entries :
    (let five := pr "n" (.int 5)
     let m (es : List (String × Value)) : Value := .map es false
     out [five] == "{n:5}" &&
     out [w "unifyq", five, m [("n", .int 5)]] == "true" &&
     out [w "unifyq", five, m [("n", .int 6)]] == "false" &&
     out [w "unifyq", five, m [("n", .int 5), ("m", .int 1)]] == "false" &&
     out [w "meetq", pr "n" (.typeLit TInteger), m [("n", .int 5)]] == "{n:5}" &&
     out [w "tyq", pr "n" (.typeLit TInteger)] == "{n:Integer}" &&
     out [w "tyq", m [("n", .typeLit TInteger)]] == "ERROR:signature_error" &&
     out [w "tyq", .openParen, w "dupq", five, .closeParen] == "{n:5} {n:5}" &&
     out [w "def", w "k", five, .endMark, w "tyq", w "k"] == "{n:5}") = true := by
  native_decide

/-- A PAIR IN A SPECIFICATION IS A NAMED PARAMETER — the reader's own
    form, of which the word `name:Type` is another spelling: the two read
    to the same signature. A name ending in `?` is optional. And the
    pair's type may be what no word can say: a typed container and a map
    shape — the slot's pattern — a value the slot admits exactly, a
    union; a union with `None` among its alternatives is an OPTIONAL
    parameter, typed by the first that is not. A named return is a pair
    too. -/
theorem a_pair_is_a_named_parameter :
    (let one (ps : List Value) : Sig := (read (triple ps [] [])).headD (.mk [] [] 0 (.native "") false)
     let tInt : Value := .typeLit TInteger
     read (triple [pr "n" tInt, pr "m?" (w "String")] [] []) == read (triple [w "n:Integer", w "m?:String"] [] []) &&
     types (one [pr "xs" (.typedList tInt [])]) == [TList] &&
     patterns (one [pr "xs" (.typedList tInt [])]) == [some "[:Integer]"] &&
     types (one [pr "o" (.map [("a", tInt)] false)]) == [TMap] &&
     patterns (one [pr "n" (.int 5)]) == [some "5"] &&
     types (one [pr "n" (.disjunct [tInt, .typeLit TString])]) == [TAny] &&
     optionals (one [pr "n" (.disjunct [tInt, .typeLit TNone])]) == [true] &&
     types (one [pr "n" (.disjunct [tInt, .typeLit TNone])]) == [TInteger] &&
     (read (triple [pr "n" tInt] [pr "r" tInt] [])).map Sig.returns == [[TInteger]] &&
     refused (triple [pr "9x" tInt] [] []) &&
     refused (triple [pr "n" (w "Nosuch")] [] []) &&
     refused (triple [pr "n" tInt] [pr "9r" tInt] []) &&
     refused (triple [.pairs [("a", tInt), ("b", tInt)]] [] [])) = true := by
  native_decide

/-- NUR495, AS THE KERNEL HAS IT: an OPTIONAL parameter typed by a union
    keeps ONE alternative — the first that is not `None` — whether
    `None` among them made it optional or its name's `?` did. The others
    are dropped: a value of one of them finds only the signature that
    omits the parameter, which answers the base value and leaves the
    value where it was. A union that is not optional is the slot's
    pattern whole. -/
theorem nur495_an_optional_union_keeps_one_alternative :
    (let one (ps : List Value) : Sig := (read (triple ps [] [])).headD (.mk [] [] 0 (.native "") false)
     let tInt : Value := .typeLit TInteger
     let tStr : Value := .typeLit TString
     let f (p : Value) := defn "f" (triple [p] [.typeLit TAny] [w "n"])
     types (one [pr "n" (.disjunct [tInt, tStr, .typeLit TNone])]) == [TInteger] &&
     types (one [pr "n?" (.disjunct [tInt, tStr])]) == [TInteger] &&
     types (one [pr "n?" (.disjunct [tStr, tInt])]) == [TString] &&
     types (one [pr "n" (.disjunct [tInt, tStr])]) == [TAny] &&
     out (f (pr "n" (.disjunct [tInt, tStr, .typeLit TNone])) ++ [w "f", .int 5]) == "5" &&
     out (f (pr "n" (.disjunct [tInt, tStr, .typeLit TNone])) ++ [w "f", .str "a"]) == canonValues [.int 0, .str "a"] &&
     out (f (pr "n" (.disjunct [tInt, tStr])) ++ [w "f", .str "a"]) == canon (.str "a")) = true := by
  native_decide

/-- A PAIR IS A MAP TO A CONSTRUCTOR, wherever in the operand it stands:
    `make` builds a record from one, and from a list of them as from a
    list of named fields. -/
theorem a_pair_is_a_map_to_a_constructor :
    (let rec2 := [Value.openParen, w "recq", .list [.map [("a", .typeLit TInteger)] false, .map [("b", .typeLit TString)] false] false, .closeParen]
     out ([w "makeq"] ++ rec2 ++ [Value.list [pr "b" (.str "x"), pr "a" (.int 5)] false]) == "{a:5 b:'x'}" &&
     out ([w "makeq", .openParen, w "recq", .list [pr "a" (.typeLit TInteger)] false, .closeParen, pr "a" (.int 5)]) == "{a:5}") = true := by
  native_decide

/-- A TYPE WRITTEN AS AN EXPRESSION IS RUN where the specification is
    read, and must leave ONE value — the type: a complement, a bounded
    scalar, a union. It is enforced as a type written in place is. An
    expression that fails, and one that leaves two values or none, is
    the reader's refusal; and what it defines stays defined. A return
    written as an expression is run the same. -/
theorem a_type_written_as_an_expression_is_run :
    (let f (t : List Value) := defn "f" (triple [pr "n" (.parenExpr t)] [.typeLit TAny] [w "n"])
     let notInt := [w "notq", Value.typeLit TInteger]
     out (f notInt ++ [w "f", .str "a"]) == canon (.str "a") &&
     out (f notInt ++ [w "f", .int 5]) == "ERROR:signature_error" &&
     out (f [w "gtq", .int 10, .typeLit TInteger] ++ [w "f", .int 12]) == "12" &&
     out (f [w "gtq", .int 10, .typeLit TInteger] ++ [w "f", .int 5]) == "ERROR:signature_error" &&
     out (f [.int 1, .int 2] ++ [w "f", .int 5]) == "ERROR:fn_invalid_spec" &&
     out (f [w "boomq", .int 1] ++ [w "f", .int 5]) == "ERROR:fn_invalid_spec" &&
     out (f [] ++ [w "f", .int 5]) == "ERROR:fn_invalid_spec" &&
     out (f [w "typeq", w "K", .typeLit TInteger, .endMark, w "K"] ++ [w "f", .int 5, .endMark, w "K"]) == "5 Integer" &&
     out (defn "g" (triple [pr "n" (.typeLit TInteger)] [pr "r" (.parenExpr notInt)] [w "n"]) ++ [w "g", .int 5])
       == "ERROR:type_error") = true := by
  native_decide

/-- NUR493, AS THE KERNEL HAS IT: a type the reader does not know,
    written as a parameter's type, constrains nothing. A FUNCTION SHAPE
    written in place — what `(fnsig ...)` leaves — is such a type: the
    slot is `Any`, and takes every value, where the same shape under a
    name is the slot's type and refuses what does not satisfy it. -/
theorem nur493_a_type_the_reader_does_not_know_constrains_nothing :
    (let shape := [w "fnsig", Value.list [.list [.typeLit TInteger] false, .list [.typeLit TInteger] false] false]
     let f := defn "f" (triple [pr "g" (.parenExpr shape)] [.typeLit TAny] [.int 1])
     let named := [w "typeq", w "Mp", .openParen] ++ shape ++ [.closeParen, .endMark]
       ++ defn "h" (triple [w "g:Mp"] [.typeLit TAny] [.int 1])
     out (f ++ [w "f", .int 5, w "f", .str "x"]) == "1 1" &&
     out (f ++ [.word { name := "f", forceVal := true }]) == "fn [[g:Any][Any][1]]" &&
     out (named ++ [w "h", .int 5]) == "ERROR:signature_error") = true := by
  native_decide

/-! ## Slots of an options, a record and a table type -/

/-- `; typeq Op ( makeq Options fields ) ;` -/
def optionsType (name : String) (fields : List (String × Value)) : List Value :=
  [.endMark, w "typeq", w name, .openParen, w "makeq", .typeLit TOptions, .map fields false, .closeParen, .endMark]

/-- `; typeq Rc ( recq [ {a: Integer} ] ) ;` -/
def recordType (name : String) : List Value :=
  [.endMark, w "typeq", w name, .openParen, w "recq", .list [.map [("a", .typeLit TInteger)] false] false,
    .closeParen, .endMark]

/-- AN `Options` SLOT TAKES A MAP. `Options` is the type of options
    types, and no map is a member of it; but a parameter declared
    `Options` is how a word says it takes keyword arguments, so the slot
    takes whatever sits at `Map` and has content — a plain map, the
    empty one, a pair, a typed map — and refuses everything else, the
    bare `Map` and `Options` among it. -/
theorem an_options_slot_takes_a_map :
    (let f := defn "f" (triple [w "o:Options"] [.typeLit TAny] [w "o"])
     optionsSlotTakes (.map [("a", .int 5)] false) && optionsSlotTakes (.map [] false) &&
     optionsSlotTakes (pr "a" (.int 5)) && optionsSlotTakes (.typedMap (.typeLit TInteger) [("a", .int 1)]) &&
     !optionsSlotTakes (.typeLit TMap) && !optionsSlotTakes (.typeLit TOptions) &&
     !optionsSlotTakes (.int 5) && !optionsSlotTakes (.list [.int 1] false) &&
     out (f ++ [w "f", .map [("a", .int 5)] false]) == "{a:5}" &&
     out (f ++ [.map [("a", .int 5)] false, w "f"]) == "{a:5}" &&
     out (f ++ [w "f", .int 5]) == "ERROR:signature_error" &&
     out (f ++ [w "f", .typeLit TMap]) == "ERROR:signature_error") = true := by
  native_decide

/-- NUR497, AS THE KERNEL HAS IT: the rule above asks only where a value
    SITS and whether it has content, so an `Options` slot takes a TYPE
    written out — an options type, a record type, the bare typed map —
    and refuses the same types under a NAME, a name being a bare node:
    the named options type among them, the one thing the slot is named
    for. And the RETURN asks another question — is the value an
    `Options` — which no map answers: the map an `Options` parameter
    took is refused where the same word declares it returns one. -/
theorem nur497_an_options_slot_asks_where_a_value_sits :
    (let f := defn "f" (triple [w "o:Options"] [.typeLit TAny] [.str "ok"])
     let back := defn "f" (triple [w "o:Options"] [.typeLit TOptions] [w "o"])
     let written := [Value.openParen, w "makeq", .typeLit TOptions, .map [("a", .int 1)] false, .closeParen]
     optionsSlotTakes (.options [("a", .int 1)]) && optionsSlotTakes (.record [("a", .typeLit TInteger)]) &&
     optionsSlotTakes (.typedMap (.typeLit TInteger) []) &&
     out (f ++ [w "f"] ++ written) == "'ok'" &&
     out (optionsType "Op" [("a", .int 1)] ++ f ++ [w "f", w "Op"]) == "ERROR:signature_error" &&
     out (recordType "Rc" ++ f ++ [w "f", w "Rc"]) == "ERROR:signature_error" &&
     out (back ++ [w "f", .map [("a", .int 5)] false]) == "ERROR:type_error" &&
     !(Value.map [("a", .int 5)] false).is TOptions) = true := by
  native_decide

/-- AN ARGUMENT AT AN OPTIONS SLOT ARRIVES COMPLETE. Where a parameter's
    pattern is an options type, the fields the caller left out are
    filled with their defaults — after the caller's own entries, which
    stand as written, and in the type's order — so the body, and the
    args list, hold a whole map. A field whose default is `None` stays
    absent; a REQUIRED field left out refuses the call; a union's
    default is its first alternative that is a value. The type itself,
    handed as the argument, is not filled. -/
theorem an_argument_at_an_options_slot_arrives_complete :
    (let fields : List (String × Value) := [("a", .int 1), ("b", .str "x")]
     let op := optionsType "Op" fields
     let f := defn "f" (triple [pr "o" (w "Op")] [.typeLit TAny] [w "o"])
     let call (m : List (String × Value)) := out (op ++ f ++ [w "f", .map m false])
     fillOptionDefaults fields (.map [("b", .str "q")] false) == .map [("b", .str "q"), ("a", .int 1)] false &&
     fillOptionDefaults fields (.map [("a", .int 5), ("b", .str "q")] false) == .map [("a", .int 5), ("b", .str "q")] false &&
     fillOptionDefaults [("a", .int 1), ("c", .disjunct [.typeLit TInteger, .typeLit TNone])] (.map [] false)
       == .map [("a", .int 1)] false &&
     fillOptionDefaults [("a", .disjunct [.int 1, .int 2])] (.map [] false) == .map [("a", .int 1)] false &&
     fillOptionDefaults fields (.int 5) == .int 5 &&
     call [("a", .int 5)] == "{a:5 b:'x'}" && call [] == "{a:1 b:'x'}" && call [("b", .str "q")] == "{b:'q' a:1}" &&
     call [("c", .int 5)] == "ERROR:signature_error" && call [("a", .str "z")] == "ERROR:signature_error" &&
     out (op ++ f ++ [.map [] false, w "f"]) == "{a:1 b:'x'}" &&
     out (op ++ f ++ [w "f", w "Op"]) == "Op" &&
     out (op ++ defn "f" (triple [pr "o" (w "Op")] [.typeLit TAny] [w "argsq"]) ++ [w "f", .map [] false])
       == "[{a:1 b:'x'}]" &&
     out (optionsType "Op" [("a", .typeLit TInteger), ("b", .str "x")] ++ f ++ [w "f", .map [] false])
       == "ERROR:signature_error") = true := by
  native_decide

/-- NUR496, AS THE KERNEL HAS IT: a parameter of an options or a record
    type means one thing with a name and another without. NAMED, it is a
    `Map` slot with the type's fields as its pattern: an options type's
    defaults are filled, and a record type takes the maps that have its
    fields. WITHOUT A NAME it is the type's own node: nothing is filled,
    and a record type — which no map is a member of (NUR454) — takes no
    map at all, only itself. -/
theorem nur496_a_name_changes_what_a_structural_parameter_means :
    (let op := optionsType "Op" [("a", .int 1), ("b", .str "x")]
     let rc := recordType "Rc"
     let named (t : String) := defn "f" (triple [pr "o" (w t)] [.typeLit TAny] [w "o"])
     let bare (t : String) := defn "f" (triple [w t] [.typeLit TAny, .typeLit TAny] [.str "hit"])
     let fv : Value := .word { name := "f", forceVal := true }
     out (op ++ named "Op" ++ [fv]) == "fn [[o:Map][Any][o]]" &&
     out (op ++ bare "Op" ++ [fv]) == "fn [[:Op][Any Any]['hit']]" &&
     out (op ++ named "Op" ++ [w "f", .map [("a", .int 5)] false]) == "{a:5 b:'x'}" &&
     out (op ++ bare "Op" ++ [w "f", .map [("a", .int 5)] false]) == "{a:5} 'hit'" &&
     out (rc ++ named "Rc" ++ [w "f", .map [("a", .int 1)] false]) == "{a:1}" &&
     out (rc ++ bare "Rc" ++ [w "f", .map [("a", .int 1)] false]) == "ERROR:signature_error" &&
     out (rc ++ bare "Rc" ++ [w "f", w "Rc"]) == "Rc 'hit'") = true := by
  native_decide

/-- A TABLE TYPE, AND THE TYPES UNDER A BOUND, WRITTEN AS A PARAMETER'S
    TYPE. A table type sits at `List`: the slot is `List` with the table
    type as its pattern — which takes the table type and no list of
    rows. The types under a bound are a `Type` slot with the bound as
    its pattern: a type within it is taken, one outside it and a value
    are not. And an expression with NO NAME before it is not run: the
    specification is refused (NUR409). -/
theorem a_table_type_and_a_bound_written_in_place :
    (let rc := recordType "Rc"
     let table := Value.parenExpr [w "tableq", w "Rc"]
     let bound := Value.parenExpr [w "ofq", .typeLit TType, .list [.typeLit TMap] false]
     let f (t : Value) := defn "f" (triple [pr "o" t] [.typeLit TAny] [.str "ok"])
     let fv : Value := .word { name := "f", forceVal := true }
     out (rc ++ f table ++ [fv]) == "fn [[o:List][Any]['ok']]" &&
     out (rc ++ f table ++ [w "f", .openParen, w "tableq", w "Rc", .closeParen]) == "'ok'" &&
     out (rc ++ f table ++ [w "f", .list [.map [("a", .int 1)] false] false]) == "ERROR:signature_error" &&
     out (f bound ++ [fv]) == "fn [[o:Type][Any]['ok']]" &&
     out (f bound ++ [w "f", .typeLit TMap]) == "'ok'" &&
     out (f bound ++ [w "f", .typeLit TInteger]) == "ERROR:signature_error" &&
     out (f bound ++ [w "f", .map [("a", .int 1)] false]) == "ERROR:signature_error" &&
     out (rc ++ defn "f" (triple [table] [.typeLit TAny] [.str "ok"]) ++ [fv]) == "ERROR:fn_invalid_spec") = true := by
  native_decide

/-- WHAT IS A `Type`: besides a bare node and a structural type, a PAIR —
    the reader's form for a named member — and a RECORD SHAPE: a map
    that holds something, every member of it a bare type or a shape
    itself. A map that holds one VALUE is a value — `none` is one, where
    `None` is a type — and so is the empty map. A `Type` slot and a
    `Type` return ask the same. -/
theorem a_pair_and_a_map_of_types_are_types :
    (let tInt : Value := .typeLit TInteger
     let f := defn "f" (triple [w "m:Type"] [.typeLit TAny] [.str "ok"])
     let back := defn "f" (triple [w "m:Any"] [.typeLit TType] [w "m"])
     (pr "a" (.int 1)).is TType &&
     (Value.map [("a", tInt)] false).is TType &&
     (Value.map [("a", .map [("b", .typeLit TString)] false)] false).is TType &&
     (Value.map [("a", tInt), ("b", .typeLit TNone)] false).is TType &&
     !(Value.map [("a", .int 1)] false).is TType &&
     !(Value.map [("a", tInt), ("b", .int 1)] false).is TType &&
     !(Value.map [("a", tInt), ("b", .none)] false).is TType &&
     !(Value.map [] false).is TType &&
     out (f ++ [w "f", .map [("a", tInt)] false]) == "'ok'" &&
     out (f ++ [w "f", .map [("a", .int 1)] false]) == "ERROR:signature_error" &&
     out (back ++ [w "f", .map [("a", tInt)] false]) == "{a:Integer}" &&
     out (back ++ [w "f", .map [("a", .int 1)] false]) == "ERROR:type_error") = true := by
  native_decide

/-- A TYPE WITH NO NAME IS NAMED IN A SIGNATURE BY ITS NUMBER: a class
    written where it is used and never bound reads `T_` and the number
    that tells it from every other. -/
theorem an_unnamed_type_is_named_by_its_number :
    (slotLeaf (mintedPath "Ideal/Class" "" 7) == "T_7" &&
     slotLeaf (mintedPath "Ideal/Class" "Cl" 7) == "Cl" &&
     slotLeaf TInteger == "Integer") = true := by
  native_decide

/-- AN ATOM IN A SPECIFICATION IS A CAPTURED NAME OR A KEYWORD. In a
    pair's type place it is what the word `name:Type/q` spells: a slot
    that takes the word written after the call as an atom, typed by the
    type the atom names — and, where the atom names no type, a KEYWORD
    slot, which admits exactly that word. With no name before it the
    atom is the same two slots unnamed: so a keyword may stand between
    two parameters, and the call is written with it. -/
theorem an_atom_is_a_captured_name_or_a_keyword :
    (let one (ps : List Value) : Sig := (read (triple ps [] [])).headD (.mk [] [] 0 (.native "") false)
     let between := defn "f" (triple [w "a:Integer", .atom "to", w "b:Integer"] [.typeLit TAny, .typeLit TAny] [w "a", w "b"])
     -- the pair is the word
     read (triple [pr "n" (.atom "Atom")] [] []) == read (triple [w "n:Atom/q"] [] []) &&
     read (triple [pr "n" (.atom "kw")] [] []) == read (triple [w "n:kw/q"] [] []) &&
     read (triple [pr "n?" (.atom "Atom")] [] []) == read (triple [w "n?:Atom/q"] [] []) &&
     -- with no name: the same slots, unnamed
     names (one [.atom "Atom"]) == [""] && types (one [.atom "Atom"]) == [TAtom] &&
     quotes (one [.atom "Atom"]) == [true] && patterns (one [.atom "Atom"]) == [none] &&
     types (one [.atom "kw"]) == [TAtom] && patterns (one [.atom "kw"]) == [some "kw/q"] &&
     types (one [.atom "Integer"]) == [TInteger] &&
     -- a pair's name is checked as a word's is
     refused (triple [pr "9x" (.atom "Atom")] [] []) &&
     -- through the machine
     out (defn "f" (triple [.atom "Atom"] [.typeLit TAny] []) ++ [w "f", w "foo"]) == "foo/q" &&
     out (defn "f" (triple [.atom "Atom"] [.typeLit TAny] []) ++ [w "f", .int 5]) == "ERROR:signature_error" &&
     out (defn "f" (triple [.atom "kw"] [.typeLit TAny] [.str "hit"]) ++ [w "f", w "kw"]) == "'hit'" &&
     out (defn "f" (triple [.atom "kw"] [.typeLit TAny] [.str "hit"]) ++ [w "f", w "foo"]) == "ERROR:signature_error" &&
     out (between ++ [w "f", .int 1, w "to", .int 2]) == "1 2" &&
     out (between ++ [w "f", .int 1, .int 2]) == "ERROR:signature_error" &&
     out (between ++ [w "f", .int 1, w "upto", .int 2]) == "ERROR:signature_error") = true := by
  native_decide

/-- A KEYWORD SLOT IS MATCHED ON THE NAME WRITTEN, whatever that name is
    bound to (core/go `patternsOk`, the keyword arm): a capture never
    reads the binding, so a keyword that names a function, or a value,
    is still its own name — which is what lets a binder take one word
    of the language as a literal. Another word is not the keyword, and
    neither is a group that names it. -/
theorem a_keyword_slot_is_matched_on_the_name :
    (let kw (name : String) := defn "f" (triple [pr "k" (.atom name)] [.typeLit TAny] [w "k"])
     let between := defn "f" (triple [pr "n" (.atom "Atom"), pr "k" (.atom "negq"), w "x:Integer"] [.typeLit TAny] [w "x"])
     -- the keyword names a fixture function
     out (kw "negq" ++ [w "f", w "negq"]) == "negq/q" &&
     -- a value
     out ([.endMark, w "def", w "kw", .int 5, .endMark] ++ kw "kw" ++ [w "f", w "kw"]) == "kw/q" &&
     -- nothing
     out (kw "kw" ++ [w "f", w "kw"]) == "kw/q" &&
     out (between ++ [w "f", w "a", w "negq", .int 5]) == "5" &&
     out (kw "negq" ++ [w "f", w "nosuch"]) == "ERROR:signature_error" &&
     out (kw "negq" ++ [w "f", .openParen, w "negq", .closeParen]) == "ERROR:signature_error") = true := by
  native_decide

end Boru.Core.FnSpecThm
