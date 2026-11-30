/-
  Boru.Core.Value — what the kernel's tape holds.

  A boru program is a sequence of VALUES, and so is its result: the
  kernel has no separate syntax tree. A parser hands the step loop a
  `List Value`; the step loop hands back a `List Value`. Some values are
  data (numbers, strings, containers, types), some are words to dispatch,
  and a few are the markers the step loop itself reads (parens, the
  collection barrier, a parked forward).

  The kernel seals the payload set (core/go/payload.go): a value's
  payload is one of a closed list of shapes. This file is that list, for
  the part of the kernel the specification covers; `spec/COVERAGE.md`
  names what is not here yet.
-/
import Boru.Core.Lattice
import Boru.Core.Number

namespace Boru.Core

/-- A word occurrence: its name and the call-site modifiers written
    after it (`name/2s`). -/
structure WordInfo where
  name : String
  /-- `/N` — dispatch only overloads of exactly N arguments. -/
  argCount : Option Nat := none
  /-- `/s` — every argument comes from the value stack. -/
  forceStack : Bool := false
  /-- `/f` — every argument comes from the forward stack. -/
  forceForward : Bool := false
  /-- `/v` — the bound value itself, never a call. -/
  forceVal : Bool := false
  /-- `/u` — usurp: the bound function with its argument order reversed. -/
  forceUsurp : Bool := false
  deriving Repr, BEq, DecidableEq

/-- A parked forward collection: the word at `funcIndex` has chosen the
    overload `sigIdx` and waits for `expected` values to arrive from the
    forward stack. -/
structure ForwardInfo where
  funcName : String
  /-- Forward arguments still owed in total. -/
  expected : Nat
  /-- Forward arguments collected so far. -/
  collected : Nat := 0
  /-- Signature positions the plan filled from the value stack. -/
  stackArgs : Nat
  /-- Tape index of the waiting word. -/
  funcIndex : Nat
  deriving Repr, BEq, DecidableEq


/-- The RAW-CAPTURE modes of a parameter: four independent ways a slot
    takes its operand as it was WRITTEN rather than as it evaluates
    (core/go `FnSig.NoEvalArgs`, `NoEvalMapArgs`, `RawParens`,
    `FormArgs`). A slot with none of them is an ordinary one.

    * `list` — a pending LIST literal is handed over unevaluated;
    * `map` — a pending MAP literal is;
    * `paren` — a paren expression written after the word is captured as
      code, where an ordinary slot takes the value it evaluates to;
    * `form` — whatever is written after the word is captured as it
      stands: a word stays a word, bound or not, and a paren expression
      stays code. -/
structure Raw where
  list : Bool := false
  map : Bool := false
  paren : Bool := false
  form : Bool := false
  deriving BEq, Repr, Inhabited

mutual

