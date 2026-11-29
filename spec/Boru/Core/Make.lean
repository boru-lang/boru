/-
  Boru.Core.Make — `make` (core/go/core_make.go `MakeHandler`).

  `make T v` builds a value of the type `T` from the source `v`. (The
  shipped word is SIX handlers under one name; this is the general one,
  and what the others add — the Node targets, the forms with an options
  map — is in `Generic.lean`, "`make`, as the word has it".)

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
    * Over a RESOURCE TYPE — `Resource`, `Entity`: the flat object types
      a registry is given, whose schema is bound under a hidden key —
      it builds an INSTANCE as it does of a class: from a map, every
      field made to its type, an identity of its own.

  A text is read as a number the way Go's `strconv` reads one
  (`Number.lean` `F64.parseGo`): to a Float, the nearest one; to an
  Integer, the digits — or, where the text is no plain integer, the
  whole part of the Float it reads as.

  Not specified here: a schema as the target (`Generic.make`); the text of
  a big number; and a text that reads as a Float with no whole part
  within sixty-four bits, whose Integer is the processor's (NUR452).
-/
import Boru.Core.FnSpec
import Boru.Core.Flex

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

/-- THE TEXT OF A VALUE (core/go `ValToString`), as `make` reads it: the
    engine's own (`Boru.Core.valToString`) — a string's characters, an
    atom's and a word's name, an integer's digits, a Float as it is
    written in source, `true` and `false`; a type's name; and for
    anything else the engine's print. `none`: a big number, which a
    program of the corpus cannot write. -/
def valToString (v : Value) : Option String :=
  match v.unquote.untag with
  | .bigInt _ | .bigDec _ => none
  | _ => some (Boru.Core.valToString v.unquote)

/-- MAKE A PATH (core/go `MakePathon`), of a source and the `abs`
    option. A STRING — a string, or a value tagged with a newtype of
    `String` — is read as a path string (`Pathon.parse`), and `abs` roots
    it. A value of the LIST family — a list, a flexible list, a typed
    list, a table type — is a list of segments, each written as text and
    split on `/` (no drive is read here), and its first, where it begins
    with `/`, roots the path; a list-family value with no elements to read
    is the empty path. A value at `String` with no text to read — a
    bounded string type — is the empty path too. Anything else is
    refused. -/
def pathon (src : Value) (abs : Bool) : M Value :=
  let root (p : Value) : Value := match p with
    | .pathon v _ ps => if abs then .pathon v true ps else p
    | p => p
  let ofList (elems : List Value) : M Value := do
    let texts ← elems.mapM fun e =>
      match valToString e with
      | some t => pure t
      | none => notSpecified "make: a big number as a path segment"
    let rooted := abs || (texts.head?.map (·.startsWith "/")).getD false
    pure (.pathon "" rooted (texts.flatMap (Pathon.fields (· == '/'))))
  match src.unquote with
  | .str s => pure (root (Pathon.parse s))
  | .tagged p (.str s) => if conforms p TString then pure (root (Pathon.parse s)) else bad
  | .bounded base _ _ _ _ => if conforms base TString then pure (root (Pathon.parse "")) else bad
  | .list es _ | .typedList _ es | .flex _ (.list es _) => ofList es
  | .table _ => ofList []
  | .tagged p (.list es _) => if conforms p TList then ofList es else bad
  | _ => bad
where
  bad : M Value := fail "type_error" "make: Pathon source must be a list or string"

/-- The `abs` option, as `make` reads it for a Pathon: a Boolean that is
    `true` — a word is not resolved (where `base` resolves one). -/
def absOption (entries : List (String × Value)) : Bool :=
  match entries.lookup "abs" with
  | some (.bool b) => b
  | some (.tagged p (.bool b)) => conforms p TBoolean && b
  | _ => false

/-- What a text reads as, as a whole number. -/
inductive Num where
  | int (n : Int)
  | bad
  | unknown

/-- READ A TEXT AS AN INTEGER (core/go `MakeConvert`: `strconv.ParseInt`,
    and failing that `strconv.ParseFloat`, the Float cut toward zero).

    An optional sign and digits, within sixty-four bits, is the integer.
    Any other text is read as a FLOAT is — a point, an exponent, an
    underscore between digits, a hexadecimal mantissa — and the Float's
    whole part is the integer: `'1.99'` is `1`, `'1e3'` is `1000`. A text
    that is no number at all is `bad`.

    `unknown`: a Float with no whole part within sixty-four bits — a
    number too large, an infinity, a NaN. The kernel hands back what the
    processor's conversion leaves, which Go does not define (NUR452). -/
