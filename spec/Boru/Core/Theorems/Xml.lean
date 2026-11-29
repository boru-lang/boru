/-
  Boru.Core.Theorems.Xml — the XML element and the interpolated XML
  literal.

  An XML element is a value: a tag, its attributes — each a name and its
  text — and its children, which are text nodes and elements. The parser
  makes one of an XML literal that holds no `${…}`. A literal that holds
  one is a SKELETON: an expression, evaluated where it is stepped, and
  the element it builds takes its place.

  This file states: how an element prints; what a skeleton builds — its
  attributes as interpolated strings are evaluated, its children in
  order, text joined and empty text dropped, and what a hole's values
  become; that a hole is a region of its own; that held as data a
  skeleton is not built, and prints as its source; that in a word's
  window it is built before the word is matched; and that an element is
  itself exactly, and what it holds deeply — whatever the order of its
  attributes.

  Three things the kernel does that the rule does not say are stated here
  as the kernel has them, and marked: NUR509 (the `Node` type admits a
  list and a map and not an element, which sits under it), NUR510 (the
  type `Xml` sorts after its own elements) and NUR511 (a skeleton that
  holds a nested element is equal only to itself).

  Discharged by `native_decide` over the stated domains: the machine
  over the corpus fixture, and the build's own functions directly.
-/
import Boru.Core.Theorems.Enum

namespace Boru.Core.XmlThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.Equal

def int (n : Int) : Value := .int n
def quot (vs : List Value) : Value := .list vs false
/-- A hole. -/
def hole (toks : List Value) : Value := .parenExpr toks
/-- A constant element. -/
def el (tag : String) (attrs : List (String × String)) (kids : List Value) : Value :=
  .xml tag (attrs.map fun (k, v) => (k, .str v)) kids
/-- A skeleton with no attributes. -/
def sk (tag : String) (kids : List Value) : Value := .xmlInterp tag [] kids 0

/-- AN ELEMENT PRINTS AS WELL-FORMED XML: its attributes in order, their
    text escaped; with no children it closes itself; a text child is
    escaped, and an element child is printed the same way. -/
theorem an_element_prints_as_xml :
    canon (el "p" [] []) = "<p/>" ∧
    canon (el "p" [] [.str "hi"]) = "<p>hi</p>" ∧
    canon (el "p" [("a", "v"), ("b", "w")] [.str "hi", el "b" [] [.str "bold"], .str "tail"])
      = "<p a=\"v\" b=\"w\">hi<b>bold</b>tail</p>" ∧
    canon (el "p" [] [.str "a<b&c>d"]) = "<p>a&lt;b&amp;c&gt;d</p>" ∧
    canon (el "p" [("a", "q\"<&>")] []) = "<p a=\"q&quot;&lt;&amp;&gt;\"/>" ∧
    (el "p" [] []).typeOf = "Node/Xml" ∧
    conforms (el "p" [] []).typeOf "Node" = true := by
  native_decide

/-- A SKELETON IS BUILT WHERE IT IS STEPPED. Literal text is a text node —
    adjacent text ONE node, empty text none. A hole is run, and each
    value it leaves is added: written as text, and joined to the text
    around it. A hole that leaves nothing adds nothing. A nested
    skeleton is built with the one that holds it. -/
theorem a_skeleton_is_built_where_it_is_stepped :
    out [sk "p" [hole [int 5]]] = "<p>5</p>" ∧
    out [sk "p" [hole [w "addq", int 1, int 2]]] = "<p>3</p>" ∧
    out [sk "p" [.str "n=", hole [int 5], .str "!"]] = "<p>n=5!</p>" ∧
    out [sk "p" [hole [int 1, int 2]]] = "<p>12</p>" ∧
    out [sk "p" [hole []]] = "<p/>" ∧
    out [sk "p" [.str "a", hole [], .str "b"]] = "<p>ab</p>" ∧
    out [sk "p" [hole [.str ""]]] = "<p/>" ∧
    out [sk "p" [sk "b" [hole [int 5]]]] = "<p><b>5</b></p>" ∧
    out [sk "p" [hole [.none]]] = "<p>none</p>" ∧
    out [sk "p" [hole [.atom "foo"]]] = "<p>foo</p>" ∧
    out [sk "p" [hole [w "nosuch"]]] = "ERROR:undefined_word" ∧
    out [sk "p" [hole [w "boomq", int 1]]] = "ERROR:fixture_boom" := by
  native_decide

