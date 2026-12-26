# boru praxis

The part of [boru](https://github.com/boru-lang/boru) that acts on the
world outside a run: output, files, the environment, the clock,
randomness, processes, the network, logging and the terminal, and what
the words that do so act through. So far the module holds its first
words, `print` and the source-location words, its first native modules,
`boru:rand`, `boru:time-util`, `boru:log`, `boru:io`, `boru:net`,
`boru:tui`, `boru:vault`, `boru:vm` and `boru:debug`, the first written in boru,
`boru:cli`, `boru:sift`, `boru:vault-tui`, `boru:test` and `boru:repl`,
with the scaffold they are built on,
the words of processes, services and the Patrun table, the loader of the
modules a file holds, `help` and `describe`, and the latter:
the capability implementations, which a
host hands its runs, with the slots on a registry it hands them through,
and the permissions model, which confines what a run may do with them;
the terminal toolkit `boru:tui` draws with; and the machinery of two
modules whose words are here too — the strict stack form and the
shrinker `boru:test` reduces a failing property with, and the server and
client `boru debug` attaches through. The words themselves come here from
[lang](https://pkg.go.dev/github.com/boru-lang/boru/lang/go) a family at
a time.

```
go get github.com/boru-lang/boru/praxis/go
```

The import path ends in `/go`, like the repository's other modules. It
has twenty-six packages so far:

- **`output`** (`github.com/boru-lang/boru/praxis/go/output`), the
  words that write to a run's output: `InstallPrint` installs `print`,
  which writes a value's print form to the registry's `Output`. A set of
  its own, in a package that imports only the kernel: a host that takes
  the pure words and wants its scripts to print installs it and links
  nothing else of praxis.
- **`fileinfo`** (`github.com/boru-lang/boru/praxis/go/fileinfo`), the
  source-location words: `Install` installs `__folder` and `__file`,
  which answer the directory and the name of the file a script is
  written in, from the registry's `BaseFile` (or its `BaseDir`), and an
  empty Path and String where there is none. It too imports only the
  kernel and the standard library's path handling.
- **`modules/rand`** (`github.com/boru-lang/boru/praxis/go/modules/rand`),
  `boru:rand`, random values for a program: `Rand.int`, `Rand.bool`,
  `Rand.float`, `Rand.string` and `Rand.one-of`, the generator drivers
  `Rand.list-of` and `Rand.map-from`, and `Rand.with-seed`, a generator
  of the program's own whose seed fixes its sequence. A host offers it
  with a resolver: `Module` seeds the generator a registry's import
  builds from the wall clock, and `ModuleWith` takes the seed from a
  function the host gives it — the language gives it the run's clock,
  so a host that fixes the clock fixes what an unseeded program draws.
  It imports the kernel and pure's native-module kit, and nothing of
  praxis's root.
- **`modules/timeutil`**
  (`github.com/boru-lang/boru/praxis/go/modules/timeutil`),
  `boru:time-util`, time for a program: Instants, Dates and DateTimes
  from the clock or from Unix time, the calendar and clock durations
  between them and the `add`, `sub`, `div` and `mod` overloads an import
  gives the bare words, time zones, formatting, and the words that wait —
  `TimeUtil.sleep`, `TimeUtil.timeout`, `TimeUtil.interval`,
  `TimeUtil.await` and `TimeUtil.cancel`. `Module` reads the wall clock;
  `ModuleWith` takes a function the host gives it, which the language
  answers with the run's clock, so under a fixed clock `TimeUtil.now`,
  `today` and `elapsed` answer the same on every run. The waits are real
  time on every host. It imports the kernel, the type checker, basic's
  content types and pure's kit, and nothing of praxis's root; but those
  content types validate what they hold with `net`, so a host that
  offers the module links `net`, and with cgo on the C library, until
  they leave the content package.
- **`modules/log`** (`github.com/boru-lang/boru/praxis/go/modules/log`),
  `boru:log`, structured logging for a program: six levels over a global
  threshold, records with fields fanned out to sinks — console (attached
  by default, writing to the registry's error stream), memory, null, a
  boru function, and the host's — loggers that stamp default fields on
  every record, spans that tie records to a trace, and counter, gauge and
  histogram instruments. `Module` stamps records from the wall clock;
  `ModuleWith` takes a function the host gives it, which the language
  answers with the run's clock. A host adds a sink of Go callbacks — an
  OpenTelemetry or Datadog bridge, say — with `RegisterHostSink` before
  the program imports the module, so that SDK is the host's dependency
  and never the module's. Its gates ask the policy installed on the
  registry: what the policy will not let it emit is dropped, a sink it
  will not let the program install is refused. It imports the kernel,
  praxis's `policy`, basic's content types and pure's kit, and nothing of
  praxis's root; it links `net` as `modules/timeutil` does, for the same
  reason.
- **`modules/io`** (`github.com/boru-lang/boru/praxis/go/modules/io`),
  `boru:io`, a program's files, streams and environment: `IO.read` and
  `IO.write` over a path or a stream, decoding and encoding through the
  formats the host installed (`SetHostFormats`, `SetHostExtensions`,
  `RegisterFormat`; the formats themselves are
  [pure/format](https://pkg.go.dev/github.com/boru-lang/boru/pure/format/go)'s);
  `stat`, `move`, `copy`, `link`, `touch`, `temp`, `folder` and the
  other file-system words; open files, advisory locks, memory maps,
  mounts of a boru-written file system or a ZIP archive, and watches;
  the standard streams, `read-line` and `is-tty`; and `env`, `env-all`
  and the script's arguments. Every word reaches the world through what
  the host installed on the registry — the file system, under the
  policy and under a program's switch to memory or an overlay, the
  environment, the terminal probe — so the module imports praxis's root
  and is for the hosts that link it. A read that decodes a table hands
  it to the host's table store, when there is one, so a query reaches it
  by the file's name.
- **`process`** (`github.com/boru-lang/boru/praxis/go/process`), the
  process model's words, as three sets. `InstallProcess` installs
  `spawn`, `self`, `send`, `receive`, `register`, `whereis` and
  `unregister`: lightweight processes, each running a function on a
  registry of its own with a mailbox, which share nothing and talk by
  message. `InstallService` installs `service`, `call`, `state-of`,
  `wrap` and the `add` and `send` a service takes: a service owns its
  state and answers a request with the handler of its most specific
  pattern, which may call the one it was layered over with `prior`.
  `InstallPatrun` installs `patrun`, `find`, `patterns` and the `add`
  and `remove` a Patrun takes: the most-specific-wins pattern table
  both route through, on rjrodger/patrun's trie. A message crosses to
  another process as a copy, and one that holds a mutable container is
  refused. `spawn` asks the policy's `process` scope, so the package
  imports the root package; the handle types are basic's content
  types. A service may be remote: `NewRemoteServiceValue` wraps a
  dispatch the host supplies, as `boru:net` does for an endpoint.
- **`modules/net`** (`github.com/boru-lang/boru/praxis/go/modules/net`),
  `boru:net`, a program's network: `Net.fetch`, an HTTP request whose
  answer is a Response, with the accessor overloads an import gives the
  bare `dot`, `get` and `has`; the sockets — `listen`, `accept`,
  `connect-raw`, `serve-raw`, the `recv` and `send` words, `shutdown`,
  `peer` — over the Socket and Listener handles; and the codecs that put
  a service on the wire with `listen` and `connect`: `Net.lines`,
  `Net.json-lines`, `Net.http`, or a map of boru functions. Every word
  answers to the policy's `network` scope before a packet is sent, and a
  fetch goes through the HTTP access the host installed
  (`praxis.SetHostHTTPOps`), so the module imports the root package. A
  fetch, a connect and a listen speak TLS when their options ask; the
  client identity a profile names is a credential only the host
  registers (`RegisterClientIdentity`, `SetHostClientIdents`), which a
  program can name but never create. `ModuleWith` adds words of the
  host's own after `fetch`: the language adds `prepare` and `direct`,
  which send a request through its API SDK, a dependency of the
  language's and not of this module's.
- **`modules/tui`** (`github.com/boru-lang/boru/praxis/go/modules/tui`),
  `boru:tui`, a program's terminal: the raw words over a Terminal handle
  — `open`, `close`, `dims`, `read-event`, `deliver-events`, `print-at`,
  `clear`, `show`, `title`, `bell`; the widget words that build a view as
  plain data — `text`, `rows`, `cols`, `box`, `list-view`, `table`,
  `input`, `viewport`, `spacer`, `style`, `edit`, `focusable`; the app
  runtime — `run`, which folds an app's events through its `update` and
  renders its pure `view`, `serve`, which runs the same app for viewers
  on the wire, and `quit`; and the text helpers `colorize`, `strip-ansi`
  and `text-width`. The terminal is the host's: it registers a backend
  (`RegisterHost`, with a `Spec` whose `Open` makes a `tuikit.Backend`),
  and with none every word that needs a terminal is refused. A word that
  takes the terminal over answers to the policy's `terminal` scope, and
  `serve` to its `network` scope as well.
- **`modules/vault`** (`github.com/boru-lang/boru/praxis/go/modules/vault`),
  `boru:vault`, a program's view of the host's secret vault: its status,
  the secrets list, `reveal`, and the changes the vault's own command
  line offers, each an operation the host's backend executes; and
  `identity`, which hands a program an opaque handle to a vault-held TLS
  client credential that a connection's `tls: {identity: …}` accepts and
  nothing else reads. The vault is the host's: it registers a backend
  (`RegisterHost`, with a `Spec` whose `Do` executes one operation), and
  with none every word is refused. Every word answers to the policy's
  `vault` scope before the backend is asked.
- **`loader`** (`github.com/boru-lang/boru/praxis/go/loader`), how a
  program reaches the modules a file holds: the two hooks of the
  kernel's module registry that the module words leave to their host.
  `Install` gives a registry both: `import` then runs a `.boru` file as a
  module, finds a bare name under `.boru/` from the working directory
  up, and reads a data file — JSON, CSV and the rest — as the value it
  holds, all through the run's own file access; and a module body runs
  on a registry the host builds (`Host.NewRegistry`), with its
  importer's file access, formats, clock, HTTP transport, policy and
  streams, and with nothing its importer has not: a table store or
  formats the importer's policy leaves out are left out of the body's
  registry too. `Host.Body` is
  that builder. A host gives it as well to each module that runs a
  program's code on a registry of its own — a home of `bodymod`'s,
  `Debug.disasm`, `boru:test`'s replay — so the code is held to the
  program's policy there. `Lend` is its counterpart for a sandbox
  (`modules/vm`), whose registry the host builds under a policy of the
  sandbox's own: it puts what the registry running the sandbox reaches
  — file access, streams, clock, transport — in place of what that
  registry was built with. An import of a
  file still being imported is refused (`import_cycle`), as is one past
  `MaxImportDepth` and one the policy refuses. `Resolve` loads a module
  without binding its exports, so a tool can describe it.
- **`describe`** (`github.com/boru-lang/boru/praxis/go/describe`), the
  language's documentation for a program and for a tool: `Install`
  installs `help`, which writes the overview to the registry's `Output`,
  and `describe`, which writes the guide to the words by category and
  the modules, or the page of a word, a category or a module it is
  given. `Index` and `Name` write the same pages to a writer of the
  host's, as `boru describe` and the REPL's `/describe` do; a module a
  page names loads as `import` loads it. With `EnableDynamicHelp`, a
  word a program defines gets examples computed when its page is first
  asked for, run with the output going nowhere, an empty input and a
  file system of its own, and kept on the registry. `MembersOfType`
  lists what may follow a value of a type after a `.`, for an editor's
  completion. (`referent`, which only reads the bindings, is one of
  pure's quote words.)
- **`bodymod`** (`github.com/boru-lang/boru/praxis/go/bodymod`), the
  scaffold of a native module written in boru. A `Module` carries its
  body, boru source that an import runs on a registry of its own — its
  home, built by the host for the importing registry
  (`Host.NewRegistry`), with the importer's streams, parser, base
  directory and module configuration and the language the host
  installs. The body's `export` calls make the module's namespaces, and
  each function they export runs on the home when it is called; so a
  home holds its importer's policy and what its importer may reach, and
  a word of the module does nothing the program's policy refuses the
  program. The body's own imports are the host's code and not the
  program's: `Host.Loading` brackets the body's run, and a host admits
  them there (`praxis.LibraryLoad`). A body is parsed once, by the
  parser as it is — it is the host's text, and a limit an importer keeps
  on the size of a program's sources is not for it — and run for
  each registry that imports it. A module may ask to be a coverage
  source (`Cover`), to take the importer's capability slots the host
  names (`Inherit`, with `Host.Inherited`; a home that does not ask has
  none of them), and for words written in Go beside the language
  (`Natives`).
- **`modules/cli`** (`github.com/boru-lang/boru/praxis/go/modules/cli`),
  `boru:cli`, conventional command-line argument parsing, written in
  boru: `Cli.parse` and `Cli.dispatch` turn a spec map and an argument
  vector into data, `Cli.usage` renders the help text, `Cli.term-opts`
  sizes and colours it for the terminal, and `Cli.main` is the shell
  that prints, exits or calls the program's handler. Its body imports
  `boru:io` and `boru:string-util`, and its home takes the importer's
  slots the host names, so `Cli.main` reads the program's environment.
- **`modules/sift`** (`github.com/boru-lang/boru/praxis/go/modules/sift`),
  `boru:sift`, the parser of semi-structured text, written in boru: a
  source parses by its format family — `kv`, `blocks`, `columns`, `dsv`,
  `fixed` or `pattern` — and an options map, or by a kind `Sift.define`
  registered, and `Sift.detect` names the kind for a path or a command
  line. Its body imports `boru:string-util`, `boru:array-util` and
  `boru:minilang`, whose `mini re` the pattern family matches with.
- **`modules/vaulttui`**
  (`github.com/boru-lang/boru/praxis/go/modules/vaulttui`),
  `boru:vault-tui`, the vault manager as a terminal app, written in boru
  on `boru:tui` and `boru:vault`: `VaultTui.app` is the app map
  `Tui.run` takes, and `VaultTui.run` runs it on the terminal and the
  vault the host registered, whose slots its home takes from the
  importer.
- **`modules/test`** (`github.com/boru-lang/boru/praxis/go/modules/test`),
  `boru:test`, unit tests, specs and property tests, with their
  assertions and the line coverage a program measures of a module. Its
  body, in boru, holds the record types a test is described by and the
  spec runner; the words that keep the run, catch a failure, check a
  property and measure coverage are Go. A failing property is shrunk:
  its generator's program is replayed on a registry of the host's
  language, built for the importing program as a home is, with
  `boru:rand`'s words seeded, then the value it drew is reduced. `ArmCoverageCollector` and `CoverageFor` are for a runner,
  as `boru test --coverage` uses them. Its body imports nothing.
- **`modules/vm`** (`github.com/boru-lang/boru/praxis/go/modules/vm`),
  `boru:vm`, a program's source run in a sandbox — a registry of its
  own, under a policy — or parsed or checked without running it:
  `Vm.run` and `Vm.run-sandbox` under the built-in `sandbox` profile,
  `Vm.run-compute` under `compute`, `Vm.run-with` under a policy given
  as data, and `Vm.parse` and `Vm.check`, which answer the token list
  and the checker's findings. The registry a sandbox runs on is the
  host's to build (`Host.Sandbox`), under the sandbox's policy composed
  with its importer's, so a sandbox cannot grant what its importer is
  denied; the module gives it the importer's parser and the hooks that
  observe the importer's run, and refuses a sandbox nested past the
  composed `limits.maxSubEngineDepth`. A sandbox reaches what the
  program that runs it reaches, less what its policy leaves out: in
  place of the file operations, streams, clock and transport its
  registry was built with, the module lends it those of the registry
  running the word (`loader.Lend`) — its file access as it stands,
  under the sandbox's policy; its streams and the one reader over its
  input; its clock and HTTP transport; its formats; a table store only
  where it has one. So the files a host gives a program, a mount, a
  program's in-memory file system and the model a check runs a module
  body's writes in are a sandbox's files too. The environment, the
  script's arguments and the terminal are not lent: a sandbox has of
  those what `Host.Sandbox` installs. The kernel holds the words a
  sandbox runs to its policy; its imports are its resolver's to admit,
  and a resolver that does not read the registry's policy, as
  `pure.NativeResolver` does not, admits every module it offers.
- **`modules/repl`** (`github.com/boru-lang/boru/praxis/go/modules/repl`),
  `boru:repl`, a socket REPL, written in boru: `Repl.serve` evaluates
  each line it is sent in a fresh sandbox, against the session's
  history, and replies with the result; `Repl.connect` and `Repl.eval`
  are its client, and `Repl.close` stops either. Its body imports
  `boru:net` and `boru:vm`.
- **`modules/debug`** (`github.com/boru-lang/boru/praxis/go/modules/debug`),
  `boru:debug`, the debugging and introspection words: `Debug.tap`,
  `label` and `dump` print a value as it passes, and `trace` each step
  of a body; `assert` and `todo`; `parse`, `deps`, `explain`, `sig`,
  `body` and `disasm` read code; `words`, `defs`, `modules`, `stack` and
  `watch` the program's state; `sizeof`, `shape`, `heap` and `gc` its
  values and memory; `steps`, `time`, `bench` and `profile` measure a
  body; `step`, `break`, `break-when` and `run-stepped` step it; and
  `widget` and `dashboard` render a snapshot. Two words need what only
  the host knows, and `Host` lends each: `Debug.modules` lists the
  modules its `ModuleNames` names, and `Debug.disasm` compiles its body
  on a registry `NewRegistry` builds for the registry running the word
  — the body is the program's code, and held to the program's policy —
  which the module nests under the program's, marks ready and gives its
  root context. A word the host
  does not lend is not offered. The stepping words pause at the
  controller the host installs (`SetHostDebugOps`), and `time` and
  `bench` read the run's clock.

- **`praxis`** (`github.com/boru-lang/boru/praxis/go`), the slots on a
  registry that hold what a host hands a run, with the functions a host
  installs them by and a word reaches them through: `SetHostFileOps`
  with `HostFileOps` and `EffectiveFileOps`, `SetHostPolicy` and
  `HostPolicy`, `SetHostClock` and `EffectiveClock`, `SetHostEnvOps` and
  `HostEnvOps`, `SetHostStreamProbe` and `HostStreamProbe`,
  `SetHostHTTPOps` and `EffectiveHTTPOps`, `SetHostDebugOps`, and the
  script's arguments. Under a policy the file system is installed behind
  the policy's checks (`NewPermissionedFileOps`) and the environment
  shows only the names the policy allows; a capability the policy
  uninstalls is not installed at all, and the file system then answers
  every operation with a `*NotInstalledError`. `EffectiveFileOps`
  follows a program's own switch to a file system in memory or an
  overlay, and `FileAccessUnrestricted` says whether a run's reads reach
  the operating system's file system with nothing between them; an aontu
  source that may include a file is refused unless they do
  (`AontuIncludeRefusal`), because aontu reads an include itself.
  `PolicyRefusalCoded` gives a refusal the error code a program
  dispatches on, and `PolicyResolver` puts the policy in front of a
  host's native-module resolver: an import the `modules` scope denies,
  or of a module whose own `install` is false, is refused with that
  code before the module is built. `LibraryLoad` marks a registry while
  a module written in boru loads on it: the imports that module's body
  makes are the host's own, and the resolver admits them. The policy
  stays on the registry throughout, so every other gate holds.
- **`policy`** (`github.com/boru-lang/boru/praxis/go/policy`), the
  permissions model. A profile holds scopes — `engine`, `modules`,
  `fileops`, `network`, `sqlite`, `formats`, `env`, `process`, `clock`,
  `log`, `terminal` and `vault`, and `global`, the hard caps — each with
  a default and an ordered list of rules. It compiles to a `Policy`,
  which the kernel's dispatch, the module resolver and every capability
  wrapper consult before they act.
  `Load` gives a built-in profile by name (`BuiltinNames`: `full`,
  `trusted`, `sandbox`, `compute`, `gen`, `read-only`, `client`), or
  else the user's own of that name from
  `$XDG_CONFIG_HOME/boru/policies`; `LoadFile`, `LoadInline` and
  `FromMap` read a profile you hand them. `Compose(parent, child)`
  checks every request against both, so a child can narrow its parent
  and never widen it.
- **`capabilities`** (`github.com/boru-lang/boru/praxis/go/capabilities`),
  the host's side of a run's effects, as interfaces with their
  implementations:
  - the file system, `FileOps`: the operating system's (`NewDefault`),
    in memory (`NewMem`), a writable layer over another (`NewOverlay`)
    and a read-only ZIP archive (`NewZip`);
  - the environment, `EnvOps` (`OSEnvOps`, `MapEnvOps`);
  - the terminal probe, `StreamProbe` (`OSStreamProbe`,
    `FixedStreamProbe`);
  - the clock, `Clock` (`WallClock`, `FixedClock`);
  - HTTP and TLS: `HTTPOps`, `TLSProfile` with `TLSConfigFor` and
    `TLSServerConfigFor`, and the client identities `StaticIdentity` and
    `FileIdentity`;
  - the debugger's hooks, `DebugOps` and `StepController`.
- **`tuikit`** (`github.com/boru-lang/boru/praxis/go/tuikit`), the core
  of the terminal toolkit, and no terminal code: the `Backend` a
  terminal implements; frames of styled cells (`Frame`, `Cell`, `Style`,
  `Color`) and the least set of runs that turns one frame into the next
  (`DiffFrames`); `Render`, which lays a widget tree out on a frame; the
  display widths of text (`StringWidth`, `RuneWidth`); and
  `VirtualBackend`, a terminal in memory for tests and for hosts without
  one. The terminal itself is the host's; the CLI's is in
  `cmd/go/internal/termback`.
- **`stackform`** (`github.com/boru-lang/boru/praxis/go/stackform`), a
  program as the kernel ran it, in strict stack order: `Compile` runs a
  program on a registry and records each literal it pushed and each word
  it called, at the arity the call matched; `Eval` replays the record,
  `Pretty` writes it back as boru, and `Equal` and `Cost` compare and
  weigh two.
- **`modules/test/shrink`**
  (`github.com/boru-lang/boru/praxis/go/modules/test/shrink`), the
  shrinker of `boru:test`'s property tests: `Reduce` deletes, replaces
  and simplifies the steps of a failing program's stack form for as long
  as it still fails, under a `Policy` of which words may be dropped or
  rewritten.
- **`debugserve`** (`github.com/boru-lang/boru/praxis/go/debugserve`),
  a running registry served over HTTP behind a bearer token on loopback
  — its words, its definitions, its heap and evaluation, and the event
  channel of a serverless function — with the `Client` that attaches to
  it, including the wire shape (`StepState`) and the verbs of the remote
  stepping surface, whose routes the debugger mounts behind the server's
  `Auth`.

It depends on the kernel
([core](https://pkg.go.dev/github.com/boru-lang/boru/core/go)), whose
programs `stackform`, the shrinker and the debug server work with;
[parser](https://pkg.go.dev/github.com/boru-lang/boru/parser/go), which
reads a profile; the word index of
[pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go)'s `help`,
which the debug server lists the words from; and on
[fsnotify](https://pkg.go.dev/github.com/fsnotify/fsnotify) for watches
on the file system, [x/sys](https://pkg.go.dev/golang.org/x/sys) for
locks, memory maps, extended attributes and file-system information, and
[x/term](https://pkg.go.dev/golang.org/x/term) for the terminal probe;
and, for `boru:io`, on pure/format's readers and writers,
[x/text](https://pkg.go.dev/golang.org/x/text) for the text encodings a
read or a write may name, and tabnas's
[jsonic](https://pkg.go.dev/github.com/tabnas/jsonic/go) and
[multisource](https://pkg.go.dev/github.com/tabnas/multisource/go) for
the `@"path"` include a jsonic document makes, which resolves through the
reading run's file access.
`tuikit` uses the standard library alone; `output` and `fileinfo` the
kernel alone, `modules/rand` the kernel and pure, `modules/timeutil` the
kernel, the checker, basic's content types and pure, and `modules/log`
the kernel, `policy`, basic's content types and pure; `modules/io`
imports the root package, `capabilities` and `policy`, the checker,
basic, pure and pure/format; `process` the root package and `policy`,
the checker, basic and its content types; `modules/net` the root
package, `capabilities`, `policy` and `process`, the checker, basic and
its content types, and pure; `modules/tui` the root package, `policy`,
`process`, `modules/net` and `tuikit`, the checker, basic and its content
types, and pure; `modules/vault` the root package, `capabilities`,
`policy` and `modules/net`, the checker, basic and pure; `loader` the
root package, `capabilities`, `policy` and `modules/io`, pure and
pure/format; `describe` the root package, `capabilities` and `loader`,
pure and its `help`; `bodymod` the kernel alone; `modules/cli`,
`modules/sift` and `modules/vaulttui` the kernel, `bodymod` and pure,
the modules their bodies import being the host's to offer; and
`modules/test` the kernel, the checker, `bodymod`, pure, `modules/rand`,
`stackform` and `modules/test/shrink`; `modules/vm` the root package and
`policy`, the checker and pure; `modules/repl` the kernel, `bodymod`
and pure; and `modules/debug` the root package, `capabilities`,
`describe` and `stackform`, the checker and pure. The root package
links the capability implementations, and with them the network code, so
a set or a module a lower tier may take does not live there.

## Use

A host built on the pure words leaves `print` out unless it asks for it
(design/CLI-BASE-LAYER.0.md §3.3); without it, a script's results come
back as values. To let scripts print, it installs the one set and says
where `print` writes:

```go
r, err := core.NewRegistry()
if err != nil {
	return err
}
if err := pure.Register(r); err != nil {
	return err
}
if err := output.InstallPrint(r); err != nil { // print, and nothing else of praxis
	return err
}
r.Output = os.Stdout // a registry writes nowhere until its host gives it a stream
r.InitRootContext()
r.MarkReady()
```

A host offers `boru:rand`, `boru:time-util`, `boru:log`, `boru:io`,
`boru:net`, `boru:tui` and `boru:vault` the way it offers pure's native
modules, with a resolver; `import "boru:rand"` then binds `Rand`,
`import "boru:time-util"` binds `TimeUtil`, `import "boru:log"` binds
`Log`, `import "boru:io"` binds `IO`, `import "boru:net"` binds `Net`,
`import "boru:tui"` binds `Tui`, and `import "boru:vault"` binds
`Vault`:

```go
r.Modules.Resolver = pure.NativeResolver(
	rand.Module(),     // or rand.ModuleWith(seed)
	timeutil.Module(), // or timeutil.ModuleWith(now)
	log.Module(),      // or log.ModuleWith(now)
	io.Module(),
	net.Module(), // or net.ModuleWith(words of the host's own)
	tui.Module(),
	vault.Module(),
)
```

`boru:tui` and `boru:vault` reach a terminal and a vault only through
the backends a host registers; without one, a program that asks for
either is refused:

```go
screen := tuikit.NewVirtualBackend(80, 24) // a terminal in memory
if err := tui.RegisterHost(r, tui.Spec{
	Name: "virtual",
	Open: func() (tuikit.Backend, error) { return screen, nil },
}); err != nil {
	return err
}
if err := vault.RegisterHost(r, vault.Spec{
	Name: "cli",
	Do:   hostVault.Do, // func(op string, params map[string]any) (any, error)
}); err != nil {
	return err
}
```

A program's TLS client identity is the host's to register before the
run; the program names it (`tls: {identity: acme/q}`) and never holds
the key:

```go
id, err := capabilities.FileIdentity("client.crt", "client.key")
if err != nil {
	return err
}
net.RegisterClientIdentity(r, "acme", id)
```

`boru:io` reads and writes through what the host installs before the
program runs — a file system, and the formats a read decodes with and
a write encodes with:

```go
praxis.SetHostFileOps(r, capabilities.NewMem())     // or NewDefault(), the process's own
io.SetHostFormats(r, format.DefaultFormats())       // pure/format's readers and writers
io.SetHostExtensions(r, format.DefaultExtensions()) // which format a file's extension names
```

A host gives a registry the loader of file modules, with the registry
a module body runs on — the same words its programs have, built as it
builds theirs:

```go
loader.Install(r, loader.Host{
	NewRegistry: newRegistry, // func() (*core.Registry, error)
})
// import "./lib/math.boru" runs the file; import "./config.json" reads it
```

The modules written in boru take the same: a host lends them its
language, and offers each with the modules its body imports —
`boru:cli`'s imports `boru:io` and `boru:string-util`, `boru:sift`'s
`boru:string-util`, `boru:array-util` and `boru:minilang`, and
`boru:vault-tui`'s `boru:tui`, `boru:vault`, `boru:math-util` and
`boru:string-util`; `boru:test`'s imports none (a property check binds a
seeded `boru:rand` generator to `r` itself):

```go
h := bodymod.Host{
	NewRegistry: loader.Host{NewRegistry: newRegistry}.Body,      // a module's home, built for its importer
	Inherited:   func() []string { return []string{tui.CapHost} }, // slots a home may take
	Loading:     praxis.LibraryLoad,                               // a body's own imports are the host's
}
r.Modules.Resolver = pure.NativeResolver(
	cli.Module(h), sift.Module(h), vaulttui.Module(h), test.Module(h),
	io.Module(), tui.Module(), vault.Module(),
	puremods.StringUtil(), puremods.ArrayUtil(), puremods.MathUtil(), // pure/go/modules
	querymods.MiniLang(),                                             // pure/query/go/modules
)
```

`boru:vm` runs each sandbox on a registry its host builds under the
policy it is handed — a run's, already composed with the importer's, or
for `Vm.check` the importer's own — in the host's language, offering the
modules a sandbox may import. The policy goes in
before the capabilities it guards, since a file system installed under a
policy is installed behind its checks. What the registry is built with
for reaching the system — file operations, streams, a clock, a
transport — the module replaces with its caller's, under that policy,
so a host need give a sandbox's registry none of them. `boru:repl`, written in boru,
takes the host's language as the others do and imports `boru:net` and
`boru:vm`:

```go
sandboxes := vm.Host{Sandbox: func(pol policy.Policy) (*core.Registry, error) {
	r, err := newRegistryUnder(pol) // the language, praxis.SetHostPolicy(r, pol) before its capabilities
	if err != nil {
		return nil, err
	}
	r.Modules.Resolver = pure.NativeResolver(puremods.MathUtil()) // what a sandbox may import
	return r, nil
}}
r.Modules.Resolver = pure.NativeResolver(
	vm.Module(sandboxes),
	repl.Module(h), net.Module(),
)
// Vm.run "1 add 2" is 3, run under the 'sandbox' profile and r's own policy
```

The process model's words are three sets. A host installs them after
basic's fundamental words (`def`, `fn` and the rest a program is written
with), since what a process or a service runs is a function:

```go
r, err := core.NewRegistry()
if err != nil {
	return err
}
for _, install := range []func(*core.Registry) error{
	basic.Register, pure.Register,
	process.InstallPatrun, process.InstallProcess, process.InstallService,
} {
	if err := install(r); err != nil {
		return err
	}
}
r.InitRootContext()
r.MarkReady()
```

A host that runs programs it did not write gives the run a policy. With
none, every word may run with the access the process has:

```go
p, err := policy.Load("sandbox") // or "compute", "read-only", or a profile of your own
if err != nil {
	return err
}
b, err := lang.New(lang.Options{Policy: p})
// b.Run(`import "boru:net"`) is refused: permission_denied
```

The capabilities are what a host installs where the process's own would
otherwise be reached. A test, a sandbox or a build step gives a run the
file system in memory and a fixed clock, so what it reads and what time
it reads are the host's to say:

```go
b.SetFileOps(capabilities.NewMem()) // the run's file words read and write memory
b.SetClock(capabilities.FixedClock{T: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)})
```

The environment and the terminal are the other way round: a run reads
no environment variable unless its host hands it an `EnvOps`, and
learns nothing of the terminal unless its host installs a
`StreamProbe`.

## The rule

A word that can read or change anything outside the engine is a praxis
word; every other word is a pure one, in
[pure](https://pkg.go.dev/github.com/boru-lang/boru/pure/go) and its
family. The purity gate (`make purity-gate`) holds the line from the
other side: a module under `pure/` that requires this one, or a pure
package that imports one of its packages, is refused. So a binary built
from the kernel, `basic` and the pure modules has no code that opens a
file or a socket, whatever a program asks of it, and one that links
praxis has its effects in one place, behind a policy.

The module builds, with cgo off, for linux on amd64, arm64, 386 and arm,
darwin and windows on amd64 and arm64, freebsd/amd64, js/wasm and
wasip1/wasm, and CI compiles every package for each (`scripts/tiers.sh`);
its tests run as linux/386 binaries as well (`make test-32bit`). What a
platform does not have is refused with an error, not emulated: memory maps
on wasm, and extended attributes anywhere but linux and darwin. A file
lock on wasm, where no other process shares the file, holds nothing.

Its tests are the packages' own and need nothing of the repository
around them; those that run programs build their registry from the
kernel, [basic](https://pkg.go.dev/github.com/boru-lang/boru/basic/go)
and pure. The language's tests over the capabilities, the policy, the
terminal and the debugger — those that need the whole language — stay in
`lang`.
