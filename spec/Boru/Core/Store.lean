/-
  Boru.Core.Store — the stores and the scoped context (core/go
  value.go `StoreInstanceInfo`, contextstack.go, core_helpers.go
  `CowSet`/`CowDel`).

  A STORE is a chain of key/value LAYERS: each layer holds the keys
  written on it, the keys it hides (tombstones), the layer it inherits
  from (its PROTOTYPE), and — where it is held inside another store — that
  store and the key it is held under (its PARENT). A key is looked up
  layer by layer, newest first: a key written on a layer wins, a key
  hidden on it is absent, and otherwise the prototype answers.

  A write does not change a layer. It is COPY-ON-WRITE: a new layer, the
  key and nothing else, over the old one; and where the store is held
  inside another, that one gets a new layer too, holding the new layer
  under the same key — up to a store held in nothing. The CONTEXT — a
  stack of layers, its top the store the running code sees — is then
  REBOUND: an entry that is the old layer becomes the new one, and an
  entry that inherits from the old layer, at any depth, has that link
  moved to the new one.

  Two things are written IN PLACE, and every handle on the layer sees
  them: the prototype link the rebinding moves, and a store's parent,
  set when it is written into another store. That is why the layers are
  held here, in the bindings table under names no program can write, and
  a store value is a handle — the layer's identity — and not a copy.

  The context starts as the kernel's root (core/go `InitRootContext`):
  a root store holding `__sys`, the System store, which holds `fs` (the
  file-system settings: `mem` false, `impl` None) and `__val`, empty.
-/
import Boru.Core.Match

namespace Boru.Core
namespace Store

/-- One copy-on-write layer. -/
structure Layer where
  ty : String
  data : List (String × Value) := []
  deleted : List String := []
  proto : Option Nat := none
  parent : Option Nat := none
  parentKey : String := ""

def layerKey (id : Nat) : String := " store#" ++ toString id
def contextKey : String := " context"

def optNat : Option Nat → Value
  | some n => .int (Int.ofNat n)
  | none => .none

def natOpt : Value → Option Nat
  | .int n => some n.toNat
  | _ => none

/-- A layer, as the bindings table holds it. -/
def encode (l : Layer) : Value :=
  .list [.str l.ty, .map l.data false, .list (l.deleted.map .str) false, optNat l.proto, optNat l.parent,
    .str l.parentKey] false

def decode : Value → Option Layer
  | .list [.str ty, .map data _, .list deleted _, proto, parent, .str pk] _ =>
    some { ty := ty, data := data, deleted := deleted.filterMap (fun v => match v with | .str s => some s | _ => none),
           proto := natOpt proto, parent := natOpt parent, parentKey := pk }
  | _ => none

def get? (d : Defs) (id : Nat) : Option Layer := (d.top? (layerKey id)).bind decode

def put (d : Defs) (id : Nat) (l : Layer) : Defs :=
  (layerKey id, [encode l]) :: d.filter (fun (k, _) => k != layerKey id)

/-- A new layer, under a fresh identity. -/
def alloc (d : Defs) (l : Layer) : Nat × Defs :=
  let (id, d) := d.freshIdent
  (id, put d id l)

/-- How many layers there can be: a bound on every walk. -/
def bound (d : Defs) : Nat := d.length + 2

/-- The size of everything the bindings table holds — the layers'
    entries among it: a bound on a walk into what a store holds. -/
def heapSize (d : Defs) : Nat := d.foldl (fun n (_, vs) => n + (vs.map Value.size).foldl (· + ·) 0) 0

/-- `key` in the store `id` (core/go `StoreInstanceInfo.Get`): newest
    layer first — written there, it is that; hidden there, it is absent;
    otherwise the prototype answers. -/
def lookup (d : Defs) (id : Nat) (key : String) : Option Value :=
  let rec go : Nat → Option Nat → Option Value
    | 0, _ => none
    | _ + 1, none => none
    | fuel + 1, some i =>
      match get? d i with
      | none => none
      | some l =>
        match l.data.lookup key with
        | some v => some v
        | none => if l.deleted.contains key then none else go fuel l.proto
  go (bound d) (some id)

