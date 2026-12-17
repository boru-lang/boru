package lang_test

import (
	"errors"
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	lang "github.com/boru-lang/boru/lang/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// The whole language: New builds an instance with every word and module,
// and Run parses and runs a program and hands back what it left on the
// stack — an integer as an int64, and the list as its printed text.
func Example() {
	b, err := lang.New()
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := b.Run(`
def fact fn [[n:Integer] [Integer] [if (n lte 1) [1] [n mul (fact (n sub 1))]]]
fact 10
each (x:Integer => [x mul x]) [1 2 3]
`)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(out...)
	// Output: 3628800 [1 4 9]
}

// Run hands back integers and strings as Go values and anything else as
// its printed text; RunInterpValues hands back the values, and
// core.ToNative turns one into Go data.
func ExampleBoru_RunInterpValues() {
	b, err := lang.New()
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := b.RunInterpValues(`{name:"boru" tags:["cli" "lang"] ratio:0.5}`)
	if err != nil {
		fmt.Println(err)
		return
	}
	m := core.ToNative(out[0]).(map[string]any)
	fmt.Println(m["name"], m["tags"], m["ratio"])
	fmt.Printf("%T %T\n", m["tags"], m["ratio"])
	// Output:
	// boru [cli lang] 0.5
	// []interface {} float64
}

// A host's own word: a signature names the arguments' types, in the order
// the handler receives them, and BarrierPos -1 lets every argument be
// written after the word, as the language's own words are.
func ExampleBoru_Register() {
	b, err := lang.New()
	if err != nil {
		fmt.Println(err)
		return
	}
	b.Register("double", lang.Signature{
		Args:       []*lang.Type{lang.TInteger},
		Returns:    []*lang.Type{lang.TInteger},
		BarrierPos: -1,
		Impl: core.Go(func(args []lang.Value, _ map[string]lang.Value, _ []lang.Value, _ *core.Registry) ([]lang.Value, error) {
			n, err := args[0].AsConcreteInteger()
			if err != nil {
				return nil, err
			}
			return []lang.Value{lang.NewInteger(n * 2)}, nil
		}),
	})
	// double/v hands each the word as a value instead of calling it.
	out, err := b.Run(`double 21  each double/v [1 2 3]`)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(out...)
	// Output: 42 [2 4 6]
}

// Check reads a program without running it: it reports what would fail,
// and where, from the words' signatures.
func ExampleBoru_Check() {
	b, err := lang.New()
	if err != nil {
		fmt.Println(err)
		return
	}
	res, err := b.Check(`
def total fn [[xs:List] [Integer] [size xs]]
total "abc"
`)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, d := range res.Diagnostics {
		fmt.Println(d.Severity, d.Code, d.Word, d.Row, d.Col)
	}
	// Output: error no_signature total 3 1
}

// A host that runs programs it did not write gives the instance a policy.
// With none, every word may run: the files, the network and the process
// among them. The built-in sandbox profile, for one, refuses the network.
func ExampleNew_policy() {
	p, err := policy.Load("sandbox")
	if err != nil {
		fmt.Println(err)
		return
	}
	b, err := lang.New(lang.Options{Policy: p})
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := b.Run(`1 add 2`)
	fmt.Println(out, err)
	_, err = b.Run(`import "boru:net"`)
	var be *core.BoruError
	if errors.As(err, &be) {
		fmt.Println(be.Code)
	}
	// Output:
	// [3] <nil>
	// permission_denied
}
