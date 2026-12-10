/-
  Boru.Core.Canon — the canonical source form of a value.

  `canon` is the kernel's rendering contract (core/go/canon.go
  `CanonValue`): the text a value is compared by, printed as, and — for
  data — read back from. Two rules shape every arm:

    * the form keeps the TYPE: a Float always shows a point, a BigInteger
      its `0d` marker, an atom its `/q` (or, where its name is no word,
      the conversion that makes it), a typed container its tag;
    * the form is SOURCE: a marker renders as the token that wrote it
      (`end`, `)`, `/q`), never as nothing.

  ADR-015 — canon always round-trips.
-/
import Boru.Core.Pathon

namespace Boru.Core

/-- A control character: C0, DEL or C1 (U+0080–U+009F). The parser
    refuses the C0 ones but newline, tab and return raw inside a string;
    DEL and C1 it reads, but a terminal may act on them (NUR531). -/
def isControl (c : Char) : Bool :=
  c.toNat < 0x20 || (0x7f ≤ c.toNat && c.toNat ≤ 0x9f)

/-- A control character's escape, `\u00XX` — the one that means the same
    character in a quoted string and a template alike. -/
def controlEscape (c : Char) : String :=
  let hex := "0123456789abcdef".toList
  "\\u00" ++ String.ofList [hex.getD (c.toNat / 16) '0', hex.getD (c.toNat % 16) '0']

/-- A string's source form. Single quotes by default; double quotes when
    the text holds a single quote and nothing else needing an escape;
    backslash escapes otherwise — newline, tab and return as `\n \t \r`,
    every other control character as `\u00XX`, so the form reads back and
    writes nothing a terminal acts on (NUR531). -/
def canonString (s : String) : String :=
  let cs := s.toList
  let hasSingle := cs.contains '\''
  let hasEscape := cs.any (fun c => c == '\\' || isControl c)
  if !hasSingle && !hasEscape then "'" ++ s ++ "'"
  else if !cs.contains '"' && !hasEscape then "\"" ++ s ++ "\""
  else
    let esc (c : Char) : String :=
      if c == '\\' then "\\\\"
      else if c == '\'' then "\\'"
      else if c == '\n' then "\\n"
      else if c == '\t' then "\\t"
      else if c == '\r' then "\\r"
      else if isControl c then controlEscape c
      else String.ofList [c]
    "'" ++ String.join (cs.map esc) ++ "'"

/-- A map key's source form: bare when it is letters, digits and
    `_ $ - @`; a quoted string otherwise. (Stated for ASCII: the kernel
    takes any Unicode letter or digit, `unicode.IsLetter`/`IsDigit`.) -/
def canonKey (k : String) : String :=
  if k.isEmpty then canonString k
  else if k.toList.all (fun c => c.isAlpha || c.isDigit || c == '_' || c == '$' || c == '-' || c == '@')
  then k else canonString k

/-- What a display writes for a text it shows bare — an atom's name, a
    path, an error's message, a payload with no spelling of its own
    (core/go `escapeControls`): the text as it is, its control characters
    escaped as a string escapes them — newline, tab and return as
    `\n \t \r`, any other as `\u00XX` — and nothing else, so a backslash
    stays one (NUR531). -/
def escapeControls (s : String) : String :=
  String.join (s.toList.map fun c =>
    if c == '\n' then "\\n"
    else if c == '\t' then "\\t"
    else if c == '\r' then "\\r"
    else if isControl c then controlEscape c
    else String.singleton c)

/-- Does a word start as a big number does — `0d` or `0D`, after a sign
    or none, with something after it (parser `isBigNumberLiteral`)? The
    parser reads such a word as a number, or refuses it as a malformed
    one: `0d5/q` is the number, and `0dx/q` an error. -/
def bigNumberStart (s : String) : Bool :=
  let cs := match s.toList with
    | '-' :: rest => rest
    | cs => cs
  match cs with
  | '0' :: d :: _ :: _ => d == 'd' || d == 'D'
  | _ => false

/-- Is an atom's name a word the parser reads back before `/q` — a bare
    key's characters (canonKey, and stated for ASCII as it is), and no
    big number's start (core/go `atomNameIsWord`)? -/
def atomNameIsWord (name : String) : Bool :=
  !name.isEmpty && !bigNumberStart name
    && name.toList.all (fun c => c.isAlpha || c.isDigit || c == '_' || c == '$' || c == '-' || c == '@')

/-- An atom's source form: its name and `/q` where the name is a word;
    otherwise the conversion that makes the atom from its name as a
    string, `(make Atom '…')` — the one spelling that reads back for a
    name with a space, a dot or a control character in it (core/go
    `canonAtom`, NUR531). -/
def canonAtom (name : String) : String :=
  if atomNameIsWord name then name ++ "/q" else "(make Atom " ++ canonString name ++ ")"

