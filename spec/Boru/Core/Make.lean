/-
  Boru.Core.Make — `make` (core/go/core_make.go `MakeHandler`).

  `make T v` builds a value of the type `T` from the source `v`.

    * Over a RECORD TYPE it builds an INSTANCE — a plain map holding
      exactly the record's fields, in the record's order. The source is a
      map of the fields, a list of one-field maps, or a list of the
      values in order. A field's value is made to its field type; a field
      the source leaves out is `None` where the field type admits `None`,
      and refused otherwise; a field the record does not have is refused.
    * Over a bare type: a source already of the type is itself; any other
      is CONVERTED — to a String its text, to a number the number its
      text reads as, to a Boolean its truth, to an Atom the atom its text
      names. Over a NEWTYPE of a scalar the source is converted to the
      newtype's builtin base and handed back tagged with the newtype.
    * A name bound to a type that has content stands for the content.

  Not specified here: a class, a resource, a table and a schema as the
  target; `make Options`; a conversion to a Float; and a text that reads
  as a number only by Go's float parser's wider forms (an exponent, more
  than fifteen digits, a hexadecimal mantissa, `inf`, `nan`).
-/
import Boru.Core.FnSpec

namespace Boru.Core
namespace Make

abbrev M := Except BoruError

def fail {α : Type} (code detail : String) : M α := throw { code := code, detail := detail }
def notSpecified {α : Type} (what : String) : M α := fail "unmodelled" what

/-- A type, to `make`'s eye (core/go `isTypeLike`): a bare node, or a
    record, an options, a table or a class type met as itself. Where the
    first argument is not one and the second is, the two change places.

    As the kernel has it: a GENERIC SCHEMA met as itself — one a program
    bound under a plain name — is not on the list, so it is a target
    only where it is written first (NUR478). -/
def isTypeLike (v : Value) : Bool :=
  v.isBareTypeNode || (match v with | .record _ | .options _ | .table _ | .classType _ _ _ _ _ => true | _ => false)

/-- THE TEXT OF A VALUE (core/go `ValToString`): a string's characters, an
    atom's and a word's name, an integer's digits, `true` and `false`; a
    type's name; and for anything else the engine's own print. A value
    tagged with a newtype is read as its payload. `none`: a Float or a
    big number, whose text is not specified here. -/
def valToString (v : Value) : Option String :=
  let plain (x : Value) : Option String :=
    match x with
    | .str s => some s
    | .atom n => some n
    | .int n => some (toString n)
    | .bool b => some (if b then "true" else "false")
    | .word w => some w.name
    | .float _ | .bigInt _ | .bigDec _ => none
    | x => some (debugValue x)
  match v.unquote with
  | .tagged path x => if conforms path x.typeOf then plain x.untag else none
  | x => plain x

/-- What a text reads as, as a number. -/
inductive Num where
  | int (n : Int)
  | bad
  | unknown

/-- READ A TEXT AS AN INTEGER (core/go `MakeConvert`: `strconv.ParseInt`,
    and failing that `strconv.ParseFloat` truncated toward zero). An
    optional sign and digits is the integer; digits with a decimal point
    is its whole part. Anything that is no number at all is `bad`. -/
