/-
  Boru.Core.Flex — the flexible containers (core/go/core_flex.go).

  A FLEXIBLE container is a list or a map that a word of the language
  layer may change in place. The core changes none: what it has is the
  two CONVERSIONS — `flex`, which makes a mutable deep copy, and `node`,
  its inverse — and the rule that a flexible tree is flexible all the
  way down, and an immutable one immutable all the way down.

    * `flex v` (core/go `FlexDeepCopy`): a map — plain or flexible —
      becomes a FRESH flexible map, a list a fresh flexible list, and
      every container inside is converted the same way. Nothing is
      shared with the source: the copy has identities of its own, at
      every depth. A value that is no container — a scalar, a type, a
      function, an instance of a class — is itself. A map- or
      list-family value with no members to read — a record, an options
      or a table type, a typed container written with no members — is
      refused.
    * `node v` (core/go `NodeDeepCopy`): a flexible container becomes a
      plain one, at every depth. A value with no flexible container
      anywhere inside is handed back AS IT IS — the very container.

  Not specified here: the flexible XML element (`FlexXml`), and the WEAK
  forms, whose members the collector may take away.
-/
import Boru.Core.Equal
import Boru.Core.Store

namespace Boru.Core
namespace Flex

/-- THE MEMBERS A CONTAINER IS READ BY, for the two conversions: a plain
    or a flexible container's, a pair's, and those a typed container was
    written with. `none`: no container to read — a scalar, a type, an
    instance — or one with no members to read (a typed container
    written bare, a record, an options or a table type: `refused`). -/
inductive Read where
  | list (elems : List Value)
  | map (entries : List (String × Value))
  | refused
  | other
  /-- an XML element: its flexible form is not specified -/
  | element

def read (v : Value) : Read :=
  match v.unquote.untag with
  | .list es _ | .flex _ (.list es _) => .list es
  | .map es _ | .pairs es | .flex _ (.map es _) => .map es
  | .typedList _ es => if es.isEmpty then .refused else .list es
  -- (a typed map is read as a reader has it: a key written twice is the
  -- last value written under it — core/go `AsMap`)
  | .typedMap _ es => if es.isEmpty then .refused else .map (Equal.lastWins es)
  | .record _ | .options _ | .table _ => .refused
  | .xml _ _ _ => .element
  | _ => .other

mutual
/-- `flex` (core/go `FlexDeepCopy`). `fuel` bounds the descent: any fuel
    above the value's size is enough. -/
def deepCopy : Nat → Defs → Value → Except String (Value × Defs)
  | 0, d, v => pure (v, d)
  | fuel + 1, d, v =>
    match read v with
    | .list es => do
      let (es, d) ← deepCopyList fuel d es
      let (i, d) := d.freshIdent
      pure (.flex i (.list es false), d)
    | .map es => do
      let (es, d) ← deepCopyEntries fuel d es
      let (i, d) := d.freshIdent
      pure (.flex i (.map es false), d)
    | .refused => throw "flex: cannot make a flex copy of a type"
    | .element => throw "unmodelled"
    | .other => pure (v, d)

def deepCopyList : Nat → Defs → List Value → Except String (List Value × Defs)
  | 0, d, vs => pure (vs, d)
  | _ + 1, d, [] => pure ([], d)
  | fuel + 1, d, v :: vs => do
    let (v, d) ← deepCopy fuel d v
    let (vs, d) ← deepCopyList fuel d vs
    pure (v :: vs, d)

def deepCopyEntries : Nat → Defs → List (String × Value) → Except String (List (String × Value) × Defs)
  | 0, d, es => pure (es, d)
  | _ + 1, d, [] => pure ([], d)
  | fuel + 1, d, (k, v) :: es => do
    let (v, d) ← deepCopy fuel d v
    let (es, d) ← deepCopyEntries fuel d es
    pure ((k, v) :: es, d)
end

/-- `flex v`, with fuel enough for `v`. -/
def flex (d : Defs) (v : Value) : Except String (Value × Defs) := deepCopy (v.size + 2) d v

