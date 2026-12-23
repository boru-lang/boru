package tui_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/modules/tui"
	"github.com/boru-lang/boru/praxis/go/tuikit"
	pure "github.com/boru-lang/boru/pure/go"
)

// newHost is a registry a host has given boru:tui: the language's base
// words and a resolver that offers the module.
func newHost() (*core.Registry, error) {
	r, err := core.NewRegistry()
	for _, install := range []func(*core.Registry) error{basic.Register, content.Install, pure.Register} {
		if err == nil {
			err = install(r)
		}
	}
	if err != nil {
		return nil, err
	}
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(tui.Module())
	r.InitRootContext()
	r.MarkReady()
	return r, nil
}

// run runs src on r and prints its result, or its error.
func run(r *core.Registry, src string) {
	program, err := parser.Parse(src)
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
}

// A host offers boru:tui with a resolver. The widget words answer plain
// data — a view is a value a program builds, nests and compares, which
// Tui.run lays out and paints — so they need no terminal; the words that
// draw on one refuse until the host gives the registry a terminal
// (RegisterHost).
func ExampleModule() {
	r, err := newHost()
	if err != nil {
		fmt.Println(err)
		return
	}
	run(r, `import "boru:tui" Tui.rows [(Tui.text "a") (Tui.text "b")] {gap: 1}`)
	run(r, `import "boru:tui" Tui.open {}`)
	// Output:
	// {w:'rows' children:[{w:'text' text:'a' wrap:'truncate'} {w:'text' text:'b' wrap:'truncate'}] gap:1}
	// [boru/no_backend]: open: no terminal backend registered
	//   --> 1:19
}

// RegisterHost gives a registry its terminal. This one is in memory and
// keeps every frame a program shows: the program takes the terminal
// over, draws two lines, shows them, and gives the terminal back.
func ExampleRegisterHost() {
	r, err := newHost()
	if err != nil {
		fmt.Println(err)
		return
	}
	screen := tuikit.NewVirtualBackend(12, 2)
	err = tui.RegisterHost(r, tui.Spec{Name: "virtual", Open: func() (tuikit.Backend, error) { return screen, nil }})
	if err != nil {
		fmt.Println(err)
		return
	}
	run(r, `
		import "boru:tui"
		def t (Tui.open {})
		def area (Tui.dims t)
		Tui.print-at t 0 0 "hello" {bold: true}
		Tui.print-at t 2 1 "terminal"
		Tui.show t
		Tui.close t
		area`)
	for _, row := range screen.ScreenAt(0) {
		fmt.Printf("%q\n", row)
	}
	// Output:
	// {cols:12 rows:2}
	// "hello       "
	// "  terminal  "
}
