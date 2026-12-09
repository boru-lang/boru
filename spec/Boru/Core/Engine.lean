/-
  Boru.Core.Engine — the step loop.

  The kernel runs a program on ONE tape. A pointer walks it left to
  right; everything left of the pointer is resolved — it IS the value
  stack — and everything right of it is the forward stack. Stepping a
  token rewrites the tape in place:

    * a literal stays where it is and the pointer moves on;
    * a word is resolved: a bound value replaces it, a function word is
      matched (`planMatch`) and either runs at once over the stack or
      PARKS a forward marker and waits for its forward arguments to
      arrive — each one stepped like any other token first;
    * a paren group runs to completion and its results are re-stepped
      where the group stood;
    * `end`, a close paren, another function word, or the end of the
      program closes a parked collection.

  When the pointer runs off the end the tape is the result.

  This file is the kernel's interpreter (core/go/engine.go) for the
  mechanisms the specification covers, arm for arm. Every function takes
  `fuel` — the step budget — so the whole machine is total and reduces
  inside Lean's kernel.
-/
import Boru.Core.Match
import Boru.Core.Flex
import Boru.Core.Store
import Boru.Core.Truth
import Boru.Core.Infer
import Boru.Core.Macro
import Boru.Core.Sugar

namespace Boru.Core

/-- THE DRIVER OF A LOOP (core/go/loop.go `LoopDriver`): what a looping
    word hands the engine instead of a result. The engine runs one sealed
    region per iteration and gives each region's residual back; the driver
    says what an iteration is and what the loop answers. Its state is the
    values it has gathered so far. -/
structure Driver where
  /-- Iteration `it` (0-based) of a call with these arguments: the INERT
      inputs its region opens with — the body's whole stack, never
      stepped — and the body's tokens; or nothing, when no iteration is
      left. -/
  next : List Value → Nat → Except BoruError (Option (List Value × List Value))
  /-- Take what iteration `it`'s region left, bottom to top. -/
  collect : List Value → Nat → List Value → List Value → Except BoruError (List Value)
  /-- The loop's results. -/
  finish : List Value → List Value → Except BoruError (List Value)

/-- A host handler. A plain handler receives its arguments in signature
    order and the binding store; a FULL-STACK handler also receives the
    resolved stack of its paren scope and returns its replacement; a
    DRIVEN one runs a loop. -/
inductive Native where
  | plain (f : List Value → Defs → Except BoruError (List Value × Defs))
  | fullStack (f : List Value → List Value → Except BoruError (List Value))
  | driven (d : Driver)
  /-- A handler that ASKS THE MACHINE: it is handed the oracle the
      unifier takes, and the predicate run itself — whose error it may
      want, where the oracle only says "no". -/
  | asking (f : Oracle → (Value → Value → Except BoruError (Option Value)) →
                List Value → Defs → Except BoruError (List Value × Defs))
  /-- A handler that RUNS CODE OF ITS OWN: besides the oracle it is
      handed the machine — a token list run to its end, on a machine of
      its own, over the bindings it is given (core/go
      `New(r).Run(toks)`). -/
  | running (f : Oracle → (List Value → Defs → Except BoruError (List Value × Defs)) →
                 List Value → Defs → Except BoruError (List Value × Defs))

abbrev Natives := List (String × Native)

/-- The machine state. -/
structure Engine where
  /-- The tape. -/
  tape : List Value
  /-- The pointer: the next token to step. -/
  ptr : Nat
  /-- The binding store. -/
  defs : Defs
  /-- Words that stood before a paren group which collapsed to nothing —
      the candidates to blame if one of them then fails to match. -/
  voidGroups : List String := []
  /-- This tape is a SEALED REGION: cell 0 is the region's own open
      paren, and its matching close ends the run. -/
  sealed : Bool := false
  /-- A one-shot seal: the function VALUE at this index has just had its
      forward arguments collected, so its re-step reads the stack only —
      the value twin of rewriting a word to `/s`. -/
  sealAt : Option Nat := none

/-! ## Tape edits -/

def splice (l : List α) (i count : Nat) (repl : List α) : List α :=
  l.take i ++ repl ++ l.drop (i + count)

def removeAt (l : List α) (i : Nat) : List α := splice l i 1 []
def insertAt (l : List α) (i : Nat) (v : α) : List α := splice l i 0 [v]
def setAt (l : List α) (i : Nat) (v : α) : List α := if i < l.length then splice l i 1 [v] else l

namespace Engine

def tok? (e : Engine) (i : Nat) : Option Value := e.tape[i]?

def err (code : String) (detail : String := "") : Except BoruError α := throw { code, detail }

/-- Out of step budget. -/
def outOfFuel : Except BoruError α := err "evaluation_limit" "step budget exhausted"

end Engine

/-- Rewrite a word so its re-dispatch reads the value stack only. -/
def forceStackWord (tape : List Value) (idx : Nat) : List Value :=
  match tape[idx]? with
  | some (.word w) => setAt tape idx (.word { name := w.name, argCount := w.argCount, forceStack := true })
  | _ => tape

/-- Lay collected forward arguments out for a stack-only re-dispatch: the
    `forwardArgs` cells nearest the word are reversed, so the first one
    collected ends on top — where the stack-reading matcher finds
    signature slot 0. -/
def rearrangeForForward (tape : List Value) (ptr stackArgs forwardArgs : Nat) : List Value :=
  let total := stackArgs + forwardArgs
  if total == 0 then tape
  else
    let idx := resolvedIndicesBefore tape ptr total
    if idx.length < total then tape
    else
      let fidx := idx.drop stackArgs
      let vals := (fidx.filterMap (tape[·]?)).reverse
      (fidx.zip vals).foldl (fun t (i, v) => setAt t i v) tape

/-- The matching close paren of the open at `openIdx`. -/
def findCloseAfter (tape : List Value) (openIdx : Nat) : Option Nat :=
  let rec go : List Value → Nat → Nat → Option Nat
    | [], _, _ => none
    | .openParen :: rest, i, depth => go rest (i + 1) (depth + 1)
    | .frameOpen _ :: rest, i, depth => go rest (i + 1) (depth + 1)
    | .reachOpen :: rest, i, depth => go rest (i + 1) (depth + 1)
    | .closeParen :: rest, i, depth => if depth == 0 then some i else go rest (i + 1) (depth - 1)
    | _ :: rest, i, depth => go rest (i + 1) depth
  go (tape.drop (openIdx + 1)) (openIdx + 1) 0

/-- THE OPERAND FORMS A MACRO IS APPLIED TO (core/go
    `scanMacroOperands`): the next `need` FORMS after its word, each ONE
    token as it is written — a word, a literal, a list, a map — and a
    paren GROUP folded into the one paren expression it is. The scan
    stops at a boundary: an end, a closing paren, a parked forward, a
    loop's mark or move, a frame's markers, a group that does not close.
    Fewer forms than the macro has parameters is its refusal. Answers
    the forms and the index of the last token taken. -/
def scanMacroOperands (tape : List Value) : Nat → Nat → Nat → List Value → Nat → Option (List Value × Nat)
  | _, _, 0, acc, last => some (acc, last)
  | 0, _, _, _, _ => none
  | fuel + 1, idx, need + 1, acc, _ =>
    match tape[idx]? with
    | none => none
    | some t =>
      if t.isOpenParen then
        match findCloseAfter tape idx with
        | some j =>
          let inner := (tape.take j).drop (idx + 1)
          scanMacroOperands tape fuel (j + 1) need (acc ++ [.parenExpr inner]) j
        | none => none
      else
        let boundary := t.isEnd || t.isCloseParen || t.isForward || t.isLoopToken
          || (match t with | .defCleanup _ _ _ | .returnCheck _ _ _ => true | _ => false)
        if boundary then none
        else scanMacroOperands tape fuel (idx + 1) need (acc ++ [t]) idx

/-- The nearest call-frame open before `i`. Frames collapse innermost
    first, so when a frame's cleanup marker is reached the nearest frame
    open is its own. -/
def frameOpenBefore (tape : List Value) : Nat → Option Nat
  | 0 => none
  | i + 1 =>
    match tape[i]? with
    | some (.frameOpen _) => some i
    | _ => frameOpenBefore tape i

/-- The nearest open paren before `i`. -/
def openBefore (tape : List Value) : Nat → Option Nat
  | 0 => none
  | i + 1 =>
    match tape[i]? with
    | some .openParen | some (.frameOpen _) | some .reachOpen => some i
    | _ => openBefore tape i

/-- Is a parked forward's NEXT slot a name-capturing (`/q`) one. -/
def pendingQuoteSlot (tape : List Value) (defs : Defs) (ptr : Nat) : Bool :=
  match pendingForwardIdx tape ptr with
  | some i =>
    match tape[i]? with
    | some (.forward f s) => f.collected < s.arity && s.isQuote f.collected
    | _ => false
  | none => false

/-- Is a parked forward's NEXT slot a FORM slot: the word about to be
    stepped is collected as it is written — not run, not replaced by what
    it is bound to, not turned into a name (core/go
    `hasPendingForwardFormArg`). -/
def pendingFormSlot (tape : List Value) (ptr : Nat) : Bool :=
  match pendingForwardIdx tape ptr with
  | some i =>
    match tape[i]? with
    | some (.forward f s) => f.collected < s.arity && (s.raw f.collected).form
    | _ => false
  | none => false

/-- Does the nearest parked forward capture a paren expression RAW. The
    question is asked of the forward's SIGNATURE, not of its next slot:
    a signature with a raw-paren or form slot anywhere takes a paren
    expression that arrives at the pointer as it stands (core/go
    `pendingForwardWantsRawParen`). The plan walk has already evaluated
    the paren expressions written at the signature's ordinary slots, so
    the two questions differ only for an overload whose raw slot another
    overload of the word kept raw. -/
def pendingWantsRawParen (tape : List Value) (ptr : Nat) : Bool :=
  match pendingForwardIdx tape ptr with
  | some i =>
    match tape[i]? with
    | some (.forward _ s) => s.wantsRawParen
    | _ => false
  | none => false

/-- Is a parked forward still short of its signature's arity — still
    collecting. -/
def pendingCollecting (tape : List Value) (defs : Defs) (ptr : Nat) : Bool :=
  match pendingForwardIdx tape ptr with
  | some i =>
    match tape[i]? with
    | some (.forward f s) => f.collected < s.arity
    | _ => false
  | none => false

/-- A token no forward scan walks past. -/
def scanBoundary : Value → Bool
  | .forward _ _ | .defCleanup _ _ _ | .returnCheck _ _ _ | .endMark | .closeParen
  | .mark _ | .move _ _ => true
  | _ => false

/-- Resolve a parked forward that will get no more forward arguments
    (`end`, a close paren, the end of the program, a value that does not
    fit): if some overload fires over the stack as it stands, re-dispatch
    the word stack-only. Failing that, when an OUTER collection is waiting
    for a value, the word and what it collected become one curry list for
    it; otherwise the word re-dispatches and fails on its own terms. -/
def curryOrStack (o : Oracle) (e : Engine) (funcIdx collected stackArgs : Nat) : Engine :=
  match e.tape[funcIdx]? with
  | some (.word w) =>
    let sigs? := e.defs.lookup? w.name
    -- the stack is read BEFORE the collected arguments are laid out
    let resolved := effectiveResolved e.tape funcIdx
    let tape :=
      match sigs? with
      | some sigs =>
        if hasForwardSigs sigs && stackArgs > 0 then rearrangeForForward e.tape funcIdx stackArgs collected
        else e.tape
      | none => e.tape
    let fires :=
      match sigs? with
      | some sigs => (matchStack o sigs resolved { name := w.name, forceStack := true }).isSome
      | none => false
    if fires then { e with tape := forceStackWord tape funcIdx, ptr := funcIdx }
    else
      let start := funcIdx - collected
      if (pendingForwardIdx tape start).isSome then
        let elems := Value.word { name := w.name } :: (tape.drop start).take collected
        { e with tape := splice tape start (collected + 1) [.list elems false], ptr := start }
      else { e with tape := forceStackWord tape funcIdx, ptr := funcIdx }
  | _ => { e with ptr := funcIdx }

/-- A function word beginning its own dispatch closes the nearest parked
    forward — if that word can already fire with exactly what it has
    claimed. Returns the committed state, or `none`. -/
def commitBarrierForward (o : Oracle) (e : Engine) : Option Engine :=
  match pendingForwardIdx e.tape e.ptr with
  | none => none
  | some fwdIdx =>
    match e.tape[fwdIdx]? with
    | some (.forward f _) =>
      let claimed := f.collected + f.stackArgs
      if claimed == 0 || f.funcIndex < claimed then none
      else match e.tape[f.funcIndex]? with
        | some (.word w) =>
          match e.defs.lookup? w.name with
          | none => none
          | some sigs =>
            let resolved := ((e.tape.drop (f.funcIndex - claimed)).take claimed).filter
              (fun v => !(v.isForward || v.isOpenParen))
            if resolved.isEmpty then none
            else match matchStack o sigs resolved { name := w.name, forceStack := true } with
              | some s =>
                if s.arity != resolved.length then none
                else
                  let tape := removeAt e.tape fwdIdx
                  let funcIdx := if fwdIdx < f.funcIndex then f.funcIndex - 1 else f.funcIndex
                  let tape := forceStackWord tape funcIdx
                  some { e with tape := rearrangeForForward tape funcIdx f.stackArgs f.collected, ptr := funcIdx }
              | none => none
        | _ => none
    | _ => none

/-- A word DEFINED IN BORU answers a failed plan itself (core/go
    `fnFallbackSig`): the function a name dispatches to carries a
    zero-argument fallback whenever one of its overloads has a body, the
    plan hands that back in place of "no match", and the call is refused
    there — so the STACK-ONLY RETRY a native word gets, and a function
    literal standing at the pointer gets, never runs for it. A forced
    arity (`/N`) rules the fallback out and the retry back in. NUR398
    records the difference as a defect of the kernel's. -/
def answersItself (sigs : List Sig) (w : WordInfo) : Bool :=
  w.argCount.isNone && sigs.any fun s =>
    match s.impl with
    | .boru (_ :: _) _ _ _ _ _ => true
    | _ => false

/-- ARITY WIDENING (core/go `fnValueWouldWiden`). A function VALUE whose
    collection has just completed is re-stepped reading the stack only —
    unless one of its WIDER overloads could take the token that follows
    it, in any position it may collect forward: then the call is planned
    again in full, and the arguments already collected fall to the stack
    side of the wider overload.

    What the next token would contribute decides. A group is an
    expression whose value is not known: it is taken to widen. A `/v`
    word is a function; a name bound to a value is that value; `true`,
    `false` and `none` are themselves; a literal is itself. A boundary, a
    function word and an unbound name prove nothing. -/
def wouldWiden (o : Oracle) (tape : List Value) (defs : Defs) (sigs : List Sig) (completed idx : Nat) : Bool :=
  let wider := sigs.filter fun s => s.arity > completed && s.barrier != 0
  let claims (probe : Value) : Bool :=
    wider.any fun s => (List.range (min s.barrier s.arity)).any fun slot => sigArgMatches o s slot probe
  if wider.isEmpty then false
  else match tape[idx]? with
    | none | some .endMark | some .closeParen | some (.forward _ _) | some (.dispatchMod _) => false
    | some .openParen | some (.frameOpen _) | some .reachOpen | some (.parenExpr _)
    | some (.reach _ _ _ _) | some (.interp _) | some (.xmlInterp _ _ _ _) => true
    | some (.word w) =>
      if w.forceVal then claims (.fn "" [] 0 false)
      else match defs.top? w.name with
        | some top => if top.isFn then false else claims top
        | none =>
          if w.name == "true" || w.name == "false" then claims (.bool (w.name == "true"))
          else if w.name == "none" then claims .none
          else false
    | some v => claims v

