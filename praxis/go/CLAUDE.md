# praxis/go — Effects CLAUDE.md

The praxis module (`github.com/boru-lang/boru/praxis/go`) is where
boru's effects live: the words that read or change anything outside the
engine, and what they act through. So far it holds the latter, moved
whole from `lang/go` (item `praxis`, slice 1): the permissions model
(`policy`) and the capability interfaces with their implementations
(`capabilities`); from slice 2, the machinery of three modules that are
to follow — the terminal toolkit (`tuikit`), the strict stack form and
the shrinker (`stackform`, `modules/test/shrink`), and the debug server
(`debugserve`); from slice 3, the slots a registry holds the
capabilities in, with their accessors (the root package, `praxis`);
from slice 4, its first words, each set in a leaf package of its own:
`print` (`output`) and the source-location words `__folder` and `__file`
(`fileinfo`); from slice 5, its first native module, `boru:rand`
(`modules/rand`); from slice 6, `boru:time-util` (`modules/timeutil`);
from slice 7, `boru:log` (`modules/log`); from slice 8, `boru:io`, with
the file, stream and environment words (`modules/io`); from slice 9,
the words of the process model — processes, services and the Patrun
table they route through (`process`); from slice 10, `boru:net`, with
fetch, the sockets, the codecs and TLS (`modules/net`); from slice 11,
`boru:tui` and `boru:vault` (`modules/tui`, `modules/vault`), whose
terminal and vault are the host's to give; from slice 12, the loader of
the modules a file holds (`loader`), the two hooks the module words
leave to the host; from slice 13, the `help` and `describe` words,
with the members a value of a type answers (`describe`); from
slice 14, the scaffold of a native module written in boru (`bodymod`)
and the first three built on it, `boru:cli`, `boru:sift` and
`boru:vault-tui` (`modules/cli`, `modules/sift`, `modules/vaulttui`);
from slice 15, `boru:test` (`modules/test`), a body on the same
scaffold with its test words in Go; from slice 16, `boru:vm`
(`modules/vm`), whose sandboxes run on registries the host builds, and
`boru:repl` (`modules/repl`), a body on the scaffold that imports
`boru:net` and `boru:vm`; and, from slice 17, `boru:debug`
(`modules/debug`), whose module list and disassembler's registry are
the host's to lend.
The other words follow from `lang` by slices.
It sits below `lang`:

```
core/go  ←  parser/go  ←  pure/go  ←  praxis/go  ←  lang/go  ←  cmd/go
```

## Pure never reaches it

