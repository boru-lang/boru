package modules_test

import (
	"errors"
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/boru-lang/boru/pure/query/go/modules"
)

// A host offers boru:minilang beside pure's sets and its macro words, and
// binds the mini sugar role so a literal like `+gex/*.txt/` reads as a
// mini call: a program imports the module, and mini runs a source in the
// kind it names. A host that gives the module nothing has what reads the
// machine refused: jq's clock, and the Micron literals, whose grammar is
// the host's.
func Example() {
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
	r.BindSugarWord(core.SugarMini, "mini")
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(modules.MiniLang())
	r.MarkReady()
	for _, src := range []string{
		`import "boru:minilang"  ('a1b22c333' mini re '[0-9]+').lst.m`,
		`import "boru:minilang"  'report.txt' +gex/*.txt/`,
		`import "boru:minilang"  mini math 'x * 2 + 1' {x:20}`,
		`import "boru:minilang"  [1 2 3] mini jq 'map(. * 10)'`,
		`import "boru:minilang"  MiniLang.kinds`,
		`import "boru:minilang"  [0] mini jq 'now'`,
		`import "boru:minilang"  +m:bob@corp.io`,
	} {
		program, err := parser.Parse(src)
		if err != nil {
			fmt.Println(err)
			return
		}
		out, err := core.NewTop(r).Run(program)
		var be *core.BoruError
		if errors.As(err, &be) {
			fmt.Println(be.Code)
			continue
		}
		fmt.Println(core.Canon(out))
	}
	// Output:
	// '333'
	// 'report.txt'
	// 41
	// [[10 20 30]]
	// [re/q bf/q gex/q math/q hb/q bb/q micron/q m/q jp/q jq/q xp/q sp/q]
	// capability_not_installed
	// capability_not_installed
}

// A host gives boru:minilang what a pure module cannot know: here a clock,
// so jq's now answers. A real host gives the machine's (lang gives gojq's
// own), a test a fixed one.
func ExampleMiniLangWith() {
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
	r.Modules.Resolver = pure.NativeResolver(modules.MiniLangWith(modules.MiniLangHost{
		Jq: modules.JqHost{Now: func() any { return 1700000000 }},
	}))
	r.MarkReady()
	program, err := parser.Parse(`import "boru:minilang"  [0] mini jq 'now | todate'`)
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(out))
	// Output:
	// ['2023-11-14T22:13:20Z']
}

// A host's own mini-language is a function value: NewMiniLangFn builds one
// over a Go handler, which takes the source and the options as a built-in
// kind does, and mini takes it in a kind's place once a name holds it. No
// import is needed to use it.
func ExampleNewMiniLangFn() {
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
	r.MarkReady()
	shout, err := modules.NewMiniLangFn(modules.MiniLangSpec{
		Name:    "shout",
		Returns: []*core.Type{core.TString},
		Handler: func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			s, err := core.AsString(args[0])
			if err != nil {
				return nil, err
			}
			return []core.Value{core.NewString(strings.ToUpper(s) + "!")}, nil
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	core.InstallDef(r, "shout", shout)
	program, err := parser.Parse(`mini shout 'hello'`)
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(out))
	// Output:
	// 'HELLO!'
}