/-- WHAT A HOLE'S VALUE BECOMES. An element is a child element, not its
    text. A list gives each of its elements — ONE level only: a list
    inside it is one value, written as text — and each of those is a
    child element where it is an element. Anything else is a text node of
    the value written as text. -/
theorem what_a_holes_value_becomes :
    (xmlAddOne [] (el "b" [] []) == [el "b" [] []]) = true ∧
    (xmlAddOne [] (int 5) == [.str "5"]) = true ∧
    (xmlAddOne [.str "a"] (int 5) == [.str "a5"]) = true ∧
    (xmlAddOne [el "b" [] []] (int 5) == [el "b" [] [], .str "5"]) = true ∧
    (xmlAddText [.str "a"] "" == [.str "a"]) = true ∧
    out [sk "p" [hole [el "b" [] [.str "in"]]]] = "<p><b>in</b></p>" ∧
    out [sk "p" [hole [quot [int 1, int 2]]]] = "<p>12</p>" ∧
    out [sk "p" [hole [quot [el "b" [] [], el "i" [] []]]]] = "<p><b/><i/></p>" ∧
    out [sk "p" [hole [quot [quot [int 1], int 2]]]] = "<p>[1]2</p>" ∧
    out [sk "p" [hole [.typedList (.typeLit TInteger) [int 1, int 2]]]] = "<p>12</p>" ∧
    out [sk "p" [hole [el "b" [] [], .str "a", el "i" [] []]]] = "<p><b/>a<i/></p>" := by
  native_decide

/-- AN ATTRIBUTE'S VALUE IS AN INTERPOLATED STRING: its literal text and
    each hole's values written as text — an element there is written as
    text too, and escaped where the element is printed. A name written
    twice keeps the last value. -/
theorem an_attribute_is_an_interpolated_string :
    out [.xmlInterp "p" [("a", .interp [.str "x", hole [int 5]])] [] 0] = "<p a=\"x5\"/>" ∧
    out [.xmlInterp "p" [("a", .interp [hole [int 1, int 2]])] [] 0] = "<p a=\"12\"/>" ∧
    out [.xmlInterp "p" [("a", .interp [hole []])] [] 0] = "<p a=\"\"/>" ∧
    out [.xmlInterp "p" [("a", .interp [hole [el "b" [] []]])] [] 0] = "<p a=\"&lt;b/&gt;\"/>" ∧
    out [.xmlInterp "p" [("a", .interp [hole [int 1]]), ("a", .interp [hole [int 2]])] [] 0] = "<p a=\"2\"/>" ∧
    out [.xmlInterp "p" [("a", .interp [hole [w "nosuch"]])] [] 0] = "ERROR:undefined_word" := by
  native_decide

/-- A HOLE IS A REGION OF ITS OWN: it sees nothing of the stack the
    literal stands on; what it binds stays bound. -/
theorem a_hole_is_a_region_of_its_own :
    out [int 1, int 2, sk "p" [hole [w "depthq"]]] = "1 2 <p>0</p>" ∧
    out [int 1, int 2, sk "p" [hole [w "sumq"]]] = "ERROR:signature_error" ∧
    out [sk "p" [hole [w "def", w "q", int 5]], w "q"] = "<p/> 5" := by
  native_decide

