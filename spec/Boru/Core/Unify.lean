/-
  Boru.Core.Unify — unification: the meet of two values.

  Since a type is a value (ADR-010), "does this value have this type",
  "do these two shapes agree" and "is this the same value" are ONE
  question: do the two values unify, and to what. The kernel's answer is
  core/go/unify.go `unifyInner`; this is that function for the value
  shapes the specification holds.

  The result is the more specific of the two — a concrete value over the
  type that admits it, a narrower type over a wider one — or nothing when
  they are incompatible.

  The order of the arms is the rule: an earlier arm rules the pair before
  a later one sees it.
-/
import Boru.Core.Compare

namespace Boru.Core

/-- Word resolution ahead of unification (core/go/resolve.go
    `ResolveWordsDeep`): a bare word inside a shape is the keyword, type
    name or atom it spells. Only plain lists and maps, typed containers
    and disjunct alternatives are entered.

    `types` is the TYPE BINDINGS in force, where the resolution is made
    with them in hand (`ResolveWordsDeepR`): a name a program bound to a
    type is that type's declared CONTENT — before a builtin of the name is
    looked for. Made without them, a name is a builtin's or an atom. -/
def resolveWordValueWith (types : String → Option Value) : Value → Value
  | .word w =>
    if w.name == "true" then .bool true
    else if w.name == "false" then .bool false
    else match types w.name with
      | some body => body
      | none =>
        match resolveTypeName? w.name with
        | some t => .typeLit t
        | none => .atom w.name
  | v => v

/-- IS A VALUE EXACTLY EQUAL TO ITSELF? Every value is, but a PATH in a
    bare kernel (`Equal.lean`) and a NaN — a
    Float read as a Float: plain, or under a newtype of `Float`. (Under
    a newtype of `Number` it is read as zero, NUR505, and under one of
    `Scalar` by its print, NUR506: equal to itself both ways.) -/
def equalToItself : Value → Bool
  | .float f => !f.isNaN
  | .tagged path (.float f) => !(conforms path TFloat && f.isNaN)
  -- and a PATH, in a bare kernel: it has no equality of its own — though
  -- one tagged with a newtype has its print's (NUR506)
  | .pathon _ _ _ => false
  | _ => true

/-- DID RESOLVING LEAVE EVERY ALTERNATIVE WHAT IT WAS, as the exact
    equality answers it (core/go `resolveWordsDeep`, its `changed`). A
    plain container is rebuilt by the resolution, and a rebuilt container
    is another container: changed — the empty list aside. A TYPED container is its child
    constraint alone (NUR393). A union is how it prints. Anything else is
    the value it was, or not — and a NaN is never the value it was: it
    is equal to nothing, itself included, so a union or an enumeration
    that holds one is always "changed". -/
def unchangedAlts : List Value → List Value → Bool
  | [], [] => true
  | a :: as, r :: rs =>
    (match a, r with
     | .typedList ca _, .typedList cb _ => ca.typeOf == cb.typeOf && valuesEqual (ca.size + cb.size + 4) ca cb
     | .typedMap ca _, .typedMap cb _ => ca.typeOf == cb.typeOf && valuesEqual (ca.size + cb.size + 4) ca cb
     | .disjunct xs, .disjunct ys => xs.map debugValue == ys.map debugValue
     | .enumOf xs, .enumOf ys => xs.map debugValue == ys.map debugValue
     -- (the EMPTY list is the one container with no store to be another:
     -- rebuilt, it is the list it was)
     | .list [] _, .list [] _ => true
     | .list _ _, _ | .map _ _, _ | .pairs _, _ => false
     | x, y => x == y && equalToItself x) && unchangedAlts as rs
  | _, _ => false

