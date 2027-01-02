# Releasing boru

The `boru` CLI and the libraries under it are distributed as Go modules.
The CLI installs with:

```bash
go install github.com/boru-lang/boru/cmd/go/boru@latest
```

and a library is required by its module path, at its own version:

```bash
go get github.com/boru-lang/boru/host/go@latest
```

## How the modules fit together

This repo is a **multi-module** monorepo. Fourteen modules are published:

| Module | Path | Depends on |
|---|---|---|
| kernel | `github.com/boru-lang/boru/core/go` | — |
| parser | `github.com/boru-lang/boru/parser/go` | core/go |
| check pass | `github.com/boru-lang/boru/check/go` | core/go |
| base layer | `github.com/boru-lang/boru/basic/go` | core/go, parser/go |
| pure words | `github.com/boru-lang/boru/pure/go` | core/go, check/go (parser/go for its tests) |
| formats | `github.com/boru-lang/boru/pure/format/go` | core/go, parser/go, pure/go |
| query languages | `github.com/boru-lang/boru/pure/query/go` | core/go, check/go, pure/go (parser/go for its tests) |
| embedding | `github.com/boru-lang/boru/host/go` | core/go, parser/go, check/go (basic/go and pure/go for its tests) |
| terminal | `github.com/boru-lang/boru/host/term/go` | host/go, chzyer/readline (basic/go and pure/go for its tests) |
| effects | `github.com/boru-lang/boru/praxis/go` | core/go, parser/go, pure/go (basic/go for its tests) |
| SQLite table store | `github.com/boru-lang/boru/praxis/sqlite/go` | core/go, pure/go, praxis/go (basic/go and parser/go for its tests) |
| API words | `github.com/boru-lang/boru/praxis/sdk/go` | core/go, check/go, pure/go, praxis/go, voxgig/udk (basic/go and parser/go for its tests) |
| language | `github.com/boru-lang/boru/lang/go` | core/go, check/go, parser/go, basic/go, pure/go, pure/format/go, pure/query/go, praxis/go, praxis/sqlite/go, praxis/sdk/go |
| CLI | `github.com/boru-lang/boru/cmd/go` | lang/go (and the pieces below it) |

