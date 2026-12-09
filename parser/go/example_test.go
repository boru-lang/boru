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
	_, err := parser.Parse("greet 'world")

	var be *core.BoruError
	if errors.As(err, &be) {
		fmt.Println(be.Code, be.Row, be.Col)
	}
	// Output: syntax_error 1 7
}
