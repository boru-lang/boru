/-
  Boru.Core.Match — which signature a call takes, and where its
  arguments come from.

  THE RULE. A call binds its arguments in signature order: matching fills
  positions from the FORWARD stack — the tokens written after the word,
  in written order — up to that signature's barrier, then fills every
  remaining position from the VALUE stack in reverse, top of stack first.
  That is the whole rule, at every arity; a call form only chooses where
  the split falls.

  This file is the kernel's plan-level matcher (core/go/collect_plan.go
  `PlanMatch`, the per-candidate scan `CollectCandidateScan` in
  core/go/collect_kernel.go, and the stack-form probe `MatchSignature` in
  core/go/signature.go). All of it is PURE: it reads the tape and the
  binding store and decides; it evaluates nothing.
-/
import Boru.Core.Unify

namespace Boru.Core

/-! ## The binding store

One store holds every binding (ADR: one binding store): a name maps to a
STACK of values, the top being the active binding. A function word is a
name whose stack holds function values. -/

abbrev Defs := List (String × List Value)

/-- A CLASS BOUND AS A VALUE IS NAMED AFTER THE BINDING (core/go
    `InstallDef`, by `namedClassInfo`): a class met as itself — an
    anonymous one, or the content a name stood for — takes the name
    `Ideal/name`, or its parent class's name and then `name`. Its node and
    its identity are what they were; every instance made of it afterwards
    prints under the new name. Any other value is bound as it is. -/
def Value.boundAs (v : Value) (name : String) : Value :=
  match v with
  | .classType path ident _ stem fields =>
    .classType path ident ((if stem == "Class" then "Ideal" else stem) ++ "/" ++ name) stem fields
  | v => v

namespace Defs

def stack (d : Defs) (name : String) : List Value := (d.lookup name).getD []

/-- THE NODE A TYPE BINDING DENOTES. A node a program minted carries its
    content, and is the binding as it stands. A BUILTIN node has no
    content of its own: bound WITH content — as a call binds a type
    parameter whose evidence is a union to `Disjunct` — the name still
    denotes the bare node, and the content is only what the binding was
    declared with (`typeBody?`). -/
def denoted : Value → Value
  | .named path body => if (mintedParent? path).isNone then .typeLit path else .named path body
  | node => node

/-- The active binding of a name — what the name DENOTES (core/go
    `DefTable.Top`): a value binding's value, a type binding's node. -/
def top? (d : Defs) (name : String) : Option Value :=
  match (d.stack name).head? with
  | some (.typeBind node _) => some (denoted node)
  | v => v

/-- Is the active binding of `name` a TYPE binding (core/go
    `DefTable.IsType`). -/
def isType (d : Defs) (name : String) : Bool :=
  match (d.stack name).head? with
  | some (.typeBind _ _) => true
  | _ => false

/-- The lattice node a type binding binds (core/go
    `Registry.LookupTypeName`). A name bound to a VALUE that happens to be
    a type has none: only a type binding names a type. -/
def typeNode? (d : Defs) (name : String) : Option Value :=
  match (d.stack name).head? with
  | some (.typeBind node _) => some (denoted node)
  | _ => none

/-- What a type binding was DECLARED with (core/go
    `Registry.TopTypeBody`): the content of the node minted for it; for
    an ALIAS, the node it adopted — itself, not that node's content. An
    alias of a union is the union's NAME inside a shape, where the
    union's own name is its alternatives. -/
def typeBody? (d : Defs) (name : String) : Option Value :=
  match (d.stack name).head? with
  | some (.typeBind (.named _ body) true) => some body
  | some (.typeBind node _) => some node
  | _ => none

def push (d : Defs) (name : String) (v : Value) : Defs :=
  if (d.lookup name).isSome then
    d.map (fun (k, s) => if k == name then (k, v :: s) else (k, s))
  else (name, [v]) :: d

/-- Drop the active binding; a name never bound is left alone. -/
def pop (d : Defs) (name : String) : Defs :=
  d.map (fun (k, s) => if k == name then (k, s.drop 1) else (k, s))

/-- The identity a REFERENCE to the name carries (core/go/registry.go
    `aggregateIdent`): the one function bound to it. A name with several
    function bindings has no identity of its own — a reference to it is
    built from all of them, and is a new function each time it is read,
    so such a word is not equal to itself: as the kernel has it, not as it
    should be (NUR391). -/
def soleIdent? (d : Defs) (name : String) : Option Nat :=
  match (d.stack name).filterMap (fun v => match v with | .fn _ _ i _ => some i | _ => none) with
  | [i] => some i
  | _ => none

/-- PREDICATE NODES. A value tagged with a predicate type sits at the
    type's NODE, and the node carries the predicate (core/go: the
    `PredicateUnifier` installed on the minted `*Type`). The node outlives
    its name: unbind the type, or define the name again, and a value
    tagged with it is still put to that predicate. So every predicate
    node ever minted rides in the binding table, under a key no word can
    spell. -/
def predsKey : String := " predicate types"

def registerPredicate (d : Defs) (node : Value) : Defs :=
  (predsKey, node :: d.stack predsKey) :: d.filter (fun (k, _) => k != predsKey)

/-- THE PREDICATE TYPE MINTED AT A PATH, whatever became of its name. -/
def predicateAt? (d : Defs) (path : TypeId) : Option Value :=
  (d.stack predsKey).find? fun node =>
    match node with
    | .named p _ => p == path
    | _ => false

/-- THE PENDING TYPE PARAMETERS ride in the binding table too (core/go
    `Registry.pendingGen`): what `gen [...]` declared, left for the
    constructor that follows it. Each is the placeholder node bound under
    the parameter's name. -/
def genKey : String := " pending gen"

def pendingGen? (d : Defs) : Option (List Value) :=
  match d.stack genKey with
  | [.list ps _] => some ps
  | _ => none

def clearPendingGen (d : Defs) : Defs := d.filter (fun (k, _) => k != genKey)

def setPendingGen (d : Defs) (ps : List Value) : Defs := (genKey, [.list ps false]) :: d.clearPendingGen