/-- A word's call-site modifiers, in their one written order. -/
def canonWordModifiers (w : WordInfo) : String :=
  let n := match w.argCount with | some k => toString k | none => ""
  let fs := if w.forceForward then "f" else if w.forceStack then "s" else ""
  let u := if w.forceUsurp then "u" else ""
  let v := if w.forceVal then "v" else ""
  let all := n ++ fs ++ u ++ v
  if all.isEmpty then "" else "/" ++ all

def canonWord (w : WordInfo) : String := w.name ++ canonWordModifiers w

/-- Is the node at `path` the node at `base` or under it — read off the
    path itself, which holds its ancestry. -/
def pathUnder (path base : TypeId) : Bool :=
  path == base || path.startsWith (base ++ "/") || path.startsWith (base ++ mintSep)

/-- The node whose rendering a payload has: its family's. -/
def payloadBase : Value → TypeId
  | .int _ => "Scalar/Number/Integer"
  | .bigInt _ => "Scalar/Number/BigInteger"
  | .bigDec _ => "Scalar/Number/BigDecimal"
  | .float _ => "Scalar/Number/Float"
  | .str _ => "Scalar/String"
  | .bool _ => "Scalar/Boolean"
  | .atom _ => "Scalar/Atom"
  | _ => "Any"

/-- A payload as the kernel's debug print shows it: bare. A String has
    no quotes and an atom no suffix, and a Float is as Go's `%v` writes
    one — so the Integer `1`, the Float `1.0` and the String `'1'` are
    ONE print. Stated for the scalars a program of the corpus can tag;
    what the dump shows for any other is not stated. The print escapes
    its control characters (escapeControls, at its one use). -/
def rawPayload : Value → String
  | .int n => toString n
  | .float f => f.goV
  | .str s => s
  | .bool b => if b then "true" else "false"
  | .atom name => name
  | .pathon v a ps => Pathon.render v a ps
  | _ => ""

/-- A PARAMETER'S SPEC AS GO DUMPS IT, field by field: the name, the
    bound and whether there is one, the default and whether there is
    one, where it was written — nowhere, in a row — and its node; a spec
    no `gen` has taken yet has none (`<nil>`). -/
def dumpFields (name bound : String) (hasBound : Bool) (dflt : String) (hasDefault : Bool) (node : String) : String :=
  "{" ++ name ++ " " ++ bound ++ " " ++ toString hasBound ++ " " ++ dflt ++ " " ++ toString hasDefault
    ++ " {0 0 } " ++ node ++ "}"

/-! ## A sugar marker's spellings

A sugar marker prints as the source it was written as, where it has one
(core/go `canonSugar`): `=>` the lambda, `+name'src'` a minilang literal,
`name/t` a type bound, `Name<args>` a generic. A MODIFIER marker — `/u`,
`/s`, `/f`, `/N` written on a group — has no spelling of its own: it
stands BEFORE its group in the token stream and is written AFTER it, by
the sequence that holds both. Anything else is the engine's own value
print. -/

/-- A group-modifier marker's suffix, and what it prints as with nothing
    after it (core/go `groupModifierText`). -/
def Value.groupModifier? : Value → Option (String × String)
  | .sugar "usurp" _ _ _ _ _ _ => some ("u", "sugar(usurp)")
  | .sugar "stack-args" _ _ _ _ _ _ => some ("s", "sugar(stack-args)")
  | .sugar "forward-args" _ _ _ _ _ _ => some ("f", "sugar(forward-args)")
  | .sugar "force-arity" n _ _ _ _ _ => some (toString n, "sugar(force-arity " ++ toString n ++ ")")
  | .quoted v => v.groupModifier?
  | _ => Option.none

/-- Does a name lex as a minilang literal's kind — a lowercase letter,
    then lowercase letters, digits and `-` (core/go `miniNameSpellable`). -/
def miniNameSpellable (name : String) : Bool :=
  match name.toList with
  | [] => false
  | c :: rest => c.isLower && rest.all (fun c => c.isLower || c.isDigit || c == '-')

