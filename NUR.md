# Non-Uniformity Register (NUR)

A running register of every place where boru — the language or its
implementation — deviates from one of its own uniform rules. A
non-uniformity is any special case: a type treated differently from its
siblings, one member of a word family with an exception, a path that
bypasses a single-source-of-truth mechanism. Uniformity is a core design
value of boru (one parser, one argument-positioning convention, one
binding store, one total order, one truthiness rule); this register is
where every deviation from that value is made visible, argued, and
either eliminated or explicitly accepted.

Records are short, numbered (`NUR000`, `NUR001`, …), and dated, in the
style of [ADR.md](ADR.md). Numbers are **never reused**. A **Resolved**
record is **deleted** from this file — the fix and its rationale live
in the resolving commit, which names the `NURnnn` it closes — and its
number is retired, never reassigned. A gap in the sequence is itself
the record that something was found and fixed, and any external
reference to a deleted `NURnnn` stays unambiguous forever.

> **Recording a non-uniformity is mandatory; a Pending record does NOT
> block the PR.** When a non-uniformity surfaces — in code review, in a
> design note, or during coding and debugging — it is recorded here
> immediately with status **Pending**. That recording is not optional and
> not subject to maintainer instruction (unlike an ADR entry); what
> requires the maintainer is the **Allowed** verdict — the same reviewed
> discipline as a `//covergate:allow` entry
> (`design/COVERAGE-ALLOWLIST.10.md`). A record is discharged by becoming
> **Resolved** (the divergence is removed) or **Allowed** (an explicit,
> argued acceptance), and it may stay Pending across many merges: the
> register's job is that a divergence is never lost or silently
> baselined, not that work stops until it is settled.

**Statuses:**

- **Pending** — not yet discharged. Either not yet argued to a verdict
  at all, or argued to a **verdict of "resolve by fix"** whose fix has
  not landed: a record directed at a fix stays Pending until the
  divergence is actually gone, because only Resolved and Allowed
  discharge it. Does not hold up a merge. Every Pending record must also
  appear in the open list below.
- **Allowed** — a deliberate divergence, kept. The record states the
  uniform rule, the divergence, the rationale, and the evidence that
  pins it (docs and tests), so the acceptance cannot silently rot.
- **Resolved** — the divergence was removed. The record is **deleted**
  and its number retired (see above), so a record only ever appears in
  this file as Pending or Allowed; `git log -S NURnnn` recovers a
  retired number's history.

> **Scope ruling (maintainer, 2026-09-17) — what this register records.**
> This register records **answer divergences only**: cases where two lanes
> disagree about a program's result. It does **not** record compile
> refusals. The two are different defects with different ledgers, and the
> distinction decides when a record is Resolved.
>
> So when a miscompile is fixed by making the shape REFUSE, the divergence
> is gone — the lanes agree — and the record is **Resolved** and deleted,
> even though the shape does not compile. That is not "resolving by
> refusing", and it does not soften the compilation contract: failure to
> compile is still a failure, and the refusal is still a defect owed a
> fix. It is tracked where compile defects belong — the refusal gates, the
> census, and the open-defect taxonomy in
> [`design/legacy/COMPILABLE-SUBSET.ignore`](design/legacy/COMPILABLE-SUBSET.ignore) §5 — not
> here. Reading a Resolved record as still-open because its shape refuses
> conflates the two ledgers and double-counts the same work.
>
> (Recorded after exactly that mistake: NUR149 was briefly reopened on the
> grounds that its shape still refuses. The reopening was withdrawn.)

> **Pruned 2026-09-29.** Every resolved record was deleted as the rules
> above require, and the pending entries were rewritten in compact form.
> A retired record's text is recovered with `git log -S NURnnn`; those
> resolved before 2026-09-27 also keep their full bodies in
> [design/NUR-ARCHIVE.0.md](design/NUR-ARCHIVE.0.md).

> **Compiled lane removed 2026-10-16; its records discharged 2026-11-27.**
> The compiler lane is gone
> ([design/COMPILER-LANE-REMOVAL.0.md](design/COMPILER-LANE-REMOVAL.0.md))
> and the interpreter is the one execution path, so the "two lanes" of the
> scope ruling above are history. By the maintainer's ruling of 2026-11-27
> every Pending record whose divergence existed only against the compiled
> lane was deleted as Resolved, and each record that also made a claim
> about the interpreter, or about `boru check` against the run, was
> re-measured on the interpreter and kept only as far as it still
> reproduces.

> **Spelling note (2026-08-19).** The modifier `/r` was renamed **`/v`**
> and the word `ref` became **`valof`** (see [ADR.md](ADR.md), ADR-011).
> Records dated before that day quote the old spellings verbatim, because
> that is what was observed and argued at the time; `/r` no longer parses,
> so read `/r` as `/v` and `ref` as `valof` when replaying their
> transcripts. The behaviour those records describe is unchanged by the
> rename — except where a record says otherwise.

---

## Pending non-uniformities (the open list)

The live list of records whose status is **Pending** — the standing
inventory of known, argued-or-unargued divergences. An entry leaves this
list only by becoming **Resolved** (the record is then deleted) or
**Allowed** in its record below — keep the two in sync in the same commit.

| # | Title | Surfaced by / provenance |
|---|-------|--------------------------|
| [NUR366](#nur366) | A return-contract error raised by a FILE-module fn is drawn over the wrong file's text: the run draws the caller's position over the module's source, `boru check` the module's position over the caller's (code and message are right) | downstream: the voxgig-boru/decision migration (2026-10-02); narrowed 2026-11-27 to the interpreter's rendering |
| [NUR373](#nur373) | The check pass refuses a `[List]`-declared fn whose result is `r.list-of` over its `r:Map` random-source param (`expected List, got Integer`); the run answers the list | downstream: the voxgig-boru/aless migration (2026-10-02); narrowed 2026-11-27 to the check false positive |
| [NUR374](#nur374) | The check pass refuses a `var`-bound random source read in `r.list-of`'s element body inside an `each` callback (`undefined word: r`); the run answers | downstream: the voxgig-boru/aless migration (2026-10-02); narrowed 2026-11-27 to the check false positive |
| [NUR377](#nur377) | `boru:test` mints its record types from a fresh ID counter: a user class is `teq` to an unrelated `Test` record type and its instances `tis` it (silent) | downstream: the voxgig-boru/bloom-filter and stats migrations (2026-10-02); narrowed 2026-11-27 to what the interpreter shows |
| [NUR379](#nur379) | A fn param or an `unpack` name may be a built-in word's name, where `def` and a `var` name raise `reserved_word`: the param replaces the built-in in the body and in every fn the body calls, `unpack` for the rest of the program; `boru check` is silent | downstream: the voxgig-boru interpreter-entry pass (found 2026-10-02, recorded 2026-10-05); restated 2026-11-27 |
| [NUR381](#nur381) | A container literal a `var` body or a `=>` body leaves as its value is evaluated after the body's names are unbound: a name read in it resolves to a same-named outer binding (silent) or raises `undefined_word`; a `fn` body keeps it in scope | downstream: voxgig-boru/trie (found 2026-10-02, recorded 2026-10-05); restated 2026-11-27 |
| [NUR384](#nur384) | A name a fn-body `unpack` binds outlives the call when the body names no other binding word (a new name stays bound, an outer one stays rebound) and is call-local when it does; `boru check` reads it as call-local | the interpreter fn-kind inlining pass (2026-10-08); narrowed 2026-11-27 |
| [NUR389](#nur389) | A source module's owner token is unique only among its importer's modules: a module body's `def` on a core word over a type of a module it imports is admitted — and replaces that module's own tuple — when the two hold the same import ordinal, and is `extend_owner` otherwise (always, for a program) | the `Registry.ModuleScope` removal: checking what enforces the rule the flag was for (2026-11-27) |
| [NUR390](#nur390) | A `/uv` value is not collected by a waiting word, where a `/v` value is: `bothq 1 negq/uv` strands the collection, and `bothq negq/uv 1` silently binds the two the other way round | the Lean core specification, modelling `/u` (2026-11-27) |
| [NUR391](#nur391) | A word with more than one definition is not `eq` to itself: every reference to it (`f/v`) is a new function, so `f/v eq f/v` is false once `f` has an overload | the Lean core specification, modelling function identity (2026-11-27) |
| [NUR392](#nur392) | An unmatched `(` is refused at the top level and in a container literal, collected as a value in a driven loop's body, and handed to the return check in a function's body | the Lean core specification, modelling driven loops (2026-11-27) |
| [NUR393](#nur393) | Typed containers are `eq` by their child constraint alone: `[:Integer 1] eq [:Integer 2]` is `true` (`deq` is `false`), and `[:Integer 1] tor [:Integer 2]` keeps one of them | the core/ts unifier port, differential against core/go (2026-11-27) |
| [NUR394](#nur394) | A disjunct held inside another value is compared as it prints: two alternatives that render alike are one, though they differ in structure or hold two different functions | the core/ts unifier port, differential against core/go (2026-11-27) |
| [NUR395](#nur395) | The total order is not transitive between a typed list and plain lists of its size, so a disjunct's canonical form depends on the order its alternatives were written in | the core/ts unifier port, differential against core/go (2026-11-27) |
| [NUR396](#nur396) | A function a function's body hands back as its only result is refused as an uncalled call: `def pk1 fn [[x:Map][Any][x.f]]` over `{f: add/v}` raises `uncalled_function` where `m.f` at the top level is the function | the core/ts engine port, checked against core/go and the Lean model (2026-11-27) |
| [NUR398](#nur398) | A word defined in boru is not retried from the stack when its forward plan fails, where the same function written as a literal is, and the same word under a forced arity is: `"k" [] ov 5` is `signature_error`, `"k" [] ov/2 5` is `1 5` | the Lean specification's differential fuzzer over overloaded words, against core/go (2026-11-27) |
| [NUR400](#nur400) | A full-stack word standing directly in a loop's round or an `if`'s condition ends the construct: `for 3 [depth]` runs one round and answers `0`, with no error, and leaves the index bound (`for 3 [depth] i` is `0 0`); `if [depth] ["yes"] ["no"]` takes neither branch and answers `0` | the Lean specification of the counted loop and of the `if` continuation, checked against core/go (2026-11-27) |
| [NUR401](#nur401) | A function value with a narrower and a wider definition drops the argument it collected when the next value fits one slot of the wider definition but the wider definition does not fill: `m.g 5 6` is `5 106` where the word `f 5 6` is `105 6` | the Lean specification's differential fuzzer over `/u` on overloaded words, against core/go (2026-11-27) |
| [NUR402](#nur402) | A counted loop's index wraps past the Integer range and the loop runs on: `for [9223372036854775806 9223372036854775807 2] [i]` runs to the step limit, where `9223372036854775807 add 1` is `integer_overflow` | review of the Lean specification of the counted loop, checked against core/go (2026-11-27) |
| [NUR403](#nur403) | An empty list built over a nil slice is not a list to the kernel's readers: `NewList(nil)` and `NewList([]Value{})` render alike and compare equal, but as a loop's body the first is ONE token (itself) and the second none | the Lean specification's differential fuzzer over call regions, against core/go (2026-11-27) |
| [NUR404](#nur404) | A function with an unnamed parameter drops a value its body COMPUTED: `def f fn [[Integer][String][drop "a" "b"]]` answers `b` for `f 5`, with no error, where the same surplus in a function of named parameters is a `type_error` | the Lean specification's model of the frame's argument span, against core/go (2026-11-27) |
| [NUR405](#nur405) | The frame-pop word `__pa` is still registered though no frame has emitted it since 2026-10-08, and a program can call it: in a function's body it pops the frame's arguments and capture baseline, and the frame's own close then pops the ENCLOSING call's — `args` there answers "not inside a function", inside a function | the Lean specification's model of the args list, against core/go and the shipped words (2026-11-27) |
| [NUR406](#nur406) | A function whose body unbinds its own parameter unbinds its CALLER's binding of that name when it closes: with `def g fn [[n:Integer][Integer][undef n 7]]`, a caller `fn [[n:Integer][Integer][g 2 drop n]]` given `5` reads the global `n` after the call, and at the top level `n` is undefined after `g 5`; `boru check` reports nothing | the Lean specification's model of the frame's close, against core/go and the shipped words (2026-11-27) |
| [NUR407](#nur407) | Tail-call elision changes an answer: a callee that unbinds its own parameter reads the caller's binding of that name — unless the call is the last thing the caller does, when the caller's is already unbound: with `def n 8 ; def g fn [[n:Integer][Integer][undef n n]]`, `fn [[n:Integer][Integer][g 7]]` given `5` answers `8` and `fn [[n:Integer][Integer][g 7 add 0]]` answers `5` | the Lean specification's machine, which nests every call, against core/go (2026-11-27) |
| [NUR408](#nur408) | A parameter or a return declared as the VALUE `none` is no constraint at all: `def f fn [[x:none][Integer][7]]` takes `5` and `"a"`, and `fn [[x:Any][none][x]]` returns anything, where `x:7` takes only `7` and a return `[7]` only `7` | the Lean specification's model of the function-spec reader, against core/go and the shipped words (2026-11-28) |
| [NUR409](#nur409) | A parameter written WITHOUT a name takes fewer declarations than one written with a name: `[1.5]`, `[(Integer tor String)]`, `[none]`, `[[1 2]]` and a lowercase name bound to a type are each `function spec: invalid parameter` (or `unknown type`), where `x:1.5`, `x:(Integer tor String)`, `x:none`, `x:[1 2]` and `x:t` are read | the Lean specification's model of the function-spec reader, against core/go and the shipped words (2026-11-28) |
| [NUR410](#nur410) | `?` on a parameter whose type has no base value does nothing, silently: `def f fn [[n?:Any][Any][n]]` is defined without complaint and `f` is `no signature matches`; the same for `Function`, a union, and a literal the base value is not (`n?:7`) | the Lean specification's model of the definition install, against core/go and the shipped words (2026-11-28) |
| [NUR411](#nur411) | A lowercase name bound to a union or a typed list is accepted as a parameter's or a return's declaration and constrains nothing: with `def u (Integer tor String)`, `fn [[n:Any][u][n]]` returns `true` and `fn [[n:u][Any][n]]` takes it, where the union written in place, and a capitalised `def U`, both refuse it | the Lean specification's model of the function-spec reader, against core/go and the shipped words (2026-11-28) |
| [NUR412](#nur412) | A function VALUE all of whose parameters are unnamed takes its stack arguments BOTTOM-UP — and so an unbound function literal of unnamed parameters cannot be called forward at all (`fn [[Integer String][List][args]] 5 "a"` is left uncalled, where `x:`/`y:` or a `def` makes it `[5 'a']`): `7 "a" fn [[Integer String][List][args]]` is `[7 'a']` and `"a" 7 fn […]` is not called, the opposite of the same function with named parameters and of the same function called by name; and a usurped one matched that way is not run — `def f fn [[Integer String][List][args]] ; "a" 7 f/u` returns its own argument (`<fn>: expected List, got Integer`); and the value of a HOST word matched that way is not run either — `def m {f: (take/v)} ; 2 [1 2 3] m.f` hands back `2 [1 2 3]`, no error | the Lean specification's differential fuzzer, against core/go and the shipped words (2026-11-28) |
| [NUR413](#nur413) | `/u` does not carry a signature's raw-capture slots with the parameters it reverses: the wrapper drops the two no-evaluation slots, so a code body is EVALUATED before the word is handed it (`quote/u [add 1 2]` is `[3]`, `for/u [print i] 2` is `undefined word: i`, `if/u [print "no"] [print "yes"] true` prints both), and keeps the raw-paren and form slots at the positions they had before the reversal, which are other parameters' positions now | the Lean specification's model of the raw-capture slots, against core/go and the shipped words (2026-11-28) |
| [NUR414](#nur414) | A paren expression that ARRIVES at a waiting word — a name bound to one, stepped — is captured as code when the word's signature has a raw-paren or form slot ANYWHERE, also at an ordinary slot of it; written at that same slot it is evaluated, because the plan asks the position and the arrival asks the signature | the Lean specification's model of the raw-capture slots, against core/go (2026-11-28) |
| [NUR415](#nur415) | The one word that takes a data splice's MARKER where every other word takes its values — the binder, so that `def y w` makes `y` the same splice — is known by its NAME: `def w word [1 2] ; def y w ; y` is `1 2`, and with `def mydef def/v`, `mydef y w ; y` is `2 1` — `def`'s own function under another name binds the first value and leaves the second | the Lean specification's model of splice markers, against core/go and the shipped words (2026-11-28) |
| [NUR416](#nur416) | A splice marker has no canonical form: `canon` of one is the engine's debug dump, `word()({[1 2]})`, which no parser accepts (ADR-015), with the payload in the engine's value print (`word(x)` for a word); core/ts prints `word(undefined)` for the same value | the Lean specification's model of splice markers, against core/go, core/ts and the shipped words (2026-11-28) |
| [NUR417](#nur417) | An unapplied function value of no parameters is CALLED where it is stepped if `fn` made it and is DATA if `=>` made it: `(fn [[] [Integer] [42]])` is `42` and `([] => [42])` is the function, so `def a (fn [[] [Integer] [42]]) ; a/v` is `42` — the name is bound to the result — where `def a ([] => [42]) ; a/v` is the function; ADR-016 lists the difference as a defect, and `apply` was made uniform while the difference itself stayed | the Lean specification's model of functions of no parameters, against core/go and the shipped words (2026-11-28) |
| [NUR418](#nur418) | Unbinding a type does not release its name: `def Foo 1 ; undef Foo ; def Foo 2` is `type_error: name part "Foo" in "Foo" conflicts with an existing type name`, where `def Foo 1 ; def Foo 2` — the same redefinition without the `undef` — is accepted; the name's reservation outlives its binding, so a type's name can be rebound but never unbound and reused | the Lean specification's model of type installation, against core/go and the shipped words (2026-11-28) |
| [NUR419](#nur419) | A pending list or map is evaluated before a parameter's PATTERN judges it but not before a parameter's NAMED TYPE does: `def f fn [[n:[:Integer]][Any][n]] ; f [1 add 2]` is `[3]`, and with `def L [:Integer]` the same function written `n:L` is `no signature matches` for the same call — though `[1 add 2] is L` is `true`; the same for a named map shape and `{a:(1 add 2)}` | the Lean specification's model of type installation, against core/go and the shipped words (2026-11-28) |
| [NUR420](#nur420) | An optional parameter of a named type is given its type's BASE VALUE without the type being asked whether that value is a member: `def One 1 ; def g fn [[n?:One][Any][n]] ; g` calls `g 0`, which no signature takes but the one that made the call, and runs until the tape is exhausted; the same for `def Big (Integer gt 10)`; the inline `n?:1` adds no such signature and is a plain `no signature matches` | the Lean specification's model of type installation, against core/go and the shipped words (2026-11-28) |
| [NUR421](#nur421) | A singleton or structural type passes for a VALUE at a slot of the type it sits under, and is read as that type's zero: `def One 1 ; One add 1` is `1`, `def Seven 7 ; Seven mul 3` is `0`, `def S "abc" ; size S` is `0` — silently — where the builtin in the same place raises (`Integer add 1` is `no signature matches`); the exemption that admits it was written for a record's name handed to `refine Table` | the Lean specification's model of type installation, against core/go and the shipped words (2026-11-28) |
| [NUR422](#nur422) | The meet of two named types depends on their ORDER and on which of them is named: with `def One 1` and `def Foo (Integer tor String)`, `One unify Foo` is `One` and `Foo unify One` is no meet; the same union written in place gives the VALUE `1` either way; and `tand`, documented as the same meet, gives `1` for all four | the Lean specification's model of type installation, against core/go and the shipped words (2026-11-28) |
| [NUR423](#nur423) | A union met inside a typed container comes back as a ZERO: with `def U (Integer tor String)`, `(quote [U]) unify [:Integer]` is `[0]` — the element's meet is `Integer`, and the kernel hands back the union's payload retagged Integer, which every reader takes for 0 (`['']` under `[:String]`); core/ts and the Lean specification answer `[Integer]` | the Lean specification's differential fuzzer over type installation, against core/go, core/ts and the shipped words (2026-11-28) |
| [NUR424](#nur424) | `true`, `false` or an unbound name written AFTER a word is not taken at a slot of a named type that admits it: with `def Foo (String tor Boolean) ; def f fn [[n:Foo][Any][n]]`, `f true` is `no signature matches (got Word)` where `true f` and `f (true)` are `true` — and where the same union written in place of the name takes `f true` | the Lean specification's differential fuzzer over type installation, against core/go and the shipped words (2026-11-28) |
| [NUR425](#nur425) | A typed container over a SINGLETON's name is dead as a parameter's or a return's declaration: with `def One 1`, `def f fn [[m:[:One]][Any][9]] ; f [1]` is `no signature matches` and a return declared `[:One]` rejects `[1]` ("expected [:word(One)]") — though `[1] is [:One]` is `true`, the same list under a name of its own (`def L [:One]`, `m:L`) takes `[1]`, and over a union's name the declaration works | review of the Lean specification's model of type installation (PR #581), checked against core/go and the shipped words (2026-11-28) |
| [NUR426](#nur426) | A value tagged with a newtype unifies with ANY value of a type above the newtype, whatever the two hold: with `def Pos (refine Integer) ; def x:Pos 5`, `x unify 7` is `5`, `x is 7` is `true`, `[x] unify [7]` is `[5]`, and a function whose parameter is the literal `7` takes `x` — where `x eq 7` is `false` and two values of ONE type unify only when equal | the Lean specification's model of the nominal newtype, against core/go and the shipped words (2026-11-28) |
| [NUR427](#nur427) | A plain value unifies with a newtype only when its own type IS the newtype's base: `5 unify Pos` holds for `Pos (refine Integer)` and fails for `N (refine Number)`; `"a" unify S` fails for `S (refine String)` — a string sits at ProperString — so `["a"] unify [:S]` fails and a typed list of a String newtype admits no written string, though `def x:S "a"` binds one; and `L unify List` fails for `L (refine List)` where `L unify Node` holds | the Lean specification's model of the nominal newtype, against core/go and the shipped words (2026-11-28) |
| [NUR428](#nur428) | A value bound under a newtype of a type ABOVE its own loses its own type: `def N (refine Number) ; def x:N 5 ; x` prints `N({5})` — the kernel's debug dump — `[x]` is `[N({5})]`, `x is Integer` is `false`, and no Integer-typed parameter takes it, where under `Pos (refine Integer)` the same value prints `5` and is an Integer; `def T (refine Any) ; def x:T 5` the same | the Lean specification's model of the nominal newtype, against core/go and the shipped words (2026-11-28) |
| [NUR429](#nur429) | A bare type as a condition is false for `Integer`, `Boolean`, `List`, `Map` and `None`, and a type a program defines under a number or Boolean is false with them — but a type defined under List, Map or None is TRUE: `if List ["y"] ["n"]` is `n` and `def L (refine List) ; if L ["y"] ["n"]` is `y`; the same for `def L [:Integer]`, a map shape, and a newtype of None; `convert Boolean` agrees with `if` | the Lean specification's differential fuzzer over the nominal newtype, against core/go and the shipped words (2026-11-28) |
| [NUR430](#nur430) | Two complements do not unify unless they are the same: `(tnot Integer) unify (tnot String)` is `unify-fail`, though `true` is a member of both — and `(tnot Integer) tand (tnot String)`, documented as the same meet, is `tnot (Integer tor String)` | the Lean specification's model of the complement type, against core/go and the shipped words (2026-11-28) |
| [NUR431](#nur431) | The complement of a literal refuses its literal's whole TYPE at the type level: `(tnot 5) unify Integer` is `unify-fail` and `(tnot 5) tand Integer` is `Never`, though `6 is (tnot 5)` is `true`; the same for `(tnot [:Integer]) unify List` against `["a"] is (tnot [:Integer])` | the Lean specification's model of the complement type, against core/go and the shipped words (2026-11-28) |
| [NUR432](#nur432) | A name inside a complement is not resolved before unification, so a value can be in a type and in its complement: `(quote [foo]) unify (quote [foo])` is `[foo]`, and `(quote [foo]) unify (tnot (quote [foo]))` is `[foo]` too; `[5]` unifies with `(quote [Integer])` and with `tnot (quote [Integer])`. And a complement prints its inner type through the engine's debug print: `tnot (quote [foo])` is `tnot [word(foo)]`, which no parser accepts (ADR-015) | review of the Lean specification's model of the complement type (PR #583), checked against core/go and the shipped words (2026-11-28) |
| [NUR433](#nur433) | A comparison word builds its refinement over the BOUND's type and discards the type it was given: `Number gt 10` is `(Integer gt 10)`, so `11.5 is (Number gt 10)` is `false` — where `between 1 5 Number` keeps Number and `3.5` is a member — and the two do not unify; over a named refinement its bounds are lost, so with `def Big (Integer gt 10)`, `3 is (Big lt 5)` is `true`; and over a newtype the newtype is lost | the Lean specification's model of the refinement type, against core/go and the shipped words (2026-11-28) |
| [NUR434](#nur434) | A refinement passes for a VALUE of its base: `(Integer gt 10) add 1` is `1` and `size (String gt "m")` is `0`, where `Integer add 1` is refused; it is accepted as a bound, `Integer gt (Integer gt 10)`; a parameter whose pattern is `7` takes `(Integer gt 5)`; and `(Integer gt 10) unify (tnot 11)` fails, though `12` is in both | the Lean specification's model of the refinement type, against core/go and the shipped words (2026-11-28) |
| [NUR435](#nur435) | A NAMED refinement does not meet what its bounds meet: with `def Big (Integer gt 10)`, `Big unify (5 tor 15)` and `Big unify (tnot String)` are `unify-fail` where `(Integer gt 10)` in its place gives `15` and itself; against a named union the answer depends on the order; and `Big unify Big` is `(Integer gt 10)`, where every other named type unified with itself is its name | the Lean specification's model of the refinement type, against core/go and the shipped words (2026-11-28) |
| [NUR436](#nur436) | The complement of a type that sits directly under `Any` is `Never`: `tnot Scalar`, `tnot Node`, `tnot Type`, `tnot Word` and `tnot Ideal` are all `Never`, so `[1] is (tnot Scalar)` is `false` though a list is no Scalar, `tnot (tnot Scalar)` is `Any`, and a function declared to return `(tnot Scalar)` can return nothing; a newtype of `Any` the same — `5` is neither a `T` nor a `tnot T` | the Lean specification's differential fuzzer over the complement type, against core/go and the shipped words (2026-11-28) |
| [NUR437](#nur437) | A predicate's Boolean verdict is taken for a VALUE wherever its input type admits a Boolean — `Any`, `Scalar`, a union with Boolean in it — so the predicate admits everything: with `def Five fnpred n:Any [n eq 5]`, `"a" is Five` is `true`, a parameter typed `Five` takes `6`, and `def x:Five 6 ; x` is `false` — the Boolean is what is bound; over `n:Integer` the same body refuses `6` | the Lean specification's model of the declared predicate, against core/go and the shipped words (2026-11-28) |
| [NUR438](#nur438) | A normalising predicate's OUTPUT is used by `unify`, a typed `def` and a typed container, and not by a parameter or a return: with `def Inc fnpred n:Integer [n add 1]`, `5 unify Inc` is `6`, `def x:Inc 5 ; x` is `6`, `[1 2] unify [:Inc]` is `[2 3]` — and `def f fn [[n:Inc][Any][n]] ; f 5` is `5`. And the typed `def` tags the output with the predicate's type whatever it is: over `[n add "a"]`, `def x:P 5 ; x` is `0` | the Lean specification's model of the declared predicate, against core/go and the shipped words (2026-11-28) |
| [NUR439](#nur439) | An error in a predicate's body is a silent "not a member" everywhere but a typed `def`: with `def P fnpred n:Integer [10 div n]`, `0 is P` is `false`, `0 unify P` is `unify-fail` and `f 0` is "no signature matches" — the division by zero is reported only by `def x:P 0`; a body that leaves two values, or none, the same | the Lean specification's model of the declared predicate, against core/go and the shipped words (2026-11-28) |
| [NUR440](#nur440) | A predicate inside a union or a typed container is not asked at a parameter or a return: with `def Pos fnpred n:Integer [n gt 0] ; def U (Pos tor String)`, `5 is U` is `true` and `def x:U 5` binds — and `def f fn [[n:U][Any][n]] ; f 5` is a `signature_error`, and a return declared `U` raises on `5`; `def Ps [:Pos]`, and `[:Pos]` or `(Pos tor String)` written in place, the same; a refinement in those places is asked | the Lean specification's model of the declared predicate, against core/go and the shipped words (2026-11-28) |
| [NUR441](#nur441) | The name of a predicate type is taken for a function's by the type installer: `def Pos fnpred … ; def Pos fnpred …` is `type_error: name clash — already a registered function`, and so is redefining it as any other type, where every other type's redefinition stacks (`def Big (Integer gt 10) ; def Big (Integer gt 20)`) | the Lean specification's model of the declared predicate, against core/go and the shipped words (2026-11-28) |
| [NUR442](#nur442) | A type that sits directly under `Function` cannot be bound to a name: `def T (refine Function) ; def x T ; x` is `undefined word: x` — `def` binds nothing, silently — and so for a predicate type over `Any` (`def Five fnpred n:Any […] ; def x Five`); a PARAMETER handed one is unbound in the body, and the call's close then unbinds the CALLER's variable of that name: `def n 1 ; def f fn [[n:Any][Any]["in"]] ; f T ; n` is `undefined word: n` | the Lean specification's differential fuzzer over the declared predicate, against core/go and the shipped words (2026-11-28) |
| [NUR443](#nur443) | An atom that names a type is taken for the type only where the type is a predicate: with `def Pos fnpred n:Integer [n gt 0]`, `(quote Pos) unify 5` is `5` and `5 is (quote Pos)` is `true`; with `def Pos (Integer gt 0)`, or a union, both fail — an atom is an atom | review of the Lean specification's model of the declared predicate (PR #585), checked against core/go and the shipped words (2026-11-28) |
| [NUR444](#nur444) | A function shape prints as the kernel's raw dump of its fields: `fnsig Integer Integer` is `FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})`, `canon` gives the same, and `[:S]` over a named shape shows it — text no parser accepts (ADR-015) | the Lean specification's model of the function shape, against core/go and the shipped words (2026-11-28) |
| [NUR445](#nur445) | A function shape's meets with a TYPE are not the lattice's: `(fnsig Integer Integer) unify (fnsig Integer Integer)` is `unify-fail` — a shape does not unify with itself — and so is the shape against `Function`; a NAMED shape `S` unifies with the types directly under `Any` and answers THEM (`S unify Scalar` is `Scalar`, `S unify Word` is `Word`), unifies with any other named shape (`S unify T` for `T fnsig String String`), and has no meet with `Any` or with `Function` | the Lean specification's model of the function shape, against core/go and the shipped words (2026-11-28) |
| [NUR446](#nur446) | `def name shape` binds nothing and REMOVES a definition: with `def f fn [[n:Integer][Integer][n] [s:String][String][s]]`, `def f (fnsig Integer Integer)` leaves `f` an undefined word — the whole definition goes, the String signature with it; `def x (fnsig …)` over a value leaves `x` as it was; `def x S` for a named shape `S` binds nothing at all; and a PARAMETER handed a shape is not bound — the body reads the caller's variable, and the call's close takes a definition off the caller's name | the Lean specification's model of the function shape, against core/go and the shipped words (2026-11-28) |
| [NUR447](#nur447) | A function shape's rule does not read a function's own PATTERN: `(fn [[5] [Integer] [1]]) unify (fnsig Integer Integer)` succeeds — a function that takes only `5` passes for one that takes any Integer, and a slot declared as the shape hands its body a function that refuses `7`; and where both carry a pattern they need only MEET — `fn [[{:Integer}] …]` satisfies `fnsig [[{:Number}] [Integer]]` | the Lean specification's model of the function shape, against core/go and the shipped words (2026-11-28) |
| [NUR448](#nur448) | A value tagged with a predicate type is put to its predicate AGAIN wherever it meets a type above it: with `def Inc fnpred n:Integer [n add 1]` and `def x:Inc 0` (so `x` is `1`), `x unify Integer` is `2`, `def y:Integer x ; y` is `2`, `[x] unify [:Integer]` is `[2]` and `x is Integer` is `false`; a value whose predicate refuses its own output has no meet with the type it sits under; and against a bounded scalar the bounds are not read — `x unify (Integer gt 5)` is `1` | differential fuzz of the Lean specification's model against core/go, measured through the shipped words (2026-11-28) |
| [NUR449](#nur449) | Two type bodies are equal when the engine PRINTS them alike: `((fn [[n:Integer][Integer][1]]) tor 5) eq ((fn [[n:Integer][Integer][2]]) tor 5)` is `true` (and `deq`), though the two functions are not equal; and a stored union of two such functions that is out of canonical order is never put in order, since the re-ordered union "equals" the one it would replace | review of the Lean specification's model (PR #586) and differential fuzz against core/go, measured through the shipped words (2026-11-28) |
| [NUR450](#nur450) | `make` reads a TYPE handed as its source by the node above it: `make Integer Integer` is a `type_error` ("cannot convert \"Integer\" to number"), `make String String` is the string `"String"`, and `make Number Integer` is `Integer` | the Lean specification's model of `make` and the record type, against core/go and the shipped words (2026-11-28) |
| [NUR451](#nur451) | A record's NEWTYPE field takes a plain value and leaves it untagged: with `def Pos refine Integer` and `def R refine Record [{a:Pos}]`, `make R {a:5}` is `{a:5}` and `(make R {a:5}).a is Pos` is `false` — where `make Pos 5` is a `Pos` | the Lean specification's model of `make` and the record type, against core/go and the shipped words (2026-11-28) |
| [NUR452](#nur452) | `make Integer` of a text that reads as a number outside the 64-bit range — `"99999999999999999999"`, `"inf"`, `"nan"` — is `-9223372036854775808`, silently: the processor's float-to-integer result | the Lean specification's model of `make` and the record type, against core/go and the shipped words (2026-11-28) |
| [NUR453](#nur453) | A record's NUMBER field refuses a value that is no number, where every other scalar field converts: `make R {a:"7"}` for `a:Integer` is a `type_error` though `make Integer "7"` is `7`, while a String field makes `7` into `"7"` and a Boolean field makes it `true` | the Lean specification's model of `make` and the record type, against core/go and the shipped words (2026-11-28) |
| [NUR454](#nur454) | A record type has no members but at a parameter and a return: `(make R {a:5 b:"x"}) is R` is `false`, `R unify {a:5 b:"x"}` fails, `def x:R {a:5 b:"x"}` is a `type_error` and `[{…}] unify [:R]` fails — while `m:R` as a parameter takes any map that has the fields (extra ones too) and `R` as a return takes a map of exactly the fields | the Lean specification's model of `make` and the record type, against core/go and the shipped words (2026-11-28) |
| [NUR455](#nur455) | A predicate's verdict memo hands a repeated candidate back AS ITSELF, and is keyed by the candidate's printed form: with `def Inc fnpred n:Integer [n add 1]`, `[5 5] unify [:Inc]` is `[6 5]`, `{a:5 b:5} unify {:Inc}` is `{a:6 b:5}`, `def x:[:Inc] [5 5]` binds `[6 5]` and a record of two `Inc` fields made from `{a:5 b:5}` is `{a:6 b:5}`; and a value tagged with a predicate type takes the verdict its payload was given a moment before | differential fuzz of the Lean specification's model against core/go, measured through the shipped words (2026-11-28) |
| [NUR456](#nur456) | An options field is a DEFAULT wherever it is not a bare type — a union's literal alternatives, a bounded scalar, a typed container: `(make Options {a:(1 tor 2)}) unify {a:3}` is `{a:3}` though `(1 tor 2) unify 3` fails; `(make Options {a:(Integer gt 10)}) unify {a:5}` is `{a:5}` and against `{}` the field IS `(Integer gt 10)`; `(make Options {a:[:Integer]}) unify {a:["x"]}` is `{a:['x']}` | the Lean specification's model of the options type, against core/go and the shipped words (2026-11-28) |
| [NUR457](#nur457) | Two instances of a class with the same field values are `deq` and do not unify: `(make C {a:5}) unify (make C {a:5})` fails, where `(make C {a:5}) deq (make C {a:5})` is `true` and an instance unifies with itself — unification compares two instances by the Go print of their payloads, which are pointers | the Lean specification's model of the class, against core/go and the shipped words (2026-11-28) |
| [NUR458](#nur458) | A class's NEWTYPE field given a plain value holds the newtype, not the value: with `def Pos refine Integer` and `def K class {a:Pos}`, `make K {a:5}` is `Class/K{a:Pos}` and `(make K {a:5}).a` is `Pos` — the 5 is gone | the Lean specification's model of the class, against core/go and the shipped words (2026-11-28) |
| [NUR459](#nur459) | A class copied under another type name keeps the original's identity, so the typed bind takes one's instance under the other's name though it is no member: with `def C class {a:Integer}` and `def X refine C`, `(make C {a:1}) is X` is `false` and a parameter `n:X` refuses it, and `def x:X (make C {a:1})` binds it | the Lean specification's differential fuzzer over the class, against core/go and the shipped words (2026-11-28) |
| [NUR460](#nur460) | A class is renamed by whatever binds it, a function's parameter included: `def f fn [[n:Any][Any][n]] ; f (class {a:1})` is `object<Ideal/n>{a:1}` — the callee's parameter name is in the value handed back — and `def k (class {a:1}) ; def j k` has one class under two printed names; and the binding reserves its name as a type-name part, so `def k (class {a:1}) ; def Zed/k 1` is refused, after `undef k` too | the Lean specification's differential fuzzer over the class, against core/go and the shipped words (2026-11-28) |
| [NUR461](#nur461) | A table type's canonical form is the empty list: `print (refine Table Row)` is `[]`, in a list `[[]]`, its `size` is 0 — and `make T` given a table type as its source makes the empty table | the Lean specification's model of the table type, against core/go and the shipped words (2026-11-28) |
| [NUR462](#nur462) | A table type has no members where its type is asked: the table `make T rows` builds is refused by a parameter, a return, a typed bind and a unification declared `T` — while `is T` is true of every list (`[5] is T`), and a table type itself passes a `List` slot though `List unify` refuses it | the Lean specification's model of the table type, against core/go and the shipped words (2026-11-28) |
| [NUR463](#nur463) | Two record types that differ only in the ORDER of their fields are equal — `eq` is `true`, and a union of the two keeps one — though field order is part of a record type: they do not unify, and `make` reads a list of values in each one's own order; table types and options types the same | the review of the Lean specification's table type, against core/go and the shipped words (2026-11-28) |
| [NUR464](#nur464) | A surface no program named prints as Go's dump of its payload, a heap address among it: `print (surface {area: (fnsig [[Self] [Integer]])})` is `Surface(&{ 0xc000232d50 map[] Surface})` — a different text every run | the Lean specification's model of the surface, against core/go and the shipped words (2026-11-28) |
| [NUR465](#nur465) | A surface has no meet with `Any`: `Shape unify Any` fails, and `def y:Any Shape` is refused — nor with `None`, `Surface`, a union that holds a type exposing it (`Shape unify (C tor Integer)`), or its own content; and the type that exposes it is its meet (`Shape unify C` is `C`) while `C is Shape` is `false` and a parameter `s:Shape` refuses `C` | the Lean specification's model of the surface, against core/go and the shipped words (2026-11-28) |
| [NUR466](#nur466) | A generic schema no program named prints as Go's dump of its payload: `print (gen [T] refine Record [{a:T}])` is `Type(&{ [{T  false  false {1 13 T} T}] record{a:T} 0 Type})` — the parameter struct field by field, its source position among them | the Lean specification's model of generic schemas, against core/go and the shipped words (2026-11-28) |
| [NUR467](#nur467) | Every instantiation of a generic class has the schema's class identity: `(Box of [Integer]) unify (Box of [String])` is `true`, and `def b:(Box of [String]) (make (Box of [Integer]) {value:1})` binds an Integer box under the String annotation — though `is` says `false` and a parameter refuses it | the Lean specification's model of generic schemas, against core/go and the shipped words (2026-11-28) |
| [NUR468](#nur468) | A type parameter written inside a map shape is not substituted: with `def G gen [T] refine Record [{a:{x:T}}]`, `G of [Integer]` is `record{a:{x:T}}`, and `make (G of [Integer]) {a:{x:"s"}}` is accepted — a String where an Integer was declared | the Lean specification's model of generic schemas, against core/go and the shipped words (2026-11-28) |
| [NUR469](#nur469) | An instantiation is remembered by the TEXT of its arguments and the schema's node, so what `X of [args]` is depends on what ran before: after `def a (G of [U])` (with `def U 5`), `make (G of [5]) {}` is refused where alone it is `G of [5]{value:5}`; and two schemas no program named share one node, so `t of [Integer]` is `s`'s instantiation once `s of [Integer]` was made | the review of the Lean specification's generic schemas, against core/go and the shipped words (2026-11-28) |
| [NUR470](#nur470) | A type parameter's bound is satisfied by an argument that merely OVERLAPS it: with `def Box gen [(T extends Integer)] class {value:T}`, `Box of [Any]` — and `of [Number]`, `of [Scalar]`, `of [(Integer tor String)]` — is accepted, and `make (Box of [Any]) {value:"x"}` builds a `Box` holding a String | the Lean specification's model of bounds, against core/go and the shipped words (2026-11-28) |
| [NUR471](#nur471) | A bound that names an earlier parameter is that parameter's placeholder, not its argument: with `def S gen [T (U extends T)] refine Record [{a:T} {b:U}]`, `S of [Integer String]` is accepted — `U` is held to nothing; and where `T` is itself bounded, `U` is held to `T`'s bound, never to the `T` it was given | the Lean specification's model of bounds, against core/go and the shipped words (2026-11-28) |
| [NUR472](#nur472) | A function called through the callback seam between `gen [...]` and its constructor takes the pending type parameters: `def r (gen [T] (print (4 is Even)) refine Record [{a:Integer}])` binds a plain record where a schema was declared, `... refine Record [{a:T}]` is `undefined word: T`, and `(def e:Even 4)` there raises `gen_without_constructor` from inside the predicate | the Lean specification's model of bounds, against core/go and the shipped words (2026-11-28) |
| [NUR473](#nur473) | Two type parameters have a meet one way round and none the other: under `gen [(T extends Integer) U]`, `T unify U` is `T` and `U unify T` fails; and an unbounded parameter, which admits everything else, has no meet with `None` | the Lean specification's model of bounds, against core/go and the shipped words (2026-11-28) |
| [NUR474](#nur474) | A schema whose body instantiates itself with a GROWING argument is refused only after a minute and a half: `def L gen [T] refine Record [{value:T} {other:(Self of [[:T]])}]` declares, and `L of [Integer]` is `evaluation_limit` only at the value bound (until 2026-12-04 it hung) — no step budget, no limit on instantiations | the Lean specification's model of deferred instantiation, against core/go and the shipped words (2026-11-28) |
| [NUR475](#nur475) | A schema no program named cannot be found again from its instantiation: inside `def s (gen [T] refine Record [{a:T} {b:(Self of [String])}])`, `s of [Integer]` is `record{a:Integer b:Type of [Integer]}` — `Self of [...]`'s arguments are not read, nor counted — where the named `S` gives `record{a:Integer b:record{a:String b:S of [String]}}`; and a deferred `t of [U]` of an unnamed `t` fails when it is made | the Lean specification's model of deferred instantiation, against core/go and the shipped words (2026-11-28) |
| [NUR476](#nur476) | A schema's argument is inferred as the node the value sits at: `make Box {value:"a"}` is a `Box of [ProperString]` — `(make Box {value:"a"}) is (Box of [String])` is `false`, and `{value:""}` gives a third type, `Box of [EmptyString]`; and a type handed as the value infers the node above it — `make Box {value:Integer}` is `Box of [Number]` | the Lean specification's model of schema inference, against core/go and the shipped words (2026-11-28) |
| [NUR477](#nur477) | Only a map gives evidence for a schema's arguments: `make Pair [1 "x"]` is refused where `make (Pair of [Integer String]) [1 "x"]` is `{fst:1 snd:"x"}`; and `def j:Box i`, with `i` an instance of `Box of [Integer]` for which `i is Box` is `true`, is refused — `type parameter T cannot be inferred from the construction body` | the Lean specification's model of schema inference, against core/go and the shipped words (2026-11-28) |
| [NUR478](#nur478) | `make`'s operands change places for a type written second — but not for a generic schema met as itself: with `def s (gen [T] class {value:T})`, `make s {value:5}` is `Type of [Integer]{value:5}` and `make {value:5} s` is refused, `first argument must be a type literal or record type`, where `make {value:5} Box` for the named schema, and `make {} c` for a class under a plain name, are taken | the Lean specification's model of schema inference, against core/go and the shipped words (2026-11-28) |
| [NUR479](#nur479) | A name bound to `Type of [B]` admits no type: with `def IntT (Type of [Integer])`, `IntT unify Integer` fails, `Integer is IntT` is `false` and a slot `t:IntT` takes nothing — where `(Type of [Integer]) unify Integer` is `Integer` and `t:Integer/t` takes it | the Lean specification's model of `Type of [B]`, against core/go and the shipped words (2026-11-28) |
| [NUR480](#nur480) | `Any` has no meet with `Type of [B]`: `(Type of [Integer]) unify Any` and `Any unify (Type of [Integer])` fail, where `Any unify Integer` is `Integer` — and `None` has none either | the Lean specification's model of `Type of [B]`, against core/go and the shipped words (2026-11-28) |
| [NUR481](#nur481) | `B/t` and `(Type of [B])` are equal, print alike, and are two types where `B` has content: with `def Un (Integer tor String)`, `Integer is Un/t` is `true` and `Integer is (Type of [Un])` is `false`; and the content the first carries admits types outside the bound — with `def Rc (refine Record [{a:Integer}])`, `Map is Rc/t` is `true` and a slot `t:Rc/t` takes `Map` | the Lean specification's model of `Type of [B]`, against core/go and the shipped words (2026-11-28) |
| [NUR482](#nur482) | A named type with a rule of its own is not within the types under itself: with `def Un (Integer tor String)` and `def Big (Integer gt 10)`, `Un unify (Type of [Un])` fails, `Big is (Type of [Big])` is `false` and a slot `t:Big/t` does not take `Big` — where `Pos is (Type of [Pos])` holds for a newtype | the Lean specification's model of `Type of [B]`, against core/go and the shipped words (2026-11-28) |
| [NUR483](#nur483) | A generic function shape takes only an argument with a node: with `def Mapper gen [T U] fnsig [[T] [U]]`, `Mapper of [5 String]` and `Mapper of [(Integer tor String) String]` are refused with an uncoded error, where a record schema — `Pair of [5 String]` — takes them | the Lean specification's model of function-shape schemas, against core/go and the shipped words (2026-11-28) |
| [NUR484](#nur484) | The bare name of a function-shape schema admits nothing: with `def Mapper gen [T U] fnsig [[T] [U]]` and `def f fn [[n:Integer] [String] ["x"]]`, `f/v is (Mapper of [Integer String])` is `true`, `f/v is Mapper` is `false` and a slot `m:Mapper` takes no function — where a class schema's bare name takes an instance of any instantiation | the Lean specification's model of function-shape schemas, against core/go and the shipped words (2026-11-28) |
| [NUR485](#nur485) | A generic function's type parameter inferred from arguments that disagree is bound to the type `Disjunct`, not to their union: with `def chk gen [T] fn [[x:T y:T] [Any] [7 is T]]`, `chk 5 "a"` is `false` — and `chk "a" ""` is too, an empty and a non-empty String being evidence of two types (NUR476); `T teq Disjunct` is `true`, and `make (Box of [T]) {value:7}` is `unsupported target type Disjunct` | the Lean specification's model of generic functions, against core/go and the shipped words (2026-11-28) |
| [NUR486](#nur486) | A slot typed by a type parameter with no bound refuses a type: with `def idf gen [T] fn [[x:T] [T] [x]]`, `idf 5`, `idf "a"`, `idf [1 2]` and `idf none` answer their argument and `idf Integer` is `no signature matches` — where `fn [[x:Any] [Any] [x]]` takes it, and `(T extends Any)` and `(T extends Type)` refuse it the same | the Lean specification's model of generic functions, against core/go and the shipped words (2026-11-28) |
| [NUR487](#nur487) | A generic function's type parameter with no evidence is not bound, and its default is never used: `def dd gen [(T default Integer)] fn [[x:Any] [Any] [T]] ; dd 5` is `undefined word: T` — or, where a type named `T` exists outside, silently THAT type — where a schema's default fills a missing argument and REFERENCE.md gives `unbound_param` for "could not be inferred and has no default" | the Lean specification's model of generic functions, against core/go and the shipped words (2026-11-28) |
| [NUR488](#nur488) | A generic function held as a value and never bound by `def` is applied without its type parameters: `def m {f: (gen [T] fn [[x:T] [Any] [T]])} ; m.f 5` is `undefined word: T`, where `def ty gen [T] fn [[x:T] [Any] [T]] ; ty 5` is `Integer` — and so is the same value bound as a named parameter and called by that name | the Lean specification's model of generic functions, against core/go and the shipped words (2026-11-28) |
| [NUR489](#nur489) | A typed container a function returns is resolved after the function's frame has unbound the type it names: `def f fn [[x:Any] [Any] [def K Integer  [:K]]] ; def r (f 1) ; [1 2] is r` is `false`, where the same with `def K Integer` outside the function is `true` — and `def f gen [T] fn [[x:T] [Any] [[:T]]]` returns a list type no value is a member of, whatever `T` was inferred to be | the Lean specification's model of generic functions, against core/go and the shipped words (2026-11-28) |
| [NUR490](#nur490) | A signature with a type parameter's slot is tried before every other signature of its arity, so a more specific overload beside it is never reached: `def show gen [T] fn [[x:T] [String] ["a value"] [n:Integer] [String] ["an integer"]] ; show 5` is `a value`, where the same with `x:Any` is `an integer` — even a literal pattern `[5]` loses to `x:T` under `(T extends Integer)` | the Lean specification's model of generic functions, against core/go and the shipped words (2026-11-28) |
| [NUR491](#nur491) | A type parameter bounded by `Any` (or `None`) crashes the kernel where its function is defined, when another signature has an `Any` slot at the same position: `def f gen [(T extends Any)] fn [[x:T] [Any] [1] [n:Any] [Any] [2]]` is `internal engine error: runtime error: invalid memory address or nil pointer dereference` | the Lean specification's model of generic functions, against core/go and the shipped words (2026-11-28) |
| [NUR492](#nur492) | A typed container literal handed to a parameter that is a typed container arrives empty: with `def f fn [[xs:[:Integer]] [Any] [xs]]`, `f [1 2]` is `[1, 2]` and `f [:Integer 1 2]` is `[]` (`size` 0) — where `fn [[xs:List] [Any] [xs]]` hands the same argument back whole; a typed map the same | the Lean specification's model of generic functions, against core/go and the shipped words (2026-11-28) |
| [NUR493](#nur493) | A function shape, or a schema of the function's own type parameter, written as a parameter's type constrains nothing: `def f fn [[g:(fnsig [[Integer] [Integer]])] [Any] ["took it"]]` takes `5`, `"x"` and `[1 2]`, where the same shape under a name (`g:Mapper`) refuses them; and `def unbox gen [T] fn [[b:(Box of [T])] [Any] ["took it"]]` takes `5`, where `b:(Box of [Integer])` refuses it | the Lean specification's model of the function-spec reader's pair, against core/go and the shipped words (2026-11-29) |
| [NUR494](#nur494) | A generic function infers nothing from a parameter typed by a schema of its type parameter, or by a map shape of it: `def unbox gen [T] fn [[b:(Box of [T])] [Any] [T]] ; unbox (make Box {value:1})` and `def f gen [T] fn [[o:{a:T}] [Any] [T]] ; f {a:1}` are `undefined word: T`, where `xs:[:T]` over `[1 2]` infers `Integer` | the Lean specification's model of the function-spec reader's pair, against core/go and the shipped words (2026-11-29) |
| [NUR495](#nur495) | An optional parameter typed by a union keeps only the union's first alternative: `def f fn [[n:(Integer tor String tor None)] [Any] [n]]` takes `5`, and `f "a"` is `[0, "a"]` — the String finds only the signature that omits the parameter, which answers the Integer base value and leaves the String where it was | the Lean specification's model of the function-spec reader's pair, against core/go and the shipped words (2026-11-29) |
| [NUR496](#nur496) | A parameter of an options or a record type means one thing with a name and another without: `def Op (make Options {a:1 b:"x"}) ; def f fn [[o:Op] [Any] [o]] ; f {a:5}` is `{a:5 b:'x'}` where `def g fn [[Op] [Any] []] ; g {a:5}` is `{a:5}`; and with `def R (refine Record [{a:Integer} {b:String}])`, `def f fn [[m:R][Any]["hit"]]` takes `{a:5 b:"x"}` where `def g fn [[R][Any Any]["hit"]]` refuses it | the Lean specification's model of a parameter's slot, against core/go and the shipped words (2026-11-29) |
| [NUR497](#nur497) | A parameter declared `Options` takes what is not an `Options`, and a return declared `Options` refuses it: `def f fn [[o:Options] [Options] [o]] ; f {a:5}` is `type_error: expected Options, got Map`; the slot also takes a type written out — `(refine Record [{a:Integer}])`, `{:Integer}`, `(make Options {a:1})` — and refuses the same types under a name, a named options type among them | the Lean specification's model of a parameter's slot, against core/go and the shipped words (2026-11-29) |
| [NUR499](#nur499) | The names a macro's hygiene gives its binders are numbered in a different order from run to run: with `def m (macro [[a] [quote [def t 7 def u 8 def v 9 def w 1]]])`, `macroexpand (m 5)` prints `def tmp$g1 7 def tmp$g2 8 …` in one run and `def tmp$g3 7 def tmp$g4 8 …` in the next, and after `m 5` the name `tmp$g1` is bound to 7, 8, 9 or 1 | the Lean specification's work on macros, against core/go and the shipped words (2026-11-29) |
| [NUR500](#nur500) | A list or map literal written in a macro's template is not the literal it is in the expansion — it is rebuilt plain: never evaluated (`def m (macro [[a] [quote [def t 1 [t t]]]]) ; m 0` is `[word(tmp$g1) word(tmp$g1)]`, where `def t 1 ; [t t]` is `[1 1]`), and untyped (`[:Integer]` in a template is `[]`), where the same literal handed in as an operand is evaluated and keeps its type | the Lean specification's model of macros, against core/go and the shipped words (2026-11-29) |
| [NUR501](#nur501) | CRASH: a macro that applies itself inside an escape ends the process — `def m (macro [[a] [quote [unquote (m 1)]]]) ; m 1` is a Go `fatal error: out of memory` (exit 2, no boru error), where a macro that expands to a call of itself (`[m unquote a]`) and a function that calls itself are `evaluation_limit` | the Lean specification's model of macros, against core/go and the shipped words (2026-11-29) |
| [NUR502](#nur502) | A macro defined over a function of the same name is applied through the function's signature: with `def m fn [[x:Integer y:Integer] [Any] ["fn2"]]` then `def m (macro [[a] [quote [unquote a]]])`, `m 5` is `macro m expects 2 operand(s), got 1` and `m "a" "b"` is `fn2`, where `macroexpand (m 5)` is `[5]`; and in the other order `m 5` is the template, `[unquote a]`, as data | the review of the Lean specification's macros, against core/go and the shipped words (2026-11-29) |
| [NUR503](#nur503) | A list or map whose only token to evaluate is a sugar marker is judged by a parameter's pattern unevaluated: with `def k fn [[x:[:String]] [Any] ["strings"] [x:Any] [Any] ["other"]]`, `k [(+bf'…')]` is `strings` and `k [+bf'…']` is `other` — though `[+bf'…']` alone is `["A"]`; beside a group the same marker is evaluated first (`k [("x") +bf'…']` is `strings`) | the Lean specification's model of sugar markers, against core/go and the shipped words (2026-11-29) |
| [NUR504](#nur504) | A dotted type is a parameter's type and not a return's: with `def m {T: Integer}`, `def f fn [[x:m.T] [Any] [x]]` refuses `f "a"`, and `def g fn [[x:Any] [m.T] [x]]` returns `"a"` — the return is `Any`, silently — where `[(m.T)]` in the same place is enforced (`return value 1: expected Integer`) | the Lean specification's model of reaches, against core/go and the shipped words (2026-11-29) |
| [NUR505](#nur505) | A Float bound under a newtype of `Number` is read as ZERO: with `def N (refine Number)` and `def m:N 1.5`, `m add 1` is `1`, `m mul 2` is `0`, `m eq 1.5` is `false` and `m eq 0` is `true` — and two Integers so bound are compared through a Float, so two beyond 2^53 that differ are `eq` — where an Integer under `N` (`x add 1` → `6`) and a Float under `refine Float` (`y add 1` → `2.5`) read as what they hold | the Lean specification's model of the equalities, against core/go and the shipped words (2026-11-29) |
| [NUR506](#nur506) | Two values under a newtype of `Scalar` are equal, and ordered, by the engine's debug print of each: with `def S (refine Scalar)`, `def a:S "true"` and `def b:S true` are `eq` and `deq`, as are `1`, `1.0` and `"1"` so bound; `0.0` and `-0.0`, `eq` as plain numbers, are not; and `def c:S 10`, `def d:S 9` have `c lt d` true and `sort [c d]` leave 10 first | the Lean specification's model of the equalities, against core/go and the shipped words (2026-11-29) |
| [NUR507](#nur507) | A bare type whose parent is `String`, `Boolean` or `Atom` is `eq` to that family's zero value: with `def S (refine String)`, `S eq ""` and `S deq ""` are `true` (and `"" eq S`), with `def B (refine Boolean)`, `B eq false` is `true`, and a named bound `def Short (String lte "m")` is `eq` to `""` — where `String eq ""` and `Boolean eq false` are `false`, and `def N (refine Integer)` has `N eq 0` `false` (NUR032's guard, written for the number arm only) | the review of the Lean specification's model of the equalities (PR #607), against core/go and the shipped words (2026-11-29) |
| [NUR508](#nur508) | An enumeration keeps the order and the repeats it was written with — unless it holds a list or a map, when it is sorted and deduplicated: `enum [c b a]` is `c tor b tor a` and `enum [2 1 2]` is `2 tor 1 tor 2`, where `enum [c b a {k:1}]` is `a tor b tor c tor {k:1}` and `enum [2 [9] 1 2]` is `1 tor 2 tor [9]`; so `(enum [c b a [9]]) eq (enum [a b c [9]])` is `true` and `(enum [c b a]) eq (enum [a b c])` is `false` | the Lean specification's model of the enumeration, against core/go and the shipped words (2026-11-29) |
| [NUR509](#nur509) | The `Node` type admits a list and a map and not an XML element: `[1] unify Node` and `{a:1} unify Node` hold, `<p/> unify Node` fails and `<p/> is Node` is `false` — though `Xml` sits under `Node`, `<p/> is Xml` is `true`, and a parameter typed `n:Node` takes `<p/>` | the Lean specification's model of the XML element, against core/go and the shipped words (2026-11-29) |
| [NUR510](#nur510) | The type `Xml` sorts AFTER its elements, where every other type sorts before its values: `Xml tcmp <p/>` is `1` and `sort [<p/> Xml]` leaves the type last, where `List tcmp []`, `Map tcmp {}` and `Integer tcmp 0` are `-1` | the Lean specification's model of the XML element, against core/go and the shipped words (2026-11-29) |
| [NUR511](#nur511) | Two XML literals with a hole, written the same, are one value — unless one holds a nested element, when each is equal only to itself: `(quote [<p>${x}</p>]) unify (quote [<p>${x}</p>])` holds and `(quote [<p><b/>${x}</p>]) unify (quote [<p><b/>${x}</p>])` fails, where `def l (quote [<p><b/>${x}</p>]) ; l unify l` holds | the review of the Lean specification's model of XML (PR #609), against core/go and the shipped words (2026-11-29) |
| [NUR512](#nur512) | A bounded scalar's membership is asked of the total order, not of the comparison it is written with: `nan gt 1.5` is `false`, yet with `def Hi (Float gt 1.5)`, `nan is Hi` is `true`, `def x:Hi nan` binds and a slot `n:(Float gt 1.5)` takes `nan`; and `-0.0 gte 0.0` is `true`, yet `-0.0 is (Float gte 0.0)` is `false` and `def x:NonNeg -0.0` is refused, while `-0.0 is (Float lt 0.0)` is `true` where `-0.0 lt 0.0` is `false` | the Lean specification's model of Floats, against core/go and the shipped words (2026-11-29) |
| [NUR513](#nur513) | `make Number` of a text is always an Integer: `make Number "1.5"` is `1` — an Integer — where `make Number 1.5` is `1.5` and `make Float "1.5"` is `1.5`; with `def M (refine Number)`, `make M "7.5"` is `M({7})` and `make M 7.5` is `M({7.5})` | the Lean specification's model of Floats, against core/go and the shipped words (2026-11-29) |
| [NUR514](#nur514) | A value of a predicate type prints, in `canon`, as the engine's debug print: with `def Pa fnpred a:Atom [a] ; def x:Pa foo/q`, `canon [x foo/q]` is `[foo foo/q]` — the first reads back as a word — where a newtype of Atom prints `foo/q`; and with `def Ps fnpred a:String [a] ; def x:Ps "it's"`, `canon x` is `'it's'`, which does not parse, where `canon "it's"` is `"it's"` | the Lean specification's model of Floats, against core/go and the shipped words (2026-11-29) |
| [NUR515](#nur515) | A Resource instance unifies with `Entity`, the type under its own, and a typed container of `Entity` turns it into one: with `def r (make Resource {kind:"k"})`, `r is Entity` is `false` and a parameter `e:Entity` refuses `r`, yet `r unify Entity` is `Entity` (the type), `def e:Entity r` binds the TYPE, `r unify (tnot Entity)` fails, and after `def x:[:Entity] [r]`, `x.0 is Entity` is `true` and `e:Entity` takes `x.0` — which prints `Resource{kind:'k'}`, has no `spec` or `entity`, and is `eq` but not `deq` to `r` | the Lean specification's model of resources, against core/go and the shipped words (2026-11-29) |
| [NUR516](#nur516) | The typed bind under a newtype takes a TYPE and retags it: with `def Pos (refine Integer)`, `def x:Pos Any ; x` prints `Any`, `typeof x` is `Pos`, `x is Pos` is `true` and `"s" is x` is `true`; `def x:Pos Number` the same with `1.5 is x` true; and `def F (refine Float) ; def x:F (Float gt 1.5)` binds `(F gt 1.5)` | the Lean specification's model of Floats and resources, against core/go and the shipped words (2026-11-29) |
| [NUR517](#nur517) | `make` with an options map exchanges the target and a source that is a type: `make Integer String` is a `type_error` (the name `String` is no number) and `make Integer String {}` is the String `Integer`; `make String Integer` is `Integer` and `make String Integer {}` is a `type_error` | the Lean specification's model of `make` as the shipped word has it, against core/go and the shipped words (2026-11-29) |
| [NUR518](#nur518) | `make` of a resource type is refused once an options map is added: `make Resource {kind:"k"}` is `Resource{kind:'k'}` and `make Resource {kind:"k"} {}` is `make: resource values must be a map, got` — `Entity` the same — where a class, a record and a table take the options form | the Lean specification's model of `make` as the shipped word has it, against core/go and the shipped words (2026-11-29) |
| [NUR519](#nur519) | In `make` with an options map a root type — `Any`, `None`, `Never` — is replaced by the operand after it: `make String None` is the String `None` and `make String None {}` is `make: options must be a map, got`; `make String Any {}`, `make Integer Any {}`, `make Any Integer {}` and `make None None {}` the same | the Lean specification's model of `make` as the shipped word has it, against core/go and the shipped words (2026-11-29) |
| [NUR520](#nur520) | A parameter of `Map` (or `Node`) takes a generic record schema, which is no map: with `def Gr gen [T] refine Record [{a:T}]` and `def h fn [[m:Map] [String] ["map"]]`, `h Gr` is `map` — though `Gr is Map` is `false` and `Gr unify Map` fails — where a generic class schema and every other type are refused; so `size Gr` is `0`, `keys Gr` is `keys: expected a concrete map` rather than a signature error, and `make Integer "7" Gr` is `make: options must be a map, got Gr` | the Lean specification's differential fuzzer over `make` as the shipped word has it, against core/go and the shipped words (2026-11-29) |
| [NUR521](#nur521) | The unifier fills an options type's field with the type's OWN mutable default: with `def f (flex [1])` and `def O (make Options {a:f})`, `((O unify {}) drop) get a/q` is `eq` to `f`, so a `push` into it writes the schema's default — where an argument at a parameter of `O` is handed a fresh copy | the Lean specification's model of the flexible containers, against core/go and the shipped words (2026-11-29) |
| [NUR522](#nur522) | `FlexList` and `List` have no meet, though `FlexList` sits under `List`: `FlexList is List` is `true` and `FlexList unify List` fails (`FlexMap` and `Map` the same) — where `Integer unify Number` is `Integer` and `FlexList unify Node`, two levels up, is `FlexList` | the Lean specification's model of the flexible containers, against core/go and the shipped words (2026-11-29) |
| [NUR523](#nur523) | The kind of container the unifier hands back for a flexible one depends on the arm: `(flex [1 2]) unify [1 2]`, `… unify [Integer Integer]` and `… unify {a:Integer}` are PLAIN, `… unify [:Integer]` and `… unify {:Integer}` are flexible — a new container, not the one handed — and `… unify List` is the very container; `is` reads the plain answer as a no, so `def f (flex [1 2])`, `f is f` is `false` | the Lean specification's model of the flexible containers, against core/go and the shipped words (2026-11-29) |
| [NUR524](#nur524) | A typed-container parameter whose child is a newtype tags a plain list's members and leaves a flexible list's alone: with `def Pos (refine Integer)` and `def h fn [[m:[:Pos]] [Any] [typeof (m get 0)]]`, `h [1]` is `Pos` and `h (flex [1])` is `Integer` — so a slot of `Pos` in the body refuses the member the parameter admitted (`{:Pos}` and a flexible map the same) | the Lean specification's model of the flexible containers, against core/go and the shipped words (2026-11-29) |
| [NUR525](#nur525) | `make` with an options map converts nothing: `make List (flex [1])` is a plain `List` and `make List (flex [1]) {}` the flexible list itself; `make FlexList [1]` makes one and `make FlexList [1] {}` is `unsupported target type FlexList`; `(make FlexList f) eq f` is `false` and `(make FlexList f {}) eq f` is `true` | the Lean specification's model of the flexible containers, against core/go and the shipped words (2026-11-29) |
| [NUR526](#nur526) | A store's `set` is copy-on-write, though the shipped corpus says it mutates in place: with `def c (context)`, after `c set a 1` the handle `c` does not see the write (`c dot a` is `unknown key: a`) while `(context) dot a` is `1`; and through a NESTED store's handle a second write is lost — `def v (context dot __sys dot __val) v set x 1 end v set y 2 end convert Map (context dot __sys dot __val)` is `{x:1}` — where two writes through a handle on the context itself are both kept | the Lean specification's model of the stores and the scoped context, against core/go and the shipped words (2026-11-30) |
| [NUR529](#nur529) | A group handed to a word as its argument is not counted against the step limit: with the limit at 100000, `for [0 3000] [ print (for [0 10000] [ 5 drop ] 5) ] 7` runs some thousand times the limit to the end, where the same group standing as a statement is `evaluation_limit` — the limit bounds each scope, not the run | the review of core/go as a base for command-line tools, against core/go with basic's words and the shipped words (2026-12-02) |
| [NUR530](#nur530) | A list, a map or a backtick string that is never closed is closed for the writer, and a group or a quoted string is refused: `[1 [2 {a:3` is `[1 [2 {a:3}]]` and `` `ab `` is `ab`, where `(1 2` and `'abc` are `syntax_error` — so no reader can tell unfinished input from finished | the review of core/go as a base for command-line tools, against parser/go and the shipped words (2026-12-02) |
| [NUR531](#nur531) | `canon` of a string holding a control character is text the parser refuses: `canon 'a\x1bb'` writes the escape byte itself, and that reads back as `unprintable character inside a string` — tab, newline, return, the quote and the backslash are escaped, the other twenty-nine control characters below U+0020 are not (ADR-015) | the review of core/go as a base for command-line tools, against core/go and the shipped words (2026-12-02) |
| [NUR533](#nur533) | `convert BigDecimal` reads `NaN`, `sNaN` and `Infinity` from a String, where the `0d` literal and the conversion from a Float refuse a decimal that is not finite: the result is a BigDecimal whose canon (`0dNaN`) no parser reads, and that is not `eq` to itself | giving the host bridge its `*apd.Decimal` lift (2026-12-03), against the CLI |
| [NUR534](#nur534) | A big number crosses the host bridge one way only: `core.FromNative` lifts a `uint64` above the Integer range, a `*big.Int` and a `*apd.Decimal` to a BigInteger and a BigDecimal, and `core.ToNative` hands each back as the String that spells the boru literal (`"0d18446744073709551615"`) | the fix of NUR532 (2026-12-03), against core/go |
| [NUR535](#nur535) | CRASH: a value nested very deep, or a flex map that holds itself, ends the process where Go code walks it with nothing counting the depth: after `def m (flex {a:1}) m set 'self' m drop`, each of `Debug.shape m` and `Debug.sizeof m` was a Go `fatal error: stack overflow` (exit 2, no boru error) — the kernel's renderers, equalities, order and copiers count and refuse with `evaluation_limit`, and so do its unifier (`m unify m`, `m is m`, `m tand m`), its trace display, a fn's record pattern and body, the deep clone and a class's default, the kernel's other recursive walkers three static audits found, the check pass's walkers, and the walks of the layers above it — `do` over a map, every StructUtil word, `read` and `parse` of a document, `emit <kind>` and `write` of a value, the array words, `walk`, `send` and the query builder, and the Behaviors outside the kernel that read what a value holds — a Micron's print, equality and order, a Patrun's print — the modules that hand a value to Go where the Go data is what they act on, a sandbox's policy among them, the modules' own walkers, and the formatter, whose passes take any depth and which leaves source nested past the parser's limit as written, and the words whose answer is an order or an equality — `sort`, `ArrayUtil.grade` and `ArrayUtil.sortby`, `teq`, `Assert.equal` and `Assert.not-equal`, `TypeUtil.exclude` and `TypeUtil.extract` (2026-12-04), and the words whose answer is a union — `tor`, `tany`, `tand`'s unions, `tpartial` (2026-12-05), and a store's key a host hands the kernel (`core.StoreKey`, 2026-12-05), and the sites where a unification is one test among others — a declared return, a typed container's write, a child class's field, `TypeUtil.merge` — and `is` over a container that holds itself (2026-12-05), and a dispatch's match, which took the next signature, a catch-all among them, for a test it could not read to its end (2026-12-05), and the engine's probes on the matcher — a parked word's commit at a statement boundary, a closed window's stack match, a fn value's, a reach-read fn's claim on the next token and a value call's widening (2026-12-05), and a callback's choice of its signature, which took the catch-all after a signature whose test it could not read to its end, and `is` over a predicate it could not read to its end (2026-12-05), and the property tester's shrinker over a flexible list that holds itself (`Test.check-prop`), and an interpolation hole, which made up the type `String` for a value past the bound that a canon body gives a text (2026-12-05) | the nesting count that closed NUR528: probing what else reaches the Go stack's ceiling (2026-12-03), against the CLI |
| [NUR538](#nur538) | Concurrent branches that call a function of the same module run on that module's ONE registry: a fork isolates a branch from its parent and its siblings, but a function runs where it was defined — three `TimeUtil.await` branches calling one module's function are 299 data-race reports under the race detector (the module registry's engine pool, tape, args stack, def table and context stack, written from three goroutines); a predicate type's body likewise runs on the registry that defined it, from a serve-raw connection's goroutine (2026-12-05) | the nesting count that closed NUR528: checking whose goroutine a count shared between registries belongs to (2026-12-04), against lang/go under `-race` |
| [NUR539](#nur539) | The context written into a store it holds, or into itself through an older handle, IS written — the refusal of a store written into itself (`store_cycle`) reads layers, and each of those is another layer than the one written — and from then on the context holds itself and loses its writes: after `(context dot __sys dot fs) set s (context)`, `context set q 1 end context has 'q'` is `false`, and so it is after `def c (context) end do [ context set me c ]` | the refusal that closed NUR527: measuring which writes of a store into a store it reaches (2026-12-04), through the shipped words and core/go |
| [NUR540](#nur540) | A store prints as Go's dump of ONE of its layers, heap addresses among it: after `context set a 1 end context set b 2`, `(context)` — and `canon` of it, an interpolation of it, a diagnostic that shows it — is `Store(&{Ideal/Store map[b:2] map[] 0x17bc93365ec0 <nil> })`: the last write alone, and another text every run | the same measuring (2026-12-04), against the CLI; the Lean specification states no print of a store for this reason |
| [NUR541](#nur541) | A type defined inside a map literal's member, or inside a loop's body, is refused by the check pass, where the program runs: `{u:(def L Integer end 1)}` is `{u:1}` under `--no-check` and a `type_error` (`name part "L" … conflicts with an existing type name`) under the check — the top-frame constant fold runs the member twice and a type's name stays reserved after its binding is rolled back (NUR418). A list member, and a member with an effect, are not folded and pass. A loop's body is the same fault at another site: `for [0 2] [ def U String ] 5` is `5` under `--no-check` and the same error under the check, the body's analysis rounds releasing no reservation either | Pending — proposed: resolve by fix |
| [NUR542](#nur542) | `tany []` answers `Never` and `tall []` answers `Any` — the identities of their folds — where `boru describe` says of each "Errors on an empty list"; no row pins either | Pending — the maintainer's to rule |
| [NUR543](#nur543) | An error a constructor word raises while `def` collects it is positioned at the `def`: `def X gen [T T] …` points at `def`, `def X (gen [T T] …)` at `gen`; and `gen_without_constructor` has no position in either form | Pending — proposed: resolve by fix |
| [NUR544](#nur544) | A name read as a map literal's member at the top of a program is reported `unused_def`: `def n 3 end def m {u:n} end m` warns that `n` is never used, where the list `[n]` and a map inside a function body do not — the top-frame constant fold reads the name with the check pass off | Pending — proposed: resolve by fix |
| [NUR545](#nur545) | Nothing bounds how many branches are alive at once: `await` starts every body it is given, each on a fork of the registry, and a function that awaits two calls to itself — `def f fn [[n:Integer][Any][ TimeUtil.await [[ f (n add 1) ] [ f (n add 1) ]] ]] f 0` — held 1.9 GB after two seconds and was still doubling; every branch of it is within the nesting limit. An `await` over 200,000 bodies and 200,000 pending timers do the same without recursion | bounding a recursion through `await` in depth (which closed NUR536 and NUR537): asking what the bound does not reach (2026-12-04), against the CLI |
| [NUR546](#nur546) | A `behave` slot other than `canon` on a refined list, map or flexible container changes its print to Go's dump of the payload: after `def T (refine List) behave size/q (fn [[xs:T] [Integer] [42]])`, a `def t:T [1 2]` prints, and is `canon`, as `T({[1 2]})`, which reads back as a `syntax_error`, and a refined map's as `U({0x1e1a7d080660})`, a heap address that differs from run to run; with no slot each prints as the list or map it is | an independent review of the first bounding of NUR535 (2026-12-04), against the CLI |
| [NUR548](#nur548) | A source nested to the parser's bound costs far more than its size: each XML `${…}` hole is parsed on a parser of its own, held while the holes inside it parse — 5,000 nested holes, 50 KB of source, allocate 553 MB and take 2.1 s — and an error inside nested interpolations is wrapped once a level, each wrapper built from the text inside it: 20,000 nested backtick templates (60 KB) are refused after 3.1 GB and 2 s, with a 320 KB message | bounding an XML literal's nesting (NUR547): measuring what the bound admits (2026-12-04), against parser/go |
| [NUR549](#nur549) | parser/ts does not bound an XML literal's nesting: parser/go takes 10,000 nested elements and refuses the next with `evaluation_limit`, where parser/ts fails between 3,000 and 3,200 with a `syntax_error` on the next tag name — its scan recursion overruns Node's stack — after time quadratic in the depth (7 s at 10,000); no corpus row is that deep | the same measuring (2026-12-04), parser/go against parser/ts on Node 22 |
| [NUR550](#nur550) | `Fmt.render` answers a string past the cap on a word's string result: it pads each line it breaks with its doc's indent, up to 64 KiB a line, and an `indent` doc's `by` is any integer, so a doc of 4,501 hard lines under `by:65536` answers 295 MB (1.1 GB of memory), where `StringUtil.repeat` refuses a result past 256 MiB | bounding the formatter's work (NUR535): measuring the doc renderer beside it (2026-12-04), against the CLI |
| [NUR551](#nur551) | A canon body that the nesting guard refuses is shown as its failure's text, where one refused at the depth bound is refused: with 12,000 types, each of whose `behave canon/q` body renders the value inside it, `canon` of the outermost answers 20,351 characters — 9,999 `<`, then `<T canon-error: [boru/evaluation_limit]: evaluation nested too deeply — …>` with the guard's hint, then 9,999 `>` | the sweep of every word over a value nested past the bound (NUR535): settling a chain of `behave` bodies (2026-12-05), against the CLI |

Pending records normally use a compact form (rule / divergence /
evidence / documentation status, plus a proposed verdict where one is
obvious). A record argued to a **resolve-by-fix** verdict keeps the
compact form and appends the verdict, since the fix — not prose — is
what will close it; a record **re-opened from Allowed** keeps the
argued form it already had, with the superseded allowance retained as
data. Expansion to the full argued form is what an **Allowed** verdict
requires.

---

## NUR000 — Boolean arithmetic is a defined error {#nur000}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-22

**Rule:** the six arithmetic words (`add`/`sub`/`mul`/`div`/`mod`/`pow`)
are total within every scalar type and every Micron kind (REFERENCE.md
§"Within-type operations").

**Divergence:** `Boolean` is the one scalar family excluded, for all six
ops: `add true false` raises `[boru/type_error]: add: arithmetic is not
defined on Boolean`.

**Why allowed:** Boolean carries the logical words (`and`/`or`/`xor`/
`not`) instead; every candidate arithmetic (C-style promotion, GF(2)) is
arbitrary, and would be silently accepted where a loud error teaches
the logical vocabulary. The refusal is a **registered** `[Boolean
Boolean]` signature with a pinned message (the `setMicron` precedent),
not an opaque dispatch miss; check mode mirrors it; and the signatures
are CoreDefault, so `refine Boolean` can still extend a word by
specificity.

**Evidence:** `lang/go/native/native_scalar_ops.go` —
`booleanArithHandler` / `booleanArithError` / `booleanArithReturns` and
the six erroring signatures. REFERENCE.md §"Within-type operations"
("**`Boolean`** arithmetic is a **defined error**").
`lang/spec/scalar-micron-ops.tsv` (all six pinned as errors);
`lang/spec/open-words.tsv` (the refine escape and its negative twins).

---

## NUR001 — `convert Boolean` coerces by presence, not content {#nur001}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-22; re-affirmed
2026-07-31 (`design/legacy/NUR-RESOLUTION-PLAN.0.ignore`)

**Rule:** `convert <ScalarType> <String>` parses the string's content:
`convert Integer "42"` → `42`, `convert Float "1.5"` → `1.5`.

**Divergence:** `convert Boolean "false"` → `true`. Boolean conversion
applies the truthiness rule — `false`, numeric zero in any leaf
(`0`/`0.0`/`0d0`) and `""` are false — and never inspects a String's
characters.

**Why allowed:** `convert Boolean` shares **one** coercion rule
(presence) with `if`-condition truthiness and `make Boolean`, specified
in `design/TRUTHINESS.0.md`; parsing content would fork truthiness into
two rules, a worse non-uniformity. Content parsing is an opt-in: `convert Boolean {truthy: true}` parses the YAML
tokens (`y`/`yes`/`true`/`on`, `n`/`no`/`false`/`off`,
case-insensitive), falls back to presence for anything else, and is
inert for non-Boolean targets.

**Evidence:** `lang/go/native/native_type.go` — `coerceBooleanTruthy`
and the `truthy` option plumbing. REFERENCE.md ("**`convert Boolean` is
presence coercion; `{truthy: true}` opts into YAML parsing**", and §`if`:
"the exact same rule as `convert Boolean` and `make Boolean`").
`lang/go/native/native_type_convert_seam9_test.go` (both modes, positive
and negative); `lang/go/native/integration_coverage_test.go` (`'false'
convert Boolean` → `true`).

---

## NUR002 — Value enumeration exhausts finite domains; Boolean is the built-in instance {#nur002}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-22; rewritten
2026-07-31 to state the general rule rather than a Boolean special case

**Rule:** exhaustive coverage of any **finite** domain needs no default
branch. For a scalar scrutinee a default-less `case` proves
exhaustiveness through type clauses, `[is T]` predicates,
comparison-predicate / refinement interval unions, or — when the domain
is finite — by enumerating its values. An infinite scalar can never be
covered by enumeration (`case n [1 … 2 …]` cannot cover `Integer`).

**Divergence (apparent):** Boolean is covered by its values: `case b
[true 1 false 0]` is statically exhaustive with no default, and `case b
[true 1]` is a `case_not_exhaustive` check error (`uncovered: false`).

**Why allowed:** the rule, not a special case: Boolean is the built-in
two-value pseudo-enum. Enumeration coverage follows from cardinality (a
sound proof) through the channel enum members use (`def Color (red/q tor
…)`). Enums specialise disjunct types, so the principle is **finite
disjunct exhaustiveness** — documentation should present Boolean that
way. Unscheduled follow-on (`design/legacy/NUR-RESOLUTION-PLAN.0.ignore`):
finite dependent scalar types join the same channel, declarable by
enumeration (`{2,3,4}`-style) and represented symbolically.

**Evidence:** REFERENCE.md §"`case` — dispatch and exhaustiveness"
("**Boolean, by `true` and `false`**", with the negative example).
`lang/spec/case.tsv` §6 (true+false cover Boolean, beside the union and
enum coverage rows that share the mechanism).

---

## NUR003 — `and`/`or` select an operand; the rest of the boolean family returns strict Boolean {#nur003}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-22; re-affirmed
2026-07-31 (`design/legacy/NUR-RESOLUTION-PLAN.0.ignore`)

**Rule:** the boolean family returns strict `Boolean`: `not`, `xor`,
`any`, `all` and the `boru:logic-util` gates (`nand`/`nor`/`xnor`/`iff`/
`implies`) coerce by truthiness and yield `true` or `false`.

**Divergence:** `and` and `or` are value-selecting short-circuit
connectives that return whichever operand decided the result: `1 and 2`
→ `2`, `false 5 and` → `false`, `0 9 or` → `9`.

**Why allowed:** deliberate Lisp/Python semantics — the operand form
composes directly (`x or default`, with `otherwise` as the None-aware
variant), and a strict Boolean is one `not not` or comparison away. It
is documented at the word table, and check mode types the result
precisely (`foldOrJoin` folds statically decided selections, otherwise
the join of the operand types), so static analysis never degrades to
`Any`.

**Evidence:** `lang/go/native/native_boolean.go` — `andHandler` /
`orHandler` (operand return) vs `notHandler` / `boolBinaryNative` /
`anyHandler` / `allHandler` (strict), and `foldOrJoin`. REFERENCE.md
§Boolean ("**`and` / `or` return an operand, not a coerced boolean.**").
`design/TRUTHINESS.0.md` §"The connectives" — short-circuiting,
evaluation order, which operand returns, static typing.

---

## NUR004 — Boolean, Atom and Bytes have no lattice subtypes {#nur004}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-22; clarified
2026-07-31

**Rule:** the scalar branch families carry structural leaves: `String`
has `EmptyString`/`ProperString`, `Number` has `Integer`/`Float`/
`BigInteger`/`BigDecimal`, `Micron` its twelve kinds.

**Divergence:** `Scalar/Boolean`, `Scalar/Atom` and `Scalar/Bytes` are
leaf-less children of `Scalar` (no `True`/`False` nodes); Bytes is
registered from the language layer rather than in `builtinDecls`.

**Why allowed:** vacuous — nothing requires or dispatches on leaves.
The lattice holds **structural** leaves; `true`/`false` are
**value-level** members of a finite domain (NUR002), so `True`/`False`
leaves would be in the wrong layer. Value-level machinery covers what
subtypes would: `case` literal
coverage (not for Bytes — its domain is infinite), DepScalar refinements
(Integer, Float, Number, String, Boolean, Atom and Bytes each declare
themselves refinement bases, so `(Boolean gte true)` is the true-only
subset and `def Hi (Bytes gte (convert Bytes "m"))` constructs), and a
nominal split minted with `refine Boolean` / `refine Bytes`, which
dispatches by specificity.

**Evidence:** `core/go/typetable.go::builtinDecls` (the Scalar branch
layout). `core/go/depscalar.go` (`DeclareRefinementBase`, read by
`canonicalBaseType`). `lang/spec/case.tsv:75` (true+false cover
Boolean); `lang/spec/edge-types-1.tsv:82-85` /
`lang/spec/open-words.tsv:26-29` (`refine Boolean` dispatches).
`lang/go/native/native_bytes.go:23` (the `Scalar/Bytes` registration).

---

## NUR005 — String `add` is the sole cross-type exception to same-type arithmetic {#nur005}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-31
(`design/legacy/NUR-RESOLUTION-PLAN.0.ignore`)

**Rule:** scalar arithmetic is same-type — the six words are "applied
within a type, never across it" (REFERENCE.md §"Within-type
operations"). A cross-type pair has no signature and raises
`[boru/signature_error]`; a registered refusal raises a coded error
(`type_error` for `Big`⊕`Float`, Boolean arithmetic, cross-kind Microns,
`mul` on two Qions; `arith_error` for a Qion currency mismatch).

**Divergence:** `add` carries `[String Scalar]` / `[Scalar String]`
overloads that stringify the other operand (`add "x" 5` → `'5x'`), while
Atom `add` is `[Atom Atom]`-only and Bytes `add` `[Bytes Bytes]`-only.

**Why allowed:** concatenation-with-coercion is the commonest string
operation, and the coercion is total and canonical. The overloads need at least one String operand,
so they never concatenate two non-Strings: `add true 1` is a dispatch
miss (`signature_error`), not NUR000's registered `type_error`, while
two non-Strings of the same type keep their within-type arm (`add 1 2` →
3, `add a/q b/q` → `'ba'`). The String/Atom/Bytes occurrence-package
parallel is documentary, not an architectural grouping; an Atom is a
name and Bytes are raw octets, so stringifying would manufacture bugs.

**Evidence:** REFERENCE.md §"Within-type operations" states the
exception at the rule ("The **sole language-level exception** is
`String` `add` …"). `lang/go/native/native_math.go`
— the `[TString TScalar]` / `[TScalar TString]` overloads and the
"string-or-bust" comment; `native_scalar_ops.go` / `native_bytes.go` —
the within-type Atom and Bytes signatures. `lang/spec/arithmetic.tsv`
§3 — the concat battery with the `add true 1` / `add true false`
negatives.

---

## NUR011 — `eq` is identity for compounds, value for scalars {#nur011}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-23; `req`
follow-on recorded 2026-07-31

**Rule (as the verdict states it):** for Scalars, `eq` and `deq` are the
same and based on values; for Nodes and Ideals, `eq` is by reference and
`deq` by value.

**Divergence:** one word, two equality principles — `eq` compares
scalars by value but lists/maps/XML/instances by container identity
(`["a"] eq ["a"]` → false), so on compounds it disagrees with
`cmp`-equality.

**Why allowed:** identity ("the same container?", cheap and
aliasing-aware) and deep equality ("the same values?") are Scheme's
`eq?`/`equal?`, collapsed to two levels because they coincide on
scalars. Value-oriented words key on `deq`; `eq` is the aliasing probe.
Ideal kinds with no second level have `eq` = `deq`:
by value for handle-less `Error` (equal code, message, payload), `Word`
and the declared type values (`class` and refinements, `enum`/
disjunction, `fnsig`/`surface`, uninstantiated `gen`), compared
nominally; by reference for opaque handles (`Timeout`/`Interval`, the
`Module` descriptor, a sealed host `ExtensionPayload`).

`Store` and `Function` have both levels and take the rule as written
(`eq`: the `*StoreInstanceInfo` / identity token; `deq`: entries /
content as canon). A third word `req` (reference identity for all
values, constant-time where Bytes `deq` is O(n)) is an unowned
follow-on, not a non-uniformity.

**Evidence:** `eng/go/compare.go` — `ExactEqual` (scalar arm shared with
`DeepEqual` via `scalarFamilyEqual`, so the two cannot drift on a
scalar; `sameContainer` for compounds). `core/go/compare.go` — the
carve-out arms (`opaqueIdealExactEqual` / `opaqueIdealDeepEqual`,
`storeDeepEqual`, `errorInfoEqual`, `hostPayloadIdentity`,
`sameFnIdentity` / `fnStructurallyEqual`), each pinned by
`core/go/compare_nur031_test.go`. REFERENCE.md §Comparison ("**`eq` is
identity for compounds; `deq` is structural — by design**");
EXPLANATION.md §"Type ordering" ("**Two equalities, one rule.**");
`design/legacy/LISP-ANALYSIS.5.ignore`. `lang/spec/compare-restrict.tsv`
(per-kind rows); `lang/spec/module-array.tsv` (the collection words'
`deq` basis).

---

## NUR013 — Two ordering regimes: a lawful total order and IEEE relationals {#nur013}

**Status:** Allowed · **Verdict:** maintainer, 2026-08-02 (accepting
`design/legacy/NUR-EFFORT-TRIAGE.0.ignore`)

**Rule:** one ordering answer per value pair within one word family.

**Divergence:** `cmp`/`tcmp`/`sort` give NaN a slot (greatest; two NaNs
tie) while `lt`/`lte`/`gt`/`gte` apply IEEE unordered (always false):
`nan eq nan` → false but `nan cmp nan` → 0. Signed zeros mirror it:
`-0.0 cmp 0.0` → -1 while `-0.0 eq 0.0` → true and `-0.0 lt 0.0` →
false.

**Why allowed:** NUR024's semantic/deterministic split. The relationals
answer a mathematical question and obey IEEE-754 (§5.11: NaN false, ±0
equal). The total order must be total and antisymmetric or `sort` is not
a function — exactly IEEE §5.10 `totalOrder`. boru conforms for its one
quiet NaN (a single `nan` literal, sign unobservable — `nan -1.0 mul`
renders `nan` — no payload): above `+inf`, tying with itself. Ordering
by NaN sign and payload is vacuous, since no boru program can produce
them. The total
order slots −0 before +0 (`sort [0.0 -0.0]` → `[-0.0 0.0]`), with
Integer `0` and `0d0` at +0 so the cross-leaf triangle stays transitive;
the relationals' matching signed-zero carve-out is part of this
acceptance.

**Evidence:** `eng/go/compare_scalar_behaviors.go` (the NaN slot and
the Signbit tiebreak). `eng/go/compare.go` (the relational
unordered/signed-zero guards). `eng/go/compare_nan_test.go`,
`eng/go/compare_zero_test.go` (both regimes, positive and negative).
`lang/spec/float-special.tsv` (signed-zero and NaN sections),
`lang/spec/edge-scalars-2.tsv` (cmp/sort rows).
`design/IEEE-754-COMPLIANCE.8.md` §5.10; `design/TYPE-ORDERING.10.md`
§"NaN in the total order".

---

## NUR014 — Cross-leaf numeric magnitude equality depends on the leaf pair AND the value {#nur014}

**Status:** Allowed · **Verdict:** maintainer, 2026-08-02 (accepting
`design/legacy/NUR-EFFORT-TRIAGE.0.ignore`)

**Rule:** leaves of one family compare by magnitude: `1 cmp 1.0` → 0,
`1 eq 1.0` → true.

**Divergence:** whether the collapse holds depends on the leaf pair and
the value. Within one pair: Float↔BigDecimal collapses for dyadic
magnitudes (`0d0.5 eq 0.5` → true) and fails otherwise (`0.1 eq 0d0.1` →
false, an exact big.Rat compare). At one value: `9007199254740993 eq
9007199254740992.0` → true (Integer↔Float via float64) but
`0d9007199254740993 eq 9007199254740992.0` → false (BigInteger↔Float
exact).

**Why allowed:** it is honest — the Float `0.1` is the binary64 value
0.1000000000000000055511151231257827…, not one-tenth — and every
collapse that can hold exactly does (`1 eq 0d1`, `0d0.5 eq 0.5`).
Rounding BigDecimal through float64 would equate distinct values,
defeating BigDecimal and the exactness design that makes Big⊕Float
arithmetic an error.
Python agrees (`Decimal('0.1') == 0.1` → False).

**Evidence:** `eng/go/compare_scalar_behaviors.go` —
`numberCompareBehavior.Compare` and `toRatExact` (comments cite the
Python precedent). REFERENCE.md:195-200 (the user-facing statement).
`lang/spec/bignum.tsv:47-63` (collapses that hold and `0.1 eq 0d0.1` →
false); `lang/spec/edge-scalars-1.tsv:24-25` (both `cmp` directions).

---

## NUR018 — Store and Error are excluded from `make` {#nur018}

**Status:** Allowed · **Verdict:** maintainer, 2026-08-02 (accepting
`design/legacy/NUR-EFFORT-TRIAGE.0.ignore`)

**Rule:** `make` instantiates the structural type-kinds; the kernel guide
groups Record, Options, Table, Class, Store, Error and the Micron family
as the structural set (eng/go/CLAUDE.md §"Where a Type Lives" rule 4 —
now clarified as a statement of kernel residence, not of
`make`-constructibility).

**Divergence:** `make Store {}` and `make Error {message:"x"}` raise
`[boru/unsupported]: make: unsupported target type`; Store and Error
construct only through their dedicated words.

**Why allowed:** `make` instantiates **schema-bearing** kinds against
their declared shape. Store and Error have no schema, and constructors
a bare `make` cannot honour: a Store IS its position in the context
machinery (`StoreInstanceInfo`'s parent chain and COW layers,
established by `eng/go/registry.go`'s context words — a detached `make
Store {}` would have to invent its parent), and an Error's identity is
its passage through `raise`/`trap` (`describe raise`: "construct an
Ideal/Error"), which stamps code and context. The exclusion is a loud
coded error.

**Evidence:** `core/go/core_make.go` — `registerKernelIdeals` (:815)
registers no Ideal for Store or Error, so the target falls through to
`MakeConvert` (:1066), whose default arm (:1112) raises; `isTypeLike`
(:31) is not the gate. `eng/spec/make.tsv` (both exclusions pinned as
ERROR). eng/go/CLAUDE.md rule 4 (the clarification). REFERENCE.md
(`make` states the exclusion and names the dedicated constructors).

---

## NUR019 — `slice` is a core sequence word, not a String straggler {#nur019}

**Status:** Allowed · **Verdict:** maintainer, 2026-08-02 (accepting
`design/legacy/NUR-EFFORT-TRIAGE.0.ignore`)

**Rule:** the string vocabulary moved to `boru:string-util`; moved words
are not available unqualified (lang/go/CLAUDE.md §"Package layout").

**Divergence:** `slice` stays core and unqualified, and `boru describe`
files it under `list`, not `string`.

**Why allowed:** `slice` is not a String-family word but a core
**sequence** word — nine unqualified signatures over String, List and
Bytes, kin of `size`/`take`/`reverse`, which stayed core for the same
reason; moving it would split one polymorphic word. The misleading
filings (REFERENCE's string table, the describe category text) were
fixed with the verdict; `list` stands as the sequence home.

**Evidence:** `lang/go/native/natives.go:372-385` and
`lang/go/native/native_bytes.go` (one polymorphic word); `boru describe
slice`. REFERENCE.md:1160 (the string-table row names it a core
sequence word, see NUR019). `lang/go/native/help/help_categories.go`
(the string category points at core `slice`).
`lang/spec/edge-scalars-3.tsv:45-53`, `corpus-core.tsv:119`,
`corpus-structures.tsv:14` (string and list behaviour; the two-argument
negative-start form at `edge-scalars-3.tsv:47,52`).

---

## NUR020 — `print` stays in core; every other IO word is namespaced {#nur020}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-31
(`design/legacy/NUR-RESOLUTION-PLAN.0.ignore`)

**Rule:** the IO vocabulary lives in `boru:io` (`IO.printstr`,
`IO.read`, `IO.write`, …); moved words are not available unqualified.

**Divergence:** `print` alone stays in core, unqualified.

**Why allowed:** `print "Hello, World"` must be a complete first
program, with no `import`, as in practically every mainstream language.
That outweighs family symmetry for exactly one word; everything programmatic
(`printstr`, streams, `read`/`write`, `trace`) still demands the import.
A second unqualified IO word would need its own NUR.

**Evidence:** `lang/go/native/native_print.go` and `register.go` (the
single core IO registration); `io_module.go` (everything else).
`lang/go/CLAUDE.md` §"Package layout" ("only `print` stays in core");
ADR-004 §Consequences argues `print`'s forwardness, a separate question.
`boru -e 'print "Hello, World"'` runs with no import; HOWTO.md uses it
unqualified throughout.

---

## NUR022 — `del` covers a fraction of `set`'s containers {#nur022}

**Status:** Allowed · **Verdict:** maintainer, 2026-08-14 (the container
gap itself was fixed 2026-08-02 under the 2026-07-31 resolve-by-fix
verdict, `design/legacy/NUR-RESOLUTION-PLAN.0.ignore`)

**Rule (as restated 2026-08-14):** the storage-column words cover the
same **keys** — a key `set` can write, `del` can remove. Slots are out
of scope: a declared Class field and a List index are positions, not
keys.

**Divergence:** `set` can write a declared Class field and `del` cannot
remove it (nor a List index: the List refusal names pop / shift /
`ArrayUtil.remove-at`). Otherwise both words carry the same eleven
containers and key shapes, 19 signatures each; Class, Micron and the
Lists refuse through registered signatures with their own messages.

**Why allowed:** the inverse of writing a slot is writing another value,
not deleting it — an instance missing a declared field would not satisfy
its type, and removing a List index shifts the tail. One line, drawn
twice. `del` earns its place because an absent key and a
key bound to `none` are distinct through `has`/`size`/`keys`/`eq`:
`({a:1 b:2} del b) eq ({a:1 b:2} set b none)` → false. Deliberately not
closed here: through `get` the two are indistinguishable (both `typeof`
`None`, both `eq none`) — that belongs to the **sentinel-values
programme**, which decides whether a distinct miss sentinel exists and
does not reopen this record.

**Evidence:** `lang/go/native/native_del_symmetry_test.go` (same
container set and key shapes, failing in both directions).
`lang/spec/flex.tsv` §12 (the per-container contract and refusals).
`eng/go/store_tombstone_test.go` (Store's copy-on-write `CowDel`).

---

## NUR024 — Two orderings by design: semantic (`cmp`) and deterministic (`tcmp`) {#nur024}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-31
(`design/legacy/NUR-RESOLUTION-PLAN.0.ignore`)

**Rule:** one comparison vocabulary, one totality regime.

**Divergence:** `cmp`/`lt`/`lte`/`gt`/`gte` raise `[boru/incomparable]`
across families (`cmp true 1` errors), `eq`/`neq`/`deq` are total (`1 eq
"1"` → false), and `tcmp` is an unrestricted total order — so `cmp` and
`tcmp` answer differently for the same pair.

**Why allowed:** two orderings, deliberately. **Semantic** ordering
(`cmp` and the relationals) asks "which is greater, as values in one
domain?" and rejects meaningless comparisons, catching a real type
error where it is cheapest. **Deterministic** ordering (`tcmp`) is a
stable total order over everything (signature order, map-key walks,
reproducible sorts) and never rejects. Equality is total in both because "the same value?" has an
answer across families (no) where "which is greater?" does not. An ADR
stating the split is a recorded candidate (ADR candidate 5 in the
resolution plan).

**Evidence:** REFERENCE.md §Comparison — the ordering words are
"**family-restricted**" (:1202-1206), `tcmp` is "the **unrestricted**
total order" (:1208), and "Only the **ordering** words restrict"
(:1214-1216). `eng/go/compare.go` (the family restriction);
`eng/go/compare_types.go` (tcmp's Rank-based order).
`lang/spec/compare.tsv`, `lang/spec/compare-restrict.tsv` (both regimes,
positive and negative).

---

## NUR039 — `slice` with a negative start silently ignores its end argument {#nur039}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-30

**Rule:** an argument is honoured or refused, never ignored;
out-of-domain indices clamp predictably (`slice 5 6 "abc"` → `''`,
`slice 0 5 "-"` → `'-'`).

**Divergence:** a negative start collapses `slice start end s` to the
two-argument "drop N from the end" form and discards `end`; the
count-from-the-end convention is documented, the dropped `end` is not:

```
slice -3 -1 'abcde'   →  ab
slice -3  2 'abcde'   →  ab
slice -3  5 'abcde'   →  ab
slice  1  3 'abcde'   →  bc     (the positive form honours end)
```

**Why allowed:** callers avoid the spelling by clamping — a negative
start (say, a failed `indexof`'s `-1`) is usually a call-site bug, not
an intent to count from the end — and honouring `end` or refusing the
combination would change a core sequence word. The acceptance rests on
an upstream guard: `cut` rejects `lo < 1` before slicing. That guard is
load-bearing — `cut-chars-rng` (utils/cut.boru:329-335) clamps only the
end, so a start of 0 reaching it would reproduce this collapse.

**Evidence:** the four calls above. `utils/cut.boru:165,180`
(`cut-point` / `cut-span` reject `lo < 1`) and
`utils/tests/cut_test.boru` (the rejection and clamping at both ends).
No spec row pins the three-argument collapse. NUR019 (where `slice`
belongs) is an independent question.

---

## NUR040 — `set` quotes a bare computed key where `get` refuses it {#nur040}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-30

**Rule:** sibling accessors treat their key argument the same way, and a
program that means a variable's value does not silently get its name.
The intended split (lang/go/CLAUDE.md): `dot`/`dotr` quote a bare word
as a literal field name, `get`/`getr` evaluate it.

**Divergence:** `set` has a quoting `Atom/q` key slot that `get` lacks:

```
def k "aa"   {} set k 1     →  {k:1}      # the NAME was stored
def k "aa"   {} set (k) 1   →  {aa:1}     # the VALUE
def k "aa"   {aa:1} get k   →  1          # get EVALUATES k
```

`boru check` reports only `unused_def: def k is never used` (which
neither alternative triggers); in real code, a loop builds its whole map
under one literal key.

**Why allowed:** the asymmetry leaks from the deliberate `dot`/`get`
split, and the quoting slot has a real purpose (`set name value store`
reads well). Making `set` evaluate its key would change a core word that
shipped code relies on. Optional improvement: a check advisory when a
bare word in a quoting slot is also a live binding.

**Evidence:** the three calls above. Avoiders: `utils/` (`(quote k)`
at all 117 literal keys) and `lang/go/modules/cli.boru` (`(quote …)` at
75 sites, `set (nm) …` at 8; house rule at cli.boru:53-54). Reliers:
`lang/go/modules/vault_tui.boru` (shipped, `//go:embed`-ed; 77
bare-word key sites, e.g. `state set screens …`), `kg/report.boru:334`,
`design/examples/apps/todo-tui.boru:52` and the linguist samples.
lang/go/CLAUDE.md:303-316 (the "**`dot` / `dotr` vs `get` / `getr`
(CRITICAL)**" bullet). Since 2026-08-21 `has` evaluates its key like
`get` (maintainer direction; `lang/spec/corpus-core.tsv`, incl. the
`ERROR:undefined_word` negative), so this covers `set` alone.

---

## NUR046 — `boru fmt` is not idempotent: one pass is not a fixed point {#nur046}

**Status:** Allowed · **Verdict:** maintainer, 2026-07-30

**Rule:** a formatter is idempotent — `fmt(fmt(x)) == fmt(x)` — so a
`make fmt` target converges and a check can be a single-pass diff.

**Divergence:** a `def name fn [[params] [Returns] [body]]` whose header
does not fit the width lays out differently on pass 1 and pass 2; passes
2..n are identical.

```boru
# m.boru, as hand-written:
def cat-format fn [[line:String k:Integer numbered:Boolean ends:Boolean] [String] [
  def body (if ends [(join "" [line "$"])] [line])
  join "" [body "\n"]
]]
```

```
$ boru fmt m.boru && cat m.boru          # pass 1
def cat-format fn
  [[line:String k:Integer numbered:Boolean ends:Boolean] [String] [
  def body (if ends [(join "" [line "$"])] [line]) join "" [body "\n"]
]]

$ boru fmt m.boru && cat m.boru          # pass 2 — different, and stable
def cat-format fn
[[line:String k:Integer numbered:Boolean ends:Boolean] [String]
      [def body (if ends [(join "" [line "$"])] [line]) join ""
          [body "\n"]
      ]
  ]
```

Cause: root-level newlines emitted by pass 1 change how pass 2 segments
statements. Costs: a `fmt` inside `all:` never converges in one run;
statement boundaries stop being visible (pass 1 joins two statements,
pass 2 indents one as a continuation); and non-canonical input is
untested, since the formatter's gates run on the canonical corpus.

**Why allowed:** formatting does not change behaviour — all 995 `utils/`
cases pass either way, and every affected file still passes `boru check`
— so the cost is tidiness, not correctness. Running `fmt` twice is not
the fix (the pass-1 layout is the unreadable one); the fix, when
scheduled, carries a guard: format every `.boru` twice, second pass a
no-op, with a non-canonical fixture.

**Evidence:** the repro above; the 2026-08-02 sweep — 19 of 122 `.boru`
files non-idempotent (all 12 `utils/*.boru`, shipped
`lang/go/modules/cli.boru`, `sift.boru`, `vault_tui.boru`, two
`design/examples`, two `editors/linguist/samples`), while all 11
`utils/tests/*_test.boru` sit at their fixed point. `utils/Makefile` keeps `fmt` out of `all`, citing
this record. `kg/Makefile:11,25-28` puts `fmt` in `all` and claims
idempotence — false in general, harmless because kg's sources are at
their fixed point; `kg/README.md` and `make fmt-docs` assume it too. The cause:
`design/legacy/NUR-EFFORT-TRIAGE.0.ignore:139-148`.

---

## NUR062 — Numeric marker letters are lowercase-only while every other letter in a literal is case-flexible {#nur062}

**Status:** Allowed · **Verdict:** maintainer, 2026-08-14 (recorded
2026-08-11 from the maintainer's PR #339 decision)

**Rule:** one lexical convention per kind of thing — letters inside a
numeric literal are either case-significant or not.

**Divergence:** the four marker letters are lowercase-only (`0x`, `0o`,
`0b`, `0d`; `0XFF` raises `[boru/syntax_error]: numeric prefix must be
lowercase: 0XFF`), while hex digits and the exponent marker take either
case (`0xff == 0xFF`, `1e3 == 1E3`). The rule governs literals only: in
a name position (`0XFF/q`, `0XFF/r`, `0XFF/t`, a bare map key
`{0XFF: 1}`) either case is a name, and `0d12` / `0D12` both decode as
lenient text through `StructUtil.parse`, since `0d` is not a DATA
numeric.

**Why allowed:** a marker spells syntax; digits and exponents are
content. `0XFF` is almost always a typo, while `0xAB`/`0xab` and
`1E3`/`1e3` carry no such signal — the refusal is a diagnostic.

**Evidence:** `parser/spec/parse.tsv` (8 refusal rows, and 5
name-position rows under §"the lowercase-only rule governs numeric
LITERALS"), `parser/spec/data.tsv` (4 refusal rows, and 3 rows under
§"the 0d big-number prefix is not a DATA numeric"),
`parser/spec/lex.tsv` (2 token rows) — each re-rendered by both port
runners. REFERENCE.md §"Numeric literals" (rule and scope). Both editor
grammars (tree-sitter, pygments) reject uppercase markers.

---

## NUR070 — `if` reads a List condition as CODE while every other truthiness consumer coerces it {#nur070}

**Status:** Allowed · **Verdict:** maintainer, 2026-08-15 (recorded
2026-08-14, surfaced by NUR053's fix)

**Rule:** one truthiness model, applied by every construct that coerces
a value to a Boolean (`design/TRUTHINESS.0.md`, the One Truthiness
Model).

**Divergence:** a List. `make Boolean` and `convert Boolean` coerce it
by presence; `if` runs it as a code body and takes the truthiness of
what it leaves, so the same bound value gets opposite answers:

```
def xs [0]   if xs ['T'] ['F']        # → 'F'     the body runs, yields 0, falsy
def xs [0]   convert Boolean xs       # → true    non-empty list is present
def xs [0]   make Boolean xs          # → true

def xs []    if xs ['T'] ['F']        # → [boru/runtime_error]: if: condition
                                      #   produced no value
def xs []    convert Boolean xs       # → false
def xs []    make Boolean xs          # → false
```

Every other shape (Map, `none`, String, every numeric leaf) agrees.

**Why allowed:** a List in a condition position is CODE — what a
concatenative language means by a bracketed body there; `if [ … ]
[then] [else]` spells a computed condition, and the truthiness model
governs values, not code positions. The accepted cost: the model has one
shape-shaped hole, and `if xs` over a bound list stays a sharp edge.
Not taken: coercing an already-evaluated condition while a literal stays
code (the spellings stop being interchangeable), or naming the
ambiguity in the empty-case error.

**Evidence:** `lang/spec/edge-scalars-3.tsv` (the NUR053 domain block:
the Map/None agreement rows and the three List rows showing the split).
`core/go/core_helpers.go` `CoerceBoolean` (the presence rule the two
constructors share). `design/TRUTHINESS.0.md` §2 (states the domain and
names this split). `lang/go/context_boundary_differential_test.go` (the
"if code-body condition" row).

---

## NUR366 — a file-module fn's return-contract error is rendered over the wrong file's text {#nur366}

**Status:** Pending (notes only) · **Recorded:** 2026-10-02 · **Narrowed:** 2026-11-27 (the compiled replay's `internal_error` went with the compiled lane; what the record had noted of the interpreter's own rendering remains) · measured at d1db0f8 · surfaced downstream (the voxgig-boru/decision migration)

**Rule:** a diagnostic's position is drawn over the source it was taken
in, and a position in another file names that file — as the second label
below does.

**Divergence:**

```
# lib.boru
def tail-arity fn [[m:Map] [Any] [ def r (m get "x") 10 r ]]
export "L" { tail-arity: tail-arity/v }

# main.boru
import "./lib.boru" L.tail-arity {x: 5}

boru -no-check main.boru
  error: [boru/type_error]: tail-arity: expected 1 return value(s), got 2 — [10 5]
    --> 1:21
    1 | def tail-arity fn [[m:Map] [Any] [ def r (m get "x") 10 r ]]
                            ^ tail-arity: expected 1 return value(s), got 2 — [10 5]
    --> <dir>/lib.boru:1:28
    1 | def tail-arity fn [[m:Map] [Any] [ def r (m get "x") 10 r ]]
                                   - the declaration of `tail-arity` expects 1 return value(s)

boru check main.boru     (and plain `boru main.boru`, which its pre-flight check stops)
  check: 1:36: [error] type_error: tail-arity: expected 1 return value(s), got 2 — [10 Integer]
    1 | import "./lib.boru" L.tail-arity {x: 5}
                                           ^^^^^^^^^^
```

The code and the message are right. The run's first label is the CALL's
position (`main.boru` 1:21, the `L`) drawn over line 1 of `lib.boru`; the
check's is the module body's first token (`lib.boru` 1:36, the `def`)
drawn over line 1 of `main.boru`, with no file named. For `def two fn
[[m:Map] [Any] [ 10 (m get "x") ]]` on line 2 of the module, called as
`L.two {x: 5}` at 4:4 of the caller, the run draws `--> 4:4` over lines
2–4 of the module file and the check draws the module's `2:29` over the
caller's blank line 2. An error raised INSIDE a module fn's body is
labelled with the module file and drawn over it (`def boom fn [[m:Map]
[Any] [ raise oops/q "x" ]]` on the module's line 1: `-->
<dir>/lib.boru:1:30`), and the same fn defined in the calling file is
drawn right — so what loses its file is the contract's call-site label on
the run, and on the check every diagnostic taken in a file-module fn's
body (an `unused_def` warning for a `def` on line 3 of a module is drawn
at `3:7` of the importing file likewise).

**Proposed verdict:** resolve by fix — the call-site label keeps the
caller's source, and a check diagnostic taken in a module body names the
module file.

---

## NUR373 — the check pass refuses a `[List]`-declared fn whose result is `r.list-of` over its `r:Map` param {#nur373}

**Status:** Pending (a check false positive) · **Recorded:** 2026-10-02 · **Narrowed:** 2026-11-27 (the compiled lane's repeated draw went with the lane; the false positive the record had noted beside it remains) · measured at d1db0f8 · surfaced downstream (the voxgig-boru/aless migration)

**Rule:** the check pass refuses only a program the run would refuse.
`boru <file>` runs it as a pre-flight, so a false positive stops a correct
program.

**Divergence:**

```
import "boru:rand"
def g fn [[r:Map] [List] [ r.list-of [r.int 0 999] 4 ]]
print (g (Rand.with-seed 7))
  boru check <file>       2:28: [error] type_error: g: return value 1: expected List, got Integer
  boru <file>             the same error, from the pre-flight check; nothing runs
  boru -no-check <file>   [550, 417, 502, 54]
```

The grouped body (`[ (r.list-of [r.int 0 999] 4) ]`) is refused alike,
and a `[String]` declaration is refused as `expected String, got Integer`
where the run raises `expected String, got List`: the pass types the
member call's result as an Integer. Clean on the check, with the same
list on the run: the declared return `[Any]`, the param typed `r:Any`,
the result bound first (`def xs (r.list-of [r.int 0 999] 4) xs`), and a
module-level `r` read from a 0-arg fn.

**Proposed verdict:** resolve by fix, in the check pass.

---

## NUR374 — the check pass refuses a `var`-bound `r` read in `r.list-of`'s element body inside an `each` callback {#nur374}

**Status:** Pending (a check false positive) · **Recorded:** 2026-10-02 · **Narrowed:** 2026-11-27 (the compiled `check-prop` failure went with the compiled lane; the check pass's refusal the record had noted beside it remains) · measured at d1db0f8 · surfaced downstream (the voxgig-boru/aless migration)

**Rule:** as [NUR373](#nur373) — the check pass refuses only a program
the run would refuse.

**Divergence:**

```
import "boru:rand"
def rs [(Rand.with-seed 7)]
print (rs each [ var [[r] (r.list-of [r.int 0 999] 4) ] ])
  boru check <file>       3:39: [error] undefined_word: undefined word: r     (the element body's `r`)
                          3:39: [error] no_signature: cannot call `dot` — no signature matches the arguments; got (Atom, Word) …
  boru <file>             the same two errors, from the pre-flight check; nothing runs
  boru -no-check <file>   [[550, 417, 502, 54]]
```

The run reads the `var`'s `r` in the element body; the pass does not see
the binding there. It refuses the def-bound spelling too (`var [[r] def
xs (r.list-of [r.int 0 999] 4) xs ]`). Clean on the check: an element
body that reads no `r` (`[1]`), a draw outside a body (`var [[r] (r.int 0
999) ]`), the same `var` at the top level (`(Rand.with-seed 7) var [[r]
print (r.list-of [r.int 0 999] 4) ]`), a named fn whose PARAM is `r`
(declared `[Any]`; declared `[List]` it meets NUR373), and a program that
also has a top-level `r` — the pass is then silent, with a different `r`
in reach. Probably the check pass's face of [NUR381](#nur381) (the
element body is a literal the pass still holds when the `var` names are
gone); read from the shape, not proven.

**Proposed verdict:** resolve by fix — the element body sees the bindings
of the code that calls `r.list-of`, in the check pass as on the run.

---

## NUR377 — `boru:test` mints its record types from a fresh ID counter: a user type is `teq` to an unrelated `Test` type {#nur377}

**Status:** Pending · **Recorded:** 2026-10-02 · **Narrowed:** 2026-11-27 (the compiled return check and `is`, which looked the declared type up by ID, went with the compiled lane; the colliding IDs remain, and the interpreter shows them through `teq` and `tis`) · measured at d1db0f8 · surfaced downstream (the voxgig-boru/bloom-filter and stats migrations) · **silent**

**Rule:** type identity is the lattice node's ID, and an ID is unique
across a registry tree — "one counter per registry TREE"
(`core/go/typetable.go`, `mintID`). A module sub-registry whose minted
types can reach the importing program adopts the importer's counter
(`AdoptSeqFrom`).

**Divergence:**

```
import "boru:test"
def A class { v: 0 }
def a (make A {v: 1})
print (A teq Test.TestSet)       true      two unrelated types, one ID
print (a tis Test.TestSet)       true
print (a is Test.TestSet)        false
print (A tcmp Test.TestSet)      1
```

The same four answers with the class made BEFORE the import; `boru check`
reports nothing either way. Of four classes made in a row after the
import, the first three are `teq` to `Test.TestSet`, `Test.PropertySpec`
and `Test.TestResult` in turn and the fourth to none of the six; `A teq
B` is `false`.

`BuildTestModule` (`lang/go/modules/test.go`) builds its sub-registry
with `newDefaultRegistry()` and never calls
`modReg.Types.AdoptSeqFrom(parent.Types)`, so the record types its
preamble mints and exports (`Test.TestCase`, `TestSet`, `TestSpec`,
`TestResult`, `PropertySpec`, `PropertyResult`) draw IDs from a fresh
counter, and the importing program's own mints repeat them. e69b9ac35
("Fix minted-type ID collisions across sibling registries") added the
call to the module-body path and to `parse`, `model`, `matrix-util`,
`time-util`, `io`, `net` and `minilang`, not to `boru:test`.

**Proposed verdict:** resolve by fix — `BuildTestModule` adopts the
parent's type-ID sequence like its siblings.

---

## NUR379 — a fn param or an `unpack` name may be a built-in word's name, where `def` and a `var` name raise `reserved_word` {#nur379}

**Status:** Pending · **Recorded:** 2026-10-05 (found 2026-10-02 by the voxgig-boru interpreter-entry pass) · **Restated:** 2026-11-27 — the interpreter no longer raises on the param (a fn frame has closed with its cleanup marker, not an `undef` per param, since 571a8a77d, 2026-10-08), so the first record's three answers for one program are now one; what remains is that the rule it was recorded against is kept by two binders and not by two others · measured at d1db0f8 · **silent** unless the replaced built-in then fails

**Rule:** a built-in word's name is not rebound to a value: `def` and
`undef` raise `reserved_word` (REFERENCE.md, "Core bindings are frozen;
core words are open"), and so does a `var` name, which desugars to `def`.
One binding store, one admission rule.

**Divergence:** a fn param (the `fn` and the `=>` form) and an `unpack`
name are bound without that guard, and `boru check` accepts both.

```
def sub 3                    [boru/reserved_word] def sub: 'sub' is a built-in word and cannot be redefined
5 var [[sub] sub]            the same error                     (both: run and check)

def g fn [[sub:Function] [List] [ [5] each [ var [[e] (e 3 sub/v apply) ] ] ]]
print (g add/v)
  run     [8]                (2026-10-05: reserved_word, from the frame's closing `undef sub`)
  check   0 errors

def h fn [[a:Integer b:Integer] [Integer] [a sub b]]
def g fn [[sub:Function] [Integer] [h 5 3]]
print (h 5 3)  print (g add/v)  print (h 5 3)
  run     2  8  2            (inside g's call, h's `sub` is g's param)
  check   0 errors

def h fn [[a:Integer b:Integer] [Integer] [a sub b]]
def g fn [[sub:Integer] [Integer] [h 5 3]]
print (g 4)
  run     [boru/type_error] h: expected 1 return value(s), got 3 — [5 4 3]
  check   0 errors

unpack [sub] {sub: 5}
print sub  print (10 sub 3)
  run     5, then 10 with `5 3` left on the stack   (`sub` is 5 for the rest of the program)
  check   0 errors
```

So a param named after a built-in replaces the built-in for the call —
in the body and, by dynamic scope, in every fn the body calls — and the
check pass does not model it; `unpack` replaces it at the top level for
good. A param may even be named `if`, `def` or `true` (`def g fn
[[def:Integer] [Integer] [ 1 ]] print (g 4)` prints `1`).

**Proposed verdict:** resolve by fix — one admission rule for the four
binders. Either a param and an `unpack` name raise `reserved_word` as
`def` and `var` do (this record's first verdict), or a scoped binder may
shadow a built-in and `var` joins the params; a top-level `unpack` should
raise on either reading.

---

## NUR381 — a container literal a `var` or `=>` body leaves as its value is evaluated after the body's names are unbound {#nur381}

**Status:** Pending · **Recorded:** 2026-10-05 (found 2026-10-02 in the voxgig-boru/trie migration) · **Restated:** 2026-11-27 — re-measured on the interpreter, where the shape is wider than first recorded: neither the `if` arm, the fold nor the map is needed · measured at d1db0f8 · **silent** with a same-named outer binding, `undefined_word` without one

**Rule:** a name a scope form binds is in scope for the whole of its
body, a literal the body leaves as its value included. A `fn` body keeps
it: `def x 100  def f fn [[x:Integer] [Any] [[x]]]  f 5` is `[5]`.

**Divergence:** a `var` body and a `=>` body do not. The literal is still
pending when the names are unbound, and its members are evaluated by
whatever takes it next (a loop's region, the end-of-run sweep), where the
name resolves to a same-named outer binding or to nothing:

```
def x 100  5 var [[x] [x]]                      [100]        (`[5]` is intended)
5 var [[x] [x]]                                 [boru/undefined_word] undefined word: x
def x 100  def l ([x:Integer] => [[x]])  l 5    [100]
def l ([x:Integer] => [[x]])  l 5               [boru/undefined_word] undefined word: x
def x 100  5 var [[x] x {n: (x add 1)}]         5 {n:101}    (the bare read sees the var; the literal does not)
print "before" 5 var [[x] print "body-start" [(print "in-literal" 1)] print "body-end"]
                                                prints before, body-start, body-end, in-literal
```

A literal a word takes inside the body is evaluated in scope (`def x 100
5 var [[x] print [x]]` prints `[5]`, and `def y [x] y` answers `[5]`),
which is why the usual callback shapes work. The program this record was
found on:

```
def acc {n: 100}
def count fn [ [xs:List] [Map] [
  {n: 0} xs [ var [[x acc] if true [ {n: ((acc "n" get) 1 add)} ] [acc] ] ] fold
] ]
print (count [7 8 9])
  boru <file>     {"n": 101}       (`{"n": 3}` is intended)
  without the top-level `def acc`:
                  fold: step 0: [boru/undefined_word]: undefined word: acc
```

`boru check` agrees with the run on the bare shapes — it refuses `5 var
[[x] [x]]` with the same `undefined_word` and is silent when an outer `x`
exists — but is clean on a literal inside an `if` arm, where the run
raises: `5 var [[x] if (x gt 0) [ [x] ] [ [0] ] ]` is `undefined_word` on
the run and 0 errors on the check, and so is the fold program without its
top-level def.

**Proposed verdict:** resolve by fix — the `var` body's cleanup and the
`=>` frame's close collect a pending literal before the names go, as the
`fn` frame's does (core/go/CLAUDE.md, "Container literals are sealed
regions of the tape": a pending literal "evaluates where a word takes it,
where a loop's region or a frame's cleanup collects it, or at the
end-of-run sweep"); the check pass follows.

---

## NUR384 — a name a fn-body `unpack` binds outlives the call when the body names no other binding word {#nur384}

**Status:** Pending · **Recorded:** 2026-10-08 · **Narrowed:** 2026-11-27 (the VM's `undefined_word` went with the compiled lane; the interpreter's side is re-measured, and it disagrees with itself and with the check pass) · measured at d1db0f8 · **silent**

**Rule:** a binding made in a fn body is local to the call — `def g fn
[[d:Map][Integer][def b 7 d.a add b]]  g {a:1 b:2}  b` raises
`undefined_word` at the last `b`, and with an outer `def b 9` answers
`8 9` (lang/spec/fn-locals-scope.tsv).

**Divergence:**

```
def g fn [[d:Map][Integer][unpack [a b] d  a add b]]  g {a:1 b:2}  b
  boru do          3 2      (`b` is still bound after the call)
  boru check -e    1:68: [error] undefined_word: undefined word: b
def b 9  def g fn [[d:Map][Integer][unpack [a b] d  a add b]]  g {a:1 b:2}  b
  boru do          3 2      (the outer `b` stays rebound)              check: 0 errors

def g fn [[d:Map][Integer][def z 0 unpack [a b] d  a add b]]  g {a:1 b:2}  b
  boru do          [boru/undefined_word]: undefined word: b            check: the same
def b 9  def g fn [[d:Map][Integer][def z 0 unpack [a b] d  a add b]]  g {a:1 b:2}  b
  boru do          3 9      (the outer `b` is restored)                check: 0 errors
```

A leaf frame's close still takes ONE binding of each parameter, so an
`unpack` over the parameter's own name leaves the PARAMETER bound after
the call (measured 2026-11-27):

```
def f fn [[a:Integer m:Map][Integer][unpack [a] m  a]] ; f 5 {a: 9} ; a
  boru do          9 5      (`a` after the call is the argument, 5)
def f fn [[a:Integer m:Map][Integer][def z 0 unpack [a] m  a]] ; f 5 {a: 9} ; a
  boru do          9, then [boru/undefined_word]: undefined word: a
```

`core/spec/dispatch.tsv` pins the rule at the kernel's level with a
fixture binder the frame analysis does not list (`bindq`: five rows, the
parameter that outlives its call among them), and `core/spec/divergent.tsv`
the two rows where a body or a caller that DOES name a binding word undoes
the same binding.

The same `unpack` is call-local or not by whether the body happens to
name a binding word. A body naming none is a leaf frame and takes no
cleanup snapshot, and `unpack` binds from Go, outside that rule's sight:
`frameStateWords` (`core/go/fn_capture.go`) leaves it out on purpose, to
agree with the VM that has since been removed. The def-bound lambda
(`def g ([d:Map] => [unpack [a b] d  a add b])`), the fn value applied
through `each` (`each g/v [{a:1 b:2}]  b` is `[3] 2`) and through `apply`
(`{a:1 b:2} g/v apply  b` is `3 2`) leak alike. As a file the first
program is refused by the pre-flight check and answers `3 2` under
`-no-check`.

**Proposed verdict:** resolve by fix — list `unpack` among the
frame-state words, so a fn-body `unpack` is call-local on every frame as
`def` is and as the check pass already reads it; or rule the leak the
discipline, and make the frame with a binding word and the check pass
agree with it.

---

## NUR389 — a source module's owner token is unique only among its importer's modules {#nur389}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on d1db0f8 plus the `Registry.ModuleScope` removal, through `boru run -no-check` · **silent** on the admitted side

**Rule:** a signature merged onto a core word is anchored by a nominal type
its author owns, and replaces no tuple its author does not own
(design/OPEN-WORDS.1.md R1, R2). At the def the check is strict — "the
author must own the anchor where the signature is WRITTEN"
(`requireOwnedAnchor`, core/go/word_extend.go) — and it is a property of
the def: a module body answers the same wherever it is imported.

**Divergence:** ownership is a string compare of owner tokens
(`sigHasOwnedAnchor`), and a source module's token is `"module#"` plus
`parent.Modules.NextID()` (`runModuleBodyCover`,
lang/go/native/native_module_module.go): a counter of the IMPORTING
registry (`ModuleRegistry.seq`, core/go/modules.go), which starts at zero
in every module body's own sub-registry. The Nth module a registry imports
and the Nth module that module's body imports both carry `module#mod_N`,
so the outer one passes for the owner of the inner one's types. Its def is
admitted, and a def of the same tuple replaces the inner module's
transplanted signature. A program's token is `program` and never collides,
so the program is always refused.

```
# m.boru
def T (refine Integer)
def add fn [[a:T b:T] [Integer] [1]]
def mk fn [[n:Integer] [T] [def v:T n v]]
export "M" {add: add/v mk: mk/v T: T}

# o.boru
import "./m.boru"
def add fn [[a:(M.T) b:(M.T)] [Integer] [2]]
def ask fn [[] [Integer] [add (M.mk 0) (M.mk 0)]]
export "O" {ask: ask/v}

# z.boru
export "Z" {x: 1}

# each line: boru run -no-check -e '<line>', in the files' directory
import "./m.boru"  def add fn [[a:(M.T) b:(M.T)] [Integer] [2]]
  error: [boru/extend_owner]: def add: a core word can be extended only with at least one NOMINAL argument type the extending scope owns per signature — [T T] has none
import "./o.boru"  print (O.ask)
  2
import "./z.boru"  import "./o.boru"  print (O.ask)
  error: import: ./o.boru: [boru/extend_owner]: def add: a core word can be extended only with at least one NOMINAL argument type the extending scope owns per signature — [T T] has none
import "boru:math-util"  import "./o.boru"  print (O.ask)
  error: import: ./o.boru: [boru/extend_owner]: def add: a core word can be extended only with at least one NOMINAL argument type the extending scope owns per signature — [T T] has none
```

The first line is the program writing o.boru's def, and is refused. In the
second o.boru is the program's 1st module and m.boru is o.boru's 1st: the
def is admitted, and `2` is its body — m.boru's own tuple, which answers
`1` when o.boru has no line 2, was replaced. In the third o.boru is the
2nd module. A native module draws from the same counter, so in the fourth
an unrelated `boru:` import flips the answer. With `import "./z.boru"`
also first in o.boru the two ordinals meet again and the third answers
`2`. Inline modules (`import module […]`) answer the same way. The default
pre-flight agrees on the first two and, a failed file import being opaque
to check, reports the other two as `undefined word: O`.

The program's refusal is pinned (lang/spec/open-words.tsv §2, "a program
def cannot re-anchor on ANOTHER module's type"); nothing pins a module
body over an imported module's type either way, and OPEN-WORDS.1 §4 gives
a mint's owner as "the minting scope's module id" without saying where the
id is unique. The same class as NUR377, for owner tokens instead of type
IDs.

**Proposed verdict:** resolve by fix — draw a module's id from the
importing tree's sequence, as its minted type IDs already are
(`Types.AdoptSeqFrom`), so that the token names one module and the verdict
stops depending on import position. What the verdict then IS for a module
over a type of a module it imports is the maintainer's call: refused like
the program's (R1 as written), or admitted as the transplant's re-export
carveout admits a module-minted anchor (`sigHasModuleAnchor`). The second
needs a check of its own for R2: today only R1 stands between a def and
another module's transplanted tuple (`mergeExtensionSigs` lets a direct
def replace any unlocked one).

---

## NUR390 — a `/uv` value is not collected by a waiting word, where a `/v` value is {#nur390}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through the core/spec notation and through `boru do` · silent on one shape, loud on the other

**Rule:** a reference denotes data, and data ARRIVES at a collection that is
waiting for it (the `/v` rule, NUR050). `name/uv` is documented as `name/u`
left as inert data — "mirrors /v" (`stepWordUsurp`, core/go/engine.go).

**Divergence:** `/v` delivers its value through the literal step when a
parked forward in the scope is still collecting (`deliverValRead`). `/uv`
sets the cell and advances the pointer unconditionally, so the wrapper is
left BEHIND the pointer, on the stack side, and never arrives:

```
run bothq 1 negq/v        fn [[a:Integer][Integer][]]     collected as bothq's second argument
run bothq 1 negq/uv       ERROR:signature_error           the forward is stranded
run boomq negq/v          ERROR:fixture_boom              collected
run boomq negq/uv         ERROR:signature_error
run bothq negq/v 1        1                               slot 0 the function, slot 1 `1`
run bothq negq/uv 1       fn [[a:Integer][Integer][]]     SILENT: `1` fills slot 0, the wrapper is taken from the stack as slot 1
```

Through the CLI, with `def k fn [[a:Any b:Any][Any][b]]`: `k sub/v 1` is
`1`, and `k sub/uv 1` binds the two the other way round. The comment at the
`/v` site records this very defect as fixed there ("the former
unconditional set+advance left the value BEHIND the pointer, so the forward
stranded at end of run"); the `/uv` branch kept the old tail.

The Lean specification models `/uv` as the kernel has it
(`spec/Boru/Core/Engine.lean`, the `/u` arm of `stepWord`).

**Proposed verdict:** resolve by fix — `/uv` takes `/v`'s delivery
(`deliverValRead`), so the two references differ only in the value they
denote.

---

## NUR391 — a word with more than one definition is not `eq` to itself {#nur391}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through the core/spec notation and through `boru do` · silent

**Rule:** a value is equal to itself; a function's identity is the function
(`eq` compares functions by identity, `deq` by content — NUR031).

**Divergence:** a reference to a function word (`f/v`, `ref`, an export
map's value) is built from the name's dispatch aggregate, and the aggregate
inherits an identity only when the name has ONE definition
(`aggregateIdent`, core/go/registry.go: "the sole entry's, or none when the
union spans several"). With two or more, every read mints a new identity
(`NewFunction`), so two reads of the same name are two different functions:

```
def f fn [[n:Integer][Integer][n]]  (f/v eq f/v)                                         true
def f fn [[n:Integer][Integer][n]]  def f fn [[s:String][String][s]]  (f/v eq f/v)      false
…the same two defs…                                                 (f/v deq f/v)     true
…the same two defs…                                                 (f/v unify f/v)   ~unify-fail
…the same two defs…   def g f/v                                     (g/v eq g/v)      true
```

Adding an overload to a word changes whether the word is equal to itself;
binding the reference once (`g`) restores it. The core/spec notation shows
the same: `def f fn( … ) ; def f fn( … ) ; unifyq f/v f/v` is `false` where
the one-definition row is `true`.

The Lean specification models the rule as the kernel has it
(`spec/Boru/Core/Match.lean` `Defs.soleIdent?` / `refIdent`).

**Proposed verdict:** resolve by fix — a name's aggregate has an identity
that is stable while its set of definitions is unchanged (cached with the
aggregate, or derived from the entries' identities), so a reference read
twice is one function.

---

## NUR392 — an unmatched `(` is refused in two places and a value in two others {#nur392}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through the core/spec notation · silent in a loop body, a different error in a function body

**Rule:** one construct, one verdict — a malformed program is refused the
same way wherever the malformed part stands (NUR387: "a structure's close
pairs with its own open", and an unmatched `(` is a scan boundary in a
literal exactly as at the top level).

**Divergence:** the refusal of an open paren that is never closed is made
in two places only: the top-level drain (`engine.go`, "unmatched opening
parenthesis") and the sealed region of a container literal (`sealed.go`).
A driven loop's region and a call frame have no such check, so the marker
is left in what they collect:

```
run (                                     ERROR:syntax_error
run [ ( ]                                 ERROR:syntax_error
run { a: ( }                              ERROR:syntax_error
run eachq [q 1 ] [q ( ]                   [1 (]                 collected as a value, no error
run eachq [q 1 ] [q negq ( ]              [-1 (]
run def f fn( n Any Any [ ( ] ) ; f 1     ERROR:type_error      the return check counts it as a result
```

An unmatched `)` is refused in all four places (`run eachq [q 1 2 ] [q ) ]`
is syntax_error). core/ts refuses the function-body case as a
syntax_error (core/spec/divergent.tsv); it has no driven loops.

The Lean specification models the rule as the kernel has it
(`spec/Boru/Core/Engine.lean` `runRegion`, against `runSealed`).

**Proposed verdict:** resolve by fix — a loop's region and a call frame
refuse an open paren left unmatched in their body as the top level and a
literal do.

---

## NUR393 — typed containers are `eq` by their child constraint alone {#nur393}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through the core/spec notation and through `boru do` · silent

**Rule:** `eq` compares values; two values that differ are not equal, and a
disjunct keeps every alternative that is not equal to another (ADR-015).

**Divergence:** `valuesEqualDefault` (core/go/equal.go) compares two typed
lists, and two typed maps, by their CHILD CONSTRAINT only — the elements
they retain are never read:

```
[:Integer 1] eq [:Integer 2]                     true
[:Integer 1] deq [:Integer 2]                    false
([:Integer 1] tor [:Integer 2])                  [:Integer 1]
({:Integer a:1} tor {:Integer a:2})              {:Integer a:1}
run d( [: Integer 1 ] [: Integer 2 ] )           [:Integer 1]          (core/spec notation)
```

A second effect in the same place: resolution asks that equality whether
an alternative "changed", so a typed container's retained words are never
resolved and a disjunct nested in it is never canonicalised:

```
run d( [: Any foo ] )                 [:Any foo]                  (a plain list's `foo` becomes `foo/q`)
run d( [: 5 d( 0 bar 2 ) ] )          [:5 (0 tor bar tor 2)]      (unsorted)
```

Both readings are defensible and they disagree: as a TYPE, `[:Integer 1]`
is `[:Integer]` and what it retains is not part of it (unification of the
two answers `[:Integer]`); as a VALUE the two hold different elements, and
`deq` says so. `eq` and `tor` take the first reading of a thing written as
the second.

core/ts follows core/go here since its unifier port. The Lean
specification did not until the equalities were specified (2026-11-29):
exact equality reads this arm directly, so the model now states both
effects as the kernel has them (`spec/Boru/Core/Compare.lean`
`valuesEqual`, the typed arms; `spec/Boru/Core/Unify.lean`
`unchangedAlts`; `Theorems/Equal.lean`
`nur393_exactly_a_typed_container_is_its_child`), and `core/spec` pins
them — `dispatch.tsv` "a typed container as a union's alternative" in all
three runners, `divergent.tsv` "exact equality: a typed container is its
child constraint". One more consequence the rows show: the same two
alternatives give two answers by the order they were written in —

```
run d( 5 [: Any foo ] )               5 tor [:Any foo]            (canonical already: left as written)
run d( [: Any foo ] 5 )               5 tor [:Any foo/q]          (reordered, and so resolved)
```

**Proposed verdict:** resolve by fix — a typed container that retains
elements is equal to another only when the elements are; one that retains
none is the type, and equal by its constraint.

---

## NUR394 — a disjunct inside another value is compared as it prints {#nur394}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through the core/spec notation · silent

**Rule:** equality is structural, and a function is equal only to itself
(NUR031).

**Divergence:** a disjunct reached as a member of another value — an
alternative that is itself a disjunct — falls to `valuesEqualDefault`'s
last arm, which compares the two payloads' `%v` rendering. Two members
that print alike are therefore one alternative, whatever they hold:

```
run d( d( d( 1 ) ) d( 1 ) )           1          two different structures, one rendering
run d( d( fn( n Integer Integer [ n ] ) ) d( fn( n Integer Integer [ n ] ) ) )
                                      fn [[n:Integer][Integer][n]]      two functions, deduplicated
run d( fn( n Integer Integer [ n ] ) fn( n Integer Integer [ n ] ) )
                                      fn [[n:Integer][Integer][n]] tor fn [[n:Integer][Integer][n]]
```

The last row is the rule: unwrapped, the same two functions are two
alternatives.

core/ts follows core/go here since its unifier port. The Lean
specification does NOT (it compares structure), and its differential
search does not generate the shape.

**Proposed verdict:** resolve by fix — a disjunct is compared by its
alternatives, as a list is by its elements.

---

## NUR395 — the total order is not transitive across typed and plain lists {#nur395}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through the core/spec notation · silent

**Rule:** `CompareValues` is a total order (design/TYPE-ORDERING.10.md), and
a disjunct's canonical form is a function of its set of alternatives
(ADR-015; NUR385).

**Divergence:** two plain lists of one size compare member by member; a
typed list against a plain list of that size falls to canonical TEXT. The
three comparisons do not compose — `[foo/q]` < `[(1)]` < `[:Any 0]` <
`[foo/q]` — so sorting a disjunct's alternatives has no one answer, and
the insertion sort returns whichever the written order leads it to:

```
run d( [q d( 1 ) ] [q foo ] [: Any 0 ] )      [foo/q] tor [(1)] tor [:Any 0]
run d( [: Any 0 ] [q d( 1 ) ] [q foo ] )      [(1)] tor [:Any 0] tor [foo/q]
run d( [q foo ] [: Any 0 ] [q d( 1 ) ] )      [:Any 0] tor [foo/q] tor [(1)]
```

One set of alternatives, three canonical forms.

Two TYPED lists fall to the same arm, and so are ordered as text where
two plain lists are ordered as numbers (measured through the shipped
words, 2026-11-29):

```
[:Integer 10] tcmp [:Integer 9]       -1          (`[10] tcmp [9]` is 1)
sort [[:Integer 10] [:Integer 9]]     10 first    (`sort [[10] [9]]` puts 9 first)
```

`core/spec/dispatch.tsv` pins the pairs ("the total order: a typed
container, a function, a union"), in all three runners.

core/ts runs the same sort and matches core/go. The Lean specification
states the order it has (`spec/Boru/Core/Compare.lean` `compareValues`) and
disagrees with core/go on these rows; its differential search does not
generate the shape.

**Proposed verdict:** resolve by fix — a typed list and a plain list
compare by one rule that composes (member by member, the typed one's
constraint as a tie-break), so the order is total and the canonical form
unique.

---

## NUR396 — a function a body hands back alone is refused as an uncalled call {#nur396}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through `boru do` and the core/spec notation · loud

**Rule:** a function value with nothing it can take beside it is a value; a
NAMED one is refused (`uncalled_function`) only when something stood where
its arguments would have (`execFnDefLiteral`: "a failed forward-form call …
recognised as a call, not a bare value reference").

**Divergence:** the candidates are gathered by `upcomingArgs`
(core/go/engine.go), which walks the tape after the function up to the next
`end`, close paren, mark or move — and counts everything before it. In a
call frame the function body's last value is followed by the frame's own
cleanup marker (and its return check), which are not values and are not
boundaries, so they are counted: a named function that is the body's only
result always has "a candidate argument", and is refused.

```
def m {f: add/v}
m.f                                            fn add(…)                    the function, a value
def pk1 fn [[x:Map][Any][x.f]]      pk1 m      [boru/uncalled_function]: call to 'add' matched no signature
def pk1 fn [[x:Map][Any][x get "f"]] pk1 m     [boru/uncalled_function]: call to 'add' matched no signature
def mk fn [[][Function][add/v]]     mk         fn add(…)                    a /v reference is delivered, not dispatched
```

In the core/spec notation: `run def mk fn( n Any Any [ fn( m Any Any [ m ] ) ] ) ; mk 5`
is `uncalled_function`, where `run fn( m Any Any [ m ] )`, the same in a
group, and `run bothq 1 fn( m Any Any [ m ] )` leave the function as a
value (core/spec/dispatch.tsv). An anonymous function is never refused, so
a closure handed back is unaffected.

core/ts and the Lean specification reproduce the kernel
(`spec/Boru/Core/Engine.lean` `dispatchFnValue`: the `upcoming` window).

**Proposed verdict:** resolve by fix — a frame's cleanup marker and return
check end the window, as a close paren does: a function a body hands back
alone is the body's result.

---

## NUR398 — a word defined in boru is not retried from the stack when its forward plan fails {#nur398}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through `boru do` and the core/spec notation · loud

**Rule:** one dispatch for every callee. `matchForDispatch`
(core/go/engine.go) states it: the plan is matched over the forward tokens
and the stack, and when that fails for a callee with forward-collecting
signatures the match is tried again with every argument taken from the
stack (`ForceStack`). The step for a function value at the pointer says the
same in its own words — "Function values at the pointer dispatch with the
same forward+stack matching as words".

**Divergence:** the function a NAME dispatches to carries a synthetic
zero-argument fallback whenever one of its definitions has a body
(`aggregateDispatch` → `fnFallbackSig`). `PlanMatch` returns that fallback
when no real signature matches, so the match "succeeds", the retry never
runs, and `stepWord` then raises `signature_error` for the fallback it was
handed. A native word has no fallback and is retried; a function LITERAL
has none either; a forced arity (`/N`) skips the fallback inside the
matcher, so the same word under `/2` is retried; and a body of no tokens
gets no fallback at all (`len(s.Body()) > 0`).

```
def ov fn [[a:Any b:Scalar][Any][1]]

"k" [] ov 5                                  [boru/signature_error]: cannot call `ov`
"k" [] ov/2 5                                1 5      the same word, arity forced
"k" [] ov/s 5                                1 5      the same word, forced to the stack
"k" [] fn [[a:Any b:Scalar][Any][1]] 5       1 5      the same function, as a literal
"k" [] ov                                    1        nothing written after it
"k" 4 ov 5                                   k 1      a Scalar on top: the plan holds
```

The forward `5` fits `a`, the list on top of the stack is no `Scalar`, so
the plan — one argument forward, one from the stack — fails; with both
taken from the stack (`a` the list, `b` the string) the call matches. Which
of the two the caller gets depends on whether the function was reached by a
name, and on whether that name was given an arity.

In the core/spec notation: `run def ov fn( a Any b Scalar Any [ 1 ] ) ; null [q ] ov 5`
is `signature_error` (core/spec/dispatch.tsv) where
`run null [q ] fn( a Any b Scalar Any [ 1 ] ) 5` and the `ov/2` form are
`1 5` (core/spec/divergent.tsv: core/ts retries for none of the three).

The Lean specification reproduces the kernel
(`spec/Boru/Core/Engine.lean` `answersItself`).

**Proposed verdict:** resolve by fix, one of two ways, and the choice is
the maintainer's. (a) The fallback is not a match: `matchForDispatch`
retries when the plan hands back only the fallback, so a boru-defined word
behaves as a native word and as its own literal do. (b) The retry is the
special case: it was written for a `CallBoru` sub-engine's deepest-first
inputs, and a call whose forward argument fits but whose stack half does
not is refused for every callee. (a) is the smaller change and removes the
name/literal difference without refusing any program that runs today.

---

## NUR400 — a full-stack word in a loop's round or an `if`'s condition ends the construct {#nur400}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through `boru do` and the core/spec notation · silent

**Rule:** a counted loop runs its body once for each index of its range
(`for 3 [i]` is `0 1 2`), and unbinds its index when it ends.

**Divergence:** a round is `mark body… move` on the tape, with no paren
around it, and the move finds its loop by finding its mark. A FULL-STACK
word's handler returns "the complete replacement for everything from base
through the pointer" (`execMatch`, core/go/engine.go:
`e.Tape.Splice(base, e.Pointer+1-base, results...)`), where base is the
start of the paren scope — so the splice takes the loop's mark with the
values. The move then finds no mark and is "removed quietly" (`stepMove`:
"Mark was removed from the stack"), which is the path a finished loop's
stray move takes. The loop ends after that round, with no error; the values
beneath the loop have been drawn into the round; and the index is never
unbound, because the loop never reaches its end.

```
for 3 [i]              0 1 2
for 3 [depth]          0             one round of three
for 3 [i depth]        0 1           one round
9 8 for 3 [depth]      9 8 2         one round; the 9 and 8 are now the round's
for 3 [depth] i        0 0           the index is still bound after the loop
def i 77
for 3 [depth]
i                      0 0           …over the caller's own `i`
```

Every construct that runs between a mark and a move is affected the same
way — a conditional loop, in either region, and an `if`, whose condition
is such a region:

```
if [0] ["yes"] ["no"]          no
if [depth] ["yes"] ["no"]      0             neither branch: the condition's value is all that is left
4 if [depth] ["yes"] ["no"]    4 1
if [(depth gt 0)] ["yes"] ["no"]   no        in a group, the group is the word's scope: unaffected
def n 0
while [depth] [def n (n add 1) (if (n gt 2) [break]) n]      0      the loop never runs
```

`depth`, `pick`, `roll` and `stack` are the shipped full-stack words
(`7 for 2 [0 pick]` is `7 7`, one round). In the
core/spec notation: `run forq 3 [q depthq ] i` is `0 0`
(core/spec/divergent.tsv, the NUR400 block). A driven loop is not affected:
its region is sealed by a paren, which is the full-stack word's base.

The Lean specification reproduces the kernel (`spec/Boru/Core/Engine.lean`
`execMatch`, the full-stack arm; `stepMove`, a move whose mark is gone).

**Proposed verdict:** resolve by fix — the replacement stands for the
VALUES of the scope, and a loop's mark in that stretch is not one of them.
Where the mark then stands is the choice to make: (a) in place, so the
values beneath the loop stay beneath it and `9 8 for 3 [depth]` is
`9 8 2 2 2`; or (b) ahead of the replacement, so everything the handler
returned is the round's and it is `9 8 2 0 0`. (a) keeps "what a round
leaves is what its body pushed" and is what a reader of the loop expects.

---

## NUR401 — a function value drops the argument it collected when widening does not fill {#nur401}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through `boru do` and the core/spec notation · silent

**Rule:** one dispatch for every callee: "Function values at the pointer
dispatch with the same forward+stack matching as words" (core/go/engine.go,
the function-value step). A call that has collected its argument fires with
it.

**Divergence:** when a WORD's collection completes it is rewritten to `/s`
and fires over what it holds. A function VALUE is sealed the same way,
except that `fnValueWouldWiden` first asks whether a wider overload could
take the next token "against EVERY forward-eligible slot of each wider sig"
— and if any single slot admits it, the value is left unsealed and planned
again in full. That test is necessary, not sufficient: it never asks whether
the wider overload would then FILL. When it does not, the re-plan falls back
to the narrower overload — which, planning afresh, collects the NEXT token
forward, and the argument it had already collected is left on the stack.

```
def f fn [[a:Integer][Any][(a add 100)]]
def f fn [[a:String b:Integer][Any][b]]
def m {g: f/v}

f 5 6          105 6        the word: f(5), then 6
m.g 5 6        5 106        the same function as a value: the 5 is left, and 6 is taken
m.g 5 "x"      5            the designed case: the wider definition fills — f("x", 5)
```

`6` fits the wider definition's `b:Integer`, so the call is planned again;
`[a:String b:Integer]` does not take `6` and `5`; `[a:Integer]` then takes
`6`. Nothing is raised. Which argument a call uses depends on whether the
function was reached by its name.

In the core/spec notation, through a `/u` wrapper (a function value):
`run def ov fn( a Integer b String Any [ 2 ] ) ; def ov fn( a Integer Any [ 1 ] ) ; ov/u 5 6`
is `5 1` where the word `ov 5 6` is `1 6` (core/spec/divergent.tsv and
dispatch.tsv).

The Lean specification reproduces the kernel (`spec/Boru/Core/Engine.lean`
`wouldWiden`, and the unsealed re-plan in `stepLiteral`).

**Proposed verdict:** resolve by fix — widening is decided by the wider
PLAN, not by one slot: the value is left unsealed only when a wider overload
matches over the collected arguments and the forward window, and otherwise
fires sealed with what it holds, as its word does.

---

## NUR402 — a counted loop's index wraps past the Integer range and the loop runs on {#nur402}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go through `boru do` and the core/spec notation · silent

**Rule:** Integer arithmetic that leaves the range is an error
(`9223372036854775807 add 1` is `[boru/integer_overflow]: … does not fit in
the Integer range`), and a counted loop runs its body once for each index
of its range.

**Divergence:** the loop advances its own index with an unchecked `int64`
addition (`stepMoveCont`, core/go/engine.go: `cont.Current += cont.Step`)
and then asks whether the index is short of the bound. An advance that
passes the top of the range wraps to the bottom, where it IS short of the
bound, so a range that is exhausted starts over from the other end and the
loop runs until something stops it.

```
for [9223372036854775805 9223372036854775807 1] [i]     9223372036854775805 9223372036854775806
for [9223372036854775806 9223372036854775807 2] [i]     [boru/evaluation_limit] after ten million steps
def n 0
for [9223372036854775806 9223372036854775807 2] [(if (n gt 2) [break]) def n (n add 1) i]
                                                        9223372036854775806 -9223372036854775808 -9223372036854775806
```

A step of 1 always lands on the bound and stops; any other step can pass
it. The same holds counting down past the bottom of the range.

In the core/spec notation:
`run def c 'x' ; def c 5 ; rangeq 9223372036854775806 9223372036854775807 2 [q negq c undef c ]`
is `signature_error` — a second round ran — where the step-1 range beside
it is `-5` (core/spec/divergent.tsv, the NUR402 block).

The Lean specification reproduces the kernel (`spec/Boru/Core/Engine.lean`
`stepMove`: the advance is `wrapInt64`).

**Proposed verdict:** resolve by fix — an advance that leaves the Integer
range has passed the bound, and the loop ends there, as it does one step
earlier. No error is owed: the range is exhausted, which is how every loop
ends.

---

## NUR403 — an empty list built over a nil slice is not a list to the kernel's readers {#nur403}

**Status:** Pending · **Recorded:** 2026-11-27 · measured on core/go directly (no reproduction through the shipped words was found) · silent

**Rule:** a value is what it renders as and compares as; an empty list is
an empty list. core/go/CLAUDE.md, "No Zero-Value Overload (CRITICAL)": a
field must not use the Go zero value "to mean both 'the author omitted
this' AND a valid explicit value".

**Divergence:** `NewList(elems)` stores the slice it is given, and
`ReadList.IsNil()` — "no backing data" — is `elems == nil`. So the empty
list a handler builds as `NewList(out)` over a slice nothing was appended
to is a different thing from `NewList([]Value{})` to every reader that
tests `!lst.IsNil()` before treating a value as a list: `BodyTokens` and
`Loop.bodyTokens` (a loop's body), and the same test in `core_flex.go`,
`core_make.go`, `core_type.go`, `carrier_body.go`, `canon.go` and
`engine.go`.

```go
a, b := NewList(nil), NewList([]Value{})
CanonValue(a), CanonValue(b)     // "[]", "[]"
CompareValues(a, b)              // 0
len(BodyTokens(a))               // 1 — the body is the list itself, as a value
len(BodyTokens(b))               // 0 — the body is no tokens
```

As a driven loop's body the nil-backed list is therefore PUSHED once a
round where the other runs nothing. The core/spec fixture met it: its
`eachq` answered a loop of no rounds with `NewList(d.out)` over a nil
`out`, and that answer, used as another loop's body, was a value —
`eachq [q 1 2 ] ( eachq [q ] [q boomq ] )` was `[1 [] 2 []]` where
`eachq [q 1 2 ] [q ]` is `[1 2]`. The fixture now starts `out` empty; the
kernel is as it was.

No shipped word was found to hand a nil-backed list to a body position
(`each (filter [false] [1 2]) [1 2]` and six like it answer as `each []
[1 2]` does), so this is recorded at the level it was measured: the
kernel's own API.

The Lean specification does not reproduce it: a list there has no slice to
be nil.

**Proposed verdict:** resolve by fix — `NewList` (and `NewEvalList`) store
an empty slice for a nil one, so `IsNil` means only what its callers need
it to mean, "this is not a plain list's payload".

---

## NUR404 — an unnamed parameter's allowance drops a value the body computed {#nur404}

**Status:** Pending · **Recorded:** 2026-11-27 · measured through the shipped words · silent

**Rule:** a function returns what it declares: a body that leaves more
values than the declared returns is a `type_error` ("expected 1 return
value(s), got 2"). design/LANGREF.10.md's one sentence on the subject —
"Unnamed parameters list the expected types positionally", with a body
that "reads the stack" (REFERENCE.md) — says nothing of an exception.

**Divergence:** an unnamed parameter's argument enters the frame as a
value, and the body may leave it unread; the return check therefore lets
up to as many EXTRA values pass as the signature has unnamed parameters,
and removes them from the bottom of the frame (`core/go/engine.go`, the
return check in the frame's close: `extra > rc.UnnamedCount`). The
allowance is a COUNT. Nothing ties the values it removes to the
arguments, so when the body has consumed an argument, a value the body
computed is removed in its place:

```
def f fn [[Integer][String]["a" "b"]] ; f 5        → type_error: expected 1 return value(s), got 2 — ['a' 'b']
def f fn [[Integer][String][drop "a" "b"]] ; f 5   → b      ('a' is dropped, silently)
def f fn [[Integer Integer][Integer][100 200 300]] ; f 5 6            → type_error
def f fn [[Integer Integer][Integer][drop drop 100 200 300]] ; f 5 6  → 300  (100 and 200 dropped)
def f fn [[n:Integer][String][n drop "a" "b"]] ; f 5                  → type_error (named: no allowance)
```

The error text shows the model the code has in mind — it reports the
count and the values ABOVE the first `UnnamedCount`, "the unnamed-arg
allowance is spent from the BOTTOM" — and the model holds only while the
arguments are still where they entered. `core/spec/divergent.tsv` pins
three rows of it at the kernel's level (`fn( _ Any Any [ negq/s 7 ] )`
over `5` answers `7`; the `-5` the body computed is gone).

The Lean specification reproduces it (`closeFrame`, the return check's
`unnamed` count), as the kernel has it.

**Proposed verdict:** resolve by fix — the allowance covers the unnamed
arguments themselves: the values removed beneath the returns must be the
frame's own argument cells, still unconsumed (the frame knows where its
argument span ends; a body that has stepped below it has spent the
allowance). A surplus the body computed is then the `type_error` it is
everywhere else. The alternative — Allowed, with the rule written down as
"a function of N unnamed parameters may leave up to N values unreturned" —
keeps a silent drop in a language whose return check exists to refuse
one.

---

## NUR405 — the retired frame-pop word `__pa` is callable, and unbalances the frame state {#nur405}

**Status:** Pending · **Recorded:** 2026-11-27 · measured through the shipped words · the error it causes is reported far from its cause

**Rule:** inside a function `args` is the call's arguments, and a function
built in a body captures what the body's frame bound (REFERENCE.md). A
frame's bookkeeping — the args list, the capture baseline — is the
kernel's: `core/go/fn_frame.go` closes a frame "in one Go-side pass"
(`stepDefCleanup` → `PopFrameArgs`).

**Divergence:** until 2026-10-08 that pop was a WORD, `__pa`, that every
frame's tail emitted. The frame's `DefCleanup` marker has done the pop
itself since, and nothing emits the word — but `basic/go`
(`native_definition.go`) still registers it, over the same
`PopFrameArgs`, and a leading underscore is an ordinary word character.
So a program can call it, and a call is one pop the frame's close does
not know about:

```
def g fn [[m:Integer][Integer][m]] ;      def f fn [[n:Integer][List][g 9 drop args]] ; f 5   → [5]
def g fn [[m:Integer][Integer][__pa m]] ; def f fn [[n:Integer][List][g 9 drop args]] ; f 5   → args_error: args: not inside a function
def mk fn [[x:Integer][Any][fn [[n:Integer][Integer][n add x]]]] ;      def h (mk 10) ; h 5   → 15
def mk fn [[x:Integer][Any][__pa fn [[n:Integer][Integer][n add x]]]] ; def h (mk 10) ; h 5   → signature_error: cannot call `add`
```

In the first pair `g`'s body pops its own arguments and `g`'s close pops
`f`'s; in the second the baseline is gone before the inner function is
built, so it captures nothing and `x` is unbound when it runs. Neither
error names `__pa`. `boru describe __pa` answers "not described";
`design/SIGNATURES.10.md` lists it as "Internal: pops args stack", and
`design/COMPILER-LANE-REMOVAL.0.md` already notes that it "is registered
and nothing emits it".

`core/spec/dispatch.tsv` pins nine rows of it and
`core/spec/divergent.tsv` two (the fixture word is the same
`PopFrameArgs`), and the Lean specification reproduces them
(`Theorems/Frame.lean`, `pa_pops_what_the_close_pops`).

**Proposed verdict:** resolve by removal — unregister `__pa` in
`basic/go` and `test/specfix`: no frame needs it. The corpus rows that
use it as "a word of no results" (`bothq __pa …`) take another such word,
and the rows that pin the double pop go with it.

---

## NUR406 — a body that unbinds its own parameter unbinds the caller's binding of that name {#nur406}

**Status:** Pending · **Recorded:** 2026-11-27 · measured through the shipped words · silent (`boru check`: 0 errors)

**Rule:** a parameter is bound for the call and unbound when it ends, "so
they do not leak" (design/LANGREF.10.md, "Named parameters are
automatically undefined after the body executes"); a call leaves the
caller's bindings as it found them — `def n 1 ; def f fn
[[n:Integer][Integer][7]] ; f 5 ; n` is `7 1`.

**Divergence:** the frame's close takes its own names off by COUNT, not
by depth: one binding of each parameter and capture, whatever the name
holds by then (`core/go/engine.go` `stepDefCleanup`, the
`UninstallFrameBinding` loop over `DefCleanupInfo.Names`). The body-local
truncation before it only ever unbinds DOWN to the entry snapshot. So
when the body has unbound its own parameter — `undef n` — the close's one
pop lands on whatever `n` is beneath: the caller's.

```
def n 1 ; def f fn [[n:Integer][Integer][7]] ; f 5 ; n               → 7 1
def n 1 ; def f fn [[n:Integer][Integer][undef n 7]] ; f 5 ; n       → 7, then undefined_word: n
def n 1 ; def g fn [[n:Integer][Integer][undef n 7]] ;
          def f fn [[n:Integer][Integer][g 2 drop n]] ; f 5           → 1    (f's own n, 5, is gone: it reads the global)
```

In the last program a function loses its own parameter to a function it
called. `boru check -e` on the second reports `0 error(s)` and types the
result `Integer Integer`.

`core/spec/dispatch.tsv` pins three rows of it at the kernel's level (the
`undef` section; `core/ts` has the same count-based close, so the three
runners agree), with the row beside them that shows the count is the
whole story: `undef n def n 9` in the body leaves ONE binding for the
close to take, and the caller's `n` is intact. The Lean specification
reproduces it (`Engine.lean` `popNames`; `Theorems/Locals.lean`,
`the_close_takes_one_binding_of_each_name`).

**Proposed verdict:** resolve by fix — the close unbinds each of its
names down to the depth the name had BEFORE the frame bound it (the
snapshot one step earlier than the one `truncateFrameDefs` uses), so a
name the body already unbound costs the caller nothing. The alternative
is to refuse `undef` of a parameter in the body it belongs to.

---

## NUR407 — tail-call elision changes what a program answers {#nur407}

**Status:** Pending · **Recorded:** 2026-11-27 · measured through the shipped words, and on core/go with elision switched off · silent, and a WRONG VALUE in one form

**Rule:** tail-call elimination is a resource guarantee, not a change of
meaning. `core/go/engine.go`, where it is done: "A declined call nests as
before — correctness never depends on firing"; `core/go/fn_frame.go`, on
the gate: the caller's "bindings are then rebound before the callee body
runs, so a dynamic read anywhere in the callee chain sees exactly what it
would have seen under nesting".

**Divergence:** when a call is the last thing a body does and the callee
installs every name the caller's close removes, the caller's frame is
closed BEFORE the callee runs — its parameters are unbound and the
callee's bound in their place. That is the same as nesting for as long as
the callee's bindings stay where they are. A callee that unbinds its own
parameter (`undef n`) uncovers what is beneath: under nesting the
caller's binding, under elision whatever lay beneath the caller's.

```
def n 8 ; def g fn [[n:Integer][Integer][undef n n]] ;
          def f fn [[n:Integer][Integer][g 7 add 0]] ; f 5      → 5      (nested: g reads f's n)
          def f fn [[n:Integer][Integer][g 7]] ; f 5            → 8      (last in f: g reads the global)
          def f fn [[n:Integer][Integer][(g 7)]] ; f 5          → 8
def g fn [[n:Integer][Integer][undef n n]] ; def f fn [[n:Integer][Integer][g 7]] ; f 5
                                                                 → undefined_word: n     (nested: 5)
```

With `Registry.TCO.Disable` set the kernel answers `5` in every form. The
unbinding need not be the callee's own: a function further down the chain
that unbinds `n` twice shows the same difference.

`core/spec/divergent.tsv` pins the two forms — its only rows where the
Lean specification, which nests every call, agrees with `core/ts` (which
only nests) and not with `core/go` — and
`core/go` `TestCoreSpecTailCallsUnobservable` runs every corpus row with
elision off and holds those two, and no others, to the nested answer.

It is the same opening as NUR406 — `undef` reaching a binding a FRAME
owns — seen from the caller's side.

**Proposed verdict:** resolve by fix, with NUR406 — a parameter or capture
of an open frame is not `undef`'s to remove: it ends with its frame (the
`undef` is an error, or unbinds nothing). Then no body can uncover what
is beneath a frame's own binding, the eager close is indistinguishable
from nesting again, and the frame's close has exactly its own bindings to
take. The alternative that keeps `undef` as it is — the gate declining
whenever the callee can unbind — cannot be decided before the call: the
unbinding may be anywhere in what the callee runs.

---

## NUR408 — a parameter or a return declared as the value `none` constrains nothing {#nur408}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (`boru check`: 0 errors)

**Rule:** "Types are values and values are types (ADR-010), so a literal
declares a return that must equal it" (REFERENCE.md, on the output-sig);
the same of a parameter — `x:7` admits `7` and nothing else.

**Divergence:** `ResolveSigType` (`core/go/fn_params.go`) gives every
scalar literal its family as the slot's type and the literal as the
slot's PATTERN — Integer, Float, Boolean, String, Atom. `none` is not in
that list: it is not a bare type node (that is `None`), not a scalar of
the five, and falls to the function's last line, `return TAny, nil` — the
slot is `Any` with no pattern.

```
def f fn [[x:7][Integer][7]] ; f 5          → signature_error
def f fn [[x:None][Integer][7]] ; f 5       → signature_error        (the TYPE None)
def f fn [[x:none][Integer][7]] ; f 5       → 7                      (the VALUE none: anything)
def f fn [[x:none][Integer][7]] ; f "a"     → 7
def f fn [[x:Any][7][x]] ; f 5              → type_error: expected 7, got Integer
def f fn [[x:Any][none][x]] ; f 5           → 5                      (a return of anything)
```

A function declared to return `none` — the natural way to write "returns
nothing useful" — checks nothing.

The Lean specification states the arm as the kernel has it
(`FnSpec.lean` `resolveSigType`, the `.none` case); the corpus notation
cannot write the value `none` inside a specification, so no row pins it.

**Proposed verdict:** resolve by fix — `none` in a declaration is the
literal it is: the slot's type is `None` and the pattern `none`, as `7`
is `Integer` with the pattern `7`. (The reader's last line then has
nothing legitimate left to catch, and could refuse what reaches it.)

---

## NUR409 — a parameter written without a name takes fewer declarations than a named one {#nur409}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud

**Rule:** "Unnamed parameters list the expected types positionally"
(design/LANGREF.10.md); a named parameter is `name:type`. The name is
the only thing the two spellings differ by.

**Divergence:** the reader has two paths (`core/go/fn_params.go`
`ParseFnParams`). A `name:Type` pair hands its type to `ResolveSigType`,
which reads every declaration there is. An element with NO name is
matched by the loop's own `switch`, which lists a few shapes — a type
name, a type literal, an Integer, a Boolean, a String, a dotted
annotation — and refuses the rest:

```
def f fn [[x:1.5][Integer][7]]                  read
def f fn [[1.5][Integer][7]]                    function spec: invalid parameter: 1.5
def f fn [[x:(Integer tor String)][Integer][7]] read
def f fn [[(Integer tor String)][Integer][7]]   function spec: invalid parameter: paren([…])
def f fn [[x:none][Integer][7]]                 read
def f fn [[none][Integer][7]]                   function spec: invalid parameter: none
def f fn [[x:[1 2]][Integer][7]]                read
def f fn [[[1 2]][Integer][7]]                  function spec: invalid parameter: [1 2]
def t Integer ; def f fn [[x:t][Integer][x]]    read
def t Integer ; def f fn [[t][Integer][dup drop]]   function spec: invalid type "t"
```

`ParseFnReturns` had the same split and closed it — its comment says a
named and an unnamed return "are one declaration written two ways" and
that reducing only one "is the exact defect this change exists to
remove". The parameters still have it.

`core/spec/divergent.tsv` pins two rows of it at the kernel's level (a
union and `none` in a parameter list), and the Lean specification
reproduces the two paths (`FnSpec.lean` `parseParams`).

**Proposed verdict:** resolve by fix — an unnamed element that is not
one of the loop's markers (`?`, `|`, a `/q` atom) goes to
`ResolveSigType`, as a named one's type does.

---

## NUR410 — `?` on a parameter whose type has no base value does nothing, silently {#nur410}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent at the definition

**Rule:** a parameter marked optional may be left out of a call, and is
then its type's base value (REFERENCE.md, "the `x?:Type` optional
suffix"; `core/go/core_helpers.go` `ExpandOptionalSigs`).

**Divergence:** the install makes one extra signature for each way of
leaving optional parameters out, and SKIPS a way whose left-out
parameter has no usable default — a type `BaseValue` does not know
(`Any`, `Function`, a union, `Scalar`), or a pattern the base value does
not satisfy. The skip is deliberate (the code explains the infinite
self-recursion it replaced) and it is silent: the function is defined,
the `?` is accepted, and the call it promised does not exist.

```
def f fn [[n?:Integer][Integer][n]] ; f              → 0
def f fn [[n?:Any][Any][n]] ; f                      → signature_error: no signature matches
def f fn [[n?:Function][Any][n]] ; f                 → signature_error
def f fn [[n?:(Integer tor String)][Any][n]] ; f     → signature_error
def f fn [[n?:7][Integer][n]] ; f                    → signature_error   (the base value 0 is not 7)
```

`core/spec/divergent.tsv` pins two rows at the kernel's level
(`n?:Any`: the call, and the function's signatures — one, not two), and
the Lean specification reproduces the skip (`FnSpec.lean`
`expandOptional`).

**Proposed verdict:** resolve by fix — a `?` that can make no signature
is an error where the function is defined ("parameter `n` cannot be
optional: `Any` has no base value"), so the mark either works or is
refused.

---

## NUR411 — a lowercase name bound to a union or typed list is a wildcard declaration {#nur411}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a declared constraint is not enforced)

**Rule:** a declared parameter type selects, and a declared return is
checked: `def f fn [[n:Any][(Integer tor String)][n]] ; f true` is a
`type_error`, and so is the same function over `def U (Integer tor
String)` — "expected U, got Boolean".

**Divergence:** a name that is not a registered type name is looked up on
the def stack (`core/go/fn_params.go` `LookupDefType`), and what it is
bound to is turned into a slot by `ResolveDefType`. That function knows
records, options and bare type nodes; every other type body — a union, a
typed list, a typed map, a function — falls to its last line,
`return TAny, nil, nil`. The inline spelling of the same bodies goes
through `ResolveSigType`, whose comments record this exact degradation
being closed there ("a silent wildcard that dispatched EVERYTHING").

```
def f fn [[n:Any][(Integer tor String)][n]] ; f true              → type_error
def U (Integer tor String) ; def f fn [[n:Any][U][n]] ; f true    → type_error: expected U, got Boolean
def u (Integer tor String) ; def f fn [[n:Any][u][n]] ; f true    → true
def u (Integer tor String) ; def f fn [[n:u][Any][n]] ; f true    → true
def f fn [[n:[:Integer]][Any][n]] ; f ["a"]                       → signature_error
def u [:Integer] ; def f fn [[n:u][Any][n]] ; f ["a"]             → ['a']
def u Integer ; def f fn [[n:u][Any][n]] ; f "a"                  → signature_error   (a bare type IS enforced)
def u 7 ; def f fn [[n:u][Any][n]] ; f 8                          → error at the definition: `u` is no type
```

`core/spec/divergent.tsv` pins three rows at the kernel's level, through
a declared return, and the Lean specification reproduces the arm
(`FnSpec.lean` `boundType`).

A complement is the same case (measured 2026-11-28): `def nt (tnot
Integer) ; def f fn [[n:Any][nt][n]] ; f 5` is `5`, and `f/v` reads
`fn [[n:Any][Any][n]]` — where `def NotInt (tnot Integer)` as the
return's declaration raises on `5`.

And a refinement (measured 2026-11-28): `def b (Integer gt 10) ; def f
fn [[n:Any][b][n]] ; f 5` is `5` — where `def Big (Integer gt 10)` as the
return's declaration raises on `5`.

**Proposed verdict:** resolve by fix — `ResolveDefType` hands a type body
it does not itself know to `ResolveSigType`, so a name bound to a union
means the union. (If a lowercase name is not meant to name a type at
all, the fix is the error `def u 7` already gets; either way the
wildcard goes.)

---

## NUR412 — an all-unnamed function value takes its stack arguments bottom-up {#nur412}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · two forms silent (a usurped function, and a host word, that is never run)

**Rule:** the one argument rule (CLAUDE.md, "one rule, no exceptions"): a
call fills its positions from the forward stack, "then fills every
remaining position from the value stack in reverse — top of stack first".
"Two-argument words are not a special case", and neither is a function
whose parameters have no names.

**Divergence:** a function VALUE standing at the pointer is first planned
by that rule; when the plan fails, `execFnDefSig` falls back to the
"legacy pure-stack path" (`core/go/engine.go` `ExecFnDefSigStackMatch`,
`stackMatchSig`), whose comment states the two orders: "a signature with a
named param reads the stack top-down (param 0 is the top), an all-unnamed
one reads its window bottom-up". design/SIG-ORDER-REFACTOR.10.md lists it
as the one bottom-first path left, kept for module wrappers.

```
def f fn [[Integer String][List][args]] ; "a" 7 f       → [7 'a']           (by name: top first)
def f fn [[Integer String][List][args]] ; 7 "a" f       → signature_error
7 "a" fn [[x:Integer y:String][List][args]]             → not called        (named: top first)
"a" 7 fn [[x:Integer y:String][List][args]]             → [7 'a']
7 "a" fn [[Integer String][List][args]]                 → [7 'a']           (all unnamed: BOTTOM first)
"a" 7 fn [[Integer String][List][args]]                 → not called
```

The same path takes a USURP wrapper of such a function, and there it does
worse than read the wrong way: it splices a frame from the wrapper
signature's body, and a wrapper has none — its work is its handler. The
function is never run, and the frame's top argument is what comes back:

```
def f fn [[Integer String][List][args]] ; 7 "a" f/u     → [7 'a']
def f fn [[Integer String][List][args]] ; "a" 7 f/u     → type_error: <fn>: return value 1: expected List, got Integer
```

(with a declared return of `Any` the second is silently `7`).

The value of a HOST word is taken the same way, and it is the quietest
form of the three. A shipped word's signature names no parameter, so the
fallback reads it bottom-up; a host word's signature has no body either —
its work is its handler — so the frame is its arguments and nothing else.
The word is never run, nothing is checked, and with no declared returns
the arguments are handed back as they were:

```
def m {f: (take/v)}
[1 2 3] 2 m.f                                           → [1, 2]
2 [1 2 3] m.f                                           → 2 [1 2 3]         (take is not run; no error)
2 [1 2 3] take                                          → signature_error   (by name)
def g take/v ; 2 [1 2 3] g                              → signature_error   (bound by def)
```

A word with declared returns hands back that many of its arguments: the
fixture's bounded-scalar constructor, met as a value over `6 Integer`,
answers `Integer`.

The same path is what applies a function LITERAL that was never bound,
and there it shows in the ordinary forward call too. Forward arguments
are seated on the stack in the order the top-first rule reads, the
all-unnamed signature is read bottom-up, and the call does not happen;
and signatures are tried in the order they were WRITTEN, a nullary one
first if it was written first, where a bound function tries the one of
more arguments first:

```
fn [[x:Integer y:String][List][args]] 5 "a"             → [5 'a']
fn [[Integer String][List][args]] 5 "a"                 → a 5 fn (Integer, String)     (not called)
def f fn [[Integer String][List][args]] ; f 5 "a"       → [5 'a']
fn [[][Integer][1] [n:Integer][Integer][2]] 5           → 5 1      (the nullary one, written first)
fn [[n:Integer][Integer][2] [][Integer][1]] 5           → 2
def f fn [[][Integer][1] [n:Integer][Integer][2]] ; f 5 → 2
```

`core/spec/divergent.tsv` pins three rows at the kernel's level. The Lean
specification does NOT reproduce it: it states the one rule, and its
answers there are core/ts's — with NUR407's, the only ledger rows where
the specification sides with core/ts. The host-word form has no ledger
row — the fixture's only host words of unnamed parameters are the
bounded-scalar constructors, which core/ts does not have — and the
specification's answer to it is a theorem
(`a_function_value_reads_the_stack_as_its_word_does`,
`spec/Boru/Core/Theorems/Frame.lean`): refused, the handler not run.

**Proposed verdict:** resolve by fix — the fallback reads top-first for
every signature, and a wrapper met there runs its handler (or the
fallback is confined to the module wrappers it was kept for). The
alternative, Allowed, would put a second argument order into the one
rule for one kind of value.

---

## NUR413 — `/u` does not carry a signature's raw-capture slots {#nur413}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a code body is run that the word was to be handed as code)

**Rule:** `/u` is the bound function "with its argument order reversed":
`f/u a b c` is `f c b a` (`core/go/core_ref.go` `UsurpFunction`), and its
own comment promises that "every original behaviour (barriers, quoting,
return checks, closures, module scope) is preserved; usurp only reverses
which caller argument lands in which original slot".

**Divergence:** a signature marks a slot to take its operand as written in
four per-position fields — `NoEvalArgs` (a list unevaluated),
`NoEvalMapArgs` (a map), `RawParens` (a paren expression as code),
`FormArgs` (any form). `usurpOver` builds the wrapper's signature from a
copy of the original's with the parameters reversed, and:

- sets `NoEvalArgs` and `NoEvalMapArgs` to nil, with the comment "the
  original sig re-applies them on re-dispatch". It cannot: the WRAPPER is
  what the call matches, so the wrapper's `execMatch` evaluates the list
  or map before the original is ever handed it;
- leaves `RawParens` and `FormArgs` as copied — indexed by the ORIGINAL's
  positions on a signature whose parameters are now in the opposite
  order. With one parameter the index is the same and the mode survives;
  with two, the wrapper captures at the position the original evaluates
  and evaluates at the position the original captures.

Through the shipped words, where the no-evaluation slots are the code
bodies of `quote`, `for`, `if` and the other words that take one:

```
quote [add 1 2]                          → [add 1 2]
quote/u [add 1 2]                        → [3]
for 2 [print i]                          → 0 1
for/u [print i] 2                        → undefined word: i     (the body is run before there is a loop)
if true [print "yes"] [print "no"]       → yes
if/u [print "no"] [print "yes"] true     → no yes                (both branches run, then the chosen one's result)
```

At the kernel's level, with a form slot second of two (`form2q a b`):

```
form2q 1 x                               → [1 x]          (x bound to 5: the form slot takes the word)
form2q/u x 1                             → [1 5]          (should be the line above)
form2q p( addq 3 4 ) p( addq 1 2 )       → [7 (addq 1 2)]
form2q/u p( addq 1 2 ) p( addq 3 4 )     → [7 3]          (should be the line above)
```

`core/spec/dispatch.tsv` pins the list and map modes' rows (core/ts drops
them the same way), `core/spec/divergent.tsv` the paren and form modes',
and the Lean specification reproduces both halves (`Engine.lean` `usurpOver`,
`Theorems/Raw.lean` `nur413_usurp_does_not_carry_the_modes`).

**Proposed verdict:** resolve by fix — the wrapper carries all four
fields with their indices reversed, as it already carries the
parameters, their patterns and `/q` (`reverseParams`). The re-dispatch
then hands the original an operand that is still as it was written, at
the slot that takes it so.

---

## NUR414 — a paren expression that arrives is captured by the signature, not the slot {#nur414}

**Status:** Pending · **Recorded:** 2026-11-28 · measured at the kernel's level (`core/spec`), not through the shipped words · silent (code where a value was expected)

**Rule:** the raw-capture fields are per POSITION: "RawParens marks arg
positions where a forward ParenExpr is captured RAW", "FormArgs marks arg
positions captured as a raw FORM" (`core/go/value.go`). A slot the
signature does not mark is an ordinary slot, and an ordinary slot is
handed the value a paren expression evaluates to.

**Divergence:** the question is asked twice, and only once of the
position. The plan walk, over the tokens written after the word, asks the
position (`rawParenForward(fn, pos)`, `rawFormForward(fn, pos)`). The
arrival — a paren expression that reaches the pointer while a word is
parked waiting for its arguments — asks the parked word's SIGNATURE
(`core/go/engine.go` `pendingForwardWantsRawParen`):

```go
return fwd.Sig != nil && (len(fwd.Sig.RawParens) > 0 || len(fwd.Sig.FormArgs) > 0)
```

so a signature with a raw-paren or form slot anywhere keeps a paren
expression that arrives at ANY of its slots. Its sibling
`hasPendingForwardFormArg`, which decides the same thing for a WORD,
asks the parked forward's next slot (`fwd.Sig.FormArgs[fwd.CollectedArgs]`),
which is the position.

A paren expression arrives, rather than being written, when a name bound
to one is stepped — a binding made by a host, a parameter a host call
bound, a loop's element. With `form2q a b` (the form slot second) and
`raw2q a b` (no paren or form slot), and `x` bound to `(addq 1 2)`:

```
form2q p( addq 1 2 ) 1      → [3 1]              (written at the ordinary slot: evaluated)
form2q x 1                  → [(addq 1 2) 1]     (arriving at the same slot: captured as code)
raw2q x 1                   → [3 1]              (a signature with no such slot: evaluated)
```

The plan walk has its own looseness of the same kind: it keeps a paren
expression when ANY overload of the word marks the position, and the
overload that then runs may not be that one — it is then evaluated at
arrival instead, unless that overload marks some other position.

`core/spec/divergent.tsv` pins three rows, and the Lean specification
reproduces the arm (`Engine.lean` `pendingWantsRawParen`,
`Theorems/Raw.lean` `nur414_an_arriving_paren_is_kept_by_the_signature`).
No reproduction through the shipped words was found: `afn` and `quote`
are the shipped signatures with a raw-paren slot, and `afn`'s other slot
is itself a no-evaluation slot.

**Proposed verdict:** resolve by fix — `pendingForwardWantsRawParen` asks
the parked forward's next slot, as `hasPendingForwardFormArg` does.

---

## NUR415 — the binder that takes a splice's marker is known by its name {#nur415}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a name bound to one value where the splice was meant)

**Rule:** a word bound to a DATA splice, where another word is collecting
an argument, is read as the group `(w)`: `f w ≡ f (w)`
(`core/go/engine.go`, the `stepWord` substitution; `collect_kernel.go`,
the plan walk). The one deliberate exception is a BINDER: "`def y xs`
with xs splice-bound must rebind the marker itself — the new name ALIASES
the splice" (`bindsReferent`). A function is the same function under any
name it is bound to: `def mydef def/v` makes `mydef` call as `def` does,
and the frame analysis already reads the FUNCTION for exactly that reason
(`fnValueIsBindingWord`, "a name bound to a binding word's VALUE …
installs into this frame exactly as the word itself would").

**Divergence:** the exception is decided by the collecting word's name —

```go
func bindsReferent(name string) bool { return name == "def" }
```

— on the argument that "def is frozen (reserved_word), so the name is a
reliable identity". The name is reserved; the function is not confined to
it. Under any other name, and for any other word that binds, the operand
is the group:

```
def w word [1 2] ; def y w ; y                        → 1 2      (y is the splice)
def w word [1 2] ; def y (w) ; y                      → 2 1      (the group: y is 1, and 2 is left)
def mydef def/v ; def w word [1 2] ; mydef y w ; y    → 2 1      (def's own function: the group)
```

`core/spec/dispatch.tsv` pins the `bindq` and `mydef` rows — core/ts has
the same test — and the Lean specification reproduces it
(`Engine.lean`, `stepWord` and `collectWalk`; `Theorems/Splice.lean`
`nur415_the_binder_is_known_by_its_name`).

**Proposed verdict:** resolve by fix — `bindsReferent` asks whether the
collecting word's function IS a binder (the identity test
`fnValueIsBindingWord` already makes), so `mydef y w` aliases the splice
as `def y w` does. Whether a host binder other than `def` should alias
too (lang's `unpack`) is the same question NUR384 asks of the frame
analysis, and wants the same answer.

---

## NUR416 — a splice marker has no canonical form {#nur416}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · visible (a debug dump where source was promised)

**Rule:** ADR-015, "Canon always round-trips": "`canon v` renders boru
source that re-parses to a value `deq` to `v`. Every value; no exempt
kinds. A rendering no parser accepts — a debug spelling, a struct dump, a
pointer address — is a defect, not a display choice".

**Divergence:** `canon` (`core/go/canon.go`) has no arm for a splice
marker (`Word/__SP`) and falls through to the engine's own value print: a
struct dump of the marker, with the payload printed by `Value.String`
rather than by canon — so a word in it is `word(x)`, the spelling
`canon.go` itself calls "the debug spelling ADR-015 calls a defect". A
marker stays on the stack whenever one is taken as a value and not
stepped: `w/v`, a member of a quoted list.

```
def w word [1 2] ; w/v            → word()({[1 2]})
def w word [1 2] ; canon w/v      → "word()({[1 2]})"
def w word ["a" x] ; w/v          → word()({['a' word(x)]})
```

The two ports do not print the same dump: core/ts answers
`word(undefined)` for each of these. `core/spec/divergent.tsv` pins two
rows of the kind; the Lean specification states the Go spelling for a
payload of lists, maps, words, paren expressions and scalars
(`Canon.lean` `debugValue` — a string between single quotes with nothing
escaped, a paren expression as `paren([…])`), not for one that holds a
function, and its differential fuzzer compares only what stands before a
marker's dump.

**Proposed verdict:** resolve by fix — canon gets an arm for the marker
in both ports: the construction that makes one over the payload's canon,
as a function value renders as its `fn` construction. (What that source
is — `word [1 2]` re-parses to a marker that fires where it stands — is
ADR-015's question for a value that acts when stepped, and the answer
chosen for a function value is the precedent.)

---

## NUR417 — a function value of no parameters is called or kept by where it came from {#nur417}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a name bound to a call's result where the function was meant)

**Rule:** ADR-016, "Arity and origin never change function behaviour":
"Every function behaves the same way whatever its arity and wherever it
came from — named or anonymous, module or local, boru or native." It names
this very case as one of two defects standing when it was written:
"`execFnDefLiteral` treats a 0-arg **anonymous** value as data where a
named one dispatches."

**Divergence:** the gate is still there (`core/go/engine.go`
`execFnDefLiteral`):

```go
if ((fnDef.Anonymous && !applied) || fnDef.Macro) &&
    fwdCount == 0 && len(positions) == 0 {
    e.Pointer++
    return nil
}
```

What changed since ADR-016 is `applied`: an explicit `apply` now calls
either kind (`MarkApplied`, `takeAppliedMark` — whose comment records that
without it "the gate let ORIGIN decide … which ADR-016 forbids"). The
difference the ADR named was not removed, only made answerable: a
function value of no parameters that nobody applied is called where it is
stepped if `fn` made it, and is data if `=>` made it.

```
fn [[] [Integer] [42]]                     → 42
[] => [42]                                 → fn
(fn [[] [Integer] [42]])                   → 42
([] => [42])                               → fn
[(fn [[] [Integer] [42]])]                 → [42]
[([] => [42])]                             → [fn]
def a (fn [[] [Integer] [42]]) ; a/v       → 42       (a is bound to the RESULT)
def a ([] => [42]) ; a/v                   → fn a
def a fn [[] [Integer] [42]] ; a/v         → fn a     (collected by `def`, it was never stepped)
```

So a `fn` value of no parameters cannot be produced by an expression and
then bound, stored in a list or handed to a word that hands it back: the
moment it is stepped with nothing waiting for it, it is spent. A word
that collects one and returns it shows the same thing — `dupq f/v` calls
each copy of a named one and leaves two functions of an anonymous one.

`core/spec/dispatch.tsv` pins the named kind through `fn( RTYPE [ body ]
)` (all three runners agree), `core/spec/divergent.tsv` the anonymous kind
and the application mark through the `afn0q` and `applyq` fixtures, and
the Lean specification reproduces the gate (`Engine.lean`
`dispatchFnValue`; `Theorems/ZeroArg.lean`
`nur417_where_it_came_from_decides`).

**Proposed verdict:** resolve by fix — one answer for both, and the
anonymous one is the answer that keeps a function a value: unapplied, a
function of no parameters is data where it stands, and a NAME bound to it
or an `apply` calls it. (The other uniform answer — both are called where
they stand — would make `([] => [42])` unbindable too.)

---

## NUR418 — unbinding a type does not release its name {#nur418}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (a `type_error` at the redefinition)

**Rule:** `undef` undoes `def` (REFERENCE.md's word table: "`undef` —
Remove the latest definition"): the name's newest binding is removed and
what it shadowed, or nothing, is left. A name with no binding is free.

**Divergence:** a type's name is reserved as well as bound, and `undef`
removes only the binding. `InstallType` registers every part of the name
(`core/go/core_type.go`, the `RegisterPart` loop at its end) and
`validateTypeName` refuses a name with a registered part — unless the
name is a type binding NOW, which is what lets a redefinition through:

```
def Foo 1 ; def Foo 2 ; 2 is Foo            → true      (a redefinition stacks)
def Foo 1 ; undef Foo ; Foo                 → undefined word: Foo
def Foo 1 ; undef Foo ; def Foo 2           → type_error: name part "Foo" in "Foo" conflicts with an existing type name
def Foo Integer ; undef Foo ; def Foo String → the same
```

So the one sequence that leaves a name unbound is the one after which it
cannot be bound. `undef` retires the minted node (`TypeTable.Retire`) and
leaves `Types.parts` alone; nothing ever removes a part but the analysis
pass's own rollback (`ForgetTypePartsSince`).

`core/spec/divergent.tsv` pins it through the `typeq` fixture, and the
Lean specification states it (`TypeInstall.lean` `registerPart`;
`Theorems/TypeInstall.lean` `nur418_unbinding_does_not_release_the_name`).

**Proposed verdict:** resolve by fix — a part is reserved while a binding
that registered it is live: `undef` of a type binding releases the parts
no other live type binding of the registry holds.

---

## NUR419 — a named type does not have its pending operand evaluated {#nur419}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`no signature matches`) but wrong

**Rule:** NUR235's, as fixed: a pending list or map standing at a slot is
not yet the value the callee receives, so a slot that judges a
container's CONTENTS has it evaluated first (`core/go/match.go`
`patternOperand`). And a name is its content: `def L [:Integer]` gives
the typed list a name, and `x is L` is `x is [:Integer]`.

**Divergence:** the evaluation is keyed on the slot's PATTERN. A typed
list or a map shape written in the parameter list is a pattern; the same
shape under a name is the slot's TYPE (the minted node, `FnParam.Type`),
with no pattern — and the node's membership rule
(`BindingBodyUnifier.Match`) is handed the operand as it stands:

```
def f fn [[n:[:Integer]][Any][n]] ; f [1 add 2]                    → [3]
def L [:Integer] ; def f fn [[n:L][Any][n]] ; f [1 add 2]          → no signature matches (got List; nearest [L])
def L [:Integer] ; [1 add 2] is L                                  → true
def L [:Integer] ; def f fn [[n:L][Any][n]] ; f [3]                → [3]
def f fn [[n:{a:Integer}][Any][n]] ; f {a:(1 add 2)}               → {a:3}
def M {a:Integer} ; def f fn [[n:M][Any][n]] ; f {a:(1 add 2)}     → no signature matches
```

The check pass reports the same `no_signature`, so the two lanes agree
with each other and disagree with `is`. A union with a container among
its alternatives is the same case (`DisjunctUnifier.Match`).

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Match.lean` `patternNeed` reads `Sig.pattern?`, which a named type is
not; `Theorems/TypeInstall.lean`
`nur419_a_named_types_pending_operand_is_not_evaluated`).

**Proposed verdict:** resolve by fix — `patternOperand`'s question is
"does this slot's verdict read a container's contents", and a slot whose
type is a node with a content-deciding rule over a container reads them:
ask the node (`TypeContentOf`) where there is no pattern.

---

## NUR420 — an omitted parameter of a named type is given a base value the type refuses {#nur420}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud, late (the tape's growth ceiling)

**Rule:** an optional parameter (`n?:T`) adds a signature without it
whose body calls the function with `T`'s base value (`core/go`
`ExpandOptionalSigs`, `omittedDefaultValue`). A parameter
whose type has no base value, or whose own pattern refuses the base
value, adds nothing — `def g fn [[n?:1][Any][n]] ; g` is `no signature
matches`, because 0 is not 1.

**Divergence:** the refusal is the PATTERN's. A parameter of a named
type has the node for its type and no pattern, and the base value is
read off the lattice: `One` (`def One 1`) sits under Integer, so its base
value is 0, and nothing asks `One` whether 0 is a member. The added
signature's body calls `g 0`; the one-parameter signature refuses 0; the
signature of no parameters takes the call again:

```
def One 1 ; def g fn [[n?:One][Any][n]] ; g            → tape_exhausted (the 396718-entry ceiling)
def Big (Integer gt 10) ; def g fn [[n?:Big][Any][n]] ; g   → the same
def g fn [[n?:1][Any][n]] ; g                          → no signature matches
def Z 0 ; def g fn [[n?:Z][Any][n]] ; g                → 0       (the base value happens to be the member)
def U (Integer tor String) ; def g fn [[n?:U][Any][n]] ; g  → no signature matches (a union has no base value)
```

The Lean specification states the expansion as the kernel makes it
(`FnSpec.lean` `expandOptional`; `Theorems/TypeInstall.lean`
`nur420_an_omitted_parameter_of_a_named_type_is_given_a_base_value_unasked`).
No corpus row pins it: the answer is a resource limit.

**Proposed verdict:** resolve by fix — the expansion asks the parameter's
type, not only its pattern, whether the base value is a member
(`v.Is(node)`), and adds nothing when it is not: the inline form's answer.

---

## NUR421 — a singleton or structural type passes for a value of the type it sits under {#nur421}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a wrong number)

**Rule:** a type is not a value of itself: a type literal is refused at
every slot that reads a payload (`core/go/signature.go`
`rejectsTypeLiteral`, whose comment gives the reason — "handlers that
read its payload via AsX() would silently pull the zero value. That used
to make programs like `addq Integer 1` quietly compute `addq 0 1`
instead of raising").

**Divergence:** the refusal has an exemption for a node "carrying
recorded type CONTENT" — written so that `refine Table R` still collects
a record's name where it collected the record's body — and every
singleton and structural type is such a node. It is minted under the
node its content sits at, so the slot's lattice test admits it, and the
handler reads the payload it does not have:

```
def One 1 ; One add 1                                     → 1        (0 + 1)
def Seven 7 ; Seven mul 3                                 → 0
def L [:Integer] ; size L                                 → 0
def S "abc" ; size S                                      → 0
def One 1 ; def f fn [[n:Integer][Integer][n add 1]] ; f One   → 1
Integer add 1                                             → no signature matches
def P (refine Integer) ; … P at an Integer slot           → refused (a newtype records no content)
```

The singleton is neither read as its literal (`One add 1` is not 2) nor
refused. A union's node sits under `Type/Disjunct` and is refused by the
lattice test, so only the kinds minted under a value type show it.

`core/spec/divergent.tsv` pins it through `typeq` and the Integer-slot
fixtures, and the Lean specification states it (`Match.lean`
`rejectsTypeLiteral`; `Theorems/TypeInstall.lean`
`nur421_a_singleton_passes_for_a_value`).

**Proposed verdict:** resolve by fix — the exemption is for a slot that
WANTS a type's content (a `Node`-typed type argument such as `refine
Table`'s), not for every slot: keep the refusal at a concrete-payload
slot whatever the node records, and let the words that take a named
structure declare it (a type-arg slot).

---

## NUR422 — the meet of two named types depends on their order {#nur422}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a different answer for the swapped operands)

**Rule:** unification is the MEET of its two operands: it does not
depend on their order, and it is a function of what they denote.
`core/go/unify_disjunct.go` states the disjunct's rule so — "the meet is
the disjunct of the meets of its alternatives with that value — the set
intersection, and what `tand` answers for the same pair" — and
REFERENCE.md names `tand` the intersection.

**Divergence:** two named types are settled by the LEFT operand's rule
(`dispatchUnifier` walks from each denotation in turn and takes the first
Unifier). A union's rule (`DisjunctUnifier.Unify`) puts the other operand
to its alternatives; a singleton's or a structural type's
(`BindingBodyUnifier.Unify` → `unifyMembership`), facing another TYPE,
"settles by the structural rule" — the lattice, where no minted type is
under another:

```
def One 1 ; def Foo (Integer tor String)
One unify Foo                      → One        (Foo's rule: Integer takes the singleton)
Foo unify One                      → unify-fail (One's rule: the lattice)
One unify (Integer tor String)     → 1          (the union in place is a VALUE to One's rule)
(Integer tor String) unify One     → 1
One tand Foo  /  Foo tand One      → 1
def L [:Integer] ; def Foo ([:Integer] tor String)
L unify Foo                        → [:Integer]
Foo unify L                        → unify-fail
```

(An infix `a unify b` hands `b` to the first slot, so the kernel's left
operand is the one written second.) Three answers for one pair of types —
the type, the value, nothing — by order and by whether the union has a
name.

`core/spec/divergent.tsv` pins the kernel's answers, and the Lean
specification states them (`Unify.lean` `unifyInner`, the two-named-types
arm; `Theorems/TypeInstall.lean`
`nur422_the_meet_of_two_named_types_depends_on_their_order`).

**Proposed verdict:** resolve by fix — a type-level pair in which either
side is a union node is the union's (try both operands' rules for the
one that owns a type-level answer, as the both-bare-nodes case of
`dispatchUnifier` already does for `OptNum unify None`), and the answer
for a singleton against a union is one thing whichever is named.

---

## NUR423 — a union met inside a typed container comes back as a zero {#nur423}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a wrong value)

**Rule:** the meet of a list with a typed list is, element by element,
the meet of the element with the child type
(`unifyTypedListWithConcrete`); and `Integer tor String` against
`Integer` is `Integer` — which is what the same pair answers outside a
container, and in a plain map (`{a:(Integer tor String)}` against
`{a:Integer}` is `{a:Integer}`).

**Divergence:** each element's meet is passed through
`reparentSwappedElem` (`core/go/unify_list.go`), written for a VALUE
narrowed into a newtype: "Unify of a concrete element against a
bare-refine child returns the TYPE LITERAL … Return the source element
reparented to the canonical minted type instead." Its test is
`IsBareTypeNode(&unified) && IsConcrete(&src)` — and a union VALUE is
concrete. So when a union element meets the child as a single bare type,
the union's payload is retagged with that type and handed back: a value
whose type is Integer and whose payload is a `DisjunctInfo`. Every
reader takes it for the type's zero:

```
def U (Integer tor String) ; (quote [U]) unify [:Integer]     → [0]
(Integer tor String) unify Integer                            → Integer
core/spec:  meetq [q d( Integer String ) ] [: Integer ]       → [0]      core/ts: [Integer]
            meetq {q a: d( Integer String ) } {: Integer }    → {a:0}    core/ts: {a:Integer}
            meetq [q d( String Boolean ) ] [: Scalar/String ] → ['']     core/ts: [String]
            meetq [q d( 1 2 ) ] [: Integer ]                  → [(1 tor 2)]   (the meet is no bare type: untouched)
```

Found by the specification's differential fuzzer
(`spec/tools/diff-fuzz.py`) once it generated named unions inside lists.
core/ts and the Lean specification answer the meet; the five rows are in
`core/spec/divergent.tsv` with the specification on core/ts's side.

**Proposed verdict:** resolve by fix — the retag is for a plain value:
`reparentSwappedElem` returns `unified` untouched when the source is
itself a type (`IsTypeBody(&src)`), in the typed-list and the typed-map
walk alike.

---

## NUR424 — a word literal written after a word is not claimed by a slot of a named type {#nur424}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`no signature matches`) but wrong

**Rule:** the one argument rule (CLAUDE.md): a call form only chooses
where the split falls — `f a ≡ a f`. And a named type is its content:
`def Foo (String tor Boolean)` admits what `(String tor Boolean)` admits.

**Divergence:** the plan-time scan of the tokens after a word
(`core/go/collect_kernel.go` `CollectCandidateScan`) does not resolve
`true`, `false` or an unbound name: it asks the slot whether "a Boolean"
— "an atom" — would fit, with a PROBE that has the type and no payload
(`booleanProbeDatum`, `atomProbeDatum`: `Datum{Parent: TBoolean}`). A
builtin slot answers by the lattice and is satisfied. A named type's
membership rule treats a value with no payload as a TYPE — "the type
itself, not an inhabitant" (`DisjunctUnifier.matchR`,
`matchMembership`) — and asks the lattice whether Boolean is under the
minted node, which nothing is:

```
def Foo (String tor Boolean) ; def f fn [[n:Foo][Any][n]]
f true          → no signature matches (got Word; nearest [Foo])
true f          → true
f (true)        → true
f "a"           → a
true is Foo     → true
def f fn [[n:(String tor Boolean)][Any][n]] ; f true     → true     (the union in place is a pattern)
def T true ; def f fn [[n:T][Any][n]] ; f true           → no signature matches
def T true ; def f fn [[n:T][Any][n]] ; true f           → true
```

The check pass reports the same `no_signature`. Found by the
specification's differential fuzzer once it drew a function of a named
type called on `true` (`spec/tools/diff-fuzz.py`).

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Match.lean` `scanAdmits`, the probe; `Theorems/TypeInstall.lean`
`nur424_a_word_literal_is_not_claimed_by_a_slot_of_a_named_type`).

**Proposed verdict:** resolve by fix — for a slot whose type has a
content-deciding membership rule (`HasConstraintUnify`), the scan asks
with the VALUE the word literal denotes (`true`/`false` are known at
plan time; an unbound name is its atom), as it already does for every
literal token that is not a word.

---

## NUR425 — a typed container over a singleton's name is dead in a declaration {#nur425}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`no signature matches`, or a `type_error` on a return) but wrong

**Rule:** a name bound to a type is that type wherever a type is read:
`def One 1 ; [1] is [:One]` is `true`, because `[:One]` is a list of the
type whose one member is 1.

**Divergence:** a typed container written as a parameter's or a return's
declaration has its child resolved when the specification is read, by a
cascade of its own (`core/go/generics_unify.go` `ResolveSigChildParam`):
a name that is a type binding is replaced by the binding's body **only if
`IsTypeBody` accepts the body**. A union, a typed container and a bare
type are type bodies; a literal is not — it is admitted as a type's body
by the separate `IsLiteralTypeBody` test the installer runs. So over a
singleton's name, or a list or map literal's, the child is left the WORD,
and the pattern is a container of an unresolved name:

```
def One 1 ; [1] is [:One]                                    → true
def One 1 ; def f fn [[m:[:One]][Any][9]] ; f [1]            → no signature matches (got List; nearest [List])
def One 1 ; def f fn [[m:{:One}][Any][9]] ; f {a:1}          → no signature matches
def One 1 ; def f fn [[n:Any][[:One]][n]] ; f [1]            → type_error: return value 1: expected [:word(One)], got List
def One 1 ; def L [:One] ; def f fn [[m:L][Any][9]] ; f [1]  → 9        (the installer resolves the child)
def U (Integer tor String) ; def f fn [[m:[:U]][Any][9]] ; f [1]   → 9  (a union's body is a type body)
def Shp {a:1} ; def f fn [[m:[:Shp]][Any][9]] ; f [{a:1}]    → no signature matches
```

A map pattern's FIELD is read by the same cascade, "arm for arm"
(`resolveSigFieldType`), and has the same hole:

```
def U (Integer tor String) ; def f fn [[{a:U}][Any]["hit"]] ; f {a:5}     → hit
def One 1 ; def f fn [[{a:One}][Any]["hit"]] ; f {a:1}                    → no signature matches
def Sh {x:Integer} ; def f fn [[{a:Sh}][Any]["hit"]] ; f {a:{x:5}}        → no signature matches
```

The return's message prints the unresolved word. Found in review of the
specification's model, which had resolved the child as a literal's shape
is resolved everywhere else; the kernel's answers are pinned in
`core/spec/divergent.tsv` and stated in the Lean specification
(`FnSpec.lean` `resolveSigName`, `resolveSigChild`, `resolveSigFields`;
`Theorems/TypeInstall.lean`
`nur425_a_typed_container_over_a_singletons_name_is_dead_in_a_declaration`;
`Theorems/FnShape.lean` `a_map_patterns_field_that_names_a_type`).

**Proposed verdict:** resolve by fix — the cascade's test is "is this
name a type binding", which `TopTypeBody` already answers: substitute the
body whatever its kind, as the installer's own resolution of `def L
[:One]` does.

---

## NUR426 — a tagged value unifies with any value of a type above its newtype {#nur426}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a wrong match)

**Rule:** two concrete values unify exactly when they are the same value
(`core/go/unify.go` `unifySameOrSubtype`: "same type, different literal
values" is a failure). A newtype is nominal — "symmetric-strict, like
Haskell/Rust/Go newtypes" (`core/go/CLAUDE.md`) — so a `Pos` is, if
anything, FURTHER from a plain Integer than another Integer is.

**Divergence:** `unifySameOrSubtype` compares payloads only when the two
types are EQUAL. When one type is strictly under the other it answers
the narrower side without looking at either payload — the arm written
for a type against a type:

```go
if aType.IsSubtypeOf(bType) { return a, nil }
if bType.IsSubtypeOf(aType) { return b, nil }
```

Builtin scalars never reach it — no scalar's type is strictly under
another value's type — but a value tagged with a newtype sits strictly
under its base (and one builtin value does reach it from the other side:
a `Resource` instance, whose type has `Entity` under it — NUR515):

```
def Pos (refine Integer) ; def x:Pos 5
x unify 7                                         → 5 true
x is 7                                            → true
[x] unify [7]                                     → [5] true
def f fn [[n:7][Any]["seven"]] ; f x              → seven
case x [7 ["seven"]] ["other"]                    → takes the 7 arm
x eq 7                                            → false
def y:Pos 7 ; x unify y                           → unify-fail      (one type: the payloads are compared)
```

So a literal pattern, a `case` arm and `is` all take a newtype's value
for any literal of its base. `core/spec/divergent.tsv` pins it through
the `tagq` fixture, and the Lean specification states it
(`Unify.lean` `unifySameOrSubtype`; `Theorems/Newtype.lean`
`nur426_a_tagged_value_unifies_with_any_value_above_it`).

**Proposed verdict:** resolve by fix — the subtype arm is for a pair with
a TYPE in it; two concrete values are compared by value whatever their
tags (`ValuesEqual` over the payloads), the answer being the narrower
side when they are equal.

---

## NUR427 — a plain value unifies with a newtype only at the newtype's exact base {#nur427}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`unify-fail`) but uneven

**Rule:** a newtype of `T` is a nominal subtype of `T`, and the typed
bind — `def x:S v` — tags any value of `T` with it: basic's
`defTypedHandler` walks to "the nearest builtin ancestor and unif[ies]
against THAT", noting that "a sibling-of-constraint kernel subtype
(ProperString …) wouldn't match the immediate parent literal but does
match the shared kernel base".

**Divergence:** unification proper has no such walk. A plain value meets
a newtype only through `unifySameOrSubtype`'s subtype arm, which needs
the NEWTYPE to be under the VALUE's type. An Integer sits at Integer, so
a newtype of Integer qualifies. A string sits at ProperString or
EmptyString; an Integer is not at Number; a list is met by the List
literal's own rule, which wants a list on the other side:

```
def Pos (refine Integer) ; 5 unify Pos            → Pos true
def N (refine Number) ; 5 unify N                 → unify-fail
def N (refine Number) ; [5] unify [:N]            → unify-fail
def S (refine String) ; "a" unify S               → unify-fail
def S (refine String) ; ["a"] unify [:S]          → unify-fail
def S (refine String) ; def x:S "a" ; typeof x    → S              (the typed bind tags it)
def S (refine String) ; def x:S "a" ; [x] unify [:S]   → ['a'] true
def S (refine String) ; def x:S "a" ; x unify "a" → unify-fail     (against NUR426's x unify 7 → 5)
def L (refine List) ; L unify Node                → L true
def L (refine List) ; L unify List                → unify-fail
def L (refine List) ; [1 2] unify L               → unify-fail
```

So whether `[v] unify [:T]` narrows its elements into a newtype depends
on whether the base happens to be a leaf that values sit at exactly.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Unify.lean`; `Theorems/Newtype.lean`
`nur427_a_newtype_unifies_only_with_a_value_at_its_base`).

**Proposed verdict:** resolve by fix — one rule for "is this value of the
newtype's base", the typed bind's: the value against the newtype's
nearest builtin ancestor. Unification of a plain value with a newtype
asks that, and `L unify List` is settled by the lattice like every other
type-against-type pair.

---

## NUR428 — a value under a newtype of a type above its own loses its type {#nur428}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a debug dump where a number was)

**Rule:** a tagged value is its payload under another name: `def Pos
(refine Integer) ; def x:Pos 5 ; x` prints `5`, `x add 1` is `6`, and `x`
is an Integer. ADR-015: canon always round-trips.

**Divergence:** the typed bind retags the value with the newtype
(`MintRetagged`), replacing its Parent — and the value's own leaf was
its Parent. Under a newtype of the leaf itself nothing is lost: the
newtype is under the leaf. Under a newtype of a type ABOVE the leaf the
value is no longer under its leaf at all, and everything keyed on the
leaf goes: the renderer walks up from the newtype, finds no formatter
before the root, and falls back to the engine's debug print:

```
def N (refine Number) ; def x:N 5 ; x             → N({5})
def N (refine Number) ; def x:N 5 ; [x]           → [N({5})]
def N (refine Number) ; def x:N 5 ; x is Integer  → false
def N (refine Number) ; def x:N 5 ; typeof x      → N
def N (refine Number) ; def x:N 5 ; x add 1       → 6        (`add` is declared over Number)
def T (refine Any) ; def x:T 5 ; x                → T({5})
def Pos (refine Integer) ; def x:Pos 5 ; x        → 5
def T (refine Any) ; def x:T 0 ; if x ["y"] ["n"]           → y     (true whatever it holds)
def T (refine Scalar) ; def x:T false ; if x ["y"] ["n"]    → y
def N (refine Number) ; def x:N 0 ; if x ["y"] ["n"]        → n     (still a number to `if`)
def P (refine Integer) ; def x:P 0 ; if x ["y"] ["n"]       → n
```

Truthiness goes the same way (`CoerceBoolean` reads a payload only under
Boolean or a number, and otherwise tests the rendering): under a newtype
of `Any` or `Scalar` a zero, `false` and the empty string are all true,
because the dump `T({0})` is not empty.

`N({5})` is not source: it does not parse back. A parameter declared
`n:Integer` refuses `x` (the corpus's `addq`, declared over Integer,
shows it). A String under a newtype of String still renders, because
String itself — not its two leaves — carries the string renderer.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Canon.lean`, the tagged arm; `Theorems/Newtype.lean`
`nur428_tagged_above_its_own_type_a_value_loses_it`).

**Proposed verdict:** resolve by fix — a value keeps what its payload is:
render, and decide leaf membership, from the payload kind when the
Parent chain does not pass through the payload's own leaf (or refuse a
newtype of a non-leaf at `refine`, if a newtype is meant to be of a
value-bearing type only).

---

## NUR429 — a type defined under List, Map or None is true as a condition {#nur429}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent

**Rule:** design/TRUTHINESS.0.md's one rule is presence, and a bare type
has no payload to be present: `Integer`, `Boolean`, `List`, `Map` and
`None` are false as a condition (`core/go/core_helpers.go`
`CoerceBoolean`).

**Divergence:** the test reads a number or a Boolean type by
CONFORMANCE and a list, a map and None by the builtin node itself. A
type a program defines under a number or Boolean is false with its
base; one defined under List, Map or None is true:

```
if Integer ["y"] ["n"]                            → n
def P (refine Integer) ; if P ["y"] ["n"]         → n
def One 1 ; if One ["y"] ["n"]                    → n
if List ["y"] ["n"]                               → n
def L (refine List) ; if L ["y"] ["n"]            → y
def L [:Integer] ; if L ["y"] ["n"]               → y
if Map ["y"] ["n"]                                → n
def M {a:Integer} ; if M ["y"] ["n"]              → y
if None ["y"] ["n"]                               → n
def N (refine None) ; if N ["y"] ["n"]            → y
convert Boolean List  /  def L (refine List) ; convert Boolean L   → false / true
```

Found by the specification's differential fuzzer once it drew a newtype
as an `if` condition (`spec/tools/diff-fuzz.py`). `core/spec/divergent.tsv`
pins it, and the Lean specification states it (`Truth.lean`
`coerceBoolean`; `Theorems/Newtype.lean`
`nur429_a_type_defined_under_list_is_true`).

**Proposed verdict:** resolve by fix — read every family by conformance:
a type under List, Map or None is false as its base is.

---

## NUR430 — two complements have no meet of their own {#nur430}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`unify-fail`) but wrong

**Rule:** unification is the meet, and REFERENCE.md closes the type
algebra under `tor`, `tand` and `tnot`: the values in both `tnot A` and
`tnot B` are the values in `tnot (A tor B)`.

**Divergence:** `unifyNegation` (`core/go/unify_negation.go`) has three
cases for the other operand — `Any`, a concrete value, a type — and a
complement is a concrete VALUE to it (it has a payload). So one
complement is tested for membership of the other: it is unified with
the other's inner type, and a complement against a bare type succeeds
whenever that type is not inside its own. The pair then fails as "value
satisfies the negated type":

```
(tnot Integer) unify (tnot String)        → unify-fail
true is (tnot Integer)  /  true is (tnot String)   → true / true
(tnot Integer) unify (tnot Integer)       → tnot Integer
(tnot Integer) tand (tnot String)         → tnot (Integer tor String)
```

`tand` answers the De Morgan form, as measured above; `unify` does not,
though `unify_disjunct.go` states the two answer the same pair alike. A named complement is the same
(`def NotInt (tnot Integer) ; NotInt unify (tnot String)`).

`core/spec/divergent.tsv` pins it through the `notq` fixture, and the
Lean specification states it (`Unify.lean` `unifyNegation`;
`Theorems/Negation.lean`
`nur430_two_complements_have_no_meet_of_their_own`).

**Proposed verdict:** resolve by fix — a complement against a complement
is `tnot (A tor B)`, the arm `tand` already has.

---

## NUR431 — the complement of a literal refuses its whole type {#nur431}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`unify-fail`) but wrong

**Rule:** a type has no meet with a complement only when it is "wholly
contained in the negated type" (`unifyNegation`'s own message). `Integer`
is not contained in `5`.

**Divergence:** containment is asked of the two NODES —
`denotedType(val).ConformsTo(denotedType(neg.Inner))` — and
`denotedType` of anything that is not a bare node is its Parent. A
literal's Parent is its type; a typed list's is List. So the complement
of a literal is read, at the type level, as the complement of the
literal's whole type:

```
(tnot 5) unify Integer                    → unify-fail
(tnot 5) tand Integer                     → Never
6 is (tnot 5)                             → true
(tnot 5) unify 6                          → 6 true
(tnot 5) unify Number                     → Number true      (Number is not inside Integer)
(tnot [:Integer]) unify List              → unify-fail
["a"] is (tnot [:Integer])                → true
def NotFive (tnot 5) ; NotFive unify Integer   → unify-fail
```

The value-level answers are right; only a TYPE against such a complement
is wrong, and `tand` is wrong with it.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Unify.lean` `unifyNegation`; `Theorems/Negation.lean`
`nur431_the_complement_of_a_literal_excludes_its_whole_type`).

**Proposed verdict:** resolve by fix — make the containment test only
for an inner type that is a bare node (`isPlainTypeRef` already excludes
a union, a complement and a bounded scalar: exclude everything with a
payload), and hand the type back whole otherwise, as an overlapping type
is.

---

## NUR432 — a name inside a complement is neither resolved nor rendered {#nur432}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a value in a type and in its complement)

**Rule:** a value is a member of `tnot T` exactly when it is not a member
of `T`. And ADR-015: canon always round-trips.

**Divergence:** two things, both where a complement holds a shape with a
name in it.

*It is not resolved.* Unification resolves the bare words inside both
operands first (`core/go/resolve.go` `resolveWordsDeep`): a type's name
becomes the type, any other name an atom. The walk enters a list, a
union and a typed container — and has no arm for a complement, so the
inner type keeps its WORDS. The candidate's are resolved; a word unifies
with neither an atom nor a type; so the candidate is "not a member of
the inner type", and is admitted:

```
(quote [foo]) unify (quote [foo])                  → [foo] true
(quote [foo]) unify (tnot (quote [foo]))           → [foo] true
(quote [foo]) is (tnot (quote [foo]))              → true
[5] unify (quote [Integer])                        → [5] true
[5] unify (tnot (quote [Integer]))                 → [5] true
[true] unify (tnot [true])                         → unify-fail      (nothing to resolve: correct)
```

*It is not rendered as source.* `canon` has no arm for a complement and
falls to the engine's value print, whose negation arm prints the inner
type with `Inner.String()` — the debug format, as for a splice marker's
payload (NUR416):

```
tnot (quote [foo])                                 → tnot [word(foo)]
```

Found in review of the specification's model (PR #583), which had
printed the inner type as canon. `core/spec/divergent.tsv` pins both
through the `notq` fixture, and the Lean specification states them
(`Canon.lean`, the negation arm; `Unify.lean` `resolveWordsDeepWith`;
`Theorems/Negation.lean`
`nur432_a_name_inside_a_complement_is_not_resolved`).

**Proposed verdict:** resolve by fix — give `resolveWordsDeep` a negation
arm (resolve the inner type, as a union's alternatives are), and give
`canon` one that prints `tnot` and the inner type's canon.

---

## NUR433 — a comparison word builds its refinement over the bound's type, not the type it was given {#nur433}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a member refused, a non-member admitted)

**Rule:** REFERENCE.md, "Predicate refinement": "The comparison words
refine every ordered scalar base — `Integer`, `Float`, `Number`,
`String`, `Boolean`, `Atom` and `Bytes`". `T gt b` is the values of `T`
above `b`, as `between lo hi T` is the values of `T` within the bounds.

**Divergence:** the dependent signature (`core/go/depscalar.go`
`MakeDepScalarSig`) finds the base of the TYPE it was given, checks the
bound against it — and then builds the result with `NewDepScalar(kind,
args[0])`, which finds the base again from the BOUND's own type.
`BetweenHandler`, beside it, builds over the type's base. Three faces:

*A base above the bound's is narrowed to the bound's.*

```
Number gt 10                               → (Integer gt 10)
11.5 is (Number gt 10)                     → false
Number gt 10.0                             → (Float gt 10.0)
11 is (Number gt 10.0)                     → false
between 1 5 Number                         → (Number gte 1 lte 5)
3.5 is (between 1 5 Number)                → true
(between 1 5 Number) unify (Number gt 2)   → unify-fail
(between 1 5 Integer) unify (Number gt 2)  → (Integer gt 2 lte 5)
```

*A named refinement's own bounds are lost* — the type contributes its
base and nothing else:

```
def Big (Integer gt 10) ; Big lt 5         → (Integer lt 5)
def Big (Integer gt 10) ; 3 is (Big lt 5)  → true        (3 is no Big)
def Big (Integer gt 10) ; 5 is (Big lt 20) → true
```

*A newtype is lost the same way:* `def Pos (refine Integer) ; Pos gt 10`
is `(Integer gt 10)`, a type every Integer above 10 is a member of,
tagged or not.

`core/spec/divergent.tsv` pins the three through the `gtq`, `ltq` and
`betweenq` fixtures, and the Lean specification states them
(`Unify.lean` `boundedOf` against `betweenOf`; `Theorems/Bounded.lean`
`nur433_the_base_is_the_bounds`).

**Proposed verdict:** resolve by fix — build over the base the handler
already computed from the type (`NewValueRaw(base, info)`, as `between`
does), and where the type is itself a refinement, meet the new bound
with its bounds. What `Pos gt 10` should be over a newtype — a
refinement that keeps the tag, or a refusal — is a ruling.

---

## NUR434 — a refinement passes for a value of its base {#nur434}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a wrong number)

**Rule:** the one NUR421 states — a type is not a value of itself, and a
type literal is refused at every slot that reads a payload
(`core/go/signature.go` `rejectsTypeLiteral`): `Integer add 1` matches no
signature.

**Divergence:** a refinement is a value node at its base carrying its
bounds as the payload (`core/go/depscalar.go` `NewDepScalar`: "the
resulting Value's Parent IS that base type"). It has a payload, so it is
no type literal to the refusal; it sits at the base, so the slot's
lattice test admits it; and the handler reads a number it does not hold.
Everything that asks "is this an Integer" is answered yes:

```
(Integer gt 10) add 1                                    → 1         (0 + 1)
(Integer gt 10) mul 3                                    → 0
size (String gt "m")                                     → 0
def f fn [[n:Integer][Any][n add 1]] ; f (Integer gt 10) → 1
Integer add 1                                            → no signature matches
Integer gt (Integer gt 10)                               → (Integer gt (Integer gt 10))    (a refinement as a BOUND)
def f fn [[n:7][Any]["seven"]] ; f (Integer gt 5)        → seven     (the pattern 7 unifies with the type)
def f fn [[n:7][Any]["seven"]] ; f (Integer gt 10)       → no signature matches
(Integer gt 10) unify (tnot 11)                          → unify-fail   (12 is in both)
[(Integer gt 10)] unify [:Integer]                       → [(Integer gt 10)]
def Big (Integer gt 10) ; Big add 1                      → 1         (NUR421's exemption, for the named one)
```

The complement's test is the same confusion from the other side
(`core/go/unify_negation.go` `unifyNegation`): it asks `IsConcrete`, the
refinement has a payload, so it is tested as a VALUE — "does it unify
with 11" — and, the answer being yes, refused.

`for (Integer gt 10) [i]` is a proper `for_error`; that word checks.

`core/spec/divergent.tsv` pins it through the Integer-slot fixtures, and
the Lean specification states it (`Value.lean` `bounded`, a value node at
its base; `Theorems/Bounded.lean` `nur434_a_bounded_scalar_passes_for_a_value`).

**Proposed verdict:** resolve by fix — refuse a refinement where a type
literal is refused (`rejectsTypeLiteral`, and `IsConcrete`'s readers of
it: a refinement is not concrete), and refuse one as a bound.

---

## NUR435 — a named refinement does not meet what its bounds meet {#nur435}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a meet that exists is refused)

**Rule:** a name bound to a type means the type: `def U (Integer tor
String)` unifies as the union does, and `U unify U` is `U`.

**Divergence:** unification asks a NAMED type's own rule before the
table of folds (`core/go/unify.go` `unifyInner`, "a membership NODE
outranks the shape folds"), and a named refinement's rule
(`core/go/unify_dep.go` `DepScalarUnifier`) knows a refinement, a value
of its base and the lattice. A union and a complement, which rule before
a refinement written in place, are never reached:

```
(Integer gt 10) unify (5 tor 15)                       → 15
def Big (Integer gt 10) ; Big unify (5 tor 15)         → unify-fail
def Big (Integer gt 10) ; (5 tor 15) unify Big         → unify-fail
(Integer gt 10) unify (tnot String)                    → (Integer gt 10)
def Big (Integer gt 10) ; Big unify (tnot String)      → unify-fail
def Big (Integer gt 10) ; def U (Integer tor String) ; Big unify U   → Big
def Big (Integer gt 10) ; def U (Integer tor String) ; U unify Big   → unify-fail
def Big (Integer gt 10) ; Big unify Big                → (Integer gt 10)
def U (Integer tor String) ; U unify U                 → U
def P (refine Integer) ; P unify P                     → P
```

The last three: against itself a named refinement answers its bounds,
where a named union, a typed list, a singleton and a newtype answer
their name.

`core/spec/divergent.tsv` pins it through `typeq` over the `gtq`
fixture, and the Lean specification states it (`Unify.lean`
`unifyNamed`, the bounded arm; `Theorems/Bounded.lean`
`nur435_a_named_bounded_scalar_misses_the_union`).

A declared predicate is the same case (measured 2026-11-28): with `def
Pos fnpred n:Integer [n gt 0]`, `Pos unify (1 tor 2)` and `(1 tor 2)
unify Pos` are `unify-fail` — the union is put to the predicate as ONE
candidate, which its parameter does not take — where `5 is (Pos tor
String)` is `true`.

**Proposed verdict:** resolve by fix — the named rule hands a union or a
complement to that operand's rule, as the unnamed fold order does, and
answers the name when both sides are the same node.

---

## NUR436 — the complement of a type directly under `Any` is `Never` {#nur436}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a member refused; a return nothing satisfies)

**Rule:** REFERENCE.md, the complement: "`tnot Never` is `Any`, `tnot
Any` is `Never`, and `tnot (tnot T)` is `T`"; a value is a member of
`tnot T` exactly when it is not a member of `T`.

**Divergence:** `NegateType` decides "the operand is Any" with
`isAnyShape` (`core/go/core_boolean.go`), whose first test is
`v.Parent().Equal(TAny)` — written for a carrier, whose Parent is the
type it carries. A type LITERAL is its own node, and its Parent is the
node above it: so every type whose parent is `Any` is taken for `Any`.

```
tnot Scalar                                → Never
tnot Node · tnot Type · tnot Word · tnot Ideal   → Never
tnot List                                  → tnot List        (one step further down: correct)
[1] is (tnot Scalar)                       → false            (a list is no Scalar)
5 is (tnot List)                           → true
tnot (tnot Scalar)                         → Any
List tand (tnot Scalar)                    → Never
(tnot Scalar) tor Integer                  → Integer
def f fn [[n:(tnot Scalar)][Any]["took it"]] ; f [1]   → signature_error
def f fn [[n:(tnot Number)][Any]["took it"]] ; f [1]   → took it
def f fn [[n:Any][(tnot Scalar)][n]] ; f [1]           → type_error: expected Never, got List
def T (refine Any) ; tnot T                → Never
def T (refine Any) ; 5 is T                → false
def T (refine Any) ; 5 is (tnot T)         → false            (5 is in neither)
```

Found by the specification's differential fuzzer; the complement's model
(PR #583) had not drawn a type directly under the top.
`core/spec/divergent.tsv` pins it through the `notq` fixture, and the
Lean specification states it (`Unify.lean` `negateType`;
`Theorems/Bounded.lean` `nur436_the_complement_under_the_top_is_never`).

**Proposed verdict:** resolve by fix — `isAnyShape` tests the NODE a type
literal is (`literalNode`), and the Parent only of a carrier.

---

## NUR437 — a predicate's Boolean verdict is a value where its input type admits a Boolean {#nur437}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a predicate that admits everything; a Boolean bound in a value's place)

**Rule:** REFERENCE.md, "Arbitrary predicates — `fnpred`": "Two
membership conventions, and the body chooses: return a **Boolean**, or
return the **value** for a member and `none` for a non-member".

**Divergence:** the run's result is decoded in `runPredicateBody`
(`core/go/registry.go`). A Boolean is read as a verdict "ONLY when the
predicate's input domain doesn't include Boolean" (`booleanIsValue :=
TBoolean.ConformsTo(inputT)`) — so that `def Flag fnpred b:Boolean [b]`
can admit `false`. Where the input type is `Any`, `Scalar`, or a union
with Boolean in it, the same test holds, and the Boolean the body answers
is taken for its OUTPUT: `false` is a value, the candidate is a member,
and the output is what a typed `def` binds.

```
def Five fnpred n:Integer [n eq 5] ; 6 is Five                    → false
def Five fnpred n:Any [n eq 5] ; 6 is Five                        → true
def Five fnpred n:Any [n eq 5] ; "a" is Five                      → true
def Five fnpred n:Any [n eq 5] ; def f fn [[n:Five][Any]["took it"]] ; f 6   → took it
def Five fnpred n:Any [n eq 5] ; def x:Five 5 ; x                 → true        (the Boolean, not 5)
def Five fnpred n:Any [n eq 5] ; def x:Five 6 ; x                 → false
def Tr fnpred n:Scalar [n eq 5] ; 6 is Tr                         → true
def Tr fnpred n:Scalar [n eq 5] ; def x:Tr 6 ; x                  → Tr({false})  (NUR428's print)
def Tr fnpred n:(Integer tor Boolean) [n eq 5] ; 6 is Tr          → true
def Five fnpred n:Any [if (n eq 5) [n] [None]] ; 6 is Five        → false       (the value convention works)
```

The first documented convention does not work for a predicate over `Any`
— the commonest one to write — and nothing says so: no error, no
diagnostic.

`core/spec/divergent.tsv` pins it through the `fnpredq` fixture, and the
Lean specification states it (`Engine.lean` `askPredicate`;
`Theorems/Predicate.lean` `nur437_a_boolean_is_a_value_where_the_input_takes_one`).

**Proposed verdict:** resolve by fix — a ruling on which reading a
Boolean gets where both are possible. One that removes the trap: a
Boolean is a verdict unless the input type IS Boolean (or under it);
over a wider type a predicate that means to admit `false` says so with
the value convention.

---

## NUR438 — a predicate's output is used by a unification and not by a parameter or a return {#nur438}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (two values for one typed thing)

**Rule:** REFERENCE.md: the value convention "lets a predicate double as
a normaliser"; and (core/go/CLAUDE.md, "Refine matching") a type is
matched "by **one** predicate … applied **symmetrically** at every
boundary".

**Divergence:** a predicate type answers two questions through two
methods. `Unify` (`core/go/unify_predicate.go`, by `unifyMembership`)
yields "the oracle's possibly-narrowed output" — the body's result.
`Match`, which a parameter and a return ask, yields a Boolean, and the
value passes as it was. So the normalised value exists wherever a value
is unified with the type, and nowhere a value is merely admitted by it:

```
def Inc fnpred n:Integer [n add 1] ; 5 unify Inc                       → 6
def Inc fnpred n:Integer [n add 1] ; def x:Inc 5 ; x                   → 6
def Inc fnpred n:Integer [n add 1] ; [1 2] unify [:Inc]                → [2 3]
def Inc fnpred n:Integer [n add 1] ; def xs:[:Inc] [1 2] ; xs          → [2 3]
def Inc fnpred n:Integer [n add 1] ; def f fn [[n:Inc][Any][n]] ; f 5  → 5
def Inc fnpred n:Integer [n add 1] ; def f fn [[n:Any][Inc][n]] ; f 5  → 5
```

And the output is not held to the predicate's own input type: the typed
`def` tags whatever the body answered with the predicate type
(`basic/go/native_definition.go` `defFnPredicateBind`), so a String
under a type minted under Integer reads as the Integer zero:

```
def P fnpred n:Integer [n add "a"] ; 5 unify P        → 5a
def P fnpred n:Integer [n add "a"] ; def x:P 5 ; x    → 0
```

`core/spec/divergent.tsv` pins the first face through the `fnpredq` and
`tagq` fixtures, and the Lean specification states it (`Unify.lean`
`unifyNamed` against `memberMatchO`; `Theorems/Predicate.lean`
`nur438_the_output_is_used_by_a_unification_and_not_by_a_slot`).

**Proposed verdict:** resolve by fix — a ruling on what a normaliser is.
Either a parameter and a return of a predicate type bind and hand back
the output, as the typed `def` does; or a predicate's output is never
used, and the normaliser sentence leaves the reference. In both, the
output of a predicate with an input type is checked against that type
before it is tagged.

---

## NUR439 — an error in a predicate's body is a silent "not a member" {#nur439}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (an error that is not reported)

**Rule:** an error a program raises is reported: `10 div 0` is
`arith_error`, and a function that raises fails its caller.

**Divergence:** `RunPredicate` returns the body's error, and its callers
drop it. `PredicateUnifier.Match` answers `err == nil && matched`;
`unifyMembership` turns an error into a unification failure, whose
reason no asker reads. Only the typed `def` reports it
(`defFnPredicateBind`). So a predicate that cannot run refuses every
value it is asked about, and the program goes on:

```
def P fnpred n:Integer [10 div n] ; 5 is P                                  → true
def P fnpred n:Integer [10 div n] ; 0 is P                                  → false
def P fnpred n:Integer [10 div n] ; 0 unify P                               → unify-fail
def P fnpred n:Integer [10 div n] ; def f fn [[n:P][Any]["took it"]] ; f 0  → signature_error: no signature matches
def P fnpred n:Integer [10 div n] ; def x:P 0 ; x                           → error: predicate type P: arith_error: division by zero
def P fnpred n:Integer [raise "boom"] ; 5 is P                              → false
def P fnpred n:Integer [n n] ; 5 is P                                       → false
def P fnpred n:Integer [n n] ; def x:P 5 ; x     → error: RunPredicate: predicate must return exactly one value, got 2
def P fnpred n:Integer [] ; 5 is P                                          → false
```

The last three: a body that leaves two values, or none, is an error of
the run — a plain one, with no taxonomy code — and is read the same way.

(A name the body misspells is caught before the run by the check pass;
what reaches this is an error only the run can find.)

`core/spec/divergent.tsv` pins it through the `fnpredq` fixture over a
body that raises, and the Lean specification states it (`Engine.lean`
`oracleAt`; `Theorems/Predicate.lean` `nur439_an_error_in_the_body_is_a_silent_no`).

**Proposed verdict:** resolve by fix — a predicate body's error is the
asker's error, as it is the typed `def`'s; and a result that is not
exactly one value is a taxonomy error raised where the predicate is
declared or first run.

---

## NUR440 — a predicate inside a union or a typed container is not asked at a parameter or a return {#nur440}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · one form silent (a member refused), one loud

**Rule:** the one NUR411 and NUR425 state — a declared parameter type
selects and a declared return is checked — and core/go/CLAUDE.md: `is`
and dispatch "consult one structural rule".

**Divergence:** inside a type shape a predicate type's name is its
CONTENT, the function. A unification begun with the registry
(`UnifyR`) resolves that function back to its type in `unifyInner`'s
pre-pass (`resolvePredicateRef`, the reverse lookup) and runs the
predicate. A parameter's and a return's question is `Match`, which runs
its walk with no registry (`DisjunctUnifier.Match` → `matchR(v, t,
nil)`; `patternsOk` calls `Unify`, not `UnifyR`): the pre-pass is
skipped, the function is compared as a function, and no value is one.

```
def Pos fnpred n:Integer [n gt 0] ; def U (Pos tor String) ; 5 is U                         → true
def Pos fnpred n:Integer [n gt 0] ; def U (Pos tor String) ; def x:U 5 ; x                  → 5
def Pos fnpred n:Integer [n gt 0] ; def U (Pos tor String) ; def f fn [[n:U][Any][n]] ; f 5 → signature_error
def Pos fnpred n:Integer [n gt 0] ; def U (Pos tor String) ; def f fn [[n:Any][U][n]] ; f 5 → type_error: expected U, got Integer
def Pos fnpred n:Integer [n gt 0] ; def Ps [:Pos] ; [1 2] is Ps                             → true
def Pos fnpred n:Integer [n gt 0] ; def Ps [:Pos] ; def f fn [[xs:Ps][Any][xs]] ; f [1 2]   → no signature matches
def Pos fnpred n:Integer [n gt 0] ; def f fn [[xs:[:Pos]][Any][xs]] ; f [1 2]               → no signature matches
def Pos fnpred n:Integer [n gt 0] ; def f fn [[n:(Pos tor String)][Any][n]] ; f 5           → signature_error
def Pos fnpred n:Integer [n gt 0] ; def f fn [[n:Any][(Pos tor String)][n]] ; f 5           → type_error: expected String tor fn (Integer), got Integer
def Pos fnpred n:Integer [n gt 0] ; def f fn [[n:Pos][Any][n]] ; f 5                        → 5       (the type itself is asked)
def Big (Integer gt 10) ; def U (Big tor String) ; def f fn [[n:U][Any][n]] ; f 15          → 15      (a refinement is asked)
def Big (Integer gt 10) ; def f fn [[xs:[:Big]][Any][xs]] ; f [15]                          → [15]
```

`core/spec/divergent.tsv` pins it through the `fnpredq` fixture, and the
Lean specification states it (`Unify.lean` `memberMatchO`, which asks
unarmed; `Theorems/Predicate.lean`
`nur440_a_predicate_inside_a_shape_is_not_asked_at_a_slot`).

**Proposed verdict:** resolve by fix — a predicate's function is
resolved to its type wherever it is met as a constraint: `Match` threads
the registry its type already holds, as `PredicateUnifier` itself does,
so a slot and `is` ask one question.

---

## NUR441 — the name of a predicate type is taken for a function's {#nur441}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (a `type_error` at the declaration)

**Rule:** a type name may be redefined; the new definition stacks on the
old and `undef` shows the old one again (REFERENCE.md, the type words;
`def Big (Integer gt 10) ; def Big (Integer gt 20)` binds the second).

**Divergence:** the installer refuses a name the dispatch lookup answers
for (`core/go/core_type.go` `validateTypeName`: `r.Lookup(name) != nil`
→ "name clash — already a registered function"). `Lookup` gathers every
function a name's bindings hold by their BODY (`registry.go`
`lookupUncached`), and a predicate type's binding holds the predicate's
function as its body. So a predicate type's own name reads as a
function's, and the type cannot be defined again:

```
def Pos fnpred n:Integer [n gt 0] ; def Pos fnpred n:Integer [n gt 5] ; 3 is Pos   → type_error: type Pos: name clash — already a registered function
def Pos fnpred n:Integer [n gt 0] ; def Pos (Integer gt 5) ; 3 is Pos              → type_error: (the same)
def Big (Integer gt 10) ; def Big (Integer gt 20) ; 15 is Big                      → false     (redefined)
def U (Integer tor String) ; def U Integer ; "a" is U                              → false     (redefined)
```

(`undef Pos` does not help: NUR418.) The same lookup is why the plan
walk stops at a predicate type's name as at a function word — which the
shipped notation does not show, because a group written after the name
reaches the matcher as one paren expression and is claimed; the corpus
pins it with the group's markers written out.

`core/spec/divergent.tsv` pins both through the `fnpredq` fixture, and
the Lean specification states them (`Match.lean` `Defs.looksUpAsFn`;
`TypeInstall.lean` `validateName`; `Theorems/Predicate.lean`
`nur441_the_name_of_a_predicate_type_is_taken_for_a_functions`).

**Proposed verdict:** resolve by fix — `Lookup` skips a TYPE binding
(`DefEntry` knows which it is), so a predicate type's name is a type's
everywhere.

---

## NUR442 — a type directly under `Function` cannot be bound to a name {#nur442}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a `def` that binds nothing; a caller's variable unbound)

**Rule:** `def x v` binds `x` to `v`, whatever `v` is: a type is a value
(`def x Integer ; x` is `Integer`, `def T (refine Integer) ; def x T ; x`
is `T`). And a call binds its parameters and unbinds them — nothing of
the caller's.

**Divergence:** the definition install tells a function from a plain
value by the value's PARENT (`core/go/core_helpers.go` `InstallDef`: `if
body.Parent().Equal(TFunction)`), and for a Function-family body with no
function payload it returns without binding — the comment says for "a
CARRIER under analysis". A bare type LITERAL is its own node, and its
Parent is the node above it: a type minted directly under `Function` —
`refine Function`, a predicate type with no one input type — passes the
test, has no payload, and is not bound. (The same reading of a type
literal's parent as NUR436.)

```
def T (refine Function) ; T                                 → T
def T (refine Function) ; def x T ; x                       → undefined word: x
def T (refine Function) ; def x 1 ; def x T ; x             → 1          (the older binding still shows)
def T (refine Function) ; def x [T] ; x                     → [T]        (inside a list it is bound)
def T (refine Integer) ; def x T ; x                        → T
def T (refine Function) ; def U (refine T) ; def x U ; x    → U          (one step further down: bound)
def Five fnpred n:Any [if (n eq 5) [n] [None]] ; def x Five ; x   → undefined word: x
def Pos fnpred n:Integer [n gt 0] ; def x Pos ; x           → Pos        (minted under Integer)
```

A call's frame binds its parameters through the same install, and
unbinds them by name when it closes. So a parameter handed such a type
is unbound in the body — the body reads the CALLER's variable of that
name, if there is one — and the close then unbinds that:

```
def T (refine Function) ; def f fn [[n:Any][Any][n]] ; f T                      → undefined word: n
def T (refine Function) ; def n 1 ; def f fn [[n:Any][Any][n]] ; f T            → 1
def T (refine Function) ; def n 1 ; def f fn [[n:Any][Any]["in"]] ; f T ; n     → undefined word: n
```

Found by the specification's differential fuzzer. `core/spec/divergent.tsv`
pins it through `refineq` and the `fn` fixture, and the Lean
specification states it (`Builtin.lean` `Value.bindsNothing`;
`FnSpec.lean` `install`; `Engine.lean` `execMatch`;
`Theorems/Predicate.lean` `nur442_a_type_under_function_is_not_bound`).

**Proposed verdict:** resolve by fix — `InstallDef` tells a function by
its PAYLOAD (`FnDefOf(body.Data())`), and keeps the no-install arm for a
carrier (`body.Carrier()`); a bare type binds as the value it is.

---

## NUR443 — an atom that names a type is the type only for a predicate type {#nur443}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (one kind of type answers to a quoted name, the others do not)

**Rule:** an atom is a value: it unifies with itself and with `Atom`. A
NAME is resolved to a type where it is written as a word — unification
resolves the words inside both operands first (`resolveWordsDeep`) —
and a quoted name is not a word.

**Divergence:** `unifyInner`'s pre-pass asks `resolvePredicateRef` of
each operand, and that function accepts "Atom naming a predicate-typed
def (`Pos` after quote/resolve)" beside the type and its function
(`core/go/unify.go`). No other kind of type has such an arm. So an atom
that happens to name a predicate type is that type, and an atom that
names a refinement, a union, a newtype is an atom:

```
def Pos fnpred n:Integer [n gt 0] ; (quote Pos) unify 5       → 5
def Pos fnpred n:Integer [n gt 0] ; 5 is (quote Pos)          → true
def Pos fnpred n:Integer [n gt 0] ; [(quote Pos)] unify [5]   → [5]
def Pos fnpred n:Integer [n gt 0] ; [(quote Pos)] unify [0]   → unify-fail
def Pos (Integer gt 0) ; (quote Pos) unify 5                  → unify-fail
def Pos (Integer gt 0) ; 5 is (quote Pos)                     → false
def Pos (Integer tor String) ; [(quote Pos)] unify [5]        → unify-fail
def Pos (Integer gt 0) ; (quote [Pos]) unify [5]              → [5]        (a WORD inside the list is resolved, for every kind)
```

An atom also arises without a quote: a shape resolved before the type
was declared keeps the name as an atom, and later means the type — if
the type turns out to be a predicate.

Found in review of the specification's model (PR #585), which had no
atom arm. `core/spec/divergent.tsv` pins it through the `fnpredq`
fixture, and the Lean specification states it (`Unify.lean` `predRef`;
`Engine.lean` `Defs.predicateNode?`; `Theorems/Predicate.lean`
`nur443_an_atom_names_only_a_predicate_type`).

**Proposed verdict:** resolve by fix — drop the atom arm: a name is
resolved where it is a word, for every kind of type alike. (Or, if a
quoted name is meant to denote its type, say so for every kind.)

---

## NUR444 — a function shape prints as the kernel's raw dump {#nur444}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (unreadable output)

**Rule:** ADR-015: canon always round-trips — the canonical form of a
value is source the parser reads back as that value. `fnsig Integer
String` is the source of a function shape.

**Divergence:** `canon` has no arm for a `FunctionSignature` payload and
falls to the engine's value print, which has none either and prints the
Go struct (`core/go/value.go`, the default arm: `fmt.Sprintf("%v(%v)",
v.Parent(), v.Data())`) — each signature's parameters and returns, and
of a parameter its name, type, pattern (`<nil>` where it has none, and
the engine's print of the pattern where it has), optional flag and `/q`
flag:

```
fnsig Integer Integer            → FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})
fnsig [[Integer] [String]]       → FunctionSignature({[{[{ Integer <nil> false false}] [String]}]})
canon (fnsig Integer Integer)    → FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})
[(fnsig Integer Integer)]        → [FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})]
fnsig [[5] [Integer]]            → FunctionSignature({[{[{ Integer 5 false false}] [Integer]}]})
fnsig [[{a:Integer}] [Integer]]  → FunctionSignature({[{[{ Map {a:Integer} false false}] [Integer]}]})
def S fnsig Integer Integer ; [:S]   → [:FunctionSignature({[{[{ Integer <nil> false false}] [Integer]}]})]
def S fnsig Integer Integer ; S      → S
```

The same class as NUR416 (a splice marker's payload) and NUR428 (a value
under a newtype above its family).

`core/spec/divergent.tsv` pins it through the `fnsig` fixture, and the
Lean specification states it (`Canon.lean` `shapeSigs`;
`Theorems/FnShape.lean` `nur444_a_function_shape_prints_as_a_dump`).

**Proposed verdict:** resolve by fix — a canon arm (and a value-print
arm) that writes `fnsig [[in…] [out…] …]`, the spelling the word reads.

---

## NUR445 — a function shape's meets with a type are not the lattice's {#nur445}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a meet that is no meet; a meet refused)

**Rule:** a type unifies with itself, and with a type above it: `Integer
unify Integer` is `Integer`, `Integer unify Number` is `Integer`. A
function shape is a type whose members are functions — it sits under
`Function`'s meaning, and under `Any`.

**Divergence:** two arms, both for an operand that is no concrete
function.

*An unnamed shape* reaches `unifyFnUndefShape` (`core/go/unify_fnsig.go`),
which requires "a function value on the other side": another shape — the
same one — and every type but `Any` (whose fold comes first) fail.

*A named shape* reaches `FnUndefUnifier.Unify`
(`core/go/unify_fnundef_named.go`), whose arm for a candidate that is not
concrete was written as "a sound over-approximation" for an abstract
value that could still be a function: it admits the candidate — and
returns the CANDIDATE — where `candidate.Parent()` is `Function` or under
it, is `Any`, or is `FunctionSignature`. A bare type's parent is the node
above it (NUR436, NUR442), so the arm admits exactly the types directly
under the top, the other named shapes, and the types minted under
`Function`:

```
(fnsig Integer Integer) unify (fnsig Integer Integer)             → unify-fail
(fnsig Integer Integer) unify Function                            → unify-fail
(fnsig Integer Integer) unify Any                                 → the shape
def S fnsig Integer Integer ; S unify S                           → S
def S fnsig Integer Integer ; S unify Any                         → unify-fail
def S fnsig Integer Integer ; S unify Function                    → unify-fail
def S fnsig Integer Integer ; S unify Type                        → Type
def S fnsig Integer Integer ; S unify Scalar                      → Scalar
def S fnsig Integer Integer ; S unify Word                        → Word
def S fnsig Integer Integer ; def T fnsig String String ; S unify T   → S
def S fnsig Integer Integer ; def T fnsig String String ; T unify S   → T
```

`core/spec/divergent.tsv` pins both through the `fnsig` fixture, and the
Lean specification states them (`Unify.lean` `shapeAgainstType`, and the
shape fold of `unifyRest`; `Theorems/FnShape.lean`
`nur445_a_shapes_meets_with_a_type_are_not_the_lattices`).

**Proposed verdict:** resolve by fix — a shape against a type is settled
by the lattice (`unifySameOrSubtype`, as every other named type's rule
does it); two shapes meet where one's signatures satisfy the other's, and
a shape with itself is itself.

---

## NUR446 — `def name shape` binds nothing and removes a definition {#nur446}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a `def` that unbinds)

**Rule:** `def x v` binds `x` to `v`. A function shape is a value like
any type: REFERENCE.md binds one under a capitalised name (`def IntToStr
fnsig Integer String`) and stores one in a map (`{area: (fnsig [[Self]
[Float]])}`).

**Divergence:** the definition install has an arm from the time `fn`
with pairs meant "these signatures, to be removed" (`core/go/core_helpers.go`
`InstallDef`: "FnUndefInfo body (from fn word in pair mode): remove
targeted signatures"). A body whose parent is `FunctionSignature` is
handed to `UninstallFnSigs`, which takes off — for each entry of the
shape — the most recent DEFINITION of the name that has a signature of
exactly those types. The whole definition goes, with every signature it
was written with; and the name is not bound to the shape:

```
def f fn [[n:Integer][Integer][n] [s:String][String][s]] ; def f (fnsig Integer Integer) ; f "a"   → undefined word: f
def f fn [[n:Integer][Integer][n]] ; def f fn [[s:String][String][s]] ; def f (fnsig Integer Integer) ; f "a"   → a
def f fn [[n:Integer][Integer][n]] ; def f fn [[s:String][String][s]] ; def f (fnsig Integer Integer) ; f 5     → no signature matches
def f fn [[n:Integer][Integer][n] [s:String][String][s]] ; def f (fnsig Number Integer) ; f 5      → 5     (no exact match: nothing happens)
def x 1 ; def x (fnsig Integer Integer) ; x                                                         → 1     (nothing bound)
def S fnsig Integer Integer ; def x 1 ; def x S ; x                                                 → 1     (a named shape: nothing at all)
```

The last line is the same test read off a bare type's parent as NUR442:
a named shape's node sits under `FunctionSignature`, has no signatures
to remove, and is not bound.

A PARAMETER is bound through the same install. A function handed a shape
does not have it under the parameter's name: the body reads the caller's
variable of that name, where the caller's name holds a function of
exactly the shape's types the hand-over removes it, and at the call's
close one definition of the CALLER's name is taken off — the pop that
answers a bind that was never made:

```
def n 1 ; def tf fn [[n:Any] [Any] [n]] ; tf (fnsig Integer Integer)               → 1
def tf fn [[n:Any] [Any] [n]] ; tf (fnsig Integer Integer)                         → undefined word: n
def n 9 ; def n 8 ; def tf fn [[n:Any] [Any] ["in"]] ; tf (fnsig Integer Integer) ; n   → in 9
def n 9 ; def tf fn [[n:Any] [Any] ["in"]] ; tf (fnsig Integer Integer) ; n        → in, then undefined word: n
```

`core/spec/divergent.tsv` pins it through `def` over the `fnsig`
fixture, and the Lean specification states it (`FnSpec.lean` `install`,
`removeMatching`; `Engine.lean` `execMatch`, the parameter bind;
`Builtin.lean` `Value.bindsNothing`;
`Theorems/FnShape.lean` `nur446_def_over_a_shape_removes_a_definition`).

**Proposed verdict:** resolve by fix — `def x shape` binds the shape, as
it binds any type; removing a signature is `undef`'s to ask for, by a
spelling that says so.

---

## NUR447 — a function shape's rule does not read a function's own pattern {#nur447}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a member that is none)

**Rule:** a function satisfies a shape by structural function subtyping,
and INPUTS ARE CONTRAVARIANT: everything the shape may hand the function,
the function takes (`core/go/fnsig.go`, `fnSigSatisfiesSpecR`: "spec_input
must be a subtype of sig_input"; and of patterns, "the candidate's pattern
must accept everything the spec admits"). A parameter's pattern narrows
what the function takes: `fn [[5] [Integer] […]]` takes `5` and no other
Integer.

**Divergence:** the rule compares the parameters' TYPES, and reads a
pattern only where the SHAPE's parameter has one. Where the shape's has
none, the function's pattern is not looked at — so a function that takes
one value passes for a function that takes the whole type. And where both
have one, the two are put to `unifyWithin` and need only unify — MEET —
where the comment asks for inclusion:

```
(fn [[5] [Integer] [1]]) unify (fnsig Integer Integer)                → the function   (takes only 5)
(fn [["a"] [Integer] [1]]) unify (fnsig String Integer)               → the function   (takes only "a")
(fn [[{a:Integer}] [Integer] [1]]) unify (fnsig [[Map] [Integer]])    → the function   (takes only maps of that shape)
(fn [[{:Integer}] [Integer] [1]]) unify (fnsig [[{:Number}] [Integer]])   → the function   (the shape hands it maps of any Number)
(fn [[6] [Integer] [1]]) unify (fnsig [[5] [Integer]])                → unify-fail     (the patterns do not meet)
(fn [[n:Integer] [Integer] [n]]) unify (fnsig [[5] [Integer]])        → the function   (sound: it takes every Integer)
```

The consequence at a slot: a parameter declared as the shape admits the
function, and the body's call of it — with an argument the shape says it
takes — finds no signature:

```
def I2I fnsig [[Integer] [Integer]] ; def h fn [[g:I2I] [Any] [g 7]] ; h (fn [[5] [Integer] [1]])   → no signature matches (in the body)
```

`core/spec/divergent.tsv` pins it through the `fnsig` and `fn`
fixtures, and the Lean specification states it (`Unify.lean`
`sigSatisfiesWith`; `Theorems/FnShape.lean`
`nur447_the_shape_rule_does_not_read_a_functions_own_pattern`).

**Proposed verdict:** resolve by fix — a function's parameter that
carries a pattern satisfies a shape's parameter only where the shape's
carries one the function's includes (for the literal and the typed
container, the shape's pattern unifies with the function's AND the
result is the shape's own).

---

## NUR448 — a value tagged with a predicate type is put to its predicate again {#nur448}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a value changes when it is asked its type)

**Rule:** a member of a type is a member of every type above it, and
its meet with one is the value: `5 unify Integer` is `5`, and a value
typed with a newtype of Integer unified with Integer is that value. A
predicate's output is tagged with the predicate type by the typed bind
— it IS a member, by construction — and a predicate type sits under its
input type.

**Divergence:** unification asks the rule of the MORE SPECIFIC of the
two types (`core/go/unify_lca.go` `dispatchUnifier`: "start from the
more specific of the two denoted types … the constraint validates").
For a tagged value against a type above it, the more specific type is
the VALUE's own — the predicate type — and its rule
(`PredicateUnifier.Unify`, by `unifyMembership`) sees one concrete
operand and one abstract and treats the pair as the membership question:
it runs the predicate over the value. But the type being asked about is
the other one, and the value is already the predicate's output. So the
output is put through the predicate once more:

```
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; x                          → 1
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; x unify Integer            → 2
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; x unify Number             → 2
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; x unify (Integer tor String)   → 2
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; [x] unify [:Integer]       → [2]
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; def y:Integer x ; y        → 2
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; x is Integer               → false
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; undef Inc ; x unify Integer    → 2      (the node carries the rule)
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; x unify Any                → 1      (Any folds first)
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; x unify 1                  → 1      (value against value)
```

And where the predicate does not accept its own output, the value has no
meet with the type it sits under:

```
def Flip fnpred n:Integer [if (n gt 0) [0 sub n] [none]] ; def x:Flip 5 ; x               → -5
def Flip fnpred n:Integer [if (n gt 0) [0 sub n] [none]] ; def x:Flip 5 ; x unify Integer → unify-fail
```

And where the other operand is a BOUNDED SCALAR over a type above the
predicate's, the same rule sees two concrete operands — a bounded scalar
is a value node — calls the pair "value against value", and settles it by
the lattice. The tagged value is the answer; the bounds are never read:

```
1 unify (Integer gt 5)                                                            → unify-fail
def Pos refine Integer ; def x:Pos 1 ; x unify (Integer gt 5)                     → unify-fail
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; x unify (Integer gt 5)         → 1          (x is 1)
def Inc fnpred n:Integer [n add 1] ; def x:Inc 0 ; def Big (Integer gt 5) ; x unify Big   → unify-fail   (a named one asks first)
```

A parameter and a return ask by the lattice and run nothing (NUR438), so
`def f fn [[n:Integer][Any][n]] ; f x` is `1`.

`core/spec/divergent.tsv` pins it through the `fnpredq` and `tagq`
fixtures, and the Lean specification states it (`Unify.lean` `retested`,
`Oracle.typeAt`; `Match.lean` `Defs.predicateAt?`, `registerPredicate`;
`Theorems/Predicate.lean`
`nur448_a_tagged_value_is_put_to_its_predicate_again`).

**Proposed verdict:** resolve by fix — `unifyMembership` asks the
membership question only of a candidate that is not already of the type
whose rule is running: a value tagged with the predicate type, against a
type above it, is settled by the lattice, as a newtype's value is.

---

## NUR449 — two type bodies are equal when the engine prints them alike {#nur449}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (two different types compare equal)

**Rule:** equality is decided by what a value IS. Two functions are
equal only as the same function (`(fn [[n:Integer][Integer][1]]) eq (fn
[[n:Integer][Integer][2]])` is `false`), and a union is equal to another
exactly when their alternatives are.

**Divergence:** for two type bodies — unions, typed containers — `ExactEqual`
and `deq` reach `valuesEqualDefault` (`core/go/equal.go`), whose last arm
is `fmt.Sprintf("%v", a.Data()) == fmt.Sprintf("%v", b.Data())`: the Go
print of the two payloads. A union's payload prints its alternatives by
the engine's value print, and that print summarises a function as its
name and parameter types — `fn (Integer)`. So two unions holding
DIFFERENT functions of one name and the same parameter types are equal:

```
(fn [[n:Integer][Integer][1]]) eq (fn [[n:Integer][Integer][2]])                            → false
((fn [[n:Integer][Integer][1]]) tor 5) eq ((fn [[n:Integer][Integer][2]]) tor 5)            → true
((fn [[n:Integer][Integer][1]]) tor 5) deq ((fn [[n:Integer][Integer][2]]) tor 5)           → true
((fn [[n:Integer][Integer][1]]) tor 5) eq ((fn [[n:String][Integer][2]]) tor 5)             → false   (the print differs)
def f fn [[n:Integer][Integer][1]] ; def g fn [[n:Integer][Integer][2]] ; (f/v tor 5) eq (g/v tor 5)   → false   (the names differ)
```

The engine uses the same test to decide whether resolving a stored union
CHANGED it (`core/go/engine.go`, the inert-shape arm of the step:
`ExactEqual(rv, *slot)`). A union of two such functions that is out of
canonical order — or that repeats one — is resolved to the ordered,
reduced union, found "equal" to what was there, and left as it was. The
shipped `tor` builds its union already reduced, so this half shows only
where a union is built raw; the corpus notation's `d( … )` does that:

```
d( fn( b Integer Integer [ 2 ] ) fn( a Integer Integer [ 1 ] ) )        → the b function tor the a function   (as written)
d( fn( s String String [ s ] ) fn( n Integer Integer [ n ] ) )          → the n function tor the s function   (ordered: the prints differ)
meetq d( fn( b … [ 2 ] ) fn( a … [ 1 ] ) ) Any                          → the a function tor the b function   (a meet builds it anew)
```

`core/spec/divergent.tsv` pins the step's half (core/ts orders the
union), and the Lean specification states it (`Engine.lean` `keepIfSame`,
`resolveInert`; `Theorems/FnShape.lean`
`nur449_a_union_of_functions_that_print_alike_is_left_as_written`). The
equality family itself is not specified yet.

**Proposed verdict:** resolve by fix — `valuesEqualDefault` compares two
unions alternative by alternative with `ValuesEqual`, and two typed
containers child by child, instead of by the print of the payload; the
`%v` arm stays for payloads the kernel does not know.

---

## NUR450 — `make` reads a type handed as its source by the node above it {#nur450}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud for some types, silent for others

**Rule:** `make T v` hands back `v` where `v` is already of the type
`T`, and converts it otherwise. A type literal is its own lattice node:
`Integer` is `Integer`.

**Divergence:** the test is `srcVal.Parent().ConformsTo(targetType)`
(`core/go/core_make.go`, `MakeHandler`), and a bare type literal's
`Parent()` is the node ABOVE it — the same reading as NUR436, NUR442 and
NUR445. So a type handed as the source is "of" its parent's type, and is
otherwise converted by its NAME:

```
make Integer Integer     → type_error: make: cannot convert "Integer" to number
make String String       → "String"        (the type's name, as a string)
make Number Integer      → Integer         (Integer's parent is Number: "already a Number")
make Scalar Integer      → Integer
```

`core/spec/divergent.tsv` pins it through the `makeq` fixture, and the
Lean specification states it (`Make.lean` `sourceType`;
`Theorems/Record.lean` `nur450_make_reads_a_type_by_the_node_above_it`).

**Proposed verdict:** resolve by fix — a source that is a bare type is
read by its own node (`ValueType`, as `compareValuesClassified` reads
it): a type is handed back for a target it is or is under, and refused
for any other.

---

## NUR451 — a record's newtype field leaves a plain value untagged {#nur451}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a field that is no member of its type)

**Rule:** a value made to a type is a value of that type: `make Pos 5`,
for `def Pos refine Integer`, is `5` tagged `Pos`, and `(make Pos 5) is
Pos` is `true`. A record instance's field holds a value of the field's
type.

**Divergence:** a field's value is made by `MakeFieldValueR`
(`core/go/core_make.go`), which sends a bare-type field through the
type's own rule only where `HasConstraintUnify` says it has one — and a
bare newtype is not on that list. So a newtype field falls to the
builtin path: a value not already of the newtype is CONVERTED
(`MakeConvert`, which for a type under Integer parses the value's text)
and the result is a plain Integer, never tagged:

```
def Pos refine Integer ; make Pos 5 ; (make Pos 5) is Pos                    → 5, true
def Pos refine Integer ; def R refine Record [{a:Pos}] ; make R {a:5}        → {a:5}
def Pos refine Integer ; def R refine Record [{a:Pos}] ; (make R {a:5}).a is Pos   → false
```

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Make.lean` `fieldValue`; `Theorems/Record.lean`
`nur451_a_newtype_field_leaves_a_plain_value_untagged`).

**Proposed verdict:** resolve by fix — a newtype field is made as `make
Pos v` makes it: converted to the newtype's base and tagged.

---

## NUR452 — `make Integer` of a number text beyond 64 bits is the processor's answer {#nur452}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a wrong number)

**Rule:** a conversion that cannot be made is refused: `make Integer
"abc"` is a `type_error`.

**Divergence:** `MakeConvert` reads a number's text with
`strconv.ParseInt`, and where that fails with `strconv.ParseFloat`,
truncating the float with `int64(f)`. Go leaves the conversion of a float
outside the integer's range — an infinity and a NaN among them —
implementation-defined; on amd64 it is the minimum integer:

```
make Integer "99999999999999999999"   → -9223372036854775808
make Integer "9223372036854775808"    → -9223372036854775808
make Integer "inf"                    → -9223372036854775808
make Integer "nan"                    → -9223372036854775808
```

The answer is the processor's, and another architecture gives another.
The float fallback also reads forms an Integer's text does not have —
`"1e2"` is `100`, `"1_000"` is `1000` — and rounds before it truncates.

The Lean specification states the reading — `Number.lean` `F64.parseGo`
is `strconv.ParseFloat`, form for form, and `Make.lean` `parseNumber`
the fallback through it (`Theorems/Float.lean`
`an_integer_from_a_text_is_its_digits_or_a_floats_whole_part`) — and does
NOT state the conversion of a Float with no whole part within sixty-four
bits: `parseNumber` answers `unknown` for it, on every architecture.

**Proposed verdict:** resolve by fix — a text that is no 64-bit integer
is read as a float only where the float is finite and within the range;
anything else is the `type_error` a non-number gets.

---

## NUR453 — a record's number field refuses what every other scalar field converts {#nur453}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`type_error`)

**Rule:** one conversion rule: `make T v` converts `v` to `T`, and a
record's field of type `T` is made the same way (`make Integer "7"` is
`7`).

**Divergence:** `MakeFieldValueR` has a guard for one family: a field
whose type is under `Number` refuses a value whose type is not ("field
expects Integer but '7' is not a number"). A String, a Boolean and an
Atom field have no such guard, and convert anything:

```
make Integer "7"                                     → 7
def R refine Record [{a:Integer}] ; make R {a:"7"}   → type_error: field expects Integer but '7' is not a number
def R refine Record [{a:String}]  ; make R {a:7}     → {a:'7'}
def R refine Record [{a:Boolean}] ; make R {a:7}     → {a:true}
```

A CLASS's field takes a third path (`MakeClassFieldValue`), which
converts nothing at all: `def K class {a:String} ; make K {a:7}` is a
`type_error`, where the record's String field makes `'7'`.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Make.lean` `fieldValue`, `classFieldValue`; `Theorems/Record.lean`
`nur453_a_number_field_refuses_what_other_fields_convert`).

**Proposed verdict:** rule on it — either a field converts as `make`
does (drop the guard), or no field converts across families (extend the
guard to String, Boolean and Atom fields, and say so of `make` itself).

---

## NUR454 — a record type has no members but at a parameter and a return {#nur454}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (`is` answers false) and loud (a typed bind fails)

**Rule:** a type's members are decided by one question, asked the same
at every boundary — a parameter, a return, `is`, a typed bind, a
unification (`core/go/CLAUDE.md`, "Refine matching": "never reintroduce
a boundary that asks a different question"). `make R v` builds an
instance of `R`.

**Divergence:** a record type is two things. As a VALUE it is nominal:
`unifyMapFamily` has "Record only unifies with Record", and a record
instance is a plain map with no mark of its record — so nothing but
another record type unifies with it. As a DECLARATION it is structural:
`ResolveSigType` flattens it to `Map` with the fields as a pattern. The
boundaries that unify ask the first; a parameter and a return ask the
second — and not the same second: the parameter's pattern is open, the
return's is closed.

```
def R refine Record [{a:Integer} {b:String}]
(make R {a:5 b:"x"}) is R                              → false
R unify {a:5 b:"x"}                                    → unify-fail
[{a:5 b:"x"}] unify [:R]                               → unify-fail
def x:R {a:5 b:"x"}                                    → type_error: does not unify with declared type R
def f fn [[m:R][Any]["hit"]] ; f {a:5 b:"x"}           → hit
def f fn [[m:R][Any]["hit"]] ; f {a:5 b:"x" c:1}       → hit          (a parameter: extra fields pass)
def f fn [[m:Any][R][m]] ; f {a:5 b:"x"}               → {a:5 b:'x'}
def f fn [[m:Any][R][m]] ; f {a:5 b:"x" c:1}           → type_error   (a return: they do not)
```

A record field of a record type is the nominal reading too: `make S {r:
{a:5 b:"x"} …}` for a field `r:R` is a `type_error`.

`core/spec/divergent.tsv` pins the unifying boundaries and the return
through the `recq` and `makeq` fixtures (the parameter's reading is the
parser's own `{name: Type}` pair, which the corpus notation cannot
write), and the Lean specification states them (`Unify.lean`, the record
arm of `unifyRest`; `FnSpec.lean` `recordBound`; `Theorems/Record.lean`
`nur454_a_record_type_has_no_members_but_at_a_return`).

**Proposed verdict:** resolve by fix — one membership rule for a record
type (a map of exactly its fields, each of the field's type), consulted
by `is`, the typed bind, unification, the parameter and the return
alike.

---

## NUR455 — a predicate's verdict memo hands a repeated candidate back as itself {#nur455}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (wrong data)

**Rule:** a predicate's answer for a value is the answer of running it:
the same for the same value wherever it is asked, and for a normalising
predicate the OUTPUT (NUR438 says where the output is used). `[1 2]
unify [:Inc]`, for `def Inc fnpred n:Integer [n add 1]`, is `[2 3]`.

**Divergence:** `RunPredicate` memoises its verdicts so that a predicate
body runs once per dispatch (`core/go/registry.go`, NUR102's fix). The
memo records only WHETHER the candidate matched, and a hit answers
`return candidate, true` — the candidate, not the output the run
produced. So the second of two equal candidates asked in a row is handed
back un-normalised:

```
def Inc fnpred n:Integer [n add 1]
[5 5] unify [:Inc]                                  → [6 5]
{a:5 b:5} unify {:Inc}                              → {a:6 b:5}
def x:[:Inc] [5 5] ; x                              → [6 5]
def R refine Record [{a:Inc} {b:Inc}] ; make R {a:5 b:5}   → {a:6 b:5}
[5 6 5] unify [:Inc]                                → [6 7 6]     (the run over 6 dispatched `add`, which cleared the memo)
```

The key is the predicate and `Canon(candidate)` — the candidate's printed
form — so two different candidates that print alike share a verdict. A
value tagged with a predicate type prints as its payload: asked right
after its payload was, it takes the payload's verdict without a run. In
the corpus notation, where the argument's `tagq` asks about `'a'` and the
slot then asks about the tagged `'a'` before any dispatch commits:

```
typeq Pr ( fnpredq ( fn [q [q n:String ] [q Any ] [q unifyq n 'a' ] ] ) )
def tf ( fn [q [q n:Pr ] [q Any ] [q 'two' ] ] )
tf ( tagq Pr 'a' )                    → 'two'            (the memo: the payload's verdict)
def x ( tagq Pr 'a' ) ; tf x          → signature_error  (a run: the tagged value does not unify with 'a', NUR426)
```

The memo is cleared at a dispatch commit and at a statement's end, and a
predicate body that dispatches anything clears it as it runs: what is
left is the verdict of the question asked last.

The Lean specification states the rule and does NOT reproduce the memo:
on these programs it answers `[6 6]`, and `signature_error` for both of
the last two. No corpus row pins them (core/ts has no predicates, so
neither column would agree with the specification).

**Proposed verdict:** resolve by fix — the memo stores the run's OUTPUT
with its verdict and answers a hit with it, and its key is the
candidate's identity (type and value), not its print.

---

## NUR456 — an options field is a default wherever it is not a bare type {#nur456}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a constraint that constrains nothing)

**Rule:** an options field is either a TYPE — the caller must give a
value of it — or a VALUE, which is the default the caller may replace
(`core/go/value.go`, `OptionsTypeInfo`: "Concrete values serve as
defaults …; type literals require the caller to provide a value"). A
union, a bounded scalar and a typed container are types: `(1 tor 2)
unify 3` fails, `5 unify (Integer gt 10)` fails, `["x"] unify [:Integer]`
fails.

**Divergence:** the test for "a value" is `optVal.Data() != nil`
(`core/go/unify_options.go`, `unifyOptionsField`, `optionsDefault`), and
every type that is not a bare lattice node carries data. Such a field is
read as a DEFAULT: the map's value need only be of the default's base
type (`optionsBaseType`), and where the map leaves the field out it gets
the type itself as its value. A union is walked alternative by
alternative with the same test, so its literal alternatives are each a
default too:

```
(make Options {a:(1 tor 2)}) unify {a:3}           → {a:3}                (any Integer passes)
(make Options {a:(1 tor 2)}) unify {a:"x"}         → unify-fail
(make Options {a:(Integer gt 10)}) unify {a:5}     → {a:5}                (the bounds are not read)
(make Options {a:(Integer gt 10)}) unify {}        → {a:(Integer gt 10)}  (the field is the TYPE)
(make Options {a:[:Integer]}) unify {a:["x"]}      → {a:['x']}            (any list passes)
(make Options {a:[:Integer]}) unify {}             → {a:[:Integer]}
```

A CLASS's field has the same test for its default
(`makeClassInstance`: `constraint.Data() != nil`): left out, a field
that is a union or a typed container IS that type —

```
def K class {a:(Integer tor String)} ; make K {}    → Class/K{a:Integer tor String}
def K class {a:[:Integer]} ; make K {}              → Class/K{a:[:Integer]}
```

— though a value GIVEN for it is unified with the type, as it should be.

`core/spec/divergent.tsv` pins it through `makeq Options`, and the Lean
specification states it (`Unify.lean` `optionsField`, `optionsDefault`,
`optionsBase`; `Theorems/Record.lean`
`nur456_an_options_field_is_a_default_wherever_it_is_not_a_bare_type`).

**Proposed verdict:** resolve by fix — "a value" is a plain value
(`isPlainValue`, the test the disjunct rule already uses): a field that
is a type of any kind is unified with what the map gives, and has no
default; a union's alternatives are tried by unification.

---

## NUR457 — two equal instances of a class do not unify {#nur457}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a meet refused)

**Rule:** two values that are equal unify, and the meet is the value:
`{a:5} unify {a:5}` is `{a:5}`. Two instances of a class with the same
field values are equal — `deq` says so.

**Divergence:** two instances reach `unifySameOrSubtype`
(`core/go/unify.go`), which for two values of one type asks
`ValuesEqual`. A class instance's payload has no arm there, and the
default (`core/go/equal.go`, `valuesEqualDefault`) compares
`fmt.Sprintf("%v", a.Data())` — for a `ClassInstanceInfo`, the print of
two POINTERS (the class and the field map). So an instance unifies with
itself and with nothing else, whatever `deq` — which walks the fields —
says. The same test as NUR449, on another payload:

```
def C class {a:Integer b:"dflt"}
(make C {a:5}) deq (make C {a:5})      → true
(make C {a:5}) unify (make C {a:5})    → unify-fail
def x (make C {a:5}) ; x unify x       → the instance
```

`core/spec/divergent.tsv` pins it through the `classq` and `makeq`
fixtures, and the Lean specification states it — an instance carries an
identity, and is equal to itself alone (`Value.lean` `obj`;
`Theorems/Class.lean` `nur457_two_equal_instances_do_not_unify`).

**Proposed verdict:** resolve by fix — `valuesEqualDefault` gains an arm
for a class instance that compares the class and the fields (the walk
`deq` already makes), or the kernel says an instance has identity and
`deq` agrees with it; one of the two.

---

## NUR458 — a class's newtype field holds the newtype, not the value {#nur458}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a value lost)

**Rule:** a field holds the value it was given, made to the field's
type. `core/go/CLAUDE.md` ("Typed-Def Reparent") names the hazard:
"NEVER mutate `Parent` on a Value that was returned by `Unify` when Unify
could have swapped to a type-literal side (`Unify(1, Foo-literal)` returns
`Foo-literal`, not `1`, when Foo is a strict subtype of Integer). The
refine-bare reparent originally got this wrong and stored the Foo type
literal as the binding instead of the integer body."

**Divergence:** `MakeClassFieldValue` (`core/go/core_make.go`) ends with
`unified, uerr := UnifyExplainR(constraint, val, r)` and returns
`unified`. For a field that is a bare newtype and a plain value of its
base, that is the swap: the unification's answer is the newtype's type
literal, and it is stored as the field:

```
def Pos refine Integer ; def K class {a:Pos}
make K {a:5}             → Class/K{a:Pos}
(make K {a:5}).a         → Pos
```

A record's field takes the other path and leaves the 5 untagged
(NUR451); a typed container undoes the swap (`reparentSwappedElem`).

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Make.lean` `classFieldValue`; `Theorems/Class.lean`
`nur458_a_newtype_field_holds_the_newtype`).

**Proposed verdict:** resolve by fix — a field's unification goes through
the typed-def reparent (`MintRetagged`, as `reparentSwappedElem` does for
a container's element): the value, tagged with the newtype.

---

## NUR459 — a class copied under another type name keeps the original's identity {#nur459}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a value bound under a type it is no member of)

**Rule:** the typed bind `def x:T v` binds `v` only where `v` is a member
of `T` — the one question `is`, a parameter and a return ask
(`core/go/CLAUDE.md`, "Refine matching": "they match by **one**
predicate … applied **symmetrically** at every boundary").

**Divergence:** a class installed under a type name from a class that
already exists — a bare `refine` of one (`def X refine C`), or a class
bound as a value (`def k (class {...}) ; def K k`) — is a SEPARATE class:
`InstallTypeBody` (`core/go/core_type.go`) mints a node of its own under
`Class`, beside the original and not under it, and `namedClassInfo`
copies the declaration's `ID` into it. The unifier asks the lattice, so
the two classes share no instance. The typed bind's class arm
(`DefTypedHandler`, `basic/go/native_definition.go`) asks the identity
instead — `oi.TypeRef.ID == info.ID` — and the copy has the original's:

```
def C class {a:Integer} ; def X refine C
(make C {a:1}) is X                    → false
def f fn [[n:X] [Any] ["hit"]]
f (make C {a:1})                       → signature_error
def x:X (make C {a:1}) ; x             → Class/C{a:1}
def y:C (make X {a:1}) ; y             → Class/X{a:1}
```

A bare `refine` of a scalar is a node UNDER its base; of a class it is a
sibling. That is the same reading (the installer sees the class the
prefab's parent is, and installs it anew), and the cause of the shared
identity.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Corespec/Fixture.lean` `tagq`; `Theorems/Class.lean`
`nur459_a_copied_class_has_the_originals_identity`).

**Proposed verdict:** resolve by fix — two halves. A class installed
from an existing class takes an identity of its own (`GenerateObjectTypeID`
in `InstallTypeBody`'s class arm where the declaration is already
installed), and the typed bind asks membership (`v.Is`) as every other
boundary does. Whether a bare `refine C` should then be a class UNDER
`C` — a subclass of no new fields, as `refine Integer` is a node under
`Integer` — is the maintainer's call.

---

## NUR460 — a class is renamed by whatever binds it, a parameter included {#nur460}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a printed name that is not the program's)

**Rule:** a binding names its HOLDER, never the value
(`core/go/CLAUDE.md`, "Occurrence state is the holder's": "A binding
names its holder. `def a (f/v)` gives the holder the name (`SetFnName`);
the fn payload keeps the name it was constructed under and is never
copied to carry another").

**Divergence:** `InstallDef` (`core/go/core_helpers.go`) has an arm for a
class: "ClassTypeInfo body: set the proper name in the type hierarchy".
It rebuilds the class under `Ideal/<name>` (or the parent class's name
and then `<name>`) for EVERY binding of a class value — a `def`, and a
function's parameter, which is installed the same way. So the name a
class prints under, and every instance made of it afterwards, is the
last binding it passed through:

```
def f fn [[n:Any] [Any] [n]]
f (class {a:1})                        → object<Ideal/n>{a:1}
def g fn [[n:Any] [Any] [make n {}]]
def K class {a:1}
g (refine K)                           → Ideal/n{a:1}
def k (class {a:1}) ; def j k
make k {} ; make j {}                  → Ideal/k{a:1} Ideal/j{a:1}
```

The last two are one class — an instance of either is a member of the
other — under two printed names. Three roots are in play for the one
kind: `Class/K` for a class a type name installed, `Ideal/k` for one a
plain name bound, `Ideal/Class/T_…` for one nothing bound.

The same arm RESERVES the name it gives, part by part (`RegisterPart`),
as a type's own name is reserved (NUR418) — so a plain binding, or a
call, closes a type name for the rest of the run:

```
def k (class {a:1}) ; undef k
def Zed/k 1                            → type_error
def f fn [[n:Any] [Any] [n]]
def x (f (class {a:1}))
def Zed/n 1                            → type_error
```

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Match.lean` `Value.boundAs`, `Defs.bindValue`; `Theorems/Class.lean`
`nur460_a_binding_renames_a_class`,
`nur460_a_class_binding_reserves_its_name`).

**Proposed verdict:** resolve by fix — a parameter binding does not
rename (the frame binds the argument as it is), and a `def` names a
class only where it has no name yet; the root a plain name gives is the
one a type name gives (`Class/…`); and a plain binding reserves no
type-name part.

---

## NUR461 — a table type's canonical form is the empty list {#nur461}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a type that prints, and is read, as an empty list)

**Rule:** a type prints as a type. A record type prints
`record{a:Integer b:String}` and an options type `options{…}`; neither is
mistaken for a value of the family its node sits at.

**Divergence:** a table type is built as a value AT `List`
(`NewTableType`, `core/go/value.go`: `NewValueRaw(TList,
TableTypeInfo{…})`). The engine's own print knows it (`table{a:Integer
b:String}` — what `make String` and an error message show), but the
canonical form — what `print` writes — and every reader that asks "is
this a list" take it for the list its node says it is, with no elements:

```
def Row (refine Record [{a:Integer} {b:String}])
print (refine Table Row)               → []
print [(refine Table Row)]             → [[]]
size (refine Table Row)                → 0
def T (refine Table Row)
make T (refine Table Row)              → []      (the empty table)
```

`MakeTableR` reads its source the same way: a table type handed as the
rows conforms to `List`, is "concrete", and yields no rows. And so does
`MakeRecordR`: to a record type a table type is a list of no values —
`make (refine Record [{}]) (refine Table Row)` is `{}`, and against a
record of one field the error is `make: expected 1 values, got 0` —
where the same table type under a name, a bare node, is refused as a
type (`record values must be a concrete list, got type literal`).

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Canon.lean` `canon`; `Make.lean` `table`; `Theorems/Table.lean`
`nur461_a_table_type_reads_as_the_empty_list`).

**Proposed verdict:** resolve by fix — the canon renders a table type as
the engine's print does (`table{…}`, as a record type is `record{…}`),
and the list readers (`AsList`, `size`, `MakeTableR`'s source test)
refuse a table type as they refuse a typed list's type.

---

## NUR462 — a table type has no members where its type is asked {#nur462}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud at the call, silent at `is`

**Rule:** the values `make T …` builds are the members of `T`, and every
boundary asks the one question (`core/go/CLAUDE.md`, "Refine matching":
"they match by **one** predicate … applied **symmetrically** at every
boundary").

**Divergence:** the list unifier makes a table type exclusive
(`unifyListFamily`, `core/go/unify_list.go`: "Table only unifies with
Table"), and `MakeTableR` returns a PLAIN list of plain maps
(`NewList(resultRows)`) — nothing marks it a table. So the value built
from a table type is no member of it at any boundary that unifies:

```
def Row (refine Record [{a:Integer} {b:String}])
def T (refine Table Row)
def t (make T [[1 'x']])               → [{a:1 b:'x'}]
T unify t                              → fails
def f fn [[r:T] [Any] ["hit"]]
f t                                    → signature_error
def g fn [[r:Any] [T] [r]]
g t                                    → type_error: expected T, got List
def x:T [{a:1 b:'x'}]                  → type_error
```

`is` asks the lattice instead, and reads the table type by the node
above it — `List` — so it is true of every list and of nothing else:

```
t is T                                 → true
[5] is T                               → true
"abc" is T                             → false
```

And the type itself is a List to a slot and no List to the unifier:
`(refine Table Row) is List` is `true`, a parameter `m:List` takes it,
and `List unify (refine Table Row)` fails.

This is NUR454 (a record type has no members but at a parameter and a
return) with the last two boundaries closed as well.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Unify.lean` `unifyRest`, the table arm; `Theorems/Table.lean`
`nur462_a_made_table_is_no_member_of_its_type`).

**Proposed verdict:** resolve by fix, with NUR454 — a table type against
a list is the membership question: every element a row of its record
(the typed-list rule over the record's shape), at the unifier, a
parameter, a return, the typed bind and `is` alike.

---

## NUR463 — record types that differ only in field order are equal, and do not unify {#nur463}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a union that loses an alternative)

**Rule:** field order is part of a record type. `refine Record` takes a
LIST of field pairs for that reason (`lang/go/native/native_type.go`:
"A record takes a LIST of field pairs — field order is part of a record
type's identity"), the unifier holds to it (`unifyRecordTypes`: the same
fields, in the same order), and `make` reads a list of values in the
record's own order.

**Divergence:** equality does not. `ValuesEqual` (`core/go/equal.go`)
compares two record types — and two options types, and two table types —
with `mapsEqual`, which is independent of insertion order:

```
def A (refine Record [{a:Integer} {b:String}])
def B (refine Record [{b:String} {a:Integer}])
(refine Record [{a:Integer} {b:String}]) eq (refine Record [{b:String} {a:Integer}])   → true
A unify B                              → fails
make A [1 'x']                         → {a:1 b:'x'}
make B [1 'x']                         → type_error ('x' for the Integer field)
```

A union drops an alternative equal to an earlier one
(`SimplifyDisjunctAlts`), so a union of the two is whichever was written
first — and then refuses what the other would have taken:

```
def TA (refine Table A) ; def TB (refine Table B)
TA tor TB                              → one table type, TA's
(TA tor TB) unify (refine Table B)     → fails
```

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Compare.lean` `valuesEqual`; `Theorems/Table.lean`
`nur463_field_order_is_nothing_to_equality`).

**Proposed verdict:** resolve by fix — the equality of a record, an
options and a table type compares their fields in order, as their
unification does. (Options types unify by NAME, in the left one's order,
so for them an order-blind equality is the consistent one: the fix is to
the record and the table.)

---

## NUR464 — a surface no program named prints as a Go dump with a heap address {#nur464}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (output that differs from run to run)

**Rule:** a value's print is a function of the value. A class no program
named prints `object<Ideal/Class/T_…>{fields}` (its identity is random,
but it is the class's own, and stable for the run's instances); a named
surface prints `surface<Surface/Shape>{area}`.

**Divergence:** the surface's print is its node's (`surfaceUnifier.Format`,
`core/go/surface.go`), and that Behavior is installed only when a
surface is INSTALLED under a type name. A surface met before that —
written in place, or bound under a plain name — has no Format, and the
kernel falls back to `fmt`'s rendering of the payload pointer:

```
print (surface {area: (fnsig [[Self] [Integer]])})
  → Surface(&{ 0xc000232d50 map[] Surface})
```

The fields of `SurfaceInfo` in order: the empty name, the address of the
`Required` map, the conformance set, the node. The address changes from
run to run, so does the text — and with it the canonical form, which a
union's ordering and a deduplication read (NUR449's class).

The Lean specification writes it `Surface(&{…})` (`Canon.lean`), and no
corpus row pins it.

**Proposed verdict:** resolve by fix — a surface prints its contract
whether or not it has been named: `surface<>{area}` for one that has no
name, from the payload, as `ClassTypeInfo`'s print is.

---

## NUR465 — a surface has no meet with `Any` {#nur465}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud where a bind is refused, silent otherwise

**Rule:** `Any` is the top: every type unifies with it, and the meet is
the type. And a type's membership is one question at every boundary
(`core/go/CLAUDE.md`, "Refine matching").

**Divergence:** a named surface's rule (`surfaceUnifier.Unify`,
`core/go/surface.go`) is consulted first whenever exactly one side is
the surface's node, and it asks one thing of the other side, whatever it
is: does its node — or a node above it — stand in the conformance set.
`Any` does not; neither does `None`, `Surface`, a union, or the
surface's own content:

```
def Shape surface {area: (fnsig [[Self] [Integer]])}
def C class {r:Integer} ; def area fn [[c:C] [Integer] [1]]
C exposes Shape
Shape unify Any                        → fails
Any unify Shape                        → fails
def y:Any Shape                        → type_error: value Shape does not unify with declared type Any
Shape unify Surface                    → fails
Shape unify (C tor Integer)            → fails   (C exposes Shape)
(Shape tor Integer) unify (make C {r:1})   → the instance
```

The same rule answers a TYPE where the membership test does not:

```
Shape unify C                          → C
C is Shape                             → false
def f fn [[s:Shape] [Any] ["hit"]]
f C                                    → signature_error
```

(`Match` hands a bare type to the lattice, where `C` is not under
`Shape`; `Unify` walks the conformance set for it.)

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Unify.lean` `unifyNamed`, `surfaceAgainst`; `Theorems/Surface.lean`
`nur465_a_surface_asks_only_its_conformance_set`).

**Proposed verdict:** resolve by fix — the surface's rule answers the
membership question only (one side the surface, the other a VALUE, or a
type whose conformance is asked); `Any`, `None`, a union and a
complement keep the rules every other named type has with them. Whether
a conforming TYPE is a member at a parameter is the maintainer's call:
the two boundaries should give one answer.

---

## NUR466 — a generic schema no program named prints as a Go dump {#nur466}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (an internal struct as output)

**Rule:** a value's print is the language's, not the implementation's. A
named schema prints `schema<Record/Pair>[A B]`.

**Divergence:** the schema's print is its node's (`schemaUnifier.Format`,
`core/go/generics.go`), installed only when a schema is INSTALLED under a
type name. One met before that — the answer of `gen [...] refine Record
[...]` written in place, or bound under a plain name — falls back to
`fmt`'s rendering of the payload pointer (NUR464's fault, in another
kind):

```
print (gen [T] refine Record [{a:T}])
  → Type(&{ [{T  false  false {1 13 T} T}] record{a:T} 0 Type})
```

The fields of `TypeSchemaInfo` in order: the empty name; each `GenParam`
— name, bound, has-bound, default, has-default, source position, node;
the body; the kind; the node. The source position makes the text depend
on where in the file the `gen` was written.

`core/spec/divergent.tsv` pins it as the corpus has it (no position),
and the Lean specification states it (`Canon.lean`).

**Proposed verdict:** resolve by fix, with NUR464 — a schema prints
`schema<>[T]` from its payload whether or not it has been named.

---

## NUR467 — every instantiation of a generic class is the same class to the unifier {#nur467}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a value bound under an annotation it does not satisfy)

**Rule:** `Box of [Integer]` and `Box of [String]` are different types: a
value of one is no value of the other (`is` and a parameter say so).

**Divergence:** `InstantiateSchema` (`core/go/generics_instantiate.go`)
builds a class instantiation by copying the schema body's
`ClassTypeInfo` and setting its node and name — `oi.Type = node;
oi.Name = displayName` — and leaves its `ID`, the class identity, as the
schema's own. Two classes of one identity are one class to the unifier
(`unifyObjectType`) and to the typed bind's class arm (NUR459's fault,
by another road):

```
def Box gen [T] class {value:T}
(Box of [Integer]) unify (Box of [String])        → true
def b:(Box of [String]) (make (Box of [Integer]) {value:1})
b                                                  → Box of [Integer]{value:1}
(make (Box of [Integer]) {value:1}) is (Box of [String])   → false
def f fn [[b:(Box of [String])] [Any] ["hit"]]
f (make (Box of [Integer]) {value:1})              → signature_error
```

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Generic.lean` `instantiate`; `Theorems/Generic.lean`
`nur467_instantiations_share_the_schemas_class`).

**Proposed verdict:** resolve by fix — an instantiation takes an identity
of its own (`GenerateObjectTypeID`), memoised with the instantiation as
its node already is; and, with NUR459, the typed bind asks membership.

---

## NUR468 — a type parameter inside a map shape is not substituted {#nur468}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a declared field type that is not enforced)

**Rule:** instantiating a schema puts each argument wherever its
parameter stands in the body. `G of [Integer]` for `[{a:[:T]}]` is
`record{a:[:Integer]}`, and a list of Strings is refused for it.

**Divergence:** `SubstituteTypeParams`
(`core/go/generics_instantiate.go`) rewrites a record's and a class's
fields, a typed container's child, a union's alternatives and a
complement — and enters nothing else. A plain MAP as a field's type — a
map shape — is handed back as it was written, and the parameter inside
it was never resolved to its placeholder to begin with (a map's member
is a bare word there). So the instantiation holds the name `T`, bound to
nothing, and the shape constrains nothing:

```
def G gen [T] refine Record [{a:{x:T}}]
make String (G of [Integer])           → record{a:{x:T}}
make (G of [Integer]) {a:{x:"s"}}      → {a:{x:'s'}}      (accepted)
def H refine Record [{a:{x:Integer}}]
make H {a:{x:"s"}}                     → type_error       (the shape written out is enforced)
```

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Generic.lean` `subst`; `Theorems/Generic.lean`
`nur468_a_parameter_inside_a_map_shape_stays`).

**Proposed verdict:** resolve by fix — substitution enters a map shape
(and a list written as a pattern), as it enters a typed container; a
parameter's name inside one resolves to its placeholder when the schema
is built.

---

## NUR469 — an instantiation is remembered by its arguments' text, and by a node unnamed schemas share {#nur469}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (an expression whose value depends on what ran before it)

**Rule:** `Schema of [args]` is a function of the schema and the
arguments. The memo exists so that the same instantiation is one type,
not so that two different ones are.

**Divergence:** `InstantiateSchema` (`core/go/generics_instantiate.go`)
keys its memo with `genMemoKey(IDOf(info.Type), canon)` — the schema's
NODE and the arguments' canonical TEXT (`canonTypeArg`) — and returns the
remembered body before it substitutes anything. Two ways two different
instantiations get one key:

**The text.** `canonTypeArg` reads a named type by its content, so a
singleton type and its value, a named union and the union written out,
print alike. They are not alike as a field: a bare type is REQUIRED, a
value is a DEFAULT.

```
def G gen [T] class {value:T}
def U 5
make (G of [5]) {}                     → G of [5]{value:5}
```
```
def G gen [T] class {value:T}
def U 5
def a (G of [U])
make (G of [5]) {}                     → error: missing field "value"
```

**The node.** A schema no program named — bound under a plain name —
has no node of its own: `NewTypeSchema(TType, info)` leaves `info.Type`
at `Type`, for every one of them. So all of them share one memo:

```
def s (gen [T] refine Record [{a:T}])
def t (gen [T] refine Record [{b:T}])
make String (t of [Integer])           → record{b:Integer}
```
```
def s (gen [T] refine Record [{a:T}])
def t (gen [T] refine Record [{b:T}])
def x (s of [Integer])
make String (t of [Integer])           → record{a:Integer}      (s's instantiation)
```

`core/spec/divergent.tsv` pins both, and the Lean specification states
them (`Generic.lean` `instantiate`; `Match.lean` `Defs.genMemo?`;
`Theorems/Generic.lean` `nur469_an_instantiation_is_remembered_by_text`).

**Proposed verdict:** resolve by fix — the memo is keyed by the
arguments' IDENTITY (a node's id; a value's canonical form with its
kind — type or value — in it), and a schema that has no node is not
memoised (or is given one when it is built).

---

## NUR470 — a type parameter's bound is satisfied by an argument that merely overlaps it {#nur470}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a type built outside its declared bound)

**Rule:** `T extends C` says every argument for `T` is WITHIN `C`: the
instantiation may rely on it. `InstantiateSchema`'s own comment says so —
"Is-membership of the ARG TYPE in the bound".

**Divergence:** the check is `UnifyExplainR(p.Bound, arg, r)`
(`core/go/generics_instantiate.go`), and a unification of two TYPES asks
whether they have a meet, not whether one contains the other. A type
ABOVE the bound unifies with it — the meet is the bound — so it passes,
and the instantiation is built with the wider type:

```
def Box gen [(T extends Integer)] class {value:T}
Box of [Integer]                       → object<Box of [Integer]>{value:Integer}
Box of [String]                        → error: type argument String … does not satisfy its bound Integer
Box of [Any]                           → object<Box of [Any]>{value:Any}
Box of [Number]                        → object<Box of [Number]>{value:Number}
Box of [Scalar]                        → object<Box of [Scalar]>{value:Scalar}
Box of [(Integer tor String)]          → object<Box of [Integer tor String]>{value:Integer tor String}
make (Box of [Any]) {value:"x"}        → Box of [Any]{value:'x'}
```

The last line is a `Box` declared over Integers, holding a String. A
type BESIDE the bound is still refused, and so is `None`.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Generic.lean` `fillArgs`; `Theorems/Generic.lean`
`nur470_a_bound_is_satisfied_by_overlap`).

**Proposed verdict:** resolve by fix — a TYPE argument is checked by
containment (the argument's node conforms to the bound's; for a compound
bound, the meet with the bound is the argument itself); a VALUE argument
keeps the membership test it has.

---

## NUR471 — a bound that names an earlier parameter is not that parameter's argument {#nur471}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a constraint that is never applied)

**Rule:** In `gen [T (U extends T)]` the bound of `U` is `T` — the type
`T` is instantiated with. A default that names an earlier parameter is
read exactly so: `(U default T)` is `T`'s argument
(`SubstituteTypeParams(r, p.Default, bindings, nil)`).

**Divergence:** the bound is not substituted. `InstantiateSchema` checks
`UnifyExplainR(p.Bound, arg, r)` with `p.Bound` as it was declared — the
PLACEHOLDER of `T` — and a placeholder admits what its own bound admits
(`unifyTypeParam`, `genParamUnifier.matchR`). So `U` is held to `T`'s
bound, and to nothing where `T` has none:

```
def S gen [T (U extends T)] refine Record [{a:T} {b:U}]
make String (S of [Integer String])    → record{a:Integer b:String}

def S2 gen [(T extends Integer) (U extends T)] refine Record [{a:T} {b:U}]
make String (S2 of [Integer Integer])  → record{a:Integer b:Integer}
S2 of [Integer String]                 → error: type argument String for parameter U does not satisfy its bound T
```

In the first, `String` is no subtype of the `Integer` that `T` is. In
the second `U` answers to `Integer` whatever `T` was given: with a
union-bounded `T`, `[Integer String]` passes — `U` may be the
alternative `T` is not.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Generic.lean` `fillArgs`; `Theorems/Generic.lean`
`nur471_a_bound_naming_a_parameter_is_not_its_argument`).

**Proposed verdict:** resolve by fix — the bound is substituted with the
bindings collected so far before it is checked, as a default is.

---

## NUR472 — a function called between `gen` and its constructor takes the pending type parameters {#nur472}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent in two of its three forms

**Rule:** `gen [...]` leaves its parameters pending for the constructor
that follows (`Registry.pendingGen`); only that constructor takes them,
and only the end of the PROGRAM reports a spec nothing took. The engine
says as much where it drains: "TOP-level engines only: sub-engine Runs
… legitimately execute while a spec is pending".

**Divergence:** `CallBoru` (`core/go/registry.go`) runs a function's body
on a pooled sub-engine it marks `IsTop = true` for the run. The end of
that run is therefore a top-level end: the orphan drain
(`core/go/engine.go`, `if e.IsTop { if spec := e.Registry.TakePendingGen() …`)
takes the pending spec, unbinds its placeholders and raises
`gen_without_constructor` — inside whatever was called through the
seam: a declared predicate's run (`RunPredicate`), a `=>` callback, a
module function. What the caller does with that error decides what is
seen:

```
def Even fnpred n:Integer [(n mod 2) eq 0]
def s (gen [T] refine Record [{a:Integer}])
print s                                → Type(&{ [{T …}] record{a:Integer} 0 Type})      (a schema)

def r (gen [T] (print (4 is Even)) refine Record [{a:Integer}])
print r                                → {}                                               (a plain record)

def r (gen [T] (4 is Even) refine Record [{a:T}])
                                       → error: undefined word: T

def b (gen [T] (def e:Even 4) refine Record [{a:Integer}])
                                       → error: def e: predicate type Even: gen_without_constructor: …
```

In the second the parameters are gone and nothing says so: the
constructor builds an ordinary record. In the third the placeholder's
name is unbound before the constructor reads it. Through the kernel's
unifier a predicate asked there answers "no" for the same reason —
`RunPredicate` returns the drain's error.

Nothing in an ordinary declaration runs between `gen` and its
constructor — the constructor's own arguments run with the spec set
aside (`SuspendPendingGen`) — so the window is narrow; but it is open.

The Lean specification does NOT follow the kernel here: a predicate
asked while parameters are pending answers as it does anywhere
(`spec/COVERAGE.md` lists it). No corpus row is written in the window
with a predicate in it.

**Proposed verdict:** resolve by fix — the drain belongs to the
outermost run only: `CallBoru`'s sub-engine keeps its top-level step
limit and flow rule and is not `IsTop` for the drain (a flag of its
own), or the drain moves to the entry points that own a program.

---

## NUR473 — two type parameters have a meet one way round and none the other {#nur473}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (an answer that depends on operand order)

**Rule:** A meet is symmetric. A placeholder with no bound "admits
anything (extends Any)" (`genParamUnifier`'s own comment).

**Divergence:** the placeholder's rule is the LAST of the unifier's
folds (`unifyFolds`, `core/go/unify.go`), and it is asked of whichever
side matches first — the LEFT one where both are placeholders — and of
that side only (`unifyTypeParam`: the other side is admitted, or the
unification fails). Two consequences:

```
def r (gen [(T extends Integer) U] (print (do [(T unify U)])) (print (do [(U unify T)])) refine Record [{a:T}])
                                       → T                    (U's rule: U admits anything)
                                       → ~unify-fail          (T's rule: U is no Integer)

def r2 (gen [(T extends Integer) (U extends T)] (print (do [(T unify U)])) (print (do [(U unify T)])) refine Record [{a:T}])
                                       → T
                                       → U                    (the meet is whichever the ruling side was handed)
```

And because `None`'s fold comes before the placeholder's, and takes
only `None` and `Any`, an UNBOUNDED parameter — which admits every
other value and type — has no meet with `None`:

```
… gen [U] … (U unify 5)                → 5
… gen [U] … (U unify None)             → ~unify-fail
```

It is the same order-dependence NUR422 records for two named types.
A placeholder is unified only while it is bound, or where a typed
container built there (`[:T]`) outlives the constructor, so the reach
is small.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Unify.lean` `unifyParam`, `paramFolds`, `paramAdmits`;
`Theorems/Generic.lean` `nur473_two_parameters_meet_one_way_round`,
`what_a_parameter_admits`).

**Proposed verdict:** resolve by fix — with NUR422: two placeholders
meet where EITHER admits the other, the answer being the more specific
one; and the placeholder's fold is consulted before `None`'s for an
unbounded parameter.

---

## NUR474 — a schema that instantiates itself with a growing argument is refused only after a minute and a half {#nur474}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud only after a minute and a half (a hang until 2026-12-04)

**Rule:** Every run is bounded: the step budget ends a program that does
not end by itself, with `evaluation_limit`. A type-level computation is
no exception — the check pass has its own budget.

**Divergence:** `InstantiateSchema` (`core/go/generics_instantiate.go`)
ties the knot for a schema that names ITSELF — the in-flight node is
memoised before the body is substituted, so `Self of [T]` finds it. But
`Self of [...]` with OTHER arguments "is a genuinely new instantiation
of the same schema" (`SubstituteTypeParams`' own comment), made inside
this one. Where each one asks for a larger one, the recursion is in Go —
inside the `of` handler — and no step is ever taken that a budget could
see:

```
def L gen [T] refine Record [{value:T} {other:(Self of [[:T]])}]     → (declared)
L of [Integer]                                                        → evaluation_limit, after about 90 s
```

`L of [Integer]` asks for `L of [[:Integer]]`, which asks for
`L of [[:[:Integer]]]`, and so on, each a new memo entry and a new node.
The declaration is accepted. Until 2026-12-04 nothing counted how deep
that went, and the first instantiation never returned. Now the
instantiations run on one count of the value bound (NUR535): each is
made inside the substitution of the one that asked for it, a level below
it, so the descent is refused at `MaxValueDepth`, some five thousand
instantiations down. But the bound is a depth of value, not a count of
instantiations, and each instantiation renders its argument's canon to
memoise it — a text as long as the argument is deep — so the descent
costs the cube of its depth: about a minute and a half on the CLI
(2026-12-04), with the step budget seeing none of it.

No corpus row can hold it. The Lean specification bounds the descent of
instantiations (`Generic.lean` `instFuel`) and refuses with
`evaluation_limit` at once (`Theorems/Generic.lean`
`nur474_a_growing_instantiation_does_not_end`): the kernel's answer is
the model's now, a minute and a half later.

**Proposed verdict:** resolve by fix — instantiation carries a depth of
its own, far below the value bound (the registry already counts nesting
for the check pass's bodies), and past it is `evaluation_limit`; or the
growth is refused where it is declared — a `Self of [...]` whose
argument holds a parameter under a constructor.

---

## NUR475 — a schema no program named cannot be found again from its instantiation {#nur475}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent in one form, a wrong error in the other

**Rule:** A schema is a schema whether it is bound by a capitalised
`def` or by a plain one: `s of [Integer]` works for both. What `Self of
[...]` means in its body, and whether an instantiation of it can be
deferred, should not depend on the name it was bound under.

**Divergence:** a deferred instantiation is resolved through the
schema's NODE (`SubstituteTypeParams`, the `IsGenInstRef` arm:
`SchemaInfoOf(hn)`, then `SchemaInfoOf(hn.Parent())` for a `Self`
head). A schema installed under a type name has a node of its own, with
the schema on it. One that was not has none — `NewTypeSchema(TType, …)`
leaves it at `Type` (NUR469 records what that does to the memo) — and
`Type` carries no schema. So:

**`Self of [...]` reads no arguments.** With no schema reachable from
the in-flight node's parent, the reference "IS the enclosing
instantiation", whatever was written:

```
def S gen [T] refine Record [{a:T} {b:(Self of [String])}]
make String (S of [Integer])           → record{a:Integer b:record{a:String b:S of [String]}}

def s (gen [T] refine Record [{a:T} {b:(Self of [String])}])
make String (s of [Integer])           → record{a:Integer b:Type of [Integer]}

def s3 (gen [T] refine Record [{a:T} {b:(Self of [T T T])}])
make String (s3 of [Boolean])          → record{a:Boolean b:Type of [Boolean]}     (three arguments, one parameter)
```

**A deferred instantiation of one cannot be made.** Its head is the
node every unnamed schema shares:

```
def t (gen [T] refine Record [{a:T}])
def W gen [U] refine Record [{a:(t of [U])}]
W of [Integer]                         → error: of: W of [Integer]: of: head does not resolve to a generic schema (got Type)
```

where `t of [Integer]`, written out, is `record{a:Integer}`.

`core/spec/divergent.tsv` pins both, and the Lean specification states
them (`Generic.lean` `subst`, `instantiateAt`; `Theorems/Generic.lean`
`nur475_an_unnamed_schema_is_not_found_again`).

**Proposed verdict:** resolve by fix — with NUR469: a schema is given a
node of its own when it is built (or a deferred instantiation holds the
schema itself as its head, and `Self` resolves through the schema being
instantiated rather than through the node's parent).

---

## NUR476 — a schema's argument is inferred as the node the value sits at {#nur476}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (an instance of a type nobody wrote)

**Rule:** `make Box {value:"a"}` builds a Box of Strings: the argument
inferred for `T` is the TYPE of the value, as a program would write it.
`EmptyString` and `ProperString` are the lattice's own split of
`String`; no program names them, and `typeof ""` and `typeof "a"` are
there for the unifier, not for a signature. And the value's type is the
question: a type literal handed as a value is a `Type`, not the type
above itself.

**Divergence:** `InferSchemaBindings` (`core/go/generics_unify.go`)
merges `NewTypeLiteral(v.Parent())` — the node the value's payload is
tagged with. For a String that is the leaf; for a bare type it is the
node's own parent (the reading NUR450 records for `make`'s source):

```
def Box gen [T] class {value:T}
make Box {value:42}                    → Box of [Integer]{value:42}
make Box {value:"a"}                   → Box of [ProperString]{value:'a'}
make Box {value:""}                    → Box of [EmptyString]{value:''}
make Box {value:Integer}               → Box of [Number]{value:Integer}

def s (make Box {value:"a"})
s is (Box of [String])                 → false
s is Box                               → true
make (Box of [String]) {value:""}      → Box of [String]{value:''}
```

Three types for "a Box of a String", told apart by whether the string
was empty when the Box was made; a list `["a" ""]` infers the union
`EmptyString tor ProperString`. A parameter bounded by `String` accepts
the leaf, so the bound hides it. The `Number` in the fourth line is a
Box declared over numbers, holding the type `Integer`.

A generic FUNCTION's call infers the same way (`InferGenBindings`):
`def ty gen [T] fn [[x:T] [Any] [T]]` answers `ProperString` for `"a"`,
`EmptyString` for `""` — and for two Strings, one of them empty, two
types that disagree (NUR485).

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Infer.lean` `evidence`; `Generic.lean` `inferBindings`;
`Theorems/Generic.lean`
`nur476_the_evidence_is_the_node_a_value_sits_at`).

**Proposed verdict:** resolve by fix — the evidence is the value's
PUBLIC type: a String's is `String` (the leaf split widened, as the
check pass widens it for a carrier), and a bare type's is `Type` (or the
inference refuses it).

---

## NUR477 — only a map gives evidence for a schema's arguments {#nur477}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (a refusal of what the instantiation accepts)

**Rule:** A schema used where a type is wanted "infers its type
arguments from the construction body" — whatever body the instantiation
would take. A record is made from a list of values in its fields'
order; and a typed bind under a type takes a value that is already a
member of it as it is (`def x:C inst` for a class `C`).

**Divergence:** `InferSchemaBindings` reads a MAP and nothing else
(`body.Parent().Equal(TMap) && IsConcrete(&body)`); anything else gives
no bindings, and `InferAndInstantiateSchema` then refuses the first
parameter that has no default:

```
def Pair gen [A B] refine Record [{fst:A} {snd:B}]
make (Pair of [Integer String]) [1 "x"]     → {"fst": 1, "snd": "x"}
make Pair {fst:1 snd:"x"}                   → {"fst": 1, "snd": "x"}
make Pair [1 "x"]                           → error: Record/Pair: type parameter A cannot be inferred from the construction body

def Box gen [T] class {value:T}
def i (make (Box of [Integer]) {value:1})
i is Box                                    → true
def j:Box i                                 → error: Class/Box: type parameter T cannot be inferred from the construction body
```

The list has the evidence — its elements, against the fields in order —
and the instance has more: it IS an instantiation. `def j:(Box of
[Integer]) i` binds it as it is.

`core/spec/divergent.tsv` pins both, and the Lean specification states
them (`Generic.lean` `inferBindings`, `inferAndInstantiate`;
`Theorems/Generic.lean` `nur477_only_a_map_gives_evidence`).

**Proposed verdict:** resolve by fix — a list body is read against the
fields in order, as `make` reads it; and a value that is already an
instance of one of the schema's instantiations is bound under that
instantiation without inference.

---

## NUR478 — `make` does not take a schema met as itself for its target where it is written second {#nur478}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (a refusal that depends on operand order)

**Rule:** `make T v` and `make v T` are one call: where the first
operand is no type and the second is, the two change places
(`MakeHandler`). Every type is a type for that purpose — a bare node, a
record, a table, a class met as itself.

**Divergence:** `isTypeLike` (`core/go/core_make.go`) lists the bare
node and the record, options, table, class, Micron and host type
bodies. A generic schema's own payload (`*TypeSchemaInfo`) is not on
it. A schema installed under a type name evaluates to its NODE, which
is; one bound under a plain name evaluates to the schema itself, which
is not:

```
def Box gen [T] class {value:T}
def s (gen [T] class {value:T})
make Box {value:5}                     → Box of [Integer]{value:5}
make {value:5} Box                     → Box of [Integer]{value:5}
make s {value:5}                       → Type of [Integer]{value:5}
make {value:5} s                       → error: make: first argument must be a type literal or record type, got {value:5}

def C class {a:1}
def c C
make {} c                              → Class/C{a:1}                (a class under a plain name changes places)
```

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Make.lean` `isTypeLike`; `Generic.lean` `make`).

**Proposed verdict:** resolve by fix — `IsTypeSchema` joins `isTypeLike`
(with NUR469 and NUR475: a schema is given a node when it is built, and
this follows).

---

## NUR479 — a name bound to `Type of [B]` admits no type {#nur479}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a type with no members)

**Rule:** A name is the type it was bound to: `def IntT (Type of
[Integer])` and `(Type of [Integer])` have the same members, as a named
union has its union's.

**Divergence:** `InstallType`'s catch-all gives a name bound to a
`Type of [B]` body a `BindingBodyUnifier` — the rule of a type with
content, which asks whether a VALUE unifies with the content
(`unifyMembership`: exactly one operand concrete). A TYPE is no value
to it: the pair goes to the lattice, where the name is a node of its
own under `Type`. The bounded-Type fold (`unifyBoundedType`), which
reads the bound, is never reached — the named node's rule comes first.

```
(Type of [Integer]) unify Integer      → Integer
Integer is (Type of [Integer])         → true
def f fn [[t:Integer/t] [String] ["int-type"]]
f Integer                              → int-type

def IntT (Type of [Integer])
IntT unify Integer                     → ~unify-fail
Integer unify IntT                     → ~unify-fail
Integer is IntT                        → false
def g fn [[t:IntT] [String] ["int-type"]]
g Integer                              → error: cannot call `g` — no signature matches the arguments
```

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Theorems/TypesUnder.lean` `nur479_a_named_types_under_admits_no_type`).

**Proposed verdict:** resolve by fix — `InstallType` gives a name bound
to a bounded Type a unifier that puts the candidate to
`unifyBoundedType` with the recorded body (an arm of its own, as the
union and the complement have).

---

## NUR480 — `Any` has no meet with `Type of [B]` {#nur480}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (the one type `Any` does not leave standing)

**Rule:** `Any` is the top: unified with anything it yields the other
side (`unifyFolds`: "Any yields the other (more specific) side").

**Divergence:** the bounded-Type fold is the FIRST of the folds — before
the roots' and `Any`'s — and puts whatever is on the other side to the
bound as a candidate type (`boundedTypeSatisfied`). `Any` is a type,
and is no type under `Integer`:

```
Any unify Integer                      → Integer
(Type of [Integer]) unify Any          → ~unify-fail
def it (Type of [Integer])
Any unify it                           → ~unify-fail
(Type of [Integer]) unify None         → ~unify-fail
```

So a signature slot or a field declared `Any` and unified against a
`Type of [B]` — as a pattern is — refuses it. Under `Any` itself
(`Any/t`) `Any` is within the bound, and the meet is `Any`. It is
NUR465's shape (a surface has no meet with `Any`) on another fold.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Unify.lean` `unifyTypesUnder`; `Theorems/TypesUnder.lean`
`nur480_any_has_no_meet_with_types_under`).

**Proposed verdict:** resolve by fix — the bounded-Type fold yields
itself against `Any` before it tests the bound (and declines `None` by
`None`'s own rule), with NUR465.

---

## NUR481 — `B/t` and `(Type of [B])` are two types where `B` has content {#nur481}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (two equal values that behave differently)

**Rule:** `Map/t ≡ Type<Map> ≡ (Type of [Map])` (the `of` handler's own
comment): one type, three spellings. And its members are the types
WITHIN the bound.

**Divergence:** the `of` handler's `Type` arm
(`basic/go/native_type_gen.go`) reads the bound's NAME before it reads
the value. The `/t` suffix delivers the name as an atom, and for a type
that was defined with content the handler then builds
`NewBoundedTypeBody(def, body)` — the content, retagged at the node. A
parenthesised `(Type of [B])` hands over the EVALUATED type, a bare
node, and builds `NewBoundedType(node)`. The two are `eq` (`equal.go`
compares the bound's node) and print alike; `boundedTypeSatisfied`
gives the first a third test the second has not — "does the candidate
unify with the content":

```
def Un (Integer tor String)
Un/t eq (Type of [Un])                 → true
Integer is Un/t                        → true
Integer is (Type of [Un])              → false
def f fn [[t:Un/t] [String] ["took it"]]
f Integer                              → took it
```

And the retagged content is a value of mixed kind — a record's payload
under the record's NAME, not under `Map` — that unifies as neither the
content nor the node does. So the third test admits types that are not
within the bound at all:

```
def Rc (refine Record [{a:Integer}])
Map is Rc/t                            → true
Map is (Type of [Rc])                  → false
def g fn [[t:Rc/t] [String] ["took it"]]
g Map                                  → took it
g Rc                                   → took it
```

`Map` is the type ABOVE `Rc`.

The Lean specification follows the kernel for the contents that unify
retagged as they do plain — a union, a complement, a typed container, a
class, a surface, a schema (`Value.lean` `typesUnder`, its `byContent`;
`Theorems/TypesUnder.lean` `nur481_a_named_bound_carries_its_content`)
— and does NOT specify the others: a literal, a bounded scalar, a
record, an options or a table type, a function shape, a predicate,
another `Type of` (the fixture answers `unmodelled`).
`core/spec/divergent.tsv` pins the union.

**Proposed verdict:** resolve by fix — one construction for both
spellings: the bound's node, with the content read from the node where
a test needs it (`TypeContentOf`), and the third test put to the
content as it stands, not retagged.

---

## NUR482 — a named type with a rule is not within the types under itself {#nur482}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a bound that is outside itself)

**Rule:** `B` is a type under `B`: `Integer is (Type of [Integer])` is
`true`, and so it is for every bound.

**Divergence:** `unifyInner` hands a pair with exactly one named type
that has a rule of its own to THAT rule before the folds
(`aCons != bCons`, `dispatchUnifier`). So a named union, or a named
bounded scalar, met with a `Type of [...]` puts the bounded Type to its
alternatives or its bounds — as it would put a value — and the bounded
Type's own fold, which would find the candidate at the bound's node,
never runs:

```
def Pos (refine Integer)
def Un (Integer tor String)
def Big (Integer gt 10)
Pos unify (Type of [Pos])              → Pos
Pos is (Type of [Pos])                 → true
Un unify (Type of [Un])                → ~unify-fail
Big unify (Type of [Big])              → ~unify-fail
Big is (Type of [Big])                 → false
def f fn [[t:Big/t] [String] ["took it"]]
f Big                                  → error: cannot call `f` — no signature matches the arguments
```

A newtype and a class carry no rule, and are within the types under
themselves. (By NUR481 `Un/t` — the name — does take `Un`: through the
content it carries, not through the node.)

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Unify.lean` `unifyTypesUnder`; `Theorems/TypesUnder.lean`
`nur482_a_ruled_type_is_not_within_itself`).

**Proposed verdict:** resolve by fix — the bounded-Type fold precedes
the named type's rule where the other operand is a bounded Type (it is
the more specific question: "is this node within that bound").

---

## NUR483 — a generic function shape takes only an argument with a node {#nur483}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud, with no error code

**Rule:** A type argument is whatever stands where a type stands: a
type, a union written in place, a typed container, a value as the
singleton it is. A record schema and a class schema take each
(`G of [5]`, `G of [(Integer tor String)]`).

**Divergence:** a function shape's slots hold a lattice NODE
(`FnParam.Type`, `FnSigSpec.Returns` are `*Type`), so
`substituteParamNode` (`core/go/generics_instantiate.go`) can put only
an argument that denotes one there (`typeArgNode`: a bare type, a
class, a surface). Anything else is refused — a "v1 pin", by the
function's own comment — with a plain Go error, which reaches the
program with no code:

```
def Pair gen [A B] refine Record [{fst:A} {snd:B}]
make String (Pair of [5 String])       → record{fst:5 snd:String}

def Mapper gen [T U] fnsig [[T] [U]]
Mapper of [Integer String]             → a function shape
Mapper of [5 String]                   → error: of: Mapper of [5 String]: type parameter "T": a generic fn-shape position needs a NAMED type argument, got 5
Mapper of [(Integer tor String) String]→ error: … needs a NAMED type argument, got Integer tor String
```

A NAMED union is taken (`def Un (Integer tor String)`, `Mapper of [Un
String]`): it has a node. So is a function shape that is a FIELD of a
record schema: `R of [5]` is refused for the whole record. And a slot's
PATTERN — a map shape, `[{a:T}]` — is not a slot: there the parameter is
left as it was written (NUR468).

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Generic.lean` `slotOf`, `substSigs`, `substParams`;
`Theorems/Generic.lean` `nur483_a_slot_takes_an_argument_with_a_node`).

**Proposed verdict:** resolve by fix — a slot filled by an argument with
no node takes the argument as its PATTERN, at the argument's node (what
`fnsig [[(Integer tor String)] [...]]` written out builds); until then,
the refusal is a `BoruError` with a code (`constraint_violation`, or
one of its own).

---

## NUR484 — the bare name of a function-shape schema admits nothing {#nur484}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a type with no members)

**Rule:** "A bare schema as a param type means 'any instantiation'
(family membership by ancestry — D3)" (`core/go/fn_params.go`). `Box`
admits an instance of `Box of [Integer]`; `Mapper` admits a function
that satisfies some `Mapper of [...]`.

**Divergence:** family membership is by ANCESTRY, and only a class
schema's instantiations have any: `InstantiateSchema` makes a class at
the node it mints under the schema's, and leaves a record and a
function shape STRUCTURAL — "the minted node serves the memo … and
naming" (its own comment). A function is at `Function`, and a function
shape at `FunctionSignature`; neither is under the schema's node. So
the bare name of a function-shape schema is a node with nothing under
it:

```
def Mapper gen [T U] fnsig [[T] [U]]
def f fn [[n:Integer] [String] ["x"]]
f/v is (Mapper of [Integer String])    → true
f/v is Mapper                          → false
def use fn [[m:Mapper] [String] ["took it"]]
use f/v                                → error: cannot call `use` — no signature matches the arguments

def Box gen [T] class {value:T}
(make Box {value:1}) is Box            → true
```

Nor does it unify with its own instantiation. (A record schema's bare
name is in the same position; a record's instances are plain maps,
which a record type does not take either — NUR454.)

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Unify.lean` `unifyNamed`; `Theorems/Generic.lean`
`nur484_a_shape_schemas_bare_name_admits_nothing`).

**Proposed verdict:** resolve by fix — the schema's node carries a rule
of its own for the structural kinds: a candidate is a member where it
is a member of SOME instantiation — for a function shape, where it
satisfies the shape with each parameter read as `Any` (or as its
bound).

---

## NUR485 — evidence that disagrees binds a function's type parameter to `Disjunct` {#nur485}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a type parameter that is no type the call was made on)

**Rule:** "conflicts merge, runtime calls are never rejected for
parameter inconsistency" (design/legacy/GENERICS.10.ignore §9.2.2): a
parameter inferred from an Integer and a String is `Integer tor String`,
and in the body `T` is that union — a type both arguments are members
of.

**Divergence:** the call's evidence IS merged into a union
(`genBinder.merge`, `UnionType`). But `InstallGenBindingMap`
(`core/go/generics_unify.go`) binds the name with
`r.Defs.PushType(p.Name, NodeOf(node), b)`, where `node` is
`typeArgNode(b)` and, for a union, which denotes no node, `b.Parent()` —
the builtin `Disjunct`. A name evaluates to its NODE. So `T` in the
body is the type `Disjunct`, of which no Integer and no String is a
member:

```
def chk gen [T] fn [[x:T y:T] [Any] [7 is T]]
chk 5 6                                → true
chk 5 "a"                              → false
def eqd gen [T] fn [[x:T y:T] [Any] [T teq Disjunct]]
eqd 5 "a"                              → true
def pr gen [T] fn [[x:T y:T] [Any] [T]]
pr 5 "a"                               → Disjunct
pr "a" ""                              → Disjunct        (two Strings: NUR476)
def Box gen [V] refine Record [{value:V}]
def bx gen [T] fn [[x:T y:T] [Any] [make (Box of [T]) {value: 7}]]
bx 5 "a"                               → error: make: unsupported target type Disjunct
def lf gen [T] fn [[xs:[:T]] [Any] [7 is T]]
lf [1 "a"]                             → false
```

Only a reader that asks what the name was DECLARED with
(`TopTypeBody`) gets the union: a record's or a class's field written
`{a:T}` in the body is typed `Integer tor ProperString`. A schema's
inference (`InferAndInstantiateSchema`) hands the union on as a value,
and has no such trouble.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Infer.lean` `inferredBinding`; `Match.lean` `Defs.denoted`;
`Theorems/GenericFn.lean`
`nur485_evidence_that_disagrees_is_the_type_disjunct`).

**Proposed verdict:** resolve by fix — the name is bound to the union:
a node minted for it, as a named union's is, or the binding's body made
what the name evaluates to.

---

## NUR486 — a slot of a type parameter with no bound refuses a type {#nur486}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`signature_error`)

**Rule:** "an unconstrained parameter admits anything (extends Any)"
(`core/go/generics.go`, on the placeholder's rule). `gen [T] fn [[x:T]
[T] [x]]` is the identity function: there is no value it does not
take.

**Divergence:** the matcher declines a bare type at every slot that is
not `Any` or a type-arg slot (`rejectsTypeLiteral`,
`core/go/signature.go`): `Integer` the type is not an Integer. A slot
typed by a placeholder is neither — its type is the placeholder's node
— so the one value it refuses is a type:

```
def idf gen [T] fn [[x:T] [T] [x]]
idf 5                                  → 5
idf "a"                                → a
idf [1 2]                              → [1, 2]
idf none                               → none
idf Integer                            → error: cannot call `idf` — no signature matches the arguments
def ida fn [[x:Any] [Any] [x]]
ida Integer                            → Integer
def idb gen [(T extends Any)] fn [[x:T] [T] [x]]
idb Integer                            → error: cannot call `idb` — no signature matches the arguments
def idt gen [(T extends Type)] fn [[x:T] [Any] [x]]
idt Integer                            → error: cannot call `idt` — no signature matches the arguments
```

The last is a parameter bounded by `Type` — the types — that takes no
type.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Match.lean` `rejectsTypeLiteral`; `Theorems/GenericFn.lean`
`nur486_an_unbounded_slot_refuses_a_type`).

**Proposed verdict:** resolve by fix — a slot typed by a placeholder
takes a bare type where the placeholder's bound does: with no bound, or
under `Any` or `Type`.

---

## NUR487 — a function's type parameter with no evidence is unbound, and its default unused {#nur487}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`undefined_word`) — or silent, where the name is bound outside

**Rule:** REFERENCE.md, the error table: `unbound_param` — "A generic
parameter could not be inferred and has no default." A parameter that
has a default takes it; one that has none is reported as what it is.
That is what a schema does (`InferAndInstantiateSchema`).

**Divergence:** `InstallGenBindingMap` (`core/go/generics_unify.go`)
binds the parameters the call found evidence for and skips the rest:
no default is consulted, and nothing is raised. The body's read of the
name is then an ordinary word — undefined, or whatever the name is
bound to outside the function:

```
def dd gen [(T default Integer)] fn [[x:Any] [Any] [T]]
dd 5                                   → error: undefined word: T
def T String
def dd gen [(T default Integer)] fn [[x:Any] [Any] [T]]
dd 5                                   → String
def Box gen [(T default Integer)] class {value:T}
make Box {}                            → error: make: missing field "value" for class Box of [Integer]
```

(the last line is a schema: with no evidence its default is the
argument, and the class the error names is `Box of [Integer]`).

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Infer.lean` `Defs.bindInferred`; `Theorems/GenericFn.lean`
`nur487_a_parameter_with_no_evidence_is_not_bound`).

**Proposed verdict:** resolve by fix — a parameter with no evidence is
bound to its default, and with none the call raises `unbound_param`
where the body first needs it (or at the call).

---

## NUR488 — a generic function that was never bound is applied without its type parameters {#nur488}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`undefined_word`) — or silent, where the name is bound outside

**Rule:** ADR-016: a function is the same function however it is
reached. `gen [T] fn [[x:T] [Any] [T]]` applied to `5` answers
`Integer`.

**Divergence:** the type parameters are bound by the body handler an
INSTALL builds (`buildFnBodyHandler`, `core/go/core_helpers.go`:
`InstallGenCallBindings` after the snapshot). A function value that was
never installed — one read out of a map, or applied where it is written
— is applied by the kernel's other path (`execFnDefSig`,
`core/go/engine.go`), which splices the body and has no such step:

```
def ty gen [T] fn [[x:T] [Any] [T]]
ty 5                                   → Integer
def m {f: (gen [T] fn [[x:T] [Any] [T]])}
m.f 5                                  → error: undefined word: T
(gen [T] fn [[x:T] [Any] [T]] 5)       → error: undefined word: T
def ap fn [[f:Function x:Any] [Any] [f x]]
ap (gen [T] fn [[x:T] [Any] [T]]) 5    → Integer         (bound as a parameter: installed)
def m2 {f: (ty/v)}
m2.f 5                                 → Integer         (an installed function's value)
```

It is the path NUR412 records for the order of unnamed arguments; here
it drops a different step.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Engine.lean` `execMatch`; `Theorems/GenericFn.lean`
`nur488_a_function_never_bound_has_no_type_parameters`).

**Proposed verdict:** resolve by fix — with NUR412: one path applies a
function, installed or not.

---

## NUR489 — a type shape a function returns is resolved after its frame has closed {#nur489}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (a list type no value is a member of)

**Rule:** the residual rule (`core/go/fn_frame.go`
`ResidualEvalsInFrame`): what a body leaves is evaluated in its frame,
"before anything is unbound" — so a result means what it meant where it
was written. `[K]`, a list holding the type `K`, is evaluated there.

**Divergence:** a typed container `[:K]` — and a typed map — is not a
pending container, and the name inside it is resolved only where the
container is consumed, or at the end of the run. Left as a function's
result, it is resolved after the frame has unbound the type it names,
and the child is then the bare NAME:

```
def K Integer
def f fn [[x:Any] [Any] [[:K]]]
def r (f 1)
[1 2] is r                             → true

def g fn [[x:Any] [Any] [def L Integer  [:L]]]
def s (g 1)
[1 2] is s                             → false           (L was the body's own)
def h fn [[x:Any] [Any] [def L Integer  [L]]]
h 1                                    → ["Integer"]     (a plain list is evaluated in the frame)

def lt gen [T] fn [[x:T] [Any] [[:T]]]
def t (lt 1)
[1 2] is t                             → false
```

The last is the natural use of a generic function — "a list of what I
was given" — and it cannot be written.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Engine.lean` `evalFrameResidual`; `Theorems/GenericFn.lean`
`nur489_a_type_shape_is_resolved_after_the_frame`).

**Proposed verdict:** resolve by fix — the frame's residual evaluation
resolves the type names inside a type shape, as it evaluates a pending
container.

---

## NUR490 — a signature with a type parameter's slot is tried before every other {#nur490}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (an overload that is never reached)

**Rule:** the dispatch order (`core/go/signature.go`
`CompareSignatures`): "per position the more specific type/pattern
first". A slot of any value is the least specific there is; an
`Integer` slot, and a literal pattern `5`, come before it.

**Divergence:** a signature's slot is ordered by `CompareValues` on its
type's node, and a placeholder's node is minted under `Type/TypeParam`
(`MintTypeParam`) and only REPARENTED when its bound is attached
(`AttachGenBound`, `node.SetParent`). Its rank and its cached depth
stay what they were minted with: the rank of the `Type` branch's
program-defined band, above every type and value of every other branch.
So the placeholder's signature sorts first, whatever its bound:

```
def show gen [T] fn [[x:T] [String] ["a value"] [n:Integer] [String] ["an integer"] [s:String] [String] ["a string"]]
show 5                                 → a value
show "x"                               → a value
def show2 fn [[x:Any] [String] ["a value"] [n:Integer] [String] ["an integer"] [s:String] [String] ["a string"]]
show2 5                                → an integer
show2 "x"                              → a string
def f gen [(T extends Integer)] fn [[x:T] [Any] [1] [5] [Any] [2]]
f 5                                    → 1               (before the literal pattern)
```

Between two placeholders the order is by NAME — the rank and the cached
depth being equal — so `(T extends Integer)` is tried after `(U
extends Scalar)`.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Match.lean` `Sig.slotValue`; `Theorems/GenericFn.lean`
`nur490_a_parameters_slot_is_tried_first`).

**Proposed verdict:** resolve by fix — with NUR491: the placeholder is
minted where its bound puts it (or its rank and depth are refreshed
when it is reparented), and an unbounded one is ordered as `Any` is.

---

## NUR491 — a type parameter bounded by `Any` crashes the kernel beside an `Any` slot {#nur491}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · loud (`internal_error`: a nil pointer dereference)

**Rule:** ADR-005: a program is answered or refused, never crashed on.
`(T extends Any)` is the bound every parameter has by default, written
out.

**Divergence:** `lowestCommonAncestor` (`core/go/compare.go`) lifts the
deeper of two nodes by the difference of their CACHED depths, then
climbs both. A placeholder's cached depth is the one it was minted
with, under `Type/TypeParam`; `AttachGenBound` reparents it under its
bound and leaves the depth (NUR490). Under `Any` — or `None` — the real
chain is shorter than the cached depth says, and compared with `Any`
itself the lift walks off the root:

```
def f gen [(T extends Any)] fn [[x:T] [Any] [1] [n:Any] [Any] [2]]
  → error: [boru/internal_error]: internal engine error: runtime error:
    invalid memory address or nil pointer dereference
def g gen [(T extends None)] fn [[x:T] [Any] [1] [n:Any] [Any] [2]]
  → the same
def h gen [(T extends Scalar)] fn [[x:T] [Any] [1] [n:Any] [Any] [2]]
h 5                                    → 1
```

It is raised where the function is DEFINED — the signatures are sorted
there — and so a module that declares such a function does not load.
The comparison is `CompareSignatures`' own; nothing else need compare
the two.

The Lean specification does not reproduce it: it orders the signatures
(NUR490) and answers. No row of `core/spec` is written for it.

**Proposed verdict:** resolve by fix — with NUR490; and
`lowestCommonAncestor` stops at a nil parent whatever the depths say.

---

## NUR492 — a typed container handed to a typed-container parameter arrives empty {#nur492}

**Status:** Pending · **Recorded:** 2026-11-28 · measured through the shipped words · silent (an argument without its members)

**Rule:** a parameter declares what its argument must be; it does not
change the argument. `xs:[:Integer]` takes a list of Integers, and the
body reads the list it was given.

**Divergence:** `RetagTypedContainerArgs` (`core/go/core_helpers.go`)
replaces a concrete argument at a typed-container slot with
`Unify(pattern, argument)` — for a plain list, the list held to the
slot's child. A typed container LITERAL written with members
(`[:Integer 1 2]`, `{:Integer a:1}`) is itself a type with retained
members, and the meet of two types is a type: the narrower child, and
no members:

```
def f fn [[xs:[:Integer]] [Any] [xs]]
f [1 2]                                → [1, 2]
f [:Integer 1 2]                       → []
def n fn [[xs:[:Integer]] [Any] [size xs]]
n [:Integer 1 2]                       → 0
def g fn [[xs:List] [Any] [xs]]
g [:Integer 1 2]                       → [1, 2]
def m fn [[m:{:Integer}] [Any] [m get "a"]]
m {:Integer a:1}                       → None
def k fn [[m:Map] [Any] [m get "a"]]
k {:Integer a:1}                       → 1
```

The args list and an unnamed parameter's stack value hold the same
emptied container.

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Engine.lean` `execMatch`; `Theorems/GenericFn.lean`
`nur492_a_typed_container_arrives_empty`).

**Proposed verdict:** resolve by fix — a typed container handed as the
argument keeps its members: the retag narrows its child and leaves what
it holds.

---

## NUR493 — a type the reader does not know, written as a parameter's type, constrains nothing {#nur493}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a parameter that takes every value)

**Rule:** a parameter's type is what its argument must be. `EvalSigTypeExpr`
(`core/go/fn_params.go`) says so of the case it was written for: "Keeping
the raw ParenExpr instead falls to ResolveSigType's TAny tail, which is a
silent wildcard: `x:(Map|List)` accepted everything" — and so an
annotation written as an expression is RUN, to the type it denotes.

**Divergence:** the tail is still there, and what the run leaves can
still fall to it. `ResolveSigType` knows a bare node, a name, a value, a
union, a complement, a typed container, a map shape; anything else is
`return TAny, nil, nil` — a slot of `Any` with no pattern. Two types a
program writes in that position are among "anything else":

```
def f fn [[g:(fnsig [[Integer] [Integer]])] [Any] ["took it"]]
f 5                                    → took it
f "x"                                  → took it
f [1 2]                                → took it
def Mapper fnsig [[Integer] [Integer]]
def inc fn [[n:Integer] [Integer] [n add 1]]
def h fn [[g:Mapper] [Any] ["took it"]]
h 5                                    → error: cannot call `h` — no signature matches the arguments
h inc/v                                → took it

def Box gen [V] class {value:V}
def unbox gen [T] fn [[b:(Box of [T])] [Any] ["took it"]]
unbox 5                                → took it
unbox "x"                              → took it
def ub fn [[b:(Box of [Integer])] [Any] ["took it"]]
ub (make Box {value: 1})               → took it
ub 5                                   → error: cannot call `ub` — no signature matches the arguments
```

A function shape under a name is the slot's type and is asked; the same
shape written in place is not. A schema instantiated with a type is the
slot's type; instantiated with the function's own parameter — the
deferred instantiation `Box of [T]` — it is not. NUR408 (the value
`none`) and NUR411 (a lowercase name bound to a union) reach the same
tail by other roads.

A FLEXIBLE CONTAINER written in place reaches it too (2026-11-29, the
specification's model of the flexible containers): where the plain list
of the same members is a pattern at a `List` slot, the flexible one sits
under `List` and is nothing the reader has an arm for.

```
def h fn [[m:(flex [1])] [Any] ["took it"]]
h 5                                    → took it
h/v                                    → fn h(Any)
def h fn [[m:[1]] [Any] ["took it"]]
h 5                                    → error: cannot call `h` — no signature matches the arguments
h/v                                    → fn h(List)
```

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`FnSpec.lean` `resolveSigType`; `Theorems/FnSpec.lean`
`nur493_a_type_the_reader_does_not_know_constrains_nothing`).

**Proposed verdict:** resolve by fix — the tail is an ERROR ("not a
type the reader knows"), and the two kinds are read: a function shape
written in place is the slot's pattern, as a named one is its type, and
a deferred instantiation is held until the call's parameters are
inferred (NUR494).

---

## NUR494 — a generic function infers nothing from a schema, or a map shape, of its parameter {#nur494}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · loud (`undefined_word`) — or silent, where the name is bound outside

**Rule:** a generic schema's arguments are inferred from the fields of
the value it is made over (`InferSchemaBindings`): `make Box {value:1}`
is a `Box of [Integer]`. A generic function over that schema is the
other half of the same idea — `gen [T] fn [[b:(Box of [T])] [T]
[b.value]]` takes a Box of anything and knows what it holds.

**Divergence:** a call's inference (`InferGenBindings`,
`core/go/generics_unify.go`) reads two kinds of slot: one typed by the
parameter itself, and a typed list or map of it. A slot typed by a
schema of the parameter, by the schema's bare name, or by a map shape
with the parameter as a field's type, gives no evidence — and with no
evidence the parameter is not bound (NUR487):

```
def lf gen [T] fn [[xs:[:T]] [Any] [T]]
lf [1 2]                               → Integer

def Box gen [V] class {value:V}
def unbox gen [T] fn [[b:(Box of [T])] [Any] [T]]
unbox (make Box {value: 1})            → error: undefined word: T
def ub2 gen [T] fn [[b:Box] [Any] [T]]
ub2 (make Box {value: 1})              → error: undefined word: T
def f gen [T] fn [[o:{a:T}] [Any] [T]]
f {a: 1}                               → error: undefined word: T
```

The first of the three does not hold its argument to a Box either
(NUR493).

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`Infer.lean` `inferCall`; `Theorems/GenericFn.lean`
`nur494_a_schema_of_the_parameter_gives_no_evidence`).

**Proposed verdict:** resolve by fix — the call's inference reads a
slot as the schema's does: an instance's class arguments, a map shape's
fields.

---

## NUR495 — an optional parameter typed by a union keeps only the union's first alternative {#nur495}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (an argument left on the stack, and a value nobody passed)

**Rule:** `ParseFnParams`' own account (`core/go/fn_params.go`): "the
type slot may be a paren expression that evaluates to a type or a
disjunct that includes None (which is also auto-treated as optional)".
`n:(Integer tor String tor None)` is a parameter that may be left out,
and that takes an Integer or a String when it is not.

**Divergence:** having found the parameter optional, the reader
replaces its type: "`for _, alt := range alts { if !IsNoneShape(alt) {
typeVal = alt; break } }`" — the FIRST alternative that is not `None`.
For `T tor None` that is `T`. For a union of more it is one of them,
and the rest are gone:

```
def f fn [[n:(Integer tor String tor None)] [Any] [n]]
f 5                                    → 5
f "a"                                  → 0 "a"
def g fn [[n:(String tor Integer tor None)] [Any] [n]]
g "a"                                  → 0 "a"
def h fn [[n:(Integer tor String)] [Any] [n]]
h "a"                                  → a
```

`f "a"` does not fail. The String fits no signature of one parameter,
so the call matches the signature the optional parameter ADDED — the
one that omits it — which answers `f 0`, the Integer base value; and
the String is left where it was. `g` shows the alternative kept is not
the one written first: an evaluated union is in its canonical order.
The reduction runs whenever the parameter is optional, so a name's `?`
over a union with no `None` loses alternatives the same way (the corpus
notation's `n?: d( Integer String )`).

`core/spec/divergent.tsv` pins it, and the Lean specification states it
(`FnSpec.lean` `parseParamsWith`; `Theorems/FnSpec.lean`
`nur495_an_optional_union_keeps_one_alternative`).

**Proposed verdict:** resolve by fix — the type of an optional
parameter is its union with `None` taken out: one alternative left is
that type, several are still a union (the slot `Any`, the union its
pattern), and the signature that omits it is added either way.

---

---

## NUR496 — a parameter of an options or a record type means one thing with a name and another without {#nur496}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent for an options type (the body is handed another map), loud for a record type

**Rule:** "Unnamed parameters list the expected types positionally"
(design/LANGREF.10.md); a named parameter is `name:type`. The name is
the only thing the two spellings differ by (NUR409's rule), and
`execMatch` says what an options-typed parameter is handed: "Materialize
concrete Options defaults into the map the handler / fn param will
receive … so the consumer sees a complete map (quality DX — no
re-deriving defaults)" (`core/go/engine.go`).

**Divergence:** the reader's two paths (NUR409) do not only read
different things; where both read the same declaration they make
different slots of it. A named parameter's type goes to
`ResolveSigType`, which sends a record or an options type to
`ResolveDefType`: the slot is `Map` and the type's fields are its
PATTERN. An unnamed element goes to `lookupTypeNameInRegistry`: the slot
is the type's NODE, with no pattern (`core/go/fn_params.go`). The
defaults are filled from the pattern (`FillConcreteOptionDefaults`, "No-op
unless this slot's pattern is an Options type"), and a record's maps
are admitted by the pattern alone — the node has no map among its
members (NUR454):

```
def Op (make Options {a:1 b:"x"})
def f fn [[o:Op] [Any] [o]]
f {a:5}                                → {a:5 b:'x'}
f {}                                   → {a:1 b:'x'}
f/v                                    → fn f(Map)
def g fn [[Op] [Any] []]
g {a:5}                                → {a:5}
g {}                                   → {}
g/v                                    → fn g(Op)

def R (refine Record [{a:Integer} {b:String}])
def f fn [[m:R] [Any] ["hit"]]
f {a:5 b:"x"}                          → hit
def g fn [[R] [Any Any] ["hit"]]
g {a:5 b:"x"}                          → signature_error
```

A word that drops its parameter's name to read it from the stack loses
the defaults it was written to rely on, with no error; a record
parameter without a name can be called with nothing but the type
itself.

`core/spec/divergent.tsv` pins it through the `fn` fixture (the pair
`o: Op` beside the bare `Op`), and the Lean specification states it
(`FnSpec.lean` `resolveSigType`, `recordBound` against `typeBound`;
`Engine.lean` `execMatch`; `Unify.lean` `fillOptionDefaults`;
`Theorems/FnSpec.lean`
`nur496_a_name_changes_what_a_structural_parameter_means`).

**Proposed verdict:** resolve by fix, with NUR409's — an unnamed element
goes to `ResolveSigType`, as a named one's type does, so the slot a
declaration makes does not depend on whether it has a name.

---

## NUR497 — a parameter declared `Options` takes what is not an `Options`, and a return declared `Options` refuses it {#nur497}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · loud at the return, silent at the parameter

**Rule:** a declared type is asked ONE question at every boundary — the
parameter, `is`, and the return (`core/go/CLAUDE.md`, "Refine matching":
"applied **symmetrically** at every boundary … Never reintroduce a
boundary that asks a different question"). And a slot that excludes a
bare type excludes types: `SigTypeMatches` on the `Options` slot — "A
bare `Map` type literal (Data==nil) is excluded; only a concrete map
matches" (`core/go/signature.go`).

**Divergence:** the `Options` slot has a rule of its own, in
`SigTypeMatches` and nowhere else: "A parameter typed `Options` …
accepts both an Options-tagged value AND a plain concrete map — the
latter is how callers actually pass options". The return check and `is`
ask `Value.Is`, which has no such rule, and under which a map is not an
`Options` — nor is an options type, named or written out:

```
def f fn [[o:Options] [Any] [o]]
f {a:5}                                → {a:5}
{a:5} is Options                       → false
(make Options {a:1}) is Options        → false
def g fn [[o:Options] [Options] [o]]
g {a:5}                                → type_error: g: return value 1: expected Options, got Map
```

So a word cannot hand back, as the type it declared, the argument it
took as that type. And the slot's test — the value sits at `Map` and is
not a bare node — is passed by every TYPE that has content and sits
there, while the same type under a name, being a bare node, fails it:

```
def f fn [[o:Options] [Any] ["took it"]]
f (refine Record [{a:Integer}])        → took it
f {:Integer}                           → took it
f (make Options {a:1})                 → took it
f Map                                  → signature_error
def R (refine Record [{a:Integer}])
f R                                    → signature_error
def Op (make Options {a:1})
f Op                                   → signature_error
```

A record type and a bare typed map are taken for keyword arguments; a
named options type — the one thing the slot is named for — is refused.

`core/spec/divergent.tsv` pins it through the `fn` fixture, and the Lean
specification states it (`Match.lean` `optionsSlotTakes`,
`sigArgMatches`; `Theorems/FnSpec.lean`
`nur497_an_options_slot_asks_where_a_value_sits`).

**Proposed verdict:** resolve by fix — say what an `Options` is once,
and ask it at the three boundaries: either a plain map IS an `Options`
(then `is` and the return take it, and a type is not one, written out
or named), or the parameter's rule is the kernel's keyword-argument
convention and the return check consults the same `SigTypeMatches`.

---

## NUR499 — the names a macro's hygiene gives its binders are numbered in a different order from run to run {#nur499}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (the same program prints different text, and binds a name to different values, on different runs)

**Rule:** the registry's own account of an expansion
(`core/go/registry.go`, the macro cache): "A macro's expansion depends
ONLY on its template and the operand FORMS — never on runtime state — so
it is deterministic and cacheable."

**Divergence:** the hygiene pass collects the template's `def` binders
into a Go map and numbers them by iterating it (`core/go/macro_expand.go`
`expandMacroWith`: `for name := range binders { renames[name] =
r.NextGensym() }`). Go does not fix a map's iteration order, so which
binder is `tmp$g1` and which `tmp$g2` is decided anew at each run. One
binder is always `tmp$g1`; with more, the expansion's text differs:

```
def m (macro [[a] [quote [def t 7 def u 8 def v 9 def w 1 (t add u)]]])
print (macroexpand (m 5))
  run A → [def tmp$g1 7  def tmp$g2 8  def tmp$g3 9  def tmp$g4 1  (tmp$g1 add tmp$g2)]
  run B → [def tmp$g3 7  def tmp$g4 8  def tmp$g1 9  def tmp$g2 1  (tmp$g3 add tmp$g4)]
  run C → [def tmp$g4 7  def tmp$g1 8  def tmp$g2 9  def tmp$g3 1  (tmp$g4 add tmp$g1)]
```

(three texts in ten runs). The expansion RUNS the same either way — the
renaming is consistent within it — but the names are ordinary names,
they outlive the call (a template's `def` is spliced at the call site
and stays bound there), and a program can write one:

```
def m (macro [[a] [quote [def t 7 def u 8 def v 9 def w 1]]])
m 5
print tmp$g1                           → 7, 8, 9 or 1     (sixteen runs: 9, 2, 1 and 4 times)
```

No corpus row with two binders can state the names. The Lean
specification numbers the binders in the order they first stand in the
template, which is one of the orders the kernel takes.

**Proposed verdict:** resolve by fix — number the binders in the order
they are met (the collection already walks the template in order: keep
a slice beside the set), so an expansion is the function of its template
and operands the cache takes it for.

---

## NUR500 — a list or map literal written in a macro's template is rebuilt plain {#nur500}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (words where values were written, a paren expression where its result was; an empty list where a type was)

**Rule:** an expansion is code: "Bare tokens pass through as code"
(`core/go/macro_expand.go` `expandTemplate`), and the result is "spliced
into the call site via an `__SP` marker that re-steps the tape" — what
the template wrote runs where the call stood as if it had been written
there. A list literal written in a program is evaluated (`[t t]` is
`[1 1]`), and a typed container is a type.

**Divergence:** the template walk goes into every container to resolve
the escapes inside it, and hands back a NEW one (`expandNested`:
`nl := NewList(inner); SetQuoted(&nl, IsQuoted(&t))`, `NewMap(out)`).
The new list carries the old one's quote and nothing else: not the mark
that makes a written list pending, and not a typed container's child.
It does so whether or not the container held an escape. So a container
the TEMPLATE wrote is inert data in the expansion, and plain:

```
def m (macro [[a] [quote [def t 1 [t t]]]])
m 0                                    → [word(tmp$g1) word(tmp$g1)]
def t 1 ; [t t]                        → [1 1]                 (the same code, written out)

def m (macro [[a] [quote [[unquote a (1 add 2)]]]])
m 5                                    → [5 paren([1 word(add) 2])]
def m (macro [[a] [quote [{k: (1 add 2)}]]])
m 5                                    → {k:paren([1 word(add) 2])}
def m (macro [[a] [quote [print [1 (1 add 2)]]]])
m 5                                    → [1, paren([1 word(add) 2])]

def m (macro [[a] [quote [[:Integer]]]])
m 5                                    → []                    (a type, become the empty list)
[:Integer]                             → [:Integer]
```

The same literals handed in by the CALLER are inserted as they were
written, and are what they are:

```
def m (macro [[a] [quote [unquote a]]])
m [5 (1 add 2)]                        → [5 3]
m {k: (1 add 2)}                       → {k:3}
m [:Integer]                           → [:Integer]
def m (macro [[a] [quote [print unquote a]]])
m [1 (1 add 2)]                        → [1, 3]
```

A macro cannot, then, write a list or a map whose members are computed
— the commonest thing a template would hold — though it can pass one
through. (A typed map with no members is the one container left as it
was: `{:Integer}` in a template is `{:Integer}`.)

`core/spec/divergent.tsv` pins it through the `macq` fixture, and the
Lean specification states it (`Macro.lean` `expandNested`;
`Theorems/Macro.lean`
`nur500_a_container_the_template_wrote_is_rebuilt_plain`).

**Proposed verdict:** resolve by fix — the walk rebuilds a container as
the kind it was: the same pending mark, the same child and retained
members for a typed one (or it leaves a container that holds no escape
and no renamed binder untouched).

---

## NUR501 — a macro that applies itself inside an escape ends the process {#nur501}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · CRASH (a Go `fatal error: out of memory`: the process grows until it is killed, with no boru error)

**Rule:** a program that does not end is stopped with a boru error. The
step loop has a budget ("evaluation exceeded the step limit of 10000000 —
the program ran too long (an infinite loop or unbounded recursion?)"),
and the macro expander has a bound of its own for the one recursion it
drives — `maxMacroExpandDepth`, "so a macro that expands to (a call to)
itself fails loudly instead of looping forever" (`core/go/macro_expand.go`).

**Divergence:** an escape that is not a parameter's name is RUN, in an
engine of its own (`resolveTemplateEscape`: `New(r).Run([]Value{operand})`),
and a macro word stepped in that run is expanded there (`execMacro` →
`expandMacroWith`), whose template walk runs its escapes in engines of
their own. Each engine has a fresh step budget and nothing counts the
nesting, so a macro that applies itself inside an escape descends without
a bound:

```
def m (macro [[a] [quote [unquote (m 1)]]])
"defined"                              → defined
m 1                                    → runtime: out of memory …  fatal error: out of memory   (exit status 2)

def mc (macro [[a] [quote [unquote (a dup)]]])
mc mc                                  → the same               (the operand is the macro's own word)
```

The two neighbouring programs are stopped as the rule says:

```
def m (macro [[a] [quote [m unquote a]]])
m 1                                    → evaluation_limit       (the expansion is stepped by ONE loop)
def f fn [[n:Integer] [Integer] [f n]]
f 1                                    → evaluation_limit
```

(Measured with the address space capped at 3 GB, where the runtime
reports the failure itself; uncapped, the process grows until the system
kills it.)

No corpus row pins it: a row that ends the process ends the runner. The
Lean specification's expansion is bounded by its definition and does not
state this program.

**Proposed verdict:** resolve by fix — the expander counts its own
nesting (an expansion begun inside an escape of another), and refuses
past the depth `macroexpand` already uses, with `macro_error`; or the
escape's run is charged to the budget of the run that holds the call.

---

## NUR502 — a macro defined over a function of the same name is applied through the function's signature {#nur502}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · loud for the macro's own call (`macro_error`), silent otherwise (a function's body run as a template, no type asked; a template handed back as data)

**Rule:** a name has ONE meaning where it is called. A name with several
definitions dispatches by the one argument rule over all their
signatures (`core/go/CLAUDE.md`, "Signature Ordering"); a macro is "an
FnDef flagged Macro=true whose every param is FormArgs raw-capture"
(`core/go/macro_expand.go`) — the flag and the signature belong together.

**Divergence:** the two are read from different places. Whether the word
is a macro is the flag of the function the name resolves to — the
NEWEST definition's (`stepWord`: `if fn.Macro { return e.execMacro(…) }`).
Which signature it is applied through is `fnDef.Signatures[0]`
(`execMacro`, `expandMacroWith`) of that same resolved function, whose
signatures are those of EVERY definition of the name, in dispatch order.
`macroexpand` reads neither: it takes the top BINDING, with the one
signature that binding was built with (`ExpandMacroForm`, `macroByName`:
`r.Defs.Top(name)`). So with a function defined first:

```
def m fn [[x:Integer y:Integer] [Any] ["fn2"]]
def m (macro [[a] [quote [unquote a]]])
m 5                                    → macro_error: macro m expects 2 operand(s), got 1
m "a" "b"                              → fn2          (the FUNCTION's body, run as a template;
                                                       two strings at its Integer parameters)
print (macroexpand (m 5))              → [5]          (the macro's own)
```

The word is a macro of two parameters that the program never wrote: the
function's arity, the function's body for a template, and no type asked
of a form. And with the macro defined first the flag is the function's:

```
def m (macro [[a] [quote [unquote a]]])
def m fn [[x:Integer y:Integer] [Any] ["fn2"]]
m 5                                    → [word(unquote) word(a)]     (the macro's body run as a FUNCTION's)
m 1 2                                  → fn2
print (macroexpand (m 5))              → macroexpand_error: m is not a macro
```

`m 5` matches the macro's signature as an ordinary overload, and its
body is run as a function's: the template comes back as data.

`core/spec/divergent.tsv` pins it through the `macq` and `fn` fixtures,
and the Lean specification states it (`Macro.lean` `named?`, `applied?`;
`Theorems/Macro.lean`
`nur502_a_macro_over_a_function_is_applied_through_the_functions_signature`).

**Proposed verdict:** resolve by fix — a macro does not share a name
with a function: defining one over the other replaces it (or is
refused), so the flag, the signature and `macroexpand` read one
definition.

## NUR503 — a container that holds only a sugar marker is judged by a pattern unevaluated {#nur503}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (another overload runs, or `no signature matches` for a call that is right)

**Rule:** NUR235's, as fixed: a pending list or map standing at a slot is
not yet the value the callee receives, so a slot whose pattern judges a
container's CONTENTS has it evaluated first (`core/go/match.go`
`patternOperand`). And a sugar marker is code: reached, it is lowered to
the word its role is bound to (`core/go/sugar.go`), exactly as a paren
expression is opened.

**Divergence:** whether the operand is evaluated first is asked of
`IsPendingActiveContainer`, which asks `BearsActiveTokens`
(`core/go/value_classify.go`) — "a token the interpreter evaluates or
re-steps": a word, a paren expression, an interpolation, a splice or
reach marker. A SUGAR MARKER is not on the list (`IsWord` is the exact
`Word` node, and a marker is `Word/__SG`). So a container whose only
such token is a marker is not "active": the pattern is put to the
marker itself, and the container is evaluated afterwards, when the call
is made. With `import "boru:minilang"` (a minilang literal is a marker
that lowers to `mini kind 'src'`; this one evaluates to the string `A`):

```
def k fn [[x:[:String]] [Any] ["strings"] [x:Any] [Any] ["other"]]
k [(mini bf '++++++++[>++++++++<-]>+.')]     → strings
k [(+bf'++++++++[>++++++++<-]>+.')]          → strings
k [+bf'++++++++[>++++++++<-]>+.']            → other      (the same list, without the parentheses)
k ["x" +bf'++++++++[>++++++++<-]>+.']        → other
k [("x") +bf'++++++++[>++++++++<-]>+.']      → strings    (a group beside it makes the list active)
print ([+bf'++++++++[>++++++++<-]>+.'])      → ["A"]

def j fn [[x:["A"]] [Any] ["the list of A"] [x:Any] [Any] [x]]
j [(+bf'++++++++[>++++++++<-]>+.')]          → the list of A
j [+bf'++++++++[>++++++++<-]>+.']            → ["A"]      (the other overload ran — and was handed the list of A)

def m fn [[x:{a:String}] [Any] ["map of a string"] [x:Any] [Any] [x]]
m {a:(+bf'++++++++[>++++++++<-]>+.')}        → map of a string
m {a:+bf'++++++++[>++++++++<-]>+.'}          → {"a": "A"}
```

The value the callee receives is the same in each pair; the overload
that receives it is not. Every marker kind is equally unseen — a
generic's `[Box<Integer>]` and a type bound's `[Integer/t]` stand at a
pattern as the markers they are.

`core/spec/divergent.tsv` pins it through the `fn` fixture (a typed-list
pattern and a list pattern, against `[ g( force-arity 2 ) ]`), and the
Lean specification states it (`Value.lean` `Value.bearsActive`, which
has no arm for a marker; `Theorems/Sugar.lean`
`nur503_a_list_of_one_marker_is_judged_unevaluated`).

**Proposed verdict:** resolve by fix — a sugar marker is an active
token: `BearsActiveTokens` answers true for one that is not quoted, so
a container holding it is evaluated before a pattern reads it, as one
holding the group it lowers to is.

## NUR504 — a dotted type is read among the parameters and not among the returns {#nur504}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a declared return that checks nothing)

**Rule:** a declared parameter type selects, and a declared return is
checked (`core/go/CLAUDE.md`, "Refine matching": one predicate, applied
symmetrically at every boundary); and a type is written the same way in
both lists — `EvalSigTypeExpr`'s own comment says the shared step exists
because "`ParseFnReturns` skipped the step entirely, so a declared union
return … degraded to Any and enforced nothing, while the identical
annotation on a param was enforced."

**Divergence:** a DOTTED type — `Pkg.Type`, a reach — is read by the
parameter list's own loop (`core/go/fn_params.go` `ParseFnParams`, the
`IsReach` arm, `dottedParamType`: the receiver's binding is reached into
and must yield a bare type). The returns have no such arm
(`ParseFnReturns`): a reach there is handed to `ResolveSigType` as it
stands, which neither runs it nor knows it, and falls to the `Any` tail.
So with a type held in a map (a module's export reads the same way):

```
def m {T: Integer}
def f fn [[x:m.T] [Any] [x]]
f "a"                                  → cannot call `f` — no signature matches   (the parameter is Integer)
def g fn [[x:Any] [m.T] [x]]
g "a"                                  → a                                        (the return is Any)
def h fn [[x:Any] [r:m.T] [x]]
h "a"                                  → a                                        (a named return too)
def j fn [[x:Any] [(m.T)] [x]]
j "a"                                  → j: return value 1: expected Integer, got ProperString
```

The parenthesised spelling is run (`EvalSigTypeExpr`) and enforced; the
bare one is the documented spelling for a parameter and is silently no
constraint for a return.

`core/spec/divergent.tsv` pins it through the `fn` fixture and the reach
notation, and the Lean specification states it (`FnSpec.lean`
`resolveSigType`, the reach arm; `Theorems/Reach.lean`).

**Proposed verdict:** resolve by fix — `ParseFnReturns` reads a dotted
type as `ParseFnParams` does (one helper, both lists), so `[m.T]` is
the type it reaches or a `fn_invalid_spec`.

---

## NUR505 — a Float under a newtype of `Number` is read as zero {#nur505}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a wrong number)

**Rule:** a tagged value is its payload under another name (NUR428's
rule): `def Pos (refine Integer) ; def x:Pos 5 ; x add 1` is `6`. And
`core/go/CLAUDE.md`, "No Zero-Value Overload (CRITICAL)": the Go zero
value must not stand both for "nothing was read" and for a real value.

**Divergence:** the kernel reads a number by asking the value's TYPE
which leaf it is under (`core/go/value.go` `AsNumber`: under `Float`,
`AsFloat`; under a big leaf, an error; otherwise `AsInteger`). A value
bound under a newtype of `Number` itself is under no leaf, so it takes
the last arm. For an Integer payload that works. For a Float payload
`AsInteger` fails — and every numeric reader drops the error
(`af, _ := AsNumber(a)`), so the value is 0:

```
def N (refine Number)
def m:N 1.5
m                 → N({1.5})      (NUR428's print: the payload is there)
m add 1           → 1
m mul 2           → 0
m eq 1.5          → false
m eq 0            → true
m lt 1            → true
m cmp 1.5         → -1
def x:N 5 ; x add 1               → 6        (an Integer under the same newtype)
def F (refine Float) ; def y:F 1.5 ; y add 1   → 2.5      (a Float under a newtype of Float)
```

The same reader has a second effect on an Integer there. Two Integers
are compared exactly only when both types are under `Integer`
(`scalarFamilyEqual`, `numberCompareBehavior.Compare`); under a newtype
of `Number` they are not, so each is projected through a Float and two
that differ beyond 2^53 are one number:

```
run ; typeq M ( refineq Number ) ; ( tagq M 9007199254740993 ) eqq ( tagq M 9007199254740992 )    true
run ; typeq N ( refineq Integer ) ; ( tagq N 9007199254740993 ) eqq ( tagq N 9007199254740992 )   false
run 9007199254740993 eqq 9007199254740992                                                          false
```

NUR428 records that such a value loses its own type (its print, `is`,
truthiness) and notes `x add 1` → `6` — for an Integer. This is the
other half: a Float there is not merely printed oddly, it computes
wrong, silently.

`core/spec/divergent.tsv` pins it ("under a newtype of Number a number
is read through a Float, and a Float as zero"), and the Lean
specification states it (`spec/Boru/Core/Compare.lean` `numRead`;
`Theorems/Equal.lean`
`nur505_a_float_under_a_newtype_of_number_is_read_as_zero`).

**Proposed verdict:** resolve by fix — a number is read by its PAYLOAD
(`AsNumber` switches on the payload's own kind, as `AsFloatApprox`
already does for the big leaves), and the exact-Integer arms ask the
payload too; a reader that cannot read returns its error to a caller
that looks at it. With NUR428 fixed (the tag kept beside the leaf) the
question does not arise.

---

## NUR506 — two values under a newtype of `Scalar` are compared by their print {#nur506}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (wrong equalities and a wrong order)

**Rule:** `eq` compares scalars by value, and nothing is equal across
families — `1 eq "1"` is `false`, `"true" eq true` is `false` (NUR024:
"`eq`/`neq`/`deq` are total"); numbers are equal by magnitude, the two
zeros included (`0.0 eq -0.0` is `true`); and `cmp` orders numbers as
numbers.

**Divergence:** a newtype of `Scalar` itself is under none of the four
families, so `scalarFamilyEqual`'s by-value arms do not apply, and the
pair falls to `scalarSemanticEqual` and, for the order, to the
catch-all comparer at `Scalar` (`scalarCompareBehavior` →
`comparePathons`), whose last arm is `strings.Compare(a.String(),
b.String())`. A value there prints as the engine's dump (NUR428) — the
type's name around the bare payload, a String with no quotes, an atom
with no suffix, a Float as Go's `%v`. So two values are equal where the
dumps are, and ordered as the dumps are:

```
def S (refine Scalar)
def a:S "true" ; def b:S true ; a eq b        → true       (a String and a Boolean)
                                 a deq b       → true
                                 a cmp b       → 0
def g:S 1 ; def h:S 1.0 ; g eq h              → true       (both print S({1}))
def g:S 1 ; def i:S "1" ; g eq i              → true       (a number and a String)
def e:S 0.0 ; def f:S -0.0 ; e eq f           → false      (`0.0 eq -0.0` is true)
def c:S 10 ; def d:S 9 ; c cmp d              → -1         (10 before 9, as text)
                          c lt d              → true
                          sort [c d]          → 10 first
def N (refine Number) ; def j:N 10 ; def k:N 9 ; j cmp k   → 1   (under Number: as numbers)
```

Under `refine Any` the same two values are not equal at all — not to
another holding the same, and not to themselves (`def T (refine Any) ;
def c:T 10 ; c eq c` is `false`): no arm of the equality reads a value
that is no scalar, no container and no function. They are still ordered
by their dump.

`core/spec/divergent.tsv` pins both ("under a newtype of Scalar two
values are equal where they print alike", "under a newtype of Any a
value is equal to nothing"), and the Lean specification states them
(`spec/Boru/Core/Equal.lean` `scalarFamilyEqual`, its last arm, and
`exactEqual`; `spec/Boru/Core/Compare.lean` `compareValues`, the
`Scalar` arm; `Theorems/Equal.lean`
`nur506_under_a_newtype_of_scalar_values_are_compared_by_their_print`).

**Proposed verdict:** resolve by fix — two values of one newtype are
compared as their payloads are (the family rule of the payload's own
leaf, and across families not equal and ordered by rank), under
`Scalar` and under `Any` alike; the dump is never an equality. With
NUR428 fixed it follows.

---

## NUR507 — a bare type under `String`, `Boolean` or `Atom` is equal to the family's zero value {#nur507}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a type equal to a value)

**Rule:** a type is not a value. NUR032 (resolved for numbers): "a bare
numeric type literal (`Integer`, `Float`) is not the value 0" — `0 eq
Integer` is `false`, and "a literal never equals a concrete number"
(`core/go/compare.go` `scalarFamilyEqual`, the number arm's guard).

**Divergence:** the guard was written for the number arm, with the
reasoning that "every other family's literal parent is `Scalar` (so `""
eq String` is already false)". That holds for the BUILTIN literals only.
A type a program defines under `String`, `Boolean` or `Atom` — a newtype,
a named bound — is a bare node whose parent IS in the family, so it
enters that family's by-value arm, where `AsString` / `AsBoolean` /
`AsAtom` fail on it, the error is dropped, and the zero value is
compared:

```
def S (refine String)
S eq ""                 → true
S deq ""                → true
"" eq S                 → true
S eq "a"                → false
def B (refine Boolean)
B eq false              → true
B eq true               → false
def Short (String lte "m")
Short eq ""             → true
String eq ""            → false      (the builtin: its parent is Scalar)
Boolean eq false        → false
def N (refine Integer)
N eq 0                  → false      (the number arm's guard)
```

So a type is equal to a value — and, for a bound, to a value outside its
own bounds; `S eq (the empty string tagged S)` is `true`, a type equal to
one of its members. The ORDER does not agree: `S cmp ""` is `-1` (every
comparer puts a bare type before a value), so the two are `eq` and do
not tie.

`core/spec/divergent.tsv` pins it ("a bare type under String, Boolean or
Atom is read as the family's zero"), and the Lean specification states
it (`spec/Boru/Core/Equal.lean` `scalarFamilyEqual`;
`Theorems/Equal.lean`
`nur507_a_bare_type_under_a_scalar_family_is_its_zero`).

**Proposed verdict:** resolve by fix — the guard belongs to every arm of
`scalarFamilyEqual` (one test at its head: a bare type on either side is
equal only to the same type), which is NUR032's own rule.

---

## NUR508 — an enumeration that holds a list or a map is sorted and deduplicated {#nur508}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a declared order lost)

**Rule:** an enumeration is its members in the order they were declared
(`core/go/value.go`, at `NewDisjunct`: "NewEnum also preserves order — an
enum's member order is" its own; `core/go/resolve.go`: "An Enum keeps the
order it was declared in"). And equality compares values: two values that
differ are not equal.

**Divergence:** `resolveWordsDeep` (core/go/resolve.go) leaves an Enum as
it stands only when no alternative "changed", and asks `ExactEqual` of
each alternative and its resolved self. For a scalar, a type, a word that
resolves to itself, that is the value. For a plain list or map it is
CONTAINER IDENTITY — and resolution rebuilds a list (`NewList(resolved)`)
whatever it holds, so a container alternative has always "changed" (an
EMPTY list aside: every empty list is the same container, so `enum [c b
a []]` keeps its order where `enum [c b a {}]` does not). The
enumeration is then handed to `SimplifyDisjunctAlts`, which sorts it and
drops its repeats, and keeps its `Enum` tag:

```
enum [c b a]                              → c tor b tor a
enum [c b a {k:1}]                        → a tor b tor c tor {k:1}
enum [2 1 2]                              → 2 tor 1 tor 2
enum [2 [9] 1 2]                          → 1 tor 2 tor [9]
(enum [c b a]) eq (enum [a b c])          → false
(enum [c b a [9]]) eq (enum [a b c [9]])  → true
```

A TYPED list among the alternatives does not do it — `ExactEqual` reads a
typed container's child constraint and nothing else (NUR393), so it is
"unchanged":

```
run enumq [q [: Integer 1 ] 2 1 2 ]       [:Integer 1] tor 2 tor 1 tor 2      (core/spec notation)
```

A NaN does it too (found 2026-11-29, with the Float rows): `ExactEqual`
has a NaN equal to nothing, itself included, so an alternative that is a
NaN has always "changed" —

```
enum [2 inf 1]                            → 2 tor inf tor 1
enum [2 nan 1]                            → 1 tor 2 tor nan
enum [2 nan 1 nan 2]                      → 1 tor 2 tor nan
(enum [c nan a]) eq (enum [a nan c])      → true
(enum [c inf a]) eq (enum [a inf c])      → false
```

— and `core/spec/divergent.tsv` pins it ("one that holds a NaN is
SORTED"; `Unify.lean` `equalToItself`, `Theorems/Float.lean`
`nur508_an_enumeration_that_holds_a_nan_is_reduced`).

The same accident NUR385 removed for a plain union (which is now reduced
whenever it is not canonical, changed or not) is what still decides it
for an enumeration, in the other direction: there the rule is "never
reduce", and the container's identity breaks it.

A second thing the corpus shows, measured through the core/spec notation
only (the shipped `tor` takes an enumeration apart and sorts, so no
shipped spelling was found): a union that NAMES an enumeration holds it
as one alternative and prints it with no grouping, so the print can show
a value twice or out of order —

```
run ; typeq One ( enumq [q 5 ] ) ; d( One 5 )              5 tor 5
run ; typeq E ( enumq [q 2 1 2 ] ) ; d( E 5 )              5 tor 2 tor 1 tor 2
run ; typeq Color ( enumq [q red green blue ] ) ; d( Color red/q )
                                                           red tor red tor green tor blue
```

— which does not read back as the value it prints (ADR-015).

`core/spec` pins both (`dispatch.tsv` "an enumeration that holds a
container is reduced", in all three runners — core/ts follows core/go;
`divergent.tsv` "a named enumeration as a union's alternative"), and the
Lean specification states them (`spec/Boru/Core/Unify.lean`
`resolveWordsDeepWith`, the enumeration arm; `Theorems/Enum.lean`
`nur508_an_enumeration_that_holds_a_container_is_reduced`,
`a_union_prints_a_named_enumeration_with_no_grouping`).

**Proposed verdict:** resolve by fix — an enumeration's alternatives are
resolved in place and never reordered or deduplicated (the "changed"
test has no say in it); and a union that takes an enumeration either
takes its alternatives, as it does a named union's, or prints it
grouped.

---

## NUR509 — the `Node` type admits a list and a map and not an XML element {#nur509}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a member refused by its own supertype)

**Rule:** membership follows the lattice. `core/go/unify.go`, at the
`Node` literal's arm: "`{} is Map` is true and Map is a child of Node, so
`{} is Node` must be true too" — the arm exists so that the abstract
family root does not break "lattice transitivity". `Node/Xml` is a child
of `Node` (`core/go/typetable.go`).

**Divergence:** that arm hands a map shape to the map family and a list
shape to the list family, lets a narrower node-family TYPE through, and
refuses everything else — "Node type literal needs a node-family value".
An XML element is a node-family value, and is neither shape:

```
[1] unify Node          → [1]
{a:1} unify Node        → {a: 1}
<p/> unify Node         → unify-fail
<p/> is Node            → false
<p/> is Xml             → true
<p/> unify Any          → <p/>
def f fn [[n:Node] [Any] ["took"]] ; f <p/>     → took
```

So `is` and `unify` say an element is not a `Node`, and a parameter
typed `Node` takes one: the slot asks the lattice (`ConformsTo`), the
other two ask the arm. The same two-answers shape as NUR427.

`core/spec/dispatch.tsv` pins it ("an XML element under the unifier", in
all three runners), and the Lean specification states it
(`Theorems/Xml.lean` `nur509_the_node_type_refuses_an_element`).

**Proposed verdict:** resolve by fix — the `Node` arm admits any value
whose type is under `Node` (an XML element as it is; the list and map
families keep their own rules), so `is`, `unify` and a slot agree.

---

## NUR510 — the type `Xml` sorts after its own elements {#nur510}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (an order)

**Rule:** a bare type sorts before every value of its family
(design/TYPE-ORDERING.10.md, "Type-literal-first rule": `Integer cmp 0 →
-1`, `String cmp '' → -1`, `Atom cmp foo/q → -1`, "Path literal < every
concrete path"; `core/go/CLAUDE.md`, "Comparison & Ordering").

**Divergence:** the rule is a preamble of each family COMPARER, and the
`Node` branch has none. A type and a value at one node there fall
through the cascade to its last stage — size, then the canonical text of
the two. For `List` and `Map` the text happens to fall the right way
(`L` is before `[`, `M` before `{`); for `Xml` it does not (`X` is after
`<`):

```
Integer tcmp 0          → -1
List tcmp []            → -1
Map tcmp {}             → -1
Xml tcmp <p/>           → 1
sort [<p/> Xml]         → the element first, the type last
sort [[] List]          → the type first
```

So among the lattice's types `Xml` alone sorts after its values, and the
`List` and `Map` answers are an accident of two letters rather than a
rule (a type renamed, or a value whose print begins with a letter before
its type's, would move).

`core/spec/dispatch.tsv` pins it ("an XML element in the total order",
in all three runners — core/ts follows core/go), and the Lean
specification states it (`Theorems/Xml.lean`
`nur510_the_type_xml_sorts_after_its_elements`).

**Proposed verdict:** resolve by fix — the type-first test runs once, at
the head of `compareValuesClassified`, for any pair of a bare type and a
value of that type, so no family depends on having a comparer for it.

---

## NUR511 — an XML skeleton that holds a nested element is equal only to itself {#nur511}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (two equal values found unequal)

**Rule:** equality is structural — two values that are written the same
and hold the same are equal (NUR394's rule; ADR-015). Two interpolated
strings written the same are (`unifyq [q i( 'a' p( 5 ) ) ] [q i( 'a' p( 5
) ) ]` is `true`), and so are two XML skeletons with no nested element.

**Divergence:** no arm of `valuesEqualDefault` (core/go/equal.go) knows an
XML skeleton, so two of them reach its last arm, which compares
`fmt.Sprintf("%v", payload)` of each. An `XmlTmpl`'s nested child is a
POINTER (`XmlCren.Child *XmlTmpl`), and `%v` prints a pointer as its
address. So the print of a skeleton with a nested element is different
for every skeleton the parser made, whatever it holds:

```
def x 5
(quote [<p>${x}</p>]) unify (quote [<p>${x}</p>])              → [interp-xml(<p>${word(x)}</p>)]
(quote [<p><b/>${x}</p>]) unify (quote [<p><b/>${x}</p>])      → unify-fail
def l (quote [<p><b/>${x}</p>]) ; l unify l                    → [interp-xml(<p><b/>${word(x)}</p>)]
run d( x( p x( b ) p( 5 ) ) x( p x( b ) p( 5 ) ) )             <p><b/>${5}</p> tor <p><b/>${5}</p>     (core/spec notation: one alternative, twice)
run d( x( p p( 5 ) ) x( p p( 5 ) ) )                           <p>${5}</p>
```

The same last arm is what NUR394 and NUR449 record for a disjunct (two
that PRINT alike are one); here it errs the other way, because the print
is not a function of the value.

core/ts compares two skeletons as they are written and has them equal.
The Lean specification states the kernel's answer: each skeleton the
notation writes carries an identity, as a function does, and a nested
one is compared by it (`spec/Boru/Core/Compare.lean` `sameValue`,
`sameKids`; `Theorems/Xml.lean`
`nur511_a_skeleton_with_a_nested_element_is_equal_only_to_itself`).
`core/spec/divergent.tsv` pins it ("a skeleton that holds a nested
element is equal only to itself").

**Proposed verdict:** resolve by fix — `valuesEqualDefault` gets an arm
for a skeleton that compares it part for part (as `canonXmlTmpl` walks
it), and its last arm never formats a payload that can hold a pointer.

---

## NUR512 — a bounded scalar's membership is the total order's, not the comparison's {#nur512}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a member the type's own words exclude)

**Rule:** `T gt b` is the type of the values `v` of `T` for which `v gt
b` holds, and likewise `gte`, `lt`, `lte` and `between` — the type is
written in the comparison vocabulary and prints in it (`(Float gt 1.5)`).
The relationals are IEEE's: every comparison with a NaN is false, and
the two zeros are equal (the accepted split of NUR024 — `cmp` and `sort`
use the total order, `lt`/`gt`/`eq` the mathematical one).

**Divergence:** `depBoundCheck` (core/go/depscalar.go) asks
`CompareValues` — the TOTAL order, where a NaN is above everything and
the negative zero is below the positive one. So membership and the
comparison disagree exactly where the two orders do:

```
nan gt 1.5                                        → false
def Hi (Float gt 1.5) ; nan is Hi                 → true
def Hi (Float gt 1.5) ; def x:Hi nan ; x          → nan
def f fn [[n:(Float gt 1.5)] [String] ["big"]] ; f nan   → big
nan gte -inf                                      → false
def A (Float gte -inf) ; nan is A                 → true
nan lte inf                                       → false      (agrees: no `lt`, `lte` or range has a NaN)
-0.0 gte 0.0                                      → true
def NonNeg (Float gte 0.0) ; -0.0 is NonNeg       → false
def NonNeg (Float gte 0.0) ; def x:NonNeg -0.0    → type_error
-0.0 lt 0.0                                       → false
def Neg (Float lt 0.0) ; -0.0 is Neg              → true
```

The constructors use the same order for the bounds themselves, so
`between -0.0 0.0 Float` is a range of two values and `between 0.0 -0.0
Float` is `Never`; and nothing is a member of `Float gt nan`.

`core/spec/divergent.tsv` pins it ("A NaN is a member of every `gt`",
"THE NEGATIVE ZERO is a member of `lt 0.0`"), and the Lean specification
states it as the kernel has it (`spec/Boru/Core/Unify.lean` `boundHolds`,
which asks the model's total order; `Theorems/Float.lean`
`nur512_a_bounded_scalars_membership_is_the_total_orders`).

**Proposed verdict:** resolve by fix — a bound is checked with the
relational it is written with (`depBoundCheck` asks the numeric
comparer's IEEE answer for a number: a NaN is a member of no bounded
type, and the two zeros are one bound), leaving the total order to
`cmp`, `sort` and the canonical order of bounds.

---

## NUR513 — `make Number` of a text is always an Integer {#nur513}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a fraction lost)

**Rule:** `make T v` builds the value of `T` that `v` denotes; a value
already of `T` is itself. `1.5` is a Number: `make Number 1.5` is `1.5`,
and `make Float "1.5"` is `1.5`.

**Divergence:** `MakeConvert` (core/go/core_make.go) has one arm for a
target under `Float` and one for "`Number` or `Integer`", and the second
is the Integer conversion: `strconv.ParseInt`, and failing that
`strconv.ParseFloat` cut with `int64(f)`. So a text made a `Number` is
cut to a whole number whatever it names:

```
make Number "7"                          → 7
make Number "1.5"                        → 1
(make Number "1.5") is Integer           → true
make Number 1.5                          → 1.5
make Float "1.5"                         → 1.5
make Number "1e3"                        → 1000
def M (refine Number) ; make M "7.5"     → M({7})
def M (refine Number) ; make M 7.5       → M({7.5})
```

(A text with no whole part within sixty-four bits — `"inf"`, `"1e30"` —
goes the way NUR452 records.)

`core/spec/divergent.tsv` pins it ("ALWAYS an Integer"), and the Lean
specification states it as the kernel has it (`spec/Boru/Core/Make.lean`
`convert`; `Theorems/Float.lean`
`nur513_make_number_of_a_text_is_always_an_integer`).

**Proposed verdict:** resolve by fix — a text made a `Number` (and a
newtype of it) is the Integer its digits name where it is a plain
integer, and otherwise the Float it reads as; only a target under
`Integer` cuts.

---

## NUR514 — a value of a predicate type is printed by the debug print {#nur514}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a print that is not source)

**Rule:** ADR-015 — `canon` always round-trips: an atom prints `name/q`,
a string in the quotes and with the escapes that read back as it. A
value under a newtype of its own family prints as its payload does
(`def A (refine Atom) ; def x:A foo/q ; canon [x]` is `[foo/q]`).

**Divergence:** `CanonValue` (core/go/canon.go) first walks up from the
value's type looking for a user type whose Behavior is not the default
and does not declare that it delegates its format, and prints through
that Behavior's `Format` — the engine's debug print — when it finds one.
A member type built in Go says it delegates (`MemberUnifier
.FormatDelegate`, "which would drop family-specific source forms such
as an Atom subtype's `/q` suffix"); a declared predicate's type does
not. So a value bound under a predicate type prints as the debug print
has its payload, which for an atom and for a string that needs an
escape is not source:

```
def Pa fnpred a:Atom [a] ; def x:Pa foo/q ; canon [x foo/q]   → [foo foo/q]     (the first reads back as a word)
def Ps fnpred a:String [a] ; def x:Ps "it's" ; canon x        → 'it's'          (does not parse)
canon "it's"                                                  → "it's"
def Ps fnpred a:String [a] ; def x:Ps "a\nb" ; canon [x]      → ['a⏎b']         (a raw line break)
canon ["a\nb"]                                                → ['a\nb']
def Pi fnpred a:Integer [a] ; def x:Pi 5 ; canon [x]          → [5]             (a number's two prints agree)
```

A number, a Boolean and a string with nothing to escape print the same
both ways, which is why it went unseen.

The Lean specification does not state the two prints that differ: its
fixture's typed bind answers `unmodelled` for an atom, and for a String
that needs an escape, tagged with a predicate type
(`spec/Boru/Corespec/Fixture.lean` `tagq`).

**Proposed verdict:** resolve by fix — the predicate type's Behavior
declares that it delegates its format, as a member type's does, so a
value under it prints by its lattice family.

---

## NUR515 — a Resource instance unifies with `Entity`, and a typed container makes it one {#nur515}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a value of the wrong type)

**Rule:** a value unifies with a type it is a member of, and the meet is
the value: `5 unify Integer` is `5`, `5 unify String` fails. An instance
of `Resource` is no `Entity` — `(make Resource {kind:"k"}) is Entity` is
`false`, and a parameter `e:Entity` refuses it.

**Divergence:** `unifySameOrSubtype` (core/go/unify.go) compares
payloads only when the two types are equal; where one type is strictly
under the other it answers the narrower side without looking at either
(NUR426, which records it for a value tagged with a newtype). A scalar
never has a type under its own. A Resource instance does — `Entity` —
so against the type `Entity` the arm answers `Entity`:

```
def r (make Resource {kind:"k"})
r is Entity                                       → false
def f fn [[e:Entity] [String] ["ent"]] ; f r      → signature_error
r unify Entity                                    → Entity true        (the TYPE)
r unify (tnot Entity)                             → unify-fail         (though r is in the complement)
def e:Entity r ; e                                → Entity             (the typed bind binds the type)
```

A typed container undoes the swap to a type by RETAGGING the element it
was handed (`reparentSwappedElem` → `MintRetagged`, written for a plain
value narrowed into a newtype). For a Resource under `[:Entity]` that
builds the same instance — the Resource's schema, its one field, its
field map — at `Entity`'s node:

```
def x:[:Entity] [r] ; x                           → [Resource{kind:'k'}]
def x:[:Entity] [r] ; typeof x.0                  → Entity
def x:[:Entity] [r] ; x.0 is Entity               → true
def x:[:Entity] [r] ; f x.0                       → ent                (an Entity with no `spec`, no `entity`)
def x:[:Entity] [r] ; [(x.0 eq r) (x.0 deq r)]    → [true false]       (the one instance, not deeply equal to itself)
def x:[:Entity] [r] ; x.0 tcmp r                  → 1
def x:{:Entity} {a:r} ; x.a is Entity             → true
```

So a typed container launders a value into a type it was never made as,
and the result is `eq` to its source while `deq` says they differ. A
record's field of `Entity` refuses the same Resource (`unsupported`: the
builtin field asks the lattice), and so do a slot and a return.

`core/spec/divergent.tsv` pins it ("A RESOURCE MEETS `Entity`", "A TYPED
LIST of `Entity` takes a Resource"), and the Lean specification states
it as the kernel has it (`spec/Boru/Core/Unify.lean`
`unifySameOrSubtype`, `retagNarrowed`; `Theorems/Resource.lean`
`nur515_a_resource_meets_the_type_under_it`).

**Proposed verdict:** resolve by fix, with NUR426 — the subtype arm is
for two TYPES, and for a value against a type ABOVE its own; a concrete
value has no meet with a type strictly under its type. Then
`reparentSwappedElem` never sees an instance.

---

## NUR516 — the typed bind under a newtype takes a type {#nur516}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a node of two minds)

**Rule:** `def x:S v`, for a newtype `S` of `T`, tags a VALUE of `T`
with `S` (`core/go/CLAUDE.md`, "Refine matching": "construct one with
`def x:Pos 42`"). A type at or above `T` is no `S`: with `def Pos (refine
Integer)`, `Any is Pos` and `Integer is Pos` are `false`, and a parameter
`n:Pos` refuses `Any`.

**Divergence:** basic's `defTypedHandler` admits the body by UNIFYING it
with the newtype's builtin base, and then retags the body
(`MintRetagged`). Two types unify whenever one is under the other, so a
type at or above the base passes — and it is the type literal that is
retagged: a datum that keeps the type's own identity and print, under
the newtype as its parent.

```
def Pos (refine Integer)
def x:Pos Any ; x                          → Any
def x:Pos Any ; typeof x                   → Pos
def x:Pos Any ; x is Pos                   → true
def x:Pos Any ; "s" is x                   → true        (it is `Any` to `is`)
def x:Pos Number ; [(5 is x) (1.5 is x)]   → [true true]
def x:Pos Integer ; [(5 is x) ("s" is x)]  → [true false]
def x:Pos String                           → type_error  (no meet with Integer)
def F (refine Float) ; def x:F Float ; [(typeof x) (x is F) (x eq Float)]   → [F true false]
def F (refine Float) ; def x:F (Float gt 1.5) ; x                           → (F gt 1.5)
```

A union handed the same way is NUR423's zero (`def x:Pos (Integer tor
String) ; x` is `0`).

`make` over a newtype does the same to a type under its base, by the
same retag (`MakeScalarHandler`, `MakeHandler`: "cast v to the BASE type
if needed, then tag the result" — a type whose parent conforms to the
base needs no cast):

```
def M (refine Number) ; def Pos (refine Integer)
make M Pos                 → Pos
typeof (make M Pos)        → M
make Pos Integer           → type_error       (Integer's parent is Number, not under Integer: its NAME is converted)
```

The Lean specification does not state it: its fixture's typed bind
answers `unmodelled` for a type tagged with a newtype
(`spec/Boru/Corespec/Fixture.lean` `tagq`).

**Proposed verdict:** resolve by fix — the typed bind under a newtype
requires a concrete value; a type, like a value of another type, is the
`type_error` "does not unify with declared type".

---

## NUR517 — `make` with an options map exchanges the target and a source that is a type {#nur517}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (another value) or loud (`type_error`), by the pair

**Rule:** `make T v opts` is `make T v` under options: an option that
means nothing to the target changes nothing (`make Integer "7" {}` is
`7`, as `make Integer "7"` is).

**Divergence:** the three-operand handler (`MakeWithOpts`,
core/go/core_make.go) sorts its operands — the first that looks like a
type is the target, the next the source — and makes a class and a record
itself. Everything else it hands to the general dispatcher as
`MakeHandler([srcVal, targetVal])`: the SOURCE first. `MakeHandler`
takes its first operand for the target unless that one does not look
like a type and the second does. So a source that is itself a type
becomes the target, and the target the source:

```
make Integer String        → type_error: cannot convert "String" to number
make Integer String {}     → Integer                (the String: `make String Integer`)
make String Integer        → Integer
make String Integer {}     → type_error: cannot convert "String" to number
```

`core/spec/divergent.tsv` pins it ("WITH AN OPTIONS MAP the roles are
exchanged"), and the Lean specification states it as the kernel has it
(`spec/Boru/Core/Generic.lean` `makeWithOpts`; `Theorems/MakeWord.lean`
`nur517_with_options_a_type_as_the_source_changes_roles`).

**Proposed verdict:** resolve by fix — `MakeWithOpts` has sorted the
operands already: it calls the general path with the target first and
says so (a variant of `MakeHandler` that does not re-sort).

---

## NUR518 — `make` of a resource type is refused once an options map is added {#nur518}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · loud (a plain error with an empty value in it)

**Rule:** every type `make` constructs takes the options form: `make C
{a:5} {}` makes the class's instance, `make R {a:1} {base:true}` the
record's, and a table and an options type go through it too.

**Divergence:** `MakeWithOpts` asks of each operand whether it looks
like a type AFTER resolving it (`isTypeLike(ResolveTypeLiteralDef(a))`).
A class's name resolves to its `ClassTypeInfo`, which `isTypeLike`
lists. `Resource` and `Entity` resolve to a `ResourceTypeInfo`, which it
does not — the list was not extended when the resource payload was split
from the class's. So the type is filed as the SOURCE, the field map as
the options, and the options map then overwrites it; no target is
found, and the general dispatcher is handed the type and an empty
value:

```
make Resource {kind:"k"}                          → Resource{kind:'k'}
make Resource {kind:"k"} {}                       → error: make: resource values must be a map, got
make Entity {kind:"k" spec:"s" entity:"e"} {}     → error: make: resource values must be a map, got
```

`core/spec/divergent.tsv` pins it ("WITH AN OPTIONS MAP it is refused"),
and the Lean specification states it as the kernel has it
(`spec/Boru/Core/Make.lean` `isResourceSchema`, `Generic.lean`
`makeWithOpts`; `Theorems/MakeWord.lean`
`nur518_with_options_a_resource_type_is_read_as_the_source`).

**Proposed verdict:** resolve by fix — `isTypeLike` lists
`IsResourceType`, beside `IsClassType`.

---

## NUR519 — in `make` with an options map a root type is replaced by the next operand {#nur519}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · loud (a plain error) where the two-operand form answers

**Rule:** `core/go/CLAUDE.md`, "No Zero-Value Overload": "A struct field
MUST NOT use the Go zero value … to mean both 'the author omitted this'
AND a valid explicit value." And `make String None` is the String
`None`, `make String Any` the String `Any`.

**Divergence:** `MakeWithOpts` keeps its three operands in three
`Value`s and asks "not found yet" as `targetVal.Parent().Equal(nil)` and
`srcVal.Parent().Equal(nil)` — the zero Value has a nil parent. So does
a ROOT type: `Any`, `None`, `Never`. A root filed as the target is
therefore replaced by the next operand that looks like a type, and a
root filed as the source by the next operand of any kind — which is the
options map, leaving no options:

```
make String None           → None                   (the String)
make String None {}        → error: make: options must be a map, got
make String Any {}         → error: make: options must be a map, got
make Integer Any {}        → error: make: options must be a map, got
make Any Integer {}        → error: make: options must be a map, got     (`Integer` replaced `Any` as the target; the map is the source)
make None None {}          → error: make: options must be a map, got
make Any 5 {}              → 5                      (nothing replaces the root: a 5 is no type)
```

`core/spec/divergent.tsv` pins it ("a ROOT type … is replaced by the
operand after it"), and the Lean specification states it as the kernel
has it (`spec/Boru/Core/Generic.lean` `makeWithOpts`, its `unset`;
`Theorems/MakeWord.lean` `nur519_with_options_a_root_type_is_replaced`).

**Proposed verdict:** resolve by fix — the three operands are found with
explicit flags (or indices), not by reading a parent off a Value.

---

## NUR520 — a parameter of `Map` takes a generic record schema {#nur520}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a type where a map was asked for)

**Rule:** a parameter of type `T` takes the values that are of `T` —
`core/go/CLAUDE.md`, "Refine matching": one predicate, `v.Is(t)`,
"applied symmetrically at every boundary". A type is no map: a parameter
`m:Map` refuses `Integer`, a class, and a generic class schema; and `Gr
is Map` is `false`.

**Divergence:** `SigTypeMatches` (core/go/signature.go) ends with an arm
for the check pass — "An Options / Record value matches a Map- or
Node-family slot … this aligns the check-mode carrier with [the
runtime]":

```go
if t != nil && TMap.ConformsTo(t) && v.Parent() != nil &&
	(v.Parent().ConformsTo(TOptions) || v.Parent().ConformsTo(TRecord)) {
	return true
}
```

It is not limited to carriers. At run time a record or options VALUE has
`Map` for its parent and never reaches it; what does have a parent under
`Record` is a bare type node — a generic record schema a program named,
which the installer mints under `Ideal/Record`. So that type is taken
wherever a map is:

```
def Gr gen [T] refine Record [{a:T}]
def h fn [[m:Map] [String] ["map"]] ; h Gr      → map
def h fn [[m:Node] [String] ["node"]] ; h Gr    → node
Gr is Map                                       → false
Gr unify Map                                    → unify-fail
size Gr                                         → 0
keys Gr                                         → keys_error: expected a concrete map      (the handler was reached)
make Integer "7" Gr                             → error: make: options must be a map, got Gr
def Gb gen [T] class {value:T} ; h Gb           → signature_error
```

Found by the specification's differential fuzzer once `make` was
registered with its six signatures: the schema was taken for the options
map of the three-operand form. `core/spec/divergent.tsv` pins it ("A
SLOT OF `Map` takes the schema"), and the Lean specification states it
as the kernel has it (`spec/Boru/Core/Match.lean`
`recordFamilyAtMapSlot`; `Theorems/MakeWord.lean`
`nur520_a_map_slot_takes_a_generic_record_schema`).

**Proposed verdict:** resolve by fix — the arm asks for a carrier
(`v.Carrier()`), which is what its comment describes.

---

## NUR521 — the unifier hands out an options type's own mutable default {#nur521}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (one container shared by every map the type completes, and by the type)

**Rule:** a default that is mutable is handed out FRESH. `core/go`
`FreshenDefault` (core_make.go) says why — "every instance gets its own
FlexList / FlexMap / Array / Store / instance rather than all instances
aliasing the single schema value (the Python mutable-default trap,
silent until two instances cross-talk)" — and `FillConcreteOptionDefaults`
(unify_options.go) applies it to an options type: "injecting the schema's
exact Value would let one caller's `set` leak into later calls and into
the schema itself". `make` of a class, `make` of a resource, and an
argument at a parameter of an options type all freshen.

**Divergence:** the unifier's own options arm (`unifyOptionsFamily`) fills
a field the map leaves out with `optionsDefault(optVal)` — the type's
value, not a fresh one:

```
def f (flex [1])
def O (make Options {a:f})
(((O unify {}) drop) get a/q) eq f                     → true
def m ((O unify {}) drop)  push 2 (m get a/q)  drop f  → [1 2]      (the schema's default was written)
((O unify {}) drop)                                    → {a:[1 2]}
def h fn [[o:O] [Any] [o]]
((h {}) get a/q) eq f                                  → false      (a parameter of O hands out a copy)
def K (class {a:f})  ((make K {}) get a/q) eq f        → false
```

So the `is`/`unify`/typed-bind path and the parameter path complete the
same map differently, and only one of them keeps the trap shut.
`core/spec/divergent.tsv` pins it ("A DEFAULT THE UNIFIER FILLS IN IS
THE TYPE'S OWN VALUE"), and the Lean specification states it as the
kernel has it (`spec/Boru/Core/Unify.lean` `optionsFill`, against
`Flex.lean` `fillOptions`; `Theorems/Flex.lean`
`an_options_type_reads_a_flexible_map`).

**Proposed verdict:** resolve by fix — `unifyOptionsFamily` fills with
`FreshenDefault(defVal)`, as `FillConcreteOptionDefaults` does.

---

## NUR522 — `FlexList` and `List` have no meet {#nur522}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · loud (`unify` fails) where the lattice has an answer

**Rule:** two types meet at the narrower where one is under the other:
`Integer unify Number` is `Integer`; `unify.go` says of the Node family
"Node vs a narrower node-family type literal (Map, List, FlexMap,
FlexList, …) — the narrower literal wins". `FlexList` is under `List`
(`FlexList is List` is `true`, `(flex []) is List` is `true`).

**Divergence:** `unifyFlexLiteral` (core/go/unify_fold.go) treats the
flexible type literal as a newtype "that unifies ONLY with a concrete
value of that same flex type (or another such literal)", and it is asked
before the family's own literal rule — so the type directly above it is
refused, while `Node`, two levels up, is answered:

```
FlexList is List          → true
FlexList unify List       → ~unify-fail false
List unify FlexList       → ~unify-fail false
FlexMap unify Map         → ~unify-fail false
FlexList unify Node       → FlexList true
Integer unify Number      → Integer true
```

A union that names `List` has no alternative for `FlexList` either
(`FlexList unify (List tor Integer)` fails). Refusing a PLAIN list is
the newtype rule the comment states and is not this record; refusing
the type above is. `core/spec/unify.tsv` pins it — the three runners
agree — and the Lean specification states it as the kernel has it
(`spec/Boru/Core/Unify.lean`, the flexible arms of `unifyInner`;
`Theorems/Flex.lean` `the_flexible_types_are_nominal`).

**Proposed verdict:** resolve by fix — a flexible type literal against
a type literal above it is the flexible one, as every other pair is.

---

## NUR523 — the kind of container the unifier hands back for a flexible one depends on the arm {#nur523}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a mutable container becomes an immutable one, or another mutable one)

**Rule:** the shipped corpus states what unification makes of a
flexible container: "unify output is a plain node (by design)"
(`lang/spec/flex.tsv` §10, `(flex [1 2]) unify [1 2]` → `[1 2]`).

**Divergence:** that holds where the two are met member by member as
containers, and not where the other side is a TYPED container
(`unifyTypedListWithConcrete`, `IsFlexList(concrete)` → `NewFlexList`),
nor where it is a bare type (the value is handed back):

```
def f (flex [1 2])
typeof ((f unify [1 2]) drop)            → List
typeof ((f unify [Integer Integer]) drop)→ List
typeof ((f unify [:Integer]) drop)       → FlexList
(f unify [:Integer]) drop eq f           → false        (a new flexible list)
(f unify List) drop eq f                 → true         (the very container)
def g (flex {a:1})
typeof ((g unify {a:Integer}) drop)      → Map
typeof ((g unify {:Integer}) drop)       → FlexMap
```

So a typed bind, a `case` arm or an `is` over a flexible container hands
on a container whose mutability and identity depend on how the type was
written. (A list met with itself is not itself — `def l [1 2] (l unify
l) drop eq l` is `false` — for a plain list too; that is not this
record.) `core/spec/divergent.tsv` pins it, and the Lean specification
states it as the kernel has it (`spec/Boru/Core/Unify.lean`, the
flexible arms of `unifyInner`; `Theorems/Flex.lean`
`nur523_the_unifiers_answer_depends_on_the_arm`).

`is` shows the plain arms as a no (measured 2026-12-04, against the
CLI): it answers false where the unification hands back a container of
another type than the value, so a flexible container met member by
member is not a member of the type it meets — nor of itself — where a
plain one is:

```
def f (flex [1 2])
f is f                   → false
f is [Integer Integer]   → false
f is [:Integer]          → true
f is List                → true
def g (flex {a:1})
g is {a:Integer}         → false
g is {:Integer}          → true
def l [1 2]
l is l                   → true
```

**Proposed verdict:** ruling needed — one answer for a flexible
container met with a container: plain everywhere (the corpus's
"by design"), or flexible everywhere; and with it what `is` answers
for a flexible container (`f is f` is `false` today).

---

## NUR524 — a newtype child tags a plain list's members at a parameter and not a flexible list's {#nur524}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · loud inside the body (a slot of the child refuses the member)

**Rule:** an argument at a typed-container parameter is its meet with
the parameter (`RetagTypedContainerArgs`): a plain `[1]` handed to
`m:[:Pos]` binds a list whose `1` is a `Pos`, so the body can hand it to
a slot of `Pos`. `RetagTypedContainerValue` (core_helpers.go) justifies
skipping that for a flexible container: "Dispatch has already
element-checked the arg …, so its elements conform; no re-validate, no
rebuild."

**Divergence:** for a newtype child the premise is false: dispatch
admitted the member by UNIFYING it with the child — which tags it — and
then binds the untagged original. So the parameter admits a member the
body cannot use as what the parameter says it is:

```
def Pos (refine Integer)
def h fn [[m:[:Pos]] [Any] [typeof (m get 0)]]
h [1]                                    → Pos
h (flex [1])                             → Integer
def g fn [[n:Pos] [Any] ["pos"]]
def h2 fn [[m:[:Pos]] [Any] [g (m get 0)]]
h2 (flex [1])                            → error: cannot call `g` — no signature matches the arguments
typeof ((([:Pos] unify (flex [1])) drop) get 0)   → Pos      (the unifier tags them)
def hm fn [[m:{:Pos}] [Any] [typeof (m get a/q)]]
hm (flex {a:1})                          → Integer
hm {a:1}                                 → Pos
```

`core/spec/divergent.tsv` pins it, and the Lean specification states it
as the kernel has it (`spec/Boru/Core/Engine.lean`, the typed-container
slot arm, which meets only a plain container; `Theorems/Flex.lean`
`a_slot_binds_the_very_container`).

**Proposed verdict:** ruling needed — either the flexible container is
retagged in place member by member (it is the caller's container, and a
write into it would then be enforced against the child), or a member
the child would tag is refused at the slot.

---

## NUR525 — `make` with an options map converts nothing {#nur525}

**Status:** Pending · **Recorded:** 2026-11-29 · measured through the shipped words · silent (a flexible container where an immutable one was asked for) and loud (`unsupported`) the other way

**Rule:** `make List v` and `make Map v` are the conversion to an
immutable node, `make FlexList v` and `make FlexMap v` a fresh mutable
copy (`MakeNodeHandler`, core_flex.go); an options map is options, and
the three-operand form makes what the two-operand form makes.

**Divergence:** `MakeWithOpts` does not reach the Node handler: it hands
any target but a class and a record to the general dispatcher, which
asks only whether the source is already of the target's type — so
nothing is converted:

```
typeof (make List (flex [1]))            → List
typeof (make List (flex [1]) {})         → FlexList     (the flexible list itself)
typeof (make Map (flex {a:1}) {})        → FlexMap
make FlexList [1]                        → [1]          (a flexible list)
make FlexList [1] {}                     → error: make: unsupported target type FlexList
def f (flex [1])
(make FlexList f) eq f                   → false
(make FlexList f {}) eq f                → true
```

It is NUR517–NUR519's family: the options form is a different
dispatcher, and differs. `core/spec/divergent.tsv` pins it, and the Lean
specification states it as the kernel has it (`spec/Boru/Core/Generic.lean`
`makeWithOpts`; `Theorems/Flex.lean`
`nur525_with_options_make_converts_nothing`).

**Proposed verdict:** resolve by fix — `MakeWithOpts` routes a Node
target through `MakeNodeHandler`, as the two-operand dispatch does.

---

## NUR526 — a store's `set` is copy-on-write, and a second write through a nested handle is lost {#nur526}

**Status:** Pending · **Recorded:** 2026-11-30 · measured through the shipped words · silent (a write the program made is not seen, or is lost)

**Rule:** the shipped corpus states the store's write contract
(`lang/spec/edge-containers-2.tsv`): "Store (context) and class instances:
set mutates in place and returns NOTHING". A FlexMap's `set`, the other
in-place write, is seen through the handle written to (`def f (flex {}) f
set a 1 end f` is `{a:1}`).

**Divergence:** a store's `set` is `CowSet` (core/go core_helpers.go): a
NEW layer over the store, propagated up through the stores it is held in,
and the context stack rebound (`UpdateChain`). The handle written through
still names the old layer:

```
def c (context) c set a 1 end c dot a             → error: unknown key: a
def c (context) c set a 1 end (context) dot a     → 1
```

and where the store is NESTED, the rebinding moves only the first write's
new root into the context chain — a second write through the same handle
builds a second new root from the old one, which the first shadows:

```
def v (context dot __sys dot __val)
v set x 1 end v set y 2 end convert Map (context dot __sys dot __val)    → {x:1}
v set x 1 end (context dot __sys dot __val) set y 2 end convert Map …   → {x:1 y:2}
def c (context) c set a 1 end c set b 2 end [(context dot a) (context dot b)]   → [1 2]
```

So whether a write survives depends on whether the store written to is
the context itself or a store inside it, and on whether it was read
again in between. `core/spec/divergent.tsv` pins it ("A HANDLE DOES NOT
SEE ITS OWN WRITE", "A SECOND WRITE THROUGH THE SAME NESTED HANDLE IS
LOST"), and the Lean specification states it as the kernel has it
(`spec/Boru/Core/Store.lean` `cowSet`, `propagate`, `updateChain`;
`Theorems/Store.lean` `nur526_a_write_is_copy_on_write`).

**Proposed verdict:** ruling needed — either the store is a mutable
container (the write lands on the layer the handle names, and every
handle sees it), as the corpus states; or the write is copy-on-write and
the corpus is restated, with the nested case fixed so that a second write
through a stale handle is not shadowed.

---

## NUR529 — a group handed to a word as its argument is not counted against the step limit {#nur529}

**Status:** Pending · **Recorded:** 2026-12-02 · measured on core/go with basic's words, and through the shipped words · silent (the program runs on past the limit a host set)

**Rule:** one limit bounds one evaluation. `Registry.StepLimit` "caps
the interpreter's Run loop", a host sets it to bound a run
(`lang.Options.Steps`, `--options steps:N`), and the error it raises
says what it measured: "evaluation exceeded the step limit of N — the
program ran too long".

**Divergence:** a paren group collected as a word's forward argument is
"a budget scope of its own … its steps are never charged to the run that
collects it" (`core/go/engine.go`, the group's stepping loop: the base
moves up by what the group spent). The same group standing as a
statement is charged. So the limit bounds each scope and not the run:
scopes nest, and a program may take the limit once for every group it
hands to a word. With the limit at 100000 (`echo` a host word of one
forward argument that returns it):

```
for [0 5000000] [ 5 drop ]                                 → evaluation_limit      (40 ms)
for [0 3000] [ for [0 3000] [ 5 drop ] ]                   → evaluation_limit
(for [0 10000] [ 5 drop ] 5)                               → 5                     (one group, under the limit)
for [0 300] [ (for [0 10000] [ 5 drop ] 5) drop ] 7        → evaluation_limit      (the group as a statement)
for [0 300] [ echo (for [0 10000] [ 5 drop ] 5) drop ] 7   → 7                     (4.7 s)
for [0 3000] [ echo (for [0 10000] [ 5 drop ] 5) drop ] 7  → 7                     (46.8 s — some thousand times the limit)
```

Through the shipped words, `boru --options steps:100000 -e 'for [0 3000]
[ print (for [0 10000] [ 5 drop ] 5) ] 7'` runs to the end (46 s) where
the statement form is refused. The scope is deliberate — it keeps what a
sub-engine's own budget once gave a body — and a driven loop's
iteration with a context of its own has the same (`loop.go`
`beginLoopIteration`). What it leaves out is a bound on the run: a host
that sets a limit to stop a script has not stopped this one, and there
is no other bound to set — a run takes no deadline and cannot be
cancelled. (Through the shipped words: with the limit at 100000,
`size (each [ ] (iota 3000000))` is `3000000`.)

**Proposed verdict:** resolve by fix — keep the scopes, and charge every
step to one count for the run as well, with a limit of its own that no
scope restarts.

---

## NUR530 — an unclosed list, map or backtick string is closed for the writer; an unclosed group or quoted string is refused {#nur530}

**Status:** Pending · **Recorded:** 2026-12-02 · measured on parser/go and through the shipped words · silent (a truncated program is run as if it were whole)

**Rule:** one construct, one verdict — a structure's close pairs with
its own open (NUR387), and a structure that is opened and never closed
is malformed wherever it stands (NUR392 holds the group to that).

**Divergence:** the parser refuses two of the five and completes the
other three:

```
(1 2            → syntax_error      unmatched opening parenthesis
'abc            → syntax_error      this string is never closed: 'abc
"abc            → syntax_error      this string is never closed: "abc
[1 2            → [1 2]
{a:1            → {a:1}
[1 [2 {a:3      → [1 [2 {a:3}]]
`ab             → ab
```

The completing is pinned as behaviour (`parser/spec/parse.tsv`, the
rows `[1`, `{a:1` and `[1 2`; `parser/go/grammar.go`, the template's
end-of-source alternate, "unterminated template string (auto-close)"). A file cut short inside a list — a truncated
download, a half-written script — is run as a whole program. And no
reader can ask whether input is unfinished: an interactive prompt cannot
tell `[1 2` from a list the writer means to continue on the next line,
and the refusals carry no mark that sets "unfinished" apart from
"wrong" (`parser/go/parse_error.go` reduces every refusal to
`syntax_error`).

**Proposed verdict:** resolve by fix — refuse all five alike, with a
refusal that says the input ended inside an open structure (which one,
and where it opened), so that a prompt can ask for the rest.

---

## NUR531 — `canon` of a string holding a control character is text the parser refuses {#nur531}

**Status:** Pending · **Recorded:** 2026-12-02 · measured on core/go and through the shipped words · loud on reading back (`syntax_error`), silent on writing (the raw byte goes to the terminal)

**Rule:** ADR-015 — canon always round-trips: the canonical form of a
value is boru the parser reads back to that value.

**Divergence:** `canonString` (`core/go/canon.go`) escapes the
backslash, the single quote, newline, tab and carriage return, and
writes every other character as it is. The parser refuses the other
twenty-nine characters below U+0020 inside a string ("unprintable
character inside a string") and has a spelling for each (`\x1b`,
`\u001b`), which canon does not use:

```
canon 'tab\there nl\nx q\'q'   → 'tab\there nl\nx q\'q'        reads back
canon 'a\x1bb'                 → 'a␛b'  (the escape byte itself)  → syntax_error on reading back
canon 'a\x00b'                 → 'a␀b'  (the NUL byte itself)     → syntax_error on reading back
canon 'a\x7fb\u0085c'          → the bytes themselves             reads back (U+007F to U+009F: the parser takes these)
```

The other renderers write the byte too — the value print (`'a␛b'`, and
`'it's'` for a string holding a quote, which reads back as a string
that is never closed), `print` (the raw text), and the JSON-like print
of a list or map (`FormatValueJSON` writes Go's `"\x1b"` and `"\a"`,
which no JSON reader takes). A value that came from outside the program
— a file, a service's answer — therefore reaches the terminal with its
escape sequences live.

**Proposed verdict:** resolve by fix — canon writes every character the
parser refuses as the escape the parser reads; the value print quotes as
canon does; the JSON print writes JSON.

---

## NUR533 — `convert BigDecimal` reads `NaN` and `Infinity`, which no `0d` literal writes {#nur533}

**Status:** Pending · **Recorded:** 2026-12-03 · measured on the CLI (lang/go) · silent (a value whose canon no parser reads)

**Rule:** one grammar for the numbers of a type — text the `0d` literal
refuses, a conversion from a String refuses (`convert BigInteger 'NaN'`
does) — and ADR-015: `canon v` re-parses to a value `deq` to `v`, for
every value. A BigDecimal is a finite decimal wherever else one is made:
the conversion from a Float refuses a Float that is not ("cannot convert
non-finite Float (nan) to BigDecimal").

**Divergence:** the conversion from a String takes whatever the decimal
library's reader takes (`lang/go/native/native_type.go`,
`apd.NewFromString`):

```
convert BigDecimal 'NaN'                      → 0dNaN          a BigDecimal
convert BigDecimal 'sNaN'                     → 0dsNaN
convert BigDecimal 'inf'                      → 0dInfinity
convert BigDecimal '-Infinity'                → -0dInfinity
0dNaN                                         → [boru/syntax_error]: invalid 0d numeric literal: 0dNaN
canon (convert BigDecimal 'NaN')              → 0dNaN          which does not parse
(convert BigDecimal 'NaN') eq (convert BigDecimal 'NaN')       → false
(convert BigDecimal 'Infinity') add 0d1       → 0dInfinity
convert BigInteger 'NaN'                      → error: convert: cannot convert "NaN" to BigInteger
convert BigDecimal {accuracy:'shortest'} nan  → type_error: convert: cannot convert non-finite Float (nan) to BigDecimal
```

No document says a BigDecimal may be other than finite;
`lang/spec/bignum.tsv` pins the refusal on the Float route and has no row
for the String route. The host bridge refuses a `*apd.Decimal` that is
not finite (`core/go/gobridge.go`), so it is not a second way in.

**Proposed verdict:** resolve by fix — `convert BigDecimal` refuses text
that is not a finite decimal, as the `0d` literal and the Float route do.

---

## NUR534 — a big number crosses the host bridge one way only {#nur534}

**Status:** Pending · **Recorded:** 2026-12-03 · measured on core/go · silent (a String where the host handed in a number)

**Rule:** one mapping between a host's values and boru's, read in either
direction: a number is a number on both sides of the bridge, so what
`FromNative` lifts, `ToNative` hands back (`core/go/gobridge.go` — an
Integer is an `int64` both ways, a Float a `float64`).

**Divergence:** `FromNative` lifts a `uint64` above the Integer range, a
`*big.Int` and number text beyond the Integer range to a BigInteger, and
a `*apd.Decimal` to a BigDecimal (the fix of NUR532, which wrapped the
first to a negative Integer and made Strings of the rest). `ToNative` has
no Go value for either type, and hands back the String that spells the
boru literal:

```
ToNative(FromNative(uint64(7)))                      → int64(7)
ToNative(FromNative(uint64(18446744073709551615)))   → "0d18446744073709551615"    a string
ToNative(FromNative(big.NewInt(5)))                  → "0d5"
ToNative(FromNative(apd.New(150, -2)))               → "0d1.50"
FromNative(ToNative(v)), v the BigInteger above      → '0d18446744073709551615'    a String: twice across, a number no longer
json.Marshal(ToNative(FromNative(map[string]any{"m": uint64(7), "n": uint64(18446744073709551615)})))
                                                     → {"m":7,"n":"0d18446744073709551615"}
```

A host that reads a big number from one service and writes it to another
therefore sends a string, in boru's spelling. `ToNative`'s comment states
the rule it follows — "anything else → v.String()" — and nothing says a
number is among the anything else.

**Proposed verdict:** resolve by fix — `ToNative` hands a BigInteger back
as a `*big.Int` and a BigDecimal as a `*apd.Decimal`, the types
`FromNative` takes them in as.

---

## NUR535 — a value nested very deep, or one that holds itself, ends the process where Go code walks it {#nur535}

**Status:** Pending · **Recorded:** 2026-12-03 · measured on the CLI (lang/go) · CRASH (a Go `fatal error: stack overflow`, which no `recover` catches: the process exits 2 with a runtime dump and no boru error)

**Rule:** a program's mistake is a boru error (ADR-005: record, never
panic), and what nests is bounded where it is taken in or run: source by
the parser (10,000 levels), a host's data by the bridge (10,000, a cycle
among them — `core/go/gobridge.go` `maxNativeDepth`), evaluation by the
nesting count (`core/go/evalstack.go`, which closed NUR528). A VALUE is
bounded where Go code walks it: the walk counts the containers it is
inside and refuses the value past `MaxValueDepth` (10,000) with
`evaluation_limit` (`core/go/value_depth.go`; the kernel guide's
"Walking a value").

**Divergence:** a value has no bound on its depth where it is built, and
may hold itself; a Go function that walks one holds a frame for every
level; and not every one of them counts. Two ways to such a value, each
through documented words:

```
def x [1] for [0 1000000] [ def x [x] ]              a list nested a million deep
def m (flex {a:1}) m set 'self' m drop               a flex write is in place: the map holds itself
```

The kernel's walkers a value is handed to as DATA count (2026-12-04):
the renderers, deep equality, the total order, the flex and node
copiers, `ToNative`, the type test. Over either value above `print`,
`canon`, a `${…}` hole, `deq`, `cmp` and `ArrayUtil.unique` raise
`evaluation_limit` where each ended the process, and the result a run
prints is one marker for the whole value (`<a value nested deeper than
10000 levels>`). Deep equality of two different stores counts too, for
the store that holds itself (NUR539), and so does a type's `behave`
slot: its wrapper says whose print and whose equality it leaves its
values to (`core.FormatDelegating`, `core.EqualDelegating`), the walk
reads through it on its own count, and a canon body that renders its
value at the bound is refused with it (`core.StrictFormatter`;
`lang/spec/edge-containers-2.tsv`).

The unifier counts too (2026-12-04): every step into the pair — an
element, a field, a child type, an alternative, a negation's inner type,
a type's body — is a level of one count (`unifyChain`,
`core/go/unify.go`), and a kernel rule that re-enters the unifier (a
binding body, a disjunct, a negation, a function shape) runs as a step of
that count, not as a unification of its own. `unify`, `is`, `tand`,
`tall`, `tor` over two complements, `case`, a typed `def`, `make`'s field
checks (record, class, table, a user micron), `set` on a class field and
a generic's bound raise `evaluation_limit` for a pair nested past the
bound, where `m unify m`, `m is m` and `m tand m` ended the process. A
`behave` slot leaves its type's unification to the rule beneath it
(`core.UnifyDelegating`), and a `behave unify` body refused at the bound
refuses the unification that ran it (`lang/spec/edge-containers-2.tsv`,
`lang/go/native/unify_depth_words_test.go`).

So do the kernel's other walks a program reached the end of the Go stack
through (2026-12-04): the trace's display of a step's stack
(`TraceColorize`, which shows the marker and goes on), a fn signature's
record pattern (`ResolveSigRecordFields`), the walks of a fn's body (the
word walk — `WalkBodyWords` and its `…Strict` twin — the local-def scan,
and the frame-state and effect tests), the deep clone (`CloneValue`:
`StructUtil.clone`, a message `send`) and the copy of a class's, a
resource's or an options map's default (`FreshenDefault`). A pattern and
a body are data a program can compute — the 3-argument `fn` takes both —
so `fn h [Integer] [7]`, `h` a map that holds a map that holds itself,
ended the process where it now raises `evaluation_limit`. A fn or lambda
made inside a fn from a body nested past the bound raises it too, where
the walk read the body whole and one deep enough ran the stack out: its
captures are refused, not taken from the part the walk reached, since a
word past the bound still runs. A class whose default holds itself raises
at `make`. A store's prototype chain, one layer a write, is a sequence and
not a nesting: the clone copies it in a loop, and a context written past
the bound is copied whole. A test that reads a body for a yes or a no — does it need a
frame, has it an effect — answers yes for a body it could not read to its
end (`core/go/value_depth_kernel_walkers_test.go`).

So do the kernel's other recursive walkers that a static audit of its
call graph found (2026-12-04). The shape and type tests count
(`IsRecordShape`, `IsValueOfType`), and `is Type` and `enum`, whose answer
each is, raise `evaluation_limit` through their `…Strict` twins. The
tests over a default or a const count, and each answers the careful way
for a value it could not read to its end: it captures a function
(`containsCapturingFn`, which follows a flex container and so had no end
in one that holds itself), it is shared and mutable
(`containsSharedMutable`), it bears active tokens (`BearsActiveTokens`),
it depends on the run (`AnnotationRunDependent`), it is not inert (the
inert-const family, which the const-folding reads). The type-parameter
substitution walks a schema's arguments, their bounds and canons, its
default and its body on one count (`containsTypeParam`,
`SubstituteTypeParams`, `InstantiateSchema`), and a refusal inside it is
passed up as it is, said once and not once an instantiation; a
signature's typed list or map is resolved on a count
(`ResolveSigChildParam`), and a signature nested past the bound is
refused; `FlattenAlternatives` flattens what it read of a union nested
past the bound, and `Any` for the rest; a macro's template is walked for
its binders on a count, and the expansion walks no deeper than that walk
did. The chains — a type's parents (`Path`), a class's or a resource's
(`AllFields`) and a store's prototypes (`Get`) — are sequences, not
nestings, and each is read by a loop. Three are bounded by what reaches
them: the flex retag (`RetagFlexElem`), whose every caller first unifies
the same element type on a count; `HasUnknownRefinement`, which stops at
32 levels of its own; and an XML literal's template, which only the
parser makes, and which it bounds (NUR547).

So do the cycles of the kernel's call graph that passed through no count,
which a sharper audit found (2026-12-04). The stamp of a loaded program's
atoms (`atomReferentsIn`) counts, and a list nested past the bound is
refused, and the run with it: a body a program built at run time reaches
it, as source cannot. The search of a signature and of a body for a
position counts (`sigDeclPos`, `bodyEnd`), and gives what it found within
the bound. A bound's reach to its own placeholder counts
(`boundReachesParam`), and `gen` refuses a bound nested past the bound,
not taking it for one that does not reach. A union's alternatives are
levels of the count in an Options field (`unifyOptionsField`) and in
dispatch (`SigTypeMatches`), which answers no for a union it could not
read to its end, whatever a part of it said. `macroexpand` counts a map's
values as it counted a list's elements (to its own limit of 256): maps
nested in a form's data had no limit. The folding of a
constant counts as it queues the fn bodies inside it, and queues none past
the bound. The equalities and renders that started a count of their own
inside another continue it: a constrained scalar whose bound is one
(`Integer gt (Integer gt 1)`, `boundsEqual`, `formatDepScalar`), a
signature's argument types in a function's text and in an error that
describes it (`describeSigArgs`), and a value's type name in the kernel's
default render. The routes along a Behavior chain (`formatRouteOf`,
`equalRouteOf`) and a placeholder's chain of bounds (`T2 extends T1`, …;
`matchU`, which follows a `behave` wrapper over a link as `is` does) are
sequences, each read by a loop. And a value of a Reach type whose payload
is not a reach's — Go code can build one — went back and forth between the
reach renderer and the render that routed it there, and ended the process
on `String`: it renders by the kernel's switch
(`core/go/value_depth_kernel_cycles_test.go`). Bounded by what reaches
them: the Go bridge's lift (`liftNative`), on the bridge's own count, and
its map keys (`nativeKeyText`), whose type is never an interface twice.
What the audit read as cycles through the name lookup and a predicate's
body were the calls of closures, not of the functions around them.

So do the check pass's own walks over a value (2026-12-04). The pass reads
values that a fold built by running part of the program, and values a host
hands it, so each of its recursive walks counts on the kernel's bound,
through the count the kernel exports for the code above it
(`core.ValueWalk`), and answers the careful way for a value it could not
read to its end: the scan of a body for a sentinel (`valueHasSentinel`,
an XML literal's template with it) finds one, and the code-effect analysis
declines; the tests for a carrier in a tree (`valueTreeHasCarriers`,
`valueCarriesCarrier`) find one; a window token is not evaluation-fixed
(`evalFixedWindowToken`); a return pattern's refinement is undecided
(`refinementUndecided`) and a residual is not provably disjoint
(`residualProvablyDisjoint`), the two on one count; the fold's veto
declines, as its kernel twin does (`exprRefsCarrier`, `exprHasEffect`);
and a body's span ends at the last position read (`bodySpanEnd`;
`check/go/value_depth_test.go`). The shape walks stop at their own cap
of 8. A third audit (2026-12-04) followed what the first two could not
see — a call through a variable bound to a closure, and a function named
as a value — and found three more in the kernel: the test of a
predicate's body for purity (`predicateBodyPure`), which counts and is not
pure past the bound; a chain of macros, each naming the next, which the
frame-state test reads a level at a time; and the search of the call
graph (`callReaches`), a chain read by a loop
(`core/go/value_depth_hidden_walks_test.go`). And the check pass's new
test found a walk that read a value twice at every level: whether a value
is an inert constant (`IsInertConst`) asked a type body its question,
then asked again, as a constant whose answer is the body's, so a union
nested n deep over a carrier took 2^n reads — a third of a second at 24
levels, hours at 40 — and the check pass that asked it did not end. It
reads a body once.

So do the walks of the two layers above the kernel that a value is handed
to whole (2026-12-04). In the base layer, `do` over a map evaluates the
code lists it holds on a count, and refuses a map nested past the bound
(`DoEvalMapValue`); and `if`'s clause list, a chain, is read by a loop:
`if (range 0 12000000)` held a Go frame for each of its six million
clauses and ended the process (`basic/go/do_if_depth_test.go`). In the
language layer every conversion between a value and Go data counts: a
value to the data voxgig struct and the serialisers take (`ValueToAny`,
its `…Strict` twin, `jsonify`'s), and decoded data to a value
(`AnyToValue` and its twin, each tabnas kind's, the XML decoder's element
tree, the jsonic decoder behind `read` and `StructUtil.parse`, and
`reify`'s fields). A value with no Go shape of its own converts to its
print, and the print continues the conversion's count
(`core.ValueWalk.Text`). Where the conversion is the answer the refusal
is `evaluation_limit`: every StructUtil word and the core words that
convert the same way (`flatten`, `pad`, `join`, `filter`), `read`,
`StructUtil.parse` and `parse <kind>` of a document, the options of
`parse <kind>` and `emit <kind>`, and the SDK words, which send what
they convert. A JSON
file six megabytes long nests three million deep: `IO.read` of it and
`StructUtil.parse` of its text ended the process, as `StructUtil.jsonify
m` of the map above did. A document nested past the bound is refused,
not reported malformed (the refusal goes up as it is), and so is one
nested 20,000 deep, which `read` took in before. The lenient conversion
a host calls gives the marker for the whole value, counted
(`lang/go/native/value_depth_convert_test.go`,
`lang/go/native/value_depth_struct_words_test.go`,
`lang/go/modules/value_depth_parse_emit_test.go`). aontu refuses a
document nested past 1,998 levels itself.

So do the language layer's other walkers (2026-12-04), on the same count
(`valueWalk`). Where the walk is the answer the refusal is
`evaluation_limit`, raised as it is: `emit <kind>` — JSON, jsonic, YAML,
CSV and TSV, TOML, INI and XML, and the print an encoder falls to for a
value with no spelling of its own — and `write` of a value, which writes
its jsonic text and writes no file past the bound; `xml-text`;
`ArrayUtil.shape`, `rank`, `reshape` and `eachrank`, which read a list
down its first elements, a nesting read by a loop that counts; the reach
write (`setpath`, a dotted path of 10,001 keys); the generic `walk`,
which reads its value to the end before a hook runs and counts the levels
its traversal reaches, since a hook can make the value deeper as it goes;
`send`'s test of a message and `await`'s test of a binding a branch may
share; the query builder's condition groups, column lists and set
operations; and the field-wise ops over a Micron (`b add b`), whose field
typed `Map` or `List` holds any value. `unify`'s test of a value it may
fold at check time answers the careful way: a value it could not read to
its end is not folded. A recursive `IO.list` or `IO.copy` of a directory
tree refuses past 10,000 levels: on disk the length of a path stops it
first, but a file system a host gives need not have one (the in-memory
one has none, and a copy of a directory into itself went down without
end). Over the map above, `emit json m`, `IO.write` of it, `xml-text` of
an element holding itself, `ArrayUtil.shape`, `rank` and `reshape` of a
list holding itself, `send m`, and `b add b` for a Micron whose `Map`
field held `m` ended the process; `walk` and `ArrayUtil.eachrank` never
returned, and a breadth-first `walk` grew its queue without end
(`lang/go/native/value_depth_walkers_test.go`,
`lang/go/modules/value_depth_parse_emit_test.go`).

So do the Behaviors from outside the kernel whose text or order reads
values a value holds (2026-12-04): a Micron kind's print, equality and
order, and a Patrun's print. The walks call such a Behavior as a leaf,
and each call started a count of its own. Now the Behavior says what it
reads (`core.WalkFormatter`, `core.WalkComparer`), and a walk hands it a
`ValueWalk` at the depth it has reached: a Micron renders its fields,
and a Patrun its rules' values, as steps of that walk (`ValueWalk.Text`,
`ValToString`, `Canon`), and a walk the rendering stopped is refused.
The family's equality was the kernel's own all along, and now says so
(`core.EqualDelegating`); a kernel wrapper over a Micron kind, and a
`behave` slot, order it on the walk's count too. Called from outside any
walk, `Format` and `Compare` start one at the value. A Micron whose
`Map` field holds a flex map that holds the Micron, and a Patrun whose
rule holds one that holds the Patrun, ended the process when printed,
`canon`, compared by `deq`, `eq` or `cmp`, sorted, emitted (`emit json`,
`jsonic`, `yaml`, `toml`, `ini`) or inspected; each is refused
(`core/go/value_depth_walk_behavior_test.go`,
`basic/go/behavior_depth_test.go`,
`lang/go/native/behavior_walk_depth_test.go`, rows of
`lang/spec/edge-containers-2.tsv`). The other Behaviors outside the
kernel read nothing a value holds: the temporal, bytes, timer and
handle Behaviors render scalars and ids, and the Fetch family's print and
equality are the default's, which reads into a Response's map for
neither.

So do the modules that hand a value to Go code as Go data, where the
data is what the module acts on (2026-12-04): a sandbox's policy
(`Vm.run-with`), a model's args (`Model.new`), a vault word's options,
a body on the wire (`boru:net`'s JSON, json-lines and HTTP codecs, a
reply and a request), a TUI frame (`Tui.run`'s paint and `Tui.serve`'s
wire), and a custom grammar's data (`boru:parse`: a matcher's token
value, the node an action is handed, and the parse's result). Each took
the lenient conversion, which gives one marker in place of a value
nested past the bound, or one that holds itself, and acted on the
marker. **A sandbox's policy failed open**: `Vm.run-with` read a policy
that held such a value anywhere — in a rule's `where`, say — as the
marker, a string, so as no policy, and no policy allows every word.
With `p` a flex map that holds itself, `{scopes: {engine: {words:
{default: "deny" rules: [{allow: ["add"] where: {a: [p]}}]}}}} "10 sub
3" Vm.run-with` answered `7` where the policy denies `sub` (since the
lenient conversion began to count, earlier the same day; before, the
program ended the process). The others acted on the marker in the
value's place: a body went out on the wire as the marker's text, a
model's args were dropped, a vault option was passed on as the marker, a
custom grammar parsed it, and a TUI frame was refused as a bad widget,
not as too deep. Each now takes the strict form, and the refusal,
`evaluation_limit`, goes up as it is: the policy, the args and the
option are refused before they are used, and a custom grammar's refusal
is not read as a syntax error
(`lang/go/modules/value_depth_conversions_test.go`, rows of
`lang/spec/module-vm.tsv`, `module-vault.tsv` and `module-parse.tsv`).
The lenient conversion remains in one place in the modules: a model's
result and the model an action is handed, aontu's own data, which
aontu's unification bounds at 2,000 levels (a model nested 2,010 deep,
or three references chained 1,500 deep each, does not unify).

So do the modules' own walkers (2026-12-04), on the kernel's count
(`core.ValueWalk`). Where the walk is the answer the refusal is
`evaluation_limit`, raised as it is: `Debug.sizeof`, and the census of
`Debug.shape` and `Scry.shape`; `Tui.focusable`'s walk of a widget tree,
a widget's child and its children list a level below it; `Fmt.render`'s
doc, a body, a parts list and each part a level down, and a body that is
no doc converts to its print as a step of the walk; `Fmt.tree`'s value
tree, where a node's children list is a level below its map, so source
nested 4,999 lists deep is built and 5,000 refused; the subjects of the
minilang queries, which `jp` and `jq` convert a member at a time and
`sp` and `xp` mirror into the tree XPath runs over, an attribute, a
child and a scalar's text each a step of the walk; the data a `jq`
filter builds, which may nest as deep as it likes and is converted back
strictly; `make` of a tensor from nested lists, and a tensor's list view
(`convert List`), which holds its numbers as deep as its rank, so a
tensor made from `{shape data}` with ten thousand and one 1s in its
shape is refused there, and `convert` raises the refusal as it is; a
grammar's declarative maps, `Parse.spec`'s options and a rule alt's
`c`, `u` and `k`; and a vault backend's result. The fold test for a
pure parser (`boru:parselang`) answers the careful way: a value it could
not read to its end is not foldable. Over the map above, `Debug.sizeof
m`, `Scry.shape m`, `m mini jq '.' {}`, `m mini jp '$.self' {}` and
`m mini sp …` ended the process, as did `Tui.focusable` of a widget that
is its own child, `Fmt.render` of a doc that is its own body, `x mini xp
…` of an element that holds itself, `make MatrixUtil.Tensor` of a list
that holds itself, `convert List` of a tensor ranked five million and
`Parse.spec` of options or custom props that hold `m`; `jq` data built
10,001 deep came back as the marker, and `Fmt.tree` built a value nested
past the bound. Each is refused (`lang/go/modules/value_depth_walkers_test.go`,
rows of `lang/spec/module-debug.tsv`, `module-scry.tsv`, `module-tui.tsv`,
`module-fmt.tsv`, `module-minilang.tsv`, `module-matrix.tsv` and
`module-parse.tsv`). The modules' other recursive walks are bounded by
what reaches them: a JSON body's decode, by encoding/json's own bound of
10,000 levels; what `boru:net` encodes, by the strict conversion it
comes from; a minilang formula, by its own limit of 256 levels; the
coverage walk of a test file, by the parser's bound on what it parsed;
an XPath node's text, by the tree the counted mirror built; and
`FnUtil.curry` builds its levels a call at a time, and walks none.
`boru:sift`'s specs and `Cli.term-opts` read a value through the
language layer's counted conversions, and refuse one that holds itself.

So does the formatter (2026-12-04), behind `boru fmt`, the language
server's formatting, `Fmt.format`, `Fmt.format-with`,
`Fmt.format-markdown`, `Fmt.format-html` and `Fmt.tree`. Its parser
reads source a token at a time and builds the tree on a stack of its
own, but the three passes that canonicalise the tree (type names, fn
brackets, the terminator) held a Go frame for each level, and so does the
emitter that lays the tree out: `Fmt.tree` or `Fmt.format` of three
million `[` and their `]` ended the process. The passes now walk on
stacks of their own and take any depth, so `Fmt.tree` builds the tree of
any source, and its value is bounded as above. The emitter lays out
source nested no deeper than the parser's own limit, 10,000 levels
(`formatter.MaxNesting`), and needs between 8 and 16 MB of stack at that
depth; deeper source is left as written, by every entry point, and in a
document block by block. Laying a tree out took memory as the fourth
power of its depth, since every rendering of every level was kept and
each holds the text of the levels below it: `Fmt.format` of 128 nested
lists allocated 929 MB, and of 256, 14.7 GB, and 128 levels of the
formatter's own nesting test ran out of memory under a 14 GB limit,
which no `recover` catches either. Now a one-line attempt is skipped when
its bytes that are not spaces or newlines already overflow the line,
which changes no byte of any layout (297,994 layouts — the repository's
sources, its spec rows and 4,000 random sources, each under a dozen rule
tables — compared byte for byte with main's); only renderings that could
fit are kept; and a layout may build 64 bytes of text for each byte of
its source, and 64 MiB besides. Past that it is abandoned and the source
is left as written: 10,000 nested lists are, in 0.2 s, and so are 232
bytes that a rule table indenting by 4,096 columns would lay out as
7 MB, building 120 MB of text to do it. The repository's files build at
most 8 bytes of text per source byte
(`lang/go/formatter/format_depth_test.go`, rows of
`lang/spec/module-fmt.tsv`).

The words whose answer is an order or an equality take the strict form
too (2026-12-04). `sort`, `ArrayUtil.grade` and `ArrayUtil.sortby` order
their elements by the kernel's order, and by print where it has none;
past the bound there is neither — every value past it prints as the one
marker — and each sorted such a pair as if it were equal: `size (sort
[m m])` answered 2. `teq` compared two type bodies, and
`TypeUtil.exclude` and `TypeUtil.extract` a union's alternatives, by the
form that finds them unequal, so `extract` answered `Never`;
`Assert.not-equal` passed for two values it never told apart, and
`Assert.equal` failed quoting the marker on both sides. Each raises
`evaluation_limit` where its answer would have to read past the bound,
and answers as before where it need not: `sort [x 1]` orders the list
after the integer whatever the list holds
(`lang/go/native/value_depth_answers_test.go`,
`lang/go/modules/value_depth_answers_test.go`, rows of
`lang/spec/edge-containers-2.tsv`, `module-test.tsv` and
`module-type.tsv`).

So do the words whose answer is a union (2026-12-05). A union's
alternatives are told apart by the equality and put in order by the
order (`altOrder`, which falls to their canon where the order has
none). Past the bound there is neither: the union kept both copies of a
value repeated — `TypeUtil.alts (x tor x)`, `x` nested past the bound,
held two — and two alternatives that differ past it in the order they
were written, ordered by the one marker, so `x tor y` and `y tor x`
differed. `tor`, `tany`, the union `tand` makes of two complements and
of the meets of two unions, and `tpartial`'s `T tor None` build it with
`SimplifyDisjunctAltsStrict`, and raise `evaluation_limit`; a pair whose
order is settled above the bound is a union as before (`x tor 1`). The
form with no error, for a union built along the way — a check-mode join,
a unification's meets — keeps both where they stand, and no longer
reads the marker (`core/go/union_order_depth_test.go`,
`lang/go/native/union_depth_test.go`, rows of
`lang/spec/edge-containers-2.tsv`).

So does a store's key (2026-12-05). `core.StoreKey`, the text a store,
a map or an object keys a value by, spelled a value that is not a
scalar by Go's print of its payload — a map by the address of its
entries, so two equal maps were two keys, and a list by its elements'
print, so two lists that differ two levels past the bound were one key,
`{[<a value nested deeper than 10000 levels>]}` — and a type literal by
its parent's name, so `Integer` was keyed as `Number`. It spells such a value by its
canon, as the Lean model's `Store.key` does, and a type literal by its
own name; a value nested past the bound has no canon, and its key is
`evaluation_limit` (`core/go/storekey_depth_test.go`). No storage word
takes such a key — each binds a String or an Atom — so only a host
sees the change. `core.RebuildXmlFromTmpl`, exported and called by
nothing, filled a hole with the marker; it is deleted.

So do the sites where a unification is one test among others
(2026-12-05). A function's declared return, a write into a typed list
or map (`set`, `push`, `unshift`, `append`, `insert-at`, `setpath`, and
a merge's re-tag of what it built), a child class's field against its
parent's (`refine P {…}`) and `TypeUtil.merge`'s fields read a refusal
as a no, and raised the type error, naming the marker on both sides:
`push: value <a value nested deeper than 10000 levels> does not conform
to element type <a value nested deeper than 10000 levels>`. Each raises
the refusal now (`core.IsStrict`, `UnifyExplain`). And `is` reads only
what its unification rebuilt (`core.UnifiedAsIsStrict`): a container
handed back as it stands is the value, unread, so a flex map that holds
itself is a member of `{:Any}` (`m is {:Any}`, `[m] is [:Any]`), where
it was refused (`core/go/lenient_depth_test.go`,
`lang/go/native/lenient_depth_test.go`,
`lang/go/modules/value_depth_answers_test.go`, rows of
`lang/spec/edge-containers-2.tsv`).

So does a dispatch's match (2026-12-05). A parameter's type, or its
pattern, that the match could not read to its end was a no, and the
match went on to the next signature. With `def Unsafe x`, `x` a list
nested 10,001 deep, and `def check fn [[p:Unsafe] [String] ['deny']
[p:Any] [String] ['allow']]`, `check x` answered `allow`, where a level
short of the bound it answers `deny`; a word with the typed overload
alone reported that no signature matched. The matcher reports the
refusal to the engine (`sigArgMatchesR`, and the `…On` forms of the
pattern tests), and the word raises it at its own token, before it acts
on a signature: in the plan's match (`PlanMatch`, its per-candidate
scan, its patterns) and in the test of a value arriving at a parked word
(`core/go/dispatch_depth_test.go`, rows of
`lang/spec/edge-containers-2.tsv`). A refusal decides only where the
refused signature comes before the one the call takes: the plan takes
the first signature that matches, so it tries none after it; and where a word
follows the call, a signature without a quoted head is deferred behind
one with it, so the refusal of a deferred signature tried after the
deferred match the call takes, or where a preferred one takes it, is
kept apart (`planRefusals`). A signature's tests stop at the first
parameter they cannot read, so its refusal counts even where another of
its parameters rules it out (What remains). The plan walk's prune stays
lenient: the match tests every candidate the prune dropped.

So do the engine's probes on the matcher (2026-12-05). A dispatch asks
the matcher more than which signature a call takes, and each probe read
a refusal as a no. A word parked with the value it claimed is asked, at
a statement boundary, whether it would run with that value alone: with
`def chk fn [[p:Unsafe] [String] ['deny'] [p:Any q:Any] [String]
['allow']]`, `chk (x) def y 5 y` reported that `chk` was still waiting
for an argument, and with `BORU_NO_STRICT_BARRIER` set it waited, took
the next statement's value and answered `allow`; a level short of the
bound it answers `deny` and `5`. A value call that finished collecting
with its narrower overload is asked whether a wider one claims the next
token: with `def m {f: (fn [[a:Integer] [String] ['one'] [p:Unsafe
a:Integer] [String] ['two']])}`, `m.f 1 x` sealed at one argument and
left `x` on the stack beside `one`, where a level short it answers
`two`. The others are a word whose forward window closed, asked whether
it runs on the stack or is curried for an outer word (`curryOrStack`, at
an implicit end, an `end`, a paren's close and the end of the input), a
fn value's match over the stack (`ExecFnDefSigStackMatch`), and a
reach-read fn value's claim on the token after it, which decides where a
forward walk stops and whether an arriving value is a call
(`ReachFnWouldClaim`). Each raises the refusal at its word now, before
it acts. A probe that asks which signature runs refuses where a
signature tried before the first match was refused, as the plan's match
does; one that asks whether any signature claims a token — the reach
claim, the widening — refuses only where none claims it. The positional
match fails closed with no engine behind it: `MatchSignature` and
`Registry.Match` answer no match for a refusal, and
`Registry.MatchStrict` returns it as the error it is
(`core/go/dispatch_probe_depth_test.go`, rows of
`lang/spec/edge-containers-2.tsv`).

So does a callback's choice of its signature (2026-12-05). A word that
applies a function value chooses the signature it runs as a call would
(`MatchFnSig`), and read a refused test as a no: the catch-all after the
refused signature took the value. With `x` nested 10,001 deep, `def Deep
fnpred v:Any [canon x drop v]` (a member test of `Deep` reads `x`) and
`def k fn [[p:Deep] [Any] [false] [p:Any] [Any] [true]]`, `filter k/v
[1 2]` kept both elements, where a level short of the bound it keeps
none; and so did a lambda over a map under `each` and `fold`, `walk`'s
hook, `StructUtil.walk`'s callbacks, `FnUtil`'s combinators, a service's
handler, a mounted file system's handler, a grammar's matcher and action,
a codec's directions, a serve-raw handler, a model's action and a TUI
app's update and view: each answered by its catch-all. `MatchFnSig` now
answers no signature for a refusal, and `MatchFnSigStrict` returns it as
the error it is, which each of those words raises at its own name; a
service's handler is not tried at its plain arity once its layering
arity was refused, and work off the program's goroutine — a serve-raw
connection, a server session's codec — logs the refusal and is dropped.
A predicate is applied by the same matcher (`RunPredicate`), and `is`
raises a predicate it could not read to its end — a predicate type's
body, or a signature its application tried first — where it read every
failure of one as false; any other failure is still no member. The IO
words handed a mounted handler's refusal up as their own `read_error`.
`filter`, and `each`, `for-each`, `fold` and `scan` over a map, wrapped a
callback's error in one of their own, and so did `walk` a refusal of the
tree its callbacks built; the engine places no wrapped error, so the
refusal of `walk`'s tree printed `--> source position unknown`, as a
refused test of a callback's signature, which has no position of its
own, would have. Each goes up as it is. And a node that a
callback's answer made deeper than the bound was handed to the next
callback as its Go print, so `StructUtil.walk` with an after callback
that keeps its node answered a string 20,008 characters long; it is
refused
(`core/go/fnsig_depth_test.go`, `lang/go/native/callback_depth_test.go`,
`lang/go/modules/callback_depth_test.go`, rows of
`lang/spec/edge-containers-2.tsv`).

Every word over such a value (2026-12-05). A test runs every word over
one: each builtin and each module's export, at each of its signatures,
handed a list and a map nested past the bound and a flexible map and list
that hold themselves — in every slot that admits the value, together and
alone, other slots filled with a value of their type, in forward and in
stack form — each program in a child process, so a crash ends the child
and not the test (`test/go/langspec/deep_value_sweep_test.go`,
`TestEveryWordOverADeepValue`). Each program is held to an answer or a
boru error: a crash, a hang or an `internal_error` fails it. Its first run
found one crash, in four programs: `Test.check-prop` over a flexible list
that holds itself, whose shrinker priced a literal by recursing into it
(`literalComplexity`); the price counts on a `ValueWalk` now. Beside it
one made-up answer: with `def T (refine Map) behave canon/q (fn [[a:T]
[String] ['leaf']])` and `t:T` holding a value nested past the bound,
`` `${t}` `` answered the type `String`. The analysis pass's carrier
probe, asked at run time too, answered yes for a value it could not read
to its end, and the hole collapsed to a String carrier; it is asked only
under analysis now, so the hole is `'leaf'`
(`lang/go/native/behave_depth_test.go`). And a chain of `behave canon/q`
or `behave unify/q` bodies over values of different types, which What
remains listed, ends no process: each body runs inside the one before it,
and the nesting guard (NUR528) stops the chain — at 12,000 types and at
40,000 each answered, the canon chain with the same 20,351 characters.
What the canon chain answers is NUR551.

What remains:

- **a refused signature that another of its parameters rules out**: a
  signature's tests stop at the parameter they cannot read. With
  `def f fn [[p:Unsafe q:String] [String] ['deny'] [p:Any q:Any]
  [String] ['allow']]`, `f x 1` raises in every form, though `1` is no
  String and the first signature could not have been taken. Before the
  dispatch refused, it answered `allow`. The refusal fails closed: no
  wrong signature runs. A refused parameter read as a provisional match,
  so that only a signature whose other tests all pass is refused, would
  settle it, at the arrival of a parked word's value and in the engine's
  probes as well;
- **`is` over a plain list**: the unification's prepass
  (`resolveWordsDeep`) rebuilds every level of a plain list down to the
  bound, so `x is [:Any]`, `x` nested past the bound, is compared to its
  end and refused, where the unification answered;
- **the engine's re-run of a group at its close** steps the close of a
  frame spliced inside the group (`stepCloseParen` calls itself): how
  deep a program can nest that is for the survival lane to try;
- **the layers above the kernel**: the body walks of `Debug.deps`,
  `Scry.deps` and a service's check stop at the bound, and answer from
  the part they read; `await`'s sharing check reads a branch to its end
  or refuses it, as the check pass's test for a `do` in a fn body answers
  yes for a body it could not read to its end;
- **a search that stops at its first find** answers by where the walk
  meets the deep value: the type test refuses `[d Integer]`, `d` nested
  past the bound, and finds the type in `[Integer d]` before it reaches
  `d`.

Each crash takes about two seconds and a gigabyte. No row can pin one:
the harness that ran the row would die with it, which is why the sweep
runs each program in a child process.

**Proposed verdict:** resolve by fix, in the step that remains — the
body walks of the layers above (`Debug.deps`, `Scry.deps`, a service's
check) refuse a body they cannot read to its end, where they answer from
the part they read. The other items of What remains fail closed (a
refused signature another parameter rules out, `is` over a plain list, a
search that stops at its first find) or are the survival lane's (the
re-run of a group at its close): when this record closes, each moves to a
record of its own or to the lane. A write that makes a
container hold itself could be refused where it is made as well (as a
store's `set` refuses `store_cycle`); that is the maintainer's to rule,
and the count is needed under either rule, for the value nested deep
without holding itself.

---

## NUR538 — concurrent branches that call into one module run on its one registry {#nur538}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on lang/go under the race detector · silent (undefined behaviour in Go: the run below answered, and nothing says it must)

**Rule:** one goroutine to a registry. "Running two engines that share
one Registry on separate goroutines is therefore a data race", so "each
concurrent execution gets its OWN registry via ForkConcurrent", and
"concurrent branches then never touch each other's mutable stacks"
(`core/go/fork.go`).

**Divergence:** a function runs where it was defined: a call that
crosses into a module "moves to the defining registry"
(`core/go/invoke.go` `FnHome`), and a module's registry is among what a
fork SHARES with its parent and its siblings. Two branches that call a
function of the same module at once are therefore two engines on one
registry — the module's:

```
import "boru:time-util"
import module [ def bump fn [[n:Integer][Integer][ do [ n add 1 ] ]] export "M" {bump: bump/v} ] end
TimeUtil.await [[ for [0 300] [ M.bump i ] ] [ for [0 300] [ M.bump i ] ] [ for [0 300] [ M.bump i ] ]]
```

Run through `lang.New()` in a test under `go test -race`, that is 299
data-race reports: the module registry's engine pool (`TakeSubEngine`,
`PutSubEngine`), the tape a pooled engine reloads (`Tape.ReloadRuns`),
its args stack, its def table (`DefTable.PopEntry`), its context stack
and its live-engine list, each written from three goroutines. Without
the detector the run answered. A module whose words are Go natives is
not on this path — the word is dispatched on the caller's engine — so
it is a module with functions written in boru: an inline module, a file
module, a preamble.

A predicate type's body runs the same way, on the registry that defined
the type, whoever tests a value against it (`PredicateUnifier`). A
serve-raw handler whose signature has a parameter of a predicate type
tests each connection's socket on that connection's goroutine, so on the
program's own registry while the program goes on running on it: with
`def P fnpred v:Any [def tmp 1 v]`, a serve-raw handler `fn [[s:P] …]`
and the program running a loop of `def`s while a connection is served,
that is 17 data-race reports under the race detector (2026-12-05; the
same on the main of that day, before the callback refusals of NUR535).

The nesting count (`core/go/evalstack.go`) is one more piece of the
state so shared: a module's registry counts where its caller counts,
and with two callers at once it follows whichever called last.

No test pins it; the daily race lane has no branch that calls into a
module.

**Proposed verdict:** resolve by fix, the mechanism being the
maintainer's to choose — a branch that calls into a module runs the
call on an instance of that module's registry that is the branch's own
(forked for it, as the branch's registry was); or calls into one
module's registry are serialised.

---

## NUR539 — the context written into a store it holds, or into itself through an older handle, holds itself and loses its writes {#nur539}

**Status:** Pending · **Recorded:** 2026-12-04 · measured through the shipped words · silent (a write the program made is lost; a value holds itself)

**Rule:** a store does not hold itself — `set` refuses a store written
into itself, or into a store it holds, with `store_cycle` (the refusal
that closed NUR527) — and a write to the context is seen through the
context: `context set q 1 end context has 'q'` is `true`.

**Divergence:** the refusal tests the LAYERS — the pointers `CowSet`
climbs (core/go core_helpers.go `storeHeldAt`), which is exactly when
the climb would not return — and a store is a chain of layers, a new one
at every write (NUR526). The same store reached as another layer passes
the test. Three ways, each written:

```
(context dot __sys dot fs) set s (context) end (context dot __sys dot fs dot s) eq (context)   → true
def c (context) end c set a 1 end c set b (context) end (context dot b) eq (context)           → true
def c (context) end do [ context set me c ] end 7                                              → 7
```

The first: a running program's context is a layer over the one `__sys`
is held in, so `__sys` holds `fs` and is not held in the context the
program reads. The second: `c` names the layer before the write of `a`,
another than the context has now. The third: a body run in a layer of
its own (`do`, an `each` body) has a child layer as its context.

The store written is then re-parented IN PLACE (`childStore.Parent =
newStore`; a store has one holder), and here it is the context itself:
from then on a write to the context climbs to where the context is now
held, and the context stack — rebound by `UpdateChain` from what the
climb reached — keeps the layer it had:

```
(context dot __sys dot fs) set s (context) end context set q 1 end context has 'q'                  → false
… end (context dot __sys dot fs dot s) has 'q'                                                      → true
def c (context) end c set a 1 end c set b (context) end context set q 1 end
  [(context has 'q') ((context dot b) has 'q')]                                                     → [false true]
def c (context) end do [ context set me c ] end context set q 1 end context has 'q'                 → false
def c (context) end each [ context set me c ] [1] end context set q 1 end context has 'q'           → [1] false
context set q 1 end context has 'q'                                                                 → true     (nothing written first)
```

In the `do` and `each` forms the holder is a layer the body's end
discards, so the write goes nowhere a program can read; a list literal's
region is the same, once the literal has been evaluated (`[ context set
me c end 1 ] drop` in their place is `false` too). And the context so
written is a value that holds itself, for the Go code that walks one
(NUR535).

`core/spec/divergent.tsv` pins the first two forms as the kernel has
them ("THE CONTEXT A PROGRAM RUNS IN …", "THROUGH AN OLDER HANDLE …"),
and the Lean specification states them (`spec/Boru/Core/Theorems/Store.lean`
`nur539_the_context_written_into_a_store_it_holds`).

**Proposed verdict:** ruling needed, with NUR526 — one root: a store
written as a value is re-parented in place, and a handle names a layer.
If a store is a mutable container (NUR526's first reading), the test is
of stores, not layers, and these writes are refused like the others; if
`set` stays copy-on-write, a store written as a value is held without
moving the layer the context stack reads (a layer of its own over it),
so that no write can take the context out from under its stack.

---

## NUR540 — a store prints as Go's dump of one layer, heap addresses among it {#nur540}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on the CLI (lang/go) · silent (output that differs from run to run, and shows a part of the store)

**Rule:** a value's print is a function of the value (NUR464's rule),
and ADR-015: canon always round-trips. A store answers for every key
its layers hold — `convert Map (context)` is all of them — and a class
instance, the other mutable Ideal, prints its fields.

**Divergence:** nothing prints a store. `Value.String` has no arm for
`*StoreInstanceInfo` and falls to `fmt`'s rendering of the payload
pointer (`core/go/value.go`, the default arm), which is the fields of
ONE layer in order: the type name, the keys that layer itself holds,
the keys it hides, the address of the layer it inherits from, the
address of the store it is held in, the key it is held under:

```
context set a 1 end context set b 2 end (context)
  → Store(&{Ideal/Store map[b:2] map[] 0x17bc93365ec0 <nil> })
context set a 1 end context set b 2 end convert Map (context)
  → {__sys:Store(&{Ideal/Store/System map[__val:Store(&{…}) fs:Store(&{…})] map[] <nil> 0x2dd48a63b900 __sys}) a:1 b:2}
(context dot __sys dot fs)
  → Store(&{Ideal/Store map[impl:None mem:false] map[] <nil> 0x3f72673da100 fs})     (0x20565807040, 0x44cae034bc0 on the next two runs)
keys (context dot __sys dot fs)
  → error: … = note: the argument was Store(&{Ideal/Store map[impl:None mem:false] map[] <nil> 0x3afa886cee40 fs}) (a Store)
```

So the print shows the last write and not the store (`a` is absent from
the first), differs from run to run, and is what `canon`, an
interpolation, a container that holds a store and a diagnostic's note
all show; the total order of two different stores compares these texts,
addresses included (`core/go/compare.go`). The Lean specification states
no print of a store for this reason (`spec/Boru/Core/Canon.lean`, `Store(…)`;
`spec/COVERAGE.md`, "outside the model"), and no corpus row prints one.

**Proposed verdict:** resolve by fix — a store prints the entries it
answers for, nested stores the same way and a store already being
printed by a marker (NUR535, NUR539), with no address: `store<Store>{a:1
b:2 …}`, as a class instance's print is. Whether `canon` of a store is
then source that makes one is the maintainer's to rule: no word makes a
store (NUR018).

---

## NUR541 — a type defined inside a map literal's member, or a loop's body, is refused by the check pass, where the program runs {#nur541}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on the CLI (lang/go) · loud (a `type_error` from the check pass, on a program whose run has none)

**Rule:** the check pass reports as an error what the run would raise
(core/go/CLAUDE.md, "Check-mode guaranteed-error mirrors"), and a
definition made inside a container literal's member lasts as long as the
member's evaluation: `{u:(def L Integer end 1)} end L` is
`undefined word: L` after either kind of literal, and the name is free
to be defined again.

**Divergence:** at the top frame the check pass FOLDS a map member that
is a computation by running it concretely, twice, in a throwaway
sub-engine (`core/go/engine.go` `constFoldContainerVal`, from
`autoEvalMapGroupMember` and the bare-value arm beside it), and rolls
back what each run bound. A type's name is reserved as well as bound
(NUR418), and the reservation is not rolled back, so the next run of the
same member is refused its own name:

```
{u:(def L Integer end 1)}                      → {u:1}      (boru --no-check)
                                               → check error: [boru/type_error]: type: name part "L" in "L" conflicts with an existing type name
def m {u:(def L Integer end 1)} end m          → the same two answers
def C class {u:(def L Integer end 1)} end 5    → 5, and the same check error
def R refine Record [{u:(def L Integer end Integer)}] end R   → the same
[(def L Integer end 1)]                        → [1], and check: 0 error(s)      (a list member is not folded)
{u:(def L Integer end print "x" end 1)}        → check: 0 error(s)               (a member with an effect is not folded)
{u:(def l 5 end 1)}                            → check: 0 error(s)               (a value's name is not reserved)
```

`boru run` and `boru -e` check first, so the program does not run at
all without `--no-check`. The body of a function had the same fault and
releases the reservations with its bindings
(`check/go/carrier.go` `RunFnBodyOnce`, `ForgetTypePartsSince`); the fold
does not. NUR544 is the fold's other fault. No spec row defines a type
inside a member.

A loop's body is the same fault at another site (found 2026-12-04,
building a type nested past the depth bound for NUR535's rows): the pass
analyses a `for` or `while` body in rounds until the bindings it leaves
settle (`check/go/carrier.go` `AnalyseLoopBody`), takes back what a round
bound before the next, and keeps the type parts the round reserved, so
the next round is refused the name — whether or not the loop would run:

```
for [0 2] [ def U String ] 5                   → 5          (boru --no-check)
                                               → check: [error] branch_error: branch analysis error: [boru/type_error]: type: name part "U" in "U" conflicts with an existing type name
def T Integer for [0 2] [ def T String ] 5     → the same two answers
def T Integer while [false] [ def T String ] 5 → the same two answers
```

No spec row defines a type in a loop's body; NUR535's rows that would
(a type nested past the bound, `def T [:T]` in a `for`) are Go tests on
the plain run instead (`lang/go/native/unify_depth_words_test.go`).

**Proposed verdict:** resolve by fix — the fold's two runs, and a loop
body's rounds, release the type parts they reserved, as a function
body's analysis does; and with NUR418 fixed (a part is reserved while a
binding holds it) there is nothing left to release.

---

## NUR542 — `tany []` and `tall []` answer `Never` and `Any`, where their help says they are errors {#nur542}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on the CLI (lang/go) · silent (a type where the documentation promises an error)

**Rule:** a word does what `boru describe` says it does. `tany`: "A
single-element list returns that element unchanged. Errors on an empty
list." `tall`: "Errors on an empty list or unifiable failure."
(`lang/go/native/help/help_type.go`).

**Divergence:** neither is an error. Each answers its fold's identity:

```
tany []            → Never          5 is (tany [])   → false
tall []            → Any            5 is (tall [])   → true
```

and the check pass reports nothing for either. No spec row pins the
empty list under either word, and REFERENCE.md does not say.

**Proposed verdict:** the maintainer's to rule which is the rule. The
identities are what the algebra gives — a union of nothing admits
nothing, an intersection of nothing admits everything — and a program
that builds a bound from a computed list is served by them; then the
two help texts are wrong and two rows pin the answers. If an empty list
is a mistake worth refusing, the words raise and the rows pin that.

---

## NUR543 — an error a constructor word raises while `def` collects it is positioned at `def`, and `gen_without_constructor` has no position {#nur543}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on the CLI (lang/go) · loud (the right error, pointing at the wrong token or at none)

**Rule:** an error names the place it was raised: the `-->` line and the
caret are the token of the word that refused (REFERENCE.md, "Errors").
The constructor words — `gen`, `refine`, `class`, `enum` — may follow
`def Name` with no group, and a group changes no meaning.

**Divergence:** an error that carries no position of its own is given
the position of the token the engine is stepping
(`core/go/engine.go` `stampErrPos`, `currentPos`). A constructor word
that runs inside `def`'s forward collection is stepped as part of
`def`'s dispatch, so its error points at `def`; in a group it is its
own step and points at itself:

```
def r 1 end def X gen [T T] refine Record [x:Integer]     → gen_error: gen: duplicate type parameter "T"   --> 1:13   (the `def`)
def r 1 end def X (gen [T T] refine Record [x:Integer])   → the same error                                   --> 1:20   (the `gen`)
def r 1 end def X gen [T] refine Record 5                 → gen_without_constructor: gen: parameter spec was not consumed by a type constructor   --> source position unknown
def r 1 end def X (gen [T] refine Record 5)               → the same, source position unknown
```

The last two have no position in either form: the error is raised where
the run ends with a parameter list still pending
(`core/go/engine.go`, `core/go/generics.go`), and the `gen` that left it
is not remembered. A `bound_cycle` carries its own position, the
entry's, and is right in both forms.

**Proposed verdict:** resolve by fix — a word run inside another's
collection stamps its own token's position on the error it raises, as
its grouped form does; and the pending parameter list keeps the
position of the `gen` that made it, for `gen_without_constructor` to
report.

---

## NUR544 — a name read as a map literal's member at the top of a program is reported as never used {#nur544}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on the CLI (lang/go) · loud (an `unused_def` warning on a definition the program reads)

**Rule:** `unused_def` says a definition is never read
(`core/go/check_state.go`: a name bound and not referenced before the
check run ends). A list and a map are the two containers, and a member
of either reads the name written in it.

**Divergence:** at the top frame the check pass folds a map member to a
constant by running it concretely in a throwaway sub-engine WITH THE
CHECK PASS OFF (`core/go/engine.go` `constFoldContainerVal`: "The fold
ran with the check pass OFF"), so a name the member reads is read where
nothing counts the use. The fold already queues the function bodies it
built, for the same reason (`noteFoldedFnBodies`, NUR105); it does not
note the names it read:

```
def n 3
def m {u:n}
print m                                 → {"u": 3}
                                        → check: 1:5: [warning] unused_def: def n is never used

def n 3 end def m {u:(n add 1)} end m   → the same warning
def n 3 end def m [n] end m             → check: 0 error(s), 0 warning(s)       (a list member)
def n 3 end def f fn [[][Any][{u:n}]] end (f)   → check: 0 error(s), 0 warning(s)   (inside a body nothing is folded)
```

So the commonest shape of a configuration script — values named, then
gathered into a map — warns on every name. NUR541 is the fold's other
fault. No spec row pins the warning either way.

**Proposed verdict:** resolve by fix — the fold notes a use for every
name its expression reads, as it queues the function bodies it built;
or the uses are counted where the member is written, before the fold.

---

## NUR545 — nothing bounds how many branches are alive at once {#nur545}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on the CLI (lang/go) · loud (memory until the host ends the process; no boru error)

**Rule:** a program that cannot finish is stopped and told why
(ADR-005; `evaluation_limit`, `tape_exhausted`), at a cost a host can
bear. Evaluation that nests is counted where it is entered, and the
entry past the limit is refused (`core/go/evalstack.go`) — since
2026-12-04 through an `await` branch too, which counts on from the call
that waits for it (`Registry.ForkNested`).

**Divergence:** that count is of DEPTH, on one stack. `await` starts
every body it is given at once, each on a goroutine and a fork of the
registry (`lang/go/native/native_temporal_await.go` `makeBranchForks`),
and how many are alive is counted nowhere. A function that awaits two
calls to itself is within the nesting limit in every branch, and has
2^n of them alive n levels down:

```
import "boru:time-util"
def f fn [[n:Integer][Any][ TimeUtil.await [[ f (n add 1) ] [ f (n add 1) ]] ]]
f 0                         → 1.9 GB after 2 s, and doubling; stopped by hand

… [ if (n lt 14) [ TimeUtil.await [[ f (n add 1) ] [ f (n add 1) ]] ] [ 0 ] ] …
(f 0) drop 7                → 7, after 4 s and 927 MB: fourteen levels
```

Nor does it take a recursion — the fork is the cost, some tens of
kilobytes each, and a detached one (a timer's) is counted no more than a
waited one:

```
size (TimeUtil.await (each ([i:Any] => [ quote [ 1 add 1 ] ]) (range 0 200000)))   → 3.6 GB after 6 s, still starting branches
for [0 200000] [ (TimeUtil.timeout 3600000 [ 1 ]) drop ] 7                         → 3.1 GB after 5 s, still setting timers
```

The first is the shape the nesting count exists for — a recursion with
no end — met in breadth. The other two are a quantity a program asked
for outright, as `range 0 1000000000` is; they are here because the
remedy is the same count.

**Proposed verdict:** resolve by fix, the limit being the maintainer's
to choose — the forks alive in one tree (every fork made from a
registry and from its forks, waited for or detached) are counted on a
count the tree shares, and the one past a limit a host can set is
refused with `evaluation_limit`, as a nesting is. Ten thousand, the run
limit's number, is some hundreds of megabytes of forks.

---

## NUR546 — a `behave` slot on a refined list or map changes its print to Go's dump of the payload, heap addresses among it {#nur546}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on the CLI (lang/go) · silent (a print that is not source, and differs from run to run)

**Rule:** a value's print is a function of the value (NUR464's rule),
and ADR-015: canon always round-trips. A `behave` slot gives a type the
capability it names and leaves the rest of the type as it was — the
print has a slot of its own, `behave canon/q`.

**Divergence:** a slot other than `canon` changes the print of a
refined list, map or flexible container:

```
def T (refine List) def t:T [1 2] t                                                → [1 2]
def T (refine List) behave size/q (fn [[xs:T] [Integer] [42]]) def t:T [1 2] t     → T({[1 2]})
… canon t, `${t}`, [t]                                                             → T({[1 2]}), T({[1 2]}), [T({[1 2]})]
def U (refine Map) behave size/q (fn [[xs:U] [Integer] [42]]) def u:U {a:1} u       → U({0x1e1a7d080660})     (0x30466a816990 on the next run)
def F (refine FlexList) behave size/q (fn [[xs:F] [Integer] [42]]) def f:F (flex [1 2]) f   → F(&{[1 2]})
```

`T({[1 2]})` read back is a `syntax_error`. The print of a value walks
the type's parents for the first Behavior of a type's own, and a
refinement has none, so `t` prints as the list it is (`core/go/value.go`
`strBody`). The slot installs one — a wrapper over the Behavior the type
had (`lang/go/native/native_behave.go` `userBehavior`) — and with no
canon body it renders by the Behavior it wraps, which for a refinement
is the kernel's default: that renders a type it has no arm for as the
type's name and `fmt`'s rendering of the payload (`strDefault`'s last
arm). A refined scalar prints as before, since the default renders a
scalar by its payload; `size`, `eq`, `deq` and `cmp` are as the slot
and the type say. A walk to the bound (NUR535) counts the payload's Go
struct and slice as two levels more, so such a value is refused two
levels sooner than the list it holds. No row prints one.

**Proposed verdict:** resolve by fix — a slot with no canon body
renders the value as the type would without the slot: where the wrapped
Behavior is the default, the print goes on up the type's parents, as it
does with no slot.

---

## NUR548 — a source nested to the parser's bound costs far more than its size {#nur548}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on parser/go · loud (memory and time; the parse still ends, with its values or a boru error)

**Rule:** source nested too deeply is refused, cleanly, at a cost a host
can bear: one count over lists, maps, parens, an XML literal's elements
and its `${…}` holes stops a parse at `maxParseNestingDepth` (10,000
levels; NUR528, NUR547), so a parse's stack is bounded by its depth.

**Divergence:** below the bound, two costs grow much faster than the
source.

A hole in an XML literal is a parse of its own (`parseAt`), on a parser
of its own — the parsers of the holes around it are still parsing — so a
hole k deep holds k configured parsers at once, about 110 KB each. A
hole and its element are two levels, so the bound admits 5,000 holes
one inside another:

```
<a>${<a>${ … 1 … }</a>}</a>   5,000 holes, 50 KB   → parses: 553 MB allocated, 2.1 s
                              5,001 holes          → evaluation_limit: 289 MB, 0.8 s
```

An error inside nested interpolations is wrapped once a level, each
wrapper (`fmt.Errorf("…: %w")`) built from the whole text of the one
inside it, so the message grows by the prefix a level and building it is
quadratic in the depth:

```
`${`${ … 1 … }`}`             9,999 levels, 30 KB  → parses: 51 MB, 0.1 s
                              20,000 levels, 60 KB → evaluation_limit at 10,001: 3.1 GB, 2.0 s, a 320 KB message
<a>${<a>${ … (1 … }</a>}</a>  4,999 holes, an error at the bottom → 903 MB, 2.1 s, an 80 KB message
```

parser/ts wraps the same way, and pins it for templates
(`parser/ts/src/convert-guards.test.ts`: `` `${`${[1,,2]}`}` `` carries
the prefix twice).

**Proposed verdict:** resolve by fix, in both twins. An error is wrapped
once, however many interpolations it is inside: the prefix says it came
from one, and the count of them adds nothing. And the parse of nested
holes costs what a host can bear — the maintainer's to choose how: the
parse put under the run's budget (the `budget` item of
design/CLI-BASE-LAYER.0.md), or a bound of its own on how deep holes
nest (a program nests them a level or two; 64 would hold some 7 MB of
parsers).

---

## NUR549 — parser/ts does not bound an XML literal's nesting {#nur549}

**Status:** Pending · **Recorded:** 2026-12-04 · parser/go against parser/ts on Node 22 · quiet (no corpus row is deep enough for the parser differential to see it)

**Rule:** parser/ts is parser/go's twin, ported function by function
(the header of `parser/ts/src/xml.ts`), and `make parser-crossdiff`
holds the two to one answer for every source.

**Divergence:** parser/go counts an XML literal's elements and holes on
the nesting bound, with the containers around the literal and the
program in each hole (NUR547), and refuses the level past 10,000:

```
<a>…<a/>…</a>   10,000 elements → parses (parser/go)
                10,001          → evaluation_limit: source nesting exceeds the depth limit of 10000 — XML elements and their ${…} holes are nested too deeply
```

parser/ts's scan (`buildXmlTmpl`, `scanInterp`) counts nothing: it
recurses until Node's stack runs out, and what is left of the lex
reports the next tag name. It takes 3,000 elements, and fails before
3,200 — after time quadratic in the depth:

```
3,000 elements   → parses, 10 ms
3,200            → syntax_error: unexpected `a` — nothing valid can appear here, 0.6 s
10,000           → the same, 7.1 s
12,800           → the same, 11.0 s
```

So between 3,200 and 10,000 elements parser/go answers a value and
parser/ts an error, and past 10,000 the two refuse with different codes.

**Proposed verdict:** resolve by fix: port the count to parser/ts —
`parseAt`'s depth carried to the matcher in the parse's metadata, the
hole a level below its element, and the literal's depth added where the
conversion walk meets it (`parseDepth.xml`) — with the rows of
`parser/go/parse_depth_test.go`, and find where the time goes.

---

## NUR550 — `Fmt.render` answers a string past the cap on a word's string result {#nur550}

**Status:** Pending · **Recorded:** 2026-12-04 · measured on the CLI (lang/go) · loud (memory: the render ends, with a string larger than any string word may answer)

**Rule:** a word that builds a string from a program's values bounds
what it builds: the string words refuse a result past 256 MiB
(`maxStringResultBytes`, `lang/go/native/native_string.go`), and the
formatter abandons a layout that would build more text than its budget
(NUR535).

**Divergence:** `Fmt.render` pads each line it breaks with the indent of
the doc around it, clamped at 64 KiB a line (`formatter.RenderDoc`,
`pad`), and an `indent` doc's `by` is any integer, where
`Fmt.format-with` takes an indent of at most 4,096. So each hard line can
cost 64 KiB, and what it answers is bounded by nothing:

```
def d {fmt:"hardline"} for [0 4500] [def d {fmt:"concat" parts:[{fmt:"hardline"} d]}]
size (Fmt.render 80 {fmt:"indent" by:65536 body:d})   → 294982037: 1.1 GB of memory, 2.3 s
size (Fmt.render 80 {fmt:"indent" by:2 body:d})       → 13503
size (StringUtil.repeat 300000000 "x")                → error: repeat: result would exceed 268435456 bytes
```

The doc nests about 9,000 levels deep, within the walk's bound. Its breadth is
bounded by nothing: a parts list of n hard lines answers n × 64 KiB.

**Proposed verdict:** resolve by fix: `Fmt.render` refuses a result past
the cap the string words keep, as a boru error, or an `indent` doc's
`by` is range-checked as `Fmt.format-with`'s indent is. The maintainer's
to choose; the first bounds a wide doc as well.

---

## NUR551 — a canon body that the nesting guard refuses is shown as its failure's text {#nur551}

**Status:** Pending · **Recorded:** 2026-12-05 · measured on the CLI (lang/go) · silent (a string made of an error's text, where the program is owed the error)

**Rule:** a word whose answer is a walk takes the strict form, and a
refusal at a limit goes up as it is: an answer made up at the limit is
not the program's (NUR535). A canon body refused at the depth bound is
refused with the walk (`core.StrictFormatter`); the nesting guard's
refusal (NUR528) is a limit of the same kind, with the same code.

**Divergence:** a `behave canon/q` body whose run the nesting guard
refuses is shown as its failure, as a body's own failure is
(`userBehavior.FormatStrict`, `lang/go/native/native_behave.go`), and
the walk goes on with that text. With a chain of types, each of whose
canon body renders the value inside it:

```
def prev 1
for 12000 [
  def T (refine Map)
  behave canon/q (fn [[a:T] [String] [`<${canon (a get "inner")}>`]])
  def v:T {inner: prev}
  def prev v
]
size (canon prev)     → 20351   (the same at 40,000 types)
canon prev            → 9,999 `<`, then
                        <T canon-error: [boru/evaluation_limit]: evaluation nested too deeply — a body, a literal or an argument group inside another, past what the host gives it (unbounded recursion?)
                          -- source position unknown
                          = check for a recursion that never ends; …>
                        then 9,999 `>`
```

The program ends normally, and `canon`, `print` and an interpolation hole
each answer the text, the guard's message and hint inside it. A canon
body over a value nested past the depth bound is refused instead: with
`def D (refine List) behave canon/q (fn [[a:D] [String] [canon [a]]])`
and `d:D` holding a list nested 10,001 deep, `canon d` raises
`evaluation_limit` (`lang/go/native/behave_depth_test.go`). No row pins
the chain.

**Proposed verdict:** resolve by fix — `FormatStrict` hands up the
guard's refusal as it hands up the depth refusal. The guard knows its
refusal by identity (`refusalIn`, `core/go/evalstack.go`), so core
exports that test and the Behavior asks it; a body's own failure stays
text.
