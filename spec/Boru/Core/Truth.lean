/-
  Boru.Core.Truth — the one truthiness rule.

  Every place the kernel asks "is this value true?" — a conditional
  loop's condition, a branch — asks `coerceBoolean` (core/go
  core_helpers.go `CoerceBoolean`). It answers by PRESENCE, not by reading
  content:

    a Boolean is itself;          a number is true unless it is zero;
    none is false;                a list or map is true unless it is empty;
    a String is true unless it is empty — its characters are never read.

  Anything else is true unless it RENDERS as `false` or as nothing: a
  name written `false` that reached here as an atom or a word keeps its
  boolean reading. A union renders as its alternatives, so one of no
  alternatives is false, and so is one whose ONLY alternative renders as
  `false` or as nothing — the Boolean `false`, such an atom, such a union.

  A bare TYPE has no payload to be present: a Boolean, a number, a list or
  a map type is false, and so is `None`; any other type is true.
-/
import Boru.Core.Compare

namespace Boru.Core

/-- Does a value, standing as a union's only alternative, render as
    `false` or as nothing? `fuel` bounds the descent through nested
    unions. -/
def rendersFalse : Nat → Value → Bool
  | 0, _ => false
  | fuel + 1, v =>
    match v with
    | .bool b => !b
    | .atom name => name == "false" || name.isEmpty
    | .disjunct [] => true
    | .disjunct [alt] => rendersFalse fuel alt
    | .enumOf [] => true
    | .enumOf [alt] => rendersFalse fuel alt
    | .quoted inner => rendersFalse fuel inner
    | _ => false

/-- Is the value true — read as the value it is, tags aside. -/
def truthOf (v : Value) : Bool :=
  -- a flexible container is true as the container it holds is
  match v.unquote.unflex with
  | .bool b => b
  | .int n => n != 0
  | .bigInt n => n != 0
  | .bigDec d => d.coeff != 0
  -- a float is zero when every bit but its sign is clear; NaN is not zero
  | .float f => f.bits % 2 ^ 63 != 0
  | .none => false
  | .str s => !s.isEmpty
  | .list elems _ => !elems.isEmpty
  | .map entries _ => !entries.isEmpty
  | .pairs entries => !entries.isEmpty
  -- a typed container is a constraint with retained members, never
  -- "empty"
  | .typedList _ _ | .typedMap _ _ => true
  | .typeLit t =>
    !(conforms t TBoolean || conforms t "Scalar/Number" || t == TNone
      || nodeFamily t == TList || nodeFamily t == TMap)
  -- a type a program defined is read the same way, by where it sits: a
  -- newtype or a singleton under Boolean or a number is false
  -- — and so is an ANONYMOUS newtype, whatever it is under: it renders
  -- as the empty text, and what renders empty is false
  | .newtype t | .named t _ =>
    !(conforms t TBoolean || conforms t "Scalar/Number") && leafOf t != ""
  -- a bounded scalar sits at its base and has no payload to read: over a
  -- Boolean or a number it is false; over any other base its rendering
  -- is tested, and that is never empty
  | .bounded base _ _ _ _ => !(conforms base TBoolean || conforms base "Scalar/Number")
  -- a function shape renders, and not as the empty text
  | .fnShape _ => true
  | .record _ => true
  | .options _ => true
  | .table _ => true
  | .surface _ _ _ _ => true
  | .schema _ _ _ _ _ _ => true
  | .typesUnder _ _ => true
  | .classType _ _ _ _ _ => true
  | .obj _ _ _ _ _ => true
  -- a union renders as its alternatives
  | .disjunct alts => !rendersFalse (v.size + 1) (.disjunct alts)
  | .enumOf alts => !rendersFalse (v.size + 1) (.disjunct alts)
  | .atom name => name != "false" && !name.isEmpty
  | .word w => w.name != "false" && !w.name.isEmpty
  -- a PATH is tested by its print, as any value that is no string is:
  -- the empty text and the text `false` are false
  | .pathon v a ps => let t := Pathon.render v a ps; t != "" && t != "false"
  | _ => true

/-- Is the value true? A TAGGED value is read by where its tag sits: under
    Boolean, a number, or the payload's own family it is as true as its
    payload. Tagged with a newtype of a type ABOVE its family nothing
    reads the payload — it is no Boolean, no number, no string — and it
    is true whatever it holds: what the kernel tests then is its
    rendering, the debug dump, which is never empty (NUR428). -/
def coerceBoolean (v : Value) : Bool :=
  match v.unquote with
  | .tagged path p =>
    if conforms path TBoolean || conforms path "Scalar/Number" || pathUnder path (payloadBase p.untag)
    then truthOf p.untag else true
  | u => truthOf u

end Boru.Core