/-- THE INSTANTIATIONS ALREADY MADE ride in the binding table too (core/go
    `genMemoKey`, a hidden binding per instantiation): a schema's node,
    the canonical TEXT of the arguments, and the type that instantiation
    is. The text is the key — so two different arguments that read alike
    are one instantiation, the first one's (NUR469, as the kernel has
    it). -/
def memoKey : String := " gen memo"

def genMemo? (d : Defs) (schema : TypeId) (canonArgs : String) : Option Value :=
  (d.stack memoKey).findSome? fun e =>
    match e with
    | .list [.typeLit p, .str c, body] _ => if p == schema && c == canonArgs then some body else none
    | _ => none

def setGenMemo (d : Defs) (schema : TypeId) (canonArgs : String) (body : Value) : Defs :=
  (memoKey, .list [.typeLit schema, .str canonArgs, body] false :: d.stack memoKey)
    :: d.filter (fun (k, _) => k != memoKey)

/-- THE TYPE PARAMETERS' PLACEHOLDER NODES ride in the binding table too:
    each placeholder a `gen` minted, with the name its parameter has. A
    node is a placeholder by what it IS (core/go `IsTypeParamNode`, which
    reads the node's own behaviour) — not by where it sits in the
    lattice, where a bounded one sits under its bound and an ordinary
    type may sit under `Type/TypeParam`; and not by its name. -/
def paramsKey : String := " type params"

/-- The parameter a node is the placeholder of, if it is one. -/
def paramName? (d : Defs) (path : TypeId) : Option String :=
  (d.stack paramsKey).findSome? fun e =>
    match e with
    | .list [.typeLit p, .str n] _ => if p == path then some n else none
    | _ => none

def registerParam (d : Defs) (path : TypeId) (name : String) : Defs :=
  (paramsKey, .list [.typeLit path, .str name] false :: d.stack paramsKey)
    :: d.filter (fun (k, _) => k != paramsKey)

/-- A SURFACE'S CONFORMANCE SET rides in the binding table too (core/go
    `SurfaceInfo.Conform`, held by pointer so that every holder of the
    surface sees a later `exposes`): the types that expose it, under the
    surface's identity. -/
def surfKey : String := " surface conformance"

/-- One entry of the set: a surface's identity, and a type that exposes
    it — held as a TYPE, so that a node named after it exposed the
    surface is found under its name (the kernel keys the set by the
    node's identity, which a name does not change). -/
def surfEntry (ident : Nat) (path : TypeId) : Value := .list [.int ident, .typeLit path] false

/-- Does the type at `path` expose the surface `ident` — itself, not a
    type above it. -/
def exposes? (d : Defs) (ident : Nat) (path : TypeId) : Bool :=
  (d.stack surfKey).contains (surfEntry ident path)

def exposeSurface (d : Defs) (ident : Nat) (path : TypeId) : Defs :=
  if d.exposes? ident path then d
  else (surfKey, surfEntry ident path :: d.stack surfKey) :: d.filter (fun (k, _) => k != surfKey)

/-- A surface installed under a name is a surface of its own, with a
    conformance set of its own — SEEDED from the declaration's (core/go
    `namedSurfaceInfo`). -/
def seedSurface (d : Defs) (old new : Nat) : Defs :=
  (d.stack surfKey).foldr (fun e d =>
    match e with
    | .list [.int i, .typeLit path] _ => if i == Int.ofNat old then d.exposeSurface new path else d
    | _ => d) d

/-- THE RESERVED TYPE-NAME PARTS ride in the binding table too (core/go
    `Registry.RegisterPart`): a type a program defines reserves each part
    of its name, and so does a class bound as a value (`bindValue`). The
    reservation is never given back. -/
def partsKey : String := " type parts"

def registerPart (d : Defs) (part : String) : Defs :=
  if (d.stack partsKey).contains (.str part) then d
  else (partsKey, .str part :: d.stack partsKey) :: d.filter (fun (k, _) => k != partsKey)

/-- BIND A VALUE THAT IS NO FUNCTION UNDER A NAME (core/go `InstallDef`).
    A class is named after the binding (`Value.boundAs`), and every part
    of the name it takes is reserved as a type-name part — `Ideal` and
    the binding's name, or the parent class's parts and the name. Any
    other value is bound as it is. -/
def bindValue (d : Defs) (name : String) (v : Value) : Defs :=
  match v.boundAs name with
  | .classType path ident cname stem fields =>
    ((cname.splitOn "/").foldl registerPart d).push name (.classType path ident cname stem fields)
  | v => d.push name v

/-- The identity counter rides in the binding table, under a name no
    program can write, so every run threads it wherever it threads the
    bindings. -/
def identKey : String := " ident"

/-- A fresh function identity, and the table that will not hand it out
    again. -/
def freshIdent (d : Defs) : Nat × Defs :=
  let n := match d.stack identKey with
    | .int k :: _ => k.toNat
    | _ => 1000000
  (n, (identKey, [.int (n + 1)]) :: d.filter (fun (k, _) => k != identKey))

/-- The identity of a reference to `name`: its one function's, or a
    fresh one. -/
def refIdent (d : Defs) (name : String) : Nat × Defs :=
  match d.soleIdent? name with
  | some i => (i, d)
  | none => d.freshIdent

/-- How many bindings a name holds. -/
def depth (d : Defs) (name : String) : Nat := (d.stack name).length

/-- Unbind `name` down to `floor` bindings. -/
def popTo (d : Defs) (name : String) (floor : Nat) : Defs :=
  (List.range (d.depth name - floor)).foldl (fun d _ => d.pop name) d

/-- The table's own bookkeeping — the identity counter, the baselines,
    the args lists, a pending signal — rides under keys no word can
    spell: each begins with a space. -/
def isReserved (name : String) : Bool := name.startsWith " "

/-- THE ENTRY SNAPSHOT of a call frame (core/go `DefTable.Snapshot`): how
    many bindings every name holds. -/
