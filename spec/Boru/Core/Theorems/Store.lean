/-
  Boru.Core.Theorems.Store — the stores and the scoped context.

  A STORE is a chain of copy-on-write key/value layers; the CONTEXT is a
  stack of them, its top the store the running code sees. This file
  states:

    * the root context the kernel starts with;
    * lookup: a key written on a newer layer wins, a key hidden on it is
      absent, otherwise the prototype answers — and enumeration agrees;
    * a write is COPY-ON-WRITE: a new layer, the context rebound; a write
      to a nested store climbs through the stores it is held in;
    * a region with a context layer of its own — a list literal, a driven
      loop's iteration, a call region, a macro's expansion — keeps its
      writes; a paren group,
      a counted loop, a branch and a function's frame do not;
    * a store is a handle: equal to the same layer, deeply equal by the
      keys it answers for, a value of `Store`, true, and as a default
      handed out fresh, what it holds with it.

  Two things the kernel does that the rules do not say are stated here as
  the kernel has them, and marked: NUR526 (a handle does not see its own
  write, and a second write through a nested handle is lost) and NUR539
  (a store is refused the write that would make it hold itself only where
  the LAYERS say so: through an older handle, or from the layer a program
  runs in, the context is written into a store it holds, holds itself
  from then on, and loses its later writes).

  Discharged by `native_decide`: the layers directly, and the machine
  over the corpus fixture.
-/
import Boru.Core.Theorems.Pathon

namespace Boru.Core.StoreThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.Equal
open Boru.Corespec (fixtureDefs)

def g (toks : List Value) : Value := .parenExpr toks
def C : Value := g [w "ctxq"]
def S : Value := g [w "sgetq", w "__sys", C]
def V : Value := g [w "sgetq", w "__val", S]
def F : Value := g [w "sgetq", w "fs", S]
def semi : Value := .endMark
def defv (name : String) (v : Value) : List Value := [semi, w "def", w name, v, semi]
def sset (k : String) (v target : Value) : List Value := [w "ssetq", w k, v, target, semi]
def keys (target : Value) : List Value := [w "skeysq", target]
def quot (vs : List Value) : Value := .list vs false

/-! ## The layers -/

/-- THE ROOT CONTEXT (core/go `InitRootContext`): the root holds `__sys`,
    the System store, which holds `fs` — `mem` false, `impl` None — and
    `__val`, empty; each is held by its parent under its key, and the
    context stack is the root. -/
theorem the_root_context :
    (Store.stack Store.rootContext == [1] &&
     Store.visible Store.rootContext 1 == [("__sys", .store 2)] &&
     Store.visible Store.rootContext 2 == [("__val", .store 4), ("fs", .store 3)] &&
     Store.visible Store.rootContext 3 == [("impl", .typeLit "None"), ("mem", .bool false)] &&
     Store.visible Store.rootContext 4 == [] &&
     ((Store.get? Store.rootContext 3).map (·.parent) == some (some 2)) &&
     ((Store.get? Store.rootContext 2).map (·.parentKey) == some "__sys") &&
     out (keys C) == "['__sys']" && out (keys S) == "['__val' 'fs']") = true := by
  native_decide

/-- LOOKUP WALKS THE LAYERS, NEWEST FIRST (core/go `Get`): a key written
    on a newer layer wins, a key hidden on it is absent below it, and
    otherwise the prototype answers. ENUMERATION AGREES (`VisibleEntries`,
    NUR052): each key once, at its newest value, a hidden one not at all,
    sorted by key. -/
theorem lookup_walks_the_layers_newest_first :
    (let d : Defs :=
       [ (Store.layerKey 10, [Store.encode { ty := "Ideal/Store", data := [("a", .int 1), ("b", .int 2)] }]),
         (Store.layerKey 11, [Store.encode { ty := "Ideal/Store", data := [("a", .int 9)], deleted := ["b"], proto := some 10 }]),
         (Store.layerKey 12, [Store.encode { ty := "Ideal/Store", data := [("b", .int 5)], proto := some 11 }]) ]
     (Store.lookup d 11 "a" == some (.int 9)) && (Store.lookup d 11 "b" == none) &&
     (Store.lookup d 10 "b" == some (.int 2)) && (Store.lookup d 12 "b" == some (.int 5)) &&
     (Store.lookup d 12 "z" == none) &&
     Store.visible d 11 == [("a", .int 9)] &&
     Store.visible d 12 == [("a", .int 9), ("b", .int 5)] &&
     Store.visible d 10 == [("a", .int 1), ("b", .int 2)]) = true := by
  native_decide

