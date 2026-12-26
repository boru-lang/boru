package host_test

import (
	"context"
	"errors"
	"flag"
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

// Flags are how a command line gives a program its data: each binds a
// name to a value, and no text of the command line is read as source.
func ExampleFlags() {
	// What the tool was called with: two bindings among its arguments.
	args := []string{
		"--arg", "who=world",
		"--json", `order={"id":9007199254740993,"lines":[{"sku":"a-1","qty":2},{"sku":"b-2","qty":3}]}`,
		`("hello, " add who)`, "(order.id add 1)", "order.lines.1.sku",
	}
	var flags host.Flags
	rest, err := flags.Parse(args)
	if err != nil {
		os.Exit(host.Report(os.Stderr, err))
	}

	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}, Check: true})
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := flags.Bind(eng); err != nil {
		os.Exit(host.Report(os.Stderr, err))
	}
	out, err := eng.Eval(context.Background(), strings.Join(rest, " "))
	if err != nil {
		os.Exit(host.Report(os.Stderr, err))
	}
	host.Print(os.Stdout, out...)
	// Output:
	// 'hello, world'
	// 9007199254740994
	// 'b-2'
}

// A host with a flag package registers the flags with it, under the names
// it likes. A file is read by the function the host gives, and by nothing
// else.
func ExampleFlags_flagPackage() {
	flags := host.Flags{ReadFile: func(name string) ([]byte, error) {
		// A command-line tool gives os.ReadFile. This one has one file.
		return []byte(`{"retries": 3, "hosts": ["a", "b"]}`), nil
	}}
	set := flag.NewFlagSet("tool", flag.ContinueOnError)
	asJSON := set.Bool("json", false, "print results as JSON")
	set.Var(flags.Arg(), "arg", "bind `name=text`")
	set.Var(flags.JSON(), "argjson", "bind `name=json`")
	set.Var(flags.JSONFile(), "slurpfile", "bind `name=path`, to the JSON in the file")
	err := set.Parse([]string{"-json", "-slurpfile", "config=config.json", "-arg", "env=test", "{env:env retries:config.retries first:(config.hosts.0)}"})
	if err != nil {
		fmt.Println(err)
		return
	}

	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := flags.Bind(eng); err != nil {
		os.Exit(host.Report(os.Stderr, err))
	}
	out, err := eng.Eval(context.Background(), strings.Join(set.Args(), " "))
	if err != nil {
		os.Exit(host.Report(os.Stderr, err))
	}
	for _, v := range out {
		if *asJSON {
			err = host.ToJSON(os.Stdout, v)
		} else {
			err = host.Print(os.Stdout, v)
		}
		if err != nil {
			os.Exit(host.Report(os.Stderr, err))
		}
	}
	// Output:
	// {"env":"test","retries":3,"first":"a"}
}

// A JSON text read as a value: a map's keys in the order they are
// written, and an integer exact whatever its size.
func ExampleFromJSON() {
	v, err := host.FromJSON(strings.NewReader(`{"zeta": 1, "alpha": [true, null, 2.5], "id": 123456789012345678901234567890}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(v)

	// Text that is not JSON is refused, with the place.
	_, err = host.FromJSON(strings.NewReader("{\n  \"zeta\": 1,\n  \"zeta\": 2\n}"))
	var be *core.BoruError
	if errors.As(err, &be) {
		fmt.Printf("%s at %d:%d: %s\n", be.Code, be.Row, be.Col, be.Detail)
	}
	// Output:
	// {zeta:1 alpha:[true none 2.5] id:0d123456789012345678901234567890}
	// json_error at 3:3: the key "zeta" is written twice in one map
}

// A filter over an NDJSON stream: each record is bound as it arrives, the
// program is run on it, and what the program gives is written as a line
// of JSON.
func ExampleJSONValues() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}, Check: true})
	if err != nil {
		fmt.Println(err)
		return
	}
	const program = `{sku:row.sku total:(row.qty mul row.price)}`
	stdin := strings.NewReader(`{"sku": "a-1", "qty": 2, "price": 250}
{"sku": "b-2", "qty": 3, "price": 100}
{"sku": "c-3", "qty": 1, "price": 9007199254740993}
`)
	for row, err := range host.JSONValues(stdin) {
		if err != nil {
			os.Exit(host.Report(os.Stderr, err))
		}
		if err := eng.Bind("row", row); err != nil {
			os.Exit(host.Report(os.Stderr, err))
		}
		out, err := eng.Eval(context.Background(), program)
		if err != nil {
			os.Exit(host.Report(os.Stderr, err))
		}
		if err := host.ToJSON(os.Stdout, out[0]); err != nil {
			os.Exit(host.Report(os.Stderr, err))
		}
	}
	// Output:
	// {"sku":"a-1","total":500}
	// {"sku":"b-2","total":300}
	// {"sku":"c-3","total":9007199254740993}
}

// A program's result written as JSON, which is what a --json flag
// prints: one line, the keys in the map's order.
func ExampleToJSON() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := eng.Eval(context.Background(), `{name:"report" total:(0d2 pow 70) ratio:(1.0 div 4) tags:["a" "b"] note:none}`)
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := host.ToJSON(os.Stdout, out[0]); err != nil {
		fmt.Println(err)
	}

	// A value that is not data is refused, and its place named.
	out, _ = eng.Eval(context.Background(), `{name:"report" kinds:[Integer String]}`)
	var be *core.BoruError
	if errors.As(host.ToJSON(os.Stdout, out[0]), &be) {
		fmt.Println(be.Code+":", be.Detail)
	}
	// Output:
	// {"name":"report","total":1180591620717411303424,"ratio":0.25,"tags":["a","b"],"note":null}
	// unsupported: ToJSON: at ["kinds"][0]: a type has no JSON form
}

// Results as a person reads them: each on a line, and whatever a terminal
// would act on escaped.
func ExamplePrint() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := eng.Bind("title", core.NewString("clear \x1b[2J the screen")); err != nil {
		fmt.Println(err)
		return
	}
	out, err := eng.Eval(context.Background(), `21 mul 2  title  [1 "two" {three:3}]`)
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := host.Print(os.Stdout, out...); err != nil {
		fmt.Println(err)
	}
	// Output:
	// 42
	// 'clear \u001b[2J the screen'
	// [1 'two' {three:3}]
}

// A session: a line at a time, each a transaction. Under KeepStack the
// values a line leaves are the stack the next line starts with; the line
// that fails leaves the stack, and the names, as they were.
func ExampleSession() {
	eng, err := host.New(host.Options{Install: []host.Set{basic.Register, pure.Register}})
	if err != nil {
		fmt.Println(err)
		return
	}
	s := eng.Session(host.SessionOptions{KeepStack: true})
	for _, line := range []string{`1 2`, `add`, `def x 10 nosuch`, `x`, `def x 10`, `x mul 2`} {
		out, err := s.Eval(context.Background(), line)
		var be *core.BoruError
		if errors.As(err, &be) {
			fmt.Printf("%-16s failed: %s\n", line, be.Code)
			continue
		}
		shown := make([]string, len(out))
		for i := range out {
			shown[i] = out[i].String()
		}
		fmt.Printf("%-16s %s\n", line, strings.Join(shown, " "))
	}
	// Output:
	// 1 2              1 2
	// add              3
	// def x 10 nosuch  failed: undefined_word
	// x                failed: undefined_word
	// def x 10         3
	// x mul 2          3 20
}