def parseNumber (text : String) : Num :=
  let cs := text.toList
  let (neg, body) : Bool × List Char := match cs with
    | '-' :: r => (true, r)
    | '+' :: r => (false, r)
    | r => (false, r)
  let digits := body.takeWhile Char.isDigit
  let rest := body.dropWhile Char.isDigit
  let toNat (ds : List Char) : Nat := ds.foldl (fun a c => a * 10 + (c.toNat - 48)) 0
  let signed (n : Nat) : Int := if neg then -(Int.ofNat n) else Int.ofNat n
  let validExp (r : List Char) : Bool :=
    match r with
    | e :: more =>
      (e == 'e' || e == 'E') &&
        (let ds := match more with
           | '+' :: m => m
           | '-' :: m => m
           | m => m
         !ds.isEmpty && ds.all Char.isDigit)
    | [] => false
  -- an underscore between digits is read by the float parser: not
  -- specified here
  if cs.contains '_' then .unknown
  else if !digits.isEmpty && rest.isEmpty then
    let n := signed (toNat digits)
    if -9223372036854775808 ≤ n && n ≤ 9223372036854775807 then .int n else .unknown
  else
    let lower := String.ofList (body.map Char.toLower)
    if lower == "inf" || lower == "infinity" || lower == "nan" || lower.startsWith "0x" then .unknown
    else
      match rest with
      | '.' :: frac =>
        let fd := frac.takeWhile Char.isDigit
        let tail := frac.dropWhile Char.isDigit
        if digits.isEmpty && fd.isEmpty then .bad
        else if tail.isEmpty then
          if digits.length + fd.length ≤ 15 then .int (signed (toNat digits)) else .unknown
        else if validExp tail then .unknown
        else .bad
      | r => if !digits.isEmpty && validExp r then .unknown else .bad

/-- THE TYPE `make` READS OFF A SOURCE (core/go `srcVal.Parent()`): a
    value's type — and, for a bare TYPE handed as the source, the node
    ABOVE it, which is what a bare type's parent is (NUR450, as the
    kernel has it: `make Integer Integer` converts the type's name, and
    fails). A root has none. -/
def sourceType (v : Value) : Option TypeId := v.parentType?

/-- A root has no node above it, and is of `Any` alone. -/
def sourceIs (v : Value) (t : TypeId) : Bool :=
  match sourceType v with
  | some p => conforms p t
  | none => t == TAny

/-- CONVERT A VALUE TO A TYPE (core/go `MakeConvert`). -/
def convert (src : Value) (target : TypeId) : M Value :=
  let text : M String := match valToString src with
    | some t => pure t
    | none => notSpecified "make: the text of a Float or a big number"
  if conforms target TString then do pure (.str (← text))
  else if conforms target "Scalar/Number/Float" then notSpecified "make: a conversion to a Float"
  else if conforms target "Scalar/Number" then do
    let t ← text
    match parseNumber t with
    | .int n => pure (.int n)
    | .bad => fail "type_error" ("make: cannot convert " ++ t ++ " to number")
    | .unknown => notSpecified "make: a number text outside the model"
  else if conforms target TBoolean then pure (.bool (coerceBoolean src))
  else if target == TAtom then do pure (.atom (← text))
  else fail "unsupported" ("make: unsupported target type " ++ leafOf target)

/-- A FIELD'S VALUE, MADE TO ITS FIELD TYPE (core/go `MakeFieldValueR`).

    Where the field type is a bare type that carries a rule of its own —
    a type a program defined with content — or is no bare type at all (a
    union, a literal, a typed container), the value is UNIFIED with it,
    and the meet is the field's value. Where it is a builtin, or a
    newtype: a value of the type is itself; a value that is no number is
    refused for a number field; any other is converted — and a value
    converted for a NEWTYPE field is left a plain value of the newtype's
    family, untagged (NUR451, as the kernel has it).

    `refusal` is the code a field's own refusal is reported under — a
    value that does not unify, a number field given what is no number:
    a record reports `type_error` (core/go `makeFieldError`), a table's
    row a plain error. A conversion's failure carries its own code. -/
