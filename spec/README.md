# spec — the Lean specification of the boru kernel

A machine-checked description of **the core** — the interpreter kernel in
[`core/go`](../core/go): values, the type lattice, canonical rendering,
the total order, unification, signature matching and the step loop.
Nothing above the kernel is here: no word library, no parser, no checker.

The specification is three things at once, on purpose:

- **a definition** — each kernel mechanism is a total Lean function, so
  "what does the kernel do with this tape" has one answer you can read;
- **a third implementation** — the model is executable, and is held to
  the same parity corpus ([`core/spec`](../core/spec)) that `core/go` and
  `core/ts` are held to, through a runner of its own;
- **a place to prove things** — the lattice is an order, the argument rule
  is one rule at every arity, the total order is total.

## Layout

| File | What it defines |
|------|-----------------|
| [`Boru/Core/Lattice.lean`](Boru/Core/Lattice.lean) | the type lattice over any declaration table: conformance, chains, common ancestors, bare-name and path resolution |
| [`Boru/Core/TypeTable.lean`](Boru/Core/TypeTable.lean) | the kernel's builtin table — **generated** from `core/go/typetable.go` |
| [`Boru/Core/Number.lean`](Boru/Core/Number.lean) | BigDecimal and binary64, exact, with their source forms — and a text read as a Float, as Go's `strconv.ParseFloat` reads one |
| [`Boru/Core/Value.lean`](Boru/Core/Value.lean) | the value universe: what a tape holds |
| [`Boru/Core/Canon.lean`](Boru/Core/Canon.lean) | the canonical source form of a value |
| [`Boru/Core/Compare.lean`](Boru/Core/Compare.lean) | the one total order; a disjunct's canonical alternatives |
| [`Boru/Core/Equal.lean`](Boru/Core/Equal.lean) | the two equalities — exact and deep — and the order within a family |
| [`Boru/Core/Unify.lean`](Boru/Core/Unify.lean) | unification — the meet of two values — the oracle it asks where a declared predicate stands, and the rule a function satisfies a shape by |
| [`Boru/Core/Truth.lean`](Boru/Core/Truth.lean) | the one truthiness rule |
| [`Boru/Core/Match.lean`](Boru/Core/Match.lean) | the binding store, slot admission, the plan: which signature a call takes and where its arguments come from |
| [`Boru/Core/Error.lean`](Boru/Core/Error.lean) | the error the kernel raises: a taxonomy code and a detail |
| [`Boru/Core/Macro.lean`](Boru/Core/Macro.lean) | a macro's expansion: the template a body leaves, its `unquote` and `splice`, the fresh names its own binders are given, the remembered expansion, and `macroexpand` |
| [`Boru/Core/Sugar.lean`](Boru/Core/Sugar.lean) | sugar markers: the role table the host fills, and what a marker of each kind lowers to |
| [`Boru/Core/Engine.lean`](Boru/Core/Engine.lean) | the step loop |
| [`Boru/Core/FnSpec.lean`](Boru/Core/FnSpec.lean) | a function's written specification read into signatures, and the install that compiles it under a name |
| [`Boru/Core/TypeInstall.lean`](Boru/Core/TypeInstall.lean) | a type a program defines: the alias, the minted node, the installer's checks |
| [`Boru/Core/Infer.lean`](Boru/Core/Infer.lean) | what a type parameter stands for, inferred from values: the evidence a value gives, and a generic function's call — what it infers from its arguments and binds for the body |
| [`Boru/Core/Generic.lean`](Boru/Core/Generic.lean) | generic schemas: a `gen` list's entries, a parameter's bound and default, what an argument is, where it stands, the instantiation — deferred, and of a schema that names itself — and the inference of a schema's arguments from a value; of a record, a class and a function shape; and the generic function a `gen` before `fn` makes |
| [`Boru/Core/Make.lean`](Boru/Core/Make.lean) | `make`: a record instance, an options type, a class instance, a table, the conversions, a newtype as the target |
| [`Boru/Core/Theorems/`](Boru/Core/Theorems) | what is proved |
| [`Boru/Corespec/`](Boru/Corespec), [`Corespec.lean`](Corespec.lean) | the corpus notation, the fixture words, and the runner |
| [`COVERAGE.md`](COVERAGE.md) | which kernel mechanisms are specified, and which are not yet |

## How it is checked

```bash
make -C spec check     # verify-typetable + build + corpus
make -C spec fuzz      # differential search against core/go
```