/-- Insertion sort by key (Go `sort.Slice` on the keys). -/
def sortByKey (es : List (String × Value)) : List (String × Value) :=
  es.foldl (fun acc e =>
    let (lo, hi) := acc.span (fun x => x.1 < e.1)
    lo ++ e :: hi) []

/-- EVERY KEY THE STORE ANSWERS FOR, with the value it answers with
    (core/go `VisibleEntries`, NUR052): the same walk as `lookup`, so a
    key written on a newer layer is seen once, at its newest value, and a
    hidden key is seen in no layer below; sorted by key. -/
def visible (d : Defs) (id : Nat) : List (String × Value) :=
  let rec go : Nat → Option Nat → List String → List (String × Value) → List (String × Value)
    | 0, _, _, acc => acc
    | _ + 1, none, _, acc => acc
    | fuel + 1, some i, seen, acc =>
      match get? d i with
      | none => acc
      | some l =>
        let fresh := l.data.filter (fun (k, _) => !seen.contains k)
        let seen := seen ++ fresh.map (·.1)
        let seen := seen ++ l.deleted.filter (fun k => !seen.contains k)
        go fuel l.proto seen (acc ++ fresh)
  sortByKey (go (bound d) (some id) [] [])

/-! ## The context -/

def stack (d : Defs) : List Nat :=
  match d.top? contextKey with
  | some (.list ids _) => ids.filterMap natOpt
  | _ => []

def setStack (d : Defs) (ids : List Nat) : Defs :=
  (contextKey, [.list (ids.map fun i => .int (Int.ofNat i)) false]) :: d.filter (fun (k, _) => k != contextKey)

/-- The store the running code sees: the top of the context. -/
def top? (d : Defs) : Option Nat := (stack d).getLast?

/-- A REGION'S OWN LAYER (core/go `ContextStack.Push`): an empty layer
    over the top, so what the region writes stays the region's. -/
def push (d : Defs) : Defs :=
  let (id, d) := alloc d { ty := "Ideal/Store", proto := top? d }
  setStack d (stack d ++ [id])

/-- The region's layer goes: the entry on top, whatever it is now. -/
def pop (d : Defs) : Defs := setStack d (stack d).dropLast

/-- REBIND THE CONTEXT after a write (core/go `UpdateChain`): from the
    top down, an entry that IS the old layer becomes the new one; any
    other has the first link on its prototype chain that reaches the old
    layer moved to the new one — written in place — and a walk that
    arrives at the new layer stops there. -/
def updateChain (d : Defs) (orig new : Nat) : Defs :=
  let relink (d : Defs) (entry : Nat) : Defs :=
    let rec walk : Nat → Defs → Option Nat → Defs
      | 0, d, _ => d
      | _ + 1, d, none => d
      | fuel + 1, d, some p =>
        if p == new then d
        else match get? d p with
          | none => d
          | some l => if l.proto == some orig then put d p { l with proto := some new } else walk fuel d l.proto
    walk (bound d) d (some entry)
  let ids := stack d
  let (ids, d) := ids.reverse.foldl (fun ((acc, d) : List Nat × Defs) entry =>
    if entry == orig then (new :: acc, d) else (entry :: acc, relink d entry)) ([], d)
  setStack d ids

/-- THE WRITE PROPAGATES (core/go `CowSet`, `CowDel`, their shared
    loop): the new layer `newId`, made over the store, is held by the
    store's parent under the store's key — so the parent gets a new layer
    holding it, and so on up to a store held in nothing. Each new layer
    takes its old one's parent, and the layer below it is written in
    place to be held by it. Then the context is rebound from the topmost
    old layer to the topmost new one. -/