def depths (d : Defs) : List (String × Nat) :=
  (d.filter fun (k, _) => !isReserved k).map fun (k, s) => (k, s.length)

/-- TRUNCATE TO A SNAPSHOT (core/go `truncateFrameDefs`): every name is
    unbound down to the depth the snapshot recorded for it — to nothing,
    for a name the snapshot never saw. It only ever unbinds: a name the
    body UNBOUND below its recorded depth is not bound again. -/
def truncateTo (d : Defs) (snapshot : List (String × Nat)) : Defs :=
  d.foldl (fun acc (k, _) => if isReserved k then acc else acc.popTo k ((snapshot.lookup k).getD 0)) d

/-- A FLOW SIGNAL rides in the binding table too (core/go
    `Registry.FlowCtrl`): raised by a word, it is not an error but a
    redirection the run resolves once the step that raised it is done.
    `true` is break, `false` continue. -/
def flowKey : String := " flow"

def flow? (d : Defs) : Option Bool :=
  match d.stack flowKey with
  | .bool isBreak :: _ => some isBreak
  | _ => none

/-- Is a signal pending? -/
def flowing (d : Defs) : Bool := d.flow?.isSome

def raiseFlow (d : Defs) (isBreak : Bool) : Defs :=
  (flowKey, [.bool isBreak]) :: d.filter (fun (k, _) => k != flowKey)

def takeFlow (d : Defs) : Defs := d.filter (fun (k, _) => k != flowKey)

/-- LOOP MARKS are numbered from a counter in the binding table, as
    function identities are: each round of a loop opens under a mark of
    its own. -/
def markKey : String := " mark"

/-- THE ARGS STACK rides in the binding table too (core/go
    `Registry.Args`): every call of a boru-bodied function pushes the list
    of its arguments, in signature order, and its frame's cleanup pops
    it. -/
def argsKey : String := " args"

def pushArgs (d : Defs) (args : List Value) : Defs := d.push argsKey (.list args false)
def popArgs (d : Defs) : Defs := d.pop argsKey
/-- The arguments of the call the pointer is in, if it is in one. -/
def topArgs? (d : Defs) : Option Value := d.top? argsKey

def freshMark (d : Defs) : Nat × Defs :=
  let n := match d.stack markKey with
    | .int k :: _ => k.toNat
    | _ => 1
  (n, (markKey, [.int (n + 1)]) :: d.filter (fun (k, _) => k != markKey))

/-- THE RUN'S STEP COUNT rides in the binding table too (core/go
    `runMeter`, NUR529): what is left of the steps a host allows the whole
    run, every scope's together. Every run the program makes — a group's,
    a region's, a call's body — threads the table, so each of their steps
    is taken from the one count, and none is given back. With no count in
    the table, the default, a run is not bounded.

    One run does not hand its table back: a predicate's (`askPredicate`),
    whose answer is a verdict. The steps a predicate's body takes are not
    taken from the count here; the kernel takes them. -/
def stepsKey : String := " steps"

/-- Bound the run over the table at `n` steps. -/
def withRunSteps (d : Defs) (n : Nat) : Defs :=
  (stepsKey, [.int (Int.ofNat n)]) :: d.filter (fun (k, _) => k != stepsKey)

/-- Take a step from the run's count: `none` when the count is spent. -/
def chargeStep (d : Defs) : Option Defs :=
  match d.stack stepsKey with
  | .int k :: _ => if k ≤ 0 then none else some (d.withRunSteps (k - 1).toNat)
  | _ => some d

end Defs

/-! ## Dispatch order -/

namespace Sig

/-- What a signature EXPECTS at a position, as a value of the one order:
    the structural pattern it declares there, or the bare type (core/go
    `sigSlotValue`). -/
def slotValue (s : Sig) (i : Nat) : Value :=
  match s.params[i]? with
  -- A TYPE PARAMETER's slot is ordered as the node it was MINTED — under
  -- `Type/TypeParam`, whatever bound it was given since (core/go: the
  -- bound reparents the node, and its rank stays). So it is greater than
  -- every type and value outside the `Type` branch, and a signature
  -- with such a slot is tried BEFORE one with a more specific slot in
  -- its place — as the kernel has it, not as it should be (NUR490).
  | some (.mk _ _ (some (.named path (.typeParam name _ _))) _ _ _ _) =>
    .named (mintedPath "Type/TypeParam" name (mintedIdent path)) (.typeParam name .none false)
  | some (.mk _ type pattern _ _ _ _) => pattern.getD (.typeLit type)
  | none => .typeLit TAny

/-- A PIPED barrier: some positions forward and some from the stack.
    All-stack and all-forward are the two default shapes. -/
def hasPipedBarrier (s : Sig) : Bool := 0 < s.barrier && s.barrier < s.arity

/-- THE DISPATCH ORDER (core/go/signature.go `CompareSignatures`): `.lt`
    when `a` is tried before `b`. More arguments first; at equal arity the
    first position whose expectations differ decides, the GREATER one in
    the total order of values first — a pattern before the bare type of
    its family, a type before the types above it; then a piped barrier
    before none. -/
def order (a b : Sig) : Ordering :=
  match compare b.arity a.arity with
  | .eq =>
    let slot := (List.range a.arity).findSome? fun i =>
      match cmp (a.slotValue i) (b.slotValue i) with
      | .eq => none
      | o => some o.swap
    match slot with
    | some o => o
    | none =>
      compare (if b.hasPipedBarrier then 1 else 0) (if a.hasPipedBarrier then 1 else 0)
  | o => o

end Sig

namespace Defs

/-- THE FRAME BASELINES ride in the binding table too (core/go
    `Registry.FnBaselines`): one entry per open call frame, pushed as the
    frame is entered and before it binds anything. A frame whose body can
    construct a function records the depth of every name at that moment;
    a LEAF frame — one whose body cannot — records nothing. -/
def baselineKey : String := " baselines"

def pushBaseline (d : Defs) (snapshot : Bool) : Defs :=
  d.push baselineKey
    (if snapshot then .map (d.map fun (k, s) => (k, .int s.length)) false else .none)

