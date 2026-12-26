// Command tier5 is a CLI on boru's tier 5, the whole language: tier 4
// with every word and every module boru has — the network, processes and
// services among them. lang offers the language to an engine in three
// pieces: its sets (lang.Sets), what a program reaches outside the run
// under a policy (lang.Grant), and its modules (lang.Modules). The policy
// here is tier 4's: a program reads files and lists directories, and is
// refused a write, the network and spawning a process.
// examples/README.md, "Building a CLI on boru", walks through it.
//
//	tier5 'import "boru:rand"  def r (Rand.with-seed 42)  r.int 0 100'
//	tier5 'import "boru:net"  Net.fetch "https://example.com"'   # refused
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
	"strings"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	lang "github.com/boru-lang/boru/lang/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// sets are the words the host offers a program: the whole language's, and
// with them the loader of the modules a program imports from files.
var sets = lang.Sets()

// profile is the policy a program runs under: the built-in read-only
// profile — files read, never written; no network and no processes; of the
// environment, only LANG, TZ and BORU_* — with every module importable.
var profile = `{
	version: 1
	name:    "tier5"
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
		fmt.Fprintln(stderr, "usage: tier5 program...")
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

// engine builds the engine a program runs on: the whole language
// installed, every module boru has offered as the policy allows
// (lang.Modules), the streams the program's, the run bounded, each program
// checked before it runs, and the host's own words declared. What a
// program may reach outside the run is what the grants give it under the
// policy profile names: lang.Grant gives the files, the data formats, the
// reader over the program's input and a table store, and environment adds
// the environment. The policy is loaded once, and every registry the
// engine builds — the program's, the check's, a module body's — is under
// it, and has the host's words.
func engine(stdin io.Reader, stdout, stderr io.Writer) (*host.Engine, error) {
	p, err := policy.LoadInline(profile)
	if err != nil {
		return nil, err
	}
	eng, err := host.New(host.Options{
		Install: sets,
		Grant:   []host.Set{lang.Grant(p), environment},
		Modules: lang.Modules,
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

// environment is the set that gives a program the process's environment.
// lang.Grant leaves it out, so a host that grants nothing more gives a
// program none; granted after lang.Grant, it is under the policy, which
// filters it.
func environment(r *host.Registry) error {
	praxis.SetHostEnvOps(r, capabilities.OSEnvOps{})
	return nil
}

// greet is a word of the host's: `greet "world"` is 'hello, world'. It
// takes one String and gives one back, and its argument is written after
// the word, as boru's own words take theirs.
func greet(c *host.Call) error {
	name, err := core.AsString(c.Arg(0))
	c.Return(core.NewString("hello, " + name))
	return err
}