mutual
def resolveWordsDeepWith (types : String → Option Value) : Value → Value
  | .word w => resolveWordValueWith types (.word w)
  | .list elems _ => .list (resolveWordsListWith types elems) false
  | .map entries _ => .map (resolveWordsEntriesWith types entries) false
  -- a pair is unified as the map of its entries
  | .pairs entries => .map (resolveWordsEntriesWith types entries) false
  | .typedList child elems =>
    .typedList (resolveWordsDeepWith types child) (resolveWordsListWith types elems)
  | .typedMap child entries =>
    .typedMap (resolveWordsDeepWith types child) (resolveWordsEntriesWith types entries)
  | .disjunct alts =>
    -- a disjunct is a SET: resolved, it is reduced to its canonical
    -- alternatives — repeats and absorbed alternatives dropped, the rest
    -- in the total order. It is left AS WRITTEN where it was canonical
    -- already and no alternative "changed" — and whether one changed is
    -- asked of the exact equality, which reads a typed container's
    -- child and never what it retains: so a word a typed alternative
    -- holds is never resolved, and a union nested in one never reduced
    -- (NUR393's second effect, as the kernel has it)
    let resolved := resolveWordsListWith types alts
    if unchangedAlts alts resolved && simplifyDisjunctAlts alts == alts then .disjunct alts
    else .disjunct (simplifyDisjunctAlts resolved)
  | .enumOf alts =>
    -- an ENUMERATION keeps the order it was declared in: it is left as
    -- written wherever no alternative changed, canonical or not. Where
    -- one did — and a plain list or map among them is rebuilt, which is
    -- a change, the empty list aside — it is reduced as a union is, sorted and with its
    -- repeats dropped, and is an enumeration still (NUR508, as the
    -- kernel has it)
    let resolved := resolveWordsListWith types alts
    if unchangedAlts alts resolved then .enumOf alts else .enumOf (simplifyDisjunctAlts resolved)
  | .quoted v => resolveWordsDeepWith types v
  | v => v
def resolveWordsListWith (types : String → Option Value) : List Value → List Value
  | [] => []
  | v :: vs => resolveWordsDeepWith types v :: resolveWordsListWith types vs
def resolveWordsEntriesWith (types : String → Option Value) :
    List (String × Value) → List (String × Value)
  | [] => []
  | (k, v) :: es => (k, resolveWordsDeepWith types v) :: resolveWordsEntriesWith types es
end

/-- The resolution with no type bindings in hand. -/
def resolveWordValue : Value → Value := resolveWordValueWith fun _ => none
def resolveWordsDeep : Value → Value := resolveWordsDeepWith fun _ => none

namespace Value

/-- The degenerate roots and the top, as the unifier sees them. -/
def isNoneShape : Value → Bool
  | .none => true
  | .typeLit t => t == TNone
  | _ => false

def isNeverShape : Value → Bool | .typeLit t => t == TNever | _ => false
def isAbsentShape : Value → Bool | .typeLit t => t == TAbsent | _ => false
def isAnyShape : Value → Bool | .typeLit t => t == TAny | _ => false
def isDisjunct : Value → Bool | .disjunct _ | .enumOf _ => true | _ => false

/-- A plain (untyped) map with a payload. -/
def isPlainMap : Value → Bool | .map _ _ => true | _ => false

end Value

mutual
/-- A VALUE through and through (core/go/unify_disjunct.go
    `isPlainValue`): not a type — a type literal, a typed container, a
    disjunct, a function, a function shape — and, for a list or a map,
    holding only such values. `[1 2]` is one; `[Integer]` and
    `[: Integer ]` are not. -/
def Value.isPlain : Value → Bool
  | .typeLit _ | .named _ _ | .newtype _ | .typedList _ _ | .typedMap _ _ | .disjunct _ | .enumOf _ | .negation _
  | .bounded _ _ _ _ _ | .fn _ _ _ _ | .fnShape _ | .record _ | .options _ | .table _ | .surface _ _ _ _ | .schema _ _ _ _ _ _ | .classType _ _ _ _ _ | .typesUnder _ _ => false
  | .list elems _ => allPlain elems
  | .map entries _ => allPlainEntries entries
  | .quoted v => v.isPlain
  | _ => true
def allPlain : List Value → Bool
  | [] => true
  | v :: vs => v.isPlain && allPlain vs
def allPlainEntries : List (String × Value) → Bool
  | [] => true
  | (_, v) :: es => v.isPlain && allPlainEntries es
end

/-- `Any` and the degenerate roots fold a pair before any structural arm:
    a root unifies only with itself (None also with `Any`). -/
private def foldDegen (isRoot : Value → Bool) (ruling other : Value) : Option Value :=
  if !isRoot other then none
  else if other.isConcrete && !ruling.isConcrete then some other
  else some ruling

/-- Same type: equal values. Otherwise the narrower of two types, or the
    concrete value a type literal admits. -/
def unifySameOrSubtype (a b : Value) : Option Value :=
  let ta := a.typeOf
  let tb := b.typeOf
  if a.isBareTypeNode && b.isConcrete && conforms tb ta then some b
  else if b.isBareTypeNode && a.isConcrete && conforms ta tb then some a
  else if ta == tb then
    -- (two XML elements are the same value where they are equal as
    -- elements are: whatever the order of their attributes)
    (let same := match a, b with
       | .xml _ _ _, .xml _ _ _ => valuesEqual (a.size + b.size + 4) a b
       | _, _ => sameValue a b
     if same then some a else none)
  else if isSubtype ta tb then some a
  else if isSubtype tb ta then some b
  else none

/-! ## Bounded scalars

A bounded scalar is the values of a scalar base on one side of a bound,
or between two (core/go/depscalar.go). It sits at its base, so the
lattice sees it as a value of the base; its own rules are a CHECK — is
this value within the bounds — and an INTERSECTION of two of them. -/

/-- Is `value` on the right side of one bound: above a lower one, below
    an upper one — at it too, where the bound is inclusive. The comparison
    is the total order's. -/
def boundHolds (lower incl : Bool) (bound value : Value) : Bool :=
  match cmp value bound with
  | .gt => lower
  | .lt => !lower
  | .eq => incl

/-- IS THE VALUE WITHIN THE BOUNDS (core/go `depScalarCheck`). A bounded
    scalar with no bound at all admits nothing; a bound that is not yet a
    value decides nothing, and the check passes. -/
def boundedCheck (lo : Option Value) (li : Bool) (hi : Option Value) (hInc : Bool) (v : Value) : Bool :=
  if lo.isNone && hi.isNone then false
  else if lo.any (!·.isConcrete) || hi.any (!·.isConcrete) then true
  else lo.all (boundHolds true li · v) && hi.all (boundHolds false hInc · v)

/-- The tighter of two bounds on one side (core/go `tightenSameSide`): the
    greater lower bound, the lesser upper one; at one value, strict if
    either is. A side only one of them bounds is that one's. -/
def tightenSide (lower : Bool) (a : Option Value) (ai : Bool) (b : Option Value) (bi : Bool) :
    Option Value × Bool :=
  match a, b with
  | none, _ => (b, bi)
  | _, none => (a, ai)
  | some x, some y =>
    if !x.isConcrete then (a, ai) else if !y.isConcrete then (b, bi)
    else match cmp x y with
      | .eq => (a, ai && bi)
      | .gt => if lower then (a, ai) else (b, bi)
      | .lt => if lower then (b, bi) else (a, ai)

/-- A BOUNDED SCALAR against anything (core/go `unifyDepScalar`).

      * Two bounded scalars of ONE base meet as the INTERSECTION of their
        bounds — nothing, where it is empty; of different bases they do
        not meet.
      * A VALUE of the base — or of a type under it — is a member when it
        is within the bounds, and the meet is the value.
      * A TYPE is settled by the lattice, where the bounded scalar is a
        value of its base: a type at or above the base leaves it standing,
        and any other has no meet with it. -/
def unifyBounded (a b : Value) : Option Value :=
  match a, b with
  | .bounded ba la lia ha hia, .bounded bb lb lib hb hib =>
    if ba != bb then none
    else
      let (lo, li) := tightenSide true la lia lb lib
      let (hi, hInc) := tightenSide false ha hia hb hib
      let empty := match lo, hi with
        | some l, some h =>
          l.isConcrete && h.isConcrete &&
            (match cmp l h with
             | .gt => true
             | .eq => !li || !hInc
             | .lt => false)
        | _, _ => false
      if empty then none else some (.bounded ba lo li hi hInc)
  | _, _ =>
    let (dep, other) := match a with
      | .bounded _ _ _ _ _ => (a, b)
      | _ => (b, a)
    if !other.isConcrete then unifySameOrSubtype dep other
    else match dep with
      | .bounded base lo li hi hInc =>
        if conforms other.typeOf base && boundedCheck lo li hi hInc other then some other else none
      | _ => none

/-! ## What the unifier asks of the machine

A DECLARED PREDICATE is a type whose members are the values a function
accepts, and only RUNNING the function says which those are. The unifier
does not run programs: it is handed an oracle, and asks. The machine
supplies one that runs the predicate where the question stands
(`Engine.lean` `askPredicate`); a statement about the unifier alone
supplies its own. -/

/-- The unifier's questions. -/
structure Oracle where
  /-- RUN A DECLARED PREDICATE over a candidate (core/go `RunPredicate`):
      the predicate's OUTPUT for a member — the candidate itself, where
      the body answered `true` — and nothing for a non-member, or for a
      body that raised. -/
  ask : Value → Value → Option Value
  /-- The TYPE a predicate function was installed as (core/go
      `resolvePredicateRef`, the reverse lookup): a predicate's function,
      met inside a shape, stands for its type. And the predicate type an
      ATOM names. -/
  nodeOf : Value → Option Value
  /-- Whether the unification was begun WITH the bindings in hand (core/go
      `UnifyR` against `Unify`): only then is a predicate function looked
      up, and a union's alternatives searched for one. A predicate TYPE
      answers either way — it carries what it needs. -/
  armed : Bool
  /-- The PREDICATE TYPE minted at a path — the node a value tagged with
      it sits at (core/go: the `PredicateUnifier` a type node carries,
      which every holder of the node reaches). It answers armed or not:
      the node carries what it needs. -/
  typeAt : TypeId → Option Value := fun _ => none
  /-- Whether the type at a path EXPOSES the surface of an identity
      (core/go `SurfaceInfo.Conform`, which a surface holds by pointer):
      the type itself, not one above it. It answers armed or not. -/
  exposes : Nat → TypeId → Bool := fun _ _ => false
  /-- THE TYPE PARAMETER WHOSE BOUND IS BEING WALKED, by its node's path.
      A parameter is ONE node, and a bound that names its own parameter —
      an F-bound, `T extends [:T]` — holds that node (core/go: the
      placeholder literal inside the bound is the node the bound is
      attached to). Here a bound is a value, written before it was
      attached, so the parameter inside it carries no bound of its own;
      while the bound is walked, this is where such a reference finds
      the parameter it is. -/
  paramAt : TypeId → Option Value := fun _ => none

namespace Oracle

/-- An oracle that knows no predicate: every question is answered "no". -/
def silent : Oracle := { ask := fun _ _ => none, nodeOf := fun _ => none, armed := false }

/-- The oracle for the walk of `param`'s bound: a reference to the node
    at `path` is `param`. -/
def walking (o : Oracle) (path : TypeId) (param : Value) : Oracle :=
  { o with paramAt := fun p => if p == path then some param else o.paramAt p }

/-- The same oracle, for a unification begun without the bindings. -/
def unarmed (o : Oracle) : Oracle := { o with nodeOf := fun _ => none, armed := false }

end Oracle

/-- The predicate TYPE an operand refers to (core/go
    `resolvePredicateRef`): the type itself; or — where the unification is
    armed — the type its function was installed as, and the type an ATOM
    names. An atom is what a name inside a shape became when the shape
    was resolved before the type was declared, and what a quoted name is;
    it is taken for a type ONLY where the type is a predicate (NUR443, as
    the kernel has it). -/
def predRef (o : Oracle) (v : Value) : Option Value :=
  match v with
  | .named _ (.fn _ _ _ true) => some v
  | .fn _ _ _ true | .atom _ => o.nodeOf v
  | _ => none

/-- DOES A SURFACE TAKE A TYPE: the type, or a type above it, exposes the
    surface (core/go `surfaceUnifier.Match`, a walk up the parent chain —
    so an instance of a class under an exposer conforms). Membership is
    EXPLICIT: a type that has every operation and never said so is no
    member. -/
def surfaceTakes (o : Oracle) (ident : Nat) (t : TypeId) : Bool :=
  (typeChain t).any (o.exposes ident)

/-- A SURFACE MET AS ITSELF, against anything (core/go `unifySurface`).
    Against a surface: the same one is itself, and two surfaces have no
    meet. Against anything else the meet is the other side, where its
    type — or a type above it — exposes the surface. A surface no
    program named has no node of its own to ask a VALUE at, and takes
    none. `Any` and `None` are no exception: neither exposes anything. -/
def surfaceAgainst (o : Oracle) (surf other : Value) : Option Value :=
  match surf with
  | .surface path i name _ =>
    (match other with
     | .surface _ j _ _ => if i == j then some surf else none
     | _ =>
       if other.isConcrete && name.isEmpty then (if conforms other.typeOf path then some other else none)
       else if surfaceTakes o i other.typeOf then some other else none)
  | _ => none

/-- Put a candidate to a predicate type. -/
def askNode (o : Oracle) (node cand : Value) : Option Value :=
  match node with
  | .named _ pred => o.ask pred cand
  | _ => none

/-- A VALUE TAGGED WITH A PREDICATE TYPE, AGAINST A TYPE ABOVE IT (core/go
    `dispatchUnifier`, which walks from the MORE SPECIFIC of the two
    types, and `unifyMembership`). The value's own type is the more
    specific, so ITS rule answers: one side a value and the other a bare
    type is the membership question, and the predicate is run over the
    value — a value that is already its output. The answer is the new
    output, or nothing: as the kernel has it (NUR448). And where the
    other operand is a bounded scalar — a value, to that rule — the pair
    is "a value against a value" and is settled by the lattice: the
    tagged value is the answer, and the bounds are never read. `none`
    where the pair is of neither kind. -/
def retested (o : Oracle) (a b : Value) : Option (Option Value) :=
  let one (v t : Value) : Option (Option Value) :=
    match v with
    | .tagged path _ =>
      if t.isBareTypeNode && conforms path t.typeOf then (o.typeAt path).map fun node => askNode o node v
      else
        -- against a BOUNDED SCALAR over a type above it, the same rule
        -- sees two values and settles the pair by the lattice: the value,
        -- whatever the bounds say
        match t with
        | .bounded base _ _ _ _ => if conforms path base then (o.typeAt path).map fun _ => some v else none
        | _ => none
    | _ => none
  match one a b with
  | some r => some r
  | none => one b a

/-- THE INPUT TYPE OF A DECLARED PREDICATE (core/go `PredicateInputType`):
    the type EVERY signature declares for the value it tests — and none
    where that is `Any`, or the signatures disagree, or one takes
    nothing. -/
def predicateInput? (sigs : List Sig) : Option TypeId :=
  match sigs.map (fun s => match s with | .mk (p :: _) _ _ _ _ => some p.type | _ => none) with
  | some t :: rest => if t != TAny && rest.all (· == some t) then some t else none
  | _ => none

/-! ## Options

An options type is a map's schema with DEFAULTS (core/go/unify_options.go). -/

/-- THE TYPE A VALUE IS READ BY WHERE THE KERNEL ASKS ITS `Parent()`: a
    value's own type — and for a bare TYPE the node ABOVE it. A root has
    none. -/
def Value.parentType? (v : Value) : Option TypeId :=
  if v.isBareTypeNode then ((typeChain v.typeOf).drop 1).head? else some v.typeOf

/-- A FIELD'S DEFAULT (core/go `optionsDefault`): what the field is where
    the map leaves it out. A VALUE is its own default. A union's is
    `None` where an alternative is `None`, and otherwise its first
    alternative that is a value. A bare type has none: the field is
    required. -/
def optionsDefault (v : Value) : Option Value :=
  match v with
  -- (an enumeration is a union here too — and its FIRST alternative is
  -- the first it was written with, where a union's is the first in order)
  | .disjunct alts | .enumOf alts =>
    if alts.any Value.isNoneShape then some (.typeLit TNone)
    else alts.find? fun a => a.isConcrete && !a.isDisjunct
  | v => if v.isNoneShape then some v else if v.isConcrete then some v else none

/-- THE DEFAULTS A MAP LEAVES OUT: each field of the options type the
    map has no entry for and whose default is a VALUE, in the type's
    order. -/
def optionsMissing (fields entries : List (String × Value)) : List (String × Value) :=
  fields.filterMap fun (k, schema) =>
    if entries.any (·.1 == k) then none
    else match optionsDefault schema with
      | some d => if d.isConcrete && !d.isNoneShape then some (k, d) else none
      | none => none

/-- AN ARGUMENT AT AN OPTIONS SLOT ARRIVES COMPLETE (core/go
    `FillConcreteOptionDefaults`). Where a parameter's pattern is an
    options type and the argument a plain map, every field the map
    leaves out whose default is a VALUE is added, after the map's own
    entries and in the type's order — so the word reads a whole map and
    derives no default itself. The caller's entries stand as written. A
    field whose default is `None` stays absent, and so does a required
    one. With nothing to add the argument is the one handed.

    This is the rule for a plain map and a default that holds no mutable
    state; `Flex.fillOptions` is the whole of it — a FLEXIBLE map
    arrives complete and flexible, and a default that is mutable
    arrives fresh. -/
def fillOptionDefaults (fields : List (String × Value)) (m : Value) : Value :=
  match m.unquote with
  | .map entries _ | .pairs entries =>
    let missing := optionsMissing fields entries
    if missing.isEmpty then m else .map (entries ++ missing) false
  | _ => m

/-- THE BASE TYPE OF A DEFAULT (core/go `optionsBaseType`): the scalar
    family the default is of, or the type it sits at. -/
def optionsBase (v : Value) : TypeId :=
  let t := v.typeOf
  if conforms t TInteger then TInteger
  else if conforms t "Scalar/Number/Float" then "Scalar/Number/Float"
  else if conforms t TString then TString
  else if conforms t TBoolean then TBoolean
  else t

/-! ## Function shapes

A function shape is a function minus its body, and a type: its members
are the functions that SATISFY it (core/go/fnsig.go). -/

/-- DOES A SIGNATURE SATISFY A SHAPE'S ENTRY (core/go
    `fnSigSatisfiesSpecR`) — structural function subtyping:

      * the same number of parameters and of returns;
      * INPUTS ARE CONTRAVARIANT: the entry's parameter type is the
        signature's or under it — a function that takes a Number
        satisfies a shape that hands it an Integer;
      * RETURNS ARE COVARIANT: the signature's return type is the
        entry's or under it;
      * a parameter the entry lets a caller OMIT, the signature lets it
        omit too;
      * where BOTH parameters carry a pattern, the two patterns unify.

    The last is all a pattern says here, as the kernel has it (NUR447):
    a signature's pattern is not read where the entry has none — a
    function that takes only `5` satisfies a shape that hands it any
    Integer — and where both have one they need only meet, not include.

    `meets` is the unifier's own question, handed in: the rule is asked
    from inside a unification, with what that unification was armed
    with. -/
def sigSatisfiesWith (meets : Value → Value → Bool) (sig spec : Sig) : Bool :=
  match sig, spec with
  | .mk sps srs _ _ _, .mk pps prs _ _ _ =>
    sps.length == pps.length && srs.length == prs.length
      && (pps.zip sps).all (fun (pp, sp) =>
            conforms pp.type sp.type && (!pp.optional || sp.optional)
              && (match pp.declared?, sp.declared? with
                  | some a, some b => meets a b
                  | _, _ => true))
      && (srs.zip prs).all (fun (sr, pr) => conforms sr pr)

/-- IS A VALUE A MEMBER OF A FUNCTION SHAPE (core/go `fnSpecsAdmitR`): it
    is a function, and for EVERY entry of the shape one of its overloads
    satisfies it. -/
def shapeAdmitsWith (meets : Value → Value → Bool) (specs : List Sig) (v : Value) : Bool :=
  match v with
  | .fn _ sigs _ _ => specs.all fun spec => sigs.any fun sig => sigSatisfiesWith meets sig spec
  | _ => false

/-- A NAMED FUNCTION SHAPE AGAINST A TYPE (core/go `FnUndefUnifier.Unify`,
    its arm for a candidate that is no concrete value). The arm was
    written for an abstract value that "could still be a function", and
    reads the candidate's PARENT: a bare type is admitted — and handed
    back, itself — where its parent is `Function` or under it, or is
    `Any`, or is `FunctionSignature`. So a named shape "meets" the types
    directly under the top — `Scalar`, `Type` — and another named shape,
    and has no meet with `Any` or with `Function` (NUR445, as the kernel
    has it). -/
def shapeAgainstType (other : Value) : Option Value :=
  match (typeChain other.typeOf).drop 1 with
  | parent :: _ =>
    if conforms parent "Type/Function" || parent == TAny || parent == "Type/FunctionSignature" then some other
    else none
  | [] => none

/-- THE TYPED BIND'S CONSTRUCTION, inside a typed container (core/go
    `reparentSwappedElem`). The meet of a value with a NEWTYPE over its
    type is the newtype — a type, where a value went in. A typed
    container's element is not replaced by a type: the element is handed
    back TAGGED with it.

    The kernel retags whatever concrete thing went in, a union among
    them, and a union retagged reads as its new type's zero (NUR423); the
    rule is for a VALUE, and is stated for one.

    An INSTANCE carries its node itself, so retagged it is the same
    instance — its fields, its identity, the name it prints under — at
    the narrower node. That is how a typed container of `Entity` turns
    the `Resource` it is handed into an `Entity` that has a Resource's
    fields (NUR515, as the kernel has it). -/