/-- A value. -/
inductive Value where
  /-- `Scalar/Number/Integer` — a signed 64-bit integer. -/
  | int (n : Int)
  /-- `Scalar/Number/BigInteger`. -/
  | bigInt (n : Int)
  /-- `Scalar/Number/BigDecimal`. -/
  | bigDec (d : Decimal)
  /-- `Scalar/Number/Float`. -/
  | float (f : F64)
  /-- `Scalar/String`. -/
  | str (s : String)
  /-- `Scalar/Boolean`. -/
  | bool (b : Bool)
  /-- `Scalar/Atom` — a name as data. -/
  | atom (name : String)
  /-- `Scalar/Micron/Pathon` — a PATH (core/go `PathonInfo`): a volume
      (a Windows drive, `C:`, or none), whether it is rooted, and its
      segments. -/
  | pathon (volume : String) (abs : Bool) (parts : List String)
  /-- `Ideal/Store` — a STORE: a handle on one copy-on-write key/value
      layer, by its identity (core/go `*StoreInstanceInfo`). The layers
      themselves live in the bindings table (`Store.lean`): a layer is
      written in place where the kernel writes one, and every handle on
      it sees the write. -/
  | store (id : Nat)
  /-- The None VALUE: the sole inhabitant of the `None` type. -/
  | none
  /-- A bare lattice node used as a value: a type literal. Types are
      values (ADR-010). -/
  | typeLit (t : TypeId)
  /-- A MINTED lattice node: a type a program DEFINED (core/go
      `InstallType`). It is a bare node as a builtin's is — a type, with
      no payload to read — and it carries what it was declared with: the
      CONTENT that decides what its members are (core/go `Value.TypeBody`
      and the membership rule on the node). `path` is its place in the
      lattice: its parent's path, then its name and its number
      (`mintedPath`). -/
  | named (path : TypeId) (body : Value)
  /-- A NOMINAL node: the newtype `refine Base` makes (core/go
      `MintRefinePrefab`). It is minted under its base and carries NO
      content: its members are the values TAGGED with it, and nothing
      else. Until a name is bound to it, it has none — its path's name is
      empty. -/
  | newtype (path : TypeId)
  /-- A value TAGGED with a type a program defined (core/go
      `MintRetagged`): the same payload, sitting at the newtype's node
      instead of its own. It is the one way a value comes to be under a
      minted node. -/
  | tagged (path : TypeId) (v : Value)
  /-- A TYPE BINDING, as the binding store holds it: the name is bound to
      a lattice NODE — one MINTED for it, or an existing one it adopted
      (an alias). Only the store holds this; read, the binding is its
      node. The two differ in what the name was DECLARED with: a minted
      node's content, or — for an alias — the adopted node itself. -/
  | typeBind (node : Value) (minted : Bool)
  /-- `Node/List`. `eval` is set on a list the PARSER wrote and nothing
      has consumed yet: such a list is a pending program. A list a word
      returned is data. -/
  | list (elems : List Value) (eval : Bool)
  /-- `Node/Map`, in insertion order. `eval` as for a list. -/
  | map (entries : List (String × Value)) (eval : Bool)
  /-- `Node/Map`, WRITTEN AS A PAIR (core/go `NewImplicitMap`): the map
      the parser makes of `name:value` written where no map was opened —
      in a list, most of all. In a function's specification it is a NAMED
      PARAMETER: the name, and what the argument must be — which may be
      more than a type's name. Anywhere else it is the map of its
      entries, with one difference: it is a map SHAPE, a type, and a
      type-arg slot takes it where it refuses a map. -/
  | pairs (entries : List (String × Value))
  /-- A typed list `[:T e…]`: a child constraint and retained elements. -/
  | typedList (child : Value) (elems : List Value)
  /-- A typed map `{:T k:v…}`. -/
  | typedMap (child : Value) (entries : List (String × Value))
  /-- `Type/Disjunct` — a union of alternatives. -/
  | disjunct (alts : List Value)
  /-- `Type/Disjunct/Enum` — an ENUMERATION: a union's alternatives as
      they were written, in that order, a repeat kept. Everything that
      asks "is this a union" is answered yes; what tells the two apart
      is the node it sits at. -/
  | enumOf (alts : List Value)
  /-- `Type/Negation` — the COMPLEMENT of a type: its members are the
      values the inner type does not admit. -/
  | negation (inner : Value)
  /-- A BOUNDED SCALAR (core/go `DepScalarInfo`): the values of a scalar
      base on one side of a bound, or between two — `Integer gt 10`. It
      SITS AT ITS BASE, as a value of the base does, and carries the
      bounds where a value carries its payload: a lower one, an upper
      one, or both, each inclusive or strict. -/
  | bounded (base : TypeId) (lo : Option Value) (loIncl : Bool) (hi : Option Value) (hiIncl : Bool)
  /-- `Type/FunctionSignature` — a FUNCTION SHAPE (core/go `FnUndefInfo`,
      what `fnsig` builds): a function minus its body. It is a type: its
      members are the functions with an overload satisfying every entry.
      Of each entry only the parameters and the returns are read. -/
  | fnShape (sigs : List Sig)
  /-- A RECORD TYPE (core/go `RecordTypeInfo`, what `refine Record [...]`
      builds): named fields, each with the type its value must be of, in
      the order they were written. A value node at `Map`, and a type. -/
  | record (fields : List (String × Value))
  /-- AN OPTIONS TYPE (core/go `OptionsTypeInfo`, what `make Options {...}`
      builds): named fields, each a type its value must be of or a
      DEFAULT its value may replace. A value node at `Map`, and a type. -/
  | options (fields : List (String × Value))
  /-- A TABLE TYPE (core/go `TableTypeInfo`, what `refine Table Row`
      builds): a record type's fields, as the type of a list of rows. A
      value node at `List`, and a type. -/
  | table (fields : List (String × Value))
  /-- A TYPE PARAMETER, as the content of its placeholder node (core/go
      `genParamUnifier`, `MintTypeParam`): what a generic schema's body
      holds where a type argument will stand. The node is a `named` one —
      under `Type/TypeParam`, or under its BOUND's node where the bound
      is a node. `bound` is what the parameter `extends`, read only where
      `hasBound` says there is one. -/
  | typeParam (name : String) (bound : Value) (hasBound : Bool)
  /-- A PARAMETER'S SPEC (core/go `GenParam`, a `Type/GenParam` value):
      what `T extends C`, `T default D` and `T extends C default D`
      build inside a `gen` entry, and what a schema keeps for each of its
      parameters. `bound` and `dflt` are read only where their flags say
      they were written — the kernel's own layout, field for field.
      `node` is the parameter's placeholder node, once `gen` has taken
      the spec; a spec no `gen` has taken yet has none (the empty path). -/
  | genParam (name : String) (bound : Value) (hasBound : Bool) (dflt : Value) (hasDefault : Bool)
      (node : TypeId)
  /-- A DEFERRED INSTANTIATION (core/go `GenInstRef`, a value at `Type`):
      `Self of [...]` — a schema's body naming the schema it is in — and
      any `Schema of [...]` whose arguments still hold a type parameter.
      It is made an instantiation when the schema it stands in is
      instantiated. `head` is `Self`, or the schema's node. -/
  | instRef (head : Value) (args : List Value)
  /-- THE TYPE OF THE TYPES UNDER A BOUND (core/go `NewBoundedType`, what
      `Type of [B]` builds — and what `B/t` and `Type<B>` are): a value
      at `Type`, and a type, whose members are TYPES. `bound` is the
      bound's node. `byContent` says the bound was written as a NAME of
      a type that has content — `Un/t`, or `Type of [Un]` read before
      the name was evaluated: the kernel then carries the content along,
      and a type that unifies with it is within the bound. Written as
      an evaluated type — the node alone — it is not (NUR481, as the
      kernel has it: one type, two behaviours). -/
  | typesUnder (bound : Value) (byContent : Bool)
  /-- A GENERIC SCHEMA (core/go `TypeSchemaInfo`, what a constructor
      builds after `gen [...]`): its type parameters — a `genParam` each
      — and the type the constructor built with their placeholders in
      it. `kind` says what that type is — 0 a record, 1 a class, 2 a
      function shape. `path`
      is its node — `Type`, until a program names it — and `name` what it
      prints under. -/
  | schema (path : TypeId) (ident : Nat) (name : String) (params : List Value) (body : Value) (kind : Nat)
  /-- A SURFACE (core/go `SurfaceInfo`, what `surface {...}` builds): a
      contract — the operations a conforming type must have a function
      for, each a function shape with `Self` where the type stands. It
      carries no bodies and no state. `path` is its node — `Surface`,
      until a program names it — `ident` its identity, which its
      CONFORMANCE SET is kept under, and `name` what it prints under,
      empty until it is named. -/
  | surface (path : TypeId) (ident : Nat) (name : String) (required : List (String × Value))
  /-- A CLASS TYPE (core/go `ClassTypeInfo`, what `refine Class {...}`
      builds): a nominal type with fields. `path` is the node its
      instances sit at; `ident` is the declaration's identity; `name` is
      the class's full name once a program names it (`Class/C`,
      `Class/C/D`), and `stem` what that name is built on — `Class`, or
      the parent class's name. `fields` are ALL its fields: the parent's
      first, its own after, an override in the parent's place.

      A RESOURCE TYPE's schema (core/go `ResourceTypeInfo`, "the shape
      of a class type") is held the same way: the node — one of the
      kernel's own, `Resource` or `Entity` — its identity, its name, and
      all its fields. It is no value a program meets: it is bound under
      a hidden key (`Make.resourceKey`), and `make` finds it there. -/
  | classType (path : TypeId) (ident : Nat) (name stem : String) (fields : List (String × Value))
  /-- AN INSTANCE OF A CLASS (core/go `ClassInstanceInfo`): its class's
      node, name and identity (`cls`), an identity of its own, and its
      field values. An instance of a RESOURCE TYPE (core/go
      `ResourceInstanceInfo`) is the same thing — a flat instance, which
      the kernel reads through one accessor for both
      (`FlatInstanceParts`). -/
  | obj (path : TypeId) (name : String) (cls ident : Nat) (fields : List (String × Value))
  /-- `Word/__PE` — a deferred paren expression held as ONE value (what a
      map value like `{a: (1 add 2)}` is). -/
  | parenExpr (items : List Value)
  /-- `Word/__SP` — a SPLICE MARKER. Stepped with nothing waiting for it,
      it is replaced, unevaluated, by its payload: a plain list gives its
      elements, any other value itself — and they are stepped where the
      marker stood, against the live stack. -/
  | splice (payload : Value)
  /-- `Word/__IS` — AN INTERPOLATED STRING (core/go `InterpStringPayload`):
      the template the parser makes of a backtick string. Its parts in
      order: a string is literal text; a paren expression is a HOLE,
      whose tokens are run when the template is and whose results are
      written into the string. -/
  | interp (parts : List Value)
  /-- `Node/Xml` — AN XML ELEMENT (core/go `XmlElementPayload`): a tag,
      its attributes — each a name and its text — and its children: text
      nodes, which are strings, and elements. Immutable. -/
  | xml (tag : String) (attrs : List (String × Value)) (children : List Value)
  /-- `Node/List/FlexList`, `Node/Map/FlexMap` — A FLEXIBLE CONTAINER
      (core/go `FlexListData`, a `MapPayload` at `FlexMap`): a list or a
      map that a word of the language layer may change in place. `inner`
      is what it holds — a plain list or a plain map, whose own members
      are flexible wherever they are containers: a flexible tree is
      flexible all the way down. `ident` is the identity of its store,
      which is what exact equality asks; 0 is an identity the model does
      not state (a container the unifier built).

      Nothing in the core changes one: the writes are the language
      layer's. What the core does is make one, unmake one, tell it from
      a plain container, and read it as the container it holds. -/
  | flex (ident : Nat) (inner : Value)
  /-- `Word/__XI` — AN INTERPOLATED XML LITERAL (core/go `XmlTmpl`): the
      skeleton the parser makes of an XML literal that holds a `${…}`.
      Each attribute's value is an interpolated string; each child is
      literal text (a string), a nested skeleton, or a HOLE (a paren
      expression). An expression, not a value: evaluated where it is
      stepped, and the element takes its place.

      `ident` says WHICH written literal this is — one number per
      skeleton the parser made, kept by every copy of it. Nothing reads
      it but equality, and only for a NESTED skeleton (NUR511). -/
  | xmlInterp (tag : String) (attrs : List (String × Value)) (children : List Value) (ident : Nat)
  /-- `Word/__SG` — A SUGAR MARKER (core/go `SugarInfo`): the structural
      token the parser leaves for syntax that has no word of its own.
      Stepped, it is replaced by the word the registry binds to its ROLE
      — its `kind`. What else it carries is its kind's: an arity (`n`);
      a minilang literal's kind and source (`name`, `src`); a bound's
      tokens (`items`); or a generic's receiver (`name`), its head form
      — a parameter list (`head`), or the reason there is none
      (`headErr`) — and its use-site arguments (`items`). -/
  | sugar (kind : String) (n : Int) (name src : String) (head : Option Value) (headErr : String)
      (items : List Value)
  /-- `Word` — a word to resolve and dispatch. -/
  | word (w : WordInfo)
  /-- `Word/__OP` — the open-paren marker. -/
  | openParen
  /-- `Word/__OP` carrying a frame — the open paren of a CALL FRAME. To
      everything that asks "is this an open paren" it is one; it is told
      apart only where a frame's own tail must find its own open. -/
  | frameOpen
       /- how many of the tokens after it are the call's UNNAMED
          arguments: resolved where the call was made, they enter the
          frame as stack data, and the step loop skips them -/
       (argSpan : Nat)
  /-- `Word/__OP` carrying the REACH tag — the open paren of the group a
      reach lowers to (core/go `SpliceGroupSpan`, `IsReachGroup`). It is
      an open paren to everything; it is told apart where a function
      stands alone inside it, and where the group collapses. -/
  | reachOpen
  /-- `Word/__CP` — the close-paren marker. -/
  | closeParen
  /-- `Word/__ED` — the collection barrier (`end` / `;`). -/
  | endMark
  /-- `Word/__DM` — a group dispatch modifier, `/v` or `/q`. -/
  | dispatchMod (val : Bool)
  /-- `Word/__FW` — a parked forward collection, holding the signature
      the plan chose: the collection is finished against THAT signature
      even if the word's binding changes while it waits. -/
  | forward (info : ForwardInfo) (sig : Sig)
  /-- `Type/Function` — a function value: its overloads, most specific
      first. One Function type (ADR-011). -/
  | fn (name : String) (sigs : List Sig)
       /- the function's IDENTITY: two function values are the same value
          exactly when they are the same function — one written or bound
          once — whatever their text (core/go/compare.go `sameFnIdentity`) -/
       (ident : Nat)
       /- a DECLARED PREDICATE (core/go `FnDefInfo.Predicate`, the mark
          `fnpred` puts on the function it builds): a function whose
          result is a VERDICT on its one argument. It is a function like
          any other wherever it is called; the mark is what lets a
          capitalised name be bound to it, as a type whose members are the
          values it accepts -/
       (predicate : Bool)
  /-- `Word/__IN/__DC` — a call frame's cleanup marker: the parameter
      names to unbind when the frame closes. -/
  | defCleanup (names : List String)
       /- whether the pending containers the body left are evaluated HERE,
          in the frame, before anything is unbound (core/go
          `ResidualEvalsInFrame`) -/
       (evalResidual : Bool)
       /- the frame's ENTRY SNAPSHOT: how many bindings every name held
          once the frame had bound its captures and parameters. Closing
          the frame unbinds every name down to it — what the body bound
          for itself ends with the call. `none` in a LEAF frame, whose
          body names no binding word: nothing is recorded, and nothing
          is undone -/
       (snapshot : Option (List (String × Nat)))
  /-- `Word/__RC` — a call frame's return check: the declared return
      types the frame's residual must satisfy. -/
  | returnCheck (returns : List TypeId)
       /- how many unnamed arguments the frame was entered with: that
          many values beneath the declared returns are let pass -/
       (unnamed : Nat)
       /- the declared returns' patterns, by position -/
       (patterns : List (Option Value))
  /-- `Word/__MK` — a MARK: the head of a loop's region on the tape. -/
  | mark (id : Nat)
  /-- `Word/__MV` — the MOVE that ends a loop's region. Stepped, it takes
      what the region left and either replays the body under a new mark or
      puts the loop's results in the region's place. It carries the loop:
      the whole of its state rides the tape. -/
  | move (to : Nat) (loop : Loop)
  /-- The same value, QUOTED: an occurrence the step loop treats as
      data. The kernel keeps this as a flag on the occurrence; a call
      frame sets it on a list bound to a named parameter, so the body's
      read of the parameter can never re-run it. -/
  | quoted (v : Value)
  /-- The same value carrying the APPLICATION MARK: a one-shot signal
      that a call of it was asked for (core/go `MarkApplied`, the `apply`
      word). The kernel keeps this, too, as a flag on the occurrence. The
      step that meets the mark spends it: it never reaches a binding or a
      container. -/
  | applied (v : Value)
  /-- `Ideal/Reach` — A REACH (core/go `ReachInfo`): the dot-access node
      `m.a!.b`. Its receiver is the tokens of the expression reached
      into — none, for a receiverless reach, a lens; then one segment
      per step: lenient (`.`) or strict (`!.`), and its key — as
      written, or a paren expression, which is a COMPUTED key, run when
      the reach is. `eval` is the parser's reach, which evaluates where
      it is stepped; one a constructor builds is inert — data until it
      is applied. -/
  | reach (receiver : List Value) (strict : List Bool) (keys : List Value) (eval : Bool)
  /-- A FUNCTION A REACH RESOLVED TO carries the reach group's tag until
      the step that decides whether it is called (core/go
      `tagReachCollapsedFn`): an unmarked dot-access to a function is a
      call, never data another word may claim. -/
  | reached (v : Value)