def parseNumber (text : String) : Num :=
  let cs := text.toList
  let (neg, body) : Bool × List Char := match cs with
    | '-' :: r => (true, r)
    | '+' :: r => (false, r)
    | r => (false, r)
  let inRange (n : Int) : Bool := -9223372036854775808 ≤ n && n ≤ 9223372036854775807
  let whole : Option Int :=
    if body.isEmpty || !body.all Char.isDigit then none
    else
      let n := body.foldl (fun a c => a * 10 + (c.toNat - 48)) 0
      let n : Int := if neg then -(Int.ofNat n) else Int.ofNat n
      if inRange n then some n else none
  match whole with
  | some n => .int n
  | none =>
    match F64.parseGo text with
    | none => .bad
    | some f =>
      match f.truncate? with
      | some n => if inRange n then .int n else .unknown
      | none => .unknown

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
    | none => notSpecified "make: the text of a big number"
  if conforms target TString then do pure (.str (← text))
  else if conforms target TFloat then do
    let t ← text
    match F64.parseGo t with
    | some f => pure (.float f)
    | none => fail "type_error" ("make: cannot convert " ++ t ++ " to float")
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

/-- THE BASE VALUE OF A FIELD'S TYPE (core/go `BaseValueForConstraint`):
    what a field left out is given under `make`'s `base` option. A bare
    type is its base value (core/go `BaseValue`: zero, the empty string,
    `false`, the empty list and map, `None`, the atom of no name) — a
    newtype its base's, untagged; a union is the base value of its
    first alternative that is a type, and `None` where it has none. A
    type with no base value — `Any`, `Scalar`, a class — and a field
    that is no bare type and no union, are refused. -/
def baseForField (c : Value) : M Value :=
  let ofType (t : TypeId) : M Value :=
    match FnSpec.baseValue t with
    | some v => pure v
    | none => fail "type_error" ("make: no base value for " ++ leafOf t)
  match c with
  | .disjunct alts | .enumOf alts =>
    match alts.find? (·.isTypeLiteral) with
    | some alt => ofType alt.typeOf
    | none => pure (.typeLit TNone)
  | c =>
    if c.isBareTypeNode then ofType c.typeOf
    else fail "type_error" "make: no base value for the field's type"

/-- FILL A RECORD'S FIELDS FROM NAMED VALUES: a name the record does not
    have is refused; each field, in the record's order, takes its value
    made to the field type, or `None` where it was left out and the field
    type admits `None`. -/
def fill (o : Oracle) (d : Defs) (fields provided : List (String × Value)) (useBase : Bool := false) :
    M (List (String × Value)) := do
  match provided.find? (fun (k, _) => (fields.lookup k).isNone) with
  | some (k, _) => fail "make_error" ("make: unknown field " ++ k)
  | none => pure ()
  fields.mapM fun (k, c) =>
    match provided.lookup k with
    | some v => do pure (k, ← fieldValue o d v c)
    | none =>
      -- under the `base` option a field left out is its type's BASE VALUE
      if useBase then do pure (k, ← baseForField c)
      else if (unifyO o.unarmed c (.typeLit TNone)).isSome then pure (k, .typeLit TNone)
      else fail "make_error" ("make: missing field " ++ k)

/-- MAKE A RECORD INSTANCE (core/go `MakeRecordR`): a plain map of the
    record's fields. -/