/-- A minilang literal's source between its `'` delimiters, with the
    lexer's escapes (core/go `canonMiniSrc`): the delimiter, a space and
    a tab are escaped, and a backslash is doubled where the lexer would
    otherwise read an escape — before one of those, before a backslash,
    or at the end. -/
def canonMiniSrc : List Char → String
  | [] => ""
  | '\\' :: rest =>
    let doubled := match rest with
      | [] => true
      | c :: _ => c == '\'' || c == '\\' || c == ' ' || c == '\t'
    (if doubled then "\\\\" else "\\") ++ canonMiniSrc rest
  | c :: rest =>
    (if c == '\'' || c == ' ' || c == '\t' then "\\" ++ String.singleton c else String.singleton c)
      ++ canonMiniSrc rest

/-- A marker as the engine's own value print has it (core/go
    `Value.String`): its kind, and the arity, the literal, or the items
    its kind carries — a generic's receiver before them. -/
def sugarDebug (kind : String) (n : Int) (name src : String) (items : List String) : String :=
  if kind == "force-arity" then "sugar(force-arity " ++ toString n ++ ")"
  else if kind == "mini" then "sugar(mini " ++ name ++ " " ++ canonString src ++ ")"
  else if kind == "angle" then "sugar(angle " ++ name ++ " [" ++ " ".intercalate items ++ "])"
  else if kind == "type-bound" then "sugar(type-bound [" ++ " ".intercalate items ++ "])"
  else "sugar(" ++ kind ++ ")"

/-- A template's literal text between its backticks (core/go
    `writeTemplateLit`): a backslash, a backtick and a `$` before `{`
    are escaped, a newline, a tab and a return are written as their
    escapes, and every other control character as `\u00XX`. -/
def templateLit : List Char → String
  | [] => ""
  | '\\' :: rest => "\\\\" ++ templateLit rest
  | '`' :: rest => "\\`" ++ templateLit rest
  | '$' :: '{' :: rest => "\\$" ++ templateLit ('{' :: rest)
  | '\n' :: rest => "\\n" ++ templateLit rest
  | '\t' :: rest => "\\t" ++ templateLit rest
  | '\r' :: rest => "\\r" ++ templateLit rest
  | c :: rest => (if isControl c then controlEscape c else String.singleton c) ++ templateLit rest

/-- XML text, escaped (core/go `escapeXmlText`). -/
def xmlText (s : String) : String :=
  String.join (s.toList.map fun c =>
    if c == '&' then "&amp;" else if c == '<' then "&lt;" else if c == '>' then "&gt;" else String.singleton c)

/-- An XML attribute's text, escaped (core/go `escapeXmlAttr`). -/
def xmlAttr (s : String) : String :=
  String.join (s.toList.map fun c =>
    if c == '&' then "&amp;" else if c == '<' then "&lt;" else if c == '>' then "&gt;"
    else if c == '"' then "&quot;" else String.singleton c)

/-- Is a paren group the arrow's FOLD, `A => B` — three tokens, the
    lambda marker between (core/go `isLambdaFold`)? It is written without
    its parentheses. -/
def isLambdaFold : List Value → Bool
  | [_, .sugar "lambda" _ _ _ _ _ _, _] => true
  | _ => false

mutual

/-- The canonical source form of one value. -/
def canon : Value → String
  | .none => "none"
  | .closeParen => ")"
  | .openParen => "("
  | .frameOpen _ => "("
  | .reachOpen => "("
  | .dispatchMod val => if val then "/v" else "/q"
  | .endMark => "end"
  | .typeLit t => leafOf t
  -- a type a program defined renders as its name
  | .named path _ => leafOf path
  | .newtype path => leafOf path
  -- A TAGGED value renders as its payload — where the newtype sits under
  -- the payload's own type, whose rendering it inherits. Tagged with a
  -- newtype of a type ABOVE its own (an Integer under a newtype of
  -- Number), nothing on the way up renders it, and the kernel falls back
  -- to its debug print: the type's name around the raw payload (NUR428)
  | .tagged path v =>
    if pathUnder path (payloadBase v) then canon v
    else leafOf path ++ "({" ++ escapeControls (rawPayload v) ++ "})"
  | .typeBind node _ => canon node
  | .bigInt n => canonBigInt n
  | .bigDec d => d.canon
  | .int n => toString n
  | .float f => f.canon
  | .str s => canonString s
  | .bool b => if b then "true" else "false"
  | .atom name => canonAtom name
  -- a PATH is written as it prints, its control characters escaped
  | .pathon v a ps => escapeControls (Pathon.render v a ps)
  -- A STORE is printed by the engine's raw dump of its layer, which
  -- shows the layer's address: no print of one is stated
  | .store _ => "Store(…)"
  -- A FLEXIBLE CONTAINER is written as the conversion that makes one
  -- (core/go `CanonValue`): a plain `[...]` would read back as a plain
  -- list, and lose what it was
  -- (each element on its own: a group modifier's marker is not folded
  -- onto the element after it, as it is in a plain list's print)
  | .flex _ (.list elems _) => "(flex [" ++ " ".intercalate (canonEach elems) ++ "])"
  | .flex _ (.map entries _) => "(flex {" ++ " ".intercalate (canonEntries entries) ++ "})"
  | .flex _ inner => canon inner
  | .list elems _ => "[" ++ " ".intercalate (canonChildren none elems) ++ "]"
  | .typedList child elems =>
    "[" ++ " ".intercalate ((":" ++ canonTag child) :: canonChildren none elems) ++ "]"
  | .map entries _ => "{" ++ " ".intercalate (canonEntries entries) ++ "}"
  | .pairs entries => "{" ++ " ".intercalate (canonEntries entries) ++ "}"
  | .typedMap child entries =>
    "{" ++ " ".intercalate ((":" ++ canonTag child) :: canonEntries entries) ++ "}"
  | .word w => canonWord w
  | .parenExpr items =>
    if isLambdaFold items then " ".intercalate (canonGroup none items)
    else "(" ++ " ".intercalate (canonGroup none items) ++ ")"
  -- AN INTERPOLATED STRING is written as the template it was (core/go
  -- `canonTemplate`): between backticks, its literal text escaped, each
  -- hole `${…}` over its tokens; a hole with no tokens writes nothing
  | .interp parts => "`" ++ String.join (canonParts parts) ++ "`"
  -- AN XML ELEMENT is written as well-formed XML (core/go
  -- `formatXmlInto`): its attributes in order, their text escaped; with
  -- no children it closes itself; a text child is escaped, an element
  -- child written the same way
  | .xml tag attrs children =>
    "<" ++ tag ++ String.join (xmlAttrs attrs)
      ++ (if children.isEmpty then "/>" else ">" ++ String.join (xmlKids children) ++ "</" ++ tag ++ ">")
  -- AN INTERPOLATED XML LITERAL is written as the source it came from
  -- (core/go `canonXmlTmpl`): literal text escaped as an element's is,
  -- each hole `${…}` over its tokens
  | .xmlInterp tag attrs children _ =>
    "<" ++ tag ++ String.join (xmlTmplAttrs attrs)
      ++ (if children.isEmpty then "/>" else ">" ++ String.join (xmlTmplKids children) ++ "</" ++ tag ++ ">")
  -- A SUGAR MARKER (core/go `canonSugar`)
  | .sugar "angle" _ name _ _ _ items => name ++ "<" ++ " ".intercalate (canonTags items) ++ ">"
  | .sugar "lambda" _ _ _ _ _ _ => "=>"
  | .sugar "type-bound" _ _ _ _ _ [.list [.atom name] _] => name ++ "/t"
  | .sugar kind n name src _ _ items =>
    if kind == "mini" && miniNameSpellable name && !(src.any fun c => c == '\n' || c == '\r') then
      "+" ++ name ++ "'" ++ canonMiniSrc src.toList ++ "'"
    else sugarDebug kind n name src (debugList items)
  -- A SPLICE MARKER has no source spelling. The kernel's canon has no arm
  -- for one and falls back to the engine's own value print — a debug
  -- spelling (NUR416) — with the payload printed the same way
  | .splice payload => "word()({" ++ debugValue payload ++ "})"
  | .disjunct alts => " tor ".intercalate (canonAlts alts)
  -- an enumeration prints as the union it is, in the order it holds
  | .enumOf alts => " tor ".intercalate (canonAlts alts)
  -- a complement is `tnot` and its inner type; a compound inner is
  -- parenthesised, so `tnot (A tor B)` does not read as `(tnot A) tor B`
  -- The inner type is printed by the engine's own value print, not by
  -- canon (core/go `Value.String`'s negation arm): a word inside it reads
  -- `word(name)` and a string is not escaped — as a splice marker's
  -- payload is (NUR416)
  | .negation (.disjunct alts) => "tnot (" ++ " tor ".intercalate (debugList alts) ++ ")"
  | .negation (.enumOf alts) => "tnot (" ++ " tor ".intercalate (debugList alts) ++ ")"
  | .negation (.negation inner) => "tnot (" ++ canon (.negation inner) ++ ")"
  | .negation inner => "tnot " ++ debugValue inner
  | .fnShape sigs => "FunctionSignature({[" ++ " ".intercalate (shapeSigs sigs) ++ "]})"
  -- a record type has no source spelling either: the engine's print,
  -- its fields as the engine prints a value
  | .record fields => "record{" ++ " ".intercalate (debugEntries fields) ++ "}"
  | .options fields => "options{" ++ " ".intercalate (debugEntries fields) ++ "}"
  -- A GENERIC SCHEMA prints its name and its parameters. One no program
  -- named has no print of its own: the kernel falls back to Go's dump of
  -- the payload — the parameters field by field, the body, the kind
  -- (NUR466, as the kernel has it)
  | .schema _ _ name params body kind =>
    if name.isEmpty then
      "Type(&{ [" ++ " ".intercalate (dumpParams params)
        ++ "] " ++ debugValue body ++ " " ++ toString kind ++ " Type})"
    else "schema<" ++ name ++ ">[" ++ " ".intercalate (params.map Value.paramName) ++ "]"
  | .typeParam name _ _ => name
  -- `Type of [B]` reads as the suffix sugar `B/t`: the bound's name
  | .typesUnder bound _ => leafOf bound.typeOf ++ "/t"
  -- A DEFERRED INSTANTIATION has no print of its own: Go's dump of it —
  -- the head, then the arguments (NUR466)
  | .instRef head args => "Type({" ++ debugValue head ++ " [" ++ " ".intercalate (debugList args) ++ "]})"
  -- A PARAMETER'S SPEC has no print of its own either: Go's dump of it,
  -- the node it has not been given yet among it (NUR466)
  | .genParam n b hb d hd node =>
    "GenParam(" ++ dumpFields n (if hb then debugValue b else "") hb (if hd then debugValue d else "") hd
      (if node.isEmpty then "<nil>" else n) ++ ")"
  -- A SURFACE prints as its contract: its name, and the operations it
  -- requires. One no program named has no print of its own — the kernel
  -- falls back to Go's dump of the payload, a pointer among it (NUR464):
  -- it is written here as `Surface(&{…})`, and no row pins it
  | .surface _ _ name required =>
    if name.isEmpty then "Surface(&{…})"
    else "surface<" ++ name ++ ">{" ++ " ".intercalate (required.map fun (k, _) => canonKey k) ++ "}"
  -- A TABLE TYPE'S CANONICAL FORM IS THE EMPTY LIST (NUR461, as the
  -- kernel has it: the canon reads it as the list its node says it is,
  -- and it holds no elements). The engine's own print — `debugValue` —
  -- shows the schema
  | .table _ => "[]"
  -- a class type prints as `object<Name>{fields}`, and an instance as
  -- `Name{fields}`: the class's name, or — for a class no program named —
  -- the path of the anonymous node it was minted at, whose last part is
  -- a random identifier in the kernel and the declaration's number here
  | .classType _ ident name _ fields =>
    "object<" ++ (if name.isEmpty then "Ideal/Class/T_" ++ toString ident else name) ++ ">{"
      ++ " ".intercalate (debugEntries fields) ++ "}"
  | .obj _ name cls _ fields =>
    (if name.isEmpty then "Ideal/Class/T_" ++ toString cls else name) ++ "{"
      ++ " ".intercalate (debugEntries fields) ++ "}"
  -- a bounded scalar reads in the comparison vocabulary: its base, then
  -- each bound it has — `(Integer gt 10)`, `(Integer gte 1 lte 5)`
  | .bounded base lo li hi hInc =>
    "(" ++ leafOf base ++ canonBound (if li then "gte" else "gt") lo
      ++ canonBound (if hInc then "lte" else "lt") hi ++ ")"
  | .fn _ sigs _ _ => "fn [" ++ " ".intercalate (canonSigs sigs) ++ "]"
  | .forward info _ => "__FW(" ++ info.funcName ++ ")"
  | .defCleanup _ _ _ => "__DC"
  | .returnCheck _ _ _ => "__RC"
  | .mark _ => "__MK"
  | .move _ _ => "__MV"
  -- a quoted LIST reads back through `quote`; on anything else the
  -- quoting is invisible
  | .quoted (.list elems e) => "(quote " ++ canon (.list elems e) ++ ")"
  | .quoted (.typedList c elems) => "(quote " ++ canon (.typedList c elems) ++ ")"
  | .quoted (.table fields) => "(quote " ++ canon (.table fields) ++ ")"
  -- a reach held quoted is written as the capture that made it so
  | .quoted (.reach recv strict keys ev) => "(codequote " ++ canon (.reach recv strict keys ev) ++ ")"
  | .quoted v => canon v
  -- the reach tag is spent where the value is stepped, and never printed
  | .reached v => canon v
  -- A REACH is written as the dot-chain it was (core/go `canonReach`):
  -- its receiver — `$` where it has none, one token as it is, several in
  -- parentheses — then each segment, `.` or `!.`, and its key: a
  -- computed one in parentheses
  | .reach recv strict keys _ =>
    (match recv with
      | [] => "$"
      | [.endMark] => ";"
      | [v] => canon v
      | vs => "(" ++ " ".intercalate (canonGroup none vs) ++ ")")
    ++ canonSegs strict keys
  -- the application mark is spent where it is stepped, and never printed
  | .applied v => canon v

/-- A typed container's tag: an unresolved type name is still a bare word
    there (ADR-012 rule 4). -/
def canonTag : Value → String
  | .word w => canonWord w
  | .disjunct alts => "(" ++ " tor ".intercalate (canonAlts alts) ++ ")"
  | .enumOf alts => "(" ++ " tor ".intercalate (canonAlts alts) ++ ")"
  | v => canon v

/-- The engine's own value print (core/go `Value.String`,
    `kernelFormatDefault`), for the one place canon falls back to it. It
    is not canon: a word prints as `word(name)`, without its modifiers; a
    string is quoted as canon quotes it (NUR531), and a map's key spelled
    as canon spells it; a paren expression is `paren([…])`; an atom is
    its bare name and a path its text, each with its control characters
    escaped (escapeControls, NUR531); a list, a map and a typed container
    print their
    members the same way; and a
    union is its alternatives with no parentheses around them, wherever
    it stands. What it prints for a
    function is not stated — that falls to canon here, and is wrong. -/
def debugValue : Value → String
  | .word w => "word(" ++ w.name ++ ")"
  | .table fields => "table{" ++ " ".intercalate (debugEntries fields) ++ "}"
  | .str s => canonString s
  | .atom name => escapeControls name
  | .pathon v a ps => escapeControls (Pathon.render v a ps)
  | .store _ => "Store(…)"
  | .parenExpr items => "paren([" ++ " ".intercalate (debugList items) ++ "])"
  | .list elems _ => "[" ++ " ".intercalate (debugList elems) ++ "]"
  | .map entries _ => "{" ++ " ".intercalate (debugEntries entries) ++ "}"
  | .pairs entries => "{" ++ " ".intercalate (debugEntries entries) ++ "}"
  -- a typed container prints its child the same way, and a union is
  -- never put between parentheses
  | .typedList child elems => "[" ++ " ".intercalate ((":" ++ debugValue child) :: debugList elems) ++ "]"
  | .typedMap child entries => "{" ++ " ".intercalate ((":" ++ debugValue child) :: debugEntries entries) ++ "}"
  | .disjunct alts => " tor ".intercalate (debugList alts)
  | .enumOf alts => " tor ".intercalate (debugList alts)
  | .quoted v => debugValue v
  -- (the engine's own print has a flexible container as the plain one it
  -- holds: flexness shows only in the canonical form)
  | .flex _ inner => debugValue inner
  | .sugar kind n name src _ _ items => sugarDebug kind n name src (debugList items)
  | .interp parts => "interp(" ++ " ".intercalate (debugParts parts) ++ ")"
  -- AN XML SKELETON, as the engine's own value print has it (core/go
  -- `renderXmlTmplSrc`): its source inside `interp-xml(…)`, the literal
  -- text NOT escaped and each hole's tokens printed the same way
  | .xmlInterp tag attrs children _ =>
    "interp-xml(<" ++ tag ++ String.join (xmlSrcAttrs attrs)
      ++ (if children.isEmpty then "/>" else ">" ++ String.join (xmlSrcKids children) ++ "</" ++ tag ++ ">") ++ ")"
  -- a FUNCTION is summarised (core/go `formatFnDefAs`): its name, and the
  -- argument types of each signature that takes any
  | .fn name sigs _ _ =>
    let parts := (sigs.filter fun s => match s with | .mk ps _ _ _ _ => !ps.isEmpty).map fun s =>
      match s with
      | .mk ps _ _ _ _ => "(" ++ ", ".intercalate (ps.map fun p => match p with | .mk _ t _ _ _ _ _ => slotLeaf t) ++ ")"
    let sigPart := " or ".intercalate parts
    if name.isEmpty && sigPart.isEmpty then "fn"
    else if name.isEmpty then "fn " ++ sigPart
    else "fn " ++ name ++ sigPart
  | v => canon v

