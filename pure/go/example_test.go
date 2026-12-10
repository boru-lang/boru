package pure_test

import (
	"errors"
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// A host that wants the computation words without the whole language
// installs them on a kernel registry.
func ExampleRegister() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := pure.Register(r); err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	r.MarkReady()
	program, err := parser.Parse(`(3 lt 5) and ("b" gt "a")`)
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
	// Output: true
}

// A host may take one set alone. With the comparison words and not the
// Boolean ones, not is a word the registry does not know.
func ExampleInstallComparison() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := pure.InstallComparison(r); err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	r.MarkReady()
	for _, src := range []string{`"b" gt "a"`, `not true`} {
		program, err := parser.Parse(src)
		if err != nil {
			fmt.Println(err)
			return
		}
		out, err := core.NewTop(r).Run(program)
		var be *core.BoruError
		if errors.As(err, &be) {
			fmt.Println(src, "->", be.Code)
			continue
		}
		fmt.Println(src, "->", core.Canon(out))
	}
	// Output:
	// "b" gt "a" -> true
	// not true -> undefined_word
}
