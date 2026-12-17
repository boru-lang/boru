package grammar_test

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/pure/format/go/grammar"
	pure "github.com/boru-lang/boru/pure/go"
)

// boru:parse builds a parser from a grammar a program gives. The program
// mints a grammar, adds its syntax as ABNF, and Parse.parser makes the
// parser a value the parse word takes in a kind's place. With no action to
// say what a match answers, it answers the match's node. Here the host
// binds the grammar's name from Go, as a host with def need not.
func ExampleParse() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	if err := pure.Register(r); err != nil {
		fmt.Println(err)
		return
	}
	if err := pure.InstallMacro(r); err != nil {
		fmt.Println(err)
		return
	}
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(grammar.Parse())
	r.MarkReady()
	run := func(src string) ([]core.Value, error) {
		program, err := parser.Parse(src)
		if err != nil {
			return nil, err
		}
		return core.NewTop(r).Run(program)
	}
	g, err := run(`import "boru:parse"  Parse.grammar`)
	if err != nil {
		fmt.Println(err)
		return
	}
	core.InstallDef(r, "g", g[0])
	out, err := run(`Parse.abnf g 'op = "inc" / "dec"' {start:'op'}  parse (Parse.parser g) 'dec'`)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(out))
	// Output:
	// {kids:[] rule:'op' src:'dec'}
}