mutual
/-- DOES A VALUE HOLD A FLEXIBLE CONTAINER (core/go `containsFlex`): it
    is one, or a list or a map that holds one at some depth. Only a
    container is looked into: an instance's fields are not. -/
def holdsFlex : Nat → Value → Bool
  | 0, _ => false
  | fuel + 1, v =>
    match v.unquote with
    | .flex _ _ => true
    | .list es _ | .typedList _ es => holdsFlexList fuel es
    | .map es _ | .pairs es | .typedMap _ es => holdsFlexEntries fuel es
    | _ => false

def holdsFlexList : Nat → List Value → Bool
  | 0, _ => false
  | _ + 1, [] => false
  | fuel + 1, v :: vs => holdsFlex fuel v || holdsFlexList fuel vs

def holdsFlexEntries : Nat → List (String × Value) → Bool
  | 0, _ => false
  | _ + 1, [] => false
  | fuel + 1, (_, v) :: es => holdsFlex fuel v || holdsFlexEntries fuel es
end

mutual
/-- `node` (core/go `NodeDeepCopy`): a value that holds no flexible
    container is handed back as it is; any other is rebuilt plain. -/
def plainCopy : Nat → Value → Value
  | 0, v => v
  | fuel + 1, v =>
    if !holdsFlex (v.size + 2) v then v
    else match read v with
      | .list es => .list (plainCopyList fuel es) false
      | .map es => .map (plainCopyEntries fuel es) false
      | _ => v

def plainCopyList : Nat → List Value → List Value
  | 0, vs => vs
  | _ + 1, [] => []
  | fuel + 1, v :: vs => plainCopy fuel v :: plainCopyList fuel vs

def plainCopyEntries : Nat → List (String × Value) → List (String × Value)
  | 0, es => es
  | _ + 1, [] => []
  | fuel + 1, (k, v) :: es => (k, plainCopy fuel v) :: plainCopyEntries fuel es
end

/-- `node v`, with fuel enough for `v`. -/
def node (v : Value) : Value := plainCopy (v.size + 2) v

/-! ## A default that is mutable is handed out fresh

A class's field and an options type's field may be a DEFAULT — a value
— and a default may be, or hold, something a program can change in
place: a flexible container, an instance of a class. (An instance of a
resource type is not one: it keeps its identity.) Handing the type's one value
to everything made of it would have them all share it. So a default is
handed out FRESH (core/go `FreshenDefault`): every flexible container
in it, and every instance, is another — the same members, an identity
of its own — and the plain containers on the way down to one are
rebuilt around it. A default that holds none is the value itself. -/

mutual
/-- DOES A VALUE HOLD MUTABLE STATE (core/go `containsSharedMutable`): it
    is a flexible container or an instance, or a list or a map that
    holds one at some depth. An instance's own fields are not looked
    into — it is mutable state itself. -/
def holdsMutable : Nat → Value → Bool
  | 0, _ => false
  | fuel + 1, v =>
    match v.unquote with
    | .flex _ _ => true
    -- a STORE (its layers can be written through it)
    | .store _ => true
    -- an instance of a CLASS; a resource's instance is no shared state
    -- to the rule (core/go `containsSharedMutable` asks for a class
    -- instance), and keeps its identity
    | .obj path _ _ _ _ => !conforms path "Ideal/Resource"
    | .list es _ | .typedList _ es => holdsMutableList fuel es
    | .map es _ | .pairs es | .typedMap _ es => holdsMutableEntries fuel es
    | _ => false

def holdsMutableList : Nat → List Value → Bool
  | 0, _ => false
  | _ + 1, [] => false
  | fuel + 1, v :: vs => holdsMutable fuel v || holdsMutableList fuel vs

def holdsMutableEntries : Nat → List (String × Value) → Bool
  | 0, _ => false
  | _ + 1, [] => false
  | fuel + 1, (_, v) :: es => holdsMutable fuel v || holdsMutableEntries fuel es
end

