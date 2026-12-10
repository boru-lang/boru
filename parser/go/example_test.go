package parser_test

import (
	"errors"
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// The kernel and the parser are the smallest boru a host can embed: a
// registry holding the host's own words, and source text parsed into the
// values it runs.
func Example() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	r.RegisterNativeFunc(core.NativeFunc{
		Name: "greet",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString},
			Returns:    []*core.Type{core.TString},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				name, err := args[0].AsConcreteString()
				if err != nil {
					return nil, err
				}
				return []core.Value{core.NewString("hello, " + name)}, nil
			}),
		}},
	})
	if err := r.Err(); err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	r.MarkReady()

	program, err := parser.Parse(`greet "world"  greet "boru"`)
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, v := range out {
		fmt.Println(core.ToNative(v))
	}
	// Output:
	// hello, world
	// hello, boru
}

// Source the parser refuses comes back as a *core.BoruError with a code and
// the place it refused.
func ExampleParse_syntaxError() {
	_, err := parser.Parse("greet 'world' ]")

	var be *core.BoruError
	if errors.As(err, &be) {
		fmt.Println(be.Code, be.Row, be.Col)
	}
	// Output: syntax_error 1 15
}

// A source that ends inside a list, map or group, a string, a template
// string or its hole, a comment, a type argument list or an XML literal is
// the beginning of a program, not a wrong one. The parser refuses it with
// the code unfinished_input, which IsUnfinished reports, so a prompt reads
// another line and parses the lines together.
func ExampleIsUnfinished() {
	var src string
	for _, line := range []string{"greet [", "  'world'", "]"} {
		src += line + "\n"
		program, err := parser.Parse(src)
		if parser.IsUnfinished(err) {
			fmt.Println("... (unfinished: read another line)")
			continue
		}
		fmt.Println(len(program), err)
	}
	// Output:
	// ... (unfinished: read another line)
	// ... (unfinished: read another line)
	// 2 <nil>
}
