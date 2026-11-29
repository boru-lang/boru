/-
  Boru.Core.Error — the error the kernel raises.

  It stands below the engine so that a mechanism the step loop calls —
  a macro's expansion — can raise one without standing above the loop.
-/

namespace Boru.Core

/-- An error the kernel raises: a taxonomy code and a human detail. -/
structure BoruError where
  code : String
  detail : String := ""
  deriving Repr, BEq

end Boru.Core