/-- A skeleton's attributes, for the engine's own print: no escapes, a
    hole `${…}` over its tokens as that print has them — and one with no
    tokens writes nothing. -/
def xmlSrcAttrs : List (String × Value) → List String
  | [] => []
  | (k, .interp parts) :: as => (" " ++ k ++ "=\"" ++ String.join (xmlSrcParts parts) ++ "\"") :: xmlSrcAttrs as
  | (k, .str v) :: as => (" " ++ k ++ "=\"" ++ v ++ "\"") :: xmlSrcAttrs as
  | (k, _) :: as => (" " ++ k ++ "=\"\"") :: xmlSrcAttrs as

def xmlSrcParts : List Value → List String
  | [] => []
  | .parenExpr [] :: ps => xmlSrcParts ps
  | .parenExpr items :: ps => ("${" ++ " ".intercalate (debugList items) ++ "}") :: xmlSrcParts ps
  | .str lit :: ps => lit :: xmlSrcParts ps
  | _ :: ps => xmlSrcParts ps

/-- A skeleton's children, the same way: a child hole with no tokens
    writes `${}`, and a nested skeleton is written in place. -/
def xmlSrcKids : List Value → List String
  | [] => []
  | .str lit :: cs => lit :: xmlSrcKids cs
  | .parenExpr items :: cs => ("${" ++ " ".intercalate (debugList items) ++ "}") :: xmlSrcKids cs
  | .xmlInterp tag attrs children _ :: cs =>
    ("<" ++ tag ++ String.join (xmlSrcAttrs attrs)
      ++ (if children.isEmpty then "/>" else ">" ++ String.join (xmlSrcKids children) ++ "</" ++ tag ++ ">"))
      :: xmlSrcKids cs
  | _ :: cs => xmlSrcKids cs