**`build`** type-checks the model and every theorem. There is no `sorry`.

**`corpus`** runs every row of `core/spec/{canon,data,dispatch,unify}.tsv`
on the model and compares the result with the row's `expected` column —
the third runner of the corpus, sharing no code with the other two. It
also reports, for `divergent.tsv` (where `core/go` and `core/ts`
disagree), which engine the specification sides with — `core/go` on all
but ten rows today, which are three recorded kernel defects the
specification does not reproduce (NUR407, NUR412, NUR423).

**`verify-typetable`** regenerates `TypeTable.lean` from the Go table and
fails on any difference: the specification's lattice is the kernel's.

**`fuzz`** generates random programs over the fixture vocabulary, runs
each on the model and on `core/go` (through `TestCoreProbe`), and prints
every disagreement. It is a search tool: agreement proves nothing, a
disagreement is a concrete expression where model and kernel part ways.

### What the theorems are, exactly

Two kinds, and the difference matters:

- **General theorems** (`conformsTo_refl`, `conformsTo_any`, …) hold for
  every table and are proved by ordinary proof, checked by Lean's kernel.
- **Finite theorems** — every statement about the builtin table, and
  every statement that runs the machine — quantify over a stated finite
  domain and are discharged by `native_decide`: evaluated by Lean's
  compiler rather than reduced in its kernel. They are exactly as
  trustworthy as the compiler, and they are statements about the stated
  domain only. `arity3_splits` says the four splits of a three-argument
  call agree for every choice of three operands **from its operand
  set** — it is a checked instance family of the rule, not a proof of the
  rule for all tapes.

Making the machine reduce in Lean's kernel (it is blocked today by the
string functions `TypeId` leans on) and proving the argument rule for
all tapes are the next steps on this side; `COVERAGE.md` lists them.

### Where the specification and `core/go` differ

Nowhere that has been compared. The specification states the contract and
`core/go` meets it on every corpus row and every program the search has
drawn. (The one difference there was — `core/go` rendered an open-paren
marker as nothing, which `core/spec/divergent.tsv` had adjudicated against
it — was fixed in the kernel.)

Four kernel defects were first written down here — the model reproduced
them because the kernel had them, and each was recorded in
[NUR.md](../NUR.md) (NUR385–NUR388). All four are fixed in the kernel and
the records closed: the model now states the rule, and the rows that pin
each fix are in `core/spec` under the record's number.