/-! ## A write -/

/-- A WRITE AND A DELETE, read through the context: the key written is
    there, a later write wins, a delete hides it — an inherited key too —
    and a write after the delete brings it back. -/
theorem a_write_and_a_delete :
    (out (sset "a" (.int 1) C ++ [w "sgetq", w "a", C]) == "1" &&
     out (sset "a" (.int 1) C ++ sset "a" (.int 2) C ++ [w "sgetq", w "a", C]) == "2" &&
     out (sset "a" (.int 1) C ++ [w "sdelq", w "a", C, semi, w "sgetq", w "a", C]) == "none" &&
     out (sset "a" (.int 1) C ++ [w "sdelq", w "a", C, semi] ++ sset "a" (.int 2) C ++ [w "sgetq", w "a", C]) == "2" &&
     out ([w "sdelq", w "__sys", C, semi] ++ keys C) == "[]" &&
     out (sset "x" (.int 1) V ++ keys V) == "['x']" &&
     out ([w "sgetq", w "zz", C]) == "none") = true := by
  native_decide

/-- NUR526, AS THE KERNEL HAS IT: A WRITE IS COPY-ON-WRITE. The handle
    written through still names the old layer: it does not see its own
    write, which the context does. Two writes through a handle on the
    context are both kept — the second is relinked under the first. But
    through a NESTED store's handle, the second write builds a second
    root from the old one, which the first shadows: it is lost. -/
theorem nur526_a_write_is_copy_on_write :
    (out (defv "s" C ++ sset "a" (.int 1) (w "s") ++ [w "sgetq", w "a", w "s"]) == "none" &&
     out (defv "s" C ++ sset "a" (.int 1) (w "s") ++ [w "sgetq", w "a", C]) == "1" &&
     out (defv "c" C ++ sset "a" (.int 1) (w "c") ++ sset "b" (.int 2) (w "c") ++ keys C) == "['__sys' 'a' 'b']" &&
     out (defv "v" V ++ sset "x" (.int 1) (w "v") ++ keys (w "v")) == "[]" &&
     out (defv "v" V ++ sset "x" (.int 1) (w "v") ++ sset "y" (.int 2) (w "v") ++ keys V) == "['x']" &&
     out (defv "v" V ++ sset "x" (.int 1) (w "v") ++ sset "y" (.int 2) V ++ keys V) == "['x' 'y']") = true := by
  native_decide

/-- A WRITE TO A NESTED STORE CLIMBS: its new layer is held, under the
    same key, by a new layer of the store it is in, up to the root — and
    the context is rebound. A layer the context INHERITS from is moved in
    place, so a handle on the context taken before sees the write and is
    still the context store; a handle on the store it is in does not. A
    store written into another is held there from then on. -/
theorem a_write_to_a_nested_store_climbs :
    (out (defv "s" C ++ sset "x" (.int 1) V ++ keys (g [w "sgetq", w "__val", g [w "sgetq", w "__sys", w "s"]]))
       == "['x']" &&
     out (defv "s" C ++ sset "x" (.int 1) V ++ [w "s", w "eqq", C]) == "true" &&
     out (defv "ss" S ++ sset "x" (.int 1) (g [w "sgetq", w "__val", w "ss"])
          ++ keys (g [w "sgetq", w "__val", w "ss"])) == "[]" &&
     out (sset "g" F V ++ sset "q" (.int 1) (g [w "sgetq", w "g", V]) ++ keys (g [w "sgetq", w "g", V]))
       == "['impl' 'mem' 'q']" &&
     out (sset "g" F V ++ sset "q" (.int 1) (g [w "sgetq", w "g", V]) ++ keys F) == "['impl' 'mem']") = true := by
  native_decide

/-- A STORE DOES NOT HOLD ITSELF (core/go `CowSet`, `storeHeldAt`): the
    write of a store into itself, or into a store it holds at any depth,
    is refused — `store_cycle` — and nothing is written; a store the
    target holds, and one beside it, are written. (The kernel re-parents
    the store written before it climbs, so the climb would follow a
    cycle: until 2026-12-04 it did, until the process was out of memory —
    NUR527.) -/
