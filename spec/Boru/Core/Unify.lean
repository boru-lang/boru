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

mutual
def resolveWordsDeepWith (types : String → Option Value) : Value → Value
  | .word w => resolveWordValueWith types (.word w)
  | .list elems _ => .list (resolveWordsListWith types elems) false
  | .map entries _ => .map (resolveWordsEntriesWith types entries) false
  | .typedList child elems =>
    .typedList (resolveWordsDeepWith types child) (resolveWordsListWith types elems)
  | .typedMap child entries =>
    .typedMap (resolveWordsDeepWith types child) (resolveWordsEntriesWith types entries)
  | .disjunct alts =>
    -- a disjunct is a SET: resolved, it is reduced to its canonical
    -- alternatives — repeats and absorbed alternatives dropped, the rest
    -- in the total order
    .disjunct (simplifyDisjunctAlts (resolveWordsListWith types alts))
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
def isDisjunct : Value → Bool | .disjunct _ => true | _ => false

/-- A plain (untyped) map with a payload. -/
def isPlainMap : Value → Bool | .map _ _ => true | _ => false

end Value

mutual
/-- A VALUE through and through (core/go/unify_disjunct.go
    `isPlainValue`): not a type — a type literal, a typed container, a
    disjunct, a function — and, for a list or a map, holding only such
    values. `[1 2]` is one; `[Integer]` and `[: Integer ]` are not. -/
def Value.isPlain : Value → Bool
  | .typeLit _ | .named _ _ | .newtype _ | .typedList _ _ | .typedMap _ _ | .disjunct _ | .negation _
  | .bounded _ _ _ _ _ | .fn _ _ _ _ => false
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
  else if ta == tb then (if sameValue a b then some a else none)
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

/-- THE TYPED BIND'S CONSTRUCTION, inside a typed container (core/go
    `reparentSwappedElem`). The meet of a value with a NEWTYPE over its
    type is the newtype — a type, where a value went in. A typed
    container's element is not replaced by a type: the element is handed
    back TAGGED with it.

    The kernel retags whatever concrete thing went in, a union among
    them, and a union retagged reads as its new type's zero (NUR423); the
    rule is for a VALUE, and is stated for one. -/
def retagNarrowed (src unified : Value) : Value :=
  if unified.isBareTypeNode && src.isConcrete && src.isPlain then .tagged unified.typeOf src.untag
  else unified

mutual

/-- The meet of two (word-resolved) values. `fuel` bounds the descent; any
    fuel above the combined size of the two values is enough. -/
