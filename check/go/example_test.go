package check_test

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"

	_ "github.com/boru-lang/boru/check/go" // arms the kernel's check mode
)

// A program checked instead of run: `greet 42` calls a word that takes a
// String with an Integer. The check finds it without calling greet. The
// program is two values written by hand; the parser module makes the same
// from source.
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
				fmt.Println("greet ran") // never, in a check
				return []core.Value{args[0]}, nil
			}),
		}},
	})
	if err := r.Err(); err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	r.MarkReady()

	end := r.Check.Begin()
	_, err = core.NewTop(r).Run([]core.Value{core.NewWord("greet"), core.NewInteger(42)})
	end()
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, d := range r.Check.Diagnostics {
		fmt.Println(d.Severity, d.Code, d.Word)
	}
	// Output: error no_signature greet
}
