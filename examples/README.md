# Building a CLI on boru

boru is a set of Go libraries, and a command-line tool built on them takes
as much of the language as it needs: from a few commands of its own up to
the whole language, with files, processes and the network. The libraries
are cut into six tiers, and [`go/`](go/) holds a small CLI on each, `tier0`
to `tier5`. Each is one `main.go` of 118 to 190 lines with its tests
(`main_test.go`, at 100% coverage), and each differs from the tier below it
only by what its tier adds. This guide walks through them.

Each example runs its arguments, joined with spaces, as one program, and
prints each value the program leaves, one to a line. A failed program
prints its error to the standard error and exits 1; no program at all
prints a usage line and exits 2.

```sh
cd examples/go
go run ./tier0 'greet "world"'          # 'hello, world'
go install ./...                        # tier0 … tier5, in $(go env GOPATH)/bin
```

The transcripts below are the examples installed that way and run.

## First: tiers 0 to 3 have no `print`

A registry a host builds is quiet: its output and error streams discard
what they are given, and it has no input, until the host sets them
(`r.Output`, `r.ErrOutput`, `r.Input`). And no set of tiers 0 to 3 has a
`print` word. `print` writes to a stream, so it is not pure
([ADR-017](../ADR.md#adr-017)); it is a set of its own in `praxis`. A
program on these tiers answers with the values it leaves, and the CLI
prints them as it chooses:

```
$ tier2 'print 1'
error: [boru/undefined_word]: undefined word: print
  --> 1:1
  1 | print 1
      ^^^^^ undefined word: print
```

A CLI that wants its programs to print installs that one set and gives the
registry a stream:

```go
import "github.com/boru-lang/boru/praxis/go/output"

var sets = []func(*core.Registry) error{basic.Register, pure.Register, pure.InstallMacro, output.InstallPrint, hostWords}

// … and once the registry is built:
r.Output = os.Stdout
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
| 0 commands | literals, lists, maps, groups, and the host's own words | `core`, `parser` | [`tier0`](go/tier0/main.go) | core, parser |
| 1 scripting | definitions, functions, generics, `if` `case` `for` `while` `do`, the stack words | `basic` | [`tier1`](go/tier1/main.go) | + basic |
| 2 computation | arithmetic, comparison, logic, strings, lists, maps, access, types and conversion, sorting, the macro words, and the pure modules | `pure` | [`tier2`](go/tier2/main.go) | + pure, check |
| 3 data | the formats and the query languages | `pure/format`, `pure/query` | [`tier3`](go/tier3/main.go) | + pure/format, pure/query |
| 4 system | output, files, the environment, the clock, processes, the network, logging; SQLite; the API words — under a policy | `praxis`, `praxis/sqlite`, `praxis/sdk` | [`tier4`](go/tier4/main.go), with `print` and `boru:io` | + praxis |
| 5 everything | the whole language | `lang` | [`tier5`](go/tier5/main.go) | + lang, praxis/sqlite, praxis/sdk |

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
package or cgo, or is not statically linked.

The binaries, built with `CGO_ENABLED=0 go build -trimpath -ldflags='-s -w'`
by Go 1.27.5 for linux/amd64, come to about 6.1 MB (tier 0), 6.7 MB (1),
9.5 MB (2), 14.2 MB (3), 17.4 MB (4) and 29.0 MB (5).

## Tier 0: commands

[`tier0/main.go`](go/tier0/main.go) is the whole skeleton. A registry is
built, given its sets, bounded and made ready:

```go
func registry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	for _, install := range sets {
		if err == nil {
			err = install(r)
		}
	}
	if err != nil {
		return nil, err
	}
	r.SetRunStepLimit(maxSteps)
	r.MarkReady()
	r.InitRootContext()
	return r, r.Err()
}
```

`core.NewRegistry` makes a registry with no words. `MarkReady` runs the
steps that finish what the sets installed, and `InitRootContext` gives the
registry its root context. A registration that fails is kept, and `r.Err`
reports it.

A program is parsed and run on it, and each value it leaves is printed:

```go
func eval(r *core.Registry, src string, stdout io.Writer) error {
	program, err := parser.Parse(src)
	if err != nil {
		return err
	}
	e := core.NewTop(r)
	e.SetSource(src) // so an error's report quotes the line it points at
	out, err := e.Run(program)
	if err != nil {
		return err
	}
	for _, v := range out {
		fmt.Fprintln(stdout, v.String())
	}
	return nil
}
```

`v.String()` writes a value as the REPL echoes it: a string quoted, and
every character a terminal would act on escaped. At tier 0 a program is
literals, lists, maps and groups, and the host's own words:

```
$ tier0 'greet "world"'
'hello, world'
$ tier0 '[1 "two" {three: 3}]'
[1 'two' {three:3}]
```

A boru error's text is its whole report: its code, its position and the
line it points at.

```
$ tier0 'greet 42'
error: [boru/signature_error]: cannot call `greet` — no signature matches the arguments
  --> 1:1
  1 | greet 42
      ^^^^^ cannot call `greet` — no signature matches the arguments
  = note: the argument was 42 (an Integer)
  = note: candidate `greet (String)` — argument 1: expected String, got 42 (an Integer)
  = help: forward args for greet may have run into the next word; …
```

(The help line is cut here.) The examples write an error as
`core.DiagText(err.Error())`. `DiagText` escapes every character a
terminal would act on and keeps newlines and tabs, so an error that quotes
a program's text, or the plain Go error of a host word, prints safely.

### Host words

A host word is a `core.NativeFunc`: a name and one or more signatures, each
with the types it takes and answers and the Go function that runs it.

```go
var greet = core.NativeFunc{
	Name: "greet",
	Signatures: []core.Signature{{
		Args:       []*core.Type{core.TString},
		Returns:    []*core.Type{core.TString},
		BarrierPos: core.BarrierAllForward,
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			name, err := core.AsString(args[0])
			return []core.Value{core.NewString("hello, " + name)}, err
		}),
	}},
}
```

`r.RegisterNativeFunc(greet)` installs it; tier 5 uses `b.Register`. A
word with several signatures is called by the one its arguments match, and
`greet 42` matched none.

A call binds its arguments in signature order. It fills positions from the
tokens written after the word, in written order, up to the signature's
barrier, then fills every remaining position from the value stack, top of
the stack first. `core.BarrierAllForward` puts the barrier after the last
argument, so each argument may be written after the word, and one that is
not comes from the stack:

```
$ tier0 'greet "world"'
'hello, world'
$ tier0 '"world" greet'
'hello, world'
```

With two arguments, the rule decides which one is `args[0]`. A word `pair`
with two String arguments, which reports what it was given, sees:

| program | `args[0]` | `args[1]` |
|---|---|---|
| `pair "a" "b"` | `a` | `b` |
| `"a" "b" pair` | `b` | `a` |
| `"a" pair "b"` | `b` | `a` |

boru's style writes a word in forward form, `f a b`
([STYLE-GUIDE.md](../STYLE-GUIDE.md) §S2), so a host word's arguments are
ordered for that form: `args` in written order. The two-argument operators
are written infix instead — `10 sub 3` — which is why `sub` computes
`args[1] - args[0]`. A barrier of 0 takes every argument from the stack.

## Tier 1: scripting

[`tier1`](go/tier1/main.go) adds one set, the base language:

```go
var sets = []func(*core.Registry) error{basic.Register, hostWords}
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
```

## Tier 2: computation

[`tier2`](go/tier2/main.go) adds the pure words and the macro words, and
lets a program import modules:

```go
var sets = []func(*core.Registry) error{basic.Register, pure.Register, pure.InstallMacro, hostWords}