/-- WHAT A MOVE CARRIES. A LOOP ON THE TAPE (core/go `Loop`), in one of
    its two modes — or one of the two things a move does that are no
    loop.

    COUNTED: the index name, its current value, the exclusive bound and
    the step; the body replayed each round; the values the completed
    rounds left; and the depth of the index name's bindings when the loop
    began, the index included — the floor of the loop's own scope.

    CONDITIONAL: a condition region and a body region, run in turn; the
    values the completed body rounds left; and which of the two regions is
    on the tape now. -/
inductive Loop where
  | counted (index : String) (current stop step : Int) (body results : List Value) (depth : Nat)
  | cond (test body results : List Value) (inBody : Bool)
  /-- Not a loop at all: the `if` CONTINUATION. The region is a condition,
      and its last value picks the branch that takes the region's place. -/
  | branch (thenBranch elseBranch : List Value)
  /-- The plain mark and move, with no continuation: the move puts `body`
      — the tokens its mark carried — where the region stood, once. -/
  | replay (body : List Value)

/-- One parameter of a signature. -/
inductive Param where
  | mk (name : String) (type : TypeId)
       /- a structural pattern the argument must unify with -/
       (pattern : Option Value)
       /- `/q` — a word written here is captured as a name, not run -/
       (quote : Bool)
       /- a TYPE-ARG slot: admits a type, declines every concrete value -/
       (typeArg : Bool)
       /- OPTIONAL: when the function is installed, a signature without
          this parameter is added, whose body calls the function by name
          with the parameter's type's base value in its place -/
       (optional : Bool)
       /- how the slot takes its operand RAW, if it does -/
       (raw : Raw)