def unifyInner : Nat → Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, a, b =>
    match a, b with
    -- A NAMED TYPE'S OWN RULE outranks every other when exactly one side
    -- is a named type: the other is put to it whatever it is — a value, a
    -- type, a union, `Any`, `None`
    | .named _ body, .named _ _ =>
      -- two named types: the LEFT one's rule (as the kernel has it, not as
      -- a meet should be — NUR422: the answer depends on the order)
      (match body with
       | .disjunct alts => if a == b then unifySameOrSubtype a b else unifyDisjunct fuel alts b
       | .negation inner => if a == b then unifySameOrSubtype a b else unifyNegation fuel inner b
       -- two named bounded scalars meet as their CONTENTS do — and so
       -- does one against itself: the answer is the bounds, not the name
       -- (NUR435)
       | .bounded _ _ _ _ _ =>
         (match b with
          | .named _ (.bounded bb lb lib hb hib) => unifyBounded body (.bounded bb lb lib hb hib)
          | _ => unifySameOrSubtype a b)
       | _ => unifySameOrSubtype a b)
    | .named _ body, _ => unifyNamed fuel a body b
    | _, .named _ body => unifyNamed fuel b body a
    -- a disjunct rules next, whichever side it is on
    | .disjunct alts, _ => unifyDisjunct fuel alts b
    | _, .disjunct alts => unifyDisjunct fuel alts a
    -- then a complement — before the roots and `Any`
    | .negation inner, _ => unifyNegation fuel inner b
    | _, .negation inner => unifyNegation fuel inner a
    | _, _ =>
      if a.isNeverShape then foldDegen Value.isNeverShape a b
      else if b.isNeverShape then foldDegen Value.isNeverShape b a
      else if a.isNoneShape then (if b.isAnyShape then some a else foldDegen Value.isNoneShape a b)
      else if b.isNoneShape then (if a.isAnyShape then some b else foldDegen Value.isNoneShape b a)
      else if a.isAbsentShape then foldDegen Value.isAbsentShape a b
      else if b.isAbsentShape then foldDegen Value.isAbsentShape b a
      else if a.isAnyShape then some b
      else if b.isAnyShape then some a
      else
        let aNode := a == .typeLit TNode
        let bNode := b == .typeLit TNode
        if aNode && bNode then some a
        else if aNode || bNode then
          let other := if bNode then a else b
          if other.isMapShape || other.isListShape then some other
          else match other.bareType? with
            | some t => if conforms t TNode then some other else none
            | none => none
        else
          let aListLit := a == .typeLit TList
          let bListLit := b == .typeLit TList
          let aMapLit := a == .typeLit TMap
          let bMapLit := b == .typeLit TMap
          if a.isListShape || b.isListShape || aListLit || bListLit then
            if aListLit then (if b.isListShape || bListLit then some b else none)
            else if bListLit then (if a.isListShape then some a else none)
            else match a, b with
              | .typedList ca _, .typedList cb _ =>
                (unifyInner fuel ca cb).map (fun c => .typedList c [])
              | .typedList c _, .list elems _ => (unifyAllWith fuel c elems).map (.list · false)
              | .list elems _, .typedList c _ => (unifyAllWith fuel c elems).map (.list · false)
              | .list ea _, .list eb _ => (unifyZip fuel ea eb).map (.list · false)
              | _, _ => none
          else if a.isMapShape || b.isMapShape || aMapLit || bMapLit then
            if aMapLit then (if b.isMapShape || bMapLit then some b else none)
            else if bMapLit then (if a.isMapShape then some a else none)
            else match a, b with
              | .typedMap ca _, .typedMap cb _ =>
                (unifyInner fuel ca cb).map (fun c => .typedMap c [])
              | .typedMap c _, .map entries _ => (unifyEntriesWith fuel c entries).map (.map · false)
              | .map entries _, .typedMap c _ => (unifyEntriesWith fuel c entries).map (.map · false)
              | .map ea _, .map eb _ => unifyMaps fuel ea eb
              | _, _ => none
          else match a, b with
            -- a bounded scalar's own rule, after the containers'
            | .bounded _ _ _ _ _, _ | _, .bounded _ _ _ _ _ => unifyBounded a b
            | _, _ => unifySameOrSubtype a b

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
def unifyNamed : Nat → Value → Value → Value → Option Value
  | 0, _, _, _ => none
  | fuel + 1, node, body, other =>
    match body with
    | .disjunct alts => unifyDisjunct fuel alts other
    | .negation inner => unifyNegation fuel inner other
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
    | _ =>
      if !other.isConcrete then unifySameOrSubtype node other
      else unifyInner fuel (resolveWordsDeep other) (resolveWordsDeep body)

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
def unifyNegation : Nat → Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, inner, val =>
    if val.isAnyShape then some (.negation inner)
    else if val.isConcrete then
      (if (unifyInner fuel inner val).isNone then some val else none)
    else
      let plainRef := match inner with | .disjunct _ | .negation _ => false | _ => true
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
def unifyDisjunct : Nat → List Value → Value → Option Value
  | 0, _, _ => none
  | fuel + 1, alts, val =>
    if alts.isEmpty then unifyInner fuel (.typeLit TNever) val
    else if val.isAnyShape then some (.disjunct alts)
    else
      -- the others: a second disjunct's alternatives (patterns, where
      -- they are maps), or the one type standing against the disjunct
      let others : Option (Bool × List Value) :=
        match val with
        | .disjunct os => some (true, os)
        | v => if v.isPlain then none else some (false, [v])
      match others with
      | none => unifyAlts fuel alts val
      | some (patterns, os) =>
        match simplifyDisjunctAlts (meetsOfAll fuel patterns alts os) with
        | [] => none
        | [v] => some v
        | vs => some (.disjunct vs)

def unifyAlts : Nat → List Value → Value → Option Value
  | 0, _, _ => none
  | _ + 1, [], _ => none
  | fuel + 1, alt :: rest, val =>
    match alt, val with
    | .map pe _, .map ce _ =>
      if openUnifyEntries fuel pe ce then some val else unifyAlts fuel rest val
    | _, _ =>
      match unifyInner fuel alt val with
      | some u => some u
      | none => unifyAlts fuel rest val