var modules = puremods.All()

// in registry():
r.Modules.Resolver = pure.NativeResolver(modules...)
r.Modules.NewBody = func(*core.Registry) (*core.Registry, error) { return registry() }
```

- `Resolver` answers `import "boru:…"` from the modules the host offers:
  here the pure ones, `boru:array-util`, `boru:bin-util`, `boru:fmt`,
  `boru:fn-util`, `boru:logic-util`, `boru:math-util`, `boru:matrix-util`,
  `boru:report`, `boru:scry`, `boru:string-util` and `boru:type-util`. A
  module the host does not offer is not there:
  `import "boru:io"` is `import: unknown native module: boru:io`.
- `NewBody` builds the registry on which the body of a module the program
  defines runs (`import module [export "M" {x: 1}]  M.x add 1` is `2`).
  Built by the same function, the body has the program's words.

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

The host word `input` answers the registry's input, read to its end:

```go
var input = core.NativeFunc{
	Name: "input",
	Signatures: []core.Signature{{
		Returns:    []*core.Type{core.TString},
		BarrierPos: core.BarrierAllForward,
		Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
			text, err := io.ReadAll(r.Input)
			return []core.Value{core.NewString(string(text))}, err
		}),
	}},
}
```

The CLI sets `r.Input` to its standard input, and `NewBody` passes
`parent.Input` on, so a module's body reads the importer's:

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
var sets = []func(*core.Registry) error{basic.Register, pure.Register, pure.InstallMacro, content.Install, output.InstallPrint, hostWords}
```