/-- What runs when a signature is selected. -/
inductive Impl where
  /-- A host handler, named in the registry's handler table. -/
  | native (key : String)
  /-- A boru body: tokens spliced onto the tape in a call frame. A
      CLOSURE also carries the bindings it captured where it was built;
      its frame installs them beneath its parameters. -/
  | boru (body : List Value) (captured : List (String × Value))
         /- an ANONYMOUS function — one built where it is written, with no
            name of its own (core/go `FnSig.Anonymous`). It differs from a
            named one in a single thing: how its body's residual is
            evaluated -/
         (anonymous : Bool)
         /- whether a call of it RECORDS the frame's entry state — the
            baseline a closure is measured against and the snapshot the
            close goes back to. An INSTALLED function is asked once, when
            it is made, against the bindings of that moment (`some`); a
            function value that was never installed is asked at every
            call (`none`). core/go: `buildFnBodyHandler` against
            `execFnDefSig` -/
         (frameState : Option Bool)
         /- the PATTERNS of the declared returns, by position: a return
            declared as more than a type — a union, a literal — is checked
            against the pattern as well as the type (core/go
            `FnSig.ReturnPatterns`). Empty when none is declared -/
         (returnPatterns : List (Option Value))
         /- the TYPE PARAMETERS of a GENERIC function — the specs a `gen`
            left for it, in the order declared (core/go `FnDefInfo.Gen`).
            A call infers what each stands for from its arguments and
            binds it, as a type, for the body. Empty for a function that
            is not generic -/
         (gen : List Value)
  /-- A usurp wrapper (`/u`): re-dispatch `orig` — the function as it was
      bound — with the collected arguments in reverse; `barrier` is the
      barrier of the signature this one wraps. -/
  | usurp (orig : Value) (barrier : Nat)
  /-- A MACRO's body (core/go `FnDefInfo.Macro`): run for the TEMPLATE of
      the code the macro stands for, with each parameter bound to the
      operand form it was written with. A macro is applied by NAME, where
      its word is stepped; as a value it is data. -/
  | macro (body : List Value) (captured : List (String × Value))