/-- WOULD A FUNCTION A REACH RESOLVED TO CLAIM THE TOKEN AFTER IT (core/go
    `ReachFnWouldClaimOn`): then the dot-read is a CALL HEAD — the value
    twin of a function word in a window — and not an operand of the word
    whose window it stands in. The function claims when one of its
    signatures collects forward and its FIRST slot takes what the next
    token would contribute, read as `wouldWiden` reads it: a group or a
    reach is taken to claim; a boundary, a function word and an unbound
    name prove nothing. -/
def reachWouldClaim (o : Oracle) (tape : List Value) (defs : Defs) (sigs : List Sig) (idx : Nat) : Bool :=
  let forward := sigs.filter fun s => s.arity > 0 && s.barrier != 0
  let claims (probe : Value) : Bool := forward.any fun s => sigArgMatches o s 0 probe
  if forward.isEmpty then false
  else match tape[idx]? with
    | none | some .endMark | some .closeParen | some (.forward _ _) | some (.dispatchMod _) => false
    | some .openParen | some (.frameOpen _) | some .reachOpen | some (.parenExpr _)
    | some (.reach _ _ _ _) | some (.interp _) | some (.xmlInterp _ _ _ _) => true
    | some (.word w) =>
      if w.forceVal then claims (.fn "" [] 0 false)
      else match defs.top? w.name with
        | some top => if top.isFn then false else claims top
        | none =>
          if w.name == "true" || w.name == "false" then claims (.bool (w.name == "true"))
          else if w.name == "none" then claims .none
          else false
    | some v => claims v

/-- THE USURP WRAPPER (core/go/core_ref.go `usurpOver`): a function whose
    every signature is one of the original's with its parameters REVERSED
    and every one of them collectable forward, so `f/u a b c` is `f c b a`.
    A parameter keeps its type, pattern and `/q`; a type-arg slot is the
    original's to enforce, on the re-dispatch. The wrapper's handler
    re-dispatches the original as it was bound. -/
def usurpOver (name : String) (sigs : List Sig) (origIdent ident : Nat) : Value :=
  let orig := Value.fn name sigs origIdent false
  let wrapped := sigs.map fun s =>
    -- the raw-capture modes are NOT reversed with the parameters: the
    -- wrapper drops the two no-evaluation modes — so it evaluates a list
    -- or map the original would have taken raw — and keeps the paren and
    -- form modes at the positions they had in the ORIGINAL, which are
    -- other parameters' positions now (NUR413, as the kernel has it)
    Sig.mk (s.params.reverse.zipIdx.map fun (p, i) =>
        let stale := ((s.params[i]?).map Param.raw).getD {}
        Param.mk p.name p.type p.pattern p.quote false p.optional
          { paren := stale.paren, form := stale.form })
      s.returns s.arity (.usurp orig s.barrier) false
  .fn name (wrapped.foldl (fun acc s => Defs.insertSig s acc) []) ident false

/-- THE TYPE A PREDICATE'S FUNCTION WAS INSTALLED AS (core/go
    `resolvePredicateRef`, the reverse lookup): the type binding whose
    content is this very function. A predicate function nothing installed
    as a type has none, and is a function like any other.

    And THE PREDICATE TYPE AN ATOM NAMES: the node the name is bound to as
    a type — its own, or one it is an alias of — where that is a
    predicate type. A name bound to any other type has none. -/
def Defs.predicateNode? (d : Defs) (v : Value) : Option Value :=
  match v with
  | .fn _ _ ident true =>
    d.findSome? fun (name, _) =>
      match (d.stack name).head? with
      | some (.typeBind (.named path (.fn n sg i true)) true) =>
        if i == ident then some (.named path (.fn n sg i true)) else none
      | _ => none
  | .atom name =>
    match d.typeNode? name with
    | some (.named path (.fn n sg i true)) => some (.named path (.fn n sg i true))
    | _ => none
  | _ => none

