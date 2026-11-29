/-
  Boru.Core.Pathon — a path, as the kernel holds one (core/go
  `PathonInfo`, `parsePathonString`, `MakePathon`, `comparePathons`).

  A Pathon is a VOLUME — a Windows drive, `C:`, or none — whether the path
  is ROOTED, and its SEGMENTS. Its identity, its payload, its parse, its
  print, its content equality and its order are the kernel's; the rest of
  the Micron family's content — the validators, the literal grammar, the
  family's own behaviour — is the base layer's, and a bare kernel has
  none of it. So in a bare kernel a Pathon is made only by `make` WITH AN
  OPTIONS MAP (the two-operand form is the family's), and it has no
  equality of its own (`Equal.lean`).
-/
import Boru.Core.Value

namespace Boru.Core
namespace Pathon

/-- The PRINT (core/go `PathonInfo.String`). A driveless path is written
    POSIX-style, its segments joined by `/` and a leading `/` where it is
    rooted. A drive path is written the Windows way: the drive, a `\`
    where it is rooted, and its segments joined by `\` — `C:\a\b`, or
    `C:a\b` where it is drive-relative. -/
def render (volume : String) (abs : Bool) (parts : List String) : String :=
  if volume != "" then
    let body := "\\".intercalate parts
    if abs then (if body == "" then volume ++ "\\" else volume ++ "\\" ++ body)
    else volume ++ body
  else
    let joined := "/".intercalate parts
    if abs then "/" ++ joined else joined

/-- Split on the characters `sep` takes, dropping the empty segments
    (Go `strings.FieldsFunc`). -/
def fields (sep : Char → Bool) (s : String) : List String :=
  let (acc, cur) := s.toList.foldl (fun ((acc, cur) : List String × List Char) c =>
    if sep c then (if cur.isEmpty then (acc, []) else (acc ++ [String.mk cur], []))
    else (acc, cur ++ [c])) ([], [])
  if cur.isEmpty then acc else acc ++ [String.mk cur]

/-- READ A PATH STRING (core/go `parsePathonString`). A string that
    begins with a DRIVE — an ASCII letter and a colon — is a Windows
    path: the drive is the volume, either slash separates segments, and
    it is rooted where a separator follows the colon. Any other string is
    POSIX: only `/` separates — `\\` is an ordinary character — and it is
    rooted where it begins with `/`. Empty segments are dropped. -/
def parse (s : String) : Value :=
  match s.toList with
  | c :: ':' :: rest =>
    if c.isAlpha && c.toNat < 128 then
      .pathon (String.mk [c, ':']) (match rest with | r :: _ => r == '/' || r == '\\' | [] => false)
        (fields (fun x => x == '/' || x == '\\') (String.mk rest))
    else .pathon "" (s.startsWith "/") (fields (· == '/') s)
  | _ => .pathon "" (s.startsWith "/") (fields (· == '/') s)

/-- The volume, the rooting and the segments of a Pathon. -/
def parts? : Value → Option (String × Bool × List String)
  | .pathon v a ps => some (v, a, ps)
  | _ => none

/-- THE NATURAL ORDER OF TWO PATHS (core/go `comparePathons`, NUR012):
    the volume first — a driveless path before a drive one; then a
    rooted path before a relative one; then segment by segment, each as
    text; and a path before the paths under it — so a directory sorts
    just before what it holds, as a walk of a file system prints it. -/
def order (a b : String × Bool × List String) : Ordering :=
  let (va, aa, pa) := a
  let (vb, ab, pb) := b
  match compare va vb with
  | .eq =>
    if aa && !ab then .lt
    else if !aa && ab then .gt
    else
      let rec go : List String → List String → Ordering
        | [], [] => .eq
        | [], _ => .lt
        | _, [] => .gt
        | x :: xs, y :: ys => match compare x y with
          | .eq => go xs ys
          | o => o
      go pa pb
  | o => o

end Pathon
end Boru.Core