/-- One overload: parameters in signature order, declared returns, the
    forward barrier, and the implementation. -/
inductive Sig where
  | mk (params : List Param) (returns : List TypeId)
       /- how many leading parameters may be collected from the forward
          stack; the rest always come from the value stack -/
       (barrier : Nat)
       (impl : Impl)
       /- a FULL-STACK handler receives the whole resolved stack of its
          paren scope and returns its replacement -/
       (fullStack : Bool)

end

deriving instance BEq, Repr for Value, Loop, Param, Impl, Sig

instance : Inhabited Value := ⟨Value.none⟩

namespace Param
def name : Param → String | mk n _ _ _ _ _ _ => n
def type : Param → TypeId | mk _ t _ _ _ _ _ => t
def pattern : Param → Option Value | mk _ _ p _ _ _ _ => p
def quote : Param → Bool | mk _ _ _ q _ _ _ => q
def typeArg : Param → Bool | mk _ _ _ _ t _ _ => t
def optional : Param → Bool | mk _ _ _ _ _ o _ => o
def raw : Param → Raw | mk _ _ _ _ _ _ r => r
/-- THE PATTERN A PARAMETER DECLARES. A parameter declared as a type a
    program defined holds that type's NODE where a pattern would stand —
    the node is the slot's TYPE (`Sig.named?`), and the parameter has no
    pattern. -/
def declared? (p : Param) : Option Value :=
  match p.pattern with
  | some (.named _ _) => none
  | other => other
end Param

namespace Sig
def params : Sig → List Param | mk p _ _ _ _ => p
def returns : Sig → List TypeId | mk _ r _ _ _ => r
def barrier : Sig → Nat | mk _ _ b _ _ => b
def impl : Sig → Impl | mk _ _ _ i _ => i
def fullStack : Sig → Bool | mk _ _ _ _ f => f
def arity (s : Sig) : Nat := s.params.length
def param? (s : Sig) (i : Nat) : Option Param := s.params[i]?
end Sig

namespace Value

/-- A PAIR AS THE MAP OF ITS ENTRIES: what it is to everything but a
    function's specification and a type-arg slot. -/
def asMap : Value → Value
  | pairs entries => map entries false
  | v => v

mutual
/-- The same all the way down: every pair in a list, a map or another
    pair. What a constructor reads its operand as — a record's or a
    class's fields, the source `make` builds from, a list of named
    fields — where a pair is a map and nothing more. -/
def plainPairs : Value → Value
  | pairs entries => map (plainPairsEntries entries) false
  | map entries e => map (plainPairsEntries entries) e
  | list elems e => list (plainPairsList elems) e
  | quoted v => quoted (plainPairs v)
  | v => v
def plainPairsList : List Value → List Value
  | [] => []
  | v :: vs => plainPairs v :: plainPairsList vs
def plainPairsEntries : List (String × Value) → List (String × Value)
  | [] => []
  | (k, v) :: es => (k, plainPairs v) :: plainPairsEntries es
end

/-! ## Classification

The kernel never asks "is the payload nil": it asks a named question
(core/go/CLAUDE.md, "Payload-presence vs value-mode"). These are those
questions. -/

/-- `v` is its own lattice node — a bare type literal. -/
def isBareTypeNode : Value → Bool
  | typeLit _ => true
  | named _ _ => true
  | newtype _ => true
  | quoted v => isBareTypeNode v
  | _ => false

