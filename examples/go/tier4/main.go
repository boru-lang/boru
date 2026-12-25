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
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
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

// sets are what the host offers a program, installed in this order.
var sets = []func(*core.Registry) error{basic.Register, pure.Register, pure.InstallMacro, content.Install, output.InstallPrint, hostWords}

// modules are the native modules a program may import: the pure ones, with
// string-util given the Unicode normaliser (the later of two modules with
// one name is the one offered), the data formats and queries, and boru:io.
var modules = slices.Concat(puremods.All(),
	[]pure.NativeModule{puremods.StringUtilWith(normalize.Unicode), grammar.Parse(), iomod.Module()},
	fmtmods.All(), querymods.All())

// profile is the policy a program runs under (grant): the built-in
// read-only profile — files read, never written; no network and no
// processes; of the environment, only LANG, TZ and BORU_* — with every
// module the CLI offers importable.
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
	exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run runs args as one program, which reads stdin and writes to stdout and
// stderr, and answers the process's exit status: 0 when the program ran, 1
// when it failed, 2 when there was none.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tier4 program...")
		return 2
	}
	r, err := registry()
	if err == nil {
		err = grant(r, stdin, stdout, stderr)
	}
	if err == nil {
		err = eval(r, strings.Join(args, " "), stdout)
	}
	if err != nil {
		// A boru error's text is its whole report: the code, the
		// position and the source it points at. DiagText escapes what a
		// terminal would act on in any error's text.
		fmt.Fprintln(stderr, "error:", core.DiagText(err.Error()))
		return 1
	}
	return 0
}

// registry builds the registry a program, or a module's body, runs on: a
// new one, which has no words, with the sets installed, the run bounded,
// and the registry made ready to run. It reaches nothing outside the run
// until grant gives it what it may.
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
	// A program imports what modules offers and the policy allows
	// (praxis.PolicyResolver), and may define modules of its own (`import
	// module [...]`) and import a file's; the loader runs a module's body on
	// a registry built as this one is, and gives it the importer's policy,
	// file access, formats and streams, and the slots inherited names.
	r.Modules.Resolver = praxis.PolicyResolver(pure.NativeResolver(modules...))
	loader.Install(r, loader.Host{NewRegistry: registry, Inherited: inherited})
	r.SetRunStepLimit(maxSteps)
	r.MarkReady()
	r.InitRootContext()
	return r, r.Err()
}

// grant gives r what a program may reach outside the run, under the
// policy profile names: the files, the environment and the data formats,
// and the streams, with one buffered reader over stdin that IO.read and
// IO.read-line share.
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

// inherited names the slots a module's body takes from its importer: the
// one reader over the standard input, and the environment.
func inherited() []string { return []string{iomod.CapStdinLines, praxis.CapEnv} }

// eval parses src, runs it on r, and prints each value the run leaves as
// the REPL does: a string quoted, and every character a terminal would act
// on escaped.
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

// hostWords installs the host's own words.
func hostWords(r *core.Registry) error {
	r.RegisterNativeFunc(greet)
	return r.Err()
}

// greet is a word of the host's: `greet "world"` is 'hello, world'. Its
// signature takes one String, and core.BarrierAllForward lets the
// argument be written after the word, as boru's own words take theirs.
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