mutual
/-- A DEFAULT, FRESH (core/go `FreshenDefault`). -/
def freshenAt : Nat → Defs → Value → Value × Defs
  | 0, d, v => (v, d)
  | fuel + 1, d, v =>
    if !holdsMutable (v.size + 2) v then (v, d)
    else match v with
      | .quoted inner => let (inner, d) := freshenAt fuel d inner; (.quoted inner, d)
      | .flex _ (.list es e) =>
        let (es, d) := freshenList fuel d es
        let (i, d) := d.freshIdent
        (.flex i (.list es e), d)
      | .flex _ (.map es e) =>
        let (es, d) := freshenEntries fuel d es
        let (i, d) := d.freshIdent
        (.flex i (.map es e), d)
      | .obj path name cls _ fields =>
        if conforms path "Ideal/Resource" then (v, d)
        else
          let (fields, d) := freshenEntries fuel d fields
          let (i, d) := d.freshIdent
          (.obj path name cls i fields, d)
      -- a STORE: a new layer of its own, the same layer it inherits from
      -- and the same place it is held, with its own entries fresh
      | .store id =>
        match Store.get? d id with
        | some l =>
          let (data, d) := freshenEntries fuel d l.data
          let (nid, d) := Store.alloc d { l with data := data }
          (.store nid, d)
        | none => (v, d)
      | .list es e => let (es, d) := freshenList fuel d es; (.list es e, d)
      | .typedList c es => let (es, d) := freshenList fuel d es; (.typedList c es, d)
      | .map es e => let (es, d) := freshenEntries fuel d es; (.map es e, d)
      | .pairs es => let (es, d) := freshenEntries fuel d es; (.pairs es, d)
      | .typedMap c es => let (es, d) := freshenEntries fuel d es; (.typedMap c es, d)
      | v => (v, d)

def freshenList : Nat → Defs → List Value → List Value × Defs
  | 0, d, vs => (vs, d)
  | _ + 1, d, [] => ([], d)
  | fuel + 1, d, v :: vs =>
    let (v, d) := freshenAt fuel d v
    let (vs, d) := freshenList fuel d vs
    (v :: vs, d)

def freshenEntries : Nat → Defs → List (String × Value) → List (String × Value) × Defs
  | 0, d, es => (es, d)
  | _ + 1, d, [] => ([], d)
  | fuel + 1, d, (k, v) :: es =>
    let (v, d) := freshenAt fuel d v
    let (es, d) := freshenEntries fuel d es
    ((k, v) :: es, d)
end

/-- A default, fresh — with fuel enough for it, and for what any store
    in it holds. -/
def freshen (d : Defs) (v : Value) : Value × Defs := freshenAt (v.size + Store.heapSize d + 2) d v

/-- AN ARGUMENT AT AN OPTIONS SLOT ARRIVES COMPLETE (core/go
    `FillConcreteOptionDefaults`), the whole rule: the defaults the map
    leaves out are added after its own entries — each handed out fresh —
    and the map keeps its kind: a plain map arrives a plain map, and a
    FLEXIBLE map a flexible one. With something added that is a NEW
    container, and not the one handed; with nothing to add the argument
    is the one handed. -/
def fillOptions (d : Defs) (fields : List (String × Value)) (m : Value) : Value × Defs :=
  let added (entries : List (String × Value)) : List (String × Value) × Defs :=
    (optionsMissing fields entries).foldl (fun (acc, d) (k, dv) =>
      let (dv, d) := freshen d dv
      (acc ++ [(k, dv)], d)) ([], d)
  match m.unquote with
  | .map entries _ | .pairs entries =>
    let (missing, d) := added entries
    if missing.isEmpty then (m, d) else (.map (entries ++ missing) false, d)
  | .flex _ (.map entries _) =>
    let (missing, d) := added entries
    if missing.isEmpty then (m, d)
    else
      let (i, d) := d.freshIdent
      (.flex i (.map (entries ++ missing) false), d)
  | _ => (m, d)

end Flex
end Boru.Core