/-- HELD AS DATA A SKELETON IS NOT BUILT, and prints as the source it
    came from: literal text escaped as an element's is, each hole `${…}`
    over its tokens — a child hole with no tokens `${}`, an attribute's
    nothing. In a list that is evaluated it is built. -/
theorem held_as_data_a_skeleton_is_its_source :
    out [quot [sk "p" [hole [int 5]]]] = "[<p>${5}</p>]" ∧
    out [.list [sk "p" [hole [int 5]]] true] = "[<p>5</p>]" ∧
    canon (.xmlInterp "p" [("a", .interp [.str "x", hole [w "n"]])] [.str "a<b", hole [w "addq", int 1, int 2], sk "b" [], hole []] 0)
      = "<p a=\"x${n}\">a&lt;b${addq 1 2}<b/>${}</p>" ∧
    canon (.xmlInterp "p" [("a", .interp [hole []])] [] 0) = "<p a=\"\"/>" ∧
    (sk "p" []).typeOf = "Word/__XI" ∧
    (sk "p" []).bearsActive = true ∧
    (el "p" [] []).bearsActive = false := by
  native_decide

/-- IN A WORD'S WINDOW A SKELETON IS AN EXPRESSION: where an overload
    still in play collects at its position it is built in place, and the
    element is the operand; past the word's last position it is stepped
    in its turn. A splice that holds one is code, not data. -/
theorem in_a_window_a_skeleton_is_built_first :
    out [w "dupq", sk "p" [hole [int 5]]] = "<p>5</p> <p>5</p>" ∧
    out [w "bothq", sk "p" [hole [int 1]], sk "q" [hole [int 2]]] = "<q>2</q>" ∧
    out [w "addq", int 1, sk "p" [hole [int 5]]] = "ERROR:signature_error" ∧
    out [w "addq", int 1, int 2, sk "p" [hole [int 5]]] = "3 <p>5</p>" ∧
    out [w "qanyq", sk "p" [hole [int 5]]] = "<p>5</p>" ∧
    spliceIsData (quot [sk "p" [hole [int 5]]]) = false ∧
    spliceIsData (quot [el "p" [] []]) = true := by
  native_decide

/-- AN ELEMENT IS ITSELF, AND IS WHAT IT HOLDS. Deeply, two elements are
    equal where they have the same tag, the same attributes — whatever
    their order — and the same children. Exactly, an element is equal to
    ITSELF: two that are not the same value are two elements, and of two
    that are nothing is stated. Two that are equal as elements unify, and
    the first is handed back. -/
theorem an_element_is_itself_and_what_it_holds :
    deq (el "p" [] []) (el "p" [] []) = true ∧
    deq (el "p" [("a", "1"), ("b", "2")] []) (el "p" [("b", "2"), ("a", "1")] []) = true ∧
    deq (el "p" [] [.str "a"]) (el "p" [] [.str "b"]) = false ∧
    deq (el "p" [] [el "b" [] []]) (el "p" [] [.str "b"]) = false ∧
    deq (el "p" [] []) (el "q" [] []) = false ∧
    deq (el "p" [("a", "1")] []) (el "p" [] []) = false ∧
    exactEqual (el "p" [] []) (el "q" [] []) = some false ∧
    exactEqual (el "p" [] []) (el "p" [] []) = none ∧
    exactEqual (el "p" [] []) (int 5) = some false ∧
    ((unify (el "p" [("a", "1"), ("b", "2")] []) (el "p" [("b", "2"), ("a", "1")] []))
      == some (el "p" [("a", "1"), ("b", "2")] [])) = true ∧
    ((unify (el "p" [] [.str "a"]) (el "p" [] [.str "b"])) == none) = true := by
  native_decide

/-- NUR509, AS THE KERNEL HAS IT: THE `Node` TYPE ADMITS A LIST AND A MAP
    AND NOT AN ELEMENT. `Xml` sits under `Node`, and an element is a
    member of `Xml` and of `Any`; but the `Node` type's own rule hands a
    list to the list family and a map to the map family, and refuses
    everything else. -/
