/-
  Boru.Core.Theorems.Pathon — a path, as the core has one.

  A Pathon is a VOLUME — a Windows drive, `C:`, or none — whether it is
  ROOTED, and its SEGMENTS (core/go `PathonInfo`). The kernel owns its
  identity, its payload, its parse, its print and its order; the rest of
  the Micron family — the literal grammar, the family's own behaviour,
  its equality among them — is the base layer's. So in a BARE kernel:

    * a path is made only by `make` WITH AN OPTIONS MAP (`MakeWithOpts`,
      `MakeScalarOptsHandler` → `MakePathon`), which reads `abs`; the
      two-operand form is the family's, and is `unsupported`;
    * it prints as it is written, and is ordered by the natural path
      order (NUR012);
    * the unifier and a union take two of the same content for one
      value, but it has NO exact or deep equality: a path is equal to
      nothing, itself included — so an enumeration of paths is sorted
      and loses its repeats, as one that holds a NaN does (NUR508) —
      while a path tagged with a newtype is compared by its CONTENT;
    * it is a literal type body, a singleton; and, written as a
      parameter's type, it constrains nothing (NUR493's tail).

  Discharged by `native_decide` over the stated domains: the parse, the
  print and the order directly, and the machine over the corpus fixture.
-/
import Boru.Core.Theorems.Flex

namespace Boru.Core.PathonThm
open Boru.Core
open Boru.Core.Counted (w out)
open Boru.Core.Equal
open Boru.Corespec (fixtureDefs)

def TPathon : TypeId := "Scalar/Micron/Pathon"
def pth (volume : String) (abs : Bool) (parts : List String) : Value := .pathon volume abs parts
def print (v : Value) : String := canon v
/-- `( makeq Pathon src { } )`, and with `abs: true`. -/
def mk (src : Value) : Value := .parenExpr [w "makeq", .typeLit TPathon, src, .map [] true]
def mkAbs (src : Value) : Value := .parenExpr [w "makeq", .typeLit TPathon, src, .map [("abs", w "true")] true]
def l (elems : List Value) : Value := .list elems false

/-! ## The parse and the print -/

