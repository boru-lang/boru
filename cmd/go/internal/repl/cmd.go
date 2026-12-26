// cmd.go is the command.Command wrapper for the repl subcommand, over
// Start in repl.go.

package repl

import (
	"flag"
	"fmt"
	"io"

	"github.com/boru-lang/boru/cmd/go/internal/command"
	"github.com/boru-lang/boru/cmd/go/internal/pathutil"
	"github.com/boru-lang/boru/cmd/go/internal/permsflags"
)

type cmd struct{}

// New returns the repl subcommand.
func New() command.Command { return &cmd{} }

func (*cmd) Name() string     { return "repl" }
func (*cmd) Synopsis() string { return "start the interactive read-eval-print loop" }

// Run handles `boru repl [-r <registry>] [--perms <policy> …]`. With no
// flags it starts a REPL on stdio; -r names the directory the SDK words
// find their models under; and the permission flags, or the policy the
// environment names (BORU_POLICY, BORU_POLICY_FILE), give the policy the
// session's lines run under, as they do for a script `boru` runs.
func (*cmd) Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("repl", flag.ContinueOnError)
	fs.SetOutput(stderr)
	registryPath := fs.String("r", "", "registry path passed to the UniversalManager")
	var pf permsflags.Flags
	permsflags.Register(fs, &pf)
	if err := fs.Parse(args); err != nil {
		return 1
	}
	pol, err := pf.Resolve()
	if err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}

	// Print a small banner so explicit `boru repl` matches the
	// no-arg invocation, which prints the version line.
	fmt.Fprintf(stdout, "boru repl\n")
	Start(stdin, stdout, Options{RegistryPath: pathutil.Expand(*registryPath), Policy: pol, Err: stderr})
	return 0
}