def popBaseline (d : Defs) : Defs := d.pop baselineKey

/-- The innermost frame's baseline: nothing at the top level, and nothing
    in a leaf frame. -/
def topBaseline? (d : Defs) : Option (List (String × Value)) :=
  match d.top? baselineKey with
  | some (.map entries _) => some entries
  | _ => none

/-- Insert a signature into a list already in DISPATCH ORDER (core/go
    `SortSignatures`: a stable sort by `Sig.order`). The new signature
    walks back from the end past every one it sorts strictly before, so
    signatures the order holds equal stay as they were defined. -/
def insertSig (s : Sig) (sorted : List Sig) : List Sig :=
  (back sorted.reverse).reverse
where
  back : List Sig → List Sig
    | [] => [s]
    | t :: rest => if Sig.order s t == .lt then t :: back rest else s :: t :: rest

/-- The function a name dispatches to: the overloads of every function
    value on the name's stack, newest binding first, in dispatch order. -/
def lookup? (d : Defs) (name : String) : Option (List Sig) :=
  let fns := (d.stack name).filterMap (fun v => match v with | .fn _ sigs _ _ => some sigs | _ => none)
  if fns.isEmpty then none
  else some (fns.flatten.foldl (fun acc s => insertSig s acc) [])

/-- An EXACT match of a signature against a shape's entry (core/go
    `FnSigMatchesSpec`): the same parameter types and the same return
    types, pairwise — no variance. -/
def sigMatchesExactly (sig spec : Sig) : Bool :=
  sig.params.map (·.type) == spec.params.map (·.type) && sig.returns == spec.returns

/-- Take off the most recent definition of `name` one of whose signatures
    matches `spec` exactly; a host word's is skipped. -/
def removeMatching (d : Defs) (name : String) (spec : Sig) : Defs :=
  let stack := d.stack name
  let hit (v : Value) : Bool :=
    match v with
    | .fn _ sigs _ _ =>
      !(sigs.any fun s => match s with | .mk _ _ _ (.native _) _ => true | _ => false)
        && sigs.any (sigMatchesExactly · spec)
    | _ => false
  match stack.findIdx? hit with
  | none => d
  | some i =>
    let kept := stack.take i ++ stack.drop (i + 1)
    kept.reverse.foldl (fun acc v => acc.push name v) (d.popTo name 0)

/-- Does the kernel's dispatch LOOKUP answer for this name (core/go
    `Registry.Lookup`, which gathers every function a name's bindings
    hold). A function word's does — and so does the name of a PREDICATE
    TYPE, whose binding holds the predicate's function as its content.
    Stepped, such a name is its type; but the two places that ask the
    lookup rather than the binding take it for a function word: the plan
    walk, to which it is a boundary, and the type installer, which will
    not bind a function's name (NUR441, as the kernel has it). -/
def looksUpAsFn (d : Defs) (name : String) : Bool :=
  (d.stack name).any fun v =>
    match v with
    | .fn _ _ _ _ | .typeBind (.named _ (.fn _ _ _ _)) true => true
    | _ => false

end Defs

/-! ## Signature slots -/

namespace Sig

def ptype (s : Sig) (i : Nat) : TypeId := ((s.param? i).map Param.type).getD TAny
/-- THE NAMED TYPE OF A SLOT. A slot declared as a type a program defined
    has that type's NODE for its type (core/go `FnParam.Type`), and the
    node carries the rule its members are decided by. A path cannot carry
    it, so the slot holds the node where a pattern would stand — and it
    is not one: it is the slot's TYPE, consulted wherever a type is. -/
def named? (s : Sig) (i : Nat) : Option Value :=
  match (s.param? i).bind Param.pattern with
  | some (.named path body) => some (.named path body)
  | _ => none
def isQuote (s : Sig) (i : Nat) : Bool := ((s.param? i).map Param.quote).getD false
def isTypeArg (s : Sig) (i : Nat) : Bool := ((s.param? i).map Param.typeArg).getD false
/-- The slot's raw-capture modes; an ordinary slot has none. -/
def raw (s : Sig) (i : Nat) : Raw := ((s.param? i).map Param.raw).getD {}
/-- A slot that takes its forward operand STRUCTURALLY — a raw paren, a
    raw form, a type — rather than by the value it evaluates to (core/go
    `sigRawSlot`). No concrete value prunes an overload at such a slot. -/
def isRawSlot (s : Sig) (i : Nat) : Bool := s.isTypeArg i || (s.raw i).paren || (s.raw i).form
/-- Does the slot leave a paren expression written after the word as it
    stands. -/
def keepsParen (s : Sig) (i : Nat) : Bool := (s.raw i).paren || (s.raw i).form
/-- Does ANY slot of the signature capture a paren or a form raw. A
    parked forward is asked this, not which slot is next (core/go
    `pendingForwardWantsRawParen`). -/
def wantsRawParen (s : Sig) : Bool := s.params.any fun p => p.raw.paren || p.raw.form
/-- The slot's structural PATTERN, if it declares one. -/
def pattern? (s : Sig) (i : Nat) : Option Value :=
  match (s.param? i).bind Param.pattern with
  | some (.named _ _) => none
  | p => p

/-- Does the signature capture THIS token structurally at slot `i`
    (core/go `capturesForwardToken`): a raw-paren, form or type-arg slot
    captures whatever stands there, and so does a `/q` slot — unless its
    pattern is a name, a KEYWORD slot, which captures only the word of
    that name. Every other word keeps its ordinary treatment at the
    position: one keyword overload does not make a capture of every word
    written there. -/
def capturesToken (s : Sig) (i : Nat) (tok : Value) : Bool :=
  s.isRawSlot i || (s.isQuote i && (match s.pattern? i with
    | some (.atom kw) => (match tok with | .word w => w.name == kw | _ => false)
    | _ => true))

/-- How many leading parameters THIS call may take from the forward
    stack: the declared barrier, unless the call site overrides it
    (`/s` — none, `/f` — all). -/
