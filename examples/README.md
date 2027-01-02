# Building a CLI on boru

boru is a set of Go libraries, and a command-line tool built on them takes
as much of the language as it needs: from a few commands of its own up to
the whole language, with files, processes and the network. The libraries
are cut into six tiers, and [`go/`](go/) holds a small CLI on each, `tier0`
to `tier5`. Each is one `main.go` of 88 to 171 lines with its tests
(`main_test.go`, at 100% coverage), and each differs from the tier below it
only by what its tier adds; `tier2` has a REPL besides, and `terminal` is
that REPL with a line editor. This guide walks through them.

Every one is built on [`host`](../host/go/README.md), the library a Go
program embeds boru with: an engine made from options, the host's own
words declared in a line each, and every failure one error type. A tier is
what the options install; at tier 5 that is
[`lang`](../lang/go/README.md), the whole language.

Each example runs its arguments, joined with spaces, as one program, and
prints each value the program leaves, one to a line. A failed program
prints its error to the standard error and exits 1; no program at all
prints a usage line and exits 2. `tier2 --repl` reads its programs a line
at a time instead, and so does `terminal` ([A REPL](#a-repl)).

```sh
cd examples/go
go run ./tier0 'greet "world"'          # 'hello, world'
go install ./...                        # tier0 … tier5 and terminal, in $(go env GOPATH)/bin
```

The transcripts below are the examples installed that way and run.

## First: tiers 0 to 3 have no `print`

An engine is quiet: what a program writes is discarded, and it has no
input, until the host passes it streams (`host.Options.Out`, `Err` and
`In`). And no set of tiers 0 to 3 has a `print` word. `print` writes to a
stream, so it is not pure ([ADR-017](../ADR.md#adr-017)); it is a set of
its own in `praxis`. A program on these tiers answers with the values it
leaves, and the CLI prints them as it chooses:

```
$ tier2 'print 1'
error: [boru/undefined_word]: undefined word: print
  --> 1:1
  1 | print 1
      ^^^^^ undefined word: print
  = note: the static check refused the program; nothing was run
```

A CLI that wants its programs to print installs that one set and passes
the engine a stream:

```go
import "github.com/boru-lang/boru/praxis/go/output"

eng, err := host.New(host.Options{
	Install: []host.Set{basic.Register, pure.Register, pure.InstallMacro, output.InstallPrint},
	Out:     os.Stdout,
})
```

The `output` package imports only the kernel, so the binary stays what it
was. The tier gate's program
[`withpraxis`](../test/go/tiergate/testdata/withpraxis/main.go) is tier 2
with `print`, `boru:rand` and the source-location words, and it still
builds static, with no network code. Tier 4's example installs `print`
with the rest of its effects.

## The tiers

| tier | a program gets | the host installs | example | the boru modules it links |
|---|---|---|---|---|
| 0 commands | literals, lists, maps, groups, and the host's own words | nothing: `host` alone | [`tier0`](go/tier0/main.go) | host, core, parser, check |
| 1 scripting | definitions, functions, generics, `if` `case` `for` `while` `do`, the stack words | `basic` | [`tier1`](go/tier1/main.go) | + basic |
| 2 computation | arithmetic, comparison, logic, strings, lists, maps, access, types and conversion, sorting, the macro words, and the pure modules | `pure` | [`tier2`](go/tier2/main.go) | + pure |
| 3 data | the formats and the query languages | `pure/format`, `pure/query` | [`tier3`](go/tier3/main.go) | + pure/format, pure/query |
| 4 system | output, files, the environment, the clock, processes, the network, logging; SQLite; the API words — under a policy | `praxis`, `praxis/sqlite`, `praxis/sdk` | [`tier4`](go/tier4/main.go), with `print` and `boru:io` | + praxis |
| 5 everything | the whole language | `lang` | [`tier5`](go/tier5/main.go) | all of them: + lang, praxis/sqlite, praxis/sdk |

The tiers are presets over sets, not a ladder a host must climb
([design/CLI-BASE-LAYER.0.md](../design/CLI-BASE-LAYER.0.md) §3.4). Each
module installs its words as named sets — `pure` alone has
`InstallArithmetic`, `InstallComparison`, `InstallList` and twenty more —
and a host may take tier 0 with two of them and nothing else. Each module's
README lists its sets.

Tiers 0 to 3 have no ambient authority by construction: the code that
opens a file or a socket is not in the binary, and a program reaches
outside the run only through the words the host writes. The tier gate
(`test/go/tiergate`, which `make purity-gate` and CI run) builds the
examples of tiers 0 to 3 with cgo on, and fails if one reaches Go's `net`
package or cgo, or is not statically linked. It holds `host` to the kernel
as well: the engine links the interpreter, the parser and the static
check, and nothing else of boru. And it holds the terminal module
([At a terminal](#at-a-terminal)) to the engine and its line editor.

The binaries, built with `CGO_ENABLED=0 go build -trimpath -ldflags='-s -w'`
by Go 1.27.5 for linux/amd64, come to about 6.4 MB (tier 0), 7.0 MB (1),
9.6 MB (2), 14.3 MB (3), 17.5 MB (4) and 29.1 MB (5).

## Tier 0: commands

[`tier0/main.go`](go/tier0/main.go) is the whole skeleton. An engine is
built from its options, and the host's own words are declared on it:

```go
func engine() (*host.Engine, error) {
	eng, err := host.New(host.Options{
		Install: sets,
		Limits:  host.Limits{Steps: maxSteps},
		Check:   true,
	})
	if err != nil {
		return nil, err
	}
	return eng, eng.Command("greet", host.Args(core.TString).Returns(core.TString), greet)
}
```

`host.New` with no options is the bottom of the stack: the kernel's values
and no word at all, output discarded, no input, no module, no limit and no
capability. A host adds what it means to offer. `Install` lists the sets
of words a program has, and at tier 0 `sets` is empty; `Limits` bounds
each run; `Check` has each program checked before it runs.

A program is run on the engine, and each value it leaves is printed:

```go
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tier0 program...")
		return 2
	}
	eng, err := engine()
	var out []core.Value
	if err == nil {
		out, err = eng.Eval(ctx, strings.Join(args, " "))
	}
	if err == nil {
		err = host.Print(stdout, out...)
	}
	return host.Report(stderr, err)
}
```

`eng.Eval` parses the program, checks it, runs it, and returns the values
it leaves. `host.Print` writes each on a line of its own, as the language
writes it: a string quoted, and every character a terminal would act on
escaped. At tier 0 a program is literals, lists, maps and groups, and the
host's own words:

```
$ tier0 'greet "world"'
'hello, world'
$ tier0 '[1 "two" {three: 3}]'
[1 'two' {three:3}]
```

`host.Report` writes an error to the stream it is given, on a line that
starts `error:`, and answers the process's exit status: 0 for no error and
1 for a failure. It writes the error through `host.ErrorText`, which
escapes every character a terminal would act on and keeps newlines and
tabs, so an error that quotes a program's text prints safely.

The context is the run's: when it ends, the run ends, and the program
fails as cancelled. `main` passes `context.Background()`, which nothing
ends, so an interrupt ends the process as the operating system ends any.
[Programs you did not write](#programs-you-did-not-write) gives a run a
deadline, and tier 4 an interrupt of its own.

### One error type

Every error `Eval` returns is a `*core.BoruError`: the parser's, the
static check's, a limit's, a word's. Its text is its whole report: its
code, its position and the line it points at.

```
$ tier0 'greet 42'
error: [boru/no_signature]: cannot call `greet` — no signature matches the arguments; got (Integer); nearest [String]; assuming best-fit candidate for analysis
  --> 1:1
  1 | greet 42
      ^^^^^ cannot call `greet` — no signature matches the arguments; got (Integer); nearest [String]; assuming best-fit candidate for analysis
  = note: the static check refused the program; nothing was run
```

A CLI that does something of its own with a failure reads the error's
fields (`errors.As` into a `*core.BoruError`: `Code`, `Detail`, `Row`,
`Col`), and `errors.Is(err, host.ErrRefused)` tells a program the check
refused from one that failed while it ran.

### The static check

With `Check: true`, a program the check refuses is not run at all: no word
of it is called, the first included. That is what the `boru` command does
by default, and it is why a typing mistake on a script's last line does
not leave the script half done.

`Eval` returns the check's first error. `eng.Diagnostics()` is everything
the last check found, warnings included, for a CLI that prints them all:

```go
for _, d := range eng.Diagnostics() {
	fmt.Fprintf(stderr, "%d:%d %s %s: %s\n", d.Row, d.Col, d.Severity, d.Code, core.DiagText(d.Detail))
}
```

`eng.Check(ctx, src)` runs the check alone and runs nothing, for a CLI
with a `check` command of its own.

The check has a registry of its own, built as the program's is, so what
it costs is a second registry and a pass over the program: on the machine
that built the binaries above, 0.2 ms of a run at tier 1, 0.5 to
0.6 ms at tiers 2 to 4, and 1.1 to 1.4 ms at tier 5, where the second
registry is the whole language's. A CLI whose every part of a millisecond matters
leaves `Check` out, and its programs fail where they fail.

### Host words

`eng.Command` declares a word in one line: its name, the shape of its
call, and the Go function that runs it.

```go
eng.Command("greet", host.Args(core.TString).Returns(core.TString), greet)

func greet(c *host.Call) error {
	name, err := core.AsString(c.Arg(0))
	c.Return(core.NewString("hello, " + name))
	return err
}
```

`host.Args` lists the types of the word's arguments in the order they are
written, and `Returns` the types of what it gives back. The handler reads
an argument with `c.Arg(i)` and gives values back with `c.Return`. An
error it returns fails the call, at the word's position in the source: a
`*core.BoruError` as it is, and any other error as a `host_error` that
`errors.Unwrap` reaches. A handler that panics fails its call the same
way, and the process goes on.

A call binds its arguments in the order of the word's `Args`. It fills
positions from the tokens written after the word, in written order, then
fills every remaining position from the value stack, top of the stack
first. So each argument may be written after the word, and one that is
not comes from the stack:

```
$ tier0 'greet "world"'
'hello, world'
$ tier0 '"world" greet'
'hello, world'
```

With two arguments, the rule decides which one is `c.Arg(0)`. A word `pair`
declared `host.Args(core.TString, core.TString)`, which reports what it
was given, sees:

| program | `c.Arg(0)` | `c.Arg(1)` |
|---|---|---|
| `pair "a" "b"` | `a` | `b` |
| `"a" "b" pair` | `b` | `a` |
| `"a" pair "b"` | `b` | `a` |

boru's style writes a word in forward form, `f a b`
([STYLE-GUIDE.md](../STYLE-GUIDE.md) §S2), so a host word's arguments are
ordered for that form: `Args` in written order. The two-argument operators
are written infix instead — `10 sub 3` — which is why `sub` computes its
second argument less its first.

A `Spec` has two more methods. `Optional(i)` lets the argument at one
position be left out — an options map written last (`greet "ada" {loud:
true}`), a query written first — and `c.Has(i)` tells the handler which
form it was called in. `Quote(i)` has a position read as written rather
than evaluated: declared `core.TAtom`, it takes a bare word as a name, as
in `load book`.

## Tier 1: scripting

[`tier1`](go/tier1/main.go) adds one set, the base language:

```go
var sets = []host.Set{basic.Register}
```

A program can define words and functions of its own, branch and loop:

```
$ tier1 'def twice fn [[s:String] [List] [[s s]]]  twice (greet "world")'
['hello, world' 'hello, world']
```

It has no arithmetic and no comparison yet:

```
$ tier1 '1 add 2'
error: [boru/undefined_word]: undefined word: add
  --> 1:3
  1 | 1 add 2
        ^^^ undefined word: add
  = note: the static check refused the program; nothing was run
```

## Tier 2: computation

[`tier2`](go/tier2/main.go) adds the pure words and the macro words, and
lets a program import modules:

```go
var sets = []host.Set{basic.Register, pure.Register, pure.InstallMacro}

var modules = puremods.All()

// in engine():
eng, err := host.New(host.Options{
	Install: sets,
	Modules: pure.NativeResolver(modules...),
	Limits:  host.Limits{Steps: maxSteps},
	Check:   true,
})
```

- `Modules` answers `import "boru:…"` from the modules the host offers:
  here the pure ones, `boru:array-util`, `boru:bin-util`, `boru:fmt`,
  `boru:fn-util`, `boru:logic-util`, `boru:math-util`, `boru:matrix-util`,
  `boru:report`, `boru:scry`, `boru:string-util` and `boru:type-util`. A
  module the host does not offer is not there:

  ```
  $ tier2 'import "boru:io"'
  error: [boru/runtime_error]: import: unknown native module: boru:io
    --> 1:1
    1 | import "boru:io"
        ^^^^^^ import: unknown native module: boru:io
  ```
- The body of a module the program defines
  (`import module [export "M" {x: 1}]  M.x add 1` is `2`) runs on a
  registry the engine builds as it built the program's, so the body has
  the program's words, the host's own included.

```
$ tier2 'def fact fn [[n:Integer] [Integer] [if (n lte 1) [1] [n mul (fact (n sub 1))]]]  fact 20'
2432902008176640000
$ tier2 'import "boru:math-util"  MathUtil.sqrt 2.0'
1.4142135623730951
```

Nothing tier 2 links reaches outside the run, and `make purity-gate` holds
`pure` to that.

## Tier 3: data

[`tier3`](go/tier3/main.go) offers the formats and the query languages as
modules, and gives a program the standard input through a host word:

```go
var modules = slices.Concat(puremods.All(),
	[]pure.NativeModule{puremods.StringUtilWith(normalize.Unicode), grammar.Parse()},
	fmtmods.All(), querymods.All())
```

- `fmtmods.All()` is `boru:emitlang` and `boru:parselang`, which give
  `emit` and `parse` their kinds (JSON, YAML, TOML, CSV and more);
  `grammar.Parse()` is `boru:parse`, which builds a parser from a grammar;
  `querymods.All()` is `boru:minilang`, the languages `mini` runs (jq,
  JSONPath, XPath, regular expressions and more).
- `puremods.StringUtilWith(normalize.Unicode)` is `boru:string-util` with
  Unicode normalisation; of two modules with one name, the later is the
  one offered.

The host word `input` answers the program's input, read to its end:

```go
eng.Command("input", host.Args().Returns(core.TString), input)

func input(c *host.Call) error {
	text, err := io.ReadAll(c.In())
	c.Return(core.NewString(string(text)))
	return err
}
```

The CLI passes its standard input as `Options.In`, and `c.In()` is that
stream; inside a module's body it is the importer's:

```
$ echo '{"name":"boru","tags":["cli","lib"]}' |
    tier3 'import "boru:parselang"  def d (parse json (input))  d.tags'
['cli' 'lib']
```

## Tier 4: system

Tier 4 is where a program reaches outside the run, and so where the host
chooses a policy. [`tier4`](go/tier4/main.go) takes two of praxis's
effects, `print` and `boru:io` — files, directories, streams and the
environment. praxis has the rest of tier 4 — the clock, processes and
services, the network, logging and more — and `praxis/sqlite` and
`praxis/sdk` have the SQLite store and the API words, each for a host to
offer the same way ([praxis/go/README.md](../praxis/go/README.md)).
[lang](../lang/go/README.md) wires all of them, and is their worked
example.

```go
var sets = []host.Set{basic.Register, pure.Register, pure.InstallMacro, content.Install, output.InstallPrint, loads}
```

`content.Install` is basic's predefined types: the time family, e-mail
addresses and URLs. They import Go's `net` packages to check what they
hold (they open no connection), which is why the static tiers leave them
out. `loads` is a set of the CLI's own, the loader of the modules a file
holds:

```go
func loads(r *host.Registry) error {
	loader.Install(r, loader.Host{NewRegistry: host.BodyBuilder(r), Inherited: inherited})
	return nil
}
```

A module's body runs on a registry `host.BodyBuilder` builds as the engine
builds one, and the loader gives it the importer's policy, file access,
formats and streams, and the slots `Inherited` names — here the one
reader over the standard input, and the environment.

The engine offers modules through the policy, and takes what a program
may reach as a grant:

```go
p, err := policy.LoadInline(profile)
if err != nil {
	return nil, err
}
eng, err := host.New(host.Options{
	Install: sets,
	Grant:   []host.Set{grant(p)},
	Modules: praxis.PolicyResolver(pure.NativeResolver(modules...)),
	In:      stdin,
	Out:     stdout,
	Err:     stderr,
	Limits:  host.Limits{Steps: maxSteps},
	Check:   true,
})
```

- `praxis.PolicyResolver` offers a module only as the policy allows.
- A grant is installed before the sets, on the program's registry and not
  on a module body's: a body has what its importer's loader hands down,
  and nothing a grant would give it afresh.
- The policy is loaded once, outside the grant. The engine builds more
  than one registry — the static check has its own — and loading a
  profile is the slowest step of this CLI's start, about 2 ms.

`grant` is the set that gives a registry what a program may reach:

```go
func grant(p policy.Policy) host.Set {
	return func(r *host.Registry) error {
		praxis.SetHostPolicy(r, p) // first: what is installed after it is wrapped in it
		praxis.SetHostFileOps(r, capabilities.NewDefault())
		praxis.SetHostEnvOps(r, capabilities.OSEnvOps{})
		iomod.SetHostFormats(r, format.DefaultFormats())
		iomod.SetHostExtensions(r, format.DefaultExtensions())
		iomod.InstallStdinLines(r)
		return nil
	}
}
```

The file operations are the operating system's file system, and the
environment is the process's, both under the policy; the formats are the
ones `IO.read` decodes a file by; `InstallStdinLines` makes the one
buffered reader over the program's input — the engine has set the
registry's streams by then — that `IO.read` and `IO.read-line` share. The
policy is a profile of the CLI's own:

```
{
	version: 1
	name:    "tier4"
	extends: "read-only"
	scopes:  { modules: { words: { rules: [{ allow: ["import"] }] } } }
}
```

`read-only` is one of the built-in profiles (`client`, `compute`, `full`,
`gen`, `read-only`, `sandbox` and `trusted`): files read, never written; no
network and no processes; of the environment, only `LANG`, `TZ` and
`BORU_*`. The CLI's profile lets a program import every module it offers.
In `examples/go/tier4`, where its test data is:

```
$ tier4 'import "boru:io"  IO.read (make Pathon "testdata/hello.txt")'
'hello, file\n'
$ tier4 'import "boru:io"  IO.write (make Pathon "x.txt") "hi"'
error: [boru/permission_denied]: write: permission denied: fileops.write (policy "tier4": global.disk.write (rule #3), args=map[bytes:2 path:x.txt])
  --> 1:19
  1 | import "boru:io"  IO.write (make Pathon "x.txt") "hi"
                        ^^ write: permission denied: fileops.write (policy "tier4": global.disk.write (rule #3), args=map[bytes:2 path:x.txt])
$ tier4 'print "a\tb"'
a	b
```

A module in a file is read as the policy lets a program read a file, and
its body runs under the policy of the program that imports it. The engine
gives every registry it builds its parser, which the loader reads the file
with, so a file past `Limits.SourceBytes` is refused as a program is:

```
$ tier4 'import "./testdata/shout.boru"  shout.loud (greet "world")'
'hello, world!'
$ tier4 'import "./testdata/scribble.boru"'
error: [boru/permission_denied]: import: ./testdata/scribble.boru: write: permission denied: fileops.write (policy "tier4": global.disk.write (rule #3), args=map[bytes:2 path:testdata/new.txt])
  --> ./testdata/scribble.boru:4:27
  2 | # of the program that imports it, which refuses the write.
  3 | import "boru:io"
  4 | export "scribble" {done: (IO.write (make Pathon "testdata/new.txt") "hi")}
                                ^^ import: ./testdata/scribble.boru: write: permission denied: fileops.write (policy "tier4": global.disk.write (rule #3), args=map[bytes:2 path:testdata/new.txt])
  5 | 
```

A program the check refuses has printed nothing, because none of it ran:

```
$ tier4 'print "before"  nosuch 1'
error: [boru/undefined_word]: undefined word: nosuch
  --> 1:17
  1 | print "before"  nosuch 1
                      ^^^^^^ undefined word: nosuch
  = note: the static check refused the program; nothing was run
```

## Tier 5: everything

[`tier5`](go/tier5/main.go) is tier 4 with the whole language: every word
and every module boru has, the network, processes and services among
them. [`lang`](../lang/go/README.md) offers the language to an engine in
three pieces, and the example's engine is tier 4's with them in place of
its own lists:

```go
eng, err := host.New(host.Options{
	Install: sets, // lang.Sets()
	Grant:   []host.Set{lang.Grant(p), environment},
	Modules: lang.Modules,
	In:      stdin,
	Out:     stdout,
	Err:     stderr,
	Limits:  host.Limits{Steps: maxSteps},
	Check:   true,
})
```

- **`lang.Sets()`** are the language's words, as sets, and with them the
  loader of the modules a file holds. A module's body runs on a registry
  the engine builds as it built the program's, so it has the host's own
  words, under the importer's policy and with what the importer reaches.
- **`lang.Grant(p)`** gives a program the process's files, the data
  formats, one reader over the program's input and a table store, each
  under the policy `p`. With `nil` in place of a policy, a program's file,
  network and database words run with the access the process has.
- **`lang.Modules`** resolves every module boru has — those written in Go
  and those written in boru — as the policy of the registry that imports
  allows.

`lang.Grant` leaves out the environment, the script's arguments and the
terminal's probe, so a program has none of them unless the host grants
them. The example grants the environment, in a set after `lang.Grant`,
where the policy filters it:

```go
func environment(r *host.Registry) error {
	praxis.SetHostEnvOps(r, capabilities.OSEnvOps{})
	return nil
}
```

The profile is tier 4's:

```
$ tier5 'import "boru:rand"  def r (Rand.with-seed 42)  r.int 0 100'
75
$ tier5 'import "boru:net"  Net.fetch "https://example.com"'
error: [boru/capability_not_installed]: capability "network" is not installed (policy "tier5": network.install=false)
  --> 1:20
  1 | import "boru:net"  Net.fetch "https://example.com"
                         ^^^ capability "network" is not installed (policy "tier5": network.install=false)
```

A module in a file calls the host's `greet` as the program does
([`testdata/hail.boru`](go/tier5/testdata/hail.boru)):

```
$ tier5 'import "./testdata/hail.boru"  hail.twice "world"'
'hello, hello, world'
```

A sandbox a program makes with `boru:vm` (`Vm.run-with`) is the one
exception: it is given the language, and none of the host's own words.

The rest of this guide holds at tier 5 as at the tiers below: the static
check, the flags that bind, a session, the REPL and the terminal are the
engine's, whatever its sets.

`lang.New(lang.Options{…})` is the same construction in one call, on the
process's own streams, and is how the `boru` command builds its language.
It answers a `lang.Boru` in place of an engine, whose `Run(src)` and
`RunContext(ctx, src)` give Go values: an `int64`, a `string` as its raw
text, and the printed text of any other value.

## Data in, results out

A CLI's users have data: a name on the command line, a file of JSON, a
stream of records. [`host`](../host/go/README.md) carries it into a
program as values, and carries the results out as JSON. Neither needs a
library of words, so both work at every tier, tier 0 included. The tier
examples do not use them; the snippets below are the package's examples
(`host/go/example_test.go`), which `go test` runs.

**Flags that bind.** `host.Flags` are four flags in the manner of
`jq --arg`. Each binds a name to a value, which the program reads as it
reads a definition of its own:

| flag | binds the name to |
|---|---|
| `--arg name=text` | the text, as a String |
| `--json name=<json>` | the JSON text, as a value |
| `--file name=path` | the text of the file, as a String |
| `--json-file name=path` | the JSON in the file, as a value |

```go
flags := host.Flags{ReadFile: os.ReadFile}
args, err := flags.Parse(os.Args[1:]) // the flags come off; the rest stays, in order
// … build eng …
err = flags.Bind(eng)
out, err := eng.Eval(ctx, strings.Join(args, " "))
```

A tool built this way and called as

```sh
tool --arg who=world --json 'order={"id":9007199254740993,"lines":[{"sku":"a-1"}]}' \
    '("hello, " add who)' '(order.id add 1)' 'order.lines.0.sku'
```

leaves `'hello, world'`, `9007199254740994` and `'a-1'`. The flags may
stand anywhere among the arguments, `--arg=who=world` is the same flag in
one argument, and `--` ends them. Three things to know:

- **A file is read only if the host says how.** `ReadFile` is the
  function that reads one; a command-line tool gives `os.ReadFile`. With
  none, `Parse` leaves `--file` and `--json-file` where they are, as
  flags that are not its own. A tool whose files are behind a policy
  gives a reader that asks the policy.
- **A CLI with a flag package registers the flags with it.**
  `flags.Arg()`, `flags.JSON()`, `flags.File()` and `flags.JSONFile()`
  are each a `flag.Value` (and a pflag `Value`), under whatever name the
  CLI gives: `set.Var(flags.JSON(), "argjson", "bind `name=json`")`. A
  CLI whose own `--json` means "print JSON" does that.
- **The name is a word's.** It starts with a lower-case letter, and is
  not a word the engine has: `--arg add=1` is refused when the values
  are bound.

**JSON read exactly, and strictly.** `host.FromJSON(r)` reads one JSON
text as a value. A map's keys stay in the order they are written. An
integer is exact whatever its size: 9007199254740993 does not become
9007199254740992 by way of a `float64`, and one past 64 bits is a
BigInteger. A number written with a fraction or an exponent is a Float,
or the Integer a whole one in range is (`1.0` is 1), which is how the
language reads JSON itself.

It is a strict reader, because the text is someone else's. A key written
twice in one map, a string that is not UTF-8, an escape that is half of a
surrogate pair, a number past a Float's range and anything after the text
are refused, with the row and the column. This is what `host.Report`
writes for `--json 'cfg={"a": 1, "a": 2}'`; for `--json-file`, the place
is in the file, and the file is named:

```
error: [boru/json_error]: --json: the key "a" is written twice in one map
  --> 1:10
  1 | {"a": 1, "a": 2}
               ^ --json: the key "a" is written twice in one map
```

Two bounds hold whatever the text: one nested deeper than 10,000 levels
is refused, and so is an integer of more than 10,000 digits, each with
`evaluation_limit`. The second is there because reading a long integer
exactly takes time with the square of its length. Nothing bounds the
size of a text: the reader keeps the token it is reading and the value it
is making, and no more. A tool that reads JSON it has no reason to trust
bounds the stream it hands over, with `io.LimitReader`.

`host.JSONValues(r)` reads the texts of a stream — the lines of an NDJSON
file, or texts that simply follow each other — one at a time, each as
soon as it has arrived. A filter over a stream of records is a loop:

```go
for row, err := range host.JSONValues(os.Stdin) {
	if err != nil {
		return err
	}
	if err := eng.Bind("row", row); err != nil {
		return err
	}
	out, err := eng.Eval(ctx, program) // {sku:row.sku total:(row.qty mul row.price)}
	if err != nil {
		return err
	}
	if err := host.ToJSON(os.Stdout, out[0]); err != nil {
		return err
	}
}
```

**Results as JSON, or as a person reads them.** `host.ToJSON(w, v)`
writes a value as one line of JSON, which is what a `--json` switch
prints: keys in the map's order, integers in full, and every control
character escaped. Each call writes a line, so a loop of calls writes
NDJSON. A value that is not data — a function, a type — is refused, with
its place in the value (`at ["items"][2]`), and nothing is written; the
program turns it into data first. `host.Print(w, values...)` is the
other form, the one the tier examples use.

On 10,000 records (1.3 MB), `FromJSON` takes about two thirds of the
time `json.Unmarshal` takes to decode into an `any`, and `ToJSON` about
two thirds of `json.Marshal`'s.

## A REPL

A CLI that reads its programs a line at a time, at a prompt or from a
pipe, is the same engine with a session on it and a loop over the
session. `tier2 --repl` is one:

```go
func converse(ctx context.Context, eng *host.Engine, stdin io.Reader, stdout, stderr io.Writer) int {
	loop, err := repl.New(eng.Session(host.SessionOptions{KeepStack: true}), repl.Options{
		In:       stdin,
		Out:      stdout,
		Err:      stderr,
		Script:   !terminal(stdin),
		Commands: commands,
	})
	if err != nil {
		return host.Report(stderr, err)
	}
	return loop.Run(ctx)
}
```

```
$ tier2 --repl
> def per fn [[total:Integer n:Integer] [Integer] [total div n]]
> per 10 4
2
> 3
2 3
> add
5
> [1 2
.    3]
5 [1 2 3]
> def rate 3  per 10 0
error: [boru/arith_error]: division by zero
  --> 1:56
  1 | def per fn [[total:Integer n:Integer] [Integer] [total div n]]
                                                             ^^^ division by zero
> rate
error: [boru/undefined_word]: undefined word: rate
  --> 1:1
  1 | rate
      ^^^^ undefined word: rate
  = note: the static check refused the program; nothing was run
> /stack
  [0] 5
  [1] [1 2 3]
> /clear
> /quit
```

- **A session** (`Engine.Session`) is a conversation with the engine.
  What a line defines is there for the next. A line is a transaction:
  the line that divided by zero had defined `rate` first, and `rate` is
  not defined after it. A line that is refused, fails or is cancelled
  leaves the names, the types and the modules as they were. What it did
  outside the engine is done: with `print`, what it printed is printed.
- **`KeepStack`** keeps the values a line leaves as the stack the next
  line starts with, as a calculator does. Without it every line starts
  empty, and the loop shows what the line left.
- **The loop** (`host/go/repl`) shows the prompt, reads on with the
  second prompt while a list, a map, a group or a function's body is
  open, evaluates the whole, and shows what it left on one line. It
  answers `/help`, `/quit`, `/stack` and `/describe` itself, and the
  host adds its own: `/clear` is tier2's.

  ```go
  var commands = []repl.Command{{
  	Name: "clear",
  	Help: "empty the stack",
  	Run:  func(c *repl.Context) error { c.Session.Clear(); return nil },
  }}
  ```
- **An error is drawn where it happened.** The division is in `per`,
  which an earlier line defined, and the report draws that line.
- **From a pipe the lines are a script.** With `Script` the loop writes
  no prompt, and the first line that fails ends it with status 1:

  ```
  $ printf 'def x 20\nx add 1\n' | tier2 --repl
  21
  $ printf '1 add 2\nnosuch\n3 add 4\n' | tier2 --repl; echo "status $?"
  3
  error: [boru/undefined_word]: undefined word: nosuch
    --> 1:1
    1 | nosuch
        ^^^^^^ undefined word: nosuch
    = note: the static check refused the program; nothing was run
  status 1
  ```

  Whether the input is a terminal is the host's to find out. tier2 asks
  whether it is a character device, which the standard library can say.
- **The status** is 0 when the lines run out or at `/quit`, the status a
  program asked to exit with where the host has a word for that, and 1
  for a script that failed.
- **Each line is bounded** as a program given whole is: by
  `Limits.Steps`, and by the context given to `Run`.

The loop reads lines and nothing else. It links no terminal library, so
it has no line editing, history or completion of its own: it reads
through an interface of one method, `repl.Editor`, which a line editor
implements. It listens for no signal either: at `tier2 --repl`, Ctrl-C
ends the process, as it does any command.

With the loop, tier2's binary is 49 KB larger.

### At a terminal

At `tier2 --repl` a mistyped line is typed again: the loop takes each
line whole, as the terminal hands it over. The terminal module,
[`host/term`](../host/term/go/README.md), is the line editor a REPL
wants at a terminal, and [`terminal`](go/terminal/main.go) is tier 2's
REPL with it. The engine is tier 2's; this is the rest of its `run`:

```go
session := eng.Session(host.SessionOptions{KeepStack: true})
options := repl.Options{
	In:       stdin,
	Out:      stdout,
	Err:      stderr,
	Script:   true,
	Commands: commands,
	// Colour is each stream's own to have: an error is in colour
	// when the stream errors are written to is a terminal, and
	// NO_COLOR is not set.
	Color: term.Color(stderr),
}

history := ""
if len(args) == 1 {
	history = args[0]
}
editor, err := term.New(term.Options{In: stdin, Out: stdout, History: history})
switch {
case err == nil:
	// The terminal is given back when the loop ends, and the
	// interrupt is the process's own again.
	defer editor.Close()
	defer term.Interrupts(func() { session.Cancel() })()
	options.Editor, options.Script = editor, false
case !errors.Is(err, term.ErrNotTerminal):
	// The history file could not be opened. ErrNotTerminal is no
	// failure: there is no terminal to edit at.
	return host.Report(stderr, err)
}

loop, err := repl.New(session, options)
if err != nil {
	return host.Report(stderr, err)
}
return loop.Run(ctx)
```

```
$ terminal ~/.terminal_history
> def double fn [[n:Integer] [Integer] [n mul 2]]
> double 21
42
> [1 2
.    3]
42 [1 2 3]
> /clear
> nope
error: [boru/undefined_word]: undefined word: nope
  --> 1:1
  1 | nope
      ^^^^ undefined word: nope
  = note: the static check refused the program; nothing was run
  = help: did you mean `Node`, `None`, or `node`?
> while [true] []
^Cerror: [boru/cancelled]: the run was cancelled
  --> source position unknown
  = the host ended the run through its context (Engine.RunContext); the program did not fail
> while [true] []^C
> 1 add 2
3
> ^D
```

What the transcript cannot show is the keys. `double 21` was typed as
`dou`, Tab, and ` 21`; `/clear` as `/cl` and Tab. The loop that would
never end was ended with Ctrl-C. The line after it was brought back with
the up arrow and given up with Ctrl-C, and Ctrl-D on the empty line ended
the program, with status 0. Started again with the same file, the up
arrow brings back `1 add 2`.

- **The editor is made at a terminal, and only there.** `term.New` fails
  with `term.ErrNotTerminal` when the input is a pipe or a file, or the
  output is a file. That is no failure: the example leaves `Script` on,
  and the loop reads the lines itself, as `tier2 --repl` does from a
  pipe. So `terminal < script.boru` runs a script, and `terminal >
  out.txt` puts no prompt in the file.
- **A line can be changed before it is entered.** The arrow keys move in
  it, Ctrl-A and Ctrl-E go to its ends, Ctrl-W, Ctrl-U and Ctrl-K cut.
  The up and down arrows go through what was entered before, and Ctrl-R
  searches it.
- **Tab completes** the word at the cursor: a command at the start of a
  line, and elsewhere a name the session has — a word, a definition, a
  type, a member of a module after its dot. Pressed again it lists what
  the word could be. The editor asks the loop (`Loop.Complete`), and the
  loop the session, so a function a line defined a moment ago is
  completed as the words are. No space is put after a name, which can go
  on with a dot.
- **The history is kept in the file the host names**, and read back the
  next time: the last 500 lines. The editor makes the file, for its
  owner alone (mode 0600); the directory is the host's to make. A real
  CLI keeps it under the directory `os.UserConfigDir` or
  `os.UserCacheDir` gives it. A line that begins with a space is not
  kept. A file that cannot be opened is an error, which the example
  reports and exits 1 with; with no file named, the history lasts as
  long as the program.
- **Ctrl-C is two things.** While a line is typed the editor reads the
  key and gives the line up. While a line runs, the terminal sends the
  process an interrupt, and `term.Interrupts` has it call
  `session.Cancel`: the line ends as `cancelled` and leaves nothing —
  no definition, no value — and the prompt comes back. Without that
  line of the example, Ctrl-C ends the program.
- **An error is in colour** where it will be seen: `term.Color(stderr)`
  is true when errors go to a terminal and `NO_COLOR` is not set, and
  the loop then reports with the kernel's colours.
- **What it costs.** The binary is about 300 KB larger than tier2's, and
  it has Go's `net` package in it: the line-editing library imports it,
  though nothing here opens a connection. Built with cgo off, as the
  sizes in this guide are, the binary is statically linked all the
  same. Built with cgo on, a binary with `net` in it is linked against
  the C library, unless it is built with the `netgo` tag. Tiers 0 to 3
  reach no `net`, and the tier gate holds them to it; that is why the
  editor is an example of its own, and a module of its own: a CLI with
  no REPL at a terminal links none of it.
- **Where there is no terminal to have** — js/wasm and wasip1/wasm —
  the module has the same functions and `term.New` answers
  `term.ErrNotTerminal`, so the example builds for every platform and
  reads a script there. The editor is for Unix and Windows. Its tests
  drive it through a terminal on Linux; the history file's are run on
  macOS and Windows too, by the daily build; and the editor at a Windows
  console is compiled and linted, and no test of this repository runs
  it.

## Programs you did not write

A CLI runs what its user types, and a script someone sent them. This is
what the examples do about a program its author did not write, and what
they leave to the CLI.

**Bind outside text; never splice it into source.** A CLI that builds a
program by pasting text into it — `"greet \"" + name + "\""` — lets the
text end the string and write code of its own. Give the program the text
as a value instead: a host word that answers it (tier 3's `input`), or a
name bound to it:

```go
err := eng.Bind("name", core.NewString(text)) // the program says: greet name
```

`host.Flags` gives a CLI the flags that do it (`--arg name=text`; see
[Data in, results out](#data-in-results-out)).
Bound this way, text such as `x'] [drop] ['y` is one string, whatever it
holds. For the rare source a CLI has to assemble from text all the same,
`host.Quote(text)` writes the text as a string literal that reads back as
exactly that text.

**Check before running.** With `Check: true` a program the check refuses
does nothing at all, where without it the program runs up to the word
that fails, and has done what its earlier words do.

**Choose a policy at tier 4 and above, and extend a built-in profile.** A
profile that `extends` a built-in one inherits its rules. A profile written
from nothing does not, and a scope a policy leaves out allows everything
(the [`policy`](../praxis/go/policy/doc.go) package's documentation). Test
the refusals the CLI relies on, as the examples' tests test a write (tier 4)
and the network (tier 5).

**Bound the steps.** `host.Limits.Steps` ends a run that takes more than
that many steps, counted across every nested run and every module body it
loads:

```
$ tier2 'while [true] []'
error: [boru/evaluation_limit]: evaluation exceeded the run's step limit of 10000000 — the program ran too long (an infinite loop or unbounded recursion?)
  --> source position unknown
  = if this is a legitimately long computation, raise the run's limit with `--options run:steps:N` (or lang.Options.Run.Steps); otherwise check for a loop or recursion that never terminates
```

The hint names the `boru` command's own flag; a CLI of your own raises the
limit its own way. The kernel takes a few million steps a second, but a
step is one word's call, whatever the word does, so the limit bounds how
long a program goes on, not the work of each word in it.
`host.Limits.Depth` bounds how deep a program's runs may nest, and
`host.Limits.SourceBytes` how long a source may be before it is parsed:
what you hand `Eval`, and a module's file. A module the language brings
is not the program's source, and is not counted.

**Bound the time.** The context passed to `Eval` is the run's: cancel it,
or give it a deadline.
The run looks at the context every 1,024 steps, wherever they are taken,
and ends with a `cancelled` error, for which
`errors.Is(err, context.Canceled)`, or `context.DeadlineExceeded`, holds.
A deadline is one line, and costs a run nothing:

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
```

At tiers 4 and 5, `main` has an interrupt end the run and not the
process, so that the program fails as any other does and `run` returns:

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
defer stop()
exit(run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
```

```
$ tier4 'while [true] []'
^C
error: [boru/cancelled]: the run was cancelled
  --> source position unknown
  = the host ended the run through its context (Engine.RunContext); the program did not fail
```

Tiers 0 to 3 leave the interrupt to the operating system, which ends the
process: watching for the signal costs a process about 0.3 ms of its
start, and a CLI with nothing to put right when it is interrupted has no
use for it.

A word's own Go code between two steps runs to its end first, so a host
word that waits should wait on the run's context as well:

```go
select {
case v := <-results:
	c.Return(v)
	return nil
case <-c.Context().Done():
	return c.Context().Err()
}
```

A read that blocks is not woken. `IO.read-line` and tier 3's `input` wait
for their reader, so a CLI that must end a run while it reads gives it a
reader it can end.

**Memory has no bound of its own.** A CLI that must bound a program's
memory runs it in a process of its own, under the system's limit, where
running past it ends that process alone.

**Escape what reaches a terminal.** `print` writes a string's text as it
is, control characters and all (`print "a\u001bb"` writes the escape
character itself): a program's output is the program's. So does a CLI
that prints a string's own text (`core.AsString`). The examples echo
values with `host.Print` and write errors through `host.Report`, and
neither lets a character through that a terminal acts on. `host.ToJSON` escapes the same characters. A CLI that runs programs it did
not write on someone's terminal can leave `print` out, or pass a writer
that escapes as `Options.Out`.

**Do not run a file the working directory offers.** A CLI that reads a
start-up file must not evaluate one it finds in the working directory
without its user's consent: a directory someone else made can hold one.

**One engine per goroutine.** An engine is not safe for concurrent use,
and two engines share nothing a program can write. A CLI that runs
programs on several goroutines gives each an engine of its own.

## Platforms

Every library builds, with cgo off, for eleven platforms: linux on amd64,
arm64, 386 and arm; darwin and windows on amd64 and arm64; freebsd/amd64;
js/wasm; and wasip1/wasm. Three do not build for all of them:

| module | does not build for | because |
|---|---|---|
| `praxis/sqlite` | wasip1/wasm | modernc.org/libc, the C library translated to Go that the SQLite driver runs on, has no files for it |
| `praxis/sdk` | linux/386, linux/arm | voxgig/struct, which the SDK library voxgig/udk requires, does not compile for a 32-bit platform; the package `model` builds there |
| `lang` | wasip1/wasm, linux/386, linux/arm | it requires both |

So tiers 0 to 4 and `terminal` build for all eleven, and tier 5 for eight.
CI's `tiers` job ([`scripts/tiers.sh`](../scripts/tiers.sh); `make tiers`
locally) links every example for every platform, compiles every package of
every library for each platform it builds for, and runs the tests of tiers
0 to 4 and of `terminal` as linux/386 binaries as well. The script's
`packages` table is where the exceptions are written down.

## Requiring the modules

A CLI requires the modules its tier names, each by its own path and at
its own version:

```bash
go get github.com/boru-lang/boru/host/go@latest
```

The examples here are built the other way, on the tree they sit in, so
that each is an example of `main`: [`go/go.mod`](go/go.mod) requires
each module at `v0.0.0` and replaces it with its directory in the clone.
A release tries them as a CLI of your own is built: it takes those
`replace` lines out, and builds, vets and tests the examples on the
modules as published
([RELEASING.md](../RELEASING.md#what-a-release-is-checked-for)).

## Where next

- [`host`](../host/go/README.md) and its package documentation
  ([`doc.go`](../host/go/doc.go)): the engine's options, the shapes a host
  word's call can take, the static check, data in and results out,
  sessions, and what a host should know.
- [`host/go/repl`](../host/go/repl/doc.go): the loop's options, its
  commands, and what its author should know of long programs and shared
  input.
- [`host/term`](../host/term/go/README.md) and its package documentation
  ([`doc.go`](../host/term/go/doc.go)): the editor's keys, the history
  file, what the module links, and what a host should know of the
  terminal.
- Each module's README — its sets and packages, and what a host should
  know — linked from the [top-level README](../README.md#use-boru-from-go).
- [`lang/go`](../lang/go/README.md), where every set and module is wired
  together (`lang.Sets`, `lang.Grant`, `lang.Modules`): the worked example
  for the parts of tier 4 the examples leave out.
- [design/CLI-BASE-LAYER.0.md](../design/CLI-BASE-LAYER.0.md), the plan
  the tiers come from, and what it does next for hosts.