`content.Install` is basic's predefined types: the time family, e-mail
addresses and URLs. They import Go's `net` packages to check what they
hold (they open no connection), which is why the static tiers leave them
out.

The registry offers modules through the policy, and loads module bodies:

```go
r.Modules.Resolver = praxis.PolicyResolver(pure.NativeResolver(modules...))
loader.Install(r, loader.Host{NewRegistry: registry, Inherited: inherited})
```

- `praxis.PolicyResolver` offers a module only as the policy allows.
- `loader.Install` sets `NewBody` and the loader of the modules a file
  holds. A module's body runs on a registry `registry` builds, with the
  importer's policy, file access, formats and streams, and the slots
  `Inherited` names — here the one reader over the standard input, and the
  environment.

`grant` gives a registry what a program may reach:

```go
func grant(r *core.Registry, stdin io.Reader, stdout, stderr io.Writer) error {
	p, err := policy.LoadInline(profile)
	if err != nil {
		return err
	}
	praxis.SetHostPolicy(r, p) // first: what is installed after it is wrapped in it
	praxis.SetHostFileOps(r, capabilities.NewDefault())
	praxis.SetHostEnvOps(r, capabilities.OSEnvOps{})
	iomod.SetHostFormats(r, format.DefaultFormats())
	iomod.SetHostExtensions(r, format.DefaultExtensions())
	r.Input, r.Output, r.ErrOutput = stdin, stdout, stderr
	iomod.InstallStdinLines(r)
	return nil
}
```

The file operations are the operating system's file system, and the
environment is the process's, both under the policy; the formats are the
ones `IO.read` decodes a file by; `InstallStdinLines` makes the one
buffered reader over the standard input that `IO.read` and `IO.read-line`
share. The policy is a profile of the CLI's own:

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

## Tier 5: everything

[`tier5`](go/tier5/main.go) is one call:

```go
b, err = lang.New(lang.Options{
	Policy: p,
	Env:    capabilities.OSEnvOps{},
	Run:    lang.RunOptions{Steps: maxSteps},
})
// …
b.Register("greet", greet)
b.SetOutput(stdout)
r := b.NativeRegistry()
r.Input, r.ErrOutput = stdin, stderr
```

`lang.New` installs every word and offers every module, under the policy
it is given, with the run bounded as `Run` says. It gives a program the
process's file access and streams, and the environment only when it is
given one (`Env`), which the policy then filters. With no policy, a
program's file, network and database words run with the access the process
has. `SetOutput` is the one stream a `lang.Boru` sets itself; the others
are set on its registry. The profile is tier 4's:

```
$ tier5 'import "boru:rand"  def r (Rand.with-seed 42)  r.int 0 100'
75
$ tier5 'import "boru:net"  Net.fetch "https://example.com"'
error: [boru/capability_not_installed]: capability "network" is not installed (policy "tier5": network.install=false)
  --> 1:20
  1 | import "boru:net"  Net.fetch "https://example.com"
                         ^^^ capability "network" is not installed (policy "tier5": network.install=false)
```

`b.Run(src)` and `b.RunContext(ctx, src)` answer Go values: an `int64`, a
`string` as its raw text, and the printed text of any other value.
`b.RunInterpValues(src)` answers the values themselves, which the example
prints with `v.String()`, but takes no context. A CLI that wants both runs
on the registry as tier 0 does:

```go
r := b.NativeRegistry()
program, err := parser.Parse(src)
if err != nil {
	return err
}
r.Source = src
e := core.NewTop(r)
e.SetSource(src)
out, err := e.RunContext(ctx, program)
```

## Programs you did not write

A CLI runs what its user types, and a script someone sent them. This is
what the examples do about a program its author did not write, and what
they leave to the CLI.

