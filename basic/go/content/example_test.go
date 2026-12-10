package content_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// The content types on the base language: a host links this package and
// installs it beside basic's words, and its programs hold the predefined
// types. Here a host word makes an e-mail address from a String, and a
// function the program defines answers by which of the two it is given.
func Example() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := basic.Register(r); err != nil {
		fmt.Println(err)
		return
	}
	if err := content.Install(r); err != nil {
		fmt.Println(err)
		return
	}
	r.RegisterNativeFunc(core.NativeFunc{
		Name: "email",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TString},
			Returns:    []*core.Type{core.TEmailon},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				s, err := args[0].AsConcreteString()
				if err != nil {
					return nil, err
				}
				v, err := content.MicronFromString(s)
				if err != nil {
					return nil, err
				}
				return []core.Value{v}, nil
			}),
		}},
	})
	if err := r.Err(); err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	r.MarkReady()

	program, err := parser.Parse(`
def kind fn [[a:Emailon] [String] ["an e-mail address"]]
def kind fn [[s:String] [String] ["text"]]
[(kind (email "ada@example.com")) (kind "ada@example.com")]
`)
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.ToNative(out[0]))
	// Output: [an e-mail address text]
}
