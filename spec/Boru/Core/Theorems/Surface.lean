/-
  Boru.Core.Theorems.Surface — the surface, and the types that expose it.

  A SURFACE is a contract: the operations a conforming type must have a
  function for, each a function shape with `Self` where the type stands.
  It carries no bodies and no state. A program names it, and the name is
  a node under `Surface`.

  A type EXPOSES a surface by saying so — once every operation has, under
  its name, a signature that satisfies the shape with `Self` the type.
  Conformance is explicit: a type that has every operation and never
  said so is no member. A surface's members are the values of a type
  that exposes it, or of a type under one.

  Two things the kernel does that the rule does not say are marked:
  NUR464 (a surface no program named has no print of its own — stated
  here as a fixed text no row pins) and NUR465 (a surface asks only its
  conformance set of whatever it meets — `Any`, `None`, a union and its
  own content are refused, and a type that exposes it is its meet where
  the membership test refuses it).

  Discharged by `native_decide` over the stated domains.
-/
import Boru.Core.Theorems.Table

namespace Boru.Core.Surface
open Boru.Core
open Boru.Core.Counted (w outWith out ints)
open Boru.Core.Negation (quot one refused builtinTypes)
open Boru.Corespec (fixtureDefs)

/-! ## The domains -/

def TSurface : TypeId := "Ideal/Surface"
def TSelf : TypeId := "Type/Self"

/-- The class `C`, a class `D` under it, and a class `E` beside them. -/
def cPath : TypeId := mintedPath "Ideal/Class" "C" 1
def dPath : TypeId := mintedPath cPath "D" 2
def ePath : TypeId := mintedPath "Ideal/Class" "E" 3
def cls (path : TypeId) (ident : Nat) (name : String) : Value :=
  .named path (.classType path ident name "Class" [("r", .typeLit TInteger)])
def cNode : Value := cls cPath 11 "Class/C"
def dNode : Value := cls dPath 12 "Class/C/D"
def eNode : Value := cls ePath 13 "Class/E"
def inst (path : TypeId) (cid : Nat) (name : String) : Value := .obj path name cid 99 [("r", .int 1)]

/-- The surface `Shape`, of identity 7 — named, and as its content — and
    a second surface of the same contract. -/
def shapePath : TypeId := mintedPath TSurface "Shape" 4
def required : List (String × Value) :=
  [("area", .fnShape [.mk [.mk "" TSelf none false false false {}] [TInteger] 1 (.native "") false])]
def shapeBody : Value := .surface shapePath 7 "Surface/Shape" required
def shape : Value := .named shapePath shapeBody
def other : Value := .named (mintedPath TSurface "Sh2" 5) (.surface (mintedPath TSurface "Sh2" 5) 8 "Surface/Sh2" required)
/-- A surface no program named. -/
def anon : Value := .surface TSurface 9 "" required

/-- `C` exposes `Shape`, and the surface no program named; nothing else
    exposes anything. -/
def o : Oracle := { Oracle.silent with exposes := fun i t => (i == 7 || i == 9) && t == cPath }
def meet (a b : Value) : Option Value := unifyO o a b

/-! ## The surface -/

/-- A SURFACE IS A TYPE. Named, it sits at a node under `Surface` and
    reads as its name; its content prints as its contract — its name,
    and the operations it requires. It is true as a condition and no
    plain value. One no program named sits at `Surface`. -/
theorem a_surface_is_a_type :
    (shape.typeOf == shapePath && conforms shape.typeOf TSurface &&
     canon shape == "Shape" &&
     canon shapeBody == "surface<Surface/Shape>{area}" &&
     canon (.typedList shapeBody []) == "[:surface<Surface/Shape>{area}]" &&
     coerceBoolean shapeBody && coerceBoolean anon && !shapeBody.isPlain && shapeBody.isType &&
     TypeInstall.isTypeBody shapeBody &&
     anon.typeOf == TSurface) = true := by
  native_decide

/-- A SURFACE'S MEMBERS ARE THE VALUES OF A TYPE THAT EXPOSES IT — or of
    a type under one. An instance of `C` is a member, from either side,
    and so is an instance of `D`, a class under `C`; an instance of `E`,
    which never said so, is not, and neither is an Integer. The types
    themselves meet the surface the same way. Against itself a surface
    is itself, and two surfaces have no meet, though they require the
    same. -/