`examples/go`, `calc/go`, `wpg`, `test/go`, `test/specfix`, `test/solardemo`
and `tools/vetcopies` are development-only and are not published.
(`examples/go` is what a release is tried with, all the same: see
[what a release is checked for](#what-a-release-is-checked-for).)

**The list is data.** The published modules are the Makefile's
`PUBLISHED_MODULES`, one line, each module after the ones it requires.
The release script reads that line from the commit it releases, and each
module's siblings from the module's own `go.mod`; it refuses a list that is
out of order and a module that requires a sibling the list does not hold. A
new published module is a word on that line.

### On `main`, a module builds against the sibling beside it

On `main` every module requires its siblings at `v0.0.0` and replaces each
with the directory beside it (`replace … => ../../core/go`); `go.work`
lists every module on top of that. This is how `main` stays, before a
release and after one:

- **One commit can change two modules.** A function added to `core/go` and
  used in `pure/go` builds at once, in the workspace and on `pure/go`'s own
  `go.mod`.
- **The checks that build a module on its own `go.mod` see the tree.** The
  tidy check (`scripts/updates.sh`), the module-cache lane
  (`make test-modcache`) and the vulnerability gate each run with the
  workspace off. A `go.mod` that pinned the last release instead would hand
  them the released sibling, not the one in the commit: the first change
  across two modules would fail them, and the tidy check fails on the pins
  themselves, because the modules that are not published still replace
  their siblings.

So the version pins are **not on `main`**. They are on the release.

### What a release tags

`go install <pkg>@<version>` refuses a module whose `go.mod` has a `replace`
directive, and whoever requires a library ignores the library's replaces.
A published `go.mod` therefore has none, and requires each sibling at a
version that exists. A release makes those `go.mod` files as a line of
commits of its own, on top of the commit it releases:

```
main      … ── C ─────────────────────────── M ── …      M: the release merged in, as history
                \                           /
release          core ── parser ── … ── cmd              one commit a module, each tagged
```

- For each module, in order: a commit that drops the sibling `replace`
  lines, requires each sibling at the version this release gives it, runs
  `go mod tidy`, and — for the CLI — sets the version `boru -version` says.
  The commit is tagged `<module>/vX.Y.Z`. Each module is tagged before the
  next one pins it, so every published `go.mod` names versions that exist.
  (A module with nothing to pin, the kernel, is tagged on `C` itself.)
- The `release` branch moves to the last of those commits.
- `main` takes the line by a merge that keeps `main`'s own files
  (`git merge -s ours`): no file of `main` changes, so the merge cannot
  conflict whatever `main` has gained since `C`. What it adds is ancestry —
  every tag is an ancestor of `main`, so a later commit's pseudo-version
  sorts after the release, and the next release finds the last one in its
  history.

A replace or an exclude of a module from elsewhere stops the release: the
script drops only the sibling replaces, and publishes no `go.mod` that has
either left.

## Cutting a release

Releases are cut by the **Release** workflow (`.github/workflows/release.yml`), from
the last commit on `main` that the daily build passed:

```bash
gh workflow run release.yml                    # a dry run: all of it but the push
gh workflow run release.yml -f dry-run=false   # the release
```

1. **The gate** (`scripts/release-gate.sh`). The commit — by default the head of the
   newest successful daily build on `main`, or the workflow's `commit` input — must
   be on `main`, and both CI (its push run) and the daily build must have passed it:
   nothing ships that only Linux has seen. It must also contain the last release.
   To release something newer, run the daily build on `main` first
   (`gh workflow run daily.yml`) and release once it is green.
2. **The vulnerability gate, on the day** (`scripts/ci-steps.sh vuln-commit`). The
   commit passed the gate when CI and the daily build ran on it, and a
   vulnerability published since would be in the release for good. So the gate
   (`scripts/vuln.sh`) runs once more, with the day's database, over the commit's
   own files: a module that reaches a known vulnerability in a dependency stops
   the release, and the fix is a pull request that raises the requirement. A dry
   run is held to it too.
3. **The release** (`scripts/release.sh`), in four steps, of which only the last
   changes anything outside the run:
   1. It reads the remote: `main`, the `release` branch, the tags. The next versions
      come from the remote's tags, not from the checkout's.
   2. It builds the release line in a **scratch repository** — the checkout's files,
      branches and tags are not touched — beside the tags the remote has of its
      modules, as it will stand there. The `go` command reads this repository's
      modules from the tags just made, by its own VCS code, into a module cache of
      the run's own: a version that is never pushed must not be left in the
      machine's module cache, where it would stand in for the real one.
   3. It **checks the release as built** (`scripts/release-verify.sh`,
      [below](#what-a-release-is-checked-for)): the command, every module, and the
      examples, each from outside the repository. And it says
      [what changed in each module's API](#what-changed-in-the-api) since the
      release before, on the workflow's page.
   4. It pushes the tags, the `release` branch and `main` in **one atomic push**:
      all of them, or none.
4. **The same check against GitHub, and then the public routes.** The workflow
   starts CI on `main`, because its own push starts no workflow, and runs the check
   again, this time on what GitHub serves. Then it asks the **public proxy** and the
   **checksum database** for every module of the release (`RELEASE_PUBLIC=1`): the
   route most people get a module by. Each of the two fetches a version when it is
   first asked for, so the step asks until they have every module — for up to
   thirty-five minutes: the proxy may keep a "no such version" for half an hour —
   and holds what they give to what the tags hold. If the time runs out, the
   release is pushed all the same, and stands: the step fails, and says how to ask
   again.

Whatever fails before the push leaves the remote as it was. A push that is refused —
`main` moved while the release was being built, say — publishes nothing: run the
workflow again. There is no half-made release to finish by hand.

**One refusal would be GitHub's own.** The push is made with the workflow's token,
which cannot be given the permission to add or change a workflow file (a file of
`.github/workflows`). What GitHub documents for the `workflow` scope, which gives a
personal token that permission, is that a workflow file needs none where the same
file, path and contents, is on another branch of the repository. A release changes
no workflow file — its commits change `go.mod` and `go.sum` files, and `main` keeps
its own — but the `release` branch and the tags hold the workflow files of the
commit released, and those are on `main` only until `main` changes one. The first
release was of `main`'s head, and GitHub took its push whole. What it does with a
commit whose workflow files are no longer `main`'s has not been seen. So where
`main` has changed a workflow file since the commit the gate would take, **release
`main`'s head**: run the daily build on `main` first, as in step 1. A push that
GitHub refuses for this says `refusing to allow a GitHub App to create or update
workflow` and names the file, and like any refused push it publishes nothing. A dry
run cannot show it: it pushes nothing.

### What a release is checked for

`scripts/release-verify.sh [VERSION]` checks a release from outside the repository,
as the people who use it meet it. Each step runs in a directory with no `go.mod` and
no workspace around it but what the check puts there, so nothing of a checkout
stands in for a published module.

- **The command.** Installed by its version, the way a user installs it
  (`go install …/cmd/go/boru@vX.Y.Z`), and run: it says the version released.
- **Every module.** Fetched at the tag this release gave it, and there with its
  `LICENSE` file: the `go` command gives a module in a subdirectory the
  repository's, by that name alone, and pkg.go.dev shows no documentation for a
  module without one. Then required by a module that has nothing else, and every
  package of it built there — the ones no command of the repository's uses among
  them. A library whose `go.mod` names a sibling version nobody tagged builds for
  nobody, and the install of the command does not say so: the command requires
  that sibling at its tag itself.
- **The examples.** `examples/go` as the release has it — the programs a host is
  written after — with each directory beside it replaced by the published module:
  every one builds to a program, `go vet` passes them, and their own tests pass. A
  replace or an exclude of the examples' own stops the check, and so does a
  sibling that is not published: a host written after the examples has none of
  them.
- **The public routes**, where they are asked for (`RELEASE_PUBLIC=1`, of a release
  that is on GitHub). Every module once more, as somebody gets it who has set
  nothing: through the public proxy (`proxy.golang.org`), and held by the `go`
  command to what the checksum database (`sum.golang.org`) has for it. The check
  asks as that somebody would — with none of what the machine's owner has told the
  `go` command (a `GOPRIVATE` that covers this repository, in the environment or
  from `go env -w`, would send it to GitHub itself, past both), into a module cache
  that holds nothing — and again every twenty seconds for what it was not given,
  until the time is up (`RELEASE_PUBLIC_WAIT`, 2100 seconds). Each wait says what
  the `go` command was told of the first module it did not get: a `404 Not Found`
  is a version that one of the two does not have yet, and anything else is worth a
  look. What the two give is then compared with what the tag holds, by the `go`
  command's two hashes of a module: of its files, and of its `go.mod`. Neither of
  the two ever takes other content for a version it has. A version that somebody
  asked for before its tag was moved, or made again, is served as it was then, to
  everybody: the check says so at once, and the remedy is another release, in
  which every module gets a new version.

Which tags are the release's: the command's is the one named (by default the newest
`cmd/go/vX.Y.Z` where the release is), and a module's is its highest among the
commits since the release before. A release tags every module, so a module's tag
from an earlier release is not this one's, and neither is one somebody made by hand
on `main` since.

For the first three checks this repository's modules are read straight from the
repository — the release as built, or GitHub — by the `go` command's own VCS code,
and not through the public proxy or the checksum database: each fetches a version on
its first request, and may not have a tag just pushed. They go into a module cache
of the run's own, wherever the release is: the machine's may hold a version already,
from wherever it first came, and a check answered from there has read nothing. The
public routes are asked last, when the three have passed.

### What changed in the API

A release says what changed in each module's API since the release before. The
Release workflow's page has it below the versions, for a dry run too — which is
where to read it *before* the release is made. Run by hand, with no such page,
`scripts/release.sh` prints it.

- **What is compared.** For each module, what another module can import of it — the
  exported names of its packages that are not `internal` — at this release's
  version, against the same at the version the release before gave it. A module
  the release before did not have is said to be new; one that this release no
  longer has, to be published no more.
- **With what.** `apidiff`, the Go team's tool
  (`golang.org/x/exp/cmd/apidiff`), at the version `scripts/release-verify.sh`
  names (`APIDIFF`). The check builds it for the run: the `go` command takes the
  tool's modules from the machine's module cache, or else from its proxy, and
  holds them to the checksum database as it does any module. The tool lists a
  module's changes under two headings. An **incompatible** change is one that a
  program built on the version before may not build with: a name removed, a
  signature changed, a constant given another value. A **compatible** one adds.
- **What it reads.** The packages that the system it runs on builds: a release
  made by the workflow reads what Linux builds. It reads a command's own package
  like any other, though nobody imports one.
- **It is a report, and no check.** Nothing in it stops a release, and no version
  is chosen by it: a module with an incompatible change is released at the version
  it was given (`RELEASE_VERSIONS`, or one patch on). If the tool cannot be built,
  or a module cannot be read at one of its two versions, the report says so, with
  what the `go` command or the tool said, and the release goes on.
- **A first release** has nothing before it, and says so. So does every rehearsal
  in CI, whose checkout has no tags.

The same report for a release that is out, written after whatever the file holds:

```bash
RELEASE_API_REPORT="$PWD/api.md" scripts/release-verify.sh v0.3.0
```

`apidiff` reads what the Go release in use writes of a package it has compiled, so
a new Go line may want a newer `apidiff`. The release tests run the real one
(below) and fail where it cannot read: the remedy is a newer version in `APIDIFF`.
No update bot sees that line.

### A dry run, and a rehearsal

- A **dry run** (`dry-run`, the workflow's default; `DRY_RUN=1` for the script) is
  the release without its push: the line is built and checked, and the run says what
  it would push. The workflow's page lists the versions, and what changed in each
  module's API.
- A **rehearsal** (`make release-rehearsal`, `scripts/release-rehearsal.sh [COMMIT]`)
  is the release *with* its push — to a scratch remote on the machine, made for the
  run and removed after it. It then looks at what the release put there: one new tag
  for every module and no other, each on the release branch with no `replace`; the
  release among `main`'s ancestors; `main`'s files as they were. (The new tags, not
  each module's highest: a pre-release tag in the repository sorts above every
  release.) And it runs the check from that remote, as the workflow does after a
  release. It releases any commit, on `main` or not, so **CI rehearses the release
  of every pull request** (the `release-rehearsal` job): a `go.mod` that cannot be
  pinned, a module that does not build from its tag, an example that fails on the
  published modules — each is found by the change that causes it, not on the day
  of a release. The scratch remote starts with the tags and the release branch
  that the checkout has: in a checkout that has the releases so far, the rehearsal
  is of the next one, and says what it would change in each module's API.

Locally, `make release` (or `scripts/release.sh`) runs the same release from `HEAD`,
gated instead by a full `make test` — run in the scratch repository, on the commit
released, not on what the checkout happens to hold. `DRY_RUN=1 make release` is the
dry run. Run it where the whole suite is green; some host-backend and clipboard vault
tests only pass on a configured host.

`DRY_RUN` and `RELEASE_GATED` are `1` or `0`. The script refuses any other value
before it reads the remote — `DRY_RUN=true` is not a dry run, and taken for "not `1`"
it would be the release — and an empty `DRY_RUN` with them, which is what
`DRY_RUN=$dry` gives where nothing set `dry`. It refuses a `RELEASE_REMOTE` that is
set and empty the same way: that is not `origin`.

The three scripts have tests of their own (`make test-release`, the `test-release`
job; `test/go/release`): each runs on a made-up repository of three modules and
their examples, and a remote in the test's own directory, with the real `go`
command and git. A change to a release script is tried there — a release cannot be
tried where it counts. Nor can the public proxy be asked for a release that is on
one machine: the tests stand in for it, and for the checksum database, with a
server of their own — and every test names a listener as the proxy of all that
leaves the machine, which fails the test that reaches it. One thing is fetched,
by the tests themselves and not by a script under test: the modules `apidiff` is
built from, once, where the machine's module cache does not have them.

### Versions

"Bump patch when publishing anything." Each module advances its own patch
independently (they need not share a number): its next version is the patch after
its last `<module>/vX.Y.Z` tag, or `v0.0.1` for a first release. `cmd/go`'s version
is also what `boru -version` says.

A version that is not the next patch — a minor step, the first `1.0.0` — is named:

```bash
gh workflow run release.yml -f versions='core/go=0.2.0 lang/go=0.2.0'
RELEASE_VERSIONS='core/go=0.2.0 lang/go=0.2.0' DRY_RUN=1 make release
```

The modules not named get their next patch. A version named must be above the
module's last, and below 2: Go wants a major version above 1 in the module's path as
well, which the script does not write.

### The release branch

`release` only ever moves forward, to a commit on `main` plus that release's version
pins. A fix to a release is a fix on `main` (a pull request as usual) and a new
release, which also ships everything else merged since. Nothing is cherry-picked onto
`release`.

### Between releases

Consume the tags. On `main` a module requires its siblings at `v0.0.0`, a version
nobody tagged, so:

- `go get <module>@main` fails for a module that requires a sibling
  (`reading …/core/go/go.mod at revision core/go/v0.0.0: unknown revision`). Only a
  program that already requires those siblings at their tags can take one module at
  a commit of `main`, and it then builds that module with the released siblings, not
  the ones the commit was tested with.
- `go install …/cmd/go/boru@main` is refused, for the `replace` lines.

A commit between two releases is built from a checkout.

## After a release

The workflow checks the release itself (`scripts/release-verify.sh`). By hand, from a
checkout:

```bash
scripts/release-verify.sh                    # the newest release on origin
scripts/release-verify.sh v0.0.1             # the release whose command is at that version
RELEASE_PUBLIC=1 scripts/release-verify.sh   # and what the public proxy and the checksum database give
RELEASE_API_REPORT="$PWD/api.md" scripts/release-verify.sh   # and what changed in each module's API, into the file
```

`go install …@latest` and `go list -m -versions` may lag behind a release for a
while: the proxy does not renew its list of a module's versions at once. A version
asked for by its number is there as soon as the check above has passed.

And from anywhere:

```bash
go install github.com/boru-lang/boru/cmd/go/boru@latest
boru -version
```

**The release's page on GitHub is made by hand.** The workflow pushes tags and
makes no GitHub release, and until there is one GitHub's list of releases still
shows the release before as the latest. The page goes on the command's tag,
`cmd/go/vX.Y.Z`, which is the `release` branch's head, and is marked as the latest.
It says what a reader of fourteen tags cannot see: the table of modules and
versions, the Go floor, and what changed for a program and for a host since the
release before. The run's summary has the table, and below it
[what changed in each module's API](#what-changed-in-the-api), which is where the
last of the three starts.

```bash
gh release create cmd/go/vX.Y.Z --title "boru vX.Y.Z" --notes-file notes.md --latest
```

**The release watch** (`.github/workflows/release-watch.yml`) scans the `release`
branch every day from then on, with that day's vulnerability gate: the modules the
release publishes. `gh workflow run release-watch.yml -f ref=release` runs it at
once, and reports nothing.