def forwardLimit (s : Sig) (w : WordInfo) : Nat :=
  if w.forceStack then 0 else if w.forceForward then s.arity else s.barrier

end Sig

/-- Does any overload collect from the forward stack at all. -/
def hasForwardSigs (sigs : List Sig) : Bool := sigs.any (·.barrier > 0)

/-! ## Slot admission -/

/-- A TYPE-ARG slot admits a type — a bare node or a structural type body,
    a function value among them (a function is its own shape) — and
    declines every concrete value. -/
def sigTypeMatchesAsType (v : Value) (t : TypeId) : Bool :=
  match v.unquote with
  | .typeLit n => conforms n t
  | .named path _ => conforms path t
  | .newtype path => conforms path t
  | .typedList _ _ | .typedMap _ _ | .disjunct _ | .enumOf _ | .negation _ | .fn _ _ _ _ | .fnShape _ | .record _ | .options _ | .table _ | .surface _ _ _ _ | .schema _ _ _ _ _ _ | .classType _ _ _ _ _ | .typesUnder _ _ | .pairs _ => conforms v.typeOf t
  | _ => false

/-- AN `Options` SLOT TAKES A MAP (core/go `SigTypeMatches`, "Options is
    structurally a keyword-args map"). The builtin `Options` is the type
    of options TYPES, and no map is a member of it — but a parameter
    declared `Options` is how a word says it takes keyword arguments, so
    the slot takes anything that sits at `Map` and has content: a plain
    map, a pair, a typed map — the bare `{:T}` among them, which is a
    type — and a record or an options type written out, whose content is
    a map of fields. A bare node is refused: `Map`, `Options` itself, and
    a NAMED options or record type. -/
def optionsSlotTakes (v : Value) : Bool := conforms v.typeOf TMap && v.isConcrete

/-- WHAT SITS UNDER `Options` OR `Record` IS TAKEN BY A MAP SLOT
    (core/go `SigTypeMatches`, its last arm). The arm is written for the
    check pass's stand-in for a record or an options VALUE, which is a
    map; at run time what has a parent type under `Record` is a bare
    node — a GENERIC RECORD SCHEMA a program named, and an instantiation
    of one — so a slot of `Map`, of `Node` and of `Any` takes that type,
    where it refuses a class schema and every other (NUR520, as the
    kernel has it). -/
def recordFamilyAtMapSlot (v : Value) (slot : TypeId) : Bool :=
  conforms TMap slot &&
    (match v.unquote.parentType? with
     | some p => conforms p "Ideal/Options" || conforms p "Ideal/Record"
     | none => false)

/-- Does `v` fit slot `i` of `s` by type. A slot of a NAMED type asks
    the type whether `v` is a member. -/
def sigArgMatches (o : Oracle) (s : Sig) (i : Nat) (v : Value) : Bool :=
  -- a function a `/v` marker qualified where it stood — held quoted and
  -- tagged until a slot takes it — is asked as the function it is
  let v := match v with
    | .quoted (.reached x) => x
    | v => v
  if s.isTypeArg i then sigTypeMatchesAsType v (s.ptype i)
  else match s.named? i with
    | some node => memberMatchO o node v
    | none => v.is (s.ptype i) || (s.ptype i == TOptions && optionsSlotTakes v)
        || recordFamilyAtMapSlot v (s.ptype i)

/-- A bare type literal is declined at a concrete-payload slot: `Integer`
    the type is not an Integer. `Any` and `Type` slots take it.

    A NAMED type that carries content is NOT declined (core/go
    `rejectsTypeLiteral`, the `TypeBody` arm) — so `One`, the type whose
    one member is 1, passes for an Integer at an Integer slot, where the
    type `Integer` is refused: as the kernel has it, not as it should be
    (NUR421). -/
def rejectsTypeLiteral (v : Value) (expected : TypeId) : Bool :=
  v.isTypeLiteral && expected != TAny && expected != TType
    && !(match v.unquote with | .named _ _ => true | _ => false)

/-! ## Patterns

A parameter may carry a structural pattern the argument must unify with.
A concrete pattern narrows the overload wherever the argument comes from;
a type-literal pattern is enforced only at stack positions. -/

/-- A MAP pattern — a map shape or a typed map — against a plain map: the
    pair the kernel enforces at a stack position only (core/go
    `patternsOk`, "structural map patterns only enforced on stack
    positions"). -/
def mapPatternPair (pat v : Value) : Bool :=
  (pat.isPlainMap || (match pat with | .typedMap _ _ => true | _ => false)) && v.isPlainMap

/-- Would a concrete forward value at `pos` definitely fail the slot's
    pattern. A map pattern never rules a written map out: the plan
    claims it, and the pattern is judged when the call completes with the
    map on the stack. -/
def forwardPatternRejects (o : Oracle) (s : Sig) (pos : Nat) (v : Value) : Bool :=
  match s.pattern? pos with
  | none => false
  | some pat =>
    if mapPatternPair pat v then false
    else if !pat.isConcrete then false
    else !unifiesO o.unarmed v pat

/-- Check every patterned slot against the value the plan put there.
    `positions` are tape indices in signature order; the first `fwd` are
    forward positions. -/
def patternsOk (o : Oracle) (tape : List Value) (defs : Defs) (s : Sig) (positions : List Nat) (fwd : Nat) : Bool :=
  (List.range s.arity).all fun idx =>
    match s.pattern? idx, positions[idx]? with
    | some pat, some p =>
      let isForward := idx < fwd
      let val := match tape.getD p .none with
        | .quoted (.reached v) => v
        | v => v
      -- A KEYWORD slot — a `/q` position whose pattern is a name — is
      -- matched on the NAME written there, whatever that name is bound
      -- to: a capture never reads the binding, so a keyword that names
      -- a function, or a value, is still its own name
      if s.isQuote idx && (match pat with | .atom _ => true | _ => false) then
        match pat, val with
        | .atom kw, .word w => w.name == kw
        | .atom kw, .atom a => a == kw
        | _, _ => false
      else
      -- a forward word is patterned on its binding
      let val := match val with
        | .word w => if isForward then (defs.top? w.name).getD val else val
        | _ => val
      if mapPatternPair pat val then
        isForward || (match pat, val with
          | .map pe _, .map ce _ => openUnifyEntries o.unarmed (2 * (pat.size + val.size) + 8) pe ce
          -- a typed map has no members to walk: the unifier answers
          | _, _ => unifiesO o.unarmed val pat)
      else if isForward && !pat.isConcrete then true
      else unifiesO o.unarmed val pat
    | _, _ => true

/-- Does a pattern's verdict read a container operand's CONTENTS (core/go
    `patternReadsContents`): a pattern that has content and sits at `Map`
    or at `List` — a map shape, a list, a typed map or list, and a
    RECORD, an OPTIONS or a TABLE type written in place. A flexible
    container sits under those, and is not one. -/
def patternReadsContents : Value → Bool
  | .map _ _ | .list _ _ | .typedList _ _ | .typedMap _ _ => true
  | .record _ | .options _ | .table _ | .pairs _ => true
  | .quoted (.map _ _) | .quoted (.list _ _) => true
  | _ => false

/-- THE OPERAND A PATTERN MUST WAIT FOR (core/go `patternOperand`,
    NUR235). A pending list or map whose evaluation would change it is not
    yet the value the callee receives, and a pattern that reads contents
    judges THAT value: the dispatch evaluates the literal first, in place.
    `patternNeed` walks the patterned slots as `patternsOk` does and
    answers the first operand that must be evaluated before the check can
    go on — its tape index, and the value to evaluate (a forward word's
    binding, where the slot holds a bound word) — or `none`: because no
    slot needs it, or because an earlier slot already fails.

    A slot that takes its operand RAW does not wait: a list at a list-raw
    slot, a map at a map-raw slot, is judged as it was written. -/
def patternNeed (o : Oracle) (tape : List Value) (defs : Defs) (s : Sig) (positions : List Nat) (fwd : Nat) :
    Option (Nat × Value) :=
  let waits (idx : Nat) (val : Value) : Bool :=
    val.isPendingActive && !(match val with
      | .map _ _ => (s.raw idx).map
      | _ => (s.raw idx).list)
  let rec go (fuel idx : Nat) : Option (Nat × Value) :=
    match fuel with
    | 0 => none
    | fuel + 1 =>
      if idx ≥ s.arity then none
      else match s.pattern? idx, positions[idx]? with
        | some pat, some p =>
          let isForward := idx < fwd
          let val := tape.getD p .none
          let val := match val with
            | .word w => if isForward then (defs.top? w.name).getD val else val
            | _ => val
          if mapPatternPair pat val then
            if isForward then go fuel (idx + 1)
            else if waits idx val then some (p, val)
            else if (match pat, val with
                | .map pe _, .map ce _ => openUnifyEntries o.unarmed (2 * (pat.size + val.size) + 8) pe ce
                | _, _ => unifiesO o.unarmed val pat) then go fuel (idx + 1)
            else none
          else if isForward && !pat.isConcrete then go fuel (idx + 1)
          else if patternReadsContents pat && waits idx val then some (p, val)
          else if unifiesO o.unarmed val pat then go fuel (idx + 1)
          else none
        | _, _ => go fuel (idx + 1)
  go (s.arity + 1) 0

/-! ## The value stack a word sees

The tape left of the pointer, back to the enclosing open paren, is the
value stack — minus what a parked forward in the same scope has already
claimed (its word, its collected arguments, its claimed stack slots). -/

/-- Index just past the nearest open paren before `i`; 0 when none. -/
def scopeStart (tape : List Value) : Nat → Nat
  | 0 => 0
  | i + 1 =>
    match tape[i]? with
    | some .openParen | some (.frameOpen _) | some .reachOpen => i + 1
    | _ => scopeStart tape i

/-- The nearest parked forward before `i` in the same paren scope. -/
def pendingForwardIdx (tape : List Value) : Nat → Option Nat
  | 0 => none
  | i + 1 =>
    match tape[i]? with
    | some .openParen | some (.frameOpen _) | some .reachOpen => none
    | some (.forward _ _) => some i
    | _ => pendingForwardIdx tape i

/-- Every parked forward before `i` in the same paren scope. -/
def scopeForwards (tape : List Value) : Nat → List ForwardInfo
  | 0 => []
  | i + 1 =>
    match tape[i]? with
    | some .openParen | some (.frameOpen _) | some .reachOpen => []
    | some (.forward f _) => f :: scopeForwards tape i
    | _ => scopeForwards tape i

/-- The tape cells a parked forward has claimed. -/
def ForwardInfo.claimed (f : ForwardInfo) : List Nat :=
  let lo := f.funcIndex - f.collected - f.stackArgs
  f.funcIndex :: (List.range (f.funcIndex - lo)).map (· + lo)

/-- The value stack visible to a word at `hi`. -/
def effectiveResolved (tape : List Value) (hi : Nat) : List Value :=
  let start := scopeStart tape hi
  let excl := (scopeForwards tape hi).flatMap ForwardInfo.claimed
  (List.range hi).filterMap fun i =>
    if i < start || excl.contains i then none
    else match tape[i]? with
      | some v => if v.isForward || v.isOpenParen || v.isLoopToken then none else some v
      | none => none

/-- Tape indices of the top `n` resolved cells before `i`, deepest first.
    Unlike `effectiveResolved` this does NOT subtract what a parked
    forward claimed — the kernel computes the two separately
    (core/go/engine.go `resolvedIndicesBeforeInto`). -/
def resolvedIdxBack (tape : List Value) : Nat → Nat → List Nat
  | 0, _ => []
  | _, 0 => []
  | i + 1, n + 1 =>
    match tape[i]? with
    | some .openParen | some (.frameOpen _) | some .reachOpen => []
    | some (.forward _ _) | some (.mark _) | some (.move _ _) => resolvedIdxBack tape i (n + 1)
    | _ => i :: resolvedIdxBack tape i n

def resolvedIndicesBefore (tape : List Value) (ptr n : Nat) : List Nat :=
  (resolvedIdxBack tape ptr n).reverse

/-! ## The per-candidate scan

Once per candidate signature, over THAT signature's forward limit:
classify the tokens after the word, claiming one per parameter until a
boundary. It never evaluates. -/

/-- DOES A BOUND TAKE THE PLAN'S PROBE — the payload-less stand-in for
    the value a word literal or an unbound word will be. A bound that is
    a type takes it when the probe's type is within it, and `Type` takes
    any; a union, when an alternative that is a VALUE has the probe's
    type; a bound that is another type parameter, as that parameter's
    own bound does — with none, always. A named type takes no probe. -/
def probeFits (v : Value) : Value → Bool
  | .typeLit t => t == TType || conforms v.typeOf t
  | .disjunct alts => alts.any fun a => a.isConcrete && a.typeOf == v.typeOf
  | .enumOf alts => alts.any fun a => a.isConcrete && a.typeOf == v.typeOf
  | .named _ (.typeParam _ bound hasBound) => !hasBound || probeFits v bound
  | _ => false

/-- Does the token at the scan head fill forward slot `fwd` of `s`. -/
def scanAdmits (o : Oracle) (defs : Defs) (s : Sig) (fwd : Nat) (tok : Value) : Bool :=
  -- a function a `/v` marker qualified is read as the function it is
  let tok := match tok with
    | .quoted (.reached v) => v
    | t => t
  let expected := s.ptype fwd
  -- the `Any` escape is for a gradual VALUE slot: a type-arg slot declared
  -- `Any` still takes only a type, and the plan must not claim a literal
  -- the arrival will decline
  let literal (v : Value) : Bool :=
    (sigArgMatches o s fwd v || (expected == TAny && !s.isTypeArg fwd))
      && !(!s.isTypeArg fwd && rejectsTypeLiteral v expected)
  -- A word literal, or an unbound word, is read by the plan as "a Boolean
  -- — an atom — will stand here", not as the value: a PROBE of that type
  -- with no payload. A slot of a NAMED type asks for the value, and to it
  -- a probe is a type, which is no member: such a slot never claims the
  -- word written after it, though it takes the same value from the stack
  -- or from a group (NUR424, as the kernel has it).
  --
  -- At a TYPE-ARG slot the probe is taken as the type it is: the slot
  -- claims the word when an atom's type conforms to the slot's, and the
  -- word, stepped in its turn, is then what fails — an unbound name is
  -- `undefined_word`, not a signature that did not match.
  --
  -- A slot typed `Type` claims it too: a value with no payload is a type.
  --
  -- And a slot typed by a TYPE PARAMETER is not a named type's slot in
  -- this: it takes the probe as its BOUND does (`probeFits`) — with no
  -- bound, always.
  let probe (v : Value) : Bool :=
    match s.named? fwd with
    | some (.named _ (.typeParam _ bound hasBound)) => !hasBound || probeFits v bound
    | some _ => false
    | none =>
      if s.isTypeArg fwd then conforms v.typeOf expected
      else sigArgMatches o s fwd v || expected == TType
  -- a word that is not claimed through its binding
  let bareWord (w : WordInfo) : Bool :=
    if (defs.lookup? w.name).isSome then false                    -- a function word is a boundary
    else if w.name == "true" || w.name == "false" then
      probe (.bool true) || expected == TAny
    else match resolveTypeName? w.name with
      | some t =>
        sigArgMatches o s fwd (.typeLit t)
          && !(!s.isTypeArg fwd && rejectsTypeLiteral (.typeLit t) expected)
      | none => probe (.atom w.name) || expected == TAny
  match tok with
  | .forward _ _ | .endMark | .closeParen | .openParen | .frameOpen _ | .reachOpen | .defCleanup _ _ _ | .returnCheck _ _ _
  | .mark _ | .move _ _ => false
  | .word w =>
    -- a FORM slot takes whatever is written, bound or not
    if (s.raw fwd).form then true
    else if s.isQuote fwd then conforms TAtom expected             -- `/q`: the name is the operand
    else match defs.top? w.name with
      | some top =>
        if top.isBareTypeNode && !s.isTypeArg fwd && rejectsTypeLiteral top expected then false
        else if (sigArgMatches o s fwd top && (!top.isFn || w.forceVal)) || expected == TAny then true
        else if !top.isFn then false
        else bareWord w
      | none => bareWord w
  -- A FUNCTION A REACH RESOLVED TO that the plan walk left tagged is a
  -- call head: a boundary, as a function word is
  | .reached _ => false
  -- A SUGAR MARKER the plan walk left — one whose role is unbound — is
  -- a boundary: it is never an operand, except to a slot that captures
  -- whatever is written
  | .sugar _ _ _ _ _ _ _ => (s.raw fwd).form
  | v => (s.raw fwd).form || literal v

/-- Forward positions claimed by `s`, in signature order. -/
def candidateScan (o : Oracle) (tape : List Value) (defs : Defs) (s : Sig) (limit : Nat) :
    Nat → Nat → Nat → List Nat
  | 0, _, _ => []
  | fuel + 1, fwd, scanIdx =>
    if fwd ≥ limit then []
    else match tape[scanIdx]? with
      | none => []
      | some tok =>
        if scanAdmits o defs s fwd tok then scanIdx :: candidateScan o tape defs s limit fuel (fwd + 1) (scanIdx + 1)
        else []

/-! ## The plan -/

/-- A chosen overload: its index among the function's signatures and the
    tape index of each argument, in signature order. A position past the
    word is a forward argument still to arrive. -/
structure Plan where
  sigIdx : Nat
  positions : List Nat
  deriving Repr, BEq

/-- Where one signature's arguments stand for the word at `ptr`: the tape
    index of each, in signature order, and how many of them are forward —
    before any pattern is consulted. -/
def planPositions (o : Oracle) (tape : List Value) (defs : Defs) (w : WordInfo) (resolved : List Value)
    (ptr : Nat) (insideForward : Bool) (s : Sig) : Option (List Nat × Nat) :=
  let n := s.arity
  let fwdPos := candidateScan o tape defs s (s.forwardLimit w) (tape.length + 1) 0 (ptr + 1)
  let fwd := fwdPos.length
  let resolvedIdx := resolvedIndicesBefore tape ptr (min resolved.length n)
  let rtop (j : Nat) : Option Value := resolved[resolved.length - 1 - j]?
  let itop (j : Nat) : Option Nat := resolvedIdx[resolvedIdx.length - 1 - j]?
  let remaining := n - fwd
  if fwd == n then some (fwdPos, fwd)
  else if insideForward && fwd > 0 then
    -- inside another word's pending collection: forward first, the rest
    -- only if the stack already satisfies it
    if resolved.length ≥ remaining
        && (List.range remaining).all (fun j => (rtop j).any (sigArgMatches o s (fwd + j))) then
      let positions := fwdPos ++ (List.range remaining).filterMap itop
      if positions.length == n then some (positions, fwd) else none
    else none
  else if w.forceForward then none
  else if resolved.length < remaining then none
  else
    let ok := (List.range remaining).all fun j =>
      match rtop j with
      | some v =>
        sigArgMatches o s (fwd + j) v
          && !(!s.isTypeArg (fwd + j) && rejectsTypeLiteral v (s.ptype (fwd + j)))
      | none => false
    if !ok then none
    else
      let positions := fwdPos ++ (List.range remaining).filterMap itop
      if positions.length == n then some (positions, fwd) else none

/-- Try one signature at the word at `ptr`: its positions, if its
    patterns admit what stands there. -/
def planSig (o : Oracle) (tape : List Value) (defs : Defs) (w : WordInfo) (resolved : List Value)
    (ptr : Nat) (insideForward : Bool) (s : Sig) : Option (List Nat) :=
  match planPositions o tape defs w resolved ptr insideForward s with
  | some (positions, fwd) => if patternsOk o tape defs s positions fwd then some positions else none
  | none => none

/-- THE FIRST OPERAND THE MATCH MUST EVALUATE (core/go `matchForDispatch`
    over `patternsOk`): the signatures are tried in dispatch order, and
    the first pending operand a candidate's pattern has to wait for is
    answered — if the matcher gets that far. It stops at its first match,
    so a candidate behind it never has its patterns read; unless the next
    token is a WORD and the match does not capture a name, for then the
    matcher looks on for one that does. -/
def planNeed (o : Oracle) (tape : List Value) (defs : Defs) (sigs : List Sig) (w : WordInfo)
    (resolved : List Value) (ptr : Nat) (insideForward : Bool) : Option (Nat × Value) :=
  let preferWordSig := (tape[ptr + 1]?).any Value.isWord
  let rec go : List Sig → Option (Nat × Value)
    | [] => none
    | s :: rest =>
      if s.arity == 0 || w.argCount.any (· != s.arity) then go rest
      else match planPositions o tape defs w resolved ptr insideForward s with
        | none => go rest
        | some (positions, fwd) =>
          match patternNeed o tape defs s positions fwd with
          | some need => some need
          | none =>
            if patternsOk o tape defs s positions fwd && !(preferWordSig && !s.isQuote 0) then none
            else go rest
  go sigs

/-- The plan-level matcher: signatures are tried in dispatch order and
    the first match wins — except that when the next token is a WORD, an
    overload capturing a name (`/q` at slot 0) is preferred over one that
    would take a value. A zero-argument overload is the last resort. -/
def planMatch (o : Oracle) (tape : List Value) (defs : Defs) (sigs : List Sig) (w : WordInfo)
    (resolved : List Value) (ptr : Nat) (insideForward : Bool) : Option Plan :=
  let preferWordSig := (tape[ptr + 1]?).any Value.isWord
  let candidates := (List.range sigs.length).filterMap fun i =>
    match sigs[i]? with
    | some s =>
      if s.arity == 0 then none
      else if w.argCount.any (· != s.arity) then none
      else (planSig o tape defs w resolved ptr insideForward s).map fun ps =>
        (Plan.mk i ps, preferWordSig && s.isQuote 0)
    | none => none
  let preferred := candidates.find? (fun (_, pref) => pref || !preferWordSig)
  match preferred, candidates.head? with
  | some (p, _), _ => some p
  | none, some (p, _) => some p
  | none, none =>
    -- the zero-argument fallback
    ((List.range sigs.length).find? fun i =>
      (sigs[i]?).any (fun s => s.arity == 0 && !(w.argCount.any (· != 0)))).map (Plan.mk · [])

/-! ## The stack-form probe

`matchStack` asks whether some overload fires over the values just below
a word and nothing else. It reads the values BOTTOM-first: the deepest of
the top `n` is slot 0. The step loop uses it to decide whether a parked
forward can be resolved; the dispatch itself is always `planMatch`. -/

def positionalMatch (o : Oracle) (s : Sig) (values : List Value) : Bool :=
  (List.range s.arity).all fun i =>
    match values[i]? with
    | none => false
    | some v =>
      let t := s.ptype i
      if s.isQuote i && v.isWord then conforms TAtom t
      else
        sigArgMatches o s i v
          && !(!s.isTypeArg i && v.isBareTypeNode
                && (conforms t TMap || conforms t TList || rejectsTypeLiteral v t))

def matchStack (o : Oracle) (sigs : List Sig) (stack : List Value) (w : WordInfo) : Option Sig :=
  sigs.find? fun s =>
    let n := s.arity
    if w.argCount.any (· != n) then false
    else if stack.length < n then false
    else
      let top := stack.drop (stack.length - n)
      positionalMatch o s top
        && (List.range n).all fun idx =>
          match s.pattern? idx, top[idx]? with
          | some pat, some v =>
            (match pat, v with
              | .map pe _, .map ce _ => openUnifyEntries o.unarmed (2 * (pat.size + v.size) + 8) pe ce
              | _, _ => unifiesO o.unarmed v pat)
          | _, _ => true

end Boru.Core