Fifteen more are open, and the model reproduces them until they are ruled
on: a `/uv` value is not collected by a waiting word as a `/v` value is
(NUR390); a word with more than one definition is not equal to itself
(NUR391); an unmatched `(` is refused at the top level and in a
literal but collected as a value in a loop's body (NUR392); a function
that is a function body's only result is refused as an uncalled call
(NUR396); a word defined in boru is not retried from the stack when
its forward plan fails, where the same function as a literal is (NUR398);
a full-stack word in a counted loop's body takes the loop's mark with the
stack it replaces, and the loop ends there (NUR400); a function value
planned again for a wider overload that does not fill drops the argument
it had collected (NUR401); a counted loop's index wraps past the
Integer range, so an exhausted range starts over from the other end
(NUR402); and the values a function of unnamed parameters may leave
beneath its returns are counted, not identified, so a value its body
computed is dropped in a consumed argument's place (NUR404); and the
retired frame-pop word `__pa`, still registered, pops a frame's state a
second time when a body calls it (NUR405); a frame's close takes its own
names off by count, so a body that unbound its parameter unbinds the
caller's binding of that name (NUR406); and a frame whose body names no
binding word records nothing to undo, so what it binds by another route
outlives the call (NUR384); a parameter written without a name is read by
a shorter list of forms than a named one (NUR409); `?` on a parameter
whose type has no base value adds no signature and says nothing (NUR410);
and a name bound to a union or a typed container, used as a declaration,
constrains nothing (NUR411); `/u` does not carry a signature's
raw-capture slots with the parameters it reverses (NUR413); a paren
expression that arrives at a waiting word is captured by the signature,
not by the slot it arrives at (NUR414); the binder that takes a splice's
marker is known by its name (NUR415); a splice marker's canonical form is
the engine's debug print (NUR416); an unapplied function of no parameters
is called or kept by where it came from (NUR417); and of a type a program
defines: unbinding it
does not release its name (NUR418); a pending operand is not evaluated
for a slot of a named type as it is for the same shape written in place
(NUR419); an omitted parameter of a named type is given its type's base
value without the type being asked (NUR420); a singleton or structural
type passes for a value at a slot of the type it sits under, and is read
as zero (NUR421); the meet of two named types depends on their order
(NUR422); `true`, `false` or an unbound name written after a word is
not claimed by a slot of a named type that admits it (NUR424); and a
typed container over a singleton's name, written as a declaration, keeps
the name unresolved and admits nothing (NUR425); and of a newtype: a
value tagged with one unifies with any value of a type above it
(NUR426); a plain value unifies with a newtype only at the newtype's
exact base (NUR427); a value tagged with a newtype of a type above its
own prints as the engine's debug dump and is no longer of its own type
(NUR428); a type defined under List, Map or None is true as a
condition, where the builtin is false (NUR429); and of a complement: two
complements have no meet of their own (NUR430), the complement of a
literal refuses its literal's whole type at the type level (NUR431), a
name inside a complement is neither resolved before unification nor
rendered as source (NUR432), and the complement of a type directly under
`Any` is `Never` (NUR436); and of a bounded scalar: the comparison words
build it over the bound's type and drop the type they were given
(NUR433); it passes for a value of its base, and is read as zero
(NUR434); and a named one does not meet a union or a complement that its
bounds meet (NUR435); and of a declared predicate: a Boolean verdict is
taken for a value wherever the input type admits a Boolean, so a
predicate over `Any` admits everything (NUR437); the predicate's output
is used by a unification and not by a parameter or a return (NUR438); an
error in its body is a silent "not a member" (NUR439); inside a union or
a typed container it is not asked at a parameter or a return (NUR440);
its type's name is taken for a function's, and cannot be redefined
(NUR441); a type that sits directly under `Function` cannot be bound
to a name at all (NUR442); an atom that names a type is taken for the
type only where the type is a predicate (NUR443); and a value tagged
with a predicate type is put to its predicate again wherever it meets a
type above it, and passes a bounded scalar whatever its bounds (NUR448); and of a function shape: it has no canonical form, and prints as the raw dump of its
fields (NUR444); its meets with a type are not the lattice's — an
unnamed shape has none with itself (NUR445); `def name shape` binds
nothing and removes a definition (NUR446); and its rule does not read a
function's own pattern, so a function that takes one value passes for
one that takes the whole type (NUR447); and two unions are taken for
the same where the engine prints them alike, so a union of functions of
the same parameter types is never put in order (NUR449); and of the
record type and `make`: `make` reads a type handed as its source by the
node above it (NUR450); a record's newtype field leaves a plain value
untagged (NUR451); a number field refuses what every other scalar field
converts (NUR453); and a record type has no members but at a parameter
and a return — the instance `make` built is not one (NUR454); and an
options field is a default wherever it is not a bare type, so a union
of literal values, a bounded scalar and a typed container constrain
nothing but the value's family (NUR456); and of the class: two
instances of equal fields do not unify (NUR457); a newtype field given
a plain value holds the newtype, and the value is gone (NUR458); a class
copied under another type name keeps the original's identity, so the
typed bind takes one's instance under the other's name though it is no
member (NUR459); and every binding renames a class, a function's
parameter included, and reserves the name it gives (NUR460); and of the
table type: its canonical form is the empty list, and it is read as one
where rows are asked for (NUR461); and it has no members where its type
is asked — the table `make` built of it among them (NUR462); and a
record, an options and a table type are equal to another of the same
fields in any order, so a union keeps one of the two, though order is
part of what they are (NUR463); and of the surface: one no program
named prints as a dump with an address in it (NUR464, written here as a
fixed text); and a surface asks only its conformance set of whatever it
meets, so it has no meet with `Any` (NUR465); and of generic schemas:
one no program named prints as a dump of its payload (NUR466); every
instantiation of a class schema has the schema's class identity, so two
of them unify (NUR467); a type parameter inside a map shape is not
substituted (NUR468); and an instantiation is remembered by the text of
its arguments, so what `Schema of [args]` is can depend on what ran
before it (NUR469); a parameter's bound is satisfied by an argument
that merely overlaps it (NUR470); a bound that names an earlier
parameter is not that parameter's argument (NUR471); two parameters
have a meet one way round and none the other (NUR473); and a schema no
program named cannot be found again from its instantiation, so `Self of
[...]` inside one reads no arguments (NUR475); a schema's argument is
inferred as the node the value sits at — a String's leaf, a type's
parent (NUR476) — and from a map alone (NUR477); and `make` takes a
schema met as itself for its target only where it is written first
(NUR478); and of `Type of [B]`: a name bound to one admits no type
(NUR479), `Any` has no meet with it (NUR480), a bound written as a name
carries its content where the evaluated type does not (NUR481), and a
named type with a rule is not within the types under itself (NUR482);
and of a schema of a function shape: a slot takes only an argument with
a node (NUR483), and the schema's bare name admits nothing (NUR484);
and of a generic function: evidence that disagrees binds the parameter
to the type `Disjunct`, of which nothing the call was made on is a
member (NUR485); a slot of a parameter with no bound refuses a type
(NUR486); a parameter with no evidence is not bound, and its default is
never used (NUR487); a function value that was never bound is applied
without its type parameters (NUR488); and a signature with a
parameter's slot is tried before every other, a more specific one
beside it never reached (NUR490); and of every function: a type shape
a body leaves is resolved after its frame has unbound what it names
(NUR489), and a typed container handed to a typed-container slot
arrives without its members (NUR492); and of a function's
specification: a function shape, or a schema of the function's own type
parameter, written as a parameter's type is a slot of `Any` that
constrains nothing (NUR493), and gives a generic function no evidence,
as a map shape of its parameter gives none (NUR494); and an optional
parameter typed by a union keeps one alternative of it (NUR495); and
of a parameter's slot: a parameter of an options or a record type is
one slot with a name and another without — the defaults filled, a
record's maps taken, only with one (NUR496) — and a parameter declared
`Options` takes whatever sits at `Map` and is not a bare node, a type
written out among it, which a return declared `Options` refuses
(NUR497); and of a macro: a container its template wrote comes out of
the expansion plain — not evaluated where the same literal written
there would be, and not typed (NUR500) — and a macro defined over a
function of the same name is applied through the function's signature
where its word is stepped (NUR502); and of a sugar marker: a list or a
map whose only token to evaluate is a marker is put to a parameter's
pattern unevaluated, where the same container holding the group the
marker lowers to is evaluated first (NUR503); and of a reach: a dotted
type is a parameter's type where it is the parameter list's own element,
and among the returns — or as the value of a parameter's pair — is read
as `Any` and checks nothing (NUR504); and of the equalities: two typed
containers are exactly equal where their child constraints are, whatever
each retains, so they are one alternative of a union — and a union that
resolution left "unchanged" by that equality is left as it was written
(NUR393); a number is read by the leaf its type sits under, so under a
newtype of `Number` itself an Integer is read through a Float and a
Float as zero (NUR505); and two values under a newtype of `Scalar` are
equal, and ordered, by the engine's print of each (NUR506); and a bare
type whose parent is `String`, `Boolean` or `Atom` is read as that
family's zero value, so a newtype of `String` is equal to the empty
string (NUR507); and of an enumeration: one that holds a plain list or
map is sorted and loses its repeats, where every other keeps the order
and the repeats it was written with (NUR508); and of XML: the `Node`
type admits a list and a map and not an element, though `Xml` sits
under it (NUR509), and the type `Xml` sorts after its own elements,
where every other type sorts before its values (NUR510); and an XML
skeleton that holds a nested element is equal only to itself, where two
written the same with none are one value (NUR511); and of a Float: a
bounded scalar's membership is asked of the total order, so a NaN is a
member of every `gt` and the negative zero no member of `gte 0.0`
(NUR512); `make Number` of a text is always an Integer, a fraction cut
(NUR513); and an enumeration that holds a NaN is sorted and loses its
repeats, the NaN being equal to nothing (NUR508 again); and of a
resource: a `Resource` instance meets `Entity`, the type under its own,
and a typed container of `Entity` retags the Resource it is handed into
an Entity that has a Resource's fields (NUR515); and of `make` with an
options map: a source that looks like a type changes roles with the
target (NUR517), a resource type is read as the source and refused
(NUR518), and a root type — `Any`, `None`, `Never` — is replaced by the
operand after it (NUR519); and of a slot: one of `Map` takes a generic
record schema, which is a type and no map (NUR520); and of the flexible
containers: the unifier fills an options type's field with the type's
own mutable default, where a slot hands out a fresh one (NUR521);
`FlexList` and `List` have no meet, though one is under the other
(NUR522); the unifier hands back a plain container, a new flexible one
or the very one, by the arm (NUR523); a typed-container parameter whose
child is a newtype leaves a flexible list's members untagged (NUR524);
and `make` with an options map converts nothing (NUR525); and of the
stores: a store's write is copy-on-write, so a handle does not see its
own write and a second write through a nested handle is lost (NUR526);
and a store is refused the write that would make it hold itself by its
layers alone, so the context is written into a store it holds through an
older handle, or from the layer a program runs in (NUR539).
Five more
are recorded and not modelled: a type bound under a newtype is retagged
into a node that prints as the type that went in (NUR516: the fixture
declines it); `make Integer` of a text that reads as a
Float with no whole part within 64 bits is the processor's answer
(NUR452); a value of a predicate type is printed by the engine's debug
print, which for an atom and for a String that needs an escape is no
source (NUR514: the fixture declines both); a type parameter whose
bound reaches the parameter itself with no container in between — the
parameter, a union or a complement of it — ends the kernel's process
where the bound is asked: a question with no end, which the model does
not ask (NUR498; a bound that holds its parameter inside a typed
container, `T extends [:T]`, is specified); and a macro that applies itself inside an escape
of its own expansion ends the kernel's process, descending without a
bound (NUR501). And on five the specification
states the rule where the kernel departs from it, with no row to pin
them: a predicate's verdict memo hands a repeated candidate back as
itself (NUR455); a function called between `gen` and its constructor
takes the pending type parameters (NUR472); a schema whose body
instantiates itself with a growing argument never ends in the kernel,
where the model bounds the descent and refuses (NUR474); a type
parameter bounded by `Any` or `None`, beside an `Any` slot of another
signature, crashes the kernel where the function is defined, where the
model orders the signatures and answers (NUR491); and the fresh names a
macro's hygiene gives several binders are numbered in an order that
differs from run to run in the kernel, where the model numbers them in
the order they first stand in the template (NUR499).
Each is marked where it is modelled and where it is pinned. One more is
stated in the model as the kernel has it but cannot be written in the
corpus notation: the value `none` in a declaration constrains nothing
(NUR408).