def fieldValue (o : Oracle) (d : Defs) (val constraint : Value) (refusal : String := "type_error") : M Value :=
  let val := match val with
    | .word _ => resolveWordsDeep val
    | v => v
  let unified : M Value :=
    match unifyWithO o d.typeBody? constraint val with
    | some out => pure out
    | none => fail refusal "make: the value does not match the field's type"
  -- a builtin, or a NEWTYPE — which carries no rule of its own here: a
  -- value of another type is converted to the newtype's family, and is
  -- NOT tagged with it
  let plain (ct : TypeId) : M Value :=
    if sourceIs val ct then pure val
    else if conforms ct "Scalar/Number" && !sourceIs val "Scalar/Number" then
      fail refusal ("make: field expects " ++ leafOf ct ++ " and the value is not a number")
    else convert val ct
  match constraint with
  | .typeLit ct => plain ct
  | .newtype path => plain path
  -- a CLASS met as its bare node — what its name evaluates to, and so
  -- how a type ARGUMENT leaves it in an instantiation's field — carries
  -- no rule here either, and no conversion reaches it: an instance of
  -- the class is itself, and anything else is `unsupported`. (A field
  -- list that was not evaluated holds the class's CONTENT instead, and a
  -- value is unified with that.) A schema's node, and a type
  -- parameter's, are read the same way
  | .named path (.classType _ _ _ _ _) | .named path (.schema _ _ _ _ _ _) | .named path (.typeParam _ _ _) => plain path
  | _ => unified

/-- Set a key as an ordered map does: in place where it is there, at the
    end where it is not. -/
def setKey (acc : List (String × Value)) (k : String) (v : Value) : List (String × Value) :=
  if (acc.lookup k).isSome then acc.map (fun (k', v') => if k' == k then (k', v) else (k', v'))
  else acc ++ [(k, v)]

/-- FILL A RECORD'S FIELDS FROM NAMED VALUES: a name the record does not
    have is refused; each field, in the record's order, takes its value
    made to the field type, or `None` where it was left out and the field
    type admits `None`. -/
def fill (o : Oracle) (d : Defs) (fields provided : List (String × Value)) : M (List (String × Value)) := do
  match provided.find? (fun (k, _) => (fields.lookup k).isNone) with
  | some (k, _) => fail "make_error" ("make: unknown field " ++ k)
  | none => pure ()
  fields.mapM fun (k, c) =>
    match provided.lookup k with
    | some v => do pure (k, ← fieldValue o d v c)
    | none =>
      if (unifyO o.unarmed c (.typeLit TNone)).isSome then pure (k, .typeLit TNone)
      else fail "make_error" ("make: missing field " ++ k)

/-- MAKE A RECORD INSTANCE (core/go `MakeRecordR`): a plain map of the
    record's fields. -/
def record (o : Oracle) (d : Defs) (fields : List (String × Value)) (src : Value) : M Value := do
  -- a typed list hands over the elements it holds, as a list does; and
  -- a TABLE TYPE written out — a value at `List` — is read as the list
  -- its node says it is, with no elements (NUR461, as the kernel has
  -- it): a record of no fields is made of it
  let src := match src.unquote with
    | .typedList _ elems => Value.list elems false
    | .table _ => Value.list [] false
    | s => s
  match src with
  | .map provided _ => pure (.map (← fill o d fields provided) false)
  | .list elems _ =>
    let isMap (v : Value) : Bool := match v.unquote with | .map _ _ => true | _ => false
    let mapFamily (v : Value) : Bool := v.unquote.typeOf == TMap
    match elems with
    | first :: _ =>
      if isMap first then
        -- NAMED: a list of field maps
        if !elems.all mapFamily then fail "make_error" "make: mixed named and positional fields"
        else if !elems.all isMap then fail "make_error" "make: expected concrete map pair"
        else
          let provided := elems.foldl (fun acc e =>
            match e.unquote with
            | .map es _ => es.foldl (fun acc (k, v) => setKey acc k v) acc
            | _ => acc) []
          pure (.map (← fill o d fields provided) false)
      else positional elems
    | [] => positional elems
  | v =>
    if v.typeOf == TMap then fail "make_error" "make: expected concrete map"
    else fail "make_error" "make: record values must be a list or map"
where
  positional (elems : List Value) : M Value :=
    if elems.length != fields.length then
      fail "make_error" "make: the number of values is not the number of fields"
    else do
      let made ← (fields.zip elems).mapM fun ((k, c), v) => do pure (k, ← fieldValue o d v c)
      pure (.map made false)