theorem nur509_the_node_type_refuses_an_element :
    ((unify (el "p" [] []) (.typeLit "Node/Xml")) == some (el "p" [] [])) = true ∧
    ((unify (el "p" [] []) (.typeLit TAny)) == some (el "p" [] [])) = true ∧
    ((unify (el "p" [] []) (.typeLit TNode)) == none) = true ∧
    ((unify (quot [int 1]) (.typeLit TNode)) == some (quot [int 1])) = true ∧
    (unify (.map [] false) (.typeLit TNode)).isSome = true ∧
    conforms "Node/Xml" TNode = true := by
  native_decide

/-- NUR510, AS THE KERNEL HAS IT: THE TYPE `Xml` SORTS AFTER ITS
    ELEMENTS. No comparer owns a type and a value at one node of the
    `Node` branch: they are ordered by size and then by their prints. So
    `List` is before the empty list and `Map` before the empty map —
    because `L` is before `[` and `M` before `{` — and `Xml` is AFTER
    every element, because `X` is after `<`. Across families the rank
    decides: an element after a list and a map, before a function. -/
theorem nur510_the_type_xml_sorts_after_its_elements :
    totalCompare (.typeLit "Node/Xml") (el "p" [] []) = 1 ∧
    totalCompare (el "p" [] []) (.typeLit "Node/Xml") = -1 ∧
    totalCompare (.typeLit TList) (quot []) = -1 ∧
    totalCompare (.typeLit TMap) (.map [] false) = -1 ∧
    totalCompare (.typeLit TInteger) (int 0) = -1 ∧
    totalCompare (el "p" [] []) (el "q" [] []) = -1 ∧
    totalCompare (el "p" [] []) (quot []) = 1 ∧
    totalCompare (el "p" [] []) (.map [] false) = 1 ∧
    totalCompare (el "p" [] []) (int 5) = 1 := by
  native_decide

/-- NUR511, AS THE KERNEL HAS IT: A SKELETON THAT HOLDS A NESTED ELEMENT
    IS EQUAL ONLY TO ITSELF. Two skeletons held as data are one value
    where the engine prints them alike: the same tag, the same attributes
    in order, the same children. But what that print shows of a NESTED
    skeleton is its address — so two skeletons written the same, each
    with a nested one, are two values, where the same skeleton read twice
    is one. The order, which reads the canonical text, ties them. -/
theorem nur511_a_skeleton_with_a_nested_element_is_equal_only_to_itself :
    let flat (i : Nat) : Value := .xmlInterp "p" [] [hole [int 5]] i
    let nested (outer inner : Nat) : Value := .xmlInterp "p" [] [.xmlInterp "b" [] [] inner, hole [int 5]] outer
    sameValue (flat 1) (flat 2) = true ∧
    sameValue (.xmlInterp "p" [] [hole [int 5]] 1) (.xmlInterp "p" [] [hole [int 6]] 2) = false ∧
    sameValue (.xmlInterp "p" [] [hole [int 5]] 1) (.xmlInterp "p" [] [.str "", hole [int 5]] 2) = false ∧
    sameValue (nested 1 2) (nested 3 4) = false ∧
    sameValue (nested 1 2) (nested 1 2) = true ∧
    ((unify (quot [flat 1]) (quot [flat 2])).isSome) = true ∧
    ((unify (quot [nested 1 2]) (quot [nested 3 4])).isSome) = false ∧
    ((unify (quot [nested 1 2]) (quot [nested 1 2])).isSome) = true ∧
    out [.disjunct [flat 1, flat 2]] = "<p>${5}</p>" ∧
    out [.disjunct [nested 1 2, nested 3 4]] = "<p><b/>${5}</p> tor <p><b/>${5}</p>" ∧
    totalCompare (quot [nested 1 2]) (quot [nested 3 4]) = 0 := by
  native_decide

end Boru.Core.XmlThm
