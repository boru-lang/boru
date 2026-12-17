# praxis/go — Effects CLAUDE.md

The praxis module (`github.com/boru-lang/boru/praxis/go`) is where
boru's effects live: the words that read or change anything outside the
engine, and what they act through. So far it holds the latter, moved
whole from `lang/go` (item `praxis`, slice 1): the permissions model
(`policy`) and the capability interfaces with their implementations
(`capabilities`). The words follow from `lang` by slices. It sits below
`lang`:

```
core/go  ←  parser/go  ←  praxis/go  ←  lang/go  ←  cmd/go
```

## Pure never reaches it

The purity gate (ADR-017, `tools/puritygate`) is not run here: praxis is
the other side of its line. It holds that line from the pure side: a
module under `pure/` that requires `praxis/go`, or a pure package that
imports one of its packages, is refused (`requirements.go`,
`imports.go`). A pure word that needs something praxis has asks its
host for it, as `boru:minilang` asks for jq's clock. praxis may depend
on the pure modules; slice 1's packages need only the parser, which
`policy` reads a profile with (`parser.SafeParse`).

## What lives here

- `policy/` — the permissions model; `doc.go` is the design in brief and
  `design/PERMISSIONS.10.md` the whole of it. A profile (`profile.go`;
  read by `load.go`) compiles to a `*Compiled` (`resolve.go`), which
  answers `Check`, `CheckGlobal`, `CheckWord` and `CheckModuleCall`. The
  kernel gates its dispatch through one-method twins of its own
  (`core.WordChecker`, `core.ModuleCallChecker`; `core/go/policy_hook.go`),
  so `core` imports nothing of this package. The built-in profiles are
  `profiles/*.jsonic`, embedded by `builtin.go`; `lang/go/modules`' tests
  check the module ids they name against the real module registry.
  `Compose` (`compose.go`) is attenuation: every check passes through
  both layers, so a child narrows its parent and never widens it.
  `RequireSubset` is kept for its tests; new code uses `Compose`. A
  refusal is a `*Denied` (`error.go`), whose code `lang` copies onto the
  error a program sees (`lang/go/native/policy_error.go`).
- `capabilities/` — the host's side of a run's effects. The file system,
  `FileOps`: the operating system's (`OSFileOps`, `NewDefault`), in
  memory (`MemFileOps`, `NewMem`), a writable layer over another
  (`overlay.go`) and a read-only ZIP archive (`zipfs.go`), with handles,
  locks, memory maps, watches, temporary files, extended attributes and
  file-system information. The environment (`EnvOps`), the terminal
  probe (`StreamProbe`), the clock (`Clock`), HTTP and TLS (`httpops.go`,
  `tlsident.go`, `tlsserver.go`), and the debugger's hooks (`DebugOps`,
  `StepController`).

## Rules that bite

- **A file per platform.** An OS call goes in files with build tags —
  `_unix`, `_windows`, `_darwin`, `_linux` — and an `_other` fallback
  that refuses with an error: never a panic, never an emulation. The one
  no-op is a file lock on wasm (`lock_other.go`), which says why. Vet
  every target after a change: linux, darwin, windows, freebsd, js/wasm,
  wasip1, linux/386 and linux/arm (`GOOS=… GOARCH=… go vet ./...`).
- **The native runs.** `.github/workflows/platforms.yml` runs the file
  system's portability tests natively — on Linux for every pull request,
  on macOS and Windows daily — by name:
  `go test ./praxis/go/capabilities -run 'TestPortable|TestOSLock|TestOSMmap|TestMemLock|TestMemMmap|TestDifferentialLockMmap'`.
  A test renamed out of that pattern drops out of them.
- **Seams.** The OS calls a test fails on purpose are package variables
  (`flockFn`, `statfsFn`, `newFsnotifyWatcher`, `osFileStat`,
  `closeTempFile`, …; `policy/seams.go`): the pattern of
  `design/TEST-SEAMS.10.md`. A test that swaps one restores it with
  `t.Cleanup`, and none of the module's tests runs in parallel.
- **32 bits.** The module is in `make test-32bit`: a size or an offset
  that can pass 2^31 is an `int64`, never an `int`.
- **Coverage (ADR-008).** Every reachable statement, as everywhere; a
  provably unreachable guard carries `//covergate:allow <reason>`. The
  `_other` files are not compiled on the gate's platform and carry no
  obligation there.
- **No forwarding package.** `lang/go/policy` and `lang/go/capabilities`
  are gone. `lang` re-exports in its root package the types a host
  names (`lang.Policy`, `lang.FileOps`, `lang.Clock`, `lang.HTTPOps`, …);
  every other importer names the praxis path.

## Build and test

```bash
cd praxis/go && go test ./...                # the module's own tests
cd praxis/go && go test -race -short ./...   # as make test-race runs them
make test-32bit                              # linux/386 and linux/arm
make commit-gate                             # before every commit
```

The language's tests of the capabilities and the policy — through the
words that use them — stay in `lang` with the words, and move here with
them.

## What comes next

The words come here from `lang` by slices (design/CLI-BASE-LAYER.0.md
§3.6 and §11): `print` with `help` and `describe`; `boru:io`, file I/O
and file info; the environment; `boru:time-util`; `boru:rand`; processes
and services; fetch, `boru:net` and TLS; `boru:log`; `boru:tui`;
`boru:vault`; `boru:debug`, `vm`, `repl` and `test`; and the file loader
of modules. Each slice leaves `lang.New()` as it was — the signature
comparison and the corpus are main's — and is recorded in the plan.