/-- IS A RESOLVED SHAPE THE ONE IT WAS (core/go `ExactEqual` over two type
    bodies, which is `valuesEqualDefault`, whose last arm compares the
    engine's own PRINT of the two payloads). The step replaces a shape
    only where resolving it changed it — and two unions are "the same"
    where their alternatives print alike, in order. Two functions of one
    name and the same parameter types print alike, so a union of them
    that resolution only RE-ORDERED is left as it was written (NUR449, as
    the kernel has it). -/
def keepIfSame (old new : Value) : Value :=
  let same : Bool :=
    old == new ||
      (match old, new with
       | .disjunct xs, .disjunct ys => xs.map debugValue == ys.map debugValue
       | .enumOf xs, .enumOf ys => xs.map debugValue == ys.map debugValue
       | _, _ => false)
  if same then old else new

/-- Resolve the type-name words inside an inert TYPE SHAPE — a typed
    container's child, a disjunct's alternatives — where the value is
    consumed or left as a result (ADR-012 rule 4). A quoted value stays
    opaque. A name a program bound to a type is resolved to that type's
    declared CONTENT, not to its node: `[: Foo ]`, where `Foo` is a union,
    is a list of the union's alternatives. -/
def resolveInert (d : Defs) : Value → Value
  | .typedList child elems => .typedList (keepIfSame child (resolveWordsDeepWith d.typeBody? child)) elems
  | .typedMap child entries => .typedMap (keepIfSame child (resolveWordsDeepWith d.typeBody? child)) entries
  | .disjunct alts => keepIfSame (.disjunct alts) (resolveWordsDeepWith d.typeBody? (.disjunct alts))
  | .enumOf alts => keepIfSame (.enumOf alts) (resolveWordsDeepWith d.typeBody? (.enumOf alts))
  | v => v

/-- A FRAME'S CLEANUP (core/go `stepDefCleanup`). What the body bound for
    itself goes first: every name is unbound down to the frame's entry
    snapshot — in a frame that took one. Then the args list and the
    baseline the frame was entered with, and last the frame's own names,
    newest first: ONE binding of each, whatever the body did to them. -/
def popNames (defs : Defs) (names : List String) (snapshot : Option (List (String × Nat))) : Defs :=
  let defs := match snapshot with
    | some snap => defs.truncateTo snap
    | none => defs
  (names.reverse.foldl Defs.pop defs).popArgs.popBaseline

/-- Close the call frames a discarded stretch of tape leaves open: each
    frame's cleanup marker still ahead in it unbinds what the frame bound,
    innermost first, as its own tail would have (core/go/fn_frame.go
    `unwindLiveFrames`). -/
def unwindFrames (defs : Defs) (ahead : List Value) : Defs :=
  ahead.foldl (fun d v => match v with | .defCleanup names _ snap => popNames d names snap | _ => d) defs

/-- RESOLVE A FLOW SIGNAL ON THIS TAPE (core/go/engine.go
    `handleLoopBreak`, `handleLoopContinue`). The loop that takes it is
    the NEAREST counted or conditional loop whose move stands ahead of the
    pointer, before `limit`, with its mark still on the tape. Whatever
    stands between — the rest of the round, a group, a call frame — is
    discarded, and the frames in it are closed.

    BREAK ends the loop: the values its COMPLETED rounds left stand where
    it stood, and the index is unbound. The round in progress leaves
    nothing — not even what it took from the stack beneath the loop.

    CONTINUE ends the round: what it left is dropped, and the pointer
    stands on the move, which starts the next round, or ends the loop, as
    it would have.

    `none` when no loop on this tape takes the signal: it stays raised
    for the run that holds this one. -/
def handleFlow (e : Engine) (limit : Nat) : Option Engine :=
  match e.defs.flow? with
  | none => none
  | some isBreak =>
    let markOf (to : Nat) (upto : Nat) : Option Nat :=
      (List.range upto).find? fun j => match e.tape[j]? with | some (.mark id) => id == to | _ => false
    -- an `if`'s move and a replay's are no loops: the signal passes them
    let taker := (List.range (min limit e.tape.length)).find? fun i =>
      i ≥ e.ptr && (match e.tape[i]? with
        | some (.move to (.counted ..)) | some (.move to (.cond ..)) => (markOf to i).isSome
        | _ => false)
    match taker with
    | none => none
    | some moveIdx =>
      match e.tape[moveIdx]? with
      | some (.move to loop) =>
        let markIdx := (markOf to moveIdx).getD 0
        let defs := (unwindFrames e.defs ((e.tape.drop e.ptr).take (moveIdx - e.ptr))).takeFlow
        if isBreak then
          let (defs, results) := match loop with
            | .counted index _ _ _ _ results depth => (defs.popTo index (depth - 1), results)
            | .cond _ _ results _ => (defs, results)
            | .branch _ _ | .replay _ => (defs, [])
          some { e with tape := splice e.tape markIdx (moveIdx - markIdx + 1) results,
                        ptr := markIdx, defs := defs }
        else
          some { e with tape := splice e.tape (markIdx + 1) (moveIdx - markIdx - 1) [],
                        ptr := markIdx + 1, defs := defs }
      | _ => none

/-! ## Closures

A function BUILT while a call frame is open captures the bindings that
frame made (core/go/fn_capture.go). -/

mutual
/-- The words a body names, in order (`WalkBodyWords`): through lists,
    paren expressions and map values; a quoted value is data, and a
    function value keeps its own words to itself. -/
def bodyWords : Value → List String
  | .word w => [w.name]
  | .list elems _ => bodyWordsList elems
  | .parenExpr items => bodyWordsList items
  | .map entries _ => bodyWordsEntries entries
  -- a SUGAR MARKER's parameter list and its arguments re-enter the body
  -- when the marker is lowered, so the words in them are the body's own
  | .sugar _ _ _ _ head _ items => bodyWordsOpt head ++ bodyWordsList items
  -- a REACH's receiver is code, and so is a computed key; a key written
  -- out is a field's name, not a reference
  | .reach recv _ keys _ => bodyWordsList recv ++ bodyWordsKeys keys
  -- a template's holes are code
  | .interp parts => bodyWordsKeys parts
  -- and an XML skeleton's: in its attributes, among its children, and
  -- in the skeletons nested in it
  | .xmlInterp _ attrs children _ => bodyWordsEntries attrs ++ bodyWordsKeys children ++ bodyWordsXml children
  | _ => []
def bodyWordsXml : List Value → List String
  | [] => []
  | .xmlInterp t a c i :: ks => bodyWords (.xmlInterp t a c i) ++ bodyWordsXml ks
  | _ :: ks => bodyWordsXml ks
def bodyWordsKeys : List Value → List String
  | [] => []
  | .parenExpr items :: ks => bodyWordsList items ++ bodyWordsKeys ks
  | _ :: ks => bodyWordsKeys ks
def bodyWordsList : List Value → List String
  | [] => []
  | v :: vs => bodyWords v ++ bodyWordsList vs
def bodyWordsEntries : List (String × Value) → List String
  | [] => []
  | (_, v) :: es => bodyWords v ++ bodyWordsEntries es
def bodyWordsOpt : Option Value → List String
  | none => []
  | some v => bodyWords v
end

mutual
/-- The KINDS of the sugar markers a body holds, where `bodyWords` looks
    for words — a marker's own parameter list and arguments included. -/
def bodySugars : Value → List String
  | .sugar kind _ _ _ head _ items => kind :: (bodySugarsOpt head ++ bodySugarsList items)
  | .list elems _ => bodySugarsList elems
  | .parenExpr items => bodySugarsList items
  | .map entries _ => bodySugarsEntries entries
  | .reach recv _ keys _ => bodySugarsList recv ++ bodySugarsKeys keys
  | .interp parts => bodySugarsKeys parts
  | .xmlInterp _ attrs children _ => bodySugarsEntries attrs ++ bodySugarsKeys children ++ bodySugarsXml children
  | _ => []
def bodySugarsXml : List Value → List String
  | [] => []
  | .xmlInterp t a c i :: ks => bodySugars (.xmlInterp t a c i) ++ bodySugarsXml ks
  | _ :: ks => bodySugarsXml ks
def bodySugarsKeys : List Value → List String
  | [] => []
  | .parenExpr items :: ks => bodySugarsList items ++ bodySugarsKeys ks
  | _ :: ks => bodySugarsKeys ks
def bodySugarsList : List Value → List String
  | [] => []
  | v :: vs => bodySugars v ++ bodySugarsList vs
def bodySugarsEntries : List (String × Value) → List String
  | [] => []
  | (_, v) :: es => bodySugars v ++ bodySugarsEntries es
def bodySugarsOpt : Option Value → List String
  | none => []
  | some v => bodySugars v
end

/-- A VALUE AS TEXT (core/go `ValToString`), which is how a template's
    hole writes what it left: a string is its text, an atom and a word
    their name, a number and a Boolean as they are written; anything
    else — a container, a function, a type, `none` — as the engine's own
    value print has it.

    The TYPE the value carries chooses: a value tagged with a newtype is
    written as its payload is only where the tag sits under the
    payload's own family — a newtype of `Integer` over 5 is `5`. Tagged
    with a type above it — a newtype of `Number`, of `Scalar`, of `Any`
    — it is no Integer to this rule, and is written as the engine prints
    a tagged value. -/
def valToString (v : Value) : String :=
  if !v.isConcrete then debugValue v
  else match v with
    | .tagged path inner =>
      (match inner.untag with
       | .str s => if conforms path TString then s else debugValue v
       | .int n => if conforms path TInteger then toString n else debugValue v
       | .bool b => if conforms path TBoolean then (if b then "true" else "false") else debugValue v
       | .atom n => if conforms path TAtom then n else debugValue v
       | .float f => if conforms path TFloat then f.canon else debugValue v
       | _ => debugValue v)
    | .str s => s
    | .atom n => n
    | .int n => toString n
    | .bool b => if b then "true" else "false"
    | .word w => w.name
    | v => debugValue v

/-- Add text to an element's children: joined to a text node that ends
    them, and nothing where it is empty. -/
def xmlAddText (kids : List Value) (s : String) : List Value :=
  if s.isEmpty then kids
  else match kids.reverse with
    | .str last :: before => (.str (last ++ s) :: before).reverse
    | _ => kids ++ [.str s]

/-- Add one value a hole left: an element is a child, anything else a
    text node of the value written as text. -/
def xmlAddOne (kids : List Value) (r : Value) : List Value :=
  match r with
  | .xml _ _ _ => kids ++ [r]
  | r => xmlAddText kids (valToString r)

/-- WHAT A REACH LOWERS TO (core/go `lowerReach`): its receiver's tokens,
    then for each segment the word `dot` — or `dotr`, the strict one —
    and the key. The names are the kernel's own; the words are the
    host's. The chain stands in a group of its own, whose open paren
    carries the reach's tag. -/
def lowerReach (recv : List Value) (strict : List Bool) (keys : List Value) : List Value :=
  let rec segs : List Bool → List Value → List Value
    | _, [] => []
    | st, k :: ks => .word { name := if st.headD false then "dotr" else "dot" } :: k :: segs st.tail ks
  .reachOpen :: recv ++ segs strict keys ++ [.closeParen]

/-- WHAT A SPLICE MARKER CONTRIBUTES (core/go `SpliceExpand`): a plain
    list gives its top-level elements — pending or quoted, it is only a
    carrier here — and any other value gives itself. Nothing is evaluated:
    what is spliced is stepped afterwards, where the marker stood. -/
def spliceExpand : Value → List Value
  | .list elems _ => elems
  | .quoted (.list elems _) => elems
  | v => [v]

/-- A DATA splice (core/go `spliceIsData`): what it contributes is plain
    values at the top level — no word, no paren expression, no reach, no
    template, no splice marker. It
    gives the same values wherever it stands, so a word bound to one may
    be read as the group `(w)`. A CODE-bearing splice is a macro that runs
    against the live stack, and is never grouped. -/
def spliceIsData (payload : Value) : Bool :=
  (spliceExpand payload).all fun v => match v with
    | .word _ | .parenExpr _ | .splice _ | .reach _ _ _ _ | .interp _ | .xmlInterp _ _ _ _ => false
    | _ => true

/-- Is `name` bound to a data splice. -/
def boundToDataSplice (d : Defs) (name : String) : Bool :=
  match d.top? name with
  | some (.splice payload) => spliceIsData payload
  | _ => false

/-- The words whose execution can bind a name in the current scope or
    construct an inner function (`frameStateWords`). -/
def frameStateWords : List String :=
  ["def", "undef", "fn", "afn", "do", "call", "eval", "var", "word", "module", "import", "export",
   "usurp", "behave"]

/-- A COMPUTING body (core/go `BodyEvalsResidual`): more than one token,
    or one paren expression. A body of one bare token is not one. -/
def bodyEvalsResidual (body : List Value) : Bool :=
  body.length > 1 || (match body with | [.parenExpr _] => true | _ => false)

/-- A name STANDS FOR a binding word when it is bound to that word's own
    function (core/go `fnValueIsBindingWord`): `def mydef def/v` makes
    `mydef` one. The function is known by the word's name, or — reached
    through another reference, under another name — by BEING the function
    a binding word is bound to: a host function of the same identity. -/
def standsForBindingWord (d : Defs) (name : String) : Bool :=
  match d.top? name with
  | some (.fn fname sigs ident _) =>
    frameStateWords.contains fname ||
    (!sigs.isEmpty && sigs.all (fun s => match s with | .mk _ _ _ (.native _) _ => true | _ => false) &&
      frameStateWords.any fun fw =>
        match d.top? fw with
        | some (.fn _ _ i _) => i == ident
        | _ => false)
  | _ => false

/-- A body NEEDS FRAME STATE when it names a binding word, or a name that
    stands for one in the bindings it is asked against. A body that names
    none is a LEAF: its frame is entered with no baseline and records no
    snapshot (`bodyNeedsFrameState`). -/
def bodyNeedsFrameState (d : Defs) (body : List Value) : Bool :=
  -- A SUGAR MARKER steps as the word its role is bound to — a `=>`
  -- marker IS the construction of a function — so it is judged by that
  -- word. A marker whose role is unbound builds nothing
  let sugarNeeds (toks : List Value) : Bool :=
    (bodySugarsList toks).any fun kind =>
      match Sugar.roleWord? d kind with
      | some (.word w) => frameStateWords.contains w.name
      | _ => false
  -- A body word can HIDE a binding word: a name bound to a splice marker
  -- splices its payload into THIS frame, so the payload's words are the
  -- body's too — through as many markers as it takes, each name once
  let rec go (fuel : Nat) (seen : List String) (names : List String) : Bool :=
    match fuel with
    | 0 => false
    | fuel + 1 =>
      match names with
      | [] => false
      | n :: rest =>
        if frameStateWords.contains n || standsForBindingWord d n then true
        else if seen.contains n then go fuel seen rest
        else match d.top? n with
          | some (.splice payload) =>
            sugarNeeds (spliceExpand payload)
              || go fuel (n :: seen) (bodyWordsList (spliceExpand payload) ++ rest)
          | _ => go fuel seen rest
  let names := bodyWordsList body
  sugarNeeds body || go (names.length + d.foldl (fun acc (_, vs) => acc + sizeList vs) 0 + 1) [] names

mutual
/-- The names a body binds for itself — `def NAME` at any depth outside a
    nested function (`CollectBodyLocalDefs`). They are the body's own
    locals, never captures. -/
def bodyLocals : List Value → List String
  | [] => []
  | .word w :: rest =>
    (match w.name, rest with
     | "def", .word n :: _ => [n.name]
     | _, _ => []) ++ bodyLocals rest
  | v :: rest => bodyLocalsIn v ++ bodyLocals rest
def bodyLocalsIn : Value → List String
  | .list elems _ => bodyLocals elems
  | .parenExpr items => bodyLocals items
  | _ => []
end

/-- THE CAPTURE RULE (`ComputeCaptures`). A word of the body is captured,
    with the value it is bound to, when it is bound and its binding was
    made INSIDE the enclosing call frame — deeper than that frame's
    baseline. The function's own parameters and locals are not; a name
    bound at the top level is not (it is read when the body runs); and
    with no baseline — at the top level, or in a leaf frame — nothing is.
    Sorted by name. -/
def computeCaptures (d : Defs) (params : List String) (body : List Value) : List (String × Value) :=
  match d.topBaseline? with
  | none => []
  | some baseline =>
    let locals := bodyLocals body
    let names := (bodyWordsList body).eraseDups.filter fun n =>
      !n.isEmpty && !params.contains n && !locals.contains n
    let captured := names.filterMap fun n =>
      match d.top? n with
      | some v =>
        let base := match baseline.lookup n with
          | some (.int k) => k.toNat
          | _ => 0
        if d.depth n > base then some (n, v) else none
      | none => none
    captured.mergeSort (fun a b => a.1 ≤ b.1)

mutual

/-- Step until the pointer leaves the tape. -/
def steps (nat : Natives) : Nat → Engine → Except BoruError Engine
  | 0, _ => Engine.outOfFuel
  | fuel + 1, e =>
    if e.ptr ≥ e.tape.length then pure e
    else do
      let e ← stepToken nat fuel e
      -- a flow signal raised during the step: the nearest loop ahead on
      -- this tape takes it; with none, the run ends here with the signal
      -- still raised, for the run that holds this one
      if e.defs.flowing then
        match handleFlow e e.tape.length with
        | some e' => steps nat fuel e'
        | none => pure e
      else steps nat fuel e

/-- Step the token at the pointer: one step of the run's count
    (`Defs.chargeStep`, NUR529), whichever machine of the run steps it. -/
def stepToken (nat : Natives) : Nat → Engine → Except BoruError Engine
  | 0, _ => Engine.outOfFuel
  | fuel + 1, e =>
    match e.tok? e.ptr with
    | none => pure e
    | some tok =>
    match e.defs.chargeStep with
    | none => Engine.err "evaluation_limit" "evaluation exceeded the run's step limit"
    | some defs =>
    let e := { e with defs := defs }
    match tok with
    | (.word w) => stepWord nat fuel e w
    | (.forward _ _) => pure { e with ptr := e.ptr + 1 }
    -- an open paren is stepped PAST, and past the inert arguments a call
    -- frame's carries (core/go `stepPastOpenParen`)
    | .openParen | .reachOpen => pure { e with ptr := e.ptr + 1 }
    | (.frameOpen span) => pure { e with ptr := e.ptr + 1 + span }
    | .closeParen => stepCloseParen nat fuel e
    | .endMark => stepEnd nat fuel e
    -- AN INTERPOLATED STRING is evaluated where it stands (core/go
    -- `stepToken`): the String takes its place and is stepped as the
    -- value it is, so a waiting word may collect it
    | (.interp parts) => do
      let (text, defs) ← evalInterp nat fuel e.defs parts ""
      pure { e with tape := setAt e.tape e.ptr (.str text), defs := defs }
    -- AN INTERPOLATED XML LITERAL the same (core/go `EvalXmlInterp`): the
    -- element it builds takes its place, and is stepped as the value it is
    | (.xmlInterp tag attrs children _) => do
      let (elem, defs) ← evalXml nat fuel e.defs tag attrs children
      pure { e with tape := setAt e.tape e.ptr elem, defs := defs }
    | (.returnCheck _ _ _) => pure { e with ptr := e.ptr + 1 }
    | (.mark _) => pure { e with ptr := e.ptr + 1 }
    | (.move to loop) => stepMove nat fuel e to loop
    | (.defCleanup names evalResidual snap) => do
      -- the frame's cleanup runs ONCE: stepped, the marker is spent and
      -- leaves the tape, so the frame's close finds nothing to run again
      -- (run twice, it unbound an outer binding a parameter had shadowed)
      let e ← if evalResidual then evalFrameResidual nat fuel e e.ptr else pure e
      -- a signal a residual literal let out: the frame is still open, and
      -- the resolution closes it — the marker is left unspent for that
      if e.defs.flowing then pure e
      else pure { e with defs := popNames e.defs names snap, tape := removeAt e.tape e.ptr }
    | _ => stepLiteral nat fuel e

/-- Step a word: a bound value substitutes; a function word dispatches. -/
def stepWord (nat : Natives) : Nat → Engine → WordInfo → Except BoruError Engine
  | 0, _, _ => Engine.outOfFuel
  | fuel + 1, e, w =>
    if w.forceUsurp then
      -- `/u`: the bound FUNCTION with its argument order reversed. Only a
      -- function has a signature to reverse; the arity and `s`/`f`
      -- modifiers written beside `u` are not read.
      match e.defs.top? w.name with
      | none => Engine.err "undefined_word" w.name
      | some top =>
        if !top.isFn then Engine.err "illegal_ref" ("/u requires a function word: " ++ w.name)
        else
          -- the function as it is bound, and a wrapper that is a new
          -- function every time one is made
          let (origIdent, defs) := e.defs.refIdent w.name
          let (ident, defs) := defs.freshIdent
          let wrapper := usurpOver w.name ((e.defs.lookup? w.name).getD []) origIdent ident
          let e := { e with defs := defs }
          if w.forceVal then
            -- `/uv`: the wrapper as a value, placed and stepped over. It
            -- is NOT delivered to a word that is collecting, as a `/v`
            -- value is — as the kernel has it, not as it should be (NUR390)
            pure { e with tape := setAt e.tape e.ptr wrapper, ptr := e.ptr + 1 }
          else
            -- `/u` alone is a call: a statement boundary, as a bare
            -- function word is, and then the wrapper dispatched where
            -- it stands as any function value is
            match commitBarrierForward (oracleAt nat fuel e.defs) e with
            | some e' => pure e'
            | none =>
              if !w.name.startsWith "__" && (pendingForwardIdx e.tape e.ptr).isSome then
                Engine.err "signature_error" ("stranded forward before " ++ w.name)
              else stepLiteral nat fuel { e with tape := setAt e.tape e.ptr wrapper }
    else
    if w.forceVal then
      -- `/v`: the bound VALUE, never a call. A function binding yields
      -- the function the name dispatches to, as a value; it is collected
      -- by a waiting word like any literal, and otherwise simply placed.
      match e.defs.top? w.name with
      | none => Engine.err "undefined_word" w.name
      | some top =>
        let (v, defs) :=
          if top.isFn then (match e.defs.lookup? w.name with
            | some sigs =>
              let (ident, defs) := e.defs.refIdent w.name
              (Value.fn w.name sigs ident top.isPredicateFn, defs)
            | none => (top, e.defs))
          else (top, e.defs)
        let e := { e with tape := setAt e.tape e.ptr v, defs := defs }
        let collecting := pendingCollecting e.tape e.defs e.ptr
        if collecting then stepLiteral nat fuel e else pure { e with ptr := e.ptr + 1 }
    else
    -- a parked forward that captures NAMES takes the word as it is written
    if pendingQuoteSlot e.tape e.defs e.ptr then stepLiteral nat fuel e
    -- and one whose next slot is a FORM slot takes the word itself
    else if pendingFormSlot e.tape e.ptr then stepLiteral nat fuel e
    else
      match e.defs.top? w.name with
      | some top =>
        if !top.isFn then
          -- `f w` IS `f (w)` for a word bound to a DATA splice that a word
          -- is waiting to collect: the word becomes the group `(w)`, so
          -- the payload's values arrive from a segment of their own — as
          -- many as there are. A BINDER is exempt: `def y w` rebinds the
          -- marker, and `y` is the splice under another name (the kernel
          -- knows the binder by its name, `def`: `bindsReferent`)
          let grouped := boundToDataSplice e.defs w.name &&
            (match pendingForwardIdx e.tape e.ptr with
             | some i => (match e.tape[i]? with
                | some (.forward f _) => f.funcName != "def"
                | _ => false)
             | none => false)
          if grouped then stepLiteral nat fuel { e with tape := setAt e.tape e.ptr (.parenExpr [.word w]) }
          else stepLiteral nat fuel { e with tape := setAt e.tape e.ptr top }
        else dispatchWord nat fuel e w
      | none => dispatchWord nat fuel e w

def dispatchWord (nat : Natives) : Nat → Engine → WordInfo → Except BoruError Engine
  | 0, _, _ => Engine.outOfFuel
  | fuel + 1, e, w =>
    match e.defs.lookup? w.name with
    | none =>
      -- the word literals, then a builtin type name, else an error
      if w.name == "true" then pure { e with tape := setAt e.tape e.ptr (.bool true) }
      else if w.name == "false" then pure { e with tape := setAt e.tape e.ptr (.bool false) }
      else if w.name == "none" then pure { e with tape := setAt e.tape e.ptr .none }
      else if w.name == "null" then pure { e with tape := setAt e.tape e.ptr (.atom "null") }
      else match resolveTypeName? w.name with
        | some t => stepLiteral nat fuel { e with tape := setAt e.tape e.ptr (.typeLit t) }
        | none => Engine.err "undefined_word" w.name
    | some sigs =>
      -- THE STRICT FORWARD BARRIER: another function word closes a parked
      -- collection, which must commit with what it holds or is stranded
      match commitBarrierForward (oracleAt nat fuel e.defs) e with
      | some e' => pure e'
      | none =>
        if !w.name.startsWith "__" && (pendingForwardIdx e.tape e.ptr).isSome then
          Engine.err "signature_error" ("stranded forward before " ++ w.name)
        else
        -- A MACRO WORD IS APPLIED TO THE FORMS WRITTEN AFTER IT (core/go
        -- `execMacro`) — before any group is evaluated or any operand
        -- collected, so they arrive as code. The call and its operands
        -- are replaced by ONE splice marker holding the expansion, left
        -- at the pointer: the next step splices the code in where the
        -- call stood and steps it. The same call, anywhere, is expanded
        -- once.
        match Macro.applied? e.defs w.name with
        | some (params, body, captured) =>
          match scanMacroOperands e.tape (e.tape.length + 1) (e.ptr + 1) params.length [] e.ptr with
          | none =>
            Engine.err "macro_error" ("macro " ++ w.name ++ " expects " ++ toString params.length ++ " operand(s)")
          | some (operands, last) => do
            let key := Macro.memoKey w.name operands
            let (expanded, defs) ← match Macro.cached? e.defs key with
              | some toks => pure (toks, e.defs)
              | none => do
                -- (a macro's body, and an escape in its template, run as a
                -- run of their own: over a context layer of their own —
                -- core/go `expandMacroWith`, `resolveTemplateEscape`,
                -- `New(r).Run`)
                let (toks, d) ← Macro.expand (fun toks d => do
                  let (r, d) ← runProgram nat fuel (Store.push d) toks 0
                  pure (r, Store.pop d))
                  params body captured operands e.defs
                pure (toks, Macro.remember d key toks)
            pure { e with tape := splice e.tape e.ptr (last + 1 - e.ptr) [.splice (.list expanded false)], defs := defs }
        | none => do
          -- phase 1: the plan walk pre-evaluates the groups this call collects
          let e ←
            if (hasForwardSigs sigs && !w.forceStack) || w.forceForward then
              collectForward nat fuel e sigs w
            else pure e
          -- a signal a group let out: the word is abandoned where it stands
          if e.defs.flowing then pure e else
          -- the plan — after the pending operands its patterns must judge
          -- have been evaluated, where they stand
          let (e, plan) ← planEvaluating nat fuel e sigs w
            (hasForwardSigs sigs && !w.forceStack && !answersItself sigs w)
          -- a signal an operand let out: the word is abandoned where it stands
          if e.defs.flowing then pure e else
          match plan with
          | none =>
            if e.voidGroups.contains w.name then
              -- the word named `def` has the error under its own code
              -- (core/go `voidArgErrorFor`: the kernel knows that one name)
              Engine.err (if w.name == "def" then "def_error" else "no_value_error")
                ("argument expression produced no value for " ++ w.name)
            else Engine.err "signature_error" ("no matching signature for " ++ w.name)
          | some p =>
            let fwdCount := (p.positions.filter (· > e.ptr)).length
            let stkCount := p.positions.length - fwdCount
            if fwdCount > 0 then
              -- park: the forward arguments are stepped, then collected
              match sigs[p.sigIdx]? with
              | some s =>
                let fwd : ForwardInfo :=
                  { funcName := w.name, expected := fwdCount, stackArgs := stkCount, funcIndex := e.ptr }
                pure { e with tape := insertAt e.tape (e.ptr + 1) (.forward fwd s), ptr := e.ptr + 2 }
              | none => Engine.err "internal_error" "plan names no signature"
            else
              match sigs[p.sigIdx]? with
              | some s => execMatch nat fuel e w.name s p.positions
              | none => Engine.err "internal_error" "plan names no signature"

/-- THE PLAN OF A DISPATCH (core/go `matchForDispatch`). The signatures
    are matched as the plan-level matcher matches them — and a pending
    list or map that a candidate's pattern must judge is EVALUATED first,
    where it stands on the tape, as the call would evaluate it (NUR235): a
    pattern reads the value the callee receives, not the tokens it was
    written as. The evaluation happens once; every later candidate, and
    the call itself, see the value.

    With no match, a word that may is planned again reading the stack
    only (`retry`), over the tape as the first attempt left it.

    An error the evaluation raises is the dispatch's. A flow signal it
    lets out abandons the dispatch: the state comes back with the signal
    raised and no plan. -/
def planEvaluating (nat : Natives) :
    Nat → Engine → List Sig → WordInfo → Bool → Except BoruError (Engine × Option Plan)
  | 0, _, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, sigs, w, retry => do
    let e ← settleOperands nat fuel e sigs w
    if e.defs.flowing then pure (e, none) else
    let inside := (pendingForwardIdx e.tape e.ptr).isSome
    match planMatch (oracleAt nat fuel e.defs) e.tape e.defs sigs w (effectiveResolved e.tape e.ptr) e.ptr inside with
    | some p => pure (e, some p)
    | none =>
      if !retry then pure (e, none)
      else do
        let ws := { w with forceStack := true }
        let e ← settleOperands nat fuel e sigs ws
        if e.defs.flowing then pure (e, none) else
        pure (e, planMatch (oracleAt nat fuel e.defs) e.tape e.defs sigs ws (effectiveResolved e.tape e.ptr) e.ptr inside)

/-- Evaluate, one at a time and in the order the matcher meets them, the
    pending operands a candidate's pattern must wait for. Each is replaced
    on the tape by its value, which is no longer pending — so the walk
    ends. -/
def settleOperands (nat : Natives) : Nat → Engine → List Sig → WordInfo → Except BoruError Engine
  | 0, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, sigs, w =>
    let inside := (pendingForwardIdx e.tape e.ptr).isSome
    match planNeed (oracleAt nat fuel e.defs) e.tape e.defs sigs w (effectiveResolved e.tape e.ptr) e.ptr inside with
    | none => pure e
    | some (idx, val) => do
      let (v, defs) ← autoEval nat fuel e.defs val
      if defs.flowing then pure { e with defs := defs }
      else settleOperands nat fuel { e with tape := setAt e.tape idx v, defs := defs } sigs w

/-- The phase-1 plan walk (core/go/collect_kernel.go `CollectForward`):
    over the union of the viable overloads' barriers, evaluate each paren
    group a still-viable overload would collect, pruning overloads a
    concrete forward value rules out. A function word, a boundary token,
    or a position no viable overload consumes stops the walk. -/
def collectForward (nat : Natives) : Nat → Engine → List Sig → WordInfo → Except BoruError Engine
  | 0, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, sigs, w =>
    let viable := sigs.filterMap fun s =>
      let b := s.forwardLimit w
      if b > 0 then some (s, b) else none
    collectWalk nat fuel (w.name == "def") e sigs viable 0 (e.ptr + 1)

def collectWalk (nat : Natives) :
    Nat → Bool → Engine → List Sig → List (Sig × Nat) → Nat → Nat → Except BoruError Engine
  | 0, _, _, _, _, _, _ => Engine.outOfFuel
  | fuel + 1, binder, e, sigs, viable, pos, scanIdx =>
    let maxBarrier := viable.foldl (fun m (_, b) => max m b) 0
    let consumes := viable.any (fun (_, b) => pos < b)
    let rawSlot (s : Sig) : Bool := s.isRawSlot pos
    -- does any overload capture THIS token structurally at this position
    -- (core/go `capturesForwardToken`): a keyword slot captures only its
    -- keyword, so a word that is not it keeps its ordinary treatment —
    -- the boundary a function word is, the group a data splice becomes
    let captures (tok : Value) : Bool := sigs.any (fun s => s.capturesToken pos tok)
    -- a paren expression is left as code when ANY overload of the word
    -- captures this position raw (core/go `rawParenForward`,
    -- `rawFormForward`): the walk does not know yet which one will run
    let keepsParen := sigs.any (fun s => s.keepsParen pos)
    let prunePatterns (v : Value) : List (Sig × Nat) :=
      viable.filter fun (s, b) =>
        !(pos < b && !rawSlot s && !s.isQuote pos && forwardPatternRejects (oracleAt nat fuel e.defs) s pos v)
    let pruneResolved (tok : Value) : List (Sig × Nat) :=
      match tok with
      | .word tw => (match e.defs.top? tw.name with | some top => prunePatterns top | none => viable)
      | v => prunePatterns v
    if pos ≥ maxBarrier then pure e
    else match e.tok? scanIdx with
      | none => pure e
      | some tok =>
        if scanBoundary tok then pure e
        else match tok with
          | .openParen | .frameOpen _ | .reachOpen =>
            if !consumes then pure e
            else do
              let e ← evalParenGroupAt nat fuel e scanIdx
              if e.defs.flowing then pure e else
              -- A FUNCTION A REACH RESOLVED TO, standing where the group
              -- stood: one that would claim the token after it is a CALL
              -- HEAD, and the walk stops as it does at a function word
              -- (core/go `IsReachCallHead`); one with nothing to claim is
              -- an operand — the reference it is — and its tag is spent
              -- A `/v` OR `/q` MARKER RIGHT AFTER THE GROUP qualifies the
              -- group's value and is never an argument of its own: it is
              -- taken off here, and the value is the reference — an
              -- operand, whatever it would claim
              let marked := match e.tok? (scanIdx + 1) with
                | some (.dispatchMod _) => true
                | _ => false
              let e := if marked then { e with tape := removeAt e.tape (scanIdx + 1) } else e
              -- the marker QUOTES what it qualifies: a container is
              -- handed on as data, held quoted; a function is delivered
              -- as the reference it is, as a `/v` word's is
              let e :=
                if marked then
                  (match e.tok? scanIdx with
                   -- a FUNCTION is held quoted and tagged where it stands
                   -- — the marker's word to the pointer, should no slot
                   -- take it: it is data there — and is delivered plain
                   -- to the slot that does (`execMatch`)
                   | some (.reached (.fn n sg i pr)) | some (.fn n sg i pr) =>
                     { e with tape := setAt e.tape scanIdx (.quoted (.reached (.fn n sg i pr))) }
                   | some (.reached inner) => { e with tape := setAt e.tape scanIdx inner }
                   | some (.list xs ev) => { e with tape := setAt e.tape scanIdx (.quoted (.list xs ev)) }
                   | some (.typedList c xs) => { e with tape := setAt e.tape scanIdx (.quoted (.typedList c xs)) }
                   | some (.table fs) => { e with tape := setAt e.tape scanIdx (.quoted (.table fs)) }
                   | some (.reach r st ks ev) => { e with tape := setAt e.tape scanIdx (.quoted (.reach r st ks ev)) }
                   | _ => e)
                else e
              let head := !marked && (match e.tok? scanIdx with
                | some (.reached (.fn _ fsigs _ _)) =>
                  reachWouldClaim (oracleAt nat fuel e.defs) e.tape e.defs fsigs (scanIdx + 1)
                | _ => false)
              if head then pure e else
              let e := match e.tok? scanIdx with
                | some (.reached inner) => { e with tape := setAt e.tape scanIdx inner }
                | _ => e
              let viable := match e.tok? scanIdx with
                | some res => (match res with
                    | .word tw => (match e.defs.top? tw.name with
                        | some top => viable.filter fun (s, b) =>
                            !(pos < b && !s.isRawSlot pos && !s.isQuote pos && forwardPatternRejects (oracleAt nat fuel e.defs) s pos top)
                        | none => viable)
                    | v => viable.filter fun (s, b) =>
                        !(pos < b && !s.isRawSlot pos && !s.isQuote pos && forwardPatternRejects (oracleAt nat fuel e.defs) s pos v))
                | none => viable
              collectWalk nat fuel binder e sigs viable (pos + 1) (scanIdx + 1)
          | .sugar kind _ _ _ _ _ _ =>
            -- A SUGAR MARKER in the window is lowered HERE, once for the
            -- dispatch, and read again as the tokens it became (core/go
            -- `expandScanSugar`) — but only where a still-viable overload
            -- collects: the lowering outlives this dispatch, and a marker
            -- no overload reaches is the next word's to lower. A
            -- generic's marker lowers to its HEAD when a viable overload
            -- captures a name at this position, and then a head that
            -- cannot be written is the program's error, raised now; any
            -- other failure leaves the marker where it is, a boundary
            if !consumes then pure e
            else
              let headForm := kind == "angle" && viable.any (fun (s, _) => s.isQuote pos)
              match Sugar.expansion e.defs headForm tok with
              | .ok toks =>
                collectWalk nat fuel binder { e with tape := splice e.tape scanIdx 1 toks } sigs viable pos scanIdx
              | .error err => if headForm then throw err else pure e
          | .interp parts =>
            -- AN INTERPOLATED STRING in the window is an expression, not a
            -- value: its type is known only once it is evaluated. Where a
            -- still-viable overload collects at this position it is
            -- evaluated in place, and the String is read as any value is
            if !consumes then pure e
            else do
              let (text, defs) ← evalInterp nat fuel e.defs parts ""
              let e := { e with tape := setAt e.tape scanIdx (.str text), defs := defs }
              if defs.flowing then pure e
              else collectWalk nat fuel binder e sigs viable pos scanIdx
          | .xmlInterp tag attrs children _ =>
            -- AN INTERPOLATED XML LITERAL in the window the same: where
            -- an overload still in play collects here it is built in
            -- place, and the element is read as any value is
            if !consumes then pure e
            else do
              let (elem, defs) ← evalXml nat fuel e.defs tag attrs children
              let e := { e with tape := setAt e.tape scanIdx elem, defs := defs }
              if defs.flowing then pure e
              else collectWalk nat fuel binder e sigs viable pos scanIdx
          | .reach recv strict keys true =>
            -- A REACH in the window is a navigation that yields one
            -- value, not a boundary: it is lowered to its group and
            -- read again, to be evaluated as a group is — unless an
            -- overload captures this position raw, for which it stays
            -- as written
            if keepsParen then collectWalk nat fuel binder e sigs viable (pos + 1) (scanIdx + 1)
            else
            collectWalk nat fuel binder
              { e with tape := splice e.tape scanIdx 1 (lowerReach recv strict keys) } sigs viable pos scanIdx
          | .parenExpr items =>
            -- at a raw-capture position it stays code, for the overload
            -- that captures it
            if keepsParen then collectWalk nat fuel binder e sigs viable (pos + 1) (scanIdx + 1)
            else
            -- a paren expression becomes its marker span and is re-read
            collectWalk nat fuel binder
              { e with tape := splice e.tape scanIdx 1 (.openParen :: items ++ [.closeParen]) }
              sigs viable pos scanIdx
          | .word tw =>
            -- `f w` IS `f (w)` for a word bound to a DATA splice: at a
            -- position a still-viable overload collects, and no overload
            -- captures structurally, the word is rewritten to the group
            -- and read again — so the group is evaluated here, and what
            -- it leaves fills as many slots as it has values. A binder's
            -- operand is exempt (`def y w` rebinds the marker)
            if consumes && !binder && !captures tok && boundToDataSplice e.defs tw.name then
              collectWalk nat fuel binder
                { e with tape := setAt e.tape scanIdx (.parenExpr [tok]) } sigs viable pos scanIdx
            else
            if !captures tok && e.defs.looksUpAsFn tw.name && !tw.forceVal then pure e
            else collectWalk nat fuel binder e sigs (pruneResolved tok) (pos + 1) (scanIdx + 1)
          | v =>
            let viable :=
              if v.isConcrete then
                viable.filter fun (s, b) =>
                  !(pos < b && !rawSlot s
                    && ((s.ptype pos != TAny && !sigArgMatches (oracleAt nat fuel e.defs) s pos v) || forwardPatternRejects (oracleAt nat fuel e.defs) s pos v))
              else viable
            collectWalk nat fuel binder e sigs viable (pos + 1) (scanIdx + 1)

/-- Collapse, in place, the paren group opening at `scanIdx` — a group in
    another word's forward window. The pointer is restored afterwards: the
    group's results are left as resolved cells for that word's match. An
    unmatched open is not an error here; the walk simply runs out. -/
def evalParenGroupAt (nat : Natives) : Nat → Engine → Nat → Except BoruError Engine
  | 0, _, _ => Engine.outOfFuel
  | fuel + 1, e, scanIdx => do
    let saved := e.ptr
    let e ← groupLoop nat fuel { e with ptr := scanIdx + 1 } scanIdx 1
    pure { e with ptr := saved }

/-- The group opened at `scanIdx` ends at its own close — or, when it has
    none, where the structure around it ends: the tape, the close of the
    sealed region it stands in, or the cleanup marker of the call frame it
    stands in. In those three cases the open is UNMATCHED and is left as
    it is: a scan boundary. The enclosing structure's own close is never
    taken for the group's. -/
def groupLoop (nat : Natives) : Nat → Engine → Nat → Nat → Except BoruError Engine
  | 0, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, scanIdx, depth =>
    if depth == 0 then pure e
    else match e.tok? e.ptr with
      | none => pure e
      | some .openParen | some .reachOpen => groupLoop nat fuel { e with ptr := e.ptr + 1 } scanIdx (depth + 1)
      | some (.frameOpen span) => groupLoop nat fuel { e with ptr := e.ptr + 1 + span } scanIdx (depth + 1)
      | some .closeParen =>
        if e.sealed && e.ptr + 1 == e.tape.length then pure e
        else do
          let e ← stepCloseParen nat fuel e
          groupFlow nat fuel e scanIdx (depth - 1)
      | some (.defCleanup _ _ _) =>
        if (frameOpenBefore e.tape e.ptr).any (· < scanIdx) then pure e
        else do
          let e ← stepToken nat fuel e
          groupFlow nat fuel e scanIdx depth
      | some _ => do
        let e ← stepToken nat fuel e
        groupFlow nat fuel e scanIdx depth

/-- After a step inside the group: carry on — unless the step raised a
    FLOW SIGNAL. A loop the group itself holds is the nearest one and takes
    it, and the group goes on from where that leaves the tape. Otherwise a
    paren is no loop boundary: the group is abandoned WHOLE — the frames
    its run opened are closed, its tokens leave the tape — and the signal
    stays raised for the run that holds the word collecting it. -/
def groupFlow (nat : Natives) : Nat → Engine → Nat → Nat → Except BoruError Engine
  | 0, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, scanIdx, depth =>
    if !e.defs.flowing then groupLoop nat fuel e scanIdx depth
    else
      let groupEnd := (findCloseAfter e.tape scanIdx).getD e.tape.length
      match handleFlow e groupEnd with
      | some e' =>
        -- the resolution rewrote the group's tokens: read the depth back
        let inside := (e'.tape.drop scanIdx).take (e'.ptr - scanIdx)
        let depth := (inside.filter Value.isOpenParen).length - (inside.filter Value.isCloseParen).length
        groupLoop nat fuel e' scanIdx depth
      | none =>
        let defs := unwindFrames e.defs ((e.tape.drop e.ptr).take (groupEnd - e.ptr))
        pure { e with tape := splice e.tape scanIdx (groupEnd + 1 - scanIdx) [], defs := defs }

/-- Step a value that is not a word: it is collected by the nearest
    parked forward if it fits that forward's next slot, and closes the
    collection if it does not; with nothing parked it is simply resolved. -/
def stepLiteral (nat : Natives) : Nat → Engine → Except BoruError Engine
  | 0, _ => Engine.outOfFuel
  | fuel + 1, e =>
    let valIdx := e.ptr
    match e.tok? valIdx with
    | none => pure e
    | some (.reached inner) =>
      -- THE REACH TAG is spent by the step that meets it (core/go
      -- `execFnDefLiteral`): the value is stepped again as itself
      pure { e with tape := setAt e.tape valIdx inner }
    | some (.applied inner) =>
      -- THE APPLICATION MARK is spent by the step that meets it (core/go
      -- `takeAppliedMark`), whatever follows: on a function with nothing
      -- waiting for it, it is the request to call; anywhere else the
      -- value is stepped again as itself
      let e := { e with tape := setAt e.tape valIdx inner }
      match inner, pendingForwardIdx e.tape e.ptr with
      | .fn name sigs _ _, none =>
        match e.tok? (valIdx + 1) with
        | some (.dispatchMod _) =>
          pure { e with tape := removeAt e.tape (valIdx + 1), ptr := valIdx + 1, sealAt := none }
        | _ => dispatchFnValue nat fuel e name sigs true
      | _, _ => pure e
    | some val =>
      -- a paren expression becomes its marker span and is re-stepped —
      -- unless a parked forward that captures parens raw is waiting: then
      -- it is a value like any other, and is collected as it stands
      -- A SUGAR MARKER is lowered where it stands, as a paren expression
      -- is opened (core/go `stepSugar`): the word its role is bound to
      -- takes its place and is stepped from there. A generic's marker
      -- lowers to its HEAD when a parked word is waiting to capture a
      -- name, and to its use anywhere else. A marker that is data — one
      -- held quoted, or one arriving at a word that captures raw — is a
      -- value like any other
      -- A REACH the parser wrote is lowered the same way, to the group
      -- of its `dot` chain (core/go `stepToken`, `stepLiteral`): one that
      -- is inert, or held quoted, is data
      let expands := match val with
        | .parenExpr _ | .sugar _ _ _ _ _ _ _ | .reach _ _ _ true => !pendingWantsRawParen e.tape e.ptr
        | _ => false
      if expands then
        match val with
        | .parenExpr items =>
          pure { e with tape := splice e.tape valIdx 1 (.openParen :: items ++ [.closeParen]) }
        | .sugar kind _ _ _ _ _ _ =>
          let headForm := kind == "angle" && pendingQuoteSlot e.tape e.defs e.ptr
          match Sugar.expansion e.defs headForm val with
          | .ok toks =>
            let tape := splice e.tape valIdx 1 toks
            -- A MODIFIER'S OPERAND (core/go `placeModifierOperand`): a
            -- reach written right after `/u`, `/s`, `/f` or `/N` is put
            -- in a group of its own, so the word the modifier became
            -- reads it as the one value it is — a function it resolves
            -- to is placed there, not called
            let at_ := valIdx + toks.length
            let modifier := kind == "usurp" || kind == "stack-args" || kind == "forward-args" || kind == "force-arity"
            let tape := match modifier, tape[at_]? with
              | true, some (.reach recv strict keys true) => setAt tape at_ (.parenExpr [.reach recv strict keys true])
              | _, _ => tape
            pure { e with tape := tape }
          | .error err => throw err
        | .reach recv strict keys _ =>
          pure { e with tape := splice e.tape valIdx 1 (lowerReach recv strict keys) }
        | _ => pure e
      else
      match pendingForwardIdx e.tape e.ptr with
      | none =>
        match val with
        -- A SPLICE MARKER with nothing waiting for it FIRES: its payload
        -- takes its place, unevaluated, and is stepped from there against
        -- the live stack. (With a word waiting it is a value like any
        -- other, collected below if the slot takes it.)
        | .splice payload => pure { e with tape := splice e.tape valIdx 1 (spliceExpand payload) }
        | .dispatchMod _ => pure { e with tape := removeAt e.tape valIdx }
        | .fn name sigs _ _ =>
          -- ALONE INSIDE A REACH'S GROUP A FUNCTION IS NOT CALLED (core/go
          -- `execFnDefLiteral`): the group's job is to produce the value,
          -- and the call belongs to whatever encloses it — where its
          -- arguments are. It is stepped past, and the collapse of the
          -- group re-steps it there. The exception is a function that
          -- takes NO argument in any signature: the dot-read of one is a
          -- PROPERTY, called where it stands — unless a `/v` or `/q`
          -- marker after the group says the read is of the function
          let aloneInReach := valIdx > 0 && (e.tok? (valIdx - 1)) == some .reachOpen
            && (e.tok? (valIdx + 1)) == some .closeParen
          let zeroOnly := !sigs.isEmpty && sigs.all (fun s => s.arity == 0)
          let marked := match e.tok? (valIdx + 2) with
            | some (.dispatchMod _) => true
            | _ => false
          if aloneInReach && (!zeroOnly || marked) then pure { e with ptr := e.ptr + 1 } else
          -- a function value at the pointer is a CALL, unless a `/v` or
          -- `/q` marker right after it says it is data
          match e.tok? (valIdx + 1) with
          | some (.dispatchMod _) =>
            pure { e with tape := removeAt e.tape (valIdx + 1), ptr := valIdx + 1, sealAt := none }
          | _ => dispatchFnValue nat fuel e name sigs false
        | _ => pure { e with ptr := e.ptr + 1 }
      | some fwdIdx =>
        match e.tok? fwdIdx with
        | some (.forward f s) =>
            let next := f.collected
            let fits := sigArgMatches (oracleAt nat fuel e.defs) s next val
            -- a `/q` Atom slot takes a written word as its name
            let (val, fits) :=
              match val with
              | .word vw =>
                if !fits && s.isQuote next && conforms TAtom (s.ptype next) then (Value.atom vw.name, true)
                else (val, fits)
              | _ => (val, fits)
            if f.collected < f.expected && !fits then
              -- the value does not fit: the collection ends here. A
              -- function VALUE refused on its FIRST forward argument is
              -- sealed to the stack for its re-step, as a word is rewritten
              -- to `/s`: with nothing collected the tape is unchanged, and a
              -- full re-plan would be the same plan, refused again.
              let sealAt :=
                if f.collected == 0 then
                  (match e.tape[f.funcIndex]? with
                   | some (.fn _ _ _ _) => some f.funcIndex
                   | _ => e.sealAt)
                else e.sealAt
              let tape := removeAt e.tape fwdIdx
              let funcIdx := if fwdIdx < f.funcIndex then f.funcIndex - 1 else f.funcIndex
              pure (curryOrStack (oracleAt nat fuel e.defs) { e with tape := tape, sealAt := sealAt } funcIdx f.collected f.stackArgs)
            else
              -- collect: move the value to just before the waiting word
              let tape := removeAt e.tape valIdx
              let funcIdx := if valIdx < f.funcIndex then f.funcIndex - 1 else f.funcIndex
              let fwdIdx := if valIdx < fwdIdx then fwdIdx - 1 else fwdIdx
              let tape := insertAt tape funcIdx val
              let funcIdx := funcIdx + 1
              let fwdIdx := fwdIdx + 1
              let collected := f.collected + 1
              if collected ≥ f.expected then
                -- complete: drop the marker and re-dispatch stack-only
                let tape := removeAt tape fwdIdx
                let funcIdx := if fwdIdx < funcIdx then funcIdx - 1 else funcIdx
                -- a word is rewritten to `/s`; a function value is sealed,
                -- unless a wider overload could take what follows it
                let sealAt := match tape[funcIdx]? with
                  | some (.fn _ sigs _ _) =>
                    if wouldWiden (oracleAt nat fuel e.defs) tape e.defs sigs (collected + f.stackArgs) (funcIdx + 1) then none
                    else some funcIdx
                  | _ => none
                let tape := forceStackWord tape funcIdx
                pure { e with tape := rearrangeForForward tape funcIdx f.stackArgs collected,
                              ptr := funcIdx, sealAt := sealAt }
              else
                let f' := { f with collected := collected, funcIndex := funcIdx }
                pure { e with tape := setAt tape fwdIdx (.forward f' s), ptr := fwdIdx + 1 }
        | _ => Engine.err "internal_error" "pending forward index is not a forward"

/-- A function VALUE at the pointer dispatches as its word would: the
    plan walk, the plan, then a parked forward or an immediate run. With no
    match, a named function that has anything to be called on is an
    `uncalled_function` error; with nothing at all around it, it is data. -/
def dispatchFnValue (nat : Natives) :
    Nat → Engine → String → List Sig → Bool → Except BoruError Engine
  | 0, _, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, name, sigs, applied => do
    let sealed := e.sealAt == some e.ptr
    let e := { e with sealAt := none }
    -- A MACRO IS APPLIED TO CODE ONLY BY NAME. As a VALUE at the pointer
    -- it is a function of its parameters, its body run as a function's:
    -- one that was bound — the value of an installed macro — collects as
    -- any function value does; one that was never bound collects nothing
    -- (core/go `execFnDefLiteral`: "macro values … stay on the legacy
    -- path"), takes what the stack already holds, and is data where the
    -- stack offers nothing
    let unboundMacro := (Macro.macroSig? sigs).isSome && name.isEmpty
    let w : WordInfo := { name := name, forceStack := sealed || unboundMacro }
    let e ←
      if hasForwardSigs sigs && !w.forceStack then collectForward nat fuel e sigs w else pure e
    if e.defs.flowing then pure e else
    let (e, plan) ← planEvaluating nat fuel e sigs w (hasForwardSigs sigs && !w.forceStack)
    if e.defs.flowing then pure e else
    let resolved := effectiveResolved e.tape e.ptr
    match plan with
    | none =>
      -- what follows, up to a boundary, could have been its arguments
      let upcoming := ((e.tape.drop (e.ptr + 1)).filter (!·.isForward)).takeWhile
        (fun v => !(v.isCloseParen || v.isEnd || v.isLoopToken))
      -- an ANONYMOUS function is a value until something it can take
      -- stands beside it: unmatched, it is simply left where it is
      if !name.isEmpty && (!resolved.isEmpty || !upcoming.isEmpty) then
        Engine.err "uncalled_function" ("call to '" ++ name ++ "' matched no signature")
      else pure { e with ptr := e.ptr + 1 }
    | some p =>
      -- AN ANONYMOUS FUNCTION THAT TAKES NOTHING IS DATA WHERE IT STANDS
      -- (core/go `execFnDefLiteral`'s gate): a call of it would need
      -- nothing beside it, so standing anywhere would be a call — and the
      -- value could not be bound, stored or handed on. Only an
      -- APPLICATION that was asked for calls it: the mark `applied`
      -- carries. A function that is not anonymous is called (NUR417, as
      -- the kernel has it: the two differ by where they came from)
      let anonymous := sigs.any fun s => match s.impl with
        | .boru _ _ true _ _ _ => true
        | _ => false
      if anonymous && !applied && p.positions.isEmpty then pure { e with ptr := e.ptr + 1 } else
      let fwdCount := (p.positions.filter (· > e.ptr)).length
      let stkCount := p.positions.length - fwdCount
      if fwdCount > 0 then
        match sigs[p.sigIdx]? with
        | some s =>
          let fwd : ForwardInfo :=
            { funcName := name, expected := fwdCount, stackArgs := stkCount, funcIndex := e.ptr }
          pure { e with tape := insertAt e.tape (e.ptr + 1) (.forward fwd s), ptr := e.ptr + 2 }
        | none => Engine.err "internal_error" "plan names no signature"
      else
        match sigs[p.sigIdx]? with
        | some s => execMatch nat fuel e name s p.positions
        | none => Engine.err "internal_error" "plan names no signature"

/-- THE MOVE (core/go/engine.go `stepMove`, `stepMoveCont`,
    `stepMoveWhile`). A loop's round is `mark body… move` on the tape, with
    no paren around it: the body runs on the stack the loop's word stood
    on. Stepped, the move finds its mark — the nearest behind it — and
    takes what stands between them as the round's values.

    A COUNTED loop keeps them, advances the index, and while the index is
    short of its bound replays the body under a new mark, the index
    rebound; when it is not, the index is unbound and every round's values
    stand where the loop stood — and are stepped from there, as any
    word's results are.

    A CONDITIONAL loop alternates two regions. The condition region's LAST
    value decides: true, and the body region replaces it; false, and the
    loop's values replace it; no value at all is an error. The body
    region's values are kept, and the condition replaces it.

    Two moves are no loops. An `if`'s region is a condition: its last
    value picks the branch that takes the region's place. A plain move
    replays its mark's body once.

    A move whose mark is gone is dropped where it stands. -/
def stepMove (nat : Natives) : Nat → Engine → Nat → Loop → Except BoruError Engine
  | 0, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, to, loop =>
    let moveIdx := e.ptr
    let isMark (i : Nat) : Bool := match e.tape[i]? with | some (.mark id) => id == to | _ => false
    match (List.range moveIdx).reverse.find? isMark with
    | none => pure { e with tape := removeAt e.tape moveIdx }
    | some markIdx =>
      let span := moveIdx - markIdx + 1
      let between := (e.tape.drop (markIdx + 1)).take (moveIdx - markIdx - 1)
      -- a round under a fresh mark, in the old round's place
      let replay (defs : Defs) (region : List Value) (next : Loop) : Engine :=
        let (id, defs) := defs.freshMark
        { e with tape := splice e.tape markIdx span (.mark id :: region ++ [.move id next]),
                 ptr := markIdx, defs := defs }
      -- the loop's values, in the loop's place, stepped from there
      let finish (defs : Defs) (results : List Value) : Engine :=
        { e with tape := splice e.tape markIdx span results, ptr := markIdx, defs := defs }
      match loop with
      | .counted index current stop step body results depth => do
        let (region, defs) ← collectRegion nat fuel e.defs between
        -- a signal a literal in the round let out is THIS loop's: the
        -- collection is undone and the pointer stays on the move, where
        -- the run finds the loop and breaks or continues it
        if defs.flowing then pure { e with defs := defs } else
        let results := results ++ region
        -- the index is an Integer: an advance past the range WRAPS, and
        -- the wrapped index is short of the bound again (NUR402, as the
        -- kernel has it)
        let current := wrapInt64 (current + step)
        if (step > 0 && current < stop) || (step < 0 && current > stop) then
          -- the round's own bindings of the index name end with it; then
          -- the index is rebound
          let defs := ((defs.popTo index depth).pop index).push index (.int current)
          pure (replay defs body (.counted index current stop step body results depth))
        else
          pure (finish (defs.popTo index (depth - 1)) results)
      | .cond test body results true => do
        let (region, defs) ← collectRegion nat fuel e.defs between
        if defs.flowing then pure { e with defs := defs } else
        pure (replay defs test (.cond test body (results ++ region) false))
      | .cond test body results false =>
        match between.getLast? with
        | none => Engine.err "runtime_error" "while: condition produced no value"
        | some v =>
          if coerceBoolean v then pure (replay e.defs body (.cond test body results true))
          else pure (finish e.defs results)
      -- the `if` continuation: the chosen branch takes the region's place
      -- — the condition's values with it — and is stepped from there
      | .branch thenBranch elseBranch =>
        match between.getLast? with
        | none => Engine.err "runtime_error" "if: condition produced no value"
        | some v => pure (finish e.defs (if coerceBoolean v then thenBranch else elseBranch))
      -- the plain move: the mark's body, once more, in the region's place
      | .replay body => pure (finish e.defs body)

/-- What a round left, as the loop keeps it: a pending container among
    the values is evaluated HERE, while the round's bindings are live —
    the round is the literal's frame — and everything else is kept as it
    stands. -/
def collectRegion (nat : Natives) :
    Nat → Defs → List Value → Except BoruError (List Value × Defs)
  | 0, _, _ => Engine.outOfFuel
  | _ + 1, defs, [] => pure ([], defs)
  | fuel + 1, defs, v :: vs => do
    let (v', defs) ← if v.isPendingContainer then autoEval nat fuel defs v else pure (v, defs)
    if defs.flowing then pure ([], defs) else do
    let (vs', defs) ← collectRegion nat fuel defs vs
    pure (v' :: vs', defs)

/-- `end` closes the nearest parked collection in its paren scope; with
    none parked it is simply dropped. -/
def stepEnd (nat : Natives) : Nat → Engine → Except BoruError Engine
  | 0, _ => Engine.outOfFuel
  | fuel + 1, e =>
    let e := { e with voidGroups := [] }
    let endIdx := e.ptr
    match pendingForwardIdx e.tape endIdx with
    | none => pure { e with tape := removeAt e.tape endIdx }
    | some fwdIdx =>
      match e.tok? fwdIdx with
      | some (.forward f _) =>
        let tape := removeAt (removeAt e.tape endIdx) fwdIdx
        let funcIdx := if fwdIdx < f.funcIndex then f.funcIndex - 1 else f.funcIndex
        pure (curryOrStack (oracleAt nat fuel e.defs) { e with tape := tape } funcIdx f.collected f.stackArgs)
      | _ => pure { e with tape := removeAt e.tape endIdx }

/-- A close paren collapses its group: collections still parked inside
    are resolved, a call frame's cleanup and return check run, both
    markers are removed, and the pointer returns to where the group
    opened — so the group's results are RE-STEPPED in the enclosing
    scope, where a waiting word may collect them. -/
def stepCloseParen (nat : Natives) : Nat → Engine → Except BoruError Engine
  | 0, _ => Engine.outOfFuel
  | fuel + 1, e =>
    let closeIdx := e.ptr
    if e.sealed && closeIdx + 1 == e.tape.length then do
      -- THE REGION'S OWN CLOSE — the last token of a sealed tape. It pairs
      -- with the region's own open (cell 0), whatever stands between: an
      -- unmatched `(` among the tokens does not take it. Collections still
      -- parked are resolved, the pair is removed, and the residual is NOT
      -- re-stepped.
      let e ← regionForwards nat fuel e
      if e.defs.flowing then pure e else
      let tape := removeAt (removeAt e.tape (e.tape.length - 1)) 0
      pure { e with tape := tape, ptr := tape.length, sealed := false }
    else
    match openBefore e.tape closeIdx with
    | none => Engine.err "syntax_error" "unmatched closing parenthesis"
    | some openIdx => do
      let e ← closeForwards nat fuel e openIdx
      if e.defs.flowing then pure e else
      match findCloseAfter e.tape openIdx with
      | none => Engine.err "syntax_error" "unmatched closing parenthesis"
      | some closeIdx =>
        if e.sealed && openIdx == 0 then
          -- a close that reaches the region's open without being the
          -- region's own: a stray `)`
          Engine.err "syntax_error" "unmatched closing parenthesis"
        else
        -- an EMPTY group: remember who stood before it
        let e :=
          if closeIdx == openIdx + 1 then
            let start := scopeStart e.tape openIdx
            let names := ((e.tape.take openIdx).drop start).reverse.filterMap fun v =>
              match v with
              | .word vw => some vw.name
              | .forward f _ => some f.funcName
              | _ => none
            { e with voidGroups := e.voidGroups ++ names }
          else e
        let e ← closeFrame nat fuel e openIdx closeIdx
        if e.defs.flowing then pure e else
        match findCloseAfter e.tape openIdx with
        | none => Engine.err "syntax_error" "unmatched closing parenthesis"
        | some closeIdx =>
          let tape := removeAt (removeAt e.tape closeIdx) openIdx
          -- THE PAREN RE-STEP RULE: a group that collapses to ONE value,
          -- a function, PLACES it — the pointer steps past, and it is
          -- not called on what stands outside the group
          -- A REACH'S GROUP is the one exclusion: its re-step IS the
          -- dispatch — an unmarked dot-access to a function is a call —
          -- and a NAMED function it resolved to carries the group's tag
          -- to that step (core/go `fnReturnPark`, `tagReachCollapsedFn`)
          let wasReach := (e.tape[openIdx]?) == some .reachOpen
          let one := closeIdx == openIdx + 2
          let tape :=
            if wasReach && one then
              (match tape[openIdx]? with
               | some (.fn name sigs ident pred) =>
                 if name.isEmpty then tape else setAt tape openIdx (.reached (.fn name sigs ident pred))
               | _ => tape)
            else tape
          let park :=
            if one && !wasReach then
              (match tape[openIdx]? with | some (.fn _ _ _ _) => 1 | _ => 0)
            else 0
          pure { e with tape := tape, ptr := openIdx + park }

/-- Resolve every collection still parked in a sealed region when its
    close is reached, stepping what each resolution leaves before it. -/
def regionForwards (nat : Natives) : Nat → Engine → Except BoruError Engine
  | 0, _ => Engine.outOfFuel
  | fuel + 1, e =>
    let last := e.tape.length - 1
    match (List.range last).find? (fun i => i > 0 && (e.tape[i]?).any Value.isForward) with
    | none => pure e
    | some i =>
      match e.tok? i with
      | some (.forward f _) => do
        let tape := removeAt e.tape i
        let funcIdx := if i < f.funcIndex then f.funcIndex - 1 else f.funcIndex
        let e := curryOrStack (oracleAt nat fuel e.defs) { e with tape := tape } funcIdx f.collected f.stackArgs
        let e ← regionSteps nat fuel e
        if e.defs.flowing then pure e else regionForwards nat fuel e
      | _ => pure e

/-- Step until the pointer reaches the region's close (the last token). -/
def regionSteps (nat : Natives) : Nat → Engine → Except BoruError Engine
  | 0, _ => Engine.outOfFuel
  | fuel + 1, e =>
    if e.ptr + 1 ≥ e.tape.length then pure e
    else match e.tok? e.ptr with
      | some .openParen | some .reachOpen => regionSteps nat fuel { e with ptr := e.ptr + 1 }
      | some (.frameOpen span) => regionSteps nat fuel { e with ptr := e.ptr + 1 + span }
      | _ => do
        let e ← stepToken nat fuel e
        if e.defs.flowing then pure e else regionSteps nat fuel e

/-- Resolve every collection still parked inside the group at `openIdx`,
    stepping what each resolution leaves before the close. -/
def closeForwards (nat : Natives) : Nat → Engine → Nat → Except BoruError Engine
  | 0, _, _ => Engine.outOfFuel
  | fuel + 1, e, openIdx =>
    match findCloseAfter e.tape openIdx with
    | none => Engine.err "syntax_error" "unmatched closing parenthesis"
    | some closeIdx =>
      let inside := (List.range closeIdx).find? fun i => i > openIdx && (e.tape[i]?).any Value.isForward
      match inside with
      | none => pure e
      | some i =>
        match e.tok? i with
        | some (.forward f _) => do
          let tape := removeAt e.tape i
          let funcIdx := if i < f.funcIndex then f.funcIndex - 1 else f.funcIndex
          let e := curryOrStack (oracleAt nat fuel e.defs) { e with tape := tape } funcIdx f.collected f.stackArgs
          let e ← stepsToClose nat fuel e openIdx
          if e.defs.flowing then pure e else closeForwards nat fuel e openIdx
        | _ => pure e

/-- Step until the pointer reaches the group's close paren. -/
def stepsToClose (nat : Natives) : Nat → Engine → Nat → Except BoruError Engine
  | 0, _, _ => Engine.outOfFuel
  | fuel + 1, e, openIdx =>
    match findCloseAfter e.tape openIdx with
    | none => Engine.err "syntax_error" "unmatched closing parenthesis"
    | some closeIdx =>
      if e.ptr ≥ closeIdx then pure e
      else match e.tok? e.ptr with
        | some .openParen | some .reachOpen => stepsToClose nat fuel { e with ptr := e.ptr + 1 } openIdx
        | some (.frameOpen span) => stepsToClose nat fuel { e with ptr := e.ptr + 1 + span } openIdx
        | _ => do
          let e ← stepToken nat fuel e
          if e.defs.flowing then pure e else stepsToClose nat fuel e openIdx

/-- A call frame closing: run its cleanup marker, then its return check
    over the group's residual. -/
def closeFrame (nat : Natives) : Nat → Engine → Nat → Nat → Except BoruError Engine
  | 0, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, openIdx, closeIdx =>
    let cleanupAt := (List.range closeIdx).find? fun i =>
      i > openIdx && (match e.tape[i]? with | some (.defCleanup _ _ _) => true | _ => false)
    match cleanupAt with
    | some i =>
      match e.tok? i with
      | some (.defCleanup names evalResidual snap) => do
        let e ← if evalResidual then evalFrameResidual nat fuel e i else pure e
        if e.defs.flowing then pure e else
        closeFrame nat fuel { e with defs := popNames e.defs names snap, tape := removeAt e.tape i } openIdx (closeIdx - 1)
      | _ => pure e
    | none =>
      let checkAt := (List.range closeIdx).find? fun i =>
        i > openIdx && (match e.tape[i]? with | some (.returnCheck _ _ _) => true | _ => false)
      match checkAt with
      | some i =>
        match e.tok? i with
        | some (.returnCheck returns unnamed patterns) =>
          let tape := removeAt e.tape i
          let results := (tape.drop (openIdx + 1)).take (closeIdx - 1 - (openIdx + 1))
          -- THE DECLARED RETURNS ARE THE TOP of what the frame left. Beneath
          -- them, up to as many values as the frame had unnamed arguments
          -- are let pass and DISCARDED, from the bottom — whatever they are
          -- (NUR404, as the kernel has it: a value the body computed goes
          -- the same way as an argument it left untouched)
          let extra := results.length - returns.length
          if results.length < returns.length || extra > unnamed then
            Engine.err "type_error" "return count"
          -- a return declared as a NAMED type asks the type whether the
          -- value is a member, as a slot of that type does
          else if !(((results.drop extra).zip returns).zipIdx.all fun ((v, t), k) =>
              match patterns[k]? with
              | some (some (.named path body)) => memberMatchO (oracleAt nat fuel e.defs) (.named path body) v
              | _ => v.is t) then
            Engine.err "type_error" "return type"
          -- a return declared as more than a type is checked against its
          -- pattern too: the type of a union is Any, and admits everything
          else if !((((results.drop extra).zip patterns).all fun (v, pat) =>
              match pat with
              | some (.named _ _) => true
              | some p => unifiesO (oracleAt nat fuel e.defs).unarmed p v
              | none => true)) then
            Engine.err "type_error" "return pattern"
          else pure { e with tape := splice tape (openIdx + 1) extra [] }
        | _ => pure e
      | none => pure e

/-- Evaluate the pending containers a frame leaves, while the frame's
    bindings are still live.

    ONLY those. A TYPE SHAPE the body leaves — a typed container, a union
    — is not a pending container: the names inside it are not resolved
    here. They are resolved where the shape is consumed, or at the end of
    the run — after the frame has unbound what it bound. So a function
    that returns `[: T ]`, with `T` a type its own body defined or a type
    parameter its call inferred, returns a list OF THE NAME: as the
    kernel has it, not as it should be (NUR489). -/
def evalFrameResidual (nat : Natives) : Nat → Engine → Nat → Except BoruError Engine
  | 0, _, _ => Engine.outOfFuel
  | fuel + 1, e, markerIdx =>
    let lo := scopeStart e.tape markerIdx
    sweepRange nat fuel e lo markerIdx false

/-- Evaluate every pending container in `[i, hi)` — and, where `shapes`
    is set, resolve the type names inside every inert type shape there. -/
def sweepRange (nat : Natives) : Nat → Engine → Nat → Nat → Bool → Except BoruError Engine
  | 0, _, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, i, hi, shapes =>
    if i ≥ hi then pure e
    else match e.tok? i with
      | some v =>
        if v.isPendingContainer then do
          let (v', defs) ← autoEval nat fuel e.defs v
          -- a signal the literal let out: it has no value, and the sweep
          -- stops for the run to resolve it
          if defs.flowing then pure { e with defs := defs } else
          sweepRange nat fuel { e with tape := setAt e.tape i v', defs := defs } (i + 1) hi shapes
        else if shapes then
          sweepRange nat fuel { e with tape := setAt e.tape i (resolveInert e.defs v) } (i + 1) hi shapes
        else sweepRange nat fuel e (i + 1) hi shapes
      | none => pure e

/-- Run a matched signature: evaluate its pending container arguments,
    call the handler, and splice the results where the arguments and the
    word stood. The pointer is left ON the first result, so results are
    re-stepped — which is how a result reaches an outer waiting word. -/
def execMatch (nat : Natives) :
    Nat → Engine → String → Sig → List Nat → Except BoruError Engine
  | 0, _, _, _, _ => Engine.outOfFuel
  | fuel + 1, e, name, s, positions => do
    -- a MACRO reaches a matched signature only as a VALUE the stack fed
    -- (`dispatchFnValue`): its body is then a function's body, run in a
    -- frame with the parameters bound to the values taken
    let s := match s with
      | .mk ps rs b (.macro body captured) full => Sig.mk ps rs b (.boru body captured false none [] []) full
      | s => s
    let n := s.arity
    let indices := if positions.isEmpty && n > 0 then resolvedIndicesBefore e.tape e.ptr n else positions
    -- a function a `/v` marker qualified in the window is delivered as
    -- the reference it is: unquoted, its tag spent
    let rawArgs := (indices.filterMap (e.tape[·]?)).map fun v =>
      match v with
      | .quoted (.reached inner) => inner
      | v => v
    -- a pending container argument is a program: run it first. TYPE
    -- PARAMETERS left pending for a constructor are SET ASIDE while its
    -- arguments run (core/go `SuspendPendingGen`): they are for the word
    -- being dispatched, not for a constructor inside one of its
    -- arguments
    let pending := e.defs.pendingGen?
    let (args, defs) ← evalArgs nat fuel e.defs.clearPendingGen (rawArgs.zipIdx.map fun (v, i) => (v, s.raw i))
    let defs := match pending with
      | some ps => defs.setPendingGen ps
      | none => defs
    let e := { e with defs := defs }
    -- a signal an argument literal let out: the call is abandoned
    if e.defs.flowing then pure e else
    -- an argument at a slot whose pattern is an OPTIONS type is handed
    -- complete: the defaults it left out are filled in
    let (args, defs) := args.zipIdx.foldl (fun (acc, defs) (a, i) =>
      match s.pattern? i with
      | some (.options fields) =>
        let (a, defs) := Flex.fillOptions defs fields a
        (acc ++ [a], defs)
      | _ => (acc ++ [a], defs)) (([] : List Value), e.defs)
    let e := { e with defs := defs }
    if s.fullStack then
      let base := scopeStart e.tape e.ptr
      let stack := (List.range e.ptr).filterMap fun i =>
        if i < base || indices.contains i then none
        else match e.tape[i]? with
          | some v => if v.isForward || v.isOpenParen || v.isLoopToken then none else some v
          | none => none
      match s.impl with
      | .native key =>
        match nat.lookup key with
        | some (.fullStack f) => do
          -- the replacement stands for EVERYTHING from the scope's start
          -- to the word: a loop's mark standing in that stretch goes with
          -- it, and the loop with the mark (NUR400, as the kernel has it)
          let results ← f args stack
          pure { e with tape := splice e.tape base (e.ptr + 1 - base) results, ptr := base }
        | _ => Engine.err "internal_error" ("no full-stack handler for " ++ name)
      | .boru _ _ _ _ _ _ => Engine.err "internal_error" "a boru body is not a full-stack handler"
      | .usurp _ _ => Engine.err "internal_error" "a usurp wrapper is not a full-stack handler"
      | .macro _ _ => Engine.err "internal_error" "a macro is not a full-stack handler"
    else do
      let (results, defs) ←
        match s.impl with
        | .native key =>
          match nat.lookup key with
          | some (.plain f) => f args e.defs
          | some (.asking f) => f (oracleAt nat fuel e.defs) (askPredicate nat fuel e.defs) args e.defs
          | some (.running f) =>
            -- (a word that runs tokens runs them as a run of their own,
            -- over a context layer of their own — core/go `New(r).Run`)
            f (oracleAt nat fuel e.defs) (fun toks d => do
                let (r, d) ← runProgram nat fuel (Store.push d) toks 0
                pure (r, Store.pop d)) args e.defs
          -- a looping word: its results are the driver's, once every
          -- iteration has run
          | some (.driven d) => driveLoop nat fuel e.defs d args 0 []
          | _ => Engine.err "internal_error" ("no handler for " ++ name)
        | .usurp orig b =>
          -- the original, re-dispatched in a group of its own with the
          -- arguments reversed and laid out for ITS barrier: what it
          -- takes from the stack before it, what it takes forward after
          let k := args.length - min b args.length
          pure (.openParen :: args.take k ++ [orig] ++ (args.drop k).reverse ++ [.closeParen], e.defs)
        -- a macro is applied where its WORD is stepped (`dispatchWord`),
        -- never through a matched signature
        | .macro _ _ => Engine.err "internal_error" ("a macro is applied by name: " ++ name)
        | .boru body captured anonymous frameState returnPatterns gen =>
          -- AN ARGUMENT AT A TYPED-CONTAINER SLOT IS ITS MEET WITH THE
          -- SLOT (core/go `RetagTypedContainerArgs`): the frame, its named
          -- binding and the args list all hold the meet. For a plain list
          -- or map that is the container with each member MET with the
          -- slot's child: the member itself, for most children — and the
          -- member TAGGED, where the child is a newtype over its type
          -- (`x:[:Pos]` handed `[5]` binds a list whose 5 is a Pos), which
          -- is also where a Resource handed to `x:[:Entity]` arrives an
          -- Entity (NUR515). The caller's own container is untouched. For
          -- a TYPED container handed as the argument it is the meet of two
          -- TYPES: the narrower child, and none of the members the
          -- argument was written with — `[: Integer 1 2 ]` arrives empty
          -- (NUR492, as the kernel has it)
          let args := (s.params.zip args).map fun (p, a) =>
            match p.pattern, a.unquote with
            | some pat@(.typedList _ _), .typedList _ _ | some pat@(.typedList _ _), .typedMap _ _
            | some pat@(.typedMap _ _), .typedList _ _ | some pat@(.typedMap _ _), .typedMap _ _
            | some pat@(.typedList _ _), .list _ _ | some pat@(.typedMap _ _), .map _ _ =>
              match unifyO (oracleAt nat fuel e.defs).unarmed pat a.unquote with
              | some m => if a.isQuoted then .quoted m else m
              | none => a
            | _, _ => a
          -- a call frame: bind the named parameters, splice the body in
          -- a paren group closed by the cleanup marker and return check
          -- a NAMED parameter binds its argument; an UNNAMED one's argument
          -- is spliced at the head of the frame, in signature order, as
          -- stack data the step loop skips
          let pairs := s.params.zip args
          let named := pairs.filter fun (p, _) => !p.name.isEmpty
          let unnamed := (pairs.filter fun (p, _) => p.name.isEmpty).map (·.2)
          let names := named.map fun (p, _) => p.name
          -- the baseline is recorded BEFORE the frame binds anything, so
          -- what it binds is what a function built in its body captures;
          -- and the call's arguments, all of them, go on the args stack
          -- WHEN the frame is asked whether it records its entry state: an
          -- installed function was asked when it was made; a function
          -- value is asked now, against the bindings of the call —
          -- before it binds anything of its own
          -- A GENERIC function's frame always records it: the types its
          -- call infers are bound above the snapshot, and end with it.
          -- That is a call of a function with a NAME — one `def` bound,
          -- or a call bound as a parameter. A function VALUE applied
          -- where it was written, never bound, is applied without its
          -- type parameters: its body reads them as undefined words
          -- (core/go `execFnDefSig` against `buildFnBodyHandler`; NUR488,
          -- as the kernel has it)
          let generic := !gen.isEmpty && !name.isEmpty
          let needsState := generic || frameState.getD (bodyNeedsFrameState e.defs body)
          let defs := (e.defs.pushBaseline needsState).pushArgs args
          -- a closure's captures go in first: a parameter of the same
          -- name shadows one
          let defs := captured.foldl (fun d (nm, v) => d.push nm v) defs
          -- a list argument is bound QUOTED: the body reads it as data
          -- (a TABLE TYPE is a value at `List`, and is bound quoted too)
          let isTable (a : Value) : Bool := match a with | .table _ => true | _ => false
          let bind (a : Value) : Value := if (a.isListShape || isTable a) && !a.isQuoted then .quoted a else a
          -- (an argument that is a type directly under Function is not
          -- bound — the definition install binds nothing for one — though
          -- the frame's close still unbinds the name: NUR442, as the
          -- kernel has it)
          -- (and an argument that is a FUNCTION SHAPE is not bound either:
          -- the install REMOVES for one, from whatever the parameter's
          -- name is bound to — NUR446)
          let defs := named.foldl (fun d (p, a) =>
            match a with
            | .fnShape specs => specs.foldl (fun d spec => d.removeMatching p.name spec) d
            | _ => if a.bindsNothing then d else d.bindValue p.name (bind a)) defs
          -- THE ENTRY SNAPSHOT, taken once the captures and parameters
          -- are bound: what the body binds above it ends with the frame.
          -- A leaf frame takes none (the same test as its baseline)
          let snap := if needsState then some defs.depths else none
          -- WHAT THE CALL INFERS FOR ITS TYPE PARAMETERS, bound for the
          -- body (core/go `InstallGenCallBindings`) — after the snapshot,
          -- so the close's truncation is what unbinds them
          let defs := if generic then defs.bindInferred gen s.params args else defs
          -- THE RESIDUAL RULE (core/go `ResidualEvalsInFrame`): the pending
          -- containers a body leaves are evaluated in the frame, while its
          -- bindings are live — unless the function is ANONYMOUS and its
          -- body is one bare token: that container leaves the frame as it
          -- is, and is evaluated by whatever consumes it, where the
          -- frame's names are no longer bound
          let evalResidual := !anonymous || bodyEvalsResidual body
          let tail := Value.defCleanup (captured.map (·.1) ++ names) evalResidual snap
            :: (if s.returns.isEmpty then [] else [.returnCheck s.returns unnamed.length returnPatterns])
          pure (.frameOpen unnamed.length :: unnamed ++ body ++ tail ++ [.closeParen], defs)
      let e := { e with defs := defs }
      -- a driven loop a signal passed THROUGH is abandoned where its word
      -- stands: the loop that takes the signal discards the stretch
      let driven := match s.impl with
        | .native key => (match nat.lookup key with | some (.driven _) => true | _ => false)
        | _ => false
      if driven && e.defs.flowing then pure e else
      if indices.length == n && n > 0 then
        let first := indices.foldl min e.ptr
        let kept := (List.range (e.ptr + 1 - first)).filterMap fun k =>
          let i := first + k
          if indices.contains i || i == e.ptr then none else e.tape[i]?
        pure { e with tape := splice e.tape first (e.ptr + 1 - first) (kept ++ results), ptr := first }
      else if n == 0 then
        pure { e with tape := splice e.tape e.ptr 1 results }
      else
        let argStart := e.ptr - n
        pure { e with tape := splice e.tape argStart (e.ptr + 1 - argStart) results, ptr := argStart }

def evalArgs (nat : Natives) :
    Nat → Defs → List (Value × Raw) → Except BoruError (List Value × Defs)
  | 0, _, _ => Engine.outOfFuel
  | _ + 1, defs, [] => pure ([], defs)
  | fuel + 1, defs, (v, raw) :: vs => do
    -- THE NO-EVALUATION SLOTS (core/go `NoEvalArgs`, `NoEvalMapArgs`): a
    -- pending list at a slot that takes lists raw, or a pending map at
    -- one that takes maps raw, is handed over as it was written — no
    -- longer pending, so nothing evaluates it later either. The two modes
    -- are separate: a map at a list-raw slot is evaluated, and a list at
    -- a map-raw slot is
    let kept : Option Value := match v with
      | .list elems true => if raw.list then some (.list elems false) else none
      | .map entries true => if raw.map then some (.map entries false) else none
      | _ => none
    let (v', defs) ← match kept with
      | some k => pure (k, defs)
      | none => if v.isPendingContainer then autoEval nat fuel defs v else pure (v, defs)
    if defs.flowing then pure ([], defs) else do
    -- a slot with either mode leaves an inert type shape unresolved too,
    -- whatever the value is. The shape is resolved HERE, in the
    -- argument's own turn: a later argument that rebinds a type the
    -- shape names does not change what this one resolved to
    let here := if raw.list || raw.map then v' else resolveInert defs v'
    let (vs', defs) ← evalArgs nat fuel defs vs
    pure (here :: vs', defs)

/-- Evaluate a pending container. A list's elements run as one program
    and the list of its residuals is the value. A map evaluates member by
    member: each value is a program whose single residual is the member,
    several residuals a list, and NO residual drops the key. The result
    is data — its pending flag is spent. -/
def autoEval (nat : Natives) : Nat → Defs → Value → Except BoruError (Value × Defs)
  | 0, _, _ => Engine.outOfFuel
  | fuel + 1, defs, v =>
    match v with
    | .list elems true =>
      if elems.isEmpty then pure (.list [] false, defs)
      else do
        let (res, defs) ← runSealed nat fuel defs elems
        pure (.list res false, defs)
    | .map entries true => do
      let (es, defs) ← autoEvalEntries nat fuel defs entries
      pure (.map es false, defs)
    | v => pure (v, defs)

def autoEvalEntries (nat : Natives) :
    Nat → Defs → List (String × Value) → Except BoruError (List (String × Value) × Defs)
  | 0, _, _ => Engine.outOfFuel
  | _ + 1, defs, [] => pure ([], defs)
  | fuel + 1, defs, (k, v) :: rest => do
    -- a paren-expression member runs as a GROUP inside the region
    let program := match v with
      | .parenExpr items => .openParen :: items ++ [.closeParen]
      | v => [v]
    let (res, defs) ← runSealed nat fuel defs program
    -- a signal a member let out: the literal has no value
    if defs.flowing then pure ([], defs) else do
    let (rest', defs) ← autoEvalEntries nat fuel defs rest
    match res with
    | [] => pure (rest', defs)
    | [one] => pure ((k, one) :: rest', defs)
    | many => pure ((k, .list many false) :: rest', defs)

/-- EVALUATE A TEMPLATE'S PARTS (core/go `evalInterpParts`): literal
    text is written as it is; each hole is run as a sealed region of its
    own — it sees nothing beneath it — and EVERY value it leaves is
    written as text, one after another. A hole that leaves nothing
    writes nothing. A signal a hole lets out ends the walk: the parts
    after it are not run. -/
def evalInterp (nat : Natives) : Nat → Defs → List Value → String → Except BoruError (String × Defs)
  | 0, _, _, _ => Engine.outOfFuel
  | _ + 1, defs, [], acc => pure (acc, defs)
  | fuel + 1, defs, part :: rest, acc =>
    match part with
    | .parenExpr items => do
      let (res, defs) ← runSealed nat fuel defs items
      let acc := acc ++ String.join (res.map valToString)
      if defs.flowing then pure (acc, defs) else evalInterp nat fuel defs rest acc
    | .str lit => evalInterp nat fuel defs rest (acc ++ lit)
    | _ => evalInterp nat fuel defs rest acc

/-- BUILD AN ELEMENT FROM A SKELETON (core/go `BuildXmlFromTmpl`). Each
    attribute's value is evaluated as an interpolated string is, and is
    that text; a name written twice keeps the last. Then the children, in
    order. Literal text is a text node — adjacent text is ONE node, and
    empty text none. A nested skeleton is built, and is a child element.
    A HOLE is run as a sealed region, and each value it leaves is added:
    a LIST gives each of its elements — one level only; a typed list
    too, where it retains any — and each of
    those, like any other value, is a child element where it is an
    element and otherwise a text node of the value written as text.

    A signal an attribute's hole or a child hole lets out ends the build
    where it stands: what was built so far is the element. -/
def evalXml (nat : Natives) : Nat → Defs → String → List (String × Value) → List Value
    → Except BoruError (Value × Defs)
  | 0, _, _, _, _ => Engine.outOfFuel
  | fuel + 1, defs, tag, attrs, children => do
    let (built, defs) ← evalXmlAttrs nat fuel defs attrs []
    if defs.flowing then pure (.xml tag built [], defs)
    else do
      let (kids, defs) ← evalXmlKids nat fuel defs children []
      pure (.xml tag built kids, defs)

def evalXmlAttrs (nat : Natives) : Nat → Defs → List (String × Value) → List (String × Value)
    → Except BoruError (List (String × Value) × Defs)
  | 0, _, _, _ => Engine.outOfFuel
  | _ + 1, defs, [], acc => pure (acc, defs)
  | fuel + 1, defs, (k, v) :: rest, acc => do
    let (text, defs) ← match v with
      | .interp parts => evalInterp nat fuel defs parts ""
      | .str s => pure (s, defs)
      | _ => pure ("", defs)
    let acc := if acc.any (·.1 == k) then acc.map (fun (k', v') => if k' == k then (k, .str text) else (k', v'))
               else acc ++ [(k, .str text)]
    if defs.flowing then pure (acc, defs) else evalXmlAttrs nat fuel defs rest acc

def evalXmlKids (nat : Natives) : Nat → Defs → List Value → List Value → Except BoruError (List Value × Defs)
  | 0, _, _, _ => Engine.outOfFuel
  | _ + 1, defs, [], acc => pure (acc, defs)
  | fuel + 1, defs, kid :: rest, acc =>
    match kid with
    | .str lit => evalXmlKids nat fuel defs rest (xmlAddText acc lit)
    | .xmlInterp tag attrs children _ => do
      let (elem, defs) ← evalXml nat fuel defs tag attrs children
      if defs.flowing then pure (acc ++ [elem], defs)
      else evalXmlKids nat fuel defs rest (acc ++ [elem])
    | .parenExpr items => do
      let (res, defs) ← runSealed nat fuel defs items
      let acc := res.foldl (fun acc r =>
        match r with
        | .list elems _ | .flex _ (.list elems _) => elems.foldl xmlAddOne acc
        -- (a typed list gives its elements where it retains any; with
        -- none it is the type it is, and is written as text)
        | .typedList c elems => if elems.isEmpty then xmlAddOne acc (.typedList c elems) else elems.foldl xmlAddOne acc
        | r => xmlAddOne acc r) acc
      if defs.flowing then pure (acc, defs) else evalXmlKids nat fuel defs rest acc
    | _ => evalXmlKids nat fuel defs rest acc

/-- Run tokens as a SEALED REGION (core/go/sealed.go): the tokens are
    stepped between a paren pair of the region's own, so they see nothing
    beneath them and a collection parked inside is closed where the
    region closes. The residual is collected without being re-stepped,
    and a pending container left in it is evaluated in turn.

    The pair is real: an unmatched open paren among the tokens takes the
    region's close for its own, and the region — never closed — fails. -/
def runSealed (nat : Natives) : Nat → Defs → List Value → Except BoruError (List Value × Defs)
  | 0, _, _ => Engine.outOfFuel
  | fuel + 1, defs, toks => do
    -- (the region runs over a CONTEXT LAYER of its own, pushed at its
    -- mark and popped at its move: what it writes to the context stays
    -- the region's — core/go `beginLoopIteration`, `endLoopIteration`)
    let (res, defs) ← (do
    let defs := Store.push defs
    let e ← steps nat fuel
      { tape := .openParen :: toks ++ [.closeParen], ptr := 1, defs := defs, sealed := true }
    -- the region's move collects what is there — evaluating a pending
    -- container left in it, whose own error surfaces first — and only then
    -- is a region that never closed refused
    -- a signal no loop in the region took: a literal is not a loop. The
    -- region is abandoned whole — the frames open in it are closed — and
    -- has no value; the run that holds it resolves the signal
    if e.defs.flowing then pure ([], unwindFrames e.defs (e.tape.drop e.ptr)) else
    let unclosed := e.sealed
    let e ← sweepRange nat fuel e 0 e.tape.length true
    if e.defs.flowing then pure ([], e.defs) else
    if unclosed || e.tape.any Value.isOpenParen then
      Engine.err "syntax_error" "unmatched opening parenthesis"
    else pure (e.tape, e.defs) : Except BoruError (List Value × Defs))
    pure (res, Store.pop defs)

/-- A DRIVEN LOOP (core/go/loop.go `StartLoop`, `stepMoveDriven`). Each
    iteration is a sealed region of its own: the inputs the driver names,
    inert, and then the body, stepped where the loop's word stands. The
    region's residual — everything it left, an input the body did not
    take included — goes to the driver and is never stepped again. When
    the driver has no iteration left, what it finishes with stands in the
    loop's place and is stepped as any handler's results are. -/
def driveLoop (nat : Natives) :
    Nat → Defs → Driver → List Value → Nat → List Value → Except BoruError (List Value × Defs)
  | 0, _, _, _, _, _ => Engine.outOfFuel
  | fuel + 1, defs, d, args, it, acc => do
    match ← d.next args it with
    | none =>
      let results ← d.finish args acc
      pure (results, defs)
    | some (inputs, body) =>
      let (residual, defs) ← runRegion nat fuel defs inputs body
      -- a signal passes THROUGH a driven loop to the counted or
      -- conditional loop around it: the driven loop is abandoned
      if defs.flowing then pure ([], defs) else
      let acc ← d.collect args it acc residual
      driveLoop nat fuel defs d args (it + 1) acc

/-- One iteration's region: the body sees its inputs and nothing beneath
    them, and steps from AFTER them — an input is data, whatever it is. The
    region's close resolves what is still parked in it, and its collection
    evaluates a pending container left there. Unlike a container literal's
    region, a loop's is not refused for an open paren left unmatched: the
    marker is collected with everything else. -/
def runRegion (nat : Natives) :
    Nat → Defs → List Value → List Value → Except BoruError (List Value × Defs)
  | 0, _, _, _ => Engine.outOfFuel
  | fuel + 1, defs, inputs, body => do
    -- (each iteration runs over a context layer of its own, as a sealed
    -- region does)
    let (res, defs) ← (do
    let e ← steps nat fuel
      { tape := .openParen :: inputs ++ body ++ [.closeParen], ptr := 1 + inputs.length,
        defs := Store.push defs, sealed := true }
    if e.defs.flowing then pure ([], unwindFrames e.defs (e.tape.drop e.ptr)) else
    let e ← sweepRange nat fuel e 0 e.tape.length true
    pure (e.tape, e.defs) : Except BoruError (List Value × Defs))
    pure (res, Store.pop defs)

/-- Run a program to its residual: step to the end, resolve what is
    still parked, refuse an unmatched open paren, then evaluate the
    pending containers left in the result. -/
def runProgram (nat : Natives) :
    Nat → Defs → List Value → Nat → Except BoruError (List Value × Defs)
  | 0, _, _, _ => Engine.outOfFuel
  | fuel + 1, defs, input, start => do
    -- the cells before `start` are values already on the stack: nothing
    -- steps them
    let e ← steps nat fuel { tape := input, ptr := start, defs := defs }
    -- a signal no loop took, wherever it was raised: there is no run
    -- left to hand it to
    let outsideLoop (d : Defs) : Except BoruError (List Value × Defs) :=
      Engine.err "flow_error" ((if d.flow? == some true then "break" else "continue") ++ " outside loop")
    if e.defs.flowing then outsideLoop e.defs else do
    let e ← resolveOrphans nat fuel e
    if e.defs.flowing then outsideLoop e.defs
    else if e.tape.any Value.isOpenParen then Engine.err "syntax_error" "unmatched opening parenthesis"
    else do
      -- a mark or a move still on the tape belongs to no loop any more
      let e := { e with tape := e.tape.filter (!·.isLoopToken) }
      let e ← sweepRange nat fuel e 0 e.tape.length true
      if e.defs.flowing then outsideLoop e.defs else
      pure (e.tape, e.defs)

/-- THE ORACLE THE MACHINE HANDS THE UNIFIER AND THE MATCHER: a declared
    predicate is run where the question stands, against the bindings of
    that moment; a predicate's function is looked up among the type
    bindings; and the unification is armed. A body that raises is a
    "no". -/
def oracleAt (nat : Natives) : Nat → Defs → Oracle
  | 0, _ => Oracle.silent
  | fuel + 1, defs =>
    { ask := fun pred cand =>
        match askPredicate nat fuel defs pred cand with
        | .ok r => r
        | .error _ => none
      nodeOf := defs.predicateNode?
      armed := true
      typeAt := defs.predicateAt?
      exposes := defs.exposes? }

/-- RUN A DECLARED PREDICATE OVER A CANDIDATE (core/go `RunPredicate`).

    Membership is a ONE-VALUE APPLICATION of the predicate: the candidate
    is matched against the predicate's signatures by the rule every stack
    call is matched by, and the first that takes it runs. A candidate no
    signature takes is no member, and no body runs.

    The body's result is the VERDICT, whatever the signature declares it
    returns — a declared return is not checked here:

      * `none` — the candidate is NO MEMBER;
      * `false` and `true` — no member, and a member (the candidate
        itself): but ONLY where the predicate's input type does not take
        a Boolean. Where it does — a Boolean, a Scalar, `Any` — a Boolean
        is a value like any other, and is the output (NUR437, as the
        kernel has it: such a predicate admits everything);
      * ANY OTHER VALUE — a member, and that value is the predicate's
        OUTPUT: what a unification with the type answers.

    A body that leaves no value, or more than one, is an error — and so
    is whatever the body raises. The bindings the run makes end with it. -/
def askPredicate (nat : Natives) : Nat → Defs → Value → Value → Except BoruError (Option Value)
  | 0, _, _, _ => Engine.outOfFuel
  | fuel + 1, defs, pred, cand =>
    match pred with
    | .fn name sigs ident _ =>
      let one := sigs.filter (·.arity == 1)
      match matchStack (oracleAt nat fuel defs) one [cand] { name := name, forceStack := true } with
      | none => pure none
      | some s => do
        -- the call. A declared return is NOT enforced on a predicate's
        -- run, so the signature is called with none — but for one thing a
        -- declared return does: where a parameter is UNNAMED its argument
        -- is the frame's own stack data, and the frame's close discards
        -- what the body left of it (core/go `CallBoru`, the
        -- unnamed-argument discard). Such a signature keeps its return
        -- COUNT, with every type `Any`
        let unnamed := (s.params.filter (·.name.isEmpty)).length
        let rets : List TypeId := if unnamed > 0 then s.returns.map (fun _ => TAny) else []
        let call : Value := .fn name [Sig.mk s.params rets s.barrier s.impl false] ident false
        -- the candidate is BOUND as it stands — nothing evaluates it for
        -- the call — so a pending list reaches the body as data, as a
        -- list argument's binding always reads; a pending map is a
        -- program wherever it is read
        let arg := if cand.isPendingActive && cand.isListShape then Value.quoted cand else cand
        -- and nothing STEPS it: the run begins at the call, with the
        -- candidate already on the stack — so a function, or a splice
        -- marker, put to a predicate is data, not a call
        let (out, _) ← runProgram nat fuel defs [arg, call] 1
        match out with
        | [v] =>
          let noneShape : Bool := match v with
            | .none => true
            | .typeLit t => t == TNone
            | .named path _ | .newtype path => Value.underNone path
            | _ => false
          if noneShape then pure none
          else if conforms TBoolean (s.ptype 0) then pure (some v)
          else match v with
            | .bool true => pure (some cand)
            | .bool false => pure none
            | _ => pure (some v)
        | vs =>
          -- the run's own error: a plain one, with no taxonomy code
          Engine.err ("non_boru:RunPredicate: predicate must return exactly one value, got "
            ++ toString vs.length)
    | _ => pure none

/-- The end of the program closes every collection still parked. -/
def resolveOrphans (nat : Natives) : Nat → Engine → Except BoruError Engine
  | 0, _ => Engine.outOfFuel
  | fuel + 1, e =>
    match (List.range e.tape.length).find? (fun i => (e.tape[i]?).any Value.isForward) with
    | none => pure e
    | some i =>
      match e.tok? i with
      | some (.forward f _) => do
        let tape := removeAt e.tape i
        let funcIdx := if i < f.funcIndex then f.funcIndex - 1 else f.funcIndex
        let e := curryOrStack (oracleAt nat fuel e.defs) { e with tape := tape } funcIdx f.collected f.stackArgs
        let e ← orphanSteps nat fuel e
        if e.defs.flowing then pure e else resolveOrphans nat fuel e
      | _ => pure e

def orphanSteps (nat : Natives) : Nat → Engine → Except BoruError Engine
  | 0, _ => Engine.outOfFuel
  | fuel + 1, e =>
    if e.ptr ≥ e.tape.length then pure e
    else match e.tok? e.ptr with
      | some .openParen | some .reachOpen => orphanSteps nat fuel { e with ptr := e.ptr + 1 }
      | some (.frameOpen span) => orphanSteps nat fuel { e with ptr := e.ptr + 1 + span }
      | _ => do
        let e ← stepToken nat fuel e
        if e.defs.flowing then pure e else orphanSteps nat fuel e

end

/-- The default step budget. -/
def defaultFuel : Nat := 100000

/-- Run a program over a binding store and a handler table. -/
def run (nat : Natives) (defs : Defs) (program : List Value) (fuel : Nat := defaultFuel) :
    Except BoruError (List Value) :=
  -- (a run is over a context layer of its own — core/go `Engine.Run`)
  match runProgram nat fuel (Store.push defs) program 0 with
  | .ok (vs, d) =>
    -- TYPE PARAMETERS NO CONSTRUCTOR TOOK (core/go: the orphan drain at
    -- the end of a top-level run): a `gen [...]` must be followed by the
    -- constructor it is for
    if d.pendingGen?.isSome then
      .error { code := "gen_without_constructor", detail := "gen: parameter spec was not consumed by a type constructor" }
    else .ok vs
  | .error e => .error e

/-- The bindings a program leaves, when it ends without an error. -/
def runDefs (nat : Natives) (defs : Defs) (program : List Value) (fuel : Nat := defaultFuel) :
    Option Defs :=
  match runProgram nat fuel (Store.push defs) program 0 with
  | .ok (_, d) => some d
  | .error _ => none

end Boru.Core
