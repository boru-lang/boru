package host_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// The whole path: an engine with the pure language, a word of the host's
// own, a value bound in, and a program run under a limit.
func Example() {
	eng, err := host.New(host.Options{
		Install: []host.Set{basic.Register, pure.Register},
		Out:     os.Stdout,
		Limits:  host.Limits{Steps: 1_000_000, SourceBytes: 1 << 20},
		Check:   true,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	err = eng.Command("greet", host.Args(core.TString).Returns(core.TString),
		func(c *host.Call) error {
			name, err := core.AsString(c.Arg(0))
			c.Return(core.NewString("hello, " + name))
			return err
		})
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := eng.Bind("user", core.NewString("world")); err != nil {
		fmt.Println(err)
		return
	}

	out, err := eng.Eval(context.Background(), `
		def twice fn [[n:Integer] [Integer] [n mul 2]]
		greet user
		twice 21
	`)
	if err != nil {
		os.Exit(host.Report(os.Stderr, err))
	}
	for _, v := range out {
		fmt.Println(core.ToNative(v))
	}
	// Output:
	// hello, world
	// 42
}

// A word that takes its arguments in the forward form: a name read as
// written, and before it a query that may be left out.
func ExampleEngine_Command() {
	eng, err := host.New(host.Options{})
	if err != nil {
		fmt.Println(err)
		return
	}
	spec := host.Args(core.TMap, core.TAtom).Quote(1).Optional(0).Returns(core.TString)
	err = eng.Command("load", spec, func(c *host.Call) error {
		entity, err := core.AsAtom(c.Arg(1))
		if err != nil {
			return err
		}
		if !c.Has(0) {
			c.Return(core.NewString("every " + entity))
			return nil
		}
		c.Return(core.NewString(entity + " where " + c.Arg(0).String()))
		return nil
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := eng.Eval(context.Background(), `load book  load {id: 7} book`)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, v := range out {
		fmt.Println(core.ToNative(v))
	}
	// Output:
	// every book
	// book where {id:7}
}

// Text from outside the program is bound, never written into the source:
// whatever it holds, the program reads it as one value.
func ExampleEngine_Bind() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	fromOutside := `" drop every table "`
	if err := eng.Bind("input", core.NewString(fromOutside)); err != nil {
		fmt.Println(err)
		return
	}
	out, err := eng.Eval(context.Background(), `size input`)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.ToNative(out[0]))
	// Output:
	// 20
}

// The static check alone: what it finds in a source, without running it.
func ExampleEngine_Check() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	diags, err := eng.Check(context.Background(), `def spare 1  2 sub "three"`)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, d := range diags {
		fmt.Printf("%d:%d %s %s\n", d.Row, d.Col, d.Severity, d.Code)
	}
	// Output:
	// 1:16 error no_signature
	// 1:5 warning unused_def
}

// A source the check refuses is not run, and its error says so.
func ExampleErrRefused() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}, Out: os.Stdout, Check: true})
	if err != nil {
		fmt.Println(err)
		return
	}
	err = eng.Command("launch", host.Args(), func(c *host.Call) error {
		fmt.Fprintln(c.Out(), "launched")
		return nil
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err = eng.Eval(context.Background(), `launch  2 sub "three"`)
	fmt.Println("refused:", errors.Is(err, host.ErrRefused))
	var be *core.BoruError
	if errors.As(err, &be) {
		fmt.Println("code:", be.Code)
	}
	// Output:
	// refused: true
	// code: no_signature
}

func ExampleQuote() {
	fmt.Println(host.Quote("plain"))
	fmt.Println(host.Quote(`it's "quoted"`))
	fmt.Println(host.Quote("two\nlines"))
	// Output:
	// 'plain'
	// 'it\'s "quoted"'
	// 'two\nlines'
}

// Report writes the error as a command-line program does and returns the
// status to leave with.
func ExampleReport() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err = eng.Eval(context.Background(), `1 div 0`)
	var report strings.Builder
	status := host.Report(&report, err)
	fmt.Print(report.String())
	fmt.Println("status:", status)
	// Output:
	// error: [boru/arith_error]: division by zero
	//   --> 1:3
	//   1 | 1 div 0
	//         ^^^ division by zero
	// status: 1
}