def retagNarrowed (src unified : Value) : Value :=
  if unified.isBareTypeNode && src.isConcrete && src.isPlain then
    match src with
    | .obj _ name cls ident fields => .obj unified.typeOf name cls ident fields
    | _ => .tagged unified.typeOf src.untag
  else unified

/-- THE NAMED TYPE WITH A RULE A TYPE PARAMETER SITS UNDER: its bound,
    where that is one — or, where the bound is another parameter, what
    that one sits under. -/
def ruledAbove : Nat → Value → Option Value
  | 0, _ => none
  | fuel + 1, v =>
    match v with
    | .named _ (.typeParam _ bound true) =>
      (match bound with
       | .named _ (.typeParam _ _ _) => ruledAbove fuel bound
       | .named _ (.classType _ _ _ _ _) | .named _ (.schema _ _ _ _ _ _) => none
       | .named _ _ => some bound
       | _ => none)
    | _ => none

mutual

/-- The meet of two (word-resolved) values. `fuel` bounds the descent; any
    fuel above the combined size of the two values is enough. -/
def unifyInner (o : Oracle) : Nat → Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, a, b =>
    -- AN ENUMERATION IS A UNION to every rule below (core/go `IsDisjunct`
    -- asks only that the value sit under `Disjunct`): it is met as the
    -- union of its alternatives, named or not
    let a := a.asUnion
    let b := b.asUnion
    -- THE PREDICATE PRE-PASS (core/go `unifyInner`, its first lines). An
    -- operand that refers to a predicate TYPE — the type, or its function
    -- where the unification is armed — is asked before any other rule:
    -- two references to one predicate are that predicate; a predicate
    -- against anything with a payload is the question "is this a member",
    -- and the answer is the predicate's OUTPUT. And a union with a
    -- predicate function among its alternatives is walked first.
    let pa := predRef o a
    let pb := predRef o b
    let hasPred (alts : List Value) : Bool := o.armed && alts.any (·.isPredicateFn)
    if pa.isSome && pa == pb then some a
    else if pa.isSome && !b.isBareTypeNode then askNode o (pa.getD a) b
    else if pb.isSome && !a.isBareTypeNode then askNode o (pb.getD b) a
    else match a, b with
    | .disjunct alts, _ => if hasPred alts then unifyDisjunct o fuel alts b else unifyRest o fuel a b
    | _, .disjunct alts => if hasPred alts then unifyDisjunct o fuel alts a else unifyRest o fuel a b
    | _, _ => unifyRest o fuel a b

