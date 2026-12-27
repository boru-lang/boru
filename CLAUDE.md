# CLAUDE.md

The agent guide for this repository is **[AGENTS.md](AGENTS.md)** — read it
first. It is a top-level router: it points you at the right documentation
for the task at hand and explains how to discover the language and the CLI
straight from the tool with **`boru describe`** (words, categories, modules)
and **`boru help`** (the CLI's subcommands).

## Argument order — one rule, no exceptions

Read this before writing a line of boru. A call binds its arguments **in
signature order**: matching fills positions from the **forward stack**
(the tokens written after the word, in written order) up to that
signature's barrier, then fills every remaining position from the **value
stack** in reverse — top of stack first, then next-deeper.

That is the whole rule, at every arity. **Two-argument words are not a
special case, and there is no "swap form."** Both phrasings are legacy
misunderstandings; if you meet one in a doc, a comment, or a review, fix
it. A call form only chooses where the split falls.

Two consequences follow, and they are the ones that surprise people:

- Put every operand on the value stack and you get **Forth order** —
  `10 3 sub` is `7`.
- Write every operand after the word and you get **written order**, which
  for a non-commutative word reads backwards — `sub 1 3` is `2`, because
  `sub` computes `args[1] - args[0]`.

Surface style ([STYLE-GUIDE.md](STYLE-GUIDE.md) §S2): **infix** for the
two-argument words convention reads as operators — `add`, `sub`, `mul`,
`div`, `mod`, `pow`, `and`, `or`, `lt`, `lte`, `gt`, `gte`, `eq`, `neq`
(`1 add 2`, `10 sub 3`, `n lte 1`) — and **forward form `f a b c`** for
everything else.

For a fast, structured orientation, the repository also ships a
**project knowledge graph** — modules, packages, docs, tools, and
concepts with evidence-backed relations. **Read
[kg/out/graph.md](kg/out/graph.md)**: it is the short outline, with the
module dependency view (what each Go module depends on and what depends
on it, read from `go.work` and every `go.mod`) first. The full bundle is
[kg/out/graph.json](kg/out/graph.json) — the machine contract, and far
too large to read whole. Guide: [kg/README.md](kg/README.md); check the
graph against the tree with `make -C kg verify`.

Module-specific deep guides — read the relevant one **before** changing
that module:

- Interpreter kernel (types, values, matching, the step loop; the kernel conventions): [core/go/CLAUDE.md](core/go/CLAUDE.md)
- Parser (the standalone front end: source text → `[]core.Value`; a leaf over core, gated at 100%): [parser/go/CLAUDE.md](parser/go/CLAUDE.md)
- Type checker (the check module: analysis pass, carriers, diagnostics; kernel conventions apply): [check/go/CLAUDE.md](check/go/CLAUDE.md)
- Base language layer (fundamental words, predefined content types): [basic/go/CLAUDE.md](basic/go/CLAUDE.md)
- Pure words (the words that compute and change nothing; the purity gate): [pure/go/CLAUDE.md](pure/go/CLAUDE.md)
- Effects (the permissions model, the capability implementations and the words that act on the world: output, files, processes, the network, the effectful modules): [praxis/go/CLAUDE.md](praxis/go/CLAUDE.md)
- The SQLite table store (the store a read of a table fills and `boru:query` reads, opened on first use): [praxis/sqlite/go/CLAUDE.md](praxis/sqlite/go/CLAUDE.md)
- The API words (`list`, `create`, `load`, `update` and `remove` over an SDK entity, and `boru:net`'s `prepare` and `direct`; the SDKs bound to the run) and `boru:model`: [praxis/sdk/go/CLAUDE.md](praxis/sdk/go/CLAUDE.md)
- Language layer (native words, modules, registry): [lang/go/CLAUDE.md](lang/go/CLAUDE.md)
- Embedding layer (the engine a Go program embeds boru with: the one recipe every registry is built by, the static check's twin registry, the one error type): [host/go/CLAUDE.md](host/go/CLAUDE.md)
- Knowledge-graph pipeline (schema, ids, resolution, validation): [kg/README.md](kg/README.md)

Before committing, run the **commit gate** from the repo root — three
minutes or less, on what the change touched:

```bash
make commit-gate
```

It runs gofmt, vet and golangci-lint on the touched modules (in parallel),
the no-copy ratchet on them (`make vet-copies`: every module's copies of a
`core.Datum` — what a `core.Value` handle refers to — against
`tools/vetcopies/ceilings.tsv`, zero everywhere and only going down; see
`core/go/CLAUDE.md` "Values are not copied"), the touched modules' unit
tests (the changed packages of `lang/go` and `cmd/go`), the langspec gates
over a smoke corpus plus every spec file the change touched, the release
scripts' tests (`make test-release`) when a release script or those tests
changed, the purity gate (`make purity-gate`) when a pure module, its gate
or the kernel changed, the knowledge graph when docs, tooling or a `go.mod`
changed — with the graph pipeline's own suite (`make -C kg check test`)
when the pipeline's code did — and the dependency-update check
(`scripts/updates.sh`: the update bot's module list, and every `go.mod`
and `go.sum` tidy) when a `go.mod`, a `go.sum` or `go.work` did
(`scripts/commit-gate.sh` is the definition). Before a push, `make
ci-local` runs exactly the steps CI runs (`scripts/ci-steps.sh` is the
one definition both share); CI runs the
same steps as parallel jobs, each under the same three-minute ceiling. Two
switches make iteration fast: `BORU_SPEC_FILES=callbacks.tsv,fold-*.tsv`
restricts every corpus walk in `test/go/langspec` to the named spec files
(the gates over one family run in seconds; every per-row verdict still
asserts, so a regression in that family fails the filtered run), and
`BORU_DIRECTION_GATES=1` arms the direction lane — the gates against
their END STATE, red by design until the design's end state is reached
(`make test-direction`; the default lane asserts only the regression
ceilings and is what blocks). `make gate-status` prints every gate's live
value against both numbers; CI renders the same table into every run's
summary from the langspec shards.

Every lane runs `go test` with `-count=1`. **By hand, pass it too after an
edit to a spec file, a script or a document**: Go's test cache does not
see a change outside the test's own module — and the spec corpora are
outside — so without the flag the answer is `ok (cached)`, from before
the edit (AGENTS.md, *Build, test, verify*).

`make cover-gate` enforces **ADR-008**: 100% unit-test coverage of every
reachable Go statement (the sole exclusions are provably-unreachable guards
marked with a proof-carrying `//covergate:allow <reason>` comment on the
guard's opening line — see `design/COVERAGE-ALLOWLIST.10.md`). CI checks it
on every pull request: the test jobs write coverage profiles as they run,
and the `coverage` job merges them against the floor. `cover-gate.yml`
re-profiles every module nightly as the backstop; locally `make cover-gate`
is the full form (cached per module, about half an hour cold).

If your change touches the repository's structure, tooling, or
documentation set, also keep the project knowledge graph current:
update [kg/project/boru-project.jsonic](kg/project/boru-project.jsonic)
and rebuild the committed bundle with `make -C kg graph` (see
[kg/README.md](kg/README.md)); `make -C kg check test` verifies the
pipeline itself.

> **The kg gate is active.** A change to an input the graph digests
> (go.work, the Go package list, the project file or a document it cites,
> and of a go.mod its module path and its requirements on sibling
> modules) needs `make -C kg graph` and the rebuilt `kg/out/graph.*`
> committed; `make -C kg verify` checks it. The rest of a go.mod is not
> an input — the graph takes nothing else from it — so a third-party
> version bump leaves the graph current. (It was off from 2026-09-20 to
> 2026-09-28 while the then-compiled pipeline failed; the compiler lane has
> since been removed and the pipeline runs on the interpreter.)