theorem a_surfaces_members_expose_it :
    (meet shape (inst cPath 11 "Class/C") == some (inst cPath 11 "Class/C") &&
     meet (inst cPath 11 "Class/C") shape == some (inst cPath 11 "Class/C") &&
     meet shape (inst dPath 12 "Class/C/D") == some (inst dPath 12 "Class/C/D") &&
     meet shape (inst ePath 13 "Class/E") == none &&
     meet shape (.int 5) == none &&
     meet shape cNode == some cNode &&
     meet cNode shape == some cNode &&
     meet shape dNode == some dNode &&
     meet shape eNode == none &&
     meet shape (.typeLit TInteger) == none &&
     meet shape shape == some shape &&
     meet shape other == none &&
     -- a slot declared as the surface asks the same of a value
     memberMatchO o shape (inst cPath 11 "Class/C") &&
     memberMatchO o shape (inst dPath 12 "Class/C/D") &&
     !memberMatchO o shape (inst ePath 13 "Class/E") &&
     !memberMatchO o shape (.int 5) &&
     memberMatchO o shape shape) = true := by
  native_decide

/-- CONFORMANCE IS EXPLICIT. With nothing declared, nothing is a member:
    not the instance, not the type — whatever functions there are. -/
theorem conformance_is_explicit :
    (unifyO Oracle.silent shape (inst cPath 11 "Class/C") == none &&
     unifyO Oracle.silent shape cNode == none &&
     !memberMatchO Oracle.silent shape (inst cPath 11 "Class/C")) = true := by
  native_decide

/-- NUR465, as the kernel has it. A SURFACE ASKS ONLY ITS CONFORMANCE SET
    of whatever it meets. `Any` does not leave it standing, from either
    side; nor does `None`, nor `Surface`, the node it sits under. A union
    that holds the type that exposes it is refused — the surface asks the
    union, not its alternatives — while a union that holds the surface
    takes a member. The name has no meet with the surface written out.
    And the type that exposes it is its meet, where a slot declared as
    the surface — which asks a TYPE only whether it is the surface —
    refuses that type. -/
theorem nur465_a_surface_asks_only_its_conformance_set :
    (meet shape (.typeLit TAny) == none &&
     meet (.typeLit TAny) shape == none &&
     meet shape (.typeLit TNone) == none &&
     meet shape (.typeLit TSurface) == none &&
     meet shape (.disjunct [cNode, .typeLit TInteger]) == none &&
     meet (.disjunct [shape, .typeLit TInteger]) (inst cPath 11 "Class/C") == some (inst cPath 11 "Class/C") &&
     meet shape shapeBody == none &&
     meet shapeBody shapeBody == some shapeBody &&
     meet shapeBody (.typeLit TAny) == none &&
     -- the type: the unifier's meet, and no member at a slot
     meet shape cNode == some cNode &&
     !memberMatchO o shape cNode) = true := by
  native_decide

/-- A SURFACE NO PROGRAM NAMED is the surface it was: itself against
    itself, and a type that exposes it meets it. But it has no node of
    its own to ask a VALUE at, and takes none. NUR464: it has no print of
    its own either — the kernel's is a dump with an address in it; it is
    written here as one fixed text. -/
theorem a_surface_no_program_named :
    (meet anon anon == some anon &&
     meet anon cNode == some cNode &&
     meet cNode anon == some cNode &&
     meet anon (inst cPath 11 "Class/C") == none &&
     meet anon (.typeLit TAny) == none &&
     canon anon == "Surface(&{…})") = true := by
  native_decide

/-! ## Through the machine -/

def surfq : List Value :=
  [.openParen, w "surfq", .map [("area", quot [quot [w "Self"], quot [w "Integer"]])] false, .closeParen]
def typeqC : List Value :=
  [.endMark, w "typeq", w "C", .openParen, w "classq", .map [("r", .typeLit TInteger)] false, .closeParen, .endMark]
def defArea (param ret : String) : List Value :=
  [.endMark, w "def", w "area", .openParen, w "fn",
   quot [quot [w param], quot [w ret], quot [.int 1]], .closeParen, .endMark]
def typeqShape : List Value := [.endMark, w "typeq", w "Shape"] ++ surfq ++ [.endMark]
def exposes : List Value := [w "exposesq", w "Shape", w "C", .endMark]
def makeC : List Value := [.openParen, w "makeq", w "C", .map [("r", .int 1)] false, .closeParen]
def defF (param : String) : List Value :=
  [.endMark, w "def", w "f", .openParen, w "fn",
   quot [quot [w param], quot [w "Any"], quot [.str "hit"]], .closeParen, .endMark]