/-- Every rule after the predicate pre-pass. -/
def unifyRest (o : Oracle) : Nat → Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, a, b =>
    -- `Type of [B]` on either side comes before every rule but a named
    -- type's own
    if a.isTypesUnder || b.isTypesUnder then unifyTypesUnder o fuel a b else
    -- a TYPE PARAMETER on either side has an order of its own
    if a.isTypeParam || b.isTypeParam then unifyParam o fuel a b else
    match a, b with
    -- A NAMED TYPE'S OWN RULE outranks every other when exactly one side
    -- is a named type: the other is put to it whatever it is — a value, a
    -- type, a union, `Any`, `None`
    | .named _ body, .named _ _ =>
      -- two named types: the LEFT one's rule (as the kernel has it, not as
      -- a meet should be — NUR422: the answer depends on the order)
      (match body with
       | .disjunct alts | .enumOf alts => if a == b then unifySameOrSubtype a b else unifyDisjunct o fuel alts b
       | .negation inner => if a == b then unifySameOrSubtype a b else unifyNegation o fuel inner b
       -- two named bounded scalars meet as their CONTENTS do — and so
       -- does one against itself: the answer is the bounds, not the name
       -- (NUR435)
       | .bounded _ _ _ _ _ =>
         (match b with
          | .named _ (.bounded bb lb lib hb hib) => unifyBounded body (.bounded bb lb lib hb hib)
          | _ => unifySameOrSubtype a b)
       | .fnShape _ => if a == b then unifySameOrSubtype a b else shapeAgainstType b
       -- a CLASS has no rule of its own: against a named union or a
       -- named complement it is the RIGHT one's rule that speaks
       | .classType _ _ _ _ _ | .schema _ _ _ _ _ _ =>
         (match b with
          | .named _ (.disjunct alts) | .named _ (.enumOf alts) => unifyDisjunct o fuel alts a
          | .named _ (.negation inner) => unifyNegation o fuel inner a
          | .named _ (.surface _ i _ _) => if surfaceTakes o i a.typeOf then some a else none
          | _ => unifySameOrSubtype a b)
       -- a named SURFACE: itself against itself; any other named type is
       -- the meet where it, or a type above it, exposes the surface
       | .surface _ i _ _ =>
         if a == b then some a else if surfaceTakes o i b.typeOf then some b else none
       | _ => unifySameOrSubtype a b)
    | .named _ body, _ => unifyNamed o fuel a body b
    | _, .named _ body => unifyNamed o fuel b body a
    -- a disjunct rules next, whichever side it is on
    | .disjunct alts, _ => unifyDisjunct o fuel alts b
    | _, .disjunct alts => unifyDisjunct o fuel alts a
    -- then a complement — before the roots and `Any`
    | .negation inner, _ => unifyNegation o fuel inner b
    | _, .negation inner => unifyNegation o fuel inner a
    -- A SURFACE MET AS ITSELF speaks next — after a named type's rule, a
    -- union's and a complement's, and BEFORE the roots and `Any`, which
    -- it refuses as it refuses anything that exposes nothing
    | .surface _ _ _ _, _ => surfaceAgainst o a b
    | _, .surface _ _ _ _ => surfaceAgainst o b a
    | _, _ =>
      if a.isNeverShape then foldDegen Value.isNeverShape a b
      else if b.isNeverShape then foldDegen Value.isNeverShape b a
      else if a.isNoneShape then (if b.isAnyShape then some a else foldDegen Value.isNoneShape a b)
      else if b.isNoneShape then (if a.isAnyShape then some b else foldDegen Value.isNoneShape b a)
      else if a.isAbsentShape then foldDegen Value.isAbsentShape a b
      else if b.isAbsentShape then foldDegen Value.isAbsentShape b a
      else if a.isAnyShape then some b
      else if b.isAnyShape then some a
      -- a value tagged with a predicate type, against a type above it, is
      -- put to its predicate again (NUR448, as the kernel has it)
      else if (retested o a b).isSome then (retested o a b).join
      -- A CLASS TYPE (core/go `unifyObjectType`): against the same class —
      -- the same declaration — it is itself, and two different classes
      -- have no meet; against a type under its node, that type; against a
      -- value that sits at its node or under it — an instance — the value
      else if (match a with | .classType _ _ _ _ _ => true | _ => false)
          || (match b with | .classType _ _ _ _ _ => true | _ => false) then
        (match a, b with
         | .classType _ ia _ _ _, .classType _ ib _ _ _ => if ia == ib then some a else none
         | .classType p _ _ _ _, other => if conforms other.typeOf p then some other else none
         | other, .classType p _ _ _ _ => if conforms other.typeOf p then some other else none
         | _, _ => none)
      -- A RECORD TYPE IS EXCLUSIVE (core/go `unifyMapFamily`: "Record only
      -- unifies with Record"): against another record the fields meet
      -- pairwise — the same fields, in the same order — and against
      -- anything else there is no meet: not a map that has its fields,
      -- not `Map`
      else if (match a with | .record _ => true | _ => false) || (match b with | .record _ => true | _ => false) then
        (match a, b with
         | .record fa, .record fb => (unifyFields o fuel fa fb).map .record
         | _, _ => none)
      -- A TABLE TYPE IS EXCLUSIVE TOO (core/go `unifyListFamily`: "Table
      -- only unifies with Table"): against another table the two records
      -- meet, and the meet is the table of that record; against anything
      -- else there is no meet — not a list of rows that have its fields,
      -- not the empty list, not `List`
      else if (match a with | .table _ => true | _ => false) || (match b with | .table _ => true | _ => false) then
        (match a, b with
         | .table fa, .table fb => (unifyFields o fuel fa fb).map .table
         | _, _ => none)
      -- AN OPTIONS TYPE (core/go `unifyOptionsFamily`): against another
      -- the fields meet by NAME, in the left one's order; against a plain
      -- map the map is checked and its missing fields filled; `Map` and
      -- `Node` leave it standing; anything else has no meet
      else if (match a with | .options _ => true | _ => false) || (match b with | .options _ => true | _ => false) then
        (match a, b with
         | .options fa, .options fb =>
           if fa.length != fb.length then none else (unifyBag o fuel fa fb).map .options
         | .options f, other => optionsAgainst o fuel f other
         | other, .options f => optionsAgainst o fuel f other
         | _, _ => none)
      -- A FUNCTION SHAPE (core/go `unifyFnUndefShape`): against a FUNCTION
      -- that satisfies it the meet is the function; against anything
      -- else — another shape, itself, a type — there is none (NUR445, as
      -- the kernel has it)
      else if (match a with | .fnShape _ => true | _ => false) || (match b with | .fnShape _ => true | _ => false) then
        (match a, b with
         | .fnShape specs, .fn _ _ _ _ =>
           if shapeAdmitsWith (fun x y => (unifyInner o fuel (resolveWordsDeep x) (resolveWordsDeep y)).isSome) specs b then some b else none
         | .fn _ _ _ _, .fnShape specs =>
           if shapeAdmitsWith (fun x y => (unifyInner o fuel (resolveWordsDeep x) (resolveWordsDeep y)).isSome) specs a then some a else none
         | _, _ => none)
      else
        -- A FLEXIBLE CONTAINER IS OF ITS FAMILY to the rules below — a
        -- flexible list is a list, a flexible map a map — and what
        -- differs is said where it differs:
        --   * the two flexible TYPES are nominal (core/go
        --     `unifyFlexLiteral`): `FlexList` meets itself, a flexible
        --     list, and a value tagged under it — and nothing else: not a
        --     plain list, and not `List`, the type above it;
        --   * against a TYPED container a flexible one stays flexible —
        --     a new one, of the members' meets;
        --   * against another container, member by member, the meet is a
        --     PLAIN container, flexible or not as the two were.
        let isFlexList (v : Value) : Bool := match v with | .flex _ (.list _ _) => true | _ => false
        let isFlexMap (v : Value) : Bool := match v with | .flex _ (.map _ _) => true | _ => false
        let listy (v : Value) : Bool := v.isListShape || isFlexList v
        let mapy (v : Value) : Bool := v.isMapShape || isFlexMap v
        let flexAgainst (t : TypeId) (isF : Value → Bool) (lit other : Value) : Option Value :=
          if other == lit then some lit
          else if isF other then some other
          else if other.isConcrete && conforms other.typeOf t then some other
          else none
        let aNode := a == .typeLit TNode
        let bNode := b == .typeLit TNode
        if aNode && bNode then some a
        else if aNode || bNode then
          let other := if bNode then a else b
          if mapy other || listy other then some other
          else match other.bareType? with
            | some t => if conforms t TNode then some other else none
            | none => none
        else
          let aListLit := a == .typeLit TList
          let bListLit := b == .typeLit TList
          let aMapLit := a == .typeLit TMap
          let bMapLit := b == .typeLit TMap
          let aFlexListLit := a == .typeLit "Node/List/FlexList"
          let bFlexListLit := b == .typeLit "Node/List/FlexList"
          let aFlexMapLit := a == .typeLit "Node/Map/FlexMap"
          let bFlexMapLit := b == .typeLit "Node/Map/FlexMap"
          if listy a || listy b || aListLit || bListLit || aFlexListLit || bFlexListLit then
            if aFlexListLit then flexAgainst "Node/List/FlexList" isFlexList a b
            else if bFlexListLit then flexAgainst "Node/List/FlexList" isFlexList b a
            else if aListLit then (if listy b || bListLit then some b else none)
            else if bListLit then (if listy a then some a else none)
            else match a, b with
              | .typedList ca _, .typedList cb _ =>
                (unifyInner o fuel ca cb).map (fun c => .typedList c [])
              | .typedList c _, .list elems _ => (unifyAllWith o fuel c elems).map (.list · false)
              | .list elems _, .typedList c _ => (unifyAllWith o fuel c elems).map (.list · false)
              | .typedList c _, .flex _ (.list elems _) | .flex _ (.list elems _), .typedList c _ =>
                (unifyAllWith o fuel c elems).map (fun es => .flex 0 (.list es false))
              | .list ea _, .list eb _ | .flex _ (.list ea _), .list eb _ | .list ea _, .flex _ (.list eb _)
              | .flex _ (.list ea _), .flex _ (.list eb _) => (unifyZip o fuel ea eb).map (.list · false)
              | _, _ => none
          else if mapy a || mapy b || aMapLit || bMapLit || aFlexMapLit || bFlexMapLit then
            if aFlexMapLit then flexAgainst "Node/Map/FlexMap" isFlexMap a b
            else if bFlexMapLit then flexAgainst "Node/Map/FlexMap" isFlexMap b a
            else if aMapLit then (if mapy b || bMapLit then some b else none)
            else if bMapLit then (if mapy a then some a else none)
            else match a, b with
              | .typedMap ca _, .typedMap cb _ =>
                (unifyInner o fuel ca cb).map (fun c => .typedMap c [])
              | .typedMap c _, .map entries _ => (unifyEntriesWith o fuel c entries).map (.map · false)
              | .map entries _, .typedMap c _ => (unifyEntriesWith o fuel c entries).map (.map · false)
              | .typedMap c _, .flex _ (.map entries _) | .flex _ (.map entries _), .typedMap c _ =>
                (unifyEntriesWith o fuel c entries).map (fun es => .flex 0 (.map es false))
              | .map ea _, .map eb _ | .flex _ (.map ea _), .map eb _ | .map ea _, .flex _ (.map eb _)
              | .flex _ (.map ea _), .flex _ (.map eb _) => unifyMaps o fuel ea eb
              | _, _ => none
          else match a, b with
            -- a bounded scalar's own rule, after the containers'
            | .bounded _ _ _ _ _, _ | _, .bounded _ _ _ _ _ => unifyBounded a b
            | _, _ => unifySameOrSubtype a b

/-- `Type of [B]` ON EITHER SIDE (core/go `unifyBoundedType`, the FIRST
    of the folds — after a named type's own rule, where the other side is
    one that has a rule). Against another `Type of [C]` the meet is the
    one with the NARROWER bound, and two bounds neither of which is under
    the other have none. Against anything else the meet is the other
    side, where it is a TYPE WITHIN THE BOUND (`typeWithin`). So a value
    is no member; and neither is `Any`, nor `None` — each a type, and
    neither under a bound of its own choosing (NUR480, as the kernel has
    it). -/
def unifyTypesUnder (o : Oracle) : Nat → Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, a, b =>
    let ruled (v : Value) : Bool :=
      match v with
      | .named _ (.typeParam _ _ _) | .named _ (.classType _ _ _ _ _) | .named _ (.schema _ _ _ _ _ _) => false
      | .named _ _ => true
      | _ => false
    let fold : Option Value :=
      match a, b with
      | .typesUnder ba _, .typesUnder bb _ =>
        if conforms ba.typeOf bb.typeOf then some a
        else if conforms bb.typeOf ba.typeOf then some b
        else none
      | .typesUnder bound c, other => if typeWithin o fuel bound c other then some other else none
      | other, .typesUnder bound c => if typeWithin o fuel bound c other then some other else none
      | _, _ => none
    match a, b with
    | .named _ body, _ => if ruled a then unifyNamed o fuel a body b else fold
    | _, .named _ body => if ruled b then unifyNamed o fuel b body a else fold
    | _, _ => fold

/-- IS `v` A TYPE WITHIN THE BOUND (core/go `boundedTypeSatisfied`): it is
    a TYPE — a bare node, a type's body, a function — and either a bare
    type at the bound's node or under it; or a member of the bound, as
    the bound answers for any value; or — where the bound was written as
    the NAME of a type with content (`byContent`) — something that
    unifies with that content, so that a union's alternatives are each
    within `Un/t`. -/
def typeWithin (o : Oracle) : Nat → Value → Bool → Value → Bool
  | 0, _, _, _ => false
  | fuel + 1, bound, byContent, v =>
    v.is TType &&
    ((v.isBareTypeNode && conforms v.typeOf bound.typeOf)
     || (match bound with
         | .typeLit t => v.is t
         | .newtype p => conforms v.typeOf p
         | .named _ _ => memberOf o fuel bound v
         | _ => false)
     || (byContent && match bound with
         | .named _ body => (unifyInner o fuel (resolveWordsDeep v) (resolveWordsDeep body)).isSome
         | _ => false))

/-- A TYPE PARAMETER ON EITHER SIDE (core/go `unifyInner`, read for a
    placeholder: a bare node with no rule of the named kind, whose own
    rule is the LAST of the folds).

      * The other side a named type WITH a rule — a union, a complement,
        a bounded scalar, a function shape, a predicate, a surface, a
        literal or a container: that rule, the placeholder put to it as
        any bare type is.
      * Then a union, a complement and a surface met as themselves, the
        roots and `Any`, and a class met as itself — each as it rules
        anything else. So `None` has no meet with a parameter, whatever
        the parameter's bound; and `Any` leaves the parameter standing.
      * Then THE PARAMETER'S OWN RULE (core/go `unifyTypeParam`): against
        itself it is itself; anything it ADMITS (`paramAdmits`) is the
        meet. Where both sides are parameters it is the LEFT one's rule
        that speaks, and only that one — so two parameters can have a
        meet one way round and none the other (as the kernel has it). -/
def unifyParam (o : Oracle) : Nat → Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, a, b =>
    let ruled (v : Value) : Bool :=
      match v with
      | .named _ (.typeParam _ _ _) | .named _ (.classType _ _ _ _ _) | .named _ (.schema _ _ _ _ _ _) => false
      | .named _ _ => true
      | _ => false
    match a, b with
    | .named _ body, _ =>
      if ruled a then unifyNamed o fuel a body b
      else (match b with
        | .named _ bodyB =>
          if ruled b then
            -- two bare nodes are walked from the LEFT one's first (core/go
            -- `dispatchUnifier`): a parameter that sits UNDER a named
            -- type with a rule — its bound — meets THAT type's rule
            -- before the right side's. Against the bound itself the rule
            -- is the bound's, the parameter put to it. Against any other
            -- type the bound's rule finds neither side its own, and
            -- leaves the pair to the lattice
            (match ruledAbove (a.size + 1) a with
             | some x => if x == b then unifyNamed o fuel b bodyB a else unifySameOrSubtype a b
             | none => unifyNamed o fuel b bodyB a)
          else paramFolds o fuel a b
        | _ => paramFolds o fuel a b)
    | _, .named _ body => if ruled b then unifyNamed o fuel b body a else paramFolds o fuel a b
    | _, _ => paramFolds o fuel a b

/-- The folds a type parameter meets after the named rules, in the
    kernel's order (`unifyFolds`), the parameter's own last. -/
def paramFolds (o : Oracle) : Nat → Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, a, b =>
    match a, b with
    | .disjunct alts, _ => unifyDisjunct o fuel alts b
    | _, .disjunct alts => unifyDisjunct o fuel alts a
    | .negation inner, _ => unifyNegation o fuel inner b
    | _, .negation inner => unifyNegation o fuel inner a
    | .surface _ _ _ _, _ => surfaceAgainst o a b
    | _, .surface _ _ _ _ => surfaceAgainst o b a
    | _, _ =>
      if a.isNeverShape then foldDegen Value.isNeverShape a b
      else if b.isNeverShape then foldDegen Value.isNeverShape b a
      else if a.isNoneShape then (if b.isAnyShape then some a else foldDegen Value.isNoneShape a b)
      else if b.isNoneShape then (if a.isAnyShape then some b else foldDegen Value.isNoneShape b a)
      else if a.isAbsentShape then foldDegen Value.isAbsentShape a b
      else if b.isAbsentShape then foldDegen Value.isAbsentShape b a
      else if a.isAnyShape then some b
      else if b.isAnyShape then some a
      else match a, b with
        | .classType p _ _ _ _, other => if conforms other.typeOf p then some other else none
        | other, .classType p _ _ _ _ => if conforms other.typeOf p then some other else none
        | _, _ =>
          let ph := if a.isTypeParam then a else b
          let other := if a.isTypeParam then b else a
          -- the same parameter on both sides: ONE node, whichever of
          -- its references carries the bound
          if ph == other || (other.isTypeParam && ph.typeOf == other.typeOf) then some ph
          else if paramAdmits o fuel ph other then some other else none

/-- WHAT A TYPE PARAMETER ADMITS (core/go `genParamUnifier.matchR`):

      * what sits UNDER its own node — a later parameter bounded by it;
      * with no bound, anything;
      * with a bound that IS a node — a builtin type, a named type, a
        newtype, a class, a surface — what is a MEMBER of that node: a
        value of the type, and a type at the node or under it;
      * with any other bound — a union written in place, a typed
        container — what UNIFIES with the bound.

    A BOUND MAY HOLD ITS OWN PARAMETER (an F-bound: `T extends [:T]`,
    the lists of what `T` admits). The parameter met inside the bound is
    the parameter whose bound it is, and admits what that one does: the
    question is asked again, one level in. `[]` and `[[]]` are members;
    `[1]` is not, `1` being no list. -/
def paramAdmits (o : Oracle) : Nat → Value → Value → Bool
  | 0, _, _ => false
  | fuel + 1, node, v =>
    match node with
    | .named path (.typeParam _ bound hasBound) =>
      -- a reference from inside the bound being walked: the parameter
      match (if hasBound then none else o.paramAt path) with
      | some whole => paramAdmits o fuel whole v
      | none =>
        (match v.parentType? with | some p => conforms p path | none => false)
        || !hasBound
        || (match bound with
            | .typeLit t => v.is t
            | .newtype p => conforms v.typeOf p
            | .classType p _ _ _ _ => conforms v.typeOf p
            | .surface p i name _ =>
              if v.isBareTypeNode || name.isEmpty then conforms v.typeOf p else surfaceTakes o i v.typeOf
            | .named _ _ => memberOf o fuel bound v
            | _ => (unifyInner (o.walking path node) fuel (resolveWordsDeep v) (resolveWordsDeep bound)).isSome)
    | _ => false

/-- IS `v` A MEMBER of the named type `node` (the node's `Match`: core/go
    `DisjunctUnifier.Match`, `BindingBodyUnifier.Match`,
    `PredicateUnifier.Match`, `genParamUnifier.Match`) — see
    `memberMatchO`, which is this asked from outside a unification. -/
def memberOf (o : Oracle) : Nat → Value → Value → Bool
  | 0, _, _ => false
  | fuel + 1, node, v =>
    let meets (x y : Value) : Bool := (unifyInner o fuel (resolveWordsDeep x) (resolveWordsDeep y)).isSome
    match node with
    | .named path (.disjunct alts) | .named path (.enumOf alts) =>
      if v.isTypeLiteral then conforms v.typeOf path else (unifyDisjunct o fuel alts v).isSome
    | .named path (.negation inner) =>
      if v.isBareTypeNode then conforms v.typeOf path else (unifyNegation o fuel inner v).isSome
    | .named path (.bounded base lo li hi hInc) =>
      if v.isBareTypeNode then conforms v.typeOf path
      else conforms v.typeOf base && boundedCheck lo li hi hInc v
    | .named path (.fnShape specs) =>
      if v.isBareTypeNode then conforms v.typeOf path else shapeAdmitsWith meets specs v
    | .named path (.fn name sigs ident true) =>
      if !v.isConcrete then conforms v.typeOf path
      else
        (match predicateInput? sigs with
         | some t => conforms v.typeOf t
         | none => true)
        && (o.ask (.fn name sigs ident true) v).isSome
    -- a class is nominal: its members sit at its node, or under it
    | .named path (.classType _ _ _ _ _) => conforms v.typeOf path
    -- a generic schema's members are its instantiations' — values at a
    -- node under its own
    | .named path (.schema _ _ _ _ _ _) => conforms v.typeOf path
    -- a type parameter's are what it admits
    | .named _ (.typeParam _ _ _) => paramAdmits o fuel node v
    -- a surface's members are the values of a type that exposes it; a TYPE
    -- is asked only whether it is the surface
    | .named path (.surface _ i _ _) =>
      if v.isBareTypeNode then conforms v.typeOf path else surfaceTakes o i v.typeOf
    | .named path body =>
      if !v.isConcrete then conforms v.typeOf path else meets v body
    | _ => false

/-- THE FIELDS OF TWO RECORD TYPES (core/go `unifyFieldBags`, order-strict):
    as many on each side, the same names in the same order, and each
    pair of field types meeting. -/
def unifyFields (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, [], [] => some []
  | fuel + 1, (ka, va) :: ra, (kb, vb) :: rb =>
    if ka != kb then none
    else
      match unifyInner o fuel va vb, unifyFields o fuel ra rb with
      | some v, some rest => some ((ka, v) :: rest)
      | _, _ => none
  | _ + 1, _, _ => none

/-- THE FIELDS OF TWO OPTIONS TYPES (core/go `unifyFieldBags`, order-free):
    every field of the left is a field of the right, and the two meet;
    the result keeps the left's order. -/
def unifyBag (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, [], _ => some []
  | fuel + 1, (k, va) :: ra, fb =>
    match fb.lookup k with
    | none => none
    | some vb =>
      match unifyInner o fuel va vb, unifyBag o fuel ra fb with
      | some v, some rest => some ((k, v) :: rest)
      | _, _ => none

/-- AN OPTIONS TYPE AGAINST A VALUE THAT IS NOT ONE (core/go
    `unifyOptionsFamily`). `Map` — and `Node`, which stands for it —
    leave the options type standing. A PLAIN MAP is checked against it: a
    key the options type does not have is refused; each field, in the
    options' order, is the map's value where the map has one that the
    field takes, and the field's default where it has none — a field
    with no default is required. The meet is the filled map. A record, a
    typed map and anything that is no map have no meet. -/
def optionsAgainst (o : Oracle) : Nat → List (String × Value) → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, fields, other =>
    match other with
    | .typeLit t => if t == TMap || t == TNode then some (.options fields) else none
    -- (a FLEXIBLE map is checked as the map it is, and the meet is the
    -- filled map — a plain one)
    | .map entries _ | .flex _ (.map entries _) =>
      if entries.any (fun (k, _) => (fields.lookup k).isNone) then none
      else (optionsFill o fuel fields entries).map (.map · false)
    | _ => none

def optionsFill (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, [], _ => some []
  | fuel + 1, (k, optVal) :: rest, entries =>
    let here : Option Value := match entries.lookup k with
      | none => optionsDefault optVal
      -- the map's values have their words resolved; the options type's
      -- own fields are read as they were written
      | some cVal => optionsField o fuel optVal (resolveWordsDeep cVal)
    match here, optionsFill o fuel rest entries with
    | some v, some more => some ((k, v) :: more)
    | _, _ => none

/-- ONE FIELD AGAINST THE MAP'S VALUE (core/go `unifyOptionsField`). A
    union: the first alternative that takes the value. A DEFAULT — any
    field that is a value — takes any value of the default's base type,
    whatever the default is. A bare type: the two are unified. -/
def optionsField (o : Oracle) : Nat → Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, optVal, cVal =>
    match optVal with
    | .disjunct alts | .enumOf alts => optionsAlts o fuel alts cVal
    | _ =>
      if optVal.isConcrete then
        (if cVal.parentType?.any (conforms · (optionsBase optVal)) then some cVal else none)
      else unifyInner o fuel optVal cVal

def optionsAlts (o : Oracle) : Nat → List Value → Value → Option Value
  | 0, _, _ => none
  | _ + 1, [], _ => none
  | fuel + 1, alt :: rest, cVal =>
    match optionsField o fuel alt cVal with
    | some v => some v
    | none => optionsAlts o fuel rest cVal

/-- A NAMED TYPE against anything that is not one (core/go
    `DisjunctUnifier.Unify`, `BindingBodyUnifier.Unify`). What the type
    was declared with decides.

      * A UNION: the other side is put to the alternatives, exactly as it
        would be to the union written in place.
      * ANYTHING ELSE — a literal, a list or a map, a typed container:
        the type has one question, "is this VALUE a member". A value is
        unified with the content, and the answer is the value as that
        unification leaves it — never the type. A TYPE on the other side
        is no member to test: the pair is settled by the lattice, where
        the named type sits under the node its content sits at. -/
def unifyNamed (o : Oracle) : Nat → Value → Value → Value → Option Value
  | 0, _, _, _ => none
  | fuel + 1, node, body, other =>
    match body with
    | .disjunct alts | .enumOf alts => unifyDisjunct o fuel alts other
    | .negation inner => unifyNegation o fuel inner other
    -- a named bounded scalar: against another bounded scalar, the
    -- intersection; against a value, the check; against a type, the
    -- lattice — where the NODE sits under the base
    | .bounded base lo li hi hInc =>
      (match other with
       | .bounded _ _ _ _ _ => unifyBounded body other
       | _ =>
         if !other.isConcrete then unifySameOrSubtype node other
         else if conforms other.typeOf base && boundedCheck lo li hi hInc other then some other
         else none)
    -- A NAMED FUNCTION SHAPE (core/go `FnUndefUnifier.Unify`): a function
    -- that satisfies it is the meet; any other value is no member. A
    -- TYPE is not settled by the lattice here (`shapeAgainstType`)
    | .fnShape specs =>
      if !other.isConcrete then shapeAgainstType other
      else if shapeAdmitsWith (fun x y => (unifyInner o fuel (resolveWordsDeep x) (resolveWordsDeep y)).isSome) specs other then some other
      else none
    -- A DECLARED PREDICATE (core/go `PredicateUnifier.Unify`, by
    -- `unifyMembership`): a value is put to the predicate, and the answer
    -- is the predicate's OUTPUT; a type is settled by the lattice, where
    -- the node sits under the predicate's input type
    | .fn _ _ _ true =>
      if !other.isConcrete then unifySameOrSubtype node other
      else o.ask body other
    -- A NAMED CLASS carries no rule of its own: it is a node, and the
    -- lattice settles it — an instance at the node or under it is the
    -- meet, and so is a class under it. Against a class met as ITSELF,
    -- with no name in the way, the node is what is put to the class: it
    -- is the meet where it sits at the class or under it
    -- A NAMED SURFACE (core/go `surfaceUnifier.Unify`): the other side is
    -- the meet where its type, or a type above it, exposes the surface —
    -- a value and a type alike; and nothing else is, `Any` and `None`
    -- included (NUR465, as the kernel has it)
    | .surface _ i _ _ => if surfaceTakes o i other.typeOf then some other else none
    -- (a GENERIC SCHEMA carries no rule of its own either: its
    -- instantiations are nodes under its node, and the lattice settles
    -- it as it settles a class)
    | .classType _ _ _ _ _ | .schema _ _ _ _ _ _ =>
      (match other with
       | .classType p _ _ _ _ => if conforms node.typeOf p then some node else none
       -- a function shape met as itself has a meet with a function and
       -- with nothing else (NUR445) — not with a schema of function
       -- shapes, which sits under `FunctionSignature`
       | .fnShape _ => none
       -- a surface met as itself asks whether the class exposes it
       | .surface _ _ _ _ => surfaceAgainst o other node
       -- a union and a complement put the node to their own rule
       | .disjunct alts | .enumOf alts => unifyDisjunct o fuel alts node
       | .negation inner => unifyNegation o fuel inner node
       | _ => unifySameOrSubtype node other)
    | _ =>
      if !other.isConcrete then unifySameOrSubtype node other
      else unifyInner o fuel (resolveWordsDeep other) (resolveWordsDeep body)

/-- A COMPLEMENT against anything (core/go `unifyNegation`).

      * `Any` leaves the complement whole.
      * A VALUE — anything with a payload, a union or another complement
        among them — is a member exactly when it does NOT unify with the
        inner type: then the answer is the value, and otherwise nothing.
      * A TYPE is refused when it is wholly inside the inner type — it is
        the inner type or under it — and is otherwise handed back WHOLE:
        the complement cannot carve a part out of a type. "Inside" is read
        off the inner type's NODE, so a complement of a literal or of a
        typed container reads as the complement of its whole type here
        (NUR431); and where the inner type is itself a union or a
        complement the test is not made, and the type passes.

    Two complements have no meet of their own: one is a VALUE to the
    other's rule, and unifies with its inner type unless that type is
    wholly inside its own (NUR430). -/
def unifyNegation (o : Oracle) : Nat → Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, inner, val =>
    if val.isAnyShape then some (.negation inner)
    else if val.isConcrete then
      (if (unifyInner o fuel inner val).isNone then some val else none)
    else
      let plainRef := match inner with | .disjunct _ | .enumOf _ | .negation _ => false | _ => true
      if plainRef && conforms val.typeOf inner.typeOf then none else some val

/-- A disjunct against a value (core/go/unify_disjunct.go `unifyDisjunct`).
    ONE rule: the meet is the disjunct of the meets of its alternatives
    with that value.

      * The EMPTY disjunct denotes the empty set: it is `Never`, and the
        pair is settled as `Never` against the other side.
      * `Any` leaves the disjunct whole.
      * Against another DISJUNCT, or against a TYPE — anything that is
        not a value through and through — every alternative's meet is
        gathered and reduced to its canonical alternatives: nothing if no
        pair unifies, the one meet itself if one survives.
      * Against a VALUE every alternative that admits it answers that same
        value, so the first one that does is the answer.

    A map alternative is an open PATTERN: it admits a map value carrying
    its keys (`openUnifyEntries`), narrows a map shape carrying them
    (`narrowShape`), and meets another pattern as the two merged
    (`mergePatterns`). -/
def unifyDisjunct (o : Oracle) : Nat → List Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, alts, val =>
    if alts.isEmpty then unifyInner o fuel (.typeLit TNever) val
    else if val.isAnyShape then some (.disjunct alts)
    else
      -- the others: a second disjunct's alternatives (patterns, where
      -- they are maps), or the one type standing against the disjunct
      let others : Option (Bool × List Value) :=
        match val with
        | .disjunct os => some (true, os)
        | v => if v.isPlain then none else some (false, [v])
      match others with
      | none => unifyAlts o fuel alts val
      | some (patterns, os) =>
        match simplifyDisjunctAlts (meetsOfAll o fuel patterns alts os) with
        | [] => none
        | [v] => some v
        | vs => some (.disjunct vs)

def unifyAlts (o : Oracle) : Nat → List Value → Value → Option Value
  | 0, _, _ => none
  | _ + 1, [], _ => none
  | fuel + 1, alt :: rest, val =>
    match alt, val with
    | .map pe _, .map ce _ =>
      if openUnifyEntries o fuel pe ce then some val else unifyAlts o fuel rest val
    | _, _ =>
      match unifyInner o fuel alt val with
      | some u => some u
      | none => unifyAlts o fuel rest val

/-- Every alternative of the disjunct against every one of the others:
    the meets that exist, in pair order. `patterns` says the others are a
    second disjunct's alternatives rather than the one type standing
    against the disjunct. -/
def meetsOfAll (o : Oracle) : Nat → Bool → List Value → List Value → List Value
  | 0, _, _, _ => []
  | _ + 1, _, [], _ => []
  | fuel + 1, patterns, a :: as, bs => meetsOfOne o fuel patterns a bs ++ meetsOfAll o fuel patterns as bs

/-- One alternative against each of the others. A map alternative meets
    another map alternative as one merged pattern, and a map shape by
    narrowing it; a meet that is itself a disjunct contributes its
    alternatives. -/
def meetsOfOne (o : Oracle) : Nat → Bool → Value → List Value → List Value
  | 0, _, _, _ => []
  | _ + 1, _, _, [] => []
  | fuel + 1, patterns, a, b :: bs =>
    let here : List Value :=
      match a, b with
      | .map ea _, .map eb _ =>
        (match (if patterns then mergePatterns o fuel ea eb else narrowShape o fuel ea eb) with
         | some m => [m]
         | none => [])
      | _, _ =>
        match unifyInner o fuel a b with
        | some (.disjunct inner) => inner
        | some m => [m]
        | none => []
    here ++ meetsOfOne o fuel patterns a bs

/-- A map alternative against a map SHAPE — a map that is not a value
    through and through (`narrowMapShape`). The test is the open one a
    map value takes: every key the pattern names must unify with the
    shape's, a key the shape lacks standing as `Absent`. The answer is the
    shape with each of those keys narrowed to the meet of the two. -/
def narrowShape (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Option Value
  | 0, _, _ => none
  | fuel + 1, pattern, shape =>
    (narrowKeys o fuel pattern shape).map fun narrowed =>
      .map (shape.map fun (k, v) => (k, (narrowed.lookup k).getD v)) false

def narrowKeys (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, [], _ => some []
  | fuel + 1, (k, pv) :: rest, shape =>
    let sv := (shape.lookup k).getD (.typeLit TAbsent)
    match unifyInner o fuel (resolveWordsDeep pv) (resolveWordsDeep sv), narrowKeys o fuel rest shape with
    | some m, some ms => if (shape.lookup k).isSome then some ((k, m) :: ms) else some ms
    | _, _ => none

/-- The meet of two map alternatives (`mergeMapPatterns`). Each admits any
    map carrying its keys, so both admit the maps carrying the keys of
    either: every key of the left, a shared key holding the meet of its
    two values, then the right's extra keys. A shared key whose values do
    not unify leaves no map both admit. -/
def mergePatterns (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Option Value
  | 0, _, _ => none
  | fuel + 1, ea, eb =>
    (mergeShared o fuel ea eb).map fun l =>
      .map (l ++ eb.filter (fun (k, _) => (ea.lookup k).isNone)) false

def mergeShared (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, [], _ => some []
  | fuel + 1, (k, av) :: rest, other =>
    let here : Option Value :=
      match other.lookup k with
      | some bv => unifyInner o fuel (resolveWordsDeep av) (resolveWordsDeep bv)
      | none => some av
    match here, mergeShared o fuel rest other with
    | some u, some us => some ((k, u) :: us)
    | _, _ => none

/-- Open map unification: every key the pattern names must unify, a key
    the candidate lacks standing as `Absent`; extra candidate keys pass. -/
def openUnifyEntries (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Bool
  | 0, _, _ => false
  | _ + 1, [], _ => true
  | fuel + 1, (k, pv) :: rest, cand =>
    let cv := (cand.lookup k).getD (.typeLit TAbsent)
    (unifyInner o fuel (resolveWordsDeep pv) (resolveWordsDeep cv)).isSome
      && openUnifyEntries o fuel rest cand

/-- Element-wise unification of two lists of equal length. -/
def unifyZip (o : Oracle) : Nat → List Value → List Value → Option (List Value)
  | 0, _, _ => none
  | _ + 1, [], [] => some []
  | fuel + 1, x :: xs, y :: ys =>
    match unifyInner o fuel x y, unifyZip o fuel xs ys with
    | some u, some us => some (u :: us)
    | _, _ => none
  | _ + 1, _, _ => none

/-- Every element against one child constraint. An element NARROWED INTO
    A NEWTYPE — its meet with the child is the newtype itself — is the
    element, tagged (`retagNarrowed`). -/
def unifyAllWith (o : Oracle) : Nat → Value → List Value → Option (List Value)
  | 0, _, _ => none
  | _ + 1, _, [] => some []
  | fuel + 1, c, x :: xs =>
    match unifyInner o fuel c x, unifyAllWith o fuel c xs with
    | some u, some us => some (retagNarrowed x u :: us)
    | _, _ => none

def unifyEntriesWith (o : Oracle) : Nat → Value → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, _, [] => some []
  | fuel + 1, c, (k, x) :: xs =>
    match unifyInner o fuel c x, unifyEntriesWith o fuel c xs with
    | some u, some us => some ((k, retagNarrowed x u) :: us)
    | _, _ => none

/-- Two plain maps: CLOSED. Every key of either must unify with the
    other's value for it, a missing key standing as `Absent`; a key whose
    meet is `Absent` is dropped. Key order follows the left map, then the
    right map's extra keys. -/
def unifyMaps (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Option Value
  | 0, _, _ => none
  | fuel + 1, ea, eb =>
    match unifySide o fuel ea eb, unifySide o fuel (eb.filter (fun (k, _) => (ea.lookup k).isNone)) [] with
    | some l, some r => some (.map (l ++ r) false)
    | _, _ => none

def unifySide (o : Oracle) : Nat → List (String × Value) → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, [], _ => some []
  | fuel + 1, (k, av) :: rest, other =>
    let bv := (other.lookup k).getD (.typeLit TAbsent)
    match unifyInner o fuel av bv, unifySide o fuel rest other with
    | some u, some us => if u.isAbsentShape then some us else some ((k, u) :: us)
    | _, _ => none

end

/-- THE COMPLEMENT OF A TYPE (core/go `NegateType`, the `tnot` word). A
    name bound to a type that carries content is its content. The
    complement of `Never` is `Any`, and of `Any` `Never`; the complement
    of a complement is the inner type; anything else is negated as it
    stands.

    And, as the kernel has it (NUR436), the complement of a type that
    sits DIRECTLY UNDER `Any` is `Never` too — `Scalar`, `Node`, `Word`,
    `Type`, and a newtype of `Any`: the kernel's test for "is this Any"
    reads a type literal's PARENT. -/
def negateType (v : Value) : Value :=
  let inner : Value := match v.unquote with
    -- (a TYPE PARAMETER is its node: its rule is the placeholder's, and
    -- the complement of one admits what the parameter does not)
    | .named path (.typeParam n b hb) => .named path (.typeParam n b hb)
    | .named _ body => body
    | v => v
  -- the node sits directly under the top
  let underTop (t : TypeId) : Bool := (typeChain t).drop 1 == [TAny]
  match inner with
  | .typeLit t =>
    if t == TNever then .typeLit TAny
    else if t == TAny || underTop t then .typeLit TNever
    else .negation inner
  | .newtype path => if underTop path then .typeLit TNever else .negation inner
  | .negation x => x
  -- THE COMPLEMENT OF A BOUNDED SCALAR is taken WITHIN ITS BASE — the
  -- other side of each bound, with the bound's inclusiveness flipped —
  -- and joined with everything that is not of the base at all
  | .bounded base lo li hi hInc =>
    let below : List Value := match lo with
      | some l => [.bounded base none false (some l) (!li)]
      | none => []
    let above : List Value := match hi with
      | some h => [.bounded base (some h) (!hInc) none false]
      | none => []
    let within := if lo.isNone && hi.isNone then [.typeLit base] else below ++ above
    (match simplifyDisjunctAlts (within ++ [.negation (.typeLit base)]) with
     | [] => .typeLit TNever
     | [v] => v
     | vs => .disjunct vs)
  | _ => .negation inner

/-- THE BASE OF A BOUNDED SCALAR (core/go `canonicalBaseType`): the
    nearest type, on the way up from `t`, that a bounded scalar can be
    over — Integer, Float, Number, String, Boolean or Atom. -/
def refinementBase? (t : TypeId) : Option TypeId :=
  (typeChain t).find? fun p =>
    [TInteger, "Scalar/Number/Float", "Scalar/Number", TString, TBoolean, TAtom].contains p

/-- BUILD A BOUNDED SCALAR from a bound and a scalar type (core/go
    `MakeDepScalarSig` — the dependent signature of `gt`, `gte`, `lt` and
    `lte`). The type must have a base, and the bound must be a value of
    it. The result sits at the BOUND's base, not the type's: `Number gt
    10` is the Integers above 10 (NUR433, as the kernel has it). A
    refusal is the handler's own message. -/
def boundedOf (word : String) (lower incl : Bool) (bound type : Value) : Except String Value :=
  match refinementBase? type.typeOf with
  | none => throw (word ++ ": dependent constructor does not support base type " ++ leafOf type.typeOf)
  | some base =>
    if !conforms bound.typeOf base then
      throw (word ++ ": bound " ++ leafOf bound.typeOf ++ " does not match dependent base " ++ leafOf base)
    else
      let sits := (refinementBase? bound.typeOf).getD base
      pure (if lower then .bounded sits (some bound) incl none false
            else .bounded sits none false (some bound) incl)

/-- BOTH BOUNDS AT ONCE, inclusive (core/go `BetweenHandler`). Here the
    result sits at the TYPE's base. A low bound above the high one leaves
    no value: `Never`. -/
def betweenOf (lo hi type : Value) : Except String Value :=
  match refinementBase? type.typeOf with
  | none => throw ("between: unsupported base type " ++ leafOf type.typeOf)
  | some base =>
    if !conforms lo.typeOf base then
      throw ("between: low bound " ++ leafOf lo.typeOf ++ " does not match base " ++ leafOf base)
    else if !conforms hi.typeOf base then
      throw ("between: high bound " ++ leafOf hi.typeOf ++ " does not match base " ++ leafOf base)
    else if lo.isConcrete && hi.isConcrete && cmp lo hi == .gt then pure (.typeLit TNever)
    else pure (.bounded base (some lo) true (some hi) true)

/-- HOW FAR A UNIFICATION MAY DESCEND. The walk is by structure: each
    step takes a part of one side or the other, so it ends, and a bound
    of twice the two sizes holds it. One step does not: a type parameter
    met inside its own bound asks the WHOLE bound again, of the member it
    was reached at — the bound's size is paid once per level of the value
    (`paramAdmits`). The product of the sizes holds that. The bound is a
    device of the definition, never an answer: no unification that ends
    reaches it. -/
def unifyFuel (a b : Value) : Nat := (2 * (a.size + b.size) + 9) * (a.size + b.size + 2)

/-- Unification as the kernel's clients call it: resolve the words
    inside both shapes, then take the meet — asking `o` wherever a
    declared predicate stands. -/
def unifyO (o : Oracle) (a b : Value) : Option Value :=
  let a := resolveWordsDeep a
  let b := resolveWordsDeep b
  unifyInner o (unifyFuel a b) a b

/-- Do the two values unify at all. -/
def unifiesO (o : Oracle) (a b : Value) : Bool := (unifyO o a b).isSome

/-- Unification with the TYPE BINDINGS in hand (`UnifyR` with a
    registry): a name inside either shape that a program bound to a type
    is that type's content. -/
def unifyWithO (o : Oracle) (types : String → Option Value) (a b : Value) : Option Value :=
  let a := resolveWordsDeepWith types a
  let b := resolveWordsDeepWith types b
  unifyInner o (unifyFuel a b) a b

/-- IS `v` A MEMBER of the named type `node` — the question a slot of
    that type, and a return declared as it, ask (the node's `Match`:
    core/go `DisjunctUnifier.Match`, `BindingBodyUnifier.Match`,
    `PredicateUnifier.Match`).

    A VALUE is put to the type's content: to a union's alternatives, or
    unified with the literal, list, map or typed container the type was
    declared as — or to the PREDICATE the type was declared with, once it
    is of the predicate's input type. A TYPE is not a member of anything
    — it is asked only whether it is this type (or one under it) in the
    lattice. `None` is the one type literal a union still takes as a
    value: it is what a missing member reads as. -/
def memberMatchO (o : Oracle) (node v : Value) : Bool :=
  let v := v.unquote
  -- a slot's question is asked WITHOUT the bindings (core/go `Match`,
  -- which hands its walk no registry): a predicate TYPE still answers,
  -- but a predicate's function inside a union or a shape is not looked
  -- up — so a named union or typed list over a predicate admits no
  -- member of it here (NUR440, as the kernel has it)
  memberOf o.unarmed (unifyFuel node v) node v

/-! ### Where no predicate is in play

The same four, with an oracle that knows no predicate: what a statement
about the unifier alone is made with. The machine never uses these. -/

def unify (a b : Value) : Option Value := unifyO Oracle.silent a b
def unifies (a b : Value) : Bool := unifiesO Oracle.silent a b
def unifyWith (types : String → Option Value) (a b : Value) : Option Value :=
  unifyWithO Oracle.silent types a b
def memberMatch (node v : Value) : Bool := memberMatchO Oracle.silent node v

/-- The shape rule with nothing to ask (`sigSatisfiesWith`,
    `shapeAdmitsWith`, their patterns put to the silent unifier). -/
def sigSatisfies (sig spec : Sig) : Bool := sigSatisfiesWith unifies sig spec
def shapeAdmits (specs : List Sig) (v : Value) : Bool := shapeAdmitsWith unifies specs v

end Boru.Core
