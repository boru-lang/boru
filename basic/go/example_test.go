package basic_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// The base language on the kernel: Register adds definitions, functions,
// generics, the control words and the stack words to a registry, and a
// host's own words sit beside them. The base language has no arithmetic,
// strings or collections words; the whole language
// (github.com/boru-lang/boru/lang/go) has those.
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
	r.InitRootContext()
	r.MarkReady()

	program, err := parser.Parse(`
def speed fn [[fast:Boolean] [String] [if fast ["fast"] ["slow"]]]
def first (speed false)
[first (speed true)]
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
	// Output: [slow fast]
}
