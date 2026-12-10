# core/spec — the core-level parity corpus

The declarative contract `core/go` and `core/ts` are both held to. One set of
files, two runners (`core/go/corespec_test.go`, `core/ts/src/corespec.test.ts`),
no shared code between them.

## Why this is not `eng/spec`

`eng/spec` is source text. Replaying it needs a parser, and neither core has
one — that is the whole point of the core cut. So the rows here are written in
a deliberately tiny, parser-free notation that each runner implements
independently in ~40 lines.

More importantly, `eng/spec` is an **agreement set**: rows are added where the
two engines already agree, so it cannot see a construct one of them never
implemented. design/legacy/CORE-GO-TS-DEFECTS.0.ignore documents 22 confirmed defects it
is green across, and traces every one of them to that property.

These rows are written from the **documented contract** (REFERENCE.md,
design/TYPES.10.md, design/INTEGER-OVERFLOW-STRATEGY.5.md) rather than from
either implementation's behaviour. The `expected` column is the oracle. When
an engine disagrees with a row, the engine is wrong — that is the difference
between a spec and a differential, and it is why a row here can fail on
*both* engines at once.

## Format

Three tab-separated columns, `#` starts a comment line:

```
expr	expected	note
```

`expr` is `<kind> <argument>`:

| kind | argument | builds |
|---|---|---|
| `int` | a decimal integer | an Integer value |
| `float` | a decimal number | a Float value |
| `str` | the rest of the line, raw | a String value |
| `strx` | the rest of the line, with `\\`, `\n`, `\t`, `\r` and `\uXXXX` decoded | a String value holding characters a TSV line cannot carry raw (NUR531) |
| `atomx` | the rest of the line, decoded as `strx` decodes it | an Atom value of that name — one that is no word, or holds a control character (NUR531) |
| `bool` | `true` / `false` | a Boolean value |
| `none` | — | the None value |
| `typelit` | a builtin type name | that type's literal value |
| `list` | space-separated tokens | a List of them |
| `run` | space-separated tokens | runs them through the step loop |
| `runsteps` | a count `N`, then a `run` row's tokens | runs them on a run whose steps are bounded at `N` |