mutual
/-- A RECORD SHAPE (core/go `IsRecordShape`): a map that holds something,
    every member of it a bare type — `None` among them, which the value
    `none` is not — or a shape itself. `{a: Integer}` is one; `{a: 1}`,
    `{a: none}` and `{}` are not. -/
def isRecordShape : Value → Bool
  | map entries _ => !entries.isEmpty && shapeFields entries
  | pairs entries => !entries.isEmpty && shapeFields entries
  | quoted v => isRecordShape v
  | _ => false
def shapeFields : List (String × Value) → Bool
  | [] => true
  | (_, v) :: rest =>
    (isBareTypeNode v || isRecordShape v) && shapeFields rest
end

/-- A node minted DIRECTLY under `None`: a singleton of `none`, a newtype
    of `None`. -/
def underNone (p : TypeId) : Bool :=
  match p.splitOn mintSep with
  | [parent, _, _] => parent == "None"
  | _ => false

/-- `v` may be used as a type CONSTRAINT: a bare node other than `None`,
    which dispatch treats as a value — and other than a node minted
    directly under `None`, which the kernel takes for the none shape too
    (core/go `IsNoneShape` reads a bare node's PARENT). -/
def isTypeLiteral : Value → Bool
  | typeLit t => t != "None"
  | named path _ => !underNone path
  | newtype path => !underNone path
  | _ => false

def isWord : Value → Bool | word _ => true | _ => false
def isForward : Value → Bool | forward _ _ => true | _ => false
def isOpenParen : Value → Bool | openParen | frameOpen _ | reachOpen => true | _ => false
/-- The inert tokens an open paren carries past it: a call frame's unnamed
    arguments. -/
def openSpan : Value → Nat | frameOpen k => k | _ => 0
def isCloseParen : Value → Bool | closeParen => true | _ => false
def isEnd : Value → Bool | endMark => true | _ => false
def isFn : Value → Bool | fn _ _ _ _ => true | _ => false
/-- A function DECLARED a predicate (core/go `IsDeclaredPredicateFn`). -/
def isPredicateFn : Value → Bool | fn _ _ _ p => p | _ => false
/-- A loop's mark or move: transparent to the value stack, a boundary to
    a forward scan. -/
def isLoopToken : Value → Bool | mark _ | move _ _ => true | _ => false
def isQuoted : Value → Bool | quoted _ => true | _ => false
/-- The name of a parameter's spec; of a placeholder node. -/
def paramName : Value → String
  | genParam n _ _ _ _ _ => n
  | named _ (typeParam n _ _) => n
  | typeParam n _ _ => n
  | _ => ""
/-- The placeholder node a parameter's spec was given. -/
def paramNode : Value → TypeId
  | genParam _ _ _ _ _ node => node
  | _ => ""
/-- A TYPE PARAMETER's placeholder node. -/
def isTypeParam : Value → Bool | named _ (typeParam _ _ _) => true | _ => false
/-- A `Type of [B]`. -/
def isTypesUnder : Value → Bool | typesUnder _ _ => true | _ => false

/-- AN ENUMERATION READ AS THE UNION IT IS: its alternatives, as it
    holds them. (A NAME bound to one is left the node it is: the rules
    that read a named type's content read an enumeration's as a union's,
    and what they hand back is the node, not a copy of it.) -/
def asUnion : Value → Value
  | enumOf alts => disjunct alts
  | v => v

/-- The lattice node a value sits at — its `Parent` in the kernel. A bare
    type literal sits at the node it names. -/
def typeOf : Value → TypeId
  | int _ => "Scalar/Number/Integer"
  | bigInt _ => "Scalar/Number/BigInteger"
  | bigDec _ => "Scalar/Number/BigDecimal"
  | float _ => "Scalar/Number/Float"
  | str s => if s.isEmpty then "Scalar/String/EmptyString" else "Scalar/String/ProperString"
  | bool _ => "Scalar/Boolean"
  | atom _ => "Scalar/Atom"
  | pathon _ _ _ => "Scalar/Micron/Pathon"
  | store _ => "Ideal/Store"
  | none => "None"
  | typeLit t => t
  | named path _ => path
  | newtype path => path
  | tagged path _ => path
  | typeBind node _ => typeOf node
  | list _ _ => "Node/List"
  | map _ _ => "Node/Map"
  | pairs _ => "Node/Map"
  | typedList _ _ => "Node/List"
  | typedMap _ _ => "Node/Map"
  | disjunct _ => "Type/Disjunct"
  | enumOf _ => "Type/Disjunct/Enum"
  | negation _ => "Type/Negation"
  | fnShape _ => "Type/FunctionSignature"
  | record _ => "Node/Map"
  | table _ => "Node/List"
  | surface path _ _ _ => path
  | typeParam _ _ _ => "Type/TypeParam"
  | genParam _ _ _ _ _ _ => "Type/GenParam"
  | instRef _ _ => "Type"
  | typesUnder _ _ => "Type"
  | schema path _ _ _ _ _ => path
  | options _ => "Node/Map"
  | classType path _ _ _ _ => path
  | obj path _ _ _ _ => path
  | bounded base _ _ _ _ => base
  | parenExpr _ => "Word/__PE"
  | splice _ => "Word/__SP"
  | sugar _ _ _ _ _ _ _ => "Word/__SG"
  | interp _ => "Word/__IS"
  | xml _ _ _ => "Node/Xml"
  | flex _ (list _ _) => "Node/List/FlexList"
  | flex _ (map _ _) => "Node/Map/FlexMap"
  | flex _ inner => typeOf inner
  | xmlInterp _ _ _ _ => "Word/__XI"
  | word _ => "Word"
  | openParen => "Word/__OP"
  | frameOpen _ => "Word/__OP"
  | reachOpen => "Word/__OP"
  | closeParen => "Word/__CP"
  | endMark => "Word/__ED"
  | dispatchMod _ => "Word/__DM"
  | forward _ _ => "Word/__FW"
  | fn _ _ _ _ => "Type/Function"
  | defCleanup _ _ _ => "Word/__IN/__DC"
  | returnCheck _ _ _ => "Word/__RC"
  | mark _ => "Word/__MK"
  | move _ _ => "Word/__MV"
  | quoted v => typeOf v
  | applied v => typeOf v
  | reach _ _ _ _ => "Ideal/Reach"
  | reached v => typeOf v

/-- The value under any quoting. -/
def unquote : Value → Value
  | quoted v => unquote v
  | v => v

/-- What a flexible container HOLDS: the plain list or map it is read
    as. Anything else is itself. -/
def unflex : Value → Value
  | flex _ inner => inner
  | v => v

def isFlex : Value → Bool
  | flex _ _ => true
  | _ => false

/-- The payload under a tag: what a tagged value was before it was
    tagged. -/
def untag : Value → Value
  | tagged _ v => untag v
  | quoted v => untag v
  | v => v

/-- The lattice node a bare type IS: a builtin's, a newtype's, a named
    type's. -/
def bareType? : Value → Option TypeId
  | typeLit t => some t
  | newtype p => some p
  | named p _ => some p
  | _ => Option.none

/-- A marker the step loop reads structurally: it is never an operand. -/
def isStructural : Value → Bool
  | forward _ _ | defCleanup _ _ _ | returnCheck _ _ _ | mark _ | move _ _ => true
  | _ => false

/-- A pending container: one the parser wrote that nothing has evaluated. -/
def isPendingContainer : Value → Bool
  | list _ true => true
  | map _ true => true
  | _ => false

end Value

mutual
/-- A size measure: any fuel above it suffices for a structural descent. -/
def Value.size : Value → Nat
  | .list elems _ => 1 + sizeList elems
  | .map entries _ => 1 + sizeEntries entries
  | .pairs entries => 1 + sizeEntries entries
  | .typedList c elems => 1 + c.size + sizeList elems
  | .typedMap c entries => 1 + c.size + sizeEntries entries
  | .disjunct alts => 1 + sizeList alts
  | .enumOf alts => 1 + sizeList alts
  | .negation inner => 1 + inner.size
  | .bounded _ lo _ hi _ => 1 + sizeOpt lo + sizeOpt hi
  | .parenExpr items => 1 + sizeList items
  | .splice v => 1 + v.size
  | .sugar _ _ _ _ head _ items => 1 + sizeOpt head + sizeList items
  | .interp parts => 1 + sizeList parts
  | .xml _ attrs children => 1 + sizeEntries attrs + sizeList children
  | .flex _ inner => 1 + inner.size
  | .xmlInterp _ attrs children _ => 1 + sizeEntries attrs + sizeList children
  | .named _ body => 1 + body.size
  | .tagged _ v => 1 + v.size
  | .typeBind node _ => 1 + node.size
  | .quoted v => 1 + v.size
  | .applied v => 1 + v.size
  | .reach recv _ keys _ => 1 + sizeList recv + sizeList keys
  | .reached v => 1 + v.size
  -- a function and a function shape hold their parameters' PATTERNS,
  -- which the shape rule unifies
  | .fn _ sigs _ _ => 1 + sizeSigs sigs
  | .fnShape sigs => 1 + sizeSigs sigs
  | .record fields => 1 + sizeEntries fields
  | .table fields => 1 + sizeEntries fields
  | .surface _ _ _ required => 1 + sizeEntries required
  | .typeParam _ bound _ => 1 + bound.size
  | .genParam _ bound _ dflt _ _ => 1 + bound.size + dflt.size
  | .instRef head args => 1 + head.size + sizeList args
  | .typesUnder bound _ => 1 + bound.size
  | .schema _ _ _ params body _ => 1 + sizeList params + body.size
  | .options fields => 1 + sizeEntries fields
  | .classType _ _ _ _ fields => 1 + sizeEntries fields
  | .obj _ _ _ _ fields => 1 + sizeEntries fields
  | _ => 1
def sizeSigs : List Sig → Nat
  | [] => 0
  | .mk params _ _ _ _ :: ss => sizeParams params + sizeSigs ss
def sizeParams : List Param → Nat
  | [] => 0
  | .mk _ _ pattern _ _ _ _ :: ps => 1 + sizeOpt pattern + sizeParams ps
def sizeList : List Value → Nat
  | [] => 0
  | v :: vs => v.size + sizeList vs
def sizeEntries : List (String × Value) → Nat
  | [] => 0
  | (_, v) :: es => v.size + sizeEntries es
def sizeOpt : Option Value → Nat
  | none => 0
  | some v => v.size
end

mutual
/-- Does the value hold a token an evaluation CHANGES — a word, a paren
    expression, or a list or map holding one at any depth (core/go
    `BearsActiveTokens`). A list of literals is its own evaluation. -/
def Value.bearsActive : Value → Bool
  | .word _ => true
  | .parenExpr _ => true
  | .splice _ => true
  | .reach _ _ _ _ => true
  | .interp _ => true
  | .xmlInterp _ _ _ _ => true
  | .list elems _ => bearsActiveList elems
  | .map entries _ => bearsActiveEntries entries
  | .pairs entries => bearsActiveEntries entries
  | .quoted v => v.bearsActive
  | _ => false
def bearsActiveList : List Value → Bool
  | [] => false
  | v :: vs => v.bearsActive || bearsActiveList vs
def bearsActiveEntries : List (String × Value) → Bool
  | [] => false
  | (_, v) :: es => v.bearsActive || bearsActiveEntries es
end

/-- A pending list or map whose evaluation would change it (core/go
    `IsPendingActiveContainer`): not yet its own data. -/
def Value.isPendingActive (v : Value) : Bool := v.isPendingContainer && v.bearsActive

/-! ## Renaming a node

The kernel NAMES a newtype in place: `def Pos (refine Integer)` gives the
one anonymous node its name, and every holder of that node — a binding, a
value tagged with it, a signature declared with it — reads the name from
then on. A path is the model's identity for a node, and holds the name:
so naming rewrites the path wherever the bindings hold it. -/

mutual
/-- Every type path inside a value, mapped. -/
def Value.mapTypes (f : TypeId → TypeId) : Value → Value
  | .typeLit t => .typeLit (f t)
  | .named p b => .named (f p) (b.mapTypes f)
  | .newtype p => .newtype (f p)
  | .tagged p v => .tagged (f p) (v.mapTypes f)
  | .typeBind n m => .typeBind (n.mapTypes f) m
  | .list es e => .list (mapTypesList f es) e
  | .map en e => .map (mapTypesEntries f en) e
  | .pairs en => .pairs (mapTypesEntries f en)
  | .typedList c es => .typedList (c.mapTypes f) (mapTypesList f es)
  | .typedMap c en => .typedMap (c.mapTypes f) (mapTypesEntries f en)
  | .disjunct alts => .disjunct (mapTypesList f alts)
  | .enumOf alts => .enumOf (mapTypesList f alts)
  | .negation inner => .negation (inner.mapTypes f)
  | .bounded base lo li hi hInc => .bounded (f base) (mapTypesOpt f lo) li (mapTypesOpt f hi) hInc
  | .parenExpr items => .parenExpr (mapTypesList f items)
  | .splice v => .splice (v.mapTypes f)
  | .sugar k n nm src head he items => .sugar k n nm src (mapTypesOpt f head) he (mapTypesList f items)
  | .interp parts => .interp (mapTypesList f parts)
  | .xml tag attrs children => .xml tag (mapTypesEntries f attrs) (mapTypesList f children)
  | .flex ident inner => .flex ident (inner.mapTypes f)
  | .xmlInterp tag attrs children ident => .xmlInterp tag (mapTypesEntries f attrs) (mapTypesList f children) ident
  | .quoted v => .quoted (v.mapTypes f)
  | .applied v => .applied (v.mapTypes f)
  | .reach recv strict keys ev => .reach (mapTypesList f recv) strict (mapTypesList f keys) ev
  | .reached v => .reached (v.mapTypes f)
  | .fn name sigs ident pred => .fn name (mapTypesSigs f sigs) ident pred
  | .fnShape sigs => .fnShape (mapTypesSigs f sigs)
  | .record fields => .record (mapTypesEntries f fields)
  | .table fields => .table (mapTypesEntries f fields)
  | .surface path i n required => .surface (f path) i n (mapTypesEntries f required)
  | .typeParam n bound hb => .typeParam n (bound.mapTypes f) hb
  | .genParam n bound hb dflt hd node => .genParam n (bound.mapTypes f) hb (dflt.mapTypes f) hd (f node)
  | .instRef head args => .instRef (head.mapTypes f) (mapTypesList f args)
  | .typesUnder bound c => .typesUnder (bound.mapTypes f) c
  | .schema path i n ps body k => .schema (f path) i n (mapTypesList f ps) (body.mapTypes f) k
  | .options fields => .options (mapTypesEntries f fields)
  | .classType path i n s fields => .classType (f path) i n s (mapTypesEntries f fields)
  | .obj path n c i fields => .obj (f path) n c i (mapTypesEntries f fields)
  | v => v
def mapTypesList (f : TypeId → TypeId) : List Value → List Value
  | [] => []
  | v :: vs => v.mapTypes f :: mapTypesList f vs
def mapTypesEntries (f : TypeId → TypeId) : List (String × Value) → List (String × Value)
  | [] => []
  | (k, v) :: es => (k, v.mapTypes f) :: mapTypesEntries f es
def mapTypesOpt (f : TypeId → TypeId) : Option Value → Option Value
  | none => none
  | some v => some (v.mapTypes f)
def mapTypesOpts (f : TypeId → TypeId) : List (Option Value) → List (Option Value)
  | [] => []
  | none :: os => none :: mapTypesOpts f os
  | some v :: os => some (v.mapTypes f) :: mapTypesOpts f os
def mapTypesSigs (f : TypeId → TypeId) : List Sig → List Sig
  | [] => []
  | .mk params returns barrier impl full :: ss =>
    .mk (mapTypesParams f params) (returns.map f) barrier (mapTypesImpl f impl) full :: mapTypesSigs f ss
def mapTypesParams (f : TypeId → TypeId) : List Param → List Param
  | [] => []
  | .mk name type none q ta o raw :: ps => .mk name (f type) none q ta o raw :: mapTypesParams f ps
  | .mk name type (some pat) q ta o raw :: ps =>
    .mk name (f type) (some (pat.mapTypes f)) q ta o raw :: mapTypesParams f ps
def mapTypesImpl (f : TypeId → TypeId) : Impl → Impl
  | .native key => .native key
  | .boru body captured anonymous frameState rpats gen =>
    .boru (mapTypesList f body) (mapTypesEntries f captured) anonymous frameState (mapTypesOpts f rpats) (mapTypesList f gen)
  | .macro body captured => .macro (mapTypesList f body) (mapTypesEntries f captured)
  | .usurp orig barrier => .usurp (orig.mapTypes f) barrier
end

end Boru.Core