/-- MAKE A TABLE (core/go `MakeTableR`): a plain list of rows, each a
    plain map of exactly the table's fields, in the fields' order.

    The source is a list of ROWS, and a row is a list: the field values
    in order — as many as there are fields — or field maps, which are
    merged. A typed list is read as the list of the elements it holds,
    as the source and as a row. Each value is made to its field as a record's is. A row that
    is no list, a row of the wrong length, a field left out and a field
    the table does not have are refused — and, unlike a record, a named
    row fills nothing in: a field left out is refused even where its
    type admits `None`. -/
def table (o : Oracle) (d : Defs) (fields : List (String × Value)) (src : Value) : M Value := do
  let rows ← match src.unquote with
    | .list rows _ => pure rows
    -- a typed list hands over the elements it holds
    | .typedList _ rows => pure rows
    -- a TABLE TYPE handed as the source is read as the list its node
    -- says it is, and it holds no rows: the empty table (NUR461, as the
    -- kernel has it)
    | .table _ => pure []
    | _ => fail "make_error" "make: table values must be a list of row lists"
  let isMap (v : Value) : Bool := match v.unquote with | .map _ _ => true | _ => false
  let mapFamily (v : Value) : Bool := v.unquote.typeOf == TMap
  let made ← rows.mapM fun row =>
    -- a row that is a typed list hands over its elements too
    let row := match row.unquote with
      | .typedList _ elems => Value.list elems false
      | r => r
    match row with
    | .list elems _ =>
      if (elems.head?.map isMap).getD false then
        -- NAMED: a row of field maps
        if !elems.all mapFamily then fail "make_error" "make: table row: mixed named and positional fields"
        else if !elems.all isMap then fail "make_error" "make: table row: expected concrete map pair"
        else do
          let provided := elems.foldl (fun acc e =>
            match e.unquote with
            | .map es _ => es.foldl (fun acc (k, v) => setKey acc k v) acc
            | _ => acc) []
          let row ← fields.mapM fun (k, c) =>
            match provided.lookup k with
            | some v => do pure (k, ← fieldValue o d v c "make_error")
            | none => fail "make_error" ("make: table row: missing field " ++ k)
          match provided.find? (fun (k, _) => (fields.lookup k).isNone) with
          | some (k, _) => fail "make_error" ("make: table row: unknown field " ++ k)
          | none => pure (Value.map row false)
      else if elems.length != fields.length then
        fail "make_error" "make: table row: the number of values is not the number of fields"
      else do
        let row ← (fields.zip elems).mapM fun ((k, c), v) => do pure (k, ← fieldValue o d v c "make_error")
        pure (Value.map row false)
    | _ => fail "make_error" "make: table row must be a list"
  pure (.list made false)

/-- A CLASS FIELD'S VALUE (core/go `MakeClassFieldValue`).

    A field that is a DEFAULT — a value that is no type — takes a value
    of the default's own type, and that type's own rule decides: a
    default tagged with a declared predicate puts the value to the
    predicate, a newtype is nominal, and any other type is asked by the
    lattice. A field that is a class takes an instance
    of that class, or of a class under it. Any other field — a bare type,
    a union, a typed container — is UNIFIED with the value, and the meet
    is the field's value: nothing is converted. -/
def classFieldValue (o : Oracle) (d : Defs) (val constraint : Value) : M Value :=
  let val := match val with
    | .word _ => resolveWordsDeep val
    | v => v
  let constraint := match constraint with
    | .named _ (.classType p i n s f) => Value.classType p i n s f
    | c => c
  if constraint.isConcrete && !TypeInstall.isTypeBody constraint then
    -- the membership question is the default's TYPE's own (core/go
    -- `val.Is(constraint.Parent())`): a default tagged with a declared
    -- predicate puts a value to the predicate; any other type is asked
    -- by the lattice
    let t := constraint.typeOf
    let member := match (if val.isConcrete then o.typeAt t else none) with
      | some node => (askNode o node val).isSome
      | none => val.parentType?.any (conforms · t)
    if member then pure val
    else fail "type_error" "make: the value is not of the default's type"
  else
    match constraint with
    | .classType p _ _ _ _ =>
      (match val with
       | .obj vp _ _ _ _ => if conforms vp p then pure val else fail "type_error" "make: not an instance of the field's class"
       | _ => fail "type_error" "make: not an instance of the field's class")
    | _ =>
      match unifyWithO o d.typeBody? constraint val with
      | some out => pure out
      | none => fail "type_error" "make: the value does not match the field's type"

