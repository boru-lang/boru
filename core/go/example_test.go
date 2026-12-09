package core_test

import (
	"errors"
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// A host builds a registry, gives it the words its programs may use, and
// runs a program on it. The program here is two values written by hand —
// the parser module turns source text into the same values
// (github.com/boru-lang/boru/parser/go): `greet "world"`.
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
			BarrierPos: -1, // the argument may be written after the word, or stand on the stack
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

	out, err := core.NewTop(r).Run([]core.Value{core.NewWord("greet"), core.NewString("world")})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.ToNative(out[0]))
	// Output: hello, world
}

// FromNative lifts a host's Go data to a boru value, and ToNative brings a
// value back. A Go map's keys come in sorted order, so the same data gives
// the same Map every time.
func ExampleFromNative() {
	v := core.FromNative(map[string]any{
		"name":  "boru",
		"tags":  []string{"cli", "lang"},
		"ratio": 0.5,
		"count": 3,
	})
	fmt.Println(v)

	back := core.ToNative(v).(map[string]any)
	fmt.Printf("%T %v\n", back["count"], back["count"])
	fmt.Printf("%T %v\n", back["tags"], back["tags"])
	// Output:
	// {count:3 name:'boru' ratio:0.5 tags:['cli' 'lang']}
	// int64 3
	// []interface {} [cli lang]
}

// FromNativeStrict refuses Go data that has no boru value, naming the type
// and where it sits; FromNative would put a String there instead.
func ExampleFromNativeStrict() {
	type config struct{ Port int }
	_, err := core.FromNativeStrict(map[string]any{"server": config{Port: 80}})

	var be *core.BoruError
	if errors.As(err, &be) {
		fmt.Println(be.Code)
	}
	fmt.Println(strings.Contains(err.Error(), "config"))
	// Output:
	// unsupported
	// true
}