def record (o : Oracle) (d : Defs) (fields : List (String × Value)) (src : Value) (useBase : Bool := false) :
    M Value := do
  -- a typed list hands over the elements it holds, as a list does; and
  -- a TABLE TYPE written out — a value at `List` — is read as the list
  -- its node says it is, with no elements (NUR461, as the kernel has
  -- it): a record of no fields is made of it
  let src := match src.unquote with
    | .typedList _ elems => Value.list elems false
    | .table _ => Value.list [] false
    -- a FLEXIBLE container is read as the container of its family,
    -- here and wherever `make` reads a source: what is made is plain
    | .flex _ inner => inner
    | s => s
  match src with
  | .map provided _ => pure (.map (← fill o d fields provided useBase) false)
  | .list elems _ =>
    let isMap (v : Value) : Bool := match v.unquote.unflex with | .map _ _ => true | _ => false
    let mapFamily (v : Value) : Bool := nodeFamily v.unquote.typeOf == TMap
    match elems with
    | first :: _ =>
      if isMap first then
        -- NAMED: a list of field maps
        if !elems.all mapFamily then fail "make_error" "make: mixed named and positional fields"
        else if !elems.all isMap then fail "make_error" "make: expected concrete map pair"
        else
          let provided := elems.foldl (fun acc e =>
            match e.unquote.unflex with
            | .map es _ => es.foldl (fun acc (k, v) => setKey acc k v) acc
            | _ => acc) []
          pure (.map (← fill o d fields provided useBase) false)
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
    | .flex _ (.list rows _) => pure rows
    -- a TABLE TYPE handed as the source is read as the list its node
    -- says it is, and it holds no rows: the empty table (NUR461, as the
    -- kernel has it)
    | .table _ => pure []
    | _ => fail "make_error" "make: table values must be a list of row lists"
  let isMap (v : Value) : Bool := match v.unquote.unflex with | .map _ _ => true | _ => false
  let mapFamily (v : Value) : Bool := nodeFamily v.unquote.typeOf == TMap
  let made ← rows.mapM fun row =>
    -- a row that is a typed list hands over its elements too
    let row := match row.unquote with
      | .typedList _ elems => Value.list elems false
      | .flex _ inner => inner
      | r => r
    match row with
    | .list elems _ =>
      if (elems.head?.map isMap).getD false then
        -- NAMED: a row of field maps
        if !elems.all mapFamily then fail "make_error" "make: table row: mixed named and positional fields"
        else if !elems.all isMap then fail "make_error" "make: table row: expected concrete map pair"
        else do
          let provided := elems.foldl (fun acc e =>
            match e.unquote.unflex with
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
  match src.unquote.unflex with
  | .map provided _ =>
    match provided.find? (fun (k, _) => (fields.lookup k).isNone) with
    | some (k, _) => fail "make_error" ("make: unknown field " ++ k)
    | none => pure ()
    -- (a default that is mutable — a flexible container, an instance —
    -- is handed out FRESH: every instance has its own)
    let (made, d) ← fields.foldlM (fun ((acc, d) : List (String × Value) × Defs) (k, c) =>
      match provided.lookup k with
      | none =>
        if c.isConcrete then
          let (c, d) := Flex.freshen d c
          pure (acc ++ [(k, c)], d)
        else fail "make_error" ("make: missing field " ++ k)
      | some v => do pure (acc ++ [(k, ← classFieldValue o d v c)], d)) ([], d)
    let (ident, d) := d.freshIdent
    pure (.obj path name cls ident made, d)
  | _ => fail "make_error" "make: object values must be a map"

/-- THE HIDDEN KEY A RESOURCE TYPE'S SCHEMA IS BOUND UNDER (core/go
    `ResourceDefKey`). The schema must not be bound under the name a
    program writes: the bare name evaluates to the TYPE, and a visible
    binding would shadow it with the schema. -/
def resourceKey (name : String) : String := "__resource:" ++ name

/-- THE SCHEMA INSTALLED FOR A RESOURCE TYPE'S NODE (core/go
    `ResolveTypeLiteralDef`, its last arm): the bare node carries no
    content, so the schema is recovered from the bindings by the node's
    NAME, under the hidden key. A resource type is a FLAT type as a
    class is — all its fields, the parent's first — and is held as one
    (`Value.classType`). -/
def resourceType? (d : Defs) (t : TypeId) : Option Value :=
  match d.top? (resourceKey (leafOf t)) with
  | some (.classType p i n s f) => some (.classType p i n s f)
  | _ => none

/-- A RESOURCE TYPE'S SCHEMA is held as a class's content is — and is
    told from one by its node, which is `Resource` or under it. -/
def isResourceSchema : Value → Bool
  | .classType path _ _ _ _ => conforms path "Ideal/Resource"
  | _ => false

/-- WHAT A TARGET STANDS FOR (core/go `ResolveTypeLiteralDef`): a name
    bound to a type that has content is the content, and the node of a
    resource type is the schema installed for it. Anything else is
    itself. -/
def resolveTarget (d : Defs) (v : Value) : Value :=
  match v with
  | .named _ body => body
  | .typeLit t => (resourceType? d t).getD v
  | v => v

/-- `make` (core/go `MakeHandler`). It hands back the bindings too: an
    instance takes a fresh identity. -/
def make (o : Oracle) (d : Defs) (a b : Value) : M (Value × Defs) :=
  let only (m : M Value) : M (Value × Defs) := do pure (← m, d)
  -- (a pair is a map to `make`, wherever in its operands it stands)
  let a := a.unquote.plainPairs
  let b := b.unquote.plainPairs
  let (target, src) := if !isTypeLike a && isTypeLike b then (b, a) else (a, b)
  -- a name bound to a type that has content stands for the content; and
  -- the node of a RESOURCE TYPE stands for the schema installed for it,
  -- which is asked before anything else — so an instance handed as the
  -- source is no "value of the type already": a resource is made of a map
  let target := match target with
    | .named _ body => body
    | .typeLit t => (resourceType? d t).getD target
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
        | .int _ | .float _ | .str _ | .bool _ | .atom _ | .pathon _ _ _ => pure (.tagged path conv.untag)
        | _ => notSpecified "make: a scalar the corpus can write is tagged here"
      else convert src path
  | _ => fail "make_error" "make: first argument must be a type literal or record type"

end Make
end Boru.Core