/-- One bound of a bounded scalar: its comparison word and the bound, as
    the engine's value print has it. -/
def canonBound (kind : String) : Option Value → String
  | none => ""
  | some v => " " ++ kind ++ " " ++ debugValue v

/-- A SCHEMA'S PARAMETERS AS GO DUMPS THEM (`dumpFields`), each with its
    node — which reads as its name. -/
def dumpParams : List Value → List String
  | [] => []
  | .genParam n b hb d hd node :: rest =>
    dumpFields n (if hb then debugValue b else "") hb (if hd then debugValue d else "") hd
      (if node.isEmpty then "<nil>" else n) :: dumpParams rest
  | _ :: rest => dumpParams rest

def debugList : List Value → List String
  | [] => []
  | v :: vs => debugValue v :: debugList vs

def debugEntries : List (String × Value) → List String
  | [] => []
  | (k, v) :: es => (canonKey k ++ ":" ++ debugValue v) :: debugEntries es

/-- An element's attributes. -/
def xmlAttrs : List (String × Value) → List String
  | [] => []
  | (k, .str v) :: as => (" " ++ k ++ "=\"" ++ xmlAttr v ++ "\"") :: xmlAttrs as
  | (k, v) :: as => (" " ++ k ++ "=\"" ++ xmlAttr (canon v) ++ "\"") :: xmlAttrs as