theorem a_store_does_not_hold_itself :
    (let d := Store.rootContext
     Store.writeHoldsItself d 1 (.store 1) && Store.writeHoldsItself d 3 (.store 2) &&
     Store.writeHoldsItself d 3 (.store 1) && Store.writeHoldsItself d 4 (.store 4) &&
     !Store.writeHoldsItself d 2 (.store 4) && !Store.writeHoldsItself d 4 (.store 3) &&
     !Store.writeHoldsItself d 1 (.int 5) &&
     out (sset "b" C C ++ [.int 5]) == "ERROR:store_cycle" &&
     out (defv "c" C ++ sset "b" (w "c") (w "c")) == "ERROR:store_cycle" &&
     out (sset "f" F F) == "ERROR:store_cycle" &&
     out (sset "s" S F ++ [.int 5]) == "ERROR:store_cycle" &&
     out (sset "g" V F ++ sset "s" S (g [w "sgetq", w "g", F])) == "ERROR:store_cycle" &&
     out (sset "g" V F ++ sset "s" F (g [w "sgetq", w "g", F])) == "ERROR:store_cycle" &&
     out (sset "g" V F ++ sset "s" (g [w "sgetq", w "g", F]) F ++ keys F) == "['g' 'impl' 'mem' 's']" &&
     out (sset "v" V S ++ keys (g [w "sgetq", w "v", S])) == "[]" &&
     out (sset "n" (.int 5) C ++ sset "b" C C) == "ERROR:store_cycle") = true := by
  native_decide

/-- NUR539, AS THE KERNEL HAS IT: THE REFUSAL READS THE LAYERS. The
    context a program runs in is a layer over the one `__sys` is held in,
    and a handle taken before a write names the layer before it: neither
    is a store the target is held in, so the context is written into a
    store it holds. It then holds itself, and a later write to it climbs
    to where it is held — the context does not see it. -/
theorem nur539_the_context_written_into_a_store_it_holds :
    (out (sset "s" C F ++ [g [w "sgetq", w "s", F], w "eqq", C]) == "true" &&
     out (sset "s" C F ++ sset "q" (.int 1) C ++ [w "sgetq", w "q", C]) == "none" &&
     out (sset "s" C F ++ sset "q" (.int 1) C ++ [w "sgetq", w "q", g [w "sgetq", w "s", F]]) == "1" &&
     out (defv "c" C ++ sset "a" (.int 1) (w "c") ++ sset "b" C (w "c") ++ [g [w "sgetq", w "b", C], w "eqq", C])
       == "true" &&
     out (defv "c" C ++ sset "a" (.int 1) (w "c") ++ sset "b" C (w "c") ++ sset "q" (.int 1) C ++ [w "sgetq", w "q", C])
       == "none") = true := by
  native_decide

/-! ## Which constructs keep their writes -/

/-- A REGION WITH A CONTEXT LAYER OF ITS OWN KEEPS WHAT IT WRITES: a list
    literal, a driven loop's iteration, a call region, a macro's expansion
    — each sees its own write and leaves none. A paren group, a counted
    loop, a branch and a function's frame run in the context they are in:
    their writes stay. -/
theorem which_constructs_keep_their_writes :
    (out ([.list [g (sset "a" (.int 1) C), g [w "sgetq", w "a", C]] true, semi, w "sgetq", w "a", C]) == "[1] none" &&
     out ([w "eachq", .list [.int 1, .int 2] false, .list (sset "x" (.int 1) C ++ keys C) false])
       == "[1 ['__sys' 'x'] 2 ['__sys' 'x']]" &&
     out ([w "eachq", .list [.int 1, .int 2] false, .list (keys C ++ [semi] ++ sset "x" (.int 1) C) false])
       == "[1 ['__sys'] 2 ['__sys']]" &&
     out ([w "callq", .int 5, .list (sset "x" (.int 1) C) false, semi, w "sgetq", w "x", C]) == "5 none" &&
     out ([g (sset "x" (.int 1) C), w "sgetq", w "x", C]) == "1" &&
     out ([w "forq", .int 2, .list (keys C ++ [semi] ++ sset "x" (.int 1) C) false]) == "['__sys'] ['__sys' 'x']" &&
     out ([w "ifq", .list [.bool true] false, .list (sset "a" (.int 1) C) false, .list [] false, semi,
           w "sgetq", w "a", C]) == "1" &&
     out ([semi, w "def", w "m", .openParen, w "macq",
           quot [quot [w "a"], quot [w "ssetq", w "y", .int 2, C, quot [w "unquote", w "a"]]], .closeParen, semi,
           w "m", .int 5, semi, w "sgetq", w "y", C]) == "5 none") = true := by
  native_decide