/-- A TYPE EXPOSES A SURFACE where every operation has a signature that
    satisfies its shape with `Self` the type: `area` takes a `C` and
    returns an Integer. Parameters are contravariant — a function that
    takes anything will do — and returns covariant: one that returns a
    String will not. No word of the operation's name, and a type the
    word has no signature for, are refused. What exposes must be a type,
    and what is exposed a surface. -/
theorem a_type_exposes_a_surface :
    (let pre (area : List Value) := typeqC ++ area ++ typeqShape
     out (pre (defArea "c:C" "Integer") ++ exposes ++ [w "meetq", w "Shape", w "C"]) == "C" &&
     out (pre (defArea "c:Any" "Integer") ++ exposes ++ [w "meetq", w "Shape", w "C"]) == "C" &&
     out (pre (defArea "c:C" "String") ++ exposes) == "ERROR:surface_unsatisfied" &&
     out (pre [] ++ exposes) == "ERROR:surface_unsatisfied" &&
     out (pre (defArea "c:C" "Integer") ++ [w "exposesq", w "Shape", w "Integer"]) == "ERROR:surface_unsatisfied" &&
     out (pre (defArea "c:C" "Integer") ++ [w "exposesq", w "Shape", .int 5]) == "ERROR:exposes_error" &&
     out (pre (defArea "c:C" "Integer") ++ [w "exposesq", w "C", w "Shape"]) == "ERROR:exposes_error") = true := by
  native_decide

/-- THROUGH THE MACHINE: a surface is built, named and exposed. Before a
    type exposes it, its instance is no member; after, the instance is —
    at the unifier, at a slot and at a return — and an Integer is not.
    The conformance outlives the operation's word. A surface installed
    from a declaration starts with the types the declaration had, and is
    a surface of its own. -/
theorem a_surface_through_the_machine :
    (let pre := typeqC ++ defArea "c:C" "Integer" ++ typeqShape
     out (pre ++ [w "Shape"]) == "Shape" &&
     out (pre ++ [w "meetq", w "Shape"] ++ makeC) == "ERROR:fixture_no_meet" &&
     out (pre ++ exposes ++ [w "meetq", w "Shape"] ++ makeC) == "Class/C{r:1}" &&
     out (pre ++ exposes ++ defF "s:Shape" ++ [w "f"] ++ makeC) == one (.str "hit") &&
     out (pre ++ exposes ++ defF "s:Shape" ++ [w "f", .int 5]) == refused &&
     out (pre ++ exposes ++ defF "s:Shape" ++ [w "f", w "C"]) == refused &&
     out (pre ++ exposes ++ [w "meetq", w "Shape", w "Any"]) == "ERROR:fixture_no_meet" &&
     out (pre ++ exposes ++ [.endMark, w "undef", w "area", .endMark, w "meetq", w "Shape", w "C"]) == "C" &&
     out ([w "surfq", .map [] false]) == "ERROR:surface_error" &&
     -- installed from a declaration: seeded, and its own
     (let decl := typeqC ++ defArea "c:C" "Integer" ++ [.endMark, w "def", w "s"] ++ surfq ++ [.endMark]
      out (decl ++ [w "exposesq", w "s", w "C", .endMark, w "typeq", w "Shape", w "s", .endMark,
                    w "meetq", w "Shape"] ++ makeC) == "Class/C{r:1}" &&
      out (decl ++ [w "typeq", w "Shape", w "s", .endMark] ++ exposes ++ [w "meetq", w "s", w "C"])
        == "ERROR:fixture_no_meet")) = true := by
  native_decide

/-- CONFORMANCE IS THE NODE'S. A newtype that exposed a surface before it
    had a name exposes it under its name: the type meets the surface, and
    a value tagged with it is a member — while a plain Integer, whose
    type never exposed anything, is not. -/
theorem conformance_follows_a_node_named_later :
    (let pre :=
       defArea "n:Integer" "Integer" ++ typeqShape
         ++ [.endMark, w "def", w "n", .openParen, w "refineq", w "Integer", .closeParen, .endMark,
             w "exposesq", w "Shape", w "n", .endMark, w "typeq", w "N", w "n", .endMark]
     out (pre ++ [w "meetq", w "Shape", w "N"]) == "N" &&
     out (pre ++ [w "meetq", w "Shape", .openParen, w "tagq", w "N", .int 5, .closeParen]) == "5" &&
     out (pre ++ [w "meetq", w "Shape", .int 5]) == "ERROR:fixture_no_meet") = true := by
  native_decide

end Boru.Core.Surface