`run` tokens: a bare decimal is an Integer, a decimal with a point (`1.5`,
`-0.25`) is a Float, `'…'` is a String, a known builtin
type name is that type's literal, `name/q` is the Atom `name` — the suffix
the parser reads as an atom literal; a token with a colon, `n:Atom/q`, is
the word it is; `/v` and `/q` written as tokens of their own are the
dispatch-modifier MARKER the parser leaves after a group written with
that suffix (`(f)/v`, `m.f/v`) — and anything else is a Word. A word may
carry call-site modifiers after a slash, in their one written order — an
optional `N` (exactly N arguments), at most one of `s` (stack only) or `f`
(forward only), `u` (the bound function with its argument order reversed)
and `v` (the bound value, never a call): `name/s`, `name/2f`, `name/u`,
`name/uv`, `name/v` —
which build the modified word a parser would; a slash whose suffix is not
a modifier (`Scalar/String`) is part of the name. The runners
register a small fixture vocabulary — `addq` (`Integer Integer -> Integer`)
and a word per mechanism after it, each the smallest that reaches one
dispatch shape — so the step loop, the registry, signature matching and
dispatch are all exercised without pulling in a word library. (Each is
declared, with its reason, in the runners. One carries a shipped word's
name on purpose: `afn n [q body… ]` builds an anonymous one-parameter
function at run time, which is where closure capture happens, and the
kernel's frame analysis recognises a function-building body by that name.)

### The looping words

Three kinds of loop reach the tape, and each has a fixture word over the
kernel's own mechanism — the words that build a loop's tokens are basic's,
the continuation and its stepping are core's:

| word | the loop |
|---|---|
| `eachq xs [q body ]` | DRIVEN: a sealed region per element, the element its one inert input; everything a region leaves goes into the one list the loop answers |
| `callq x [q body ]` | a CALL REGION: a driven loop of one round, `x` its one inert input, whose residual is the word's own results — stepped again where the word stood |
| `forq n [q body ]` | COUNTED: the body for `i` = 0 … n-1, the index bound as `i` |
| `rangeq start end step [q body ]` | COUNTED over any range: the bound is exclusive; a zero step is `ERROR:fixture_zero_step` |
| `whileq [q cond ] [q body ]` | CONDITIONAL: a condition region and a body region in turn; the condition's last value decides |

A counted or conditional round is `mark body… move` with no paren around
it: the body runs on the stack the loop's word stood on, and the loop's
values are stepped where it stood. A row that needs a condition to CHANGE
binds one name several times — `def c false ; def c true ;` — and has the
body pop it with `undef c`.

A move does two things that are no loops, and each has its word:
`ifq [q cond ] [q then ] [q else ]` is the `if` CONTINUATION — a condition
region whose last value picks the branch, a paren group, that takes the
region's place — and `replayq [q body ]` is the plain mark and move, which
runs its body and then runs it once more in the place of everything the
first run left.

Two more words raise the FLOW SIGNALS, which are not errors: `breakq` and
`contq`. The nearest counted or conditional loop ahead on the tape takes
one — break ends the loop with what its completed rounds left, continue
drops the round — and it passes through a group, a container literal, a
call frame and a driven loop to reach it. With no loop to take it, it is
`ERROR:flow_error`.

### The run's step count

`runsteps N …` bounds a run as a host does (NUR529): every step of it,
in every scope and every run nested in it, counted together, and a run
past `N` is `ERROR:evaluation_limit`. The count is a bound, not a
measure: each engine counts its steps its own way, so one program costs
each a different count. A row sets its count well clear of every
engine's cost — low enough that each refuses the program, or high
enough that each answers it as it would with no count. `steps.tsv`
holds the rows.

### Binding at run time

A row's leading `def NAME item ;` clauses bind before the program starts,
and bind the item as it is written. Anywhere else `def` is a WORD —
`def name value` — over the kernel's own definition INSTALL
(`InstallDef`): a plain value is bound; a function is COMPILED under the
name — its optional parameters expanded into signatures, an older
definition of the same parameter types replaced, its body asked then
whether its frames record their entry state. (In the core/ts runner the
word is the plain binding: core/ts has no install.) It is what lets a
function's body make a definition of its own. It carries basic's name on
purpose, as `afn` and `undef` do: the kernel decides BY NAME whether a body
can bind (`frameStateWords`), and gives a body that cannot a frame with no
record of what to undo. `bindq name value` is the same binding under a
name that list does not hold, and stands for every word that binds from
the host without being on it (lang's `unpack` is the shipped one). It
binds through the same install: a function pushed raw under a name is a
state no kernel binder makes, and calling it there is an internal error.

### A function written as a specification

`fn [q [q params ] [q returns ] [q body ] … ]` is the kernel's
FUNCTION-SPEC READER (`ParseFnDef` and the readers beneath it): triples of
a parameter list, the returns and a body, one per overload, read into the
function they describe. A parameter is the single word `name:Type`
(`name?:Type` optional, `name:Type/q` a captured name, `name:kw/q` a
keyword), or an atom with no name before it (`Type/q`, `kw/q`: the same
two slots unnamed), or the PAIR `name: ITEM` — the reader's own form,
whose type may be more than a name: an atom (`n: Type/q`, `n: kw/q`, as
the word spells them), a typed container (`xs: [: Integer ]`), a map
shape (`o: {q a: Integer }`), a union (`n: d( Integer None )`, which is
optional), a value, or a paren expression, which is RUN to give the type
(`n: p( notq Integer )`) — or a bare type, or an Integer or String the slot admits exactly;
`|` is the forward barrier and `?` makes the parameter before it
optional. A return is a type or a pattern — `d( Integer String )`, `7`.
The word answers the function as the reader leaves it; binding it with
`def` installs it, and since a nested call in a forward window is not
planned, a row writes `def f ( fn [q … ] )`. Every refusal of the reader
is `ERROR:fn_invalid_spec`. The Go runner's and the Lean runner's only.

### A function of no parameters

`fn( RTYPE [ body ] )` writes a NAMED function that takes nothing: it is
called wherever it is stepped, since a call of it needs nothing beside
it. `afn0q [q body ]` builds an ANONYMOUS one, which is data where it
stands; `applyq v` is the application that calls it — it marks an
anonymous function whose every signature takes nothing (core/go
`MarkApplied`, basic's `apply`), and the step that meets the mark makes
the call. The notation is in all three runners; the two fixtures are the
Go runner's and the Lean runner's, core/ts having no closures.

### A type a program defines

`typeq Name body` is the kernel's type installer (`InstallType`) as a
word: what a capitalised `def` is in the language above the core. A bare
type as the body makes an ALIAS — the name adopts that node; a union
(`d( … )`), a literal, a list or a map, a typed container MINTS a node,
under the node the body sits at, whose members the body decides. The
name is then a type wherever one is read: stepped (the node, which
renders as the name), as a parameter's or a return's declaration in a
`fn [q … ]` specification (`n:Foo`), and inside a type shape (`[: Foo ]`,
where it is the type's content). Every refusal of the installer is
`ERROR:type_error`, but for a function as the body, which is
`ERROR:def_error`. The Go runner's and the Lean runner's only: core/ts
installs no types.

`refineq Base` mints the anonymous NEWTYPE a bare `refine Base` makes
(`MintRefinePrefab`), and `typeq Name ( refineq Base )` names it. A
newtype carries no content: its members are the values TAGGED with it.
`tagq T v` is the typed bind's construction, what `def x:T v` does to
`v` — for a newtype, the value unified with the newtype's nearest
builtin ancestor and handed back tagged (`MintRetagged`), or
`ERROR:fixture_not_a_member`; for a class, a map made into an instance
(as `make` makes it), an instance of that very class as it is, and
anything else unified with the class; for any other type, the
unification's answer. The Lean runner tags an Integer, a String or a Boolean only —
the scalars a program here can write: a tagged container, a tagged type
and any other tagged scalar are `unmodelled` there.

`notq T` is the COMPLEMENT of a type — the kernel's own `tnot` handler
(`NegateType`): a type whose members are the values `T` does not admit,
rendered `tnot T`. The complement of `Never` is `Any` and of `Any`
`Never`; a double negation is the inner type; and a name bound to a type
that carries content is negated as its content. The inner type prints as
the engine's debug print has it — a name inside it reads `word(foo)`
(NUR432). The Lean runner answers
`unmodelled` for the complement of a function.

`gtq b T`, `gteq b T`, `ltq b T` and `lteq b T` build a BOUNDED SCALAR —
the kernel's dependent signature (`MakeDepScalarSig`), the one the
shipped `gt`, `gte`, `lt` and `lte` carry beside their comparisons: a
bound, then a scalar type at a type-argument slot, both parameters
unnamed. `betweenq lo hi T` is `between` (`BetweenHandler`), both bounds
inclusive. The result prints in the shipped vocabulary — `(Integer gt
10)`, `(Integer gte 1 lte 5)`. Written infix, `Integer gtq 10` is the
same call as `gtq 10 Integer`. A constructor's refusal of a bound or a
base is the handler's own message and no taxonomy code — a row pins
none. A bound a program here can write is an Integer, a String or a
Boolean.

`fnpredq f` DECLARES a function a predicate — the mark basic's `fnpred`
puts on the function it builds (`MarkPredicateFn`) — so `typeq Name (
fnpredq ( fn [q [q n:Integer ] [q Any ] [q … ] ] ) )` is `def Name fnpred
n:Integer […]`: a type whose members are the values the function
accepts. The declared return is `Any`, as `fnpred` supplies it. The
fixture vocabulary has no comparison, so a body here tests its argument
by unifying it — `unifyq n ( gtq 0 Integer )` is "n is above 0". Over a
predicate type `tagq T v` is the typed bind's predicate branch
(`defFnPredicateBind`): the predicate is run over `v` — an error of its
body is the bind's — and its OUTPUT is handed back, tagged with the type
where the predicate declares an input type. `unifyq` and `meetq` unify
with the bindings in hand (`UnifyR`), which is what lets a predicate's
function, met inside a shape, be looked up. A predicate whose body asks
its own type does not end, and is in no row.

`fnsig [q [q in… ] [q out… ] … ]` builds a FUNCTION SHAPE — a function
minus its body — from input/output pairs, by the kernel's own reader
(`ParseFnUndefSpec`), as basic's `fnsig` does; a list of an odd length,
and a pair the reader refuses, is `fnsig_invalid_spec`. The value is a
type: its members are the functions with a signature satisfying every
pair. A parameter is written as in `fn` — `Integer`, `n:Integer`,
`n?:Integer`, a literal, a map — so a shape's parameter can carry a
pattern. `typeq Name ( fnsig … )` names one. Its print is the kernel's
raw dump of its fields (NUR444), which is what a row of it pins.

`recq [q {q field: Type … } … ]` builds a RECORD TYPE — what `refine
Record [...]` runs: a list of field maps, each field's type resolved by
the kernel's own rule (`ResolveFieldType`), the fields kept in the order
written; an empty list, and an element that is no map, is
`recq_invalid_spec`. `makeq T v` is `make`, registered as the shipped
word registers it: the kernel's SIX handlers under one name, each under
the signature lang gives it and in lang's order — a scalar type with an
options map and a source (`MakeScalarOptsHandler`), an Ideal type and a
map (`MakeObjHandler`), a Node type and anything (`MakeNodeHandler`), a
scalar type and anything (`MakeScalarHandler`), any two operands and an
options map (`MakeWithOpts`), and any two operands (`MakeHandler`) — so
the kernel's own dispatch picks the handler, and `makeq T v {q base:
true }` is the three-operand form. Their refusals that
carry no taxonomy code — a field left out, a field the record does not
have, a first argument that is no type — are the fixture's `make_error`.
`makeq Float 'nan'`, `makeq Float 'inf'` and `makeq Float '-inf'` are how
a row writes a NaN and the infinities, which the Float token cannot
spell — and `makeq Float '…'` any Float a decimal with a point does not
reach (`'1e21'`, `'4.9e-324'`).
`makeq Options {q field: … }` BUILDS an options type, as `make Options
{...}` does: a field that is a bare type is required, and a field that
is a value is its default.

`flexq v` and `nodeq v` are the two conversions of the FLEXIBLE
containers — what `flex` and `node` run (core/go `FlexDeepCopy`,
`NodeDeepCopy`): `flexq` a fresh mutable copy of a list or a map, deep,
and `nodeq` the way back. A value that is no container is itself; a type
with no members to copy — a bare type, a typed container written bare, a
record, an options or a table type — is `flex_error` (`node_error` for a
bare type handed to `nodeq`). The reader prints a flexible container
`(flex [1 2])`, and a row tells one container from another with `eqq`.
`makeq FlexList v`, `makeq FlexMap v`, `makeq List v` and `makeq Map v`
are the same two conversions through `make`. The flexible XML element
(`FlexXml`) and the weak forms (`WeakFlexList`, …) are not specified in
Lean (`unmodelled`), and neither is a container tagged with a newtype
of `List` or of `FlexList`.

`ctxq` is the CONTEXT STORE — what pure's `context` hands back: the top of
the kernel's context stack, a chain of copy-on-write key/value layers.
`ssetq key val store` writes (`CowSet`), `sdelq key store` deletes
(`CowDel`), `sgetq key store` reads, `none` where the key is absent;
`smapq store` is the keys and values a store answers for, `skeysq store`
the keys alone. A key is a name, a string or an integer. A store's own
print is the engine's raw dump of its layer, which shows an address, so no
row prints a store. A store written into itself, or into a store it is
held in, is refused: `store_cycle`.

`makeq Pathon v { … }` makes a PATH — a volume (a Windows drive, or
none), whether it is rooted, and its segments — of a path string or of a
list of segments, `abs: true` rooting it. A bare kernel makes one only
through the options form: the two-operand `makeq Pathon v` is the Micron
family's, which the base layer installs, and is `unsupported` here. For
the same reason a path has no exact or deep equality of its own in a
bare kernel — it is equal to nothing, itself included — though the
unifier compares its content and a path tagged with a newtype is
compared by its content, as the newtype's own equality reads a path. A
row writes the options as `{ … }`: in
`{q … }` the value `true` is a WORD, which `abs` does not resolve (where
`base` does).

`classq {q field: … }` builds a CLASS — what `class {...}` runs: each
field resolved by the same rule, and the class minted as a node under
`Class` with an identity of its own. `subq {q field: … } Parent` builds
one that EXTENDS a class, as `refine Parent {...}` does: the parent's
fields and then its own, a field the parent has replaced only by one
that unifies with it. Fields that are no map, a parent that is no
class, and a replacement the parent's field refuses, are
`classq_invalid_spec`. `typeq Name ( classq … )` names one; `makeq Name
{q … }` makes an instance of it. A class with no name prints the
identity the kernel drew for it at random, so no row pins one's print:
a row binds it first — `def k ( classq … )` names it `Ideal/k`.

`Resource` and `Entity` are RESOURCE TYPES: two of the kernel's own
nodes, whose schemas the Go and Lean runners bind under the hidden key
as the base layer binds them in every registry (`InstallResourceTypes`:
`Resource` has `kind:String`, and `Entity` under it adds `spec:String`
and `entity:String`). So `makeq Entity {q kind: 'k' spec: 's' entity:
'e' }` makes an instance, and `tagq Entity {q … }` is the typed bind
under one — a map made into an instance, an instance of that very type
bound as it is. There is no word that builds another resource type:
nothing shipped does.

`tableq R` builds a TABLE TYPE — what `refine Table Row` runs: the
fields of a record type, or of a name bound to one, as the type of a
list of rows; anything else is `tableq_invalid_spec`. `makeq T [q [q …
] … ]` makes a table of it. A table type's canonical form is the empty
list (NUR461), so a row that shows one's fields reads its text: `makeq
String ( tableq … )`.

`surfq {q op: [q [q Self ] [q T ] ] … }` builds a SURFACE — what
`surface {...}` runs: a map of operation name to the shape a conforming
type must have a function for, each member read as `fnsig` reads its
list, with `Self` where the type stands. A schema of no operations, and
a member that is no shape, are `surface_error`. `exposesq Surface Type`
is `Type exposes Surface`: every operation must have, under its name, a
signature satisfying its shape with `Self` the type, or the declaration
is `surface_unsatisfied`; an argument of the wrong kind is
`exposes_error`. A surface no program named prints as the kernel's dump
of it, an address among it (NUR464), so no row shows one.

`genq [q T U … ]` is `gen [T U …]`: each name is a TYPE PARAMETER, bound
to a placeholder while the constructor that follows builds — `recq`,
`classq` and `fnsig` take pending parameters, and answer a GENERIC
SCHEMA: of a record, of a class, of a function shape — and
`typeq Name ( genq [q T ] recq … )` names one. `fn` takes them too, as
the shipped `fn` does: `genq [q T ] fn [q [q x:T ] [q T ] [q x ] ]` is a
GENERIC FUNCTION — a slot `x:T` is typed by the placeholder, and each
call of the function, once `def` has bound it, infers what `T` stands
for from its arguments and binds it, as a type, for the body (the
kernel's `InferGenBindings` and `InstallGenCallBindings`). A name that does not
begin with a capital, a name written twice and an empty list are
`gen_error`; parameters no constructor took are
`gen_without_constructor`. `ofq Schema [q args ]` is `Schema of [args]`:
the kernel's `InstantiateSchema`; a head that is no schema is a
`type_error`. An entry may be a paren expression — `genq [q p( T
extendsq C ) ]` is `gen [(T extends C)]`: it begins with the
parameter's name and is RUN with that name's placeholder bound, as
basic's `GenHandler` runs it. `T extendsq C` gives the parameter a
BOUND and `T defaultq D` a DEFAULT (`extends`, `default`: the bound or
the default is collected forward, the placeholder — or the spec
`extendsq` left — comes from the stack), and `defaultq` after
`extendsq` both; a bound that is no type is `extends_error`, and a left
side that is a type and no parameter `extends_outside_gen` /
`default_outside_gen`. `ofq Self [q … ]` is `Self of […]` — a schema's
body naming the schema it is in — and is always DEFERRED, as an `ofq`
whose argument still holds a parameter is: the answer is a value at
`Type` holding the head and the arguments, made an instantiation when
the schema it stands in is instantiated. A field's value that is a
call is written as a paren expression in an EVALUATED list — `recq [ {
next: p( ofq Self [q T ] ) } ]` is `refine Record [{next:(Self of
[T])}]`. NO ROW instantiates a schema whose body asks for itself with a
GROWING argument (`Self of [[:T]]`): the kernel refuses it only at the
value bound, about a minute and a half on (NUR474).
`ofq Type [q B ]` is `Type of [B]` — what `B/t` and `Type<B>` are: the
type of the TYPES under one bound, which reads as `B/t`. The handler
reads the bound's NAME before its value, as the shipped one does: a
word in a quoted list — `[q Un ]`, what the atom `Un/t` desugars to —
carries a named type's CONTENT along, and an evaluated list — `[ Un ]`,
what `(Type of [Un])` hands over — the node alone (NUR481). For a
named type whose content is a literal, a bounded scalar, a record, an
options or a table type, a function shape, a predicate or another `Type
of`, the first form is not specified in Lean (`unmodelled`). `makeq Schema { … }` and `tagq
Schema { … }` follow the shipped `make` and typed bind: a schema where
a type is wanted INFERS its arguments from the value — a map's fields,
each evidence of its value's type — and is instantiated with them
(the kernel's `InferAndInstantiateSchema`); a parameter with no
evidence and no default is `unbound_param`. Inside a QUOTED map `true`,
`false` and `none` are words, and are evidence of nothing useful: a row
that wants the value writes an evaluated map, `{ value: true }`.

### A splice marker

`s( item )` writes a SPLICE MARKER (`Word/__SP`) wrapping one item, as
`p( … )` writes a paren expression; `spliceq v` makes one of its
argument, as basic's `word` does. Stepped with nothing waiting for it, a
marker FIRES: its payload takes its place, unevaluated — a plain list's
elements, any other value itself — and is stepped from there against the
live stack. A leading clause binds a name to one (`def w s( [q 1 2 ] )
;`), which is how a row reaches the rule that a word bound to a DATA
splice reads as the group `(w)` where another word collects it. In all
three runners.

### A sugar marker

`g( KIND item… )` writes a SUGAR MARKER (`Word/__SG`, core/go
`SugarInfo`): the structural token the parser leaves for syntax that has
no word of its own — the arrow, `Name<Args>`, `X/t`, a modifier written
on a group, a minilang literal. What follows the kind is the marker's
payload, as the parser fills it:

| Written | The syntax | Carries |
|---|---|---|
| `g( lambda )` | `=>` | — |
| `g( usurp )`, `g( stack-args )`, `g( forward-args )` | `/u`, `/s`, `/f` on a group | — |
| `g( force-arity N )` | `/N` on a group | the arity |
| `g( mini NAME 'src' )` | `+NAME'src'` | the literal's kind and its source |
| `g( type-bound item… )` | `X/t` | the bound's tokens — the parser writes `[q X/q ]` |
| `g( angle NAME HEAD item… )` | `NAME<…>` | the receiver; the HEAD form — a parameter list, or a string: the reason the items are none — and the use-site arguments |
| `g( gen-default )` | `=` in a parameter entry | — |

Reached, a marker is replaced by the word the registry binds to its
ROLE (core/go `SugarExpansion`), and a role nobody bound is refused
(`sugar_unbound`). Which word is the host's to say — a bare kernel binds
none — so the runners bind the roles themselves: the lambda and the
generic roles to the fixture's twins of the shipped words (`lambda` →
`afn`, `gen-head` → `genq`, `gen-apply` → `ofiq`, `gen-default` →
`defaultq`), and the modifier roles and the minilang literal to words
whose shape lets a row read the lowering off: `usurp` → `sumq` (a
stack-form word), `forward-args` → `addq` (a forward-form one),
`force-arity` → `negq` (the arity follows it), `mini` → `qanyq` (it
hands back the word written after it, so the literal's kind is seen to
arrive as a WORD and its source as a string). `stack-args` is left
unbound. Those are not the shipped modifier words, which are the
language layer's: what the rows pin is the lowering, which is the
kernel's.

`ofiq` is `ofq` in the shipped word's own shape — `Box ofiq [ Integer ]`,
the argument list forward and the schema from the stack — because that
is the shape a generic's marker and a type bound lower to.

The notation and the role table are in all three runners; `core/ts`'s
fixture registers none of `afn`, `genq`, `ofiq` and `defaultq`, so a
lowering to one is an unknown word there and those rows are in the
ledger.

### A reach

`r( RECEIVER… . key !. key … )` writes a REACH (`Ideal/Reach`, core/go
`ReachInfo`): the ONE value the parser makes of a dot-chain, `m.a!.b`.
The receiver's tokens come first — none, for a receiverless reach, a
lens — then one segment per `.` (a lenient step) or `!.` (a strict one),
each followed by ONE item: its key as written (a name, a string, a
number), or a `p( … )`, whose tokens are a COMPUTED key, run when the
reach is. A named parameter's dotted type, `x:Pkg.Type`, is the reach
whose receiver is the pair: `r( x: Pkg . Type )`.

`r(` is the parser's reach, which evaluates where it is stepped: it
lowers to a group holding the receiver and, for each segment, the word
`dot` — or `dotr` — and the key (core/go `lowerReach`). `rq(` is the
INERT reach a constructor builds: data until it is applied.

The two words are named by the kernel and supplied by the host. The
shipped ones are the language layer's (they read every container there
is); the fixture's `dot` and `dotr` are the smallest with their shape —
the key forward, a bare word there taken as the NAME it is, the receiver
from the stack — over the two containers a bare kernel has: a map read
by name, a list by index — and over an INSTANCE, a class's or a
resource's, whose field is read by name through a slot of `Ideal` (so a
type that sits under `Ideal` reaches the word, and has nothing to read).
`dot` answers `none` for what is not there, and `dotr` refuses
(`fixture_no_key`).

The notation is in all three runners. `core/ts` holds a reach as a value
and prints it, and does not lower one: every row that RUNS a reach is in
the ledger, and the rows that hold or print one are shared.

### An interpolated string

`i( PART… )` writes an INTERPOLATED STRING (`Word/__IS`, core/go
`InterpStringPayload`): the template the parser makes of a backtick
string. Its parts stand in order: a string is literal text, and a
`p( … )` is a HOLE — `${…}` in the source — whose tokens are run when the
template is, and whose results are written into the string. So
`` `x=${addq 1 2}!` `` is `i( 'x=' p( addq 1 2 ) '!' )`.

A template is an expression, not a value: stepped, it is evaluated and
the String takes its place; held where nothing evaluates it, it prints
as the template it was. In all three runners.

### An XML literal

`x( TAG name: ITEM … CHILD … )` writes an XML LITERAL, as the parser makes
one of `<tag name="v">…</tag>`. After the tag come the attributes — each
`name:` and one item: a string, the attribute's text, or an `i( … )`
whose parts are its literal text and its holes. Then the children: a
string is literal text, an `x( … )` a child element, and a `p( … )` a
HOLE (`${…}` in the source). So `<p class="a${n}">hi ${x}<b/></p>` is
`x( p class: i( 'a' p( n ) ) 'hi_' p( x ) x( b ) )` — with a `_` for the
space a row's string cannot hold.

The parser hands the engine one of two things, and so does the
notation. A literal with NO hole anywhere in it is a constant ELEMENT
(`Node/Xml`, core/go `XmlElementPayload`): a value. A literal that holds
one is a SKELETON (`Word/__XI`, core/go `XmlTmpl`): an expression —
stepped, it is built and the element takes its place; held where
nothing evaluates it, it prints as the source it was. In all three
runners.

### A macro

`macq [q [q params… ] [q body… ] ]` builds a MACRO, as the language
layer's `macro` definer does (`lang/go/native` `macroHandler`): a
function of one signature whose parameters are bare names, each taking
an operand FORM, flagged as a macro. A row binds it — `def m ( macq … )`
— and the step loop applies `m` to the forms written after it
(core/go `execMacro`): the body is run for its template, the template's
`unquote` and `splice` are resolved, the template's own `def` binders
are given fresh names (`tmp$g1`, …), and the code is spliced where the
call stood. `mexq p( m operand… )` is `macroexpand` (`ExpandMacroForm`):
the expansion as a quoted list of tokens, with every macro call in it
expanded too, neither spliced nor run. Both are the Go runner's and the
Lean runner's; `core/ts` has no macros.

A template with MORE THAN ONE `def` binder has no row that shows the
fresh names: the kernel numbers them in an order that differs from run
to run (NUR499).

### An operand taken as it was written

Six words reach the RAW-CAPTURE slots: four ways a signature takes an
operand as it was written rather than as it evaluates, each a field of
its own (`NoEvalArgs`, `NoEvalMapArgs`, `RawParens`, `FormArgs`). `rawlq`
has one slot that leaves a pending LIST unevaluated and `rawmq` one that
leaves a pending MAP; both answer what they were handed. `rawpq`'s slot
captures a paren expression written after the word as code, and `formq`'s
captures ANY form — a word stays a word, bound or not; each answers its
capture inside a one-element list, because a captured word or paren
handed back bare re-enters the tape and runs. `raw2q` (the list mode) and
`form2q` (the form mode) put the raw slot SECOND of two and answer both
arguments in signature order, so a row can tell which position a mode
belongs to. core/ts has the list and map modes: `rawlq`, `rawmq` and
`raw2q` are in all three runners, the other three in the Go runner and
the Lean model.

### A pattern that reads a container

`patq` and `tpatq` carry a scalar pattern and a type pattern. Four more
words carry a pattern that reads what a container HOLDS: `mpatq` takes a
map that holds a:1 (an open match), `lpatq` a list of Integers. Such a
pattern judges the value the callee receives, so the kernel EVALUATES a
pending list or map standing at the slot before the pattern reads it —
where it stands, once (`patternOperand`). `rawmpatq` and `rawlpatq`
carry the same two patterns on slots that take a map, a list,
unevaluated: a raw slot is exempt, and its pattern judges what was
written. Each word answers what it was handed. core/ts's patterns
compare a payload by identity and so are scalar only: the four are in
the Go runner and the Lean model.

### A call's arguments

Two words reach what a call keeps of its arguments beside the bindings.
`argsq` answers the ARGS LIST — every argument of the call a body is
running in, named or not, in signature order — and is
`ERROR:fixture_no_args` where there is no call (basic's `args` word
answers `[]` there; the fixture keeps the two apart). `__pa` is the pop
of that list, and of the frame's baseline with it, AS A WORD. No frame
runs it: the kernel's frame close has done the pop itself since
2026-10-08, and the word outlived its use (basic still registers it). It
is in the vocabulary for the dispatch rows that want a word of no
results — and, being a word, a row can call it in a body, where the
frame's close then pops a second time (NUR405).

### The unifier's two words

Unification has no client in a bare core registry (`is`, `case` and typed
defs are basic-layer words), so two fixture words are the door onto it.
Both take two arguments, forward, and sit directly over the kernel's own
unifier — Go `UnifyR`, TS `unify`, Lean `unify`:

| word | returns |
|---|---|
| `unifyq a b` | the PREDICATE: `true` when the two values unify, `false` when they do not |
| `meetq a b` | the VALUE: the unified value itself — the meet of the two — or `ERROR:fixture_no_meet` when they do not unify |

`meetq` is the one that states a rule. `d( 5 6 )` against `Integer`
unifies whether the answer is `5` or `5 tor 6`, so the predicate cannot
tell the right meet from the wrong one; `core/spec/unify.tsv` closes with
the value rows for that reason. (It arrived late: `core/ts` had a flat
predicate and no meet until the unifier was ported, and a question one
engine cannot answer pins a port gap as a language contract.)

A function is equal only to ITSELF, so two `fn( … )` literals alike in
text do not unify (`unify.tsv` pins it). A row that needs one function
twice reaches it through a reference — `name/v` — and one binding read
twice IS one function; `unify.tsv` pins that beside it.

### The equality and order words

The kernel answers four questions about two values, and the language
layer's `eq`, `neq`, `deq`, `cmp` and `tcmp` are thin words over its
handlers. Five fixture words are those handlers with the shipped words'
signature — two operands of any type, both collectable forward, so
`a eqq b`, `eqq b a` and `a b eqq` are one call:

| word | returns |
|---|---|
| `eqq a b` | EXACT equality (`ExactEqual`): the same value — and for a container, an instance and a function, the same ONE |
| `neqq a b` | its negation |
| `deqq a b` | DEEP equality (`DeepEqual`): the two hold the same |
| `cmpq a b` | the order WITHIN A FAMILY (`orderedCompare`): -1, 0 or 1 — or `ERROR:incomparable` where the two share no family |
| `tcmpq a b` | the TOTAL order (`CompareValues`): -1, 0 or 1, for any two values |

`tcmpq` is in all three runners — `core/ts` has the total order
(`compareValues`) — and its rows are in `dispatch.tsv`. The other four
are in the Go and Lean runners only: `core/ts` has neither equality nor
the family order, and their rows are in `divergent.tsv`.

One thing the Lean runner cannot answer, and says so. Exact equality of
two lists, or two maps, is whether they are ONE container. Two that are
not the same value, part for part, are not — deeply equal or not — and
two empty lists are; but of two that ARE the same value the answer is
which store each is — two literals are two, one value handed on twice is
one — and a value of the model has no store. `eqq` there answers
`ERROR:unmodelled` in the Lean runner, and no row sits on it. (A pair is
not a container: it is type content, and two are equal by what they
hold.)

### An enumeration

`enumq [a b c]` is `enum`: the kernel's `NewEnum` over a list's elements,
as the shipped word calls it. The alternatives are the elements in the
order they were written, a repeat kept; a word among them is read as the
atom of its name, so `enumq [q red green ]` needs no quoting inside. A
list that carries a child constraint (`[: T a b ]`) has each element
checked against it first, and the enumeration is refused
(`ERROR:type_error`) where one does not satisfy it. The word is in all
three runners.

An enumeration written in place needs the group — `( enumq [q b a ] )` —
and a `d( … )` cannot hold a group; a row that puts one in a union names
it first (`typeq Color ( enumq [q … ] )`, Go and Lean runners).

### Structure tokens

A few bracket forms assemble a nested VALUE out of the flat token stream, so
a row can hand the step loop the containers and types a parser would have
built. They nest, and they work in `run` and `list` alike.

| form | builds |
|---|---|
| `[ … ]` | an **eval** list — what the parser emits for a `[…]` literal |
| `[q … ]` | a **quoted** list — the same elements with evaluation off |
| `{ … }` | an **eval** map — what the parser emits for a `{…}` literal |
| `{q … }` | a plain map, as a word handler would return one |
| `p( … )` | a paren-EXPRESSION value — the deferred form a map value takes |
| `d( … )` | a DISJUNCT of the listed items (`d( )` is the empty one) |
| `s( ITEM )` | a SPLICE MARKER wrapping the item (see "A splice marker") |
| `g( KIND … )` | a SUGAR MARKER of that kind, with its payload (see "A sugar marker") |
| `r( RECV… . key !. key … )` | a REACH, the parser's dot-access node; `rq( … )` an inert one (see "A reach") |
| `i( PART… )` | an INTERPOLATED STRING: each part a string — literal text — or a `p( … )`, a hole (see "An interpolated string") |
| `x( TAG name: ITEM … CHILD … )` | an XML LITERAL: an element where nothing in it is a hole, the skeleton the engine builds where something is (see "An XML literal") |
| `[: T … ]` | a typed list: the child constraint, then any retained elements |
| `{: T k: v … }` | a typed map: the child constraint, then any retained entries |
| `name: ITEM` | outside a map, a PAIR: the one-key map the parser makes of `name:value` written in a list — a map SHAPE, and in a function's specification a named parameter |
| `fn( NAME PTYPE … RTYPE [ body ] )` | a function value: its parameters in signature order — a name and a type each — then one return, and a boru body. With no parameters at all — `fn( RTYPE [ body ] )` — it is a function that takes nothing. All of them may be collected forward. The types are the seven the notation spells as literals, and `Number` and `Scalar`, so a row can declare a chain of types each above the next. The name `_` is an UNNAMED parameter: its argument is not bound, and enters the frame as a value |

The bare bracket is always the PARSER's form and the `q` variant the
runtime's, because that distinction is load-bearing: the step loop
auto-evaluates a container only when the parser marked it `Eval`, so
`{ a: [ addq 1 2 ] }` resolves to `{a:[3]}` and `{q a: [ addq 1 2 ] }`
stays `{a:[word(addq) 1 2]}`. A row that could not say which it meant
could not pin that rule.

Inside a map the items alternate: a token ending in `:` is a KEY and the
item after it is that key's value, so `{ a: 1 b: [ addq 1 2 ] }` is a
two-entry map whose second value is an eval list. OUTSIDE a map the same
two tokens are a PAIR — `[q n: Integer ]` is a list of one pair — which is
the kernel's `NewImplicitMap`: the map the parser makes of `name:value`
written where no map was opened. All three runners read it. Every bracket is its own
whitespace-separated token — `[1 2]` is not a list, `[ 1 2 ]` is — because
the notation has no lexer and is not meant to grow one.

`(` and `)` stay what they were: the paren MARKER values the step loop
consumes inline, not a container. `p( … )` is the other thing a paren can
be — one VALUE holding a deferred expression, which is what a map value
like `{a: (1 add 2)}` actually is. The two need separate spellings because
the notation has no context to tell them apart, and the distinction is
real: markers are consumed by the step loop, a paren-expr value is
evaluated by whatever consumes the container.

`expected` is the canonical rendering (`core.Canon` / `canon()`), or
`ERROR:<code>` for a row that must raise that BoruError taxonomy code.

### `divergent.tsv` — the parity debt

```
expr	go	ts	note
```

Expressions the two engines answer DIFFERENTLY. Each runner asserts its
**own** column, so both suites stay green while the difference stays pinned:
if either engine moves, its column fails and the row is re-examined rather
than silently re-baselined. Each runner also **fails a row whose `go` and
`ts` columns are equal** — a fixed divergence must move to the spec file it
belongs in, or this stops being an honest debt list. Shrink-only, exactly as
`parser/spec/divergent.tsv` is.

It holds **4303 rows**. 4219 are a mechanism `core/ts` does not have at
all: closures (61 rows, the `afn` fixture — and, for an anonymous
function of no parameters and the application that calls it, the
`afn0q` and `applyq` fixtures; two of them NUR417, pinned as the kernel
has it); driven loops (36 rows, the
`eachq` fixture — eight of them the same loop out of a group and inside one
a waiting word evaluates, where the kernel once stepped the loop's inert
inputs); call regions (26 rows, the `callq` fixture); counted and conditional loops (74 rows, the `forq`, `rangeq` and
`whileq` fixtures — six of them NUR400, a full-stack word ending a counted
loop, and five the index at the edge of the Integer range, two of those
NUR402, all pinned as the kernel has it); break and continue (50 rows, the
`breakq` and `contq` fixtures); the `if` continuation and the plain mark
and move (47 rows, the `ifq` and `replayq` fixtures — three of them NUR400
again); the arity widening of a value call
(4 rows, two of them NUR401, pinned as the kernel has it); and an unnamed
parameter's argument as the frame's own stack data (53 rows — `core/ts`
binds it under the empty name — three of them NUR404, pinned as the kernel
has it — and 3 more for an argument handed through a usurped call), with 11 more that read the args list or call `__pa` from inside a
loop, a region, a branch or a closure; the frame's ENTRY SNAPSHOT, which
ends a body's own definitions with the call (30 rows — `core/ts` leaves
them bound — and 4 more that bind in a round, a region or a branch outside
a function); a function that calls itself last, through a branch (13
rows); the deferred residual of an anonymous function's one bare
container (9 rows); an alias of a binding word in the body of a
function value (6 rows); and the function-spec reader and the definition
install (113 rows, the `fn` fixture and `def` over a function — four of
them a map pattern that is judged when the call completes, five of
them the dispatch order of a pattern against a bare type, four a
keyword slot beside a word bound to a splice, four a function of no
parameters the reader made (three of them NUR417), two of
them NUR409, two NUR410 and three NUR411, pinned as the kernel has it);
two of the four raw-capture slots (94 rows, the `rawpq`, `formq` and
`form2q` fixtures — three of them NUR413 and three NUR414, pinned as the
kernel has it); a pattern that reads a container's contents, with
the evaluation of the pending operand it judges (74 rows, the `mpatq`,
`lpatq`, `rawmpatq` and `rawlpatq` fixtures — two of them NUR413); and a
type a program defines (202 rows, the `typeq` fixture: the alias, the
union, the singleton and the structural type; a slot and a return of a
named type; the dispatch order; a name inside a shape; what the
installer refuses; redefinition and unbinding — one of them NUR418,
three NUR419, six NUR421, six NUR422, four NUR424 and three NUR425,
pinned as the kernel has it — and four a singleton of `none`, which a
union takes for the value); and the nominal newtype (89 rows, the
`refineq` and `tagq` fixtures: the node and its naming, a tagged value,
a slot and a return of a newtype, the meet, a tagged value as a type's
body — five of them NUR426, six NUR427, seven NUR428 and four NUR429,
pinned as the kernel has it — and three an anonymous newtype as a
condition); and the complement of a type (82 rows, the
`notq` fixture: the complement and its meets, a named complement, a slot
and a return of one — two of them NUR411, two NUR430, three NUR431,
four NUR432 and eight NUR436, pinned as the kernel has it); and the
bounded scalar (111 rows, the `gtq`, `gteq`, `ltq`, `lteq` and `betweenq`
fixtures: the constructors and what they refuse, the meet with a value,
with another bounded scalar and with a type, the complement within the
base, a named one at a slot and a return — two of them NUR411, one
NUR421, four NUR433, six NUR434 and four NUR435, pinned as the kernel
has it); and the declared predicate (149 rows, the `fnpredq` fixture,
with `tagq` for its typed bind: the type and its members, the verdict's
conventions, the one-value application, a slot and a return, a predicate
inside a shape, the bindings a run is made against, a function put to a
predicate — four of them NUR437, two NUR438, five NUR439, six NUR440,
three NUR441, four NUR443 and fifteen NUR448, with one NUR421, one NUR426
and two NUR435, pinned as the kernel has it); and a
type that sits directly under Function (9 rows — four of them NUR442,
pinned as the kernel has it); and the function shape (123 rows, the
`fnsig` fixture: the shape and its print, the variance rule, a named
shape at a slot and a return, a pattern in a shape and against a
function's, a union against a shape — five of them
NUR444, nine NUR445, nine NUR446 and six NUR447, with two NUR425 and
one NUR432, pinned as the kernel has it); and a map pattern's field that
names a type a program defined (18 rows, the `fn` fixture — two of them
NUR425 and one NUR427); and the record type (63 rows, the `recq`
fixture: the type and its fields, a record against a record, the record
as a value that meets nothing else, a named record at a return — four
of them NUR454, pinned as the kernel has it); and `make` (78 rows, the
`makeq` fixture: a record instance from a map, from a list of values
and from a list of field maps, what is refused, a field's value made to
its type, the conversions, a newtype as the target — five of them
NUR450, two NUR451, two NUR453 and two NUR454, pinned as the kernel has
it); and the options type (59 rows, through `makeq Options`: the type,
its meet with a map — the check, the defaults filled — with `Map`, with
another options type, a union as a field, a named one at a slot and a
return and as a record's field — five of them NUR456, pinned as the
kernel has it); and the class (115 rows, the `classq` and `subq`
fixtures: the class as a nominal type, an instance made from a map —
its defaults, what is refused, a field's value, a default of a declared
type — an instance against its class, at a slot and a return, its
identity, a class that extends a class, a name bound under a class, a
class bound as a value and the name that reserves, and a class copied
under another type name — one of them NUR453, two NUR456, one NUR457,
one NUR458, three NUR459 and seven NUR460, pinned as the kernel has
it); and the table type (71 rows, the `tableq` fixture: the type and
its print, a table against a table and against everything else, a named
one at a slot and a return, a table made of rows — what a row is,
what is refused, a field's value — and a table type as the source of a
record — six of them NUR461 and eleven
NUR462, pinned as the kernel has it); and a typed list as `make`'s
source (9 rows: the rows of a table, one row, a record's values); and
types that differ only in the order of their fields (13 rows: a union
of two records, options types or tables — eight of them NUR463, pinned
as the kernel has it); and the surface (76 rows, the `surfq` and
`exposesq` fixtures: the contract and its print, a type that exposes
one — what satisfies an operation, what is refused — a surface against
a value and a type, at a slot and a return, a surface under a plain
name and installed from one, a surface written out against a union and
a complement, a type named after it exposed the surface, a surface in
an operation's pattern, and a schema that is a typed container — seven
of them NUR465, pinned as the kernel has it); and generic schemas (65
rows, the `genq` and `ofq` fixtures: type parameters and the constructor
that takes them, a schema instantiated — what an argument is, where it
stands — a schema and its instantiations against a value and a type, an
instantiation made once, and parameters set aside while a constructor's
arguments run — one of them NUR466, two NUR467, one NUR468 and three
NUR469, pinned as the kernel has it); and a type parameter's bound and
default (81 rows, the `extendsq` and `defaultq` fixtures: the spec an
entry builds, the bound checked when the schema is instantiated, a
default that fills a missing argument, a bound that names an earlier
parameter, what an entry may be, a spec as a value, a parameter read
while it is bound — what it admits, and under what it sits — and a
class as a type argument — four of them NUR466, three NUR470, four
NUR471 and five NUR473, pinned as the kernel has it); and a deferred
instantiation (47 rows, through `ofq`: what defers one and what it is
as a value, a deferred instantiation made when its schema is
instantiated — the inner schema's arity and bounds asked then — a
schema that names itself, with its own arguments and with others, and a
schema no program named — three of them NUR466 and four NUR475, pinned
as the kernel has it); and a schema's arguments inferred from a value
(50 rows, through `makeq` and `tagq`: what a value is evidence of, a
typed container's elements, evidence from several places, what cannot
be inferred, a default and a bound, and which operand is the target —
five of them NUR476, two NUR477 and two NUR478, pinned as the kernel
has it); and the type of the types under a bound (49 rows, through
`ofq Type`: the type and what a bound may be, its members — a type
within the bound, and nothing else — two of them against each other,
a name bound to one, a bound written as a name and as an evaluated
type — two of them NUR479, three NUR480, four NUR481 and three NUR482,
pinned as the kernel has it); and a schema of a function shape (36
rows, through `genq … fnsig` and `ofq`: the schema and its
instantiation, a function against the instantiation, the schema's bare
name, an argument that can fill a slot, a function shape as a field
of a record or a class schema, and a slot's node as a placeholder by
what it is — one of them NUR445, three NUR466, one
NUR468, five NUR483 and two NUR484, pinned as the kernel has it); and a
generic function (69 rows, through `genq … fn`: the call's inference
and what the body reads through the parameter, evidence from a typed
container and evidence that disagrees, a parameter with no evidence, a
bound and the declared returns, the plan's probe at a parameter's slot
and the order the signatures are tried in, a function value that was
never bound, a type shape a function leaves, and an argument at a
typed-container slot — one of them NUR471, one NUR476, four NUR485, one
NUR486, three NUR487, two NUR488, three NUR489, five NUR490 and four
NUR492, pinned as the kernel has it); and the reader's pair (61 rows,
through `fn`, `fnsig`, `recq`, `classq` and `makeq`: a pair as a named
parameter beside the word that spells it, a type that is a typed
container, a map shape, a value or a union, an optional parameter typed
by a union, a type written as an expression and run, a named return, a
type the reader does not know, a named slot that is a typed container
of a type parameter, a type declared as a pair, and a pair as a
constructor's operand — three of them NUR493, two NUR494 and four
NUR495, pinned as the kernel has it); and a parameter's slot of an
options, a record or a table type (71 rows, through `fn`: a parameter
declared `Options` and what it takes, an argument at an options slot
arriving with the defaults it left out, the same parameter without its
name, a record type named and unnamed, a table type and the types under
a bound written in place, an expression with no name before it, and
what is a `Type` — a pair, and a map of types — one of them NUR409, one
NUR454, one NUR456, five NUR496 and seven NUR497, pinned as the kernel
has it); and a bound that holds its own parameter (28 rows, through
`genq` over a record and over `fn`: an F-bound kept as written, the
parameter inside it admitting what the parameter admits — at `of`, at
`make`, at a generic function's slot and in a typed list of the
parameter — to any depth, with a default, after another parameter, and
in a union inside the container); and an atom in a specification (19
rows, through `fn`, with one of `ifq`: an atom with no name before it —
a slot that captures the word written there, or a keyword slot where the
atom names no type — a keyword between two parameters, the pair
`name: Type/q`, and an atom as a condition); and macros (87 rows, the
`macq` and `mexq` fixtures: a macro applied to the forms after its word
— what a form is, where the scan stops, an operand as code — the
template and its escapes, the scope they are resolved in, hygiene and
the remembered expansion, a container the template wrote, a macro as a
value, `macroexpand`, and a macro and a function of one name — five of
them NUR500 and four NUR502, pinned as the kernel has it); and sugar
markers (97 rows, through the roles bound to `afn`, `genq`, `ofiq` and
`defaultq` and the fixtures only the Go and Lean runners have: the arrow
and its fold, a type bound, a generic's use, and its head — read by a
function with a keyword slot for the `gen` word, as the shipped binder
reads it — a keyword that names a bound word (five rows), a marker at a
slot that captures what is written, in a type slot, in a body, a
closure, a macro's template, a branch and a loop, as an inert value a
region is handed, and a container that holds only a marker — three of
them NUR503, pinned as the kernel has it); and reaches (97 rows, the
`dot` and `dotr` fixtures: a reach run as its chain — a name as a key,
a computed key, a strict step — in a word's window, where it is no
boundary; a function reached through a dot — not called in the reach's
group, called where the group collapses, a property where it takes
nothing, a call head in another word's window — the marker after a
reach, a modifier's operand, a dotted type in a specification, and what
a reach names for a closure — four of them NUR504, pinned as the kernel
has it); and an interpolated string where only the Go and Lean runners
have the word beside it (15 rows: at a slot that captures what is
written, in a closure, a region, a branch, a loop — with the signal a
hole lets out — as a reach's computed key, and in a parameter's type
slot), with 6 more for a tagged value written into a template — the tag
chooses how — and one for a splice that holds a reach, fired; and the
two equalities, the negation and the order within a family (304 rows,
the `eqq`, `neqq`, `deqq` and `cmpq` fixtures over the kernel's own
handlers — among them what the kernel does with a typed container
(NUR393), with a number under a newtype of `Number` (NUR505), with
two values under a newtype of `Scalar` (NUR506) and with a bare type
under `String`, `Boolean` or `Atom` (NUR507), each pinned as the
kernel has it); and an enumeration where only the Go and Lean runners
have the word beside it (119 rows: bound to a name, as the type of a
slot, a typed bind, a field and a container's child, as a union's
alternative, inside a complement, as an options field, and under the
equalities — among them an enumeration that
holds a list, NUR508, pinned as the kernel has it); and an XML literal
where only the Go and Lean runners have the word beside it (33 rows: a
signal a hole lets out, a loop, a closure, the element under the
equalities and as the type of a slot); and a Float where only the Go
and Lean runners have the word beside it (246 rows: `make` — a text read
as a Float, the forms Go's float reader takes; a text read as an Integer
through one; a Float's own text; a Float under a newtype and as a
record's field — a Float as a parameter's pattern and as a return, a
bounded Float, a declared predicate over a Float, and a NaN, the
infinities and the two zeros under the equalities, the order, the
unifier and in an enumeration — among them a bounded Float's membership
asked of the total order (NUR512), `make Number` of a text that names a
Float (NUR513) and an enumeration that holds a NaN (NUR508), each
pinned as the kernel has it); and resources (101 rows, through `makeq`
and `tagq` over the two resource types a registry is given: what `make`
builds and refuses, an instance under the equalities, the order and
the unifier, as a slot's and a return's type, the typed bind, a newtype
of one, and an instance written as a declaration — among them a
Resource that meets `Entity` and is retagged into one by a typed
container, NUR515, pinned as the kernel has it), with 16 more for a
plain container at a typed-container SLOT, which binds its meet with
the slot — a member tagged where the child is a newtype over its type;
and `make` as the shipped word has it (95 rows: which of the six
handlers takes the operands, a Node type as the target, and the
three-operand form with an options map — the `base` option and each
type's base value, how the operands are sorted — among them a source
that changes roles with the target, NUR517, a resource type read as the
source, NUR518, and a root type replaced by the operand after it,
NUR519, each pinned as the kernel has it), with 15 more for a generic
record schema at a `Map` slot (NUR520, pinned as the kernel has it), a
generic schema as an Ideal target, and an error raised inside a type
parameter's entry; and the flexible containers (161 rows, the `flexq`
and `nodeq` fixtures: the two conversions and `make`'s, identity and the
two equalities and the order, the unifier, a slot and a return, `make`
of a flexible source — among them the options form that converts
nothing, NUR525, the kind of container a flexible one is met into,
NUR523, a newtype child that leaves a flexible list's members
alone, NUR524, and a default the unifier hands out as the type's own
container, NUR521, each pinned as the kernel has it, and 13 for the
readers that take one — `make`'s options, `gen`'s parameters, `of`'s
arguments — a typed map copied as it is read, and a resource's instance,
which is no mutable default), with 15 more for a default that is
mutable handed out fresh, 14 for an instance's field
read through `dot`, and 6 for a record or an options pattern that waits
for a pending operand; and a path (124 rows, `makeq Pathon` with an
options map: the parse, the print, the natural path order, a path with
no equality of its own in a bare kernel, the unifier, a singleton of a
path, and a path as text); and the stores (103 rows, the `ctxq`, `ssetq`,
`sdelq`, `sgetq`, `smapq` and `skeysq` fixtures: the root context, a
write and a delete, the copy-on-write write that a handle does not see
and a second write through a nested handle that is lost — NUR526, pinned
as the kernel has it — the climb through the stores a store is held in,
which constructs keep their writes — a macro's expansion and the tokens
a word runs among them — a store as a value, and a store as a default
handed out fresh, what it holds copied with it).
Forty-four are a difference in
a mechanism both have:
`core/ts` puts a list argument's quoted BINDING in the args list, where
the kernel puts the argument (two rows), and hands a waiting word the
paren expression a name is bound to as code, where the kernel runs it as
the group it is (one), and leaves a splice marker written as a map
member unfired, where the kernel fires it in the member's region (two),
as it leaves a function of no parameters written there uncalled (one)
and a sugar marker written there unlowered (one) and a template
written there unevaluated (one), and prints a template's hole with no
tokens as `${}`, where the kernel prints nothing for it (one); and it leaves the
marker written after a group in a window where it stands — where the
kernel takes it off and quotes what it qualified (three) — and does not
find a reach equal to itself (one);
and its type-arg slot refuses a PAIR, which the kernel takes as the map
shape — the type — it is (three);
and it collects the result of a function word of no parameters written
after a collecting word, where the kernel's forward barrier refuses it
(one); and it puts a union of functions that print alike in order where
it is stepped, where the kernel finds the ordered union "unchanged" and
leaves it as written (three, NUR449); and it orders two unions handed
to a word as each was WRITTEN, where the kernel orders the reduced
unions — so two of the same alternatives tie there and not here (four);
and it sizes a typed map by the entries it retains, where the kernel
sizes it as it is read, a key written twice counted once (two);
and it meets an enumeration with `Any` as the enumeration it was
written as, where the kernel answers the plain, sorted union (two);
and of XML: it has no rule for two elements, which the kernel unifies
— and takes for one alternative of a union — where they are equal as
elements (six), adds an empty text node for a hole that leaves the
empty string (one), writes a typed list a hole leaves as text where the
kernel takes its elements (one), prints an attribute's hole with no
tokens as `${}` (two), leaves a skeleton written as a map member
unbuilt (one), and compares two skeletons as they are written — where
the kernel compares its own print of each, so that two with a nested
element are two values and one with empty literal text is not the one
without (four, three of them NUR511); and it answers the type `FlexMap`
for a plain map met with it, where the kernel's flexible type is nominal
and refuses the map as it refuses a list (one).
Five are a rendering: a splice marker left on the stack prints as each
engine's own debug dump (NUR416), and a function written into a template
— a string's, or an XML literal's — is each engine's own summary of it:
the kernel's has the function's name (two). Two are a diagnostic: the kernel reports a
void argument of the word named `def` as `def_error`. **Ten are the only
rows where the Lean specification agrees with the `ts` column.** Five are
NUR423: a union met inside a typed container comes back from core/go as
the type's zero, where `core/ts` and the specification answer the meet.
Two are
NUR407: core/go's tail-call elision changes the answer of a callee that
unbinds its own parameter, and `core/ts`, which only nests, gives the
nested answer — `TestCoreSpecTailCallsUnobservable` in `core/go` runs every
row of the corpus with elision off and holds exactly those two to it.
Three are NUR412: core/go reads an all-unnamed function value's stack
arguments bottom-up, against the one argument rule that `core/ts` and the
specification both state. One
is a
recorded kernel defect pinned as the kernel has
it — NUR392, an unmatched `(` in a function's body — where `core/ts`
refuses what Go lets through. The other 22 are what a Go-against-TS search
of the fixture words, and the review of the port, found once the engine
half had closed, each named in the file: the forward barrier's commit half
(a `/u` word included), a type-arg slot that plans a word, the re-dispatch
of a collection the run's end finds unfilled, a function value that parks,
a frame's residual stepped again, a `/uv` word in a boru-bodied call's
window (two rows, on NUR390's accident), a failed plan retried from the
stack (three rows, on NUR398), and one asymmetry in the `undef`
fixture. 135 were measured on 2026-08-08,
none of them visible to the 1808-row engine crossdiff; the file grew to 219
as the Lean model's differential search, the `d( )` / `[: ]` / `{: }`
forms, the `/v` and `/u` modifiers, `afn` and `eachq` opened new surface,
and both halves of the port closed on 2026-11-27. 66 rows went when
`core/ts` gained a real unifier (the meet, not a flat predicate), Go's
canonical form for a resolved disjunct, the whole builtin type table, and
leaf-name rendering of a function's types. 99 went with the ENGINE: the
call frame and its return check, a function value standing in the program,
the `/v` and `/u` modifiers and the function identity a reference carries,
the `end` word, an unquoted list binding, and an unmatched `(` at the top
level and in a container. Of the original 135, the last two went
together: both `boomq { a: ) }` rows were filed under the strict forward
barrier and were really a different defect — core/ts resolved a map
argument's values through `resolveWordsDeep` where Go runs each one as a
PROGRAM, so a value that could not run was carried into the consuming word
instead of faulting from inside the map. `design/CORE-TS-DIVERGENCES.1.md`
has the root causes; the headline is that one class produces a WRONG ANSWER
rather than a wrong error (`7 8 addq ( ) ( 5 )` is `15 5` in Go and `7 13`
here), and the largest class is the strict forward barrier that `core/ts`
does not implement at all.

How they were found is the reusable part. `core/ts` was at 88.2% coverage
against `core/go`'s 100%, and the parser half of this programme had already
established that **an uncovered branch in one port is where a divergence
hides** — nothing has ever compared the two engines there. Sweeping each
uncovered region produced 139 candidate expressions, of which **135 diverged**.
Pinning them took `core/ts` from 88.20% to 90.71% without a line of new
engine code, and the same sweep run to its end took it to **99.58%** —
finding, among others, that `/q` word capture is conditional on the slot
type, that an unfilled forward marker was escaping as a program result,
and that check mode's undefined-word placeholder was being stepped past
before anything could consume it.

## What is deliberately absent

Rows for the 22 defects in design/legacy/CORE-GO-TS-DEFECTS.0.ignore are **not** here
yet. They would fail today — several on both engines — and a corpus that
ships red is a corpus people learn to ignore. That document lists each one
with the row text that catches it; the rows land with the fixes.