**Bind outside text; never splice it into source.** A CLI that builds a
program by pasting text into it — `"greet \"" + name + "\""` — lets the
text end the string and write code of its own. Give the program the text
as a value instead: a host word that answers it (tier 3's `input`), or a
name bound to it once the registry is ready:

```go
r.MarkReady()
r.InitRootContext()
core.InstallDef(r, "name", core.NewString(text)) // the program says: greet name
```

At tier 5, `b.DefineValue("name", core.NewString(text))` does the same.
Bound this way, text such as `x'] [drop] ['y` is one string, whatever it
holds.

**Choose a policy at tier 4 and above, and extend a built-in profile.** A
profile that `extends` a built-in one inherits its rules. A profile written
from nothing does not, and a scope a policy leaves out allows everything
(the [`policy`](../praxis/go/policy/doc.go) package's documentation). Test
the refusals the CLI relies on, as the examples' tests test a write (tier 4)
and the network (tier 5).

**Bound the steps.** `r.SetRunStepLimit(n)` — at tier 5,
`lang.Options.Run.Steps` — ends a run that takes more than `n` steps:

```
$ tier2 'while [true] []'
error: [boru/evaluation_limit]: evaluation exceeded the run's step limit of 10000000 — the program ran too long (an infinite loop or unbounded recursion?)
  --> source position unknown
  = if this is a legitimately long computation, raise the run's limit with `--options run:steps:N` (or lang.Options.Run.Steps); otherwise check for a loop or recursion that never terminates
```

The hint names the `boru` command's own flag; a CLI of your own raises the
limit its own way. The kernel takes a few million steps a second, but a
step is one word's call, whatever the word does, so the limit bounds how
long a program goes on, not the work of each word in it. Nesting has
bounds of its own, with defaults: `SetRunDepthLimit` (the runs in progress
at once) and `SetEvalStackLimit` (the nested evaluations' estimated
stack).

**Bound the time.** Run under a context — `e.RunContext(ctx, program)`,
or `b.RunContext(ctx, src)` — and cancel it, or give it a deadline. The run
looks at the context every 1,024 steps, wherever they are taken, and ends
with a `cancelled` error, for which `errors.Is(err, context.Canceled)`, or
`context.DeadlineExceeded`, holds. A word's own Go code between two steps
runs to its end first, so a host word that waits should wait on the run's
context as well:

```go
select {
case v := <-results:
	return []core.Value{v}, nil
case <-r.RunContext().Done():
	return nil, r.RunContext().Err()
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
that prints the strings `b.Run` answers. The examples echo values with
`v.String()` and write errors through `core.DiagText`, and neither lets a
character through that a terminal acts on. A CLI that runs programs it did
not write on someone's terminal can leave `print` out, or give `r.Output` a
writer that escapes.

**Do not run a file the working directory offers.** A CLI that reads a
start-up file must not evaluate one it finds in the working directory
without its user's consent: a directory someone else made can hold one.

## Platforms

Every library builds, with cgo off, for eleven platforms: linux on amd64,
arm64, 386 and arm; darwin and windows on amd64 and arm64; freebsd/amd64;
js/wasm; and wasip1/wasm. Three do not build for all of them:

| module | does not build for | because |
|---|---|---|
| `praxis/sqlite` | wasip1/wasm | modernc.org/libc, the C library translated to Go that the SQLite driver runs on, has no files for it |
| `praxis/sdk` | linux/386, linux/arm | voxgig/struct, which the SDK library voxgig/udk requires, does not compile for a 32-bit platform; the package `model` builds there |
| `lang` | wasip1/wasm, linux/386, linux/arm | it requires both |

So tiers 0 to 4 build for all eleven, and tier 5 for eight. CI's `tiers`
job ([`scripts/tiers.sh`](../scripts/tiers.sh); `make tiers` locally) links
every example for every platform, compiles every package of every library
for each platform it builds for, and runs the tests of tiers 0 to 4 as
linux/386 binaries as well. The script's `packages` table is where the
exceptions are written down.

## Before the first release

Until the first release is tagged, the modules require one another at
`v0.0.0` through `replace` directives, so a CLI uses them from a clone of
this repository: with a `go.work` file beside its module, or with
`replace` directives of its own. [`go/go.mod`](go/go.mod) is the pattern:
it requires each module at `v0.0.0`, and replaces each with its directory
in the clone.

## Where next

- Each module's README — its sets and packages, and what a host should
  know — linked from the [top-level README](../README.md#use-boru-from-go).
- [`lang/go`](../lang/go/README.md), where every set and module is wired
  together: the worked example for the parts of tier 4 the examples leave
  out.
- [design/CLI-BASE-LAYER.0.md](../design/CLI-BASE-LAYER.0.md), the plan
  the tiers come from, and what it does next for hosts.