def propagate (d : Defs) (newId : Nat) (parent : Option Nat) (parentKey : String) : Defs :=
  let rec go : Nat → Defs → Nat → Option Nat → String → Defs
    | 0, d, _, _, _ => d
    | _ + 1, d, current, none, _ =>
      match get? d current with
      | some l => match l.proto with
        | some orig => updateChain d orig current
        | none => d
      | none => d
    | fuel + 1, d, current, some pid, pk =>
      match get? d pid with
      | none => d
      | some p =>
        let (npId, d) := alloc d { ty := p.ty, data := [(pk, .store current)], proto := some pid,
                                   parent := p.parent, parentKey := p.parentKey }
        let d := match get? d current with
          | some c => put d current { c with parent := some npId, parentKey := pk }
          | none => d
        go fuel d npId p.parent p.parentKey
  go (bound d) d newId parent parentKey

/-- The stores a store is held in, at every depth: its parent, its
    parent's parent, and on up. -/
def ancestors (d : Defs) (id : Nat) : List Nat :=
  let rec go : Nat → Option Nat → List Nat
    | 0, _ => []
    | _ + 1, none => []
    | fuel + 1, some i => match get? d i with
      | some l => i :: go fuel l.parent
      | none => [i]
  go (bound d) ((get? d id).bind (·.parent))

/-- WOULD THE STORE HOLD ITSELF (core/go `storeHeldAt`): the value
    written is the store itself, or a store it is held in at any depth.
    The store written becomes the new layer's child before the climb, so
    the parent chain the climb follows would be a cycle. The kernel
    refuses that write — `store_cycle` — and writes nothing. (Until
    2026-12-04 it climbed, a layer a step, until the process was out of
    memory: NUR527.) The test is of the LAYERS: a handle on an older layer
    of a store is another store to it (NUR539). -/
def writeHoldsItself (d : Defs) (id : Nat) (val : Value) : Bool :=
  match val.unquote with
  | .store cid => cid == id || (ancestors d id).contains cid
  | _ => false

/-- `CowSet`: a new layer over the store with the key written on it.
    Where the value written is itself a store, that store is now held
    here — its parent written in place. (The write that would make the
    parent chain a cycle is refused before this: `writeHoldsItself`.) -/
def cowSet (d : Defs) (id : Nat) (key : String) (val : Value) : Defs :=
  match get? d id with
  | none => d
  | some st =>
    let (newId, d) := alloc d { ty := st.ty, data := [(key, val)], proto := some id,
                                parent := st.parent, parentKey := st.parentKey }
    let d := match val.unquote with
      | .store cid => match get? d cid with
        | some c => put d cid { c with parent := some newId, parentKey := key }
        | none => d
      | _ => d
    propagate d newId st.parent st.parentKey

/-- `CowDel`: a new layer over the store, hiding the key. -/
def cowDel (d : Defs) (id : Nat) (key : String) : Defs :=
  match get? d id with
  | none => d
  | some st =>
    let (newId, d) := alloc d { ty := st.ty, deleted := [key], proto := some id,
                                parent := st.parent, parentKey := st.parentKey }
    propagate d newId st.parent st.parentKey

/-- THE KERNEL'S ROOT CONTEXT (core/go `InitRootContext`): the root, the
    System store under `__sys`, and under it `fs` and `__val` — each held
    by its parent under its key. Identities 1 to 4. -/
def rootContext : Defs :=
  [ (layerKey 1, [encode { ty := "Ideal/Store", data := [("__sys", .store 2)] }]),
    (layerKey 2, [encode { ty := "Ideal/Store/System", data := [("fs", .store 3), ("__val", .store 4)],
                           parent := some 1, parentKey := "__sys" }]),
    (layerKey 3, [encode { ty := "Ideal/Store", data := [("mem", .bool false), ("impl", .typeLit "None")],
                           parent := some 2, parentKey := "fs" }]),
    (layerKey 4, [encode { ty := "Ideal/Store", parent := some 2, parentKey := "__val" }]),
    (contextKey, [.list [.int 1] false]) ]

/-- A STORE KEY (core/go `StoreKey`): a word's or an atom's name, a
    string's text, an integer's digits. -/
def key (v : Value) : String :=
  match v.unquote with
  | .word w => w.name
  | .atom n => n
  | .str s => s
  | .tagged _ (.str s) => s
  | .int n => toString n
  | v => canon v

end Store
end Boru.Core