/-- An element's children: text escaped, an element as it is written. -/
def xmlKids : List Value → List String
  | [] => []
  | .str s :: cs => xmlText s :: xmlKids cs
  | c :: cs => canon c :: xmlKids cs

/-- A skeleton's attributes: literal text escaped, a hole `${…}` — and a
    hole with no tokens writes nothing. -/
def xmlTmplAttrs : List (String × Value) → List String
  | [] => []
  | (k, .interp parts) :: as => (" " ++ k ++ "=\"" ++ String.join (xmlTmplParts parts) ++ "\"") :: xmlTmplAttrs as
  | (k, .str v) :: as => (" " ++ k ++ "=\"" ++ xmlAttr v ++ "\"") :: xmlTmplAttrs as
  | (k, _) :: as => (" " ++ k ++ "=\"\"") :: xmlTmplAttrs as

def xmlTmplParts : List Value → List String
  | [] => []
  | .parenExpr [] :: ps => xmlTmplParts ps
  | .parenExpr items :: ps => ("${" ++ " ".intercalate (canonSeq none items) ++ "}") :: xmlTmplParts ps
  | .str lit :: ps => xmlAttr lit :: xmlTmplParts ps
  | _ :: ps => xmlTmplParts ps

/-- A skeleton's children: literal text escaped, a nested skeleton as it
    is written, a hole `${…}` — here one with no tokens is written `${}`. -/