Three the model deliberately does NOT reproduce, though the first two are
rules it could state. Tail-call elision changes the answer of a callee that unbinds
its own parameter (NUR407): the kernel's own contract is that elision
never shows, and the specification is that contract — its machine nests
every call. And a function value all of whose parameters are unnamed takes
its stack arguments bottom-up (NUR412) — a host word's value among them,
whose handler then never runs — against the one argument rule the
specification states at every arity. And a union met inside a typed
container comes back as the child type's zero (NUR423): the kernel hands
back the union's payload retagged, a value no rule describes, where the
specification answers the meet. The ten ledger rows that pin the three
are the only ones where the specification sides with `core/ts`.

Two the model never had, and found by disagreeing with the kernel. A
loop's inert inputs — and a call frame's unnamed arguments — were stepped
when the loop or the call ran inside a group a waiting word evaluates, so
a function among them was called on what the body wrote after it (NUR397).
And a root type — `Any`, `None`, `Never` — standing as a loop's or an
`if`'s condition was reported as "no value", because the kernel asked the
value for its lattice parent and a root has none (NUR399). In both the
model stated the rule and the kernel was fixed to meet it.

Three the model does NOT reproduce, because each is an accident of how
`core/go` holds or compares values rather than a rule to state: a
disjunct inside another value compared as it prints (NUR394), a SORT that
has no one answer because the order is not transitive between typed and
plain lists (NUR395 — the order of each pair is stated, and pinned; what
the kernel's insertion sort makes of a cycle is not), and an empty list
built over a nil slice read as no list at all (NUR403). There the
specification states the structural rule and disagrees with `core/go`; the
differential search does not draw those shapes, and no corpus row sits on
them. (A fourth stood here until the equalities were specified: typed
containers equal by their constraint alone, NUR393. Exact equality reads
it directly, so the model now states it as the kernel has it.)

## Toolchain

[`lean-toolchain`](lean-toolchain) pins `leanprover/lean4:v4.36.0`. No
Mathlib and no other dependency — the bundled core library only. With
[`elan`](https://github.com/leanprover/elan) installed, `lake` fetches the
toolchain itself. Where elan's download host is unreachable but GitHub
is, unpack `lean-4.36.0-linux.zip` from
`github.com/leanprover/lean4/releases` and put its `bin/` on `PATH`.
