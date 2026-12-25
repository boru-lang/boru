// Command tier5 is a CLI on boru's tier 5, the whole language: one call,
// lang.New, builds it with every word and every module boru has — the
// network, processes and services among them — and the CLI chooses the
// policy a program runs under. The policy here is tier 4's: a program reads
// files and lists directories, and is refused a write, the network and
// spawning a process.
// examples/README.md, "Building a CLI on boru", walks through it.
//
//	tier5 'import "boru:rand"  def r (Rand.with-seed 42)  r.int 0 100'
//	tier5 'import "boru:net"  Net.fetch "https://example.com"'   # refused
//
// It runs its arguments, joined with spaces, as one program, and prints
// each value the program leaves, one to a line.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	lang "github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
)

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
	exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run runs args as one program, which reads stdin and writes to stdout and
// stderr, and answers the process's exit status: 0 when the program ran, 1
// when it failed, 2 when there was none.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tier5 program...")
		return 2
	}
	b, err := language(stdin, stdout, stderr)
	if err == nil {
		err = eval(b, strings.Join(args, " "), stdout)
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

// language builds the language a program runs on. lang.New installs every
// word and offers every module, under the policy given it, and the run
// bounded; it gives a program the process's file access and streams, and
// the environment only when given one, as here (Env), which the policy
// then filters. The host adds its own words, and the streams it was given.
func language(stdin io.Reader, stdout, stderr io.Writer) (*lang.Boru, error) {
	p, err := policy.LoadInline(profile)
	var b *lang.Boru
	if err == nil {
		b, err = lang.New(lang.Options{
			Policy: p,
			Env:    capabilities.OSEnvOps{},
			Run:    lang.RunOptions{Steps: maxSteps},
		})
	}
	if err != nil {
		return nil, err
	}
	b.Register("greet", greet)
	b.SetOutput(stdout)
	// The Boru sets only the output; the other streams are set on its
	// registry. IO.read and IO.read-line share one reader over the input.
	r := b.NativeRegistry()
	r.Input, r.ErrOutput = stdin, stderr
	return b, r.Err()
}

// eval runs src on b, and prints each value the run leaves as the REPL
// does: a string quoted, and every character a terminal would act on
// escaped.
func eval(b *lang.Boru, src string, stdout io.Writer) error {
	out, err := b.RunInterpValues(src)
	if err != nil {
		return err
	}
	for _, v := range out {
		fmt.Fprintln(stdout, v.String())
	}
	return nil
}

// greet is a word of the host's: `greet "world"` is 'hello, world'. Its
// signature takes one String, and core.BarrierAllForward lets the
// argument be written after the word, as boru's own words take theirs.
var greet = lang.Signature{
	Args:       []*lang.Type{lang.TString},
	Returns:    []*lang.Type{lang.TString},
	BarrierPos: core.BarrierAllForward,
	Impl: core.Go(func(args []lang.Value, _ map[string]lang.Value, _ []lang.Value, _ *core.Registry) ([]lang.Value, error) {
		name, err := core.AsString(args[0])
		return []lang.Value{core.NewString("hello, " + name)}, err
	}),
}