def xmlTmplKids : List Value → List String
  | [] => []
  | .str lit :: cs => xmlText lit :: xmlTmplKids cs
  | .parenExpr items :: cs => ("${" ++ " ".intercalate (canonSeq none items) ++ "}") :: xmlTmplKids cs
  | c :: cs => canon c :: xmlTmplKids cs

/-- A template's parts. -/
def canonParts : List Value → List String
  | [] => []
  | .parenExpr [] :: ps => canonParts ps
  | .parenExpr items :: ps => ("${" ++ " ".intercalate (canonSeq none items) ++ "}") :: canonParts ps
  | .str lit :: ps => templateLit lit.toList :: canonParts ps
  | _ :: ps => canonParts ps

/-- A template as the engine's own value print has it (core/go
    `renderInterpParts`): literal text quoted as a string is, a hole
    `${…}` over its tokens printed the same way. -/
def debugParts : List Value → List String
  | [] => []
  | .parenExpr [] :: ps => "''" :: debugParts ps
  | .parenExpr items :: ps => ("${" ++ " ".intercalate (debugList items) ++ "}") :: debugParts ps
  | .str lit :: ps => canonString lit :: debugParts ps
  | _ :: ps => debugParts ps

/-- A reach's segments: the step, then the key. -/
def canonSegs : List Bool → List Value → String
  | _, [] => ""
  | strict, k :: ks =>
    (if strict.headD false then "!." else ".")
    ++ (match k with
        | .parenExpr items => "(" ++ " ".intercalate (canonGroup none items) ++ ")"
        | .endMark => ";"
        | k => canon k)
    ++ canonSegs strict.tail ks

/-- A generic's arguments, each as a typed container's tag is. -/
def canonTags : List Value → List String
  | [] => []
  | v :: vs => canonTag v :: canonTags vs

/-- Elements of a container: a disjunct element is parenthesised so it
    reads back as one element. THE SEQUENCE RULE (core/go
    `canonSeqParts`), which every sequence below shares: a group-modifier
    marker is written after the value that follows it — `(1 2) /s` —
    and one with nothing after it prints alone, as the value it is.
    `pending` is the modifier waiting for its group. -/
def canonChildren (pending : Option (String × String)) : List Value → List String
  | [] => match pending with
    | some (_, alone) => [alone]
    | none => []
  | v :: vs =>
    let one := match v with
      | .disjunct alts => "(" ++ " tor ".intercalate (canonAlts alts) ++ ")"
      | .enumOf alts => "(" ++ " tor ".intercalate (canonAlts alts) ++ ")"
      | v => canon v
    match pending with
    | some (m, _) => (one ++ " /" ++ m) :: canonChildren none vs
    | none => match v.groupModifier? with
      | some ma => canonChildren (some ma) vs
      | none => one :: canonChildren none vs