/-- Every alternative of the disjunct against every one of the others:
    the meets that exist, in pair order. `patterns` says the others are a
    second disjunct's alternatives rather than the one type standing
    against the disjunct. -/
def meetsOfAll : Nat → Bool → List Value → List Value → List Value
  | 0, _, _, _ => []
  | _ + 1, _, [], _ => []
  | fuel + 1, patterns, a :: as, bs => meetsOfOne fuel patterns a bs ++ meetsOfAll fuel patterns as bs

/-- One alternative against each of the others. A map alternative meets
    another map alternative as one merged pattern, and a map shape by
    narrowing it; a meet that is itself a disjunct contributes its
    alternatives. -/
def meetsOfOne : Nat → Bool → Value → List Value → List Value
  | 0, _, _, _ => []
  | _ + 1, _, _, [] => []
  | fuel + 1, patterns, a, b :: bs =>
    let here : List Value :=
      match a, b with
      | .map ea _, .map eb _ =>
        (match (if patterns then mergePatterns fuel ea eb else narrowShape fuel ea eb) with
         | some m => [m]
         | none => [])
      | _, _ =>
        match unifyInner fuel a b with
        | some (.disjunct inner) => inner
        | some m => [m]
        | none => []
    here ++ meetsOfOne fuel patterns a bs

/-- A map alternative against a map SHAPE — a map that is not a value
    through and through (`narrowMapShape`). The test is the open one a
    map value takes: every key the pattern names must unify with the
    shape's, a key the shape lacks standing as `Absent`. The answer is the
    shape with each of those keys narrowed to the meet of the two. -/
def narrowShape : Nat → List (String × Value) → List (String × Value) → Option Value
  | 0, _, _ => none
  | fuel + 1, pattern, shape =>
    (narrowKeys fuel pattern shape).map fun narrowed =>
      .map (shape.map fun (k, v) => (k, (narrowed.lookup k).getD v)) false

def narrowKeys : Nat → List (String × Value) → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, [], _ => some []
  | fuel + 1, (k, pv) :: rest, shape =>
    let sv := (shape.lookup k).getD (.typeLit TAbsent)
    match unifyInner fuel (resolveWordsDeep pv) (resolveWordsDeep sv), narrowKeys fuel rest shape with
    | some m, some ms => if (shape.lookup k).isSome then some ((k, m) :: ms) else some ms
    | _, _ => none

/-- The meet of two map alternatives (`mergeMapPatterns`). Each admits any
    map carrying its keys, so both admit the maps carrying the keys of
    either: every key of the left, a shared key holding the meet of its
    two values, then the right's extra keys. A shared key whose values do
    not unify leaves no map both admit. -/
def mergePatterns : Nat → List (String × Value) → List (String × Value) → Option Value
  | 0, _, _ => none
  | fuel + 1, ea, eb =>
    (mergeShared fuel ea eb).map fun l =>
      .map (l ++ eb.filter (fun (k, _) => (ea.lookup k).isNone)) false

def mergeShared : Nat → List (String × Value) → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, [], _ => some []
  | fuel + 1, (k, av) :: rest, other =>
    let here : Option Value :=
      match other.lookup k with
      | some bv => unifyInner fuel (resolveWordsDeep av) (resolveWordsDeep bv)
      | none => some av
    match here, mergeShared fuel rest other with
    | some u, some us => some ((k, u) :: us)
    | _, _ => none

/-- Open map unification: every key the pattern names must unify, a key
    the candidate lacks standing as `Absent`; extra candidate keys pass. -/
def openUnifyEntries : Nat → List (String × Value) → List (String × Value) → Bool
  | 0, _, _ => false
  | _ + 1, [], _ => true
  | fuel + 1, (k, pv) :: rest, cand =>
    let cv := (cand.lookup k).getD (.typeLit TAbsent)
    (unifyInner fuel (resolveWordsDeep pv) (resolveWordsDeep cv)).isSome
      && openUnifyEntries fuel rest cand