/-- A PATH STRING IS READ BY ITS FIRST TWO CHARACTERS (core/go
    `parsePathonString`). A DRIVE — an ASCII letter and a colon — makes a
    Windows path: either slash separates, it is rooted where a separator
    follows the colon, and it prints with `\`. Any other string is POSIX:
    only `/` separates, `\` is an ordinary character, it is rooted where
    it begins with `/`. Empty segments are dropped either way, and `.` is
    a segment like any other. -/
theorem a_path_string_is_read_by_its_first_two_characters :
    (Pathon.parse "a/b" == pth "" false ["a", "b"] &&
     Pathon.parse "/a/b" == pth "" true ["a", "b"] &&
     Pathon.parse "a//b/" == pth "" false ["a", "b"] &&
     Pathon.parse "//a" == pth "" true ["a"] &&
     Pathon.parse "" == pth "" false [] &&
     Pathon.parse "/" == pth "" true [] &&
     Pathon.parse "a\\b" == pth "" false ["a\\b"] &&
     Pathon.parse "a/./b" == pth "" false ["a", ".", "b"] &&
     Pathon.parse "C:\\x\\y" == pth "C:" true ["x", "y"] &&
     Pathon.parse "C:/x" == pth "C:" true ["x"] &&
     Pathon.parse "C:x" == pth "C:" false ["x"] &&
     Pathon.parse "C:" == pth "C:" false [] &&
     Pathon.parse "c:\\x" == pth "c:" true ["x"] &&
     Pathon.parse "1:\\x" == pth "" false ["1:\\x"]) = true := by
  native_decide

/-- A PATH PRINTS AS IT IS WRITTEN (core/go `PathonInfo.String`): a
    driveless path POSIX-style, a drive path the Windows way — so a
    drive path written with `/` prints with `\`, and the print of a path
    read back is the same path. -/
theorem a_path_prints_as_it_is_written :
    (print (pth "" false ["a", "b"]) == "a/b" && print (pth "" true ["a", "b"]) == "/a/b" &&
     print (pth "" false []) == "" && print (pth "" true []) == "/" &&
     print (pth "C:" true ["x", "y"]) == "C:\\x\\y" && print (pth "C:" false ["x"]) == "C:x" &&
     print (pth "C:" true []) == "C:\\" && print (pth "C:" false []) == "C:" &&
     print (Pathon.parse "C:/x") == "C:\\x" &&
     ["a/b", "/a/b", "", "/", "C:\\x\\y", "C:x", "C:\\", "a\\b"].all fun s =>
       Pathon.parse (print (Pathon.parse s)) == Pathon.parse s) = true := by
  native_decide

/-! ## Making one -/

/-- A BARE KERNEL MAKES A PATH ONLY WITH AN OPTIONS MAP. With one, a
    string is parsed and a list is a list of segments — each written as
    text and split on `/`, no drive read, the first rooting the path
    where it begins with `/`; `abs: true` roots it; anything else is
    refused. Without one the family's maker is the base layer's, and a
    bare kernel has none: `unsupported`. -/
theorem a_bare_kernel_makes_a_path_only_with_options :
    (out [w "makeq", .typeLit TPathon, .str "a/b", .map [] true] == "a/b" &&
     out [w "makeq", .typeLit TPathon, .str "a/b"] == "ERROR:unsupported" &&
     out [w "makeq", .typeLit TPathon, .map [] true, .str "a/b"] == "a/b" &&
     out [w "makeq", .typeLit TPathon, l [.str "/a", .str "b/c"], .map [] true] == "/a/b/c" &&
     out [w "makeq", .typeLit TPathon, l [.str "a", .str "/b"], .map [] true] == "a/b" &&
     out [w "makeq", .typeLit TPathon, l [.str "C:\\x", .str "y"], .map [] true] == "C:\\x/y" &&
     out [w "makeq", .typeLit TPathon, l [.int 1, .int 2], .map [] true] == "1/2" &&
     out [w "makeq", .typeLit TPathon, l [], .map [] true] == "" &&
     out [w "makeq", .typeLit TPathon, .str "a/b", .map [("abs", .bool true)] true] == "/a/b" &&
     out [w "makeq", .typeLit TPathon, .str "/a", .map [("abs", .bool false)] true] == "/a" &&
     out [w "makeq", .typeLit TPathon, .str "a/b", .map [("abs", .str "yes")] true] == "a/b" &&
     out [w "makeq", .typeLit TPathon, .int 5, .map [] true] == "ERROR:type_error" &&
     out [w "makeq", .typeLit TPathon, mk (.str "a"), .map [] true] == "ERROR:type_error" &&
     -- the `abs` reader takes a Boolean, and resolves no word
     Make.absOption [("abs", .bool true)] && !Make.absOption [("abs", w "true")] &&
     !Make.absOption [("abs", .str "true")] && !Make.absOption []) = true := by
  native_decide

/-! ## The order -/

/-- THE NATURAL PATH ORDER (core/go `comparePathons`, NUR012): the volume
    — a driveless path before a drive one; then a rooted path before a
    relative one; then segment by segment; and a directory just before
    what it holds — so `a/z` comes before `b`, which the print would put
    after it. A string and a list of the same segments tie. Against
    another scalar a path is ordered by where its type sits: after a
    string, a number, and its own type. -/
theorem the_natural_path_order :
    (let o (a b : Value) : Int := totalCompare a b
     o (pth "" false ["a", "b"]) (pth "" false ["a", "c"]) == -1 &&
     o (pth "" false ["a"]) (pth "" false ["a", "b"]) == -1 &&
     o (pth "" false ["a", "z"]) (pth "" false ["b"]) == -1 &&
     compare (print (pth "" false ["a", "z"])) (print (pth "" false ["b"])) == .lt &&
     o (pth "" true ["z"]) (pth "" false ["a"]) == -1 &&
     o (pth "" false []) (pth "" true []) == 1 &&
     o (pth "C:" true ["a"]) (pth "" true ["z"]) == 1 &&
     o (pth "C:" true ["a"]) (pth "D:" true ["a"]) == -1 &&
     o (Pathon.parse "a/b") (pth "" false ["a", "b"]) == 0 &&
     o (pth "" false ["a"]) (.str "a") == 1 && o (pth "" false ["b"]) (.int 5) == 1 &&
     o (pth "" false ["a"]) (.typeLit TPathon) == 1 &&
     (orderedCompare (pth "" false ["a"]) (pth "" false ["b"]) matches .ok (-1)) &&
     (orderedCompare (pth "" false ["a"]) (.str "a") matches .error _)) = true := by
  native_decide

/-! ## Equality and the unifier -/

/-- A BARE KERNEL GIVES A PATH NO EQUALITY: it is equal to nothing,
    itself included, under `eq` and under `deq` — its family's equality
    is the base layer's. Tagged with a newtype it is compared by the
    newtype's own equality, which reads a path's CONTENT — not its
    print, as NUR506 has it for the other payloads: two paths that print
    alike are not equal where one has a drive, and a path is not equal
    to a string of its print. So an enumeration of paths is sorted and
    loses its repeats (NUR508), and one of tagged paths is kept as
    written. -/
theorem a_bare_kernel_gives_a_path_no_equality :
    (let p := pth "" false ["a"]
     let pTag (v : Value) : Value := .tagged (mintedPath TPathon "P2" 1) v
     (exactEqual p p == some false) && !deq p p &&
     (exactEqual p (.str "a") == some false) &&
     (exactEqual (pTag p) (pTag p) == some true) &&
     (exactEqual (pTag (Pathon.parse "C:x")) (pTag (pth "" false ["C:x"])) == some false) &&
     print (Pathon.parse "C:x") == print (pth "" false ["C:x"]) &&
     (exactEqual (pTag (Pathon.parse "a/b")) (pTag (pth "" false ["a", "b"])) == some true) &&
     (let sTag (v : Value) : Value := .tagged (mintedPath "Scalar" "Sc" 2) v
      exactEqual (sTag p) (sTag (.str "a")) == some false) &&
     !deq (pTag (Pathon.parse "C:x")) (pTag (pth "" false ["C:x"])) &&
     !equalToItself p && equalToItself (pTag p) &&
     out [w "enumq", .list [mk (.str "b"), mk (.str "a")] true] == "a tor b" &&
     out [w "enumq", .list [mk (.str "a"), mk (.str "a")] true] == "a") = true := by
  native_decide

/-- TO THE UNIFIER A PATH IS ITS CONTENT: two of the same volume,
    rooting and segments meet — made of a string or of a list, written
    with either slash, rooted by the option or by a leading `/` — and
    the drive's case and the rooting are content. A path is no string:
    `Pathon` and `Scalar` take it, `String` does not; and its complement
    refuses it. -/
theorem to_the_unifier_a_path_is_its_content :
    (let ab := pth "" false ["a", "b"]
     (unify ab (Pathon.parse "a/b") == some ab) &&
     (unify (Pathon.parse "C:\\x") (Pathon.parse "C:/x") == some (pth "C:" true ["x"])) &&
     (unify (Pathon.parse "C:\\x") (Pathon.parse "c:\\x") == none) &&
     (unify ab (Pathon.parse "/a/b") == none) &&
     (unify ab (.str "a/b") == none) &&
     (unify (.typeLit TPathon) ab == some ab) &&
     (unify ab (.typeLit "Scalar") == some ab) &&
     (unify ab (.typeLit TString) == none) &&
     (unify (.negation (.typeLit TPathon)) ab == none) &&
     (unify (.negation (.typeLit TString)) ab == some ab) &&
     out [w "meetq", mk (.str "a/b"), mk (l [.str "a", .str "b"])] == "a/b" &&
     out [w "meetq", mkAbs (.str "a/b"), mk (.str "/a/b")] == "/a/b") = true := by
  native_decide

/-- A PATH IS A LITERAL TYPE BODY, AND NO DECLARATION: as a type's body
    it is the singleton of that path — the path a member, another not,
    the string not; written as a parameter's type it constrains nothing
    (NUR493's tail). And it is TRUE where its print is neither empty nor `false`. -/
theorem a_path_as_a_body_a_declaration_and_a_condition :
    (TypeInstall.isLiteralBody (pth "" false ["a"]) &&
     (match FnSpec.resolveSigType {} (pth "" false ["a"]) with
      | .ok (t, none) => t == TAny
      | _ => false) &&
     (let typeqPa : List Value :=
        [.endMark, w "typeq", w "Pa", mk (.str "a"), .endMark]
      out (typeqPa ++ [w "meetq", w "Pa", mk (.str "a")]) == "a" &&
      out (typeqPa ++ [w "meetq", w "Pa", mk (.str "b")]) == "ERROR:fixture_no_meet" &&
      out (typeqPa ++ [w "meetq", w "Pa", .str "a"]) == "ERROR:fixture_no_meet") &&
     !truthOf (pth "" false []) && truthOf (pth "" true []) && truthOf (pth "" false ["a"]) &&
     -- tested by its print as any value that is no string: `false` is false
     !truthOf (pth "" false ["false"]) && truthOf (pth "" true ["false"]) && truthOf (pth "" false ["False"])) = true := by
  native_decide

end Boru.Core.PathonThm