/-- Each element on its own, a union between parentheses (core/go
    `canonChild`) — with no group modifier folded onto the element after
    it. -/
def canonEach : List Value → List String
  | [] => []
  | v :: vs =>
    (match v with
     | .disjunct alts => "(" ++ " tor ".intercalate (canonAlts alts) ++ ")"
     | .enumOf alts => "(" ++ " tor ".intercalate (canonAlts alts) ++ ")"
     | v => canon v) :: canonEach vs

/-- A plain token sequence (a fn body). -/
def canonSeq (pending : Option (String × String)) : List Value → List String
  | [] => match pending with
    | some (_, alone) => [alone]
    | none => []
  | v :: vs =>
    match pending with
    | some (m, _) => (canon v ++ " /" ++ m) :: canonSeq none vs
    | none => match v.groupModifier? with
      | some ma => canonSeq (some ma) vs
      | none => canon v :: canonSeq none vs

/-- The tokens of a paren expression. Inside a group the collection
    barrier is written `;` — its punctuation spelling — where on its own
    it renders as the word `end`. -/
def canonGroup (pending : Option (String × String)) : List Value → List String
  | [] => match pending with
    | some (_, alone) => [alone]
    | none => []
  | v :: vs =>
    let one := match v with
      | .endMark => ";"
      | v => canon v
    match pending with
    | some (m, _) => (one ++ " /" ++ m) :: canonGroup none vs
    | none => match v.groupModifier? with
      | some ma => canonGroup (some ma) vs
      | none => one :: canonGroup none vs

def canonEntries : List (String × Value) → List String
  | [] => []
  | (k, .disjunct alts) :: es =>
    (canonKey k ++ ":(" ++ " tor ".intercalate (canonAlts alts) ++ ")") :: canonEntries es
  | (k, .enumOf alts) :: es =>
    (canonKey k ++ ":(" ++ " tor ".intercalate (canonAlts alts) ++ ")") :: canonEntries es
  | (k, v) :: es => (canonKey k ++ ":" ++ canon v) :: canonEntries es

/-- A disjunct's alternatives: an atom shows its bare name where the name
    is a word, and its conversion otherwise (canonAtom); a type its
    leaf. -/
def canonAlts : List Value → List String
  | [] => []
  | .atom name :: vs => (if atomNameIsWord name then name else canonAtom name) :: canonAlts vs
  | v :: vs => canon v :: canonAlts vs

/-- A function shape's print. A function shape has no canonical form:
    `canon` falls to the engine's own value print, which for this payload
    is the raw dump of its fields — each signature's parameters, then its
    returns; of a parameter its name, its type, its pattern (`<nil>`
    where it has none, and the engine's print of the pattern where it
    has), whether it is optional, and whether it captures a word as a
    name — `/q` (NUR444, as the kernel has it). -/
def shapeParams : List Param → List String
  | [] => []
  | .mk name type pattern quote _ optional _ :: ps =>
    ("{" ++ name ++ " " ++ slotLeaf type ++ " " ++ shapePattern pattern ++ " " ++ toString optional ++ " "
      ++ toString quote ++ "}")
      :: shapeParams ps

def shapePattern : Option Value → String
  | none => "<nil>"
  -- a parameter declared as a named type holds the node in the pattern's
  -- place (`Param.declared?`), and has no pattern
  | some (.named _ _) => "<nil>"
  | some p => debugValue p

def shapeSigs : List Sig → List String
  | [] => []
  | .mk params returns _ _ _ :: ss =>
    ("{[" ++ " ".intercalate (shapeParams params) ++ "] [" ++ " ".intercalate (returns.map slotLeaf) ++ "]}")
      :: shapeSigs ss

def canonSigs : List Sig → List String
  | [] => []
  | .mk params returns _ impl _ :: ss =>
    ("[" ++ " ".intercalate (canonParams params) ++ "]["
      ++ " ".intercalate (returns.map slotLeaf) ++ "]["
      ++ " ".intercalate (canonImpl impl) ++ "]") :: canonSigs ss

def canonParams : List Param → List String
  | [] => []
  -- an unnamed parameter has no name before the colon: `:Integer`
  | .mk name type _ _ _ _ _ :: ps =>
    (name ++ ":" ++ slotLeaf type) :: canonParams ps

def canonImpl : Impl → List String
  | .native _ => []
  | .usurp _ _ => []
  | .boru body _ _ _ _ _ => canonSeq none body
  | .macro body _ => canonSeq none body

end

/-- The canonical form of a result: its values, space-separated. -/
def canonValues (vs : List Value) : String := " ".intercalate (vs.map canon)

end Boru.Core