/-- MAKE AN INSTANCE OF A CLASS (core/go `makeClassInstance`): from a map
    of field values. A field the class does not have is refused; each of
    the class's fields — the parent's first — takes its value made to the
    field, or, left out, the field's DEFAULT: whatever the field is,
    where it is anything but a bare type. The instance has an identity of
    its own. -/
def classInstance (o : Oracle) (d : Defs) (path : TypeId) (cls : Nat) (name : String)
    (fields : List (String × Value)) (src : Value) : M (Value × Defs) := do
  match src.unquote with
  | .map provided _ =>
    match provided.find? (fun (k, _) => (fields.lookup k).isNone) with
    | some (k, _) => fail "make_error" ("make: unknown field " ++ k)
    | none => pure ()
    let made ← fields.mapM fun (k, c) =>
      match provided.lookup k with
      | none => if c.isConcrete then pure (k, c) else fail "make_error" ("make: missing field " ++ k)
      | some v => do pure (k, ← classFieldValue o d v c)
    let (ident, d) := d.freshIdent
    pure (.obj path name cls ident made, d)
  | _ => fail "make_error" "make: object values must be a map"

/-- `make` (core/go `MakeHandler`). It hands back the bindings too: an
    instance takes a fresh identity. -/
def make (o : Oracle) (d : Defs) (a b : Value) : M (Value × Defs) :=
  let only (m : M Value) : M (Value × Defs) := do pure (← m, d)
  -- (a pair is a map to `make`, wherever in its operands it stands)
  let a := a.unquote.plainPairs
  let b := b.unquote.plainPairs
  let (target, src) := if !isTypeLike a && isTypeLike b then (b, a) else (a, b)
  -- a name bound to a type that has content stands for the content
  let target := match target with
    | .named _ body => body
    | t => t
  match target with
  | .record fields => only (record o d fields src)
  -- a GENERIC SCHEMA as the target infers its arguments from the source,
  -- and is instantiated first: `Generic.make`, which hands this the
  -- instantiation
  | .schema _ _ _ _ _ _ => only (notSpecified "make: a generic schema as the target")
  | .table fields => only (table o d fields src)
  | .classType path cls name _ fields => classInstance o d path cls name fields src
  | .typeLit t => only <|
    if t == "Ideal/Options" then
      -- `make Options {...}` BUILDS an options type: each field's type
      -- resolved by the rule a record's is
      match src with
      | .map entries _ => do
        let fields ← entries.mapM fun (k, v) =>
          match FnSpec.resolveFieldType d v with
          | .ok t => pure (k, t)
          | .error _ => notSpecified "make: an options field outside the model"
        pure (.options fields)
      | _ => fail "make_error" "make: Options requires a concrete map"
    else if t == "Ideal/Record" || t == "Ideal/Table" then
      fail "make_error" "make: expected a constructed type of the kind"
    else if sourceIs src t then pure src
    else convert src t
  | .newtype path => only <|
    if sourceIs src path then pure src
    else
      let base := (path.splitOn mintSep).headD path
      if conforms base "Scalar" then do
        let conv ← if sourceIs src base then pure src else convert src base
        match conv.untag with
        | .int _ | .str _ | .bool _ => pure (.tagged path conv.untag)
        | _ => notSpecified "make: an Integer, a String or a Boolean is tagged here"
      else convert src path
  | _ => fail "make_error" "make: first argument must be a type literal or record type"

end Make
end Boru.Core
