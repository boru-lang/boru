/-
  Boru.Core.Sugar — sugar markers, and the words they lower to.

  Mirrors core/go/sugar.go (`SugarInfo`, `BindSugarWord`, `SugarWord`,
  `SugarExpansion`).

  Some syntax has no word of its own: `=>`, `Name<Args>`, `X/t`, a
  modifier written on a group, a minilang literal. The parser invents no
  name for it — it leaves a MARKER, a structural token that says which
  syntax stood there — and the kernel replaces the marker by a word when
  it is reached. WHICH word is not the kernel's to say: the host binds
  each ROLE to a word of its own, and a role nobody bound is refused
  (`sugar_unbound`). A bare kernel binds none.

  What a marker lowers to:

  - `usurp`, `stack-args`, `forward-args`, `lambda`, `gen-default`:
    the role's word.
  - `force-arity`: the role's word, then the arity.
  - `mini`: the role's word, then the literal's kind as a WORD, then its
    source as a string.
  - `type-bound`: ONE paren expression, `( Type <gen-apply> items… )`.
  - `angle`: one of two forms, and the place decides which. Where a word
    is waiting to capture a NAME, the generic's HEAD: the receiver, the
    `gen-head` word, the parameter list — `Name gen [params]`. Anywhere
    else its USE: one paren expression, `( Name <gen-apply> [args] )`,
    the arguments in a list that is evaluated. A marker whose items are
    no parameter list carries the reason instead, and it is an error
    only where the head form is the one chosen.

  `gen-head` and `gen-apply` are roles only: a marker OF that kind is an
  unknown kind, as any other name is.
-/
import Boru.Core.Match
import Boru.Core.Error

namespace Boru.Core
namespace Sugar

/-! ## The role table

The registry's, and the host's to fill. It rides in the binding table
under names no program can write, as the registry's counters do. -/

def roleKey (kind : String) : String := " sugar " ++ kind

/-- BIND A ROLE to a word (core/go `Registry.BindSugarWord`): the latest
    binding stands. -/
def bind (d : Defs) (kind word : String) : Defs :=
  (roleKey kind, [.word { name := word }]) :: d.filter (fun (k, _) => k != roleKey kind)

/-- The word a role is bound to (core/go `Registry.SugarWord`). -/
def roleWord? (d : Defs) (kind : String) : Option Value :=
  (d.stack (roleKey kind)).head?

/-- A ROLE NOBODY BOUND is refused (core/go `sugarBoundWord`). -/
def role (d : Defs) (kind : String) : Except BoruError Value :=
  match roleWord? d kind with
  | some w => pure w
  | none => throw { code := "sugar_unbound", detail := "no word bound for sugar role " ++ kind }

/-- THE LOWERING (core/go `SugarExpansion`): the tokens that take a
    marker's place. `headForm` is asked of a generic's marker only. -/
def expansion (d : Defs) (headForm : Bool) : Value → Except BoruError (List Value)
  | .sugar kind n name src head headErr items =>
    if kind == "usurp" || kind == "stack-args" || kind == "forward-args" || kind == "lambda"
        || kind == "gen-default" then do
      pure [← role d kind]
    else if kind == "force-arity" then do
      pure [← role d kind, .int n]
    else if kind == "mini" then do
      pure [← role d kind, .word { name := name }, .str src]
    else if kind == "type-bound" then do
      let apply ← role d "gen-apply"
      pure [.parenExpr (.typeLit TType :: apply :: items)]
    else if kind == "angle" then
      if headForm then
        match head with
        | some params => do
          let gen ← role d "gen-head"
          pure [.word { name := name }, gen, params]
        | none => throw { code := "syntax_error", detail := headErr }
      else do
        let apply ← role d "gen-apply"
        pure [.parenExpr [.word { name := name }, apply, .list items true]]
    else throw { code := "sugar_unbound", detail := "unknown sugar kind " ++ kind }
  | _ => throw { code := "sugar_unbound", detail := "not a sugar marker" }

end Sugar
end Boru.Core