/-! ## A store is a value -/

/-- A STORE IS A HANDLE (core/go `opaqueIdealExactEqual`): equal to the
    same layer and to no other, wherever it travels. DEEPLY it is the keys
    it answers for (`storeDeepEqual`): a store before a write is not
    deeply equal to the context after it, and after the write is deleted
    again it is — while still another store. A store is no map. -/
theorem a_store_is_a_handle :
    ((exactEqual (.store 7) (.store 7) == some true) && (exactEqual (.store 7) (.store 8) == some false) &&
     (exactEqual (.store 7) (.map [] false) == some false) &&
     out (defv "v" V ++ [g [.list [w "v"] true, w "dot", .int 0], w "eqq", w "v"]) == "true" &&
     out ([C, w "eqq", C]) == "true" &&
     out (defv "s" C ++ sset "a" (.int 1) C ++ [w "s", w "eqq", C]) == "false" &&
     out (defv "s" C ++ sset "a" (.int 1) C ++ [w "s", w "deqq", C]) == "false" &&
     out (defv "s" C ++ sset "a" (.int 1) C ++ [w "sdelq", w "a", C, semi, w "s", w "deqq", C]) == "true" &&
     out (defv "s" C ++ sset "a" (.int 1) C ++ [w "sdelq", w "a", C, semi, w "s", w "eqq", C]) == "false" &&
     out ([V, w "deqq", .map [] false]) == "false") = true := by
  native_decide

/-- A STORE IS A VALUE OF `Store`, under `Ideal`: its type and a slot of
    either take it, `Map` does not, and two stores have no meet. It is
    true. As a parameter's type it constrains nothing. -/
theorem a_store_is_a_value_of_store :
    ((Value.store 7).typeOf == "Ideal/Store" && conforms "Ideal/Store" "Ideal" &&
     (unify (.typeLit "Ideal/Store") (.store 7) == some (.store 7)) &&
     (unify (.store 7) (.typeLit TMap) == none) && (unify (.store 7) (.store 8) == none) &&
     (unify (.negation (.typeLit "Ideal/Store")) (.store 7) == none) &&
     truthOf (.store 7) &&
     (match FnSpec.resolveSigType {} (.store 7) with
      | .ok (t, none) => t == TAny
      | _ => false)) = true := by
  native_decide

/-- A STORE AS A DEFAULT IS HANDED OUT FRESH (core/go `FreshenDefault`): a
    new layer, its own entries fresh, over the same prototype and held in
    the same place — so it answers for the same keys, and a write through
    it climbs to where the default was held. -/
theorem a_store_default_is_handed_out_fresh :
    (let d := fixtureDefs
     (match Flex.freshen d (.store 3) with
      | (.store nid, d') => nid != 3 && Store.visible d' nid == Store.visible d 3 &&
          ((Store.get? d' nid).map (·.parent) == some (some 2))
      | _ => false) &&
     Flex.holdsMutable 4 (.store 3)) = true := by
  native_decide

/-- WHAT A STORE DEFAULT HOLDS IS FRESH WITH IT: a flexible list inside a
    list the store holds is a new flexible list in the new layer — the
    walk's fuel counts what the layers hold, not the handle alone. -/
theorem what_a_store_default_holds_is_fresh :
    (let d := Store.put fixtureDefs 4
       { ty := "Ideal/Store", data := [("e", .list [.flex 99 (.list [.int 1] false)] false)],
         parent := some 2, parentKey := "__val" }
     match Flex.freshen d (.store 4) with
     | (.store nid, d') =>
       nid != 4 &&
       (match ((Store.get? d' nid).bind (fun (l : Store.Layer) => l.data.lookup "e") : Option Value) with
        | some (.list [.flex i inner] _) => i != 99 && inner == .list [.int 1] false
        | _ => false)
     | _ => false) = true := by
  native_decide

end Boru.Core.StoreThm
