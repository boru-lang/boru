package describe_test

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/describe"
	pure "github.com/boru-lang/boru/pure/go"
)

// newRegistry is a registry with the computation words and help and
// describe.
func newRegistry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	for _, install := range []func(*core.Registry) error{pure.Register, describe.Install} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	r.SetParseFunc(parser.Parse)
	r.InitRootContext()
	r.MarkReady()
	return r, r.Err()
}

// A host that wants its scripts to read the language's documentation
// installs help and describe beside the words it offers. describe writes
// what it knows of a name to the registry's output: here, the category
// that lists the comparison words, whose first line is its title.
func ExampleInstall() {
	r, err := newRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	var out strings.Builder
	r.Output = &out
	program, err := parser.Parse(`describe compare`)
	if err != nil {
		fmt.Println(err)
		return
	}
	if _, err := core.NewTop(r).Run(program); err != nil {
		fmt.Println(err)
		return
	}
	title, _, _ := strings.Cut(out.String(), "\n")
	fmt.Println(title)
	// Output: compare — Comparison and ordering.
}

// A host's own documentation command (a REPL's /describe, an editor's
// hover) calls Name, which writes to any writer: the first line of a
// word's page names it and says what it does.
func ExampleName() {
	r, err := newRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	var page strings.Builder
	describe.Name(r, &page, "sort")
	first, _, _ := strings.Cut(page.String(), "\n")
	fmt.Println(first)
	// Output: sort — Sort a list (or a map's entries) into ascending order.
}
