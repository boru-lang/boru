// puritygate: the purity gate (design/CLI-BASE-LAYER.0.md §3.3, ADR-017).
//
// A word in a module under pure/ computes from its arguments and the
// engine's state only: it touches no file, environment variable, clock,
// source of randomness, socket, process, terminal or stream, and writes no
// state shared across the Go process. The gate holds every module under
// pure/ to that, in four parts. This tool runs the first three:
//
//  1. Requirements (requirements.go). The module's go.mod requires the
//     kernel modules (core, parser, check), pure modules, and no
//     third-party module the kernel does not already require — besides,
//     for a family, the modules families.tsv names for it.
//  2. Imports (imports.go). Each non-test Go file imports only the
//     kernel's packages, pure packages, its family's packages and the
//     standard-library packages that cannot act (allowedStd); and the
//     module's packages, read for this machine and three other platforms
//     with cgo on, link none of the network, process, signal, database,
//     TLS and plugin packages, and no cgo.
//  3. Calls (calls.go). An analyser, run as go vet's -vettool in the
//     manner of tools/vetcopies, refuses in non-test files the registry's
//     streams and capabilities, the process's own streams, and writes to
//     package-level variables after initialisation, but for a cache that
//     cannot change a result, marked `//puritygate:cache <why>`.
//
// The fourth part is the binaries: test/go/tiergate builds the tier-2
// program (the kernel, the parser, basic and pure) with cgo on and holds it
// static. `make purity-gate` runs this tool's tests, this tool, and that
// test, in that order.
//
// Usage, from this directory:
//
//	go run . [-root ../..]
//
// go vet runs the same binary as its vet tool: that is how part 3 runs.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/tools/go/analysis/unitchecker"
)

func main() {
	if vetToolMode(os.Args[1:]) {
		unitchecker.Main(Calls) // go vet's protocol; it does not return
	}
	os.Exit(gate(os.Args[1:], os.Stdout, os.Stderr))
}

// vetToolMode reports whether go vet is running this binary as its vet
// tool: go vet asks the tool for its version (-V=full) and its flags
// (-flags), then hands it the .cfg file of each package to analyse.
func vetToolMode(args []string) bool {
	for _, a := range args {
		if a == "-V=full" || a == "-flags" || strings.HasSuffix(a, ".cfg") {
			return true
		}
	}
	return false
}

// gate runs parts 1 to 3 over every module under the repository's pure/
// directory and reports what it finds. It returns the process's exit
// status: 0 when every module passes, 1 when one does not, 2 when the gate
// could not run.
func gate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("puritygate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", "../..", "the repository's root directory")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "puritygate: unexpected argument %q; usage: puritygate [-root dir]\n", flags.Arg(0))
		return 2
	}
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintf(stderr, "puritygate: %v\n", err)
		return 2
	}
	problems, err := checkRepository(*root, self, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "puritygate: %v\n", err)
		return 2
	}
	if len(problems) > 0 {
		fmt.Fprintf(stderr, "puritygate: %d problem(s) — a pure module computes and changes nothing (design/CLI-BASE-LAYER.0.md §3.3):\n", len(problems))
		for _, p := range problems {
			fmt.Fprintf(stderr, "  %s\n", p)
		}
		return 1
	}
	return 0
}

// checkRepository runs parts 1 to 3 over every module under root's pure/
// directory, the calls through the vet tool at vettool, and returns each
// problem it finds. It reports each module's verdict to log as it goes.
func checkRepository(root, vettool string, log io.Writer) ([]string, error) {
	mods, err := pureModules(root)
	if err != nil {
		return nil, err
	}
	if len(mods) == 0 {
		return nil, fmt.Errorf("no module under %s/pure: the gate would pass by reading nothing", root)
	}
	kernel, err := kernelRequirements(root)
	if err != nil {
		return nil, err
	}
	families, err := readFamilies(root, mods)
	if err != nil {
		return nil, err
	}
	var all []string
	for _, dir := range mods {
		var problems []string
		for _, part := range []struct {
			name  string
			check func() ([]string, error)
		}{
			{"requirements", func() ([]string, error) { return checkRequirements(root, dir, kernel, families[dir]) }},
			{"imports", func() ([]string, error) { return checkImports(root, dir, families[dir]) }},
			{"closure", func() ([]string, error) { return checkClosure(root, dir) }},
			{"calls", func() ([]string, error) { return checkCalls(root, dir, vettool) }},
		} {
			found, err := part.check()
			if err != nil {
				return nil, fmt.Errorf("%s, %s: %w", dir, part.name, err)
			}
			problems = append(problems, found...)
		}
		verdict := "pure"
		if len(problems) > 0 {
			verdict = fmt.Sprintf("%d problem(s)", len(problems))
		}
		fmt.Fprintf(log, "puritygate: %s: %s (requirements, imports, closure on %d platforms, calls)\n", dir, verdict, len(platforms))
		all = append(all, problems...)
	}
	return all, nil
}