/-- Element-wise unification of two lists of equal length. -/
def unifyZip : Nat → List Value → List Value → Option (List Value)
  | 0, _, _ => none
  | _ + 1, [], [] => some []
  | fuel + 1, x :: xs, y :: ys =>
    match unifyInner fuel x y, unifyZip fuel xs ys with
    | some u, some us => some (u :: us)
    | _, _ => none
  | _ + 1, _, _ => none

/-- Every element against one child constraint. An element NARROWED INTO
    A NEWTYPE — its meet with the child is the newtype itself — is the
    element, tagged (`retagNarrowed`). -/
def unifyAllWith : Nat → Value → List Value → Option (List Value)
  | 0, _, _ => none
  | _ + 1, _, [] => some []
  | fuel + 1, c, x :: xs =>
    match unifyInner fuel c x, unifyAllWith fuel c xs with
    | some u, some us => some (retagNarrowed x u :: us)
    | _, _ => none

def unifyEntriesWith : Nat → Value → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, _, [] => some []
  | fuel + 1, c, (k, x) :: xs =>
    match unifyInner fuel c x, unifyEntriesWith fuel c xs with
    | some u, some us => some ((k, retagNarrowed x u) :: us)
    | _, _ => none

/-- Two plain maps: CLOSED. Every key of either must unify with the
    other's value for it, a missing key standing as `Absent`; a key whose
    meet is `Absent` is dropped. Key order follows the left map, then the
    right map's extra keys. -/
def unifyMaps : Nat → List (String × Value) → List (String × Value) → Option Value
  | 0, _, _ => none
  | fuel + 1, ea, eb =>
    match unifySide fuel ea eb, unifySide fuel (eb.filter (fun (k, _) => (ea.lookup k).isNone)) [] with
    | some l, some r => some (.map (l ++ r) false)
    | _, _ => none

def unifySide : Nat → List (String × Value) → List (String × Value) → Option (List (String × Value))
  | 0, _, _ => none
  | _ + 1, [], _ => some []
  | fuel + 1, (k, av) :: rest, other =>
    let bv := (other.lookup k).getD (.typeLit TAbsent)
    match unifyInner fuel av bv, unifySide fuel rest other with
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
  let inner := match v.unquote with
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

/-- Unification as the kernel's clients call it (`UnifyR`): resolve the
    words inside both shapes, then take the meet. -/
def unify (a b : Value) : Option Value :=
  let a := resolveWordsDeep a
  let b := resolveWordsDeep b
  unifyInner (2 * (a.size + b.size) + 8) a b

/-- The predicate half: do the two values unify at all. -/
def unifies (a b : Value) : Bool := (unify a b).isSome

/-- Unification with the TYPE BINDINGS in hand (`UnifyR` with a
    registry): a name inside either shape that a program bound to a type
    is that type's content. -/
def unifyWith (types : String → Option Value) (a b : Value) : Option Value :=
  let a := resolveWordsDeepWith types a
  let b := resolveWordsDeepWith types b
  unifyInner (2 * (a.size + b.size) + 8) a b

/-- IS `v` A MEMBER of the named type `node` — the question a slot of
    that type, and a return declared as it, ask (the node's `Match`:
    core/go `DisjunctUnifier.Match`, `BindingBodyUnifier.Match`).

    A VALUE is put to the type's content: to a union's alternatives, or
    unified with the literal, list, map or typed container the type was
    declared as. A TYPE is not a member of anything — it is asked only
    whether it is this type (or one under it) in the lattice. `None` is
    the one type literal a union still takes as a value: it is what a
    missing member reads as. -/
def memberMatch (node v : Value) : Bool :=
  let v := v.unquote
  match node with
  | .named path (.disjunct alts) =>
    if v.isTypeLiteral then conforms v.typeOf path
    else (unifyDisjunct (2 * (sizeList alts + v.size) + 8) alts v).isSome
  | .named path (.negation inner) =>
    if v.isBareTypeNode then conforms v.typeOf path
    else (unifyNegation (2 * (inner.size + v.size) + 8) inner v).isSome
  | .named path (.bounded base lo li hi hInc) =>
    if v.isBareTypeNode then conforms v.typeOf path
    else conforms v.typeOf base && boundedCheck lo li hi hInc v
  | .named path body =>
    if !v.isConcrete then conforms v.typeOf path else unifies v body
  | _ => false

end Boru.Core