The purity gate (ADR-017, `tools/puritygate`) is not run here: praxis is
the other side of its line. It holds that line from the pure side: a
module under `pure/` that requires `praxis/go`, or a pure package that
imports one of its packages, is refused (`requirements.go`,
`imports.go`). A pure word that needs something praxis has asks its
host for it, as `boru:minilang` asks for jq's clock. praxis may depend
on the pure modules, and does: `debugserve` lists the words from
`pure/go/help`'s index. `policy` reads a profile with the parser
(`parser.SafeParse`); `stackform`, the shrinker and `debugserve` work
with the kernel's values and registry; `tuikit` needs only the standard
library, `output` and `fileinfo` only the kernel, `modules/rand` the
kernel and pure's native-module kit, `modules/timeutil` the kernel,
the checker (`await`'s check-mode model), basic's content types and
pure's kit, `modules/log` the kernel, basic's content types (a
record's timestamp is a DateTime), the permissions model (its gates
read the policy slot themselves) and pure's kit, and `modules/io` the
kernel, the checker (its words' check-mode return models), basic, the
root package with `capabilities` and `policy`, pure's kit and
`pure/format` (the formats a read decodes with), and `process` the
kernel, the checker (a typed Patrun's check models read a store's
shape, `check.StoreShapeOf`), basic and its content package (the handle
types), and the root package with `policy` (`spawn`'s gate), and
`modules/net` the kernel, the checker (its words' check-mode models and
the mirrors of its option checks), basic and its content package, the
root package with `capabilities` and `policy` (a fetch's transport, the
network gate), `process` (a connected endpoint is a remote Service) and
pure's kit; `modules/tui` the kernel, the checker (its words' check-mode
models), basic and its content package (an app's Pid), the root package
with `policy` (the `terminal` gate), `process` (an app may be a service,
which owns its state), `modules/net` (`Tui.serve` listens under the
network gate, gives a failed listen boru:net's codes and encodes what it
sends as boru:net's JSON codec does), `tuikit` and pure's kit; and
`modules/vault` the kernel, the checker, basic, the root package with
`capabilities` and `policy` (a credential's request, the `vault` gate),
`modules/net` (a vault identity is a TLS client identity) and pure's
kit; and `loader` the kernel, the root package with `capabilities` and
`policy` (a body's file access, the gate of a file module's import),
`modules/io` (a data file reads as boru:io's `read` does, and a body
takes the slots of its importer's formats), pure (a body runs as the
module words run one, `RunModuleBodyCover`) and `pure/format` (the
default extensions); and `describe` the kernel, the root package with
`capabilities` (the file system an example is lent), `loader` (a module
a page names loads as `import` loads it), pure (the returns it infers
for a word, the specs it renders, a module's exports) and
`pure/go/help` (the documentation it renders); `bodymod` the kernel
alone (what a body needs of the language is the host's to install);
`modules/cli`, `modules/sift` and `modules/vaulttui` the kernel,
`bodymod` and pure's kit — the modules their bodies import (`boru:io`,
`boru:tui`, `boru:vault`, pure's utilities, pure/query's
`boru:minilang`) are reached through the host's resolver at import, not
linked; `modules/test` the kernel, the checker (its assertions'
check-mode models), `bodymod`, pure's kit, `modules/rand` (the words a
replayed generator calls), `stackform` and `modules/test/shrink`;
`modules/vm` the kernel, the checker (`Vm.check`'s analysis), the root
package (the importer's policy, `HostPolicy`), `policy` (the built-in
profiles, a policy given as data, `Compose`) and pure's kit — the
registry a sandbox runs on is the host's to build; `modules/repl`
the kernel, `bodymod` and pure's kit, the `boru:net` and `boru:vm` its
body imports reached through the host's resolver; and `modules/debug`
the kernel, the checker (`Debug.parse`'s check-mode model), the root
package with `capabilities` (the debugger's hooks, the run's clock),
`describe` (`Debug.explain`'s text), `stackform` (`Debug.disasm`) and
pure's kit with `pure/go/modules` (the self-knowledge constructor) — the
modules it lists and the registry it disassembles on are the host's.

## What lives here

- `modules/rand/` — `boru:rand` (`rand.go`, `docs.go`), the first of
  praxis's native modules, built on pure's kit (`pure.NativeModule`,
  `pure.ModuleHome`, `pure.Wrap`). `Module` seeds the generator a
  registry's import builds from the wall clock; `ModuleWith` takes the
  seed from the host, and `lang` gives it the run's clock
  (`lang/go/modules/rand_host.go`), so a fixed clock — the spec runner's —
  fixes what an unseeded program draws. A registry builds the module at
  its first import and a later import there binds the same generator;
  `Rand.with-seed N` makes a generator of its own over a home of its own.
  `Instance` and `Natives` are boru:test's: the seeded map check-prop
  binds to `r`, and the words its shrinker replays a generator's stack
  form with, under their dispatch names (`rand-int`, …). It imports the
  kernel and pure only; `newHome` is its seam. Its error code,
  `rand_error`, is registered by `lang`.
- `modules/timeutil/` — `boru:time-util` (`timeutil.go`, `words.go`,
  `arith.go`, `async.go`, `await.go`, `docs.go`), built on pure's kit as
  `modules/rand` is, over the temporal types of basic's content package,
  which the build mints on the import's home from the importing
  registry's counter (`content.MintTemporalModuleTypes`). `Module` reads
  the wall clock; `ModuleWith` takes the clock from the host, and `lang`
  gives it the run's (`lang/go/modules/time_host.go`), so the spec
  runner's fixed clock fixes `TimeUtil.now`, `now-local`, `today`,
  `today-utc` and `elapsed`. `arith.go` builds the `add`, `sub`, `div` and
  `mod` extensions an import transplants onto the bare words, anchored
  on the minted types; `async.go` `now` and the words that wait (`sleep`,
  `timeout`, `interval`, `await`, `cancel`): a body runs on a fork of
  the importing program's registry, and a sleep or an interval's ticking
  ends with the run's context;
  `await.go` the branch boundary, which refuses a branch that reaches a
  mutable container (`not_sendable`: concurrent branches cannot share
  one), and `await`'s check-mode model.
  `AsyncNatives` is the waiting words for a registry without the
  module: `lang`'s test harnesses register them bare. Its error codes
  are registered by `lang`. Every row of `lang/spec/module-time.tsv`
  runs in its own tests, on the kernel, `basic`, `pure` and the module.
- `modules/log/` — `boru:log` (`log.go`, `words.go`, `logger.go`,
  `sinks.go`, `span.go`, `metrics.go`, `docs.go`; `log.go`'s package
  comment is the design in brief, design/LOG-MODULE.10.md the whole),
  built on pure's kit as `modules/rand` is. `Module` stamps records from
  the wall clock; `ModuleWith` takes the clock from the host, and `lang`
  gives it the run's (`lang/go/modules/log_host.go`). The sinks are the
  importing registry's, in a slot the package owns (`CapSinks`): a host
  installs a `SinkRegistry` of its own (`SetHostSinks`) or adds a sink of
  Go callbacks (`RegisterHostSink`, a `SinkSpec`) before the import, and
  the import uses it. The gates read the kernel's policy slot
  (`core.CapPolicy`, `hostPolicy`): what `log emit` denies is dropped,
  what `log install` denies is refused, and under a policy that does not
  install the scope `SetHostSinks` empties the slot. A logger, a span and
  an instrument are Maps of methods over a home of their own; `newHome`
  is the seam every home is made through. Its error codes are registered
  by `lang`. Every row of `lang/spec/module-log.tsv` runs in its own
  tests, on the kernel, `basic`, `pure` and the module, and so does every
  example its describe pages give.
- `modules/io/` — `boru:io` (`io.go`'s package comment is the module
  in brief; design/go-modules/IO.10.md and design/FILE-ACCESS.10.md the
  whole): `IO.read` and `IO.write` over a path or a stream, decoding and
  encoding through the host's formats (`readwrite.go`, `fileio.go`,
  `encoding.go`, `binary.go`); `stat`, `space`, `move`, `copy`, `link`,
  `touch`, `temp`, `folder` and the Pathon `list` and `remove` an import
  adds to the bare words (`fs.go`, `folder.go`, `temp.go`); File handles
  (`handle.go`, `close.go`), advisory locks (`lock.go`), memory maps
  (`mmap.go`), mounts (`mount.go`, `mount_handle.go`) and watches
  (`watch.go`); the standard streams, `read-line` and `is-tty`
  (`stream.go`, `lines.go`); and `env`, `env-all`, the script's
  arguments, `exit` and `trace` (`words.go`, which holds every native).
  It is built on pure's kit as `modules/rand` is: its home is
  natives-only, and its six types (StreamKind, FileType, Watcher, File,
  Lock and Mmap) are minted there at each import from the importing
  registry's counter. Unlike the leaves it imports the root package: a
  word reaches the file system through `EffectiveFileOps`, the
  environment through `HostEnvOps`, the script's arguments through
  `HostScriptArgs` and a stream's terminal check through
  `HostStreamProbe`. It owns three slots, under the keys they had in
  `lang` (`slots.go`, `lines.go`): the format registry (`CapFormats`,
  `SetHostFormats`, `RegisterFormat`; the formats are `pure/format`'s),
  the map from an extension to a format (`CapExtensions`), and the one
  buffered reader over a registry's input that `read-line` and a read
  of stdin share (`CapStdinLines`, `InstallStdinLines`). A read that
  decodes a table hands it to the host's table store, the root's
  `CapSQLite`, through an interface of one method, so the package links
  no SQLite. A jsonic read's `@"path"` include resolves through the
  reading run's file access (`formats.go`: `readingFormat`,
  `MakeFileOpsResolver`). `newHome` is its seam; its error codes are
  registered by `lang`. Every row of `lang/spec/module-io.tsv` runs in
  its own tests, on the kernel, `basic`, `pure`, praxis's print and
  file-info words and the module, and so does every example its
  describe pages give.
- `modules/net/` — `boru:net` (`net.go`'s package comment is the module
  in brief; design/NETWORK-CLIENTS.0.md and design/NETWORK-SERVERS.0.md
  the whole): `Net.fetch` and the Fetch, Request and Response types
  minted at each import, with the accessor overloads it gives the bare
  `dot`, `get`, `dotr`, `getr` and `has` (`fetch.go`); the sockets over
  the Socket and Listener handles (`socket.go`); the codecs and the
  `listen` and `connect` that put a service on the wire, a connected
  endpoint being a remote Service of `process`'s (`codec.go`); the one
  classifier that gives the sockets and fetch the same `closed`,
  `timeout` and `transport` codes for the same wire condition
  (`neterr.go`); and TLS: the options a fetch, a connect or a listen
  names (`tlsopts.go`, with `TLSIdentityHandles`, the hook boru:vault
  teaches its handle through) and the client identities and transports
  behind them (`tlsident.go`). It owns two slots, under the keys they had
  in `lang` (`slots.go`): the identities a host registers by name
  (`CapClientIdents`), a credential a program can name but never create,
  and the registry's cache of transports (`CapHTTPTransports`), behind a
  lock of its own because the registry's forks share it (NUR563). Every
  word asks the policy's `network` scope, and a fetch's transport is the
  root's `EffectiveHTTPOps`, so the package imports the root. `ModuleWith`
  takes words of the host's own after fetch (`HostWords`): `lang` adds
  `prepare` and `direct` (`lang/go/modules/net_host.go`), which
  `praxis/sdk/go` gives (`sdk.NetWords`). Their SDK library, voxgig/udk,
  is that module's dependency, not this one's, and the tier gate holds
  that no package here links it (`TestPraxisLinksNoUDK`). `newHome` is its seam; its error codes are registered by
  `lang`. Every row of `lang/spec/module-net.tsv` runs in its own tests
  but the rows that call the host's words, which the whole language runs
  (`spec_test.go`), and so does every example its describe pages give.
- `modules/tui/` — `boru:tui` (`tui.go`'s package comment is the module
  in brief; design/TUI.0.md the whole): the raw-terminal words over the
  Terminal handle, FixedID 5011 (`tui.go`); the widget words, which build
  a view as plain data (`widgets.go`); the app runtime, `Tui.run`, which
  folds an app's events through its `update` and renders its pure `view`
  with `tuikit` (`run.go`); `Tui.serve`, which runs the same app for
  viewers on the wire (`serve.go`); the check-mode models (`mirror.go`);
  and the pure text helpers (`utils.go`). The terminal is the host's: a
  host registers a backend on a registry (`RegisterHost`, a `Spec` whose
  `Open` makes a `tuikit.Backend`) into a slot the package owns
  (`CapHost`, `engine.tui.host`), and with none every word that needs a
  terminal raises `no_backend`. The CLI's backend is
  `cmd/go/internal/termback`'s; the playground's is `wpg/wasm`'s.
- `modules/vault/` — `boru:vault` (`vault.go`'s package comment is the
  module in brief; design/VAULT-TUI-PORT.0.md §3 the whole): the vault
  words, each a validated op the host's backend executes, its answer
  converted to a value (`vault.go`), and `Vault.identity`, an opaque
  handle, FixedID 5012, to a vault-held TLS client credential that a
  connection's `tls: {identity: …}` accepts and nothing else reads
  (`identity.go`, whose `init` teaches boru:net the handle through
  `TLSIdentityHandles`). The vault is the host's: a host registers a
  backend (`RegisterHost`, a `Spec` whose `Do` executes one op) into a
  slot the package owns (`CapHost`, `engine.vault.host`); with none every
  word raises `no_backend`. The CLI's backend is
  `cmd/go/internal/vault`'s bridge (`borubridge.go`).

  Both gate their words on the policy through the root (`terminal`,
  `vault`), and `lang` adds both slots to the capabilities a module body
  inherits (`native.ModuleInheritedCaps`; `lang/go/modules/tui_host.go`,
  `vault_host.go`), so a file module reaches its importer's terminal and
  vault. `newHome` is each one's seam; their error codes are registered
  by `lang`. Every row of `lang/spec/module-tui.tsv` and
  `module-vault.tsv` runs in the package's own tests (`spec_test.go`).
  Their describe pages' examples are checked, not run: each must parse
  and name a real export (`docs_test.go`), because most reach a terminal
  or a vault, which only a host gives. `boru:vault-tui`, the vault's app
  written in boru, stays in `lang` until the whole-language modules move:
  its body runs on the language.
- `loader/` — the loader of the modules a file holds (`loader.go`): the
  two hooks of the kernel's module registry that the module words
  (pure's `InstallModule`) leave to the host, since finding and reading
  a file is an effect. `Install(r, Host)` sets both. `Modules.Loader`
  finds the module a path or a bare name names (a bare name under
  `.boru/`, from the working directory up; a folder by the `main` of the
  `.boru/boru.json` that `boru prep` writes in it, else its
  `index.boru`), runs a `.boru` file as a module, with the resources
  that manifest lists, and reads a data file as boru:io's `read` does. `Modules.NewBody` is `Host.Body`: it builds the registry a body
  runs on with the host's `Host.NewRegistry`, and gives it its
  importer's file access and in-memory overlay, formats, extensions,
  policy, streams and observe hooks, and the capability slots
  `Host.Inherited` names, read at each body (`lang` names
  `native.ModuleInheritedCaps`, which its modules extend at init).
  Two slots no host need name go with them (`Host.slots`): the clock
  and the HTTP transport, which a host installs on the program's
  registry to freeze a run's time (`SetHostClock`) and to pin or
  confine what a fetch reaches (`SetHostHTTPOps`) — a body with the
  wall clock or the default transport would be outside both.
  A body holds what its importer holds and no more (NUR572): the
  host's registry is built before it has a policy, so it comes with
  slots of its own, and `Body` removes each the importer has not — a
  named slot, the formats, the extensions, the table store — because a
  policy that uninstalls a scope empties the importer's slot, and the
  body's own would answer in its place. A table store the importer has
  stays the body's own (two modules' tables do not answer to one
  name). `Body` is exported because a module body is not the only code
  of a program's that runs on a registry of its own: a home of
  `bodymod`'s, `Debug.disasm`'s registry and boru:test's replay
  registry are built by it too (`lang/go/modules/body_host.go`,
  `moduleBody`), so each holds the program's policy. A registry that
  runs a program's code and is built any other way is outside the
  policy.
  `Lend(sub, caller)` is the counterpart for a sandbox (`modules/vm`),
  whose registry its host builds under a policy narrower than the
  program's, as it builds a program's: with file operations, streams, a
  clock and a transport of the host's own. `Lend` puts the caller's in
  their place — `praxis.EffectiveFileOps(caller)` (the host's file
  operations, a mount, the program's `__sys.fs` file system, or a
  check's model) through `SetHostFileOps`, so wrapped under `sub`'s
  policy; the clock, the HTTP transport and the reader over the input
  by pointer, or none; and, by the code `Body` shares with it (`lend`),
  the formats, the store's presence and the streams. It does not lend
  the environment, the script's arguments, the terminal probe or the
  terminal and vault hosts: a sandbox has of those what its host's
  `Sandbox` installs, which in `lang` is none. A sandbox's registry
  that reached the system by anything `Lend` does not replace would
  reach past what its program was given.
  Without a `NewRegistry` a module body is refused and only data files
  are read. An import is refused when its file's import is still in
  progress (`import_cycle`, NUR537), past `MaxImportDepth` file imports
  (`evaluation_limit`), and when the policy refuses the file module,
  named by its clean ref (`modules.import`; NUR079, NUR562).
  `Resolve(r, ref)` loads a module as `import` does without binding its
  exports, for `describe`. `lang` installs the loader on every registry
  it builds, as the last of its sets (`lang/go/native/module_host.go`:
  a body's registry is its importer's engine's, `host.BodyBuilder`, with
  a table store of its own); its tests of the module words through
  `lang.New()` stay there.
- `describe/` — the `help` and `describe` words (`words.go`) and what
  they render with (`describe.go`, `help.go`), and the members a value
  of a type answers (`members.go`). `Install` installs the set
  `praxis/describe`: `help` writes the overview to the registry's
  `Output`; `describe` with no argument writes the guide to the words by
  category and the modules, and with a name (a String or an Atom; a bare
  word is quoted) what `Name` writes for it. `Index` and `Name` write
  the same pages to a writer the host gives (the CLI's `boru describe`,
  the REPL's `/describe`, `Debug.explain`); `Name` takes a nil registry,
  where the categories and the language's static entries still answer.
  A name that is no word or category loads as a module, as `import`
  loads it (`loader.Resolve`): with the writing, the reason these words
  are praxis's and not pure's (plan §3.3). `referent`, which only reads
  the bindings, is pure's (`pure/go/quote.go`). `EnableDynamicHelp`
  asks the kernel to note each word defined after startup, and
  `FormatWordHelp` computes such a word's examples when its page is
  first asked for (`makeDynamicEval`), hermetically: the output goes
  nowhere, the input is empty, and a fresh in-memory file system holding
  the files `a` to `e` is lent for the example and taken back after it.
  The results are the registry's (`NoteHelpExamples`), so a second page
  does not run the example again. `BuildFuncInfo`,
  `BuildQualifiedFuncInfo`, `FnDefFromValue` and `FnDefFuncInfo` read a
  word's signatures into `pure/go/help`'s `FuncInfo`, which that package
  formats. `MembersOfType` lists the members that may follow a value of
  a type after a `.`, for the language server's completion, and
  `MicronLeafNames` the micron leaves it has a table for (`lang`'s
  `TestMicronLeafTableSync` checks the table against the kernel's).
- `bodymod/` — the scaffold of a native module written in boru
  (`bodymod.go`). A `Module` is a body of boru source with its `Name`;
  `Build(h, parent)` builds it for an importing registry: it parses the
  body once, with the parser as it is (`parser.Parse`; a `sync.Once`
  holds the parse, or its refusal) and not the importer's: the body is
  the host's text, the same for every importer, and an importer's parser
  may keep its host's limit on the size of a program's sources
  (`host.Limits.SourceBytes`), whose refusal the one parse would hold
  for every registry that imported the module afterwards (NUR573);
  builds the module's home with
  `Host.NewRegistry(parent)` — for its importer, so the home holds the
  importer's policy and capabilities (NUR572; the module's exported
  functions run there, and a home without the policy would run them
  outside it) — gives the home the importer's streams, observe
  hooks, parser, base directory and module configuration
  (`Modules.InheritConfig`), with `Cover` makes it a coverage source
  under `boru:<name>`, with `Inherit` copies the capability slots
  `Host.Inherited` names and without it removes them — before the
  home's `InitFunc` runs, so a word
  installed there sees them — then installs the language (the home's
  `InitFunc`, else `Host.Install`) and the module's `Natives`, and runs
  the body inside the host's bracket (`Host.Loading`, called with the
  home before the run; the function it answers is called after it,
  whether or not the run failed), with an `export` of its own: `export "Name" {...}` (a String
  or an Atom) collects a namespace, each exported word resolved on the
  home (`resolve`: a word, String or Atom names a binding, a type body
  first; a function is homed there). The descriptor's `Src` is the
  home, its `ID` the parent's next. The error texts carry the module's
  name: `<name>: parser not configured`, `<name>: parse preamble: …`,
  `<name>: init: …` (the host's refusal, wrapped), `<name>: run
  preamble: …`, and `<name>/export: value must be a concrete map`.
  `lang` hosts it (`lang/go/modules/body_host.go`: `moduleBody`, the
  loader's `Body` over the registry the importer's engine builds
  (`native.ModuleBody`), or a default registry where no engine built
  the importer's; `native.Register`;
  `homeSlots`, a module body's slots less the reader over the input,
  which every home shares with its importer; and `praxis.LibraryLoad`
  as the bracket, which admits the imports a body makes).
- `modules/cli/`, `modules/sift/`, `modules/vaulttui/` — `boru:cli`,
  `boru:sift` and `boru:vault-tui`, each a body (`cli.boru`,
  `sift.boru`, `vault_tui.boru`, embedded) on `bodymod`, with its docs
  (`docs.go`; sift and vault-tui have examples). `Module(h)` gives the
  `pure.NativeModule` on a host. All three are coverage sources; cli and
  vault-tui take the importer's slots the host names (the environment
  for `Cli.main`, the terminal and vault backends for `VaultTui.run`),
  and sift takes none. Their tests build a praxis-only language
  (`helpers_test.go`): basic, content, pure and `print`, with the
  modules a body imports offered by the parent's resolver — sift's
  `boru:minilang` there is a stand-in, since pure/query is not one of
  praxis's requirements, and `lang`'s tests run sift's pattern family
  on the real one. The corpus rows (`lang/spec/module-cli.tsv`,
  `module-sift.tsv`, `module-vault-tui.tsv`) and the boru-level
  coverage gates (`lang/go/modules/cli_coverage_test.go`,
  `sift_coverage_test.go`) stay in `lang`, which has every module a
  body imports.
- `modules/test/` — `boru:test` (`test.go`, `coverage.go`, `docs.go`,
  `seams.go`): a body (`testBoruPreamble` — the record types a test is
  described by, and the spec runner) on `bodymod`, with the words that
  keep the active run, catch a failure, time a case, check a property
  and measure coverage written in Go and registered on the home before
  the body runs, so its `export` names them. `Module(h)` gives the
  `pure.NativeModule` on a host, with its docs and examples. A failing
  property is shrunk in strict stack form (`stackform`,
  `modules/test/shrink`): first its generator's program, replayed on a
  registry of the host's language with `boru:rand`'s words seeded
  (`seededRegistry`: `Host.NewRegistry` for the importing registry,
  so a replay is held to the program's policy, then `modules/rand`'s
  `Natives`), so a replay has the words the program's generator had;
  then the value it drew. `ArmCoverageCollector` and `CoverageFor` are
  `boru test --coverage`'s (`cmd/go/internal/test`). Its seams
  (`seams.go`) are the generator's `boru:rand` instance and the
  stack-form evaluator; the replay registry needs none, being a
  parameter. Its codes (`assertion_failure`, `check_prop_error`,
  `test_cover_no_source`, `test_cover_bad_source`) are registered by
  `lang`. Its tests build a praxis-only language (`helpers_test.go`)
  and run every row of `lang/spec/module-test.tsv` on it, plainly and
  in check mode; the rows stay in `lang`, whose own tests check the
  module on its language (`modules/body_host_test.go`: the replay;
  `modules/report_test.go`: results through `boru:report`).
- `modules/vm/` — `boru:vm` (`vm.go`, `docs.go`, `seams.go`), built on
  pure's kit: `Vm.run`, `Vm.run-sandbox`, `Vm.run-compute` and
  `Vm.run-with` run a source in a sandbox, and `Vm.parse` and `Vm.check`
  read it without running it. `Module(h)` takes a `Host`, whose
  `Sandbox(pol)` builds the registry a sandbox runs on: the host's
  language under `pol` — a run's policy composed with the importer's
  (`policy.Compose` over `praxis.HostPolicy`), or for a check the
  importer's own — offering the modules a sandbox may import. The module
  wires what it gets back to the importer (`sandbox`): the importer's
  parser, `NestUnder` the registry running the word (the count of
  nested evaluations), what that registry reaches in place of what the
  host built the sandbox's with (`loader.Lend`: file access under the
  sandbox's policy, streams, the input's reader, clock, transport,
  formats, a store only where the caller has one), the importer's observe hooks
  (`InheritObserveHooks`, so a debugger or a coverage collector sees a
  sandbox's steps), then `MarkReady` — refusing a registry left with an
  error (`Err`) — and `InitRootContext`; a registry the host has readied
  already is left as it is. `enterSandbox` refuses a sandbox nested past
  the composed `limits.maxSubEngineDepth` (`evaluation_limit`), and an
  exit a sandbox's program asks for is an error at the boundary. A run
  sets the registry's `Source` and the engine's to the sandbox's source,
  so an error raised by a function that escapes the sandbox renders
  against the text that defined it. The kernel holds a sandbox's words
  to its policy; its imports are the resolver's to admit, and only a
  resolver that reads the registry's policy (`lang`'s `Resolve`) holds
  them to the policy's modules scope — `pure.NativeResolver` admits
  every module it offers. Its one seam is `policyLoad` (the built-in
  profile a profile word loads). `lang` lends the sandboxes
  (`lang/go/modules/vm_host.go`: `vmSandbox`, its default registry
  under the policy, with lang's resolver and dynamic help). Its tests
  build a praxis-only language (`helpers_test.go`) and run every row of
  `lang/spec/module-vm.tsv`, plainly and in check mode; `lang`'s tests
  keep what needs its modules (the import gate under a policy,
  `modules/vm_host_test.go`; the sandbox's refused write,
  `modules/vm_test.go`).
- `modules/repl/` — `boru:repl` (`repl.go`, `docs.go`), a body
  (`replBoruPreamble`) on `bodymod`: `Repl.serve` is a service over
  `boru:net`'s `lines` codec that evaluates each line it receives with
  `Vm.run`, against the session's accumulated history, and replies with
  the rendered result or an `error: …` line; `Repl.connect` and
  `Repl.eval` are the client, `Repl.close` stops either. `Module(h)`
  gives the `pure.NativeModule` on a host, which must offer `boru:net`
  and `boru:vm`. Its tests offer praxis's own `modules/net` and
  `modules/vm` and run every row of `lang/spec/module-repl.tsv`.
- `modules/debug/` — `boru:debug` (`debug.go`, `step.go`,
  `dashboard.go`, `docs.go`), built on pure's kit as a home of Go words
  alone (`pure.BuildNative`): taps, introspection, value sizing,
  measurement, stepping and a dashboard (design/DEBUG-MODULE.0.md).
  `Module(h)` takes a `Host` that lends what only the host knows:
  `ModuleNames`, the native modules it offers to `import`, which
  `Debug.modules` lists as boru:scry's `modules` does (asked at each
  call), and `NewRegistry`, a registry of its language, built for the
  registry running the word, for `Debug.disasm` to compile its body on
  — `stackform.Compile` runs the body there, so what it defines stays
  there, and the body is the program's code, so the registry holds the
  program's policy. The module nests that
  registry under the one running the word (`NestUnder`), marks it ready,
  refusing one left with an error (`Err`), and gives it its root
  context; a registry the host has readied already is left as it is. A
  word whose part the host does not lend is neither offered nor
  documented. The stepping words pause at the controller a host
  installs (`praxis.SetHostDebugOps`, read through
  `praxis.EffectiveDebugOps`); with none, `Debug.step` prints each frame
  and a breakpoint does nothing. `Debug.time` and `Debug.bench` read the
  run's clock (`praxis.EffectiveClock`). Seven of its words are
  boru:scry's, frozen and deprecated (NUR063), made by the same
  constructor (`puremods.SelfKnowledge`) so the two cannot fork. It has
  no seam: what a test would replace is the host's. Its code,
  `debug_error`, is registered by `lang`, which lends the language's
  module names and the registry it builds for a program's code
  (`lang/go/modules/debug_host.go`, `moduleBody`). Its tests build a praxis-only
  language (`helpers_test.go`) and run every row of
  `lang/spec/module-debug.tsv`, plainly and in check mode; `lang`'s
  tests keep what needs its modules (`Debug.modules` listing the
  language's, `modules/scry_test.go`; `Debug.disasm` on the language,
  with its registry seam failing, `modules/debug_host_test.go`).
- `output/` — `print` (`print.go`): `InstallPrint` installs the set
  `praxis/print`, whose one word writes a value's print form
  (`core.FormatForPrintStrict`) and a newline to the registry's
  `Output`, and refuses a value past the depth bound before it writes
  anything. The handler is the kernel's (`core.PrintHandler`). A
  registry a host builds writes nowhere (`io.Discard`) until the host
  gives it a stream. `printstr` is `boru:io`'s (`modules/io`).
- `fileinfo/` — `__folder` and `__file` (`fileinfo.go`): `Install`
  installs the set `praxis/file-info`. They read the registry's
  `BaseFile`, which the module loader sets to the loaded file's path,
  or else its `BaseDir`, and answer an empty Path and String where
  neither is set; never an error. A Path is absolute when the file's
  path is.
- `process/` — the process model's words, three sets: `InstallProcess`
  (`process.go`, the set `praxis/process`: `spawn`, `self`, `send`,
  `receive`, `register`, `whereis`, `unregister`), `InstallService`
  (`service.go`, `praxis/service`: `service`, `call`, `state-of`,
  `wrap` and the `add` and `send` a service takes, with `prior` bound in
  a layered handler) and `InstallPatrun` (`patrun.go`, `praxis/patrun`:
  `patrun`, `find`, `patterns` and the `add` and `remove` a Patrun
  takes). The trie under a Patrun is rjrodger/patrun's, vendored with
  its licence (`internal/patrun`). The handle types — Patrun, Pid and
  Service — are basic's content package's (`content/types_handles.go`):
  the matcher and the service state here implement its
  `PatrunFormatter` and `ServiceFormatter`, and a Pid is the kernel's
  `*core.Process`, whose runtime is the kernel's (`core/go/process.go`).
  `send` refuses a message that holds a mutable container and
  deep-copies the rest at the boundary (`core.CloneValue`), so a
  receiver never sees its sender's writes. `spawn` asks the policy's
  `process` scope through the root package (`HostPolicy`,
  `PolicyRefusal`), so the package imports it. A service may be remote:
  `NewRemoteServiceValue` wraps a dispatch the host supplies, as
  boru:net's codecs do, and `DispatchServiceValue`, `ServiceStateOf`,
  `ServiceRoutePatterns` and `ServiceCloser` are how boru:net and
  boru:tui reach a service. Every row of `lang/spec/patrun.tsv` runs in
  its own tests, plainly and in check mode, on the kernel, `basic`,
  `pure`, praxis's `print` and the three sets.
- The root package, `praxis` — a registry's capability slots and their
  accessors (`capabilities.go`): the keys (`CapFileOps`, `CapPolicy`,
  `CapClock`, `CapEnv`, `CapStreamProbe`, `CapHTTPOps`, `CapDebugOps`,
  `CapScriptArgs`, `CapSQLite` and the file system's three lazily made
  layers), the
  installers a host calls (`SetHostFileOps`, `SetHostPolicy`, …) and
  what a word asks for (`EffectiveFileOps`, `EffectiveClock`,
  `HostEnvOps`, …). Under a policy `SetHostFileOps` installs the file
  system behind the policy's checks (`permissioned_fileops.go`: every
  method checks the op it will do, on the clean path, and acts on the
  path it checked), and when the policy uninstalls the scope installs
  nothing, so `HostFileOps` answers the stub (`notinstalled_fileops.go`,
  whose every method fails with a `*NotInstalledError`); the environment
  and the terminal probe follow the same rule. `EffectiveFileOps` honours
  a program's `__sys.fs` switches (in memory, an overlay) and a check's
  modelled writes (`core.CheckState.ModelEffects`);
  `FileAccessUnrestricted` is the condition an include that reads past
  the file operations is allowed on, and `aontu_include.go` holds the
  guard that applies it to an aontu source (`AontuIncludes`,
  `AontuIncludesRefused`, `AontuIncludeRefusal`; NUR560), which the
  language's `parse aontu` and the SDK's `boru:model` share. `PolicyRefusalCoded`
  (`policy_error.go`) gives a gate's refusal its code; the codes are
  registered by `lang`, which owns them. `PolicyResolver`
  (`import_policy.go`) is the gate on `import "boru:…"`: it wraps a
  host's native-module resolver, asks the policy's `modules` scope
  (`import`, with the module's id and `kind: native`) and the module's
  own `install` flag, and refuses with those codes before the module is
  built; lang's resolver is `PolicyResolver` over `pure.NativeResolver`
  of its list. `LibraryLoad(home)` marks a registry (the slot
  `engine.libraryload`) until the function it answers is called, and
  the gate admits every import of a marked registry: a module written
  in boru loads so (`bodymod`'s `Host.Loading`), its body's imports
  being the language's own. Nothing else reads the mark — the policy
  stays on the home, and the word, export and capability gates hold
  during the load as after it. A slot's key goes with the
  family that owns it, as boru:log's sinks, boru:io's formats,
  extensions and buffered standard input, boru:net's TLS identities and
  transports, and the backends of boru:tui and boru:vault have. The
  table store's key is here, because boru:io stores a table in it; the
  store and its accessors are `praxis/sqlite/go`'s, so no package here
  links SQLite, which the tier gate holds (`test/go/tiergate`).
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
  refusal is a `*Denied` (`error.go`), whose code the root package's
  `PolicyRefusalCoded` (`policy_error.go`) copies onto the error a
  program sees.
- `capabilities/` — the host's side of a run's effects. The file system,
  `FileOps`: the operating system's (`OSFileOps`, `NewDefault`), in
  memory (`MemFileOps`, `NewMem`), a writable layer over another
  (`overlay.go`) and a read-only ZIP archive (`zipfs.go`), with handles,
  locks, memory maps, watches, temporary files, extended attributes and
  file-system information. The environment (`EnvOps`), the terminal
  probe (`StreamProbe`), the clock (`Clock`), HTTP and TLS (`httpops.go`,
  `tlsident.go`, `tlsserver.go`), and the debugger's hooks (`DebugOps`,
  `StepController`).
- `tuikit/` — the core of the terminal toolkit (`design/TUI.0.md` §4.2):
  the `Backend` a terminal implements (`backend.go`), frames of styled
  cells (`frame.go`, `color.go`), the escape sequences that draw them
  (`ansi.go`), the least set of runs from one frame to the next
  (`diff.go`), the layout solver (`layout.go`), `Render`, which lays a
  widget tree out — its set of widget kinds is closed (`render.go`) —
  display widths (`width.go`), and `VirtualBackend` (`virtual.go`), whose
  `*Err` fields are test knobs. A leaf on the standard library, so `lang`
  links no terminal code: the TTY is `cmd/go/internal/termback`'s, and
  `boru:tui` (`modules/tui`), the CLI's attach and vault and the wasm
  playground draw through it.
- `stackform/` — a program as the kernel ran it, in strict stack order:
  `Op`s (`stackform.go`) recorded by `Compile` through the engine's
  recorder hooks (`compile.go`; the kernel's side is `core.Recorder`),
  replayed by `Eval` (`eval.go`), printed back as boru (`print.go`),
  walked, compared and weighed (`walk.go`, `cost.go`).
  `equivalence_test.go` holds the contract: `Eval(Compile(p))` answers
  what a direct run of `p` does, on a registry of the kernel, `basic` and
  `pure`. Its two `arity` sites are pinned by `test/go/aritygate`.
- `modules/test/shrink/` — `boru:test`'s shrinker: `Reduce`
  (`reduce.go`) tries the candidates (`candidates.go`) a `Policy`
  allows (`policy.go`: per word, transparent, generator, frozen or
  opaque) and keeps the cheapest form that still fails (`cost.go`).
- `debugserve/` — `Server` (`server.go`) serves a registry's words,
  definitions, heap and evaluation, and a serverless function's event
  channel, over HTTP behind an optional bearer token, on loopback unless
  the host allows otherwise; `Client` (`client.go`) attaches, with the
  verbs of the remote stepping surface, whose routes the debugger
  (`cmd/go/internal/debugger`) mounts behind the exported `Auth`. The
  listener is a seam (`seams.go`).

## Rules that bite

- **A light set lives in a leaf.** The root package links
  `capabilities`, and with it `net`, `net/http`, `crypto/tls` and, on a
  cgo build, `runtime/cgo` and the C library. A set or a module a host of
  tier 2 or 3 may take (design/CLI-BASE-LAYER.0.md §3.4), such as `print`,
  the source-location words and `boru:rand`, goes in a package of its own
  that imports the kernel, and pure where it needs it, and nothing of
  praxis's root; `test/go/tiergate`'s `withpraxis` program holds them
  there, statically linked with cgo on. A set whose words read a
  capability slot imports the root, and is not for those tiers —
  `boru:io` is one, and is no leaf; the process model's words, whose
  `spawn` asks the policy through the root, are no leaf either, nor is
  `boru:net`, whose fetch reaches the host's HTTP access through it, nor
  are `boru:tui` and `boru:vault`, whose gates ask the policy through it
  and which import `boru:net`; nor is a module whose host hook needs
  one — boru:rand takes its seed and boru:time-util and boru:log their
  clock as a function, so the host that reads a clock slot is `lang`, not
  the module. (A module's gate reads the kernel's policy slot itself, as
  boru:log's do: the slot and the `policy` package are not the root.)
  Every leaf, `modules/timeutil` and `modules/log` among them, is held
  from the root by the tier gate's leaf check
  (`TestPraxisLeavesImportNoRoot`); `withpraxis` offers neither, because
  the temporal types they are built on are basic's content package's,
  which links `net` — the gate's `withcontent` case. `bodymod`,
  `modules/sift` and `modules/test` are leaves too: sift's body imports
  only pure modules and test's imports none, so a host of tier 2 or 3
  that lends the language takes either without praxis's effects.
  `modules/vm` is no leaf: it reads the importer's policy through the
  root (`HostPolicy`); nor is `modules/debug`, which reads the
  debugger's hooks and the run's clock through it. (It is praxis's and not pure's because its tests
  run its body, which is written with basic's `def` and `fn`, and the
  purity gate lets a pure module require only the kernel, other pure
  modules and the third-party code `tools/puritygate/families.tsv`
  lists.) `modules/cli`, `modules/vaulttui` and `modules/repl` import
  no root package either, but their bodies import `boru:io`,
  `boru:tui`, `boru:vault`, `boru:net` and `boru:vm`, which do, so the
  check leaves them out.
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
- **No forwarding package.** `lang/go/policy`, `lang/go/capabilities`,
  `lang/go/tuikit`, `lang/go/stackform`, `lang/go/modules/test/shrink`
  and `lang/go/debugserve` are gone. `lang` re-exports in its root
  package the types a host names (`lang.Policy`, `lang.FileOps`,
  `lang.Clock`, `lang.HTTPOps`, …); every other importer names the
  praxis path. The one set of old names kept is the root package's in
  `lang/go/native` (`praxis_shim.go`), as `native` keeps pure's
  (`pure_shim.go`) and boru:io's slots and format functions
  (`io_shim.go`): the words there and the hosts built on `native` name
  them. They are one-line functions and constants, not variables, so
  nothing can reassign one. New code names the praxis path.

## Build and test

```bash
cd praxis/go && go test ./...                # the module's own tests
cd praxis/go && go test -race -short ./...   # as make test-race runs them
make test-32bit                              # linux/386 and linux/arm
make commit-gate                             # before every commit
```

The language's tests of the capabilities, the policy, the terminal and
the debugger — through the words that use them — stay in `lang` with the
words, and move here with them.

## What comes next

The words come here from `lang` by slices (design/CLI-BASE-LAYER.0.md
§3.6 and §11). `print`, the source-location words, `boru:rand`,
`boru:time-util`, `boru:log`, `boru:io`, with the file and environment
words, the process model's words, fetch, `boru:net` and TLS,
`boru:tui` and `boru:vault`, the loader of the modules a file holds,
`help` and `describe` (`referent` went to pure's quote set), and the
scaffold of the modules written in boru with `boru:cli`, `boru:sift`
and `boru:vault-tui`, `boru:test`, `boru:vm`, `boru:repl` and
`boru:debug` are here (`boru:scry` and `boru:report`, which have no
effect, went to pure's package `modules`): every group §3.6 gives
praxis. The SQLite table store and `boru:query`, the words that query
it, are a module of their own, `praxis/sqlite/go` (`praxis-sqlite`),
and the API words — the entity words, `prepare` and `direct` — and
`boru:model` are another, `praxis/sdk/go` (`praxis-sdk`).
Each slice leaves `lang.New()` as it was — the signature comparison and
the corpus are main's — and is recorded in the plan.
