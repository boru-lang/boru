// Command tier4 is a CLI on boru's tier 4, system: tier 3 with what
// reaches outside the run — print, and boru:io's files, directories,
// streams and environment — under a policy the CLI chooses. The policy
// (profile) lets a program read files and list directories, and refuses a
// write. praxis has the rest of tier 4 — the clock, processes, the
// network, logging — for a host to offer the same way.
// examples/README.md, "Building a CLI on boru", walks through it.
//
//	tier4 'import "boru:io"  IO.list (make Pathon ".")'
//	tier4 'import "boru:io"  IO.write (make Pathon "x.txt") "hi"'   # refused
//
// It runs its arguments, joined with spaces, as one program, and prints
// each value the program leaves, one to a line.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/loader"
	iomod "github.com/boru-lang/boru/praxis/go/modules/io"
	"github.com/boru-lang/boru/praxis/go/output"
	"github.com/boru-lang/boru/praxis/go/policy"
	format "github.com/boru-lang/boru/pure/format/go"
	"github.com/boru-lang/boru/pure/format/go/grammar"
	fmtmods "github.com/boru-lang/boru/pure/format/go/modules"
	"github.com/boru-lang/boru/pure/format/go/normalize"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
	querymods "github.com/boru-lang/boru/pure/query/go/modules"
)

// sets are the words the host offers a program, installed in this order,
// and after them the loader of the modules a program imports from files.
var sets = []host.Set{basic.Register, pure.Register, pure.InstallMacro, content.Install, output.InstallPrint, loads}

// modules are the native modules a program may import: the pure ones, with
// string-util given the Unicode normaliser (the later of two modules with
// one name is the one offered), the data formats and queries, and boru:io.
var modules = slices.Concat(puremods.All(),
	[]pure.NativeModule{puremods.StringUtilWith(normalize.Unicode), grammar.Parse(), iomod.Module()},
	fmtmods.All(), querymods.All())

// profile is the policy a program runs under: the built-in read-only
// profile — files read, never written; no network and no processes; of
// the environment, only LANG, TZ and BORU_* — with every module the CLI
// offers importable.
var profile = `{
	version: 1
	name:    "tier4"
	extends: "read-only"
	scopes:  { modules: { words: { rules: [{ allow: ["import"] }] } } }
}`

// maxSteps bounds a run: past it, the program ends with an
// evaluation_limit error. A step is not a fixed time; the kernel takes a
// few million a second.
var maxSteps = 10_000_000

// exit is os.Exit, which the tests replace to watch main's status.
var exit = os.Exit

func main() {
	// An interrupt (Ctrl-C) ends the run and not the process: the program
	// fails as cancelled, and run returns as it does for any failure.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	exit(run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run runs args as one program, which reads stdin and writes to stdout and
// stderr, and answers the process's exit status: 0 when the program ran, 1
// when it failed, 2 when there was none. The run ends with ctx.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tier4 program...")
		return 2
	}
	eng, err := engine(stdin, stdout, stderr)
	var out []core.Value
	if err == nil {
		out, err = eng.Eval(ctx, strings.Join(args, " "))
	}
	// Each value is printed on a line of its own, as the language writes
	// it: a string quoted, and every character a terminal would act on
	// escaped.
	if err == nil {
		err = host.Print(stdout, out...)
	}
	// Report writes the error's whole report — its code, its position and
	// the line it points at — escaped the same way, and answers the status.
	return host.Report(stderr, err)
}

// engine builds the engine a program runs on: the sets installed, the
// modules offered as the policy allows (praxis.PolicyResolver), the
// streams the program's, the run bounded, each program checked before it
// runs, and the host's own words declared. What a program may reach
// outside the run is what grant gives it, under the policy profile names.
// The policy is loaded once, and every registry the engine builds is
// under it.
func engine(stdin io.Reader, stdout, stderr io.Writer) (*host.Engine, error) {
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
	if err != nil {
		return nil, err
	}
	return eng, eng.Command("greet", host.Args(core.TString).Returns(core.TString), greet)
}

// loads installs the loader of the modules a file holds. A program may
// define modules of its own (`import module [...]`) and import a file's;
// the loader runs a module's body on a registry the engine builds as it
// built the program's, and gives it the importer's policy, file access,
// formats and streams, and the slots inherited names.
func loads(r *host.Registry) error {
	loader.Install(r, loader.Host{NewRegistry: host.BodyBuilder(r), Inherited: inherited})
	return nil
}

// grant is the set that gives a registry what a program may reach outside
// the run, under the policy p: the files, the environment and the data
// formats, and one buffered reader over the program's input that IO.read
// and IO.read-line share. The engine has set the registry's streams.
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

// inherited names the slots a module's body takes from its importer: the
// one reader over the standard input, and the environment.
func inherited() []string { return []string{iomod.CapStdinLines, praxis.CapEnv} }

// greet is a word of the host's: `greet "world"` is 'hello, world'. It
// takes one String and gives one back, and its argument is written after
// the word, as boru's own words take theirs.
func greet(c *host.Call) error {
	name, err := core.AsString(c.Arg(0))
	c.Return(core.NewString("hello, " + name))
	return err
}
