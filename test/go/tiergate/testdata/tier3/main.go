// Command tier3 is the tier-3 process (design/CLI-BASE-LAYER.0.md §3.4),
// so far as its modules exist: tier 2, the format family
// (pure/format/go) and the query family (pure/query/go). The read word
// over the formats is the whole language's, so a host offers reading
// through a word of its own: decode reads a document's text in the format
// it names, and encode writes a value as the writer it names. The family's
// boru:emitlang, which gives emit its kinds, boru:parselang, which gives
// parse its kinds (the tabnas readers'; the whole language adds aontu),
// and boru:parse, which builds a parser from a grammar (its own package,
// grammar), are offered as modules, and boru:string-util with the
// family's Unicode normaliser. The
// query family's boru:minilang, which gives mini its kinds, is offered
// with nothing from its host, and the mini sugar is bound, so
// `+gex/*.txt/` is a mini call. A module body runs on a registry of the
// same words. It runs the program in its first argument and prints what
// the program leaves.
package main

import (
	"fmt"
	"os"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	format "github.com/boru-lang/boru/pure/format/go"
	"github.com/boru-lang/boru/pure/format/go/grammar"
	fmtmods "github.com/boru-lang/boru/pure/format/go/modules"
	"github.com/boru-lang/boru/pure/format/go/normalize"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
	querymods "github.com/boru-lang/boru/pure/query/go/modules"
)

func main() {
	r, err := newRegistry()
	if err != nil {
		fail(err)
	}
	run(r)
}

// newRegistry is the registry tier 3 runs a program on, and each module
// body the program runs on (Modules.NewBody).
func newRegistry() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	if err := basic.Register(r); err != nil {
		return nil, err
	}
	if err := pure.Register(r); err != nil {
		return nil, err
	}
	if err := pure.InstallMacro(r); err != nil {
		return nil, err
	}
	r.RegisterNativeFunc(greet)
	r.RegisterNativeFunc(decode)
	r.RegisterNativeFunc(encode)
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.BindSugarWord(core.SugarMini, "mini")
	r.Modules.Resolver = pure.NativeResolver(puremods.MathUtil(), puremods.LogicUtil(),
		puremods.StringUtilWith(normalize.Unicode), fmtmods.EmitLang(), grammar.Parse(),
		fmtmods.ParseLang(), querymods.MiniLang())
	r.Modules.NewBody = func(*core.Registry) (*core.Registry, error) { return newRegistry() }
	r.InitRootContext()
	r.MarkReady()
	return r, nil
}

// run parses the first argument, runs it on r, and prints each value it
// leaves.
func run(r *core.Registry) {
	args := os.Args[1:]
	if len(args) != 1 {
		fail(fmt.Errorf("usage: %s program", os.Args[0]))
	}
	program, err := parser.Parse(args[0])
	if err != nil {
		fail(err)
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fail(err)
	}
	for _, v := range out {
		fmt.Println(core.ToNative(v))
	}
}

var greet = core.NativeFunc{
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
}

// decode reads a document's text in the format it names:
// `decode "toml" "x = 1"` is {x: 1}.
var decode = core.NativeFunc{
	Name: "decode",
	Signatures: []core.Signature{{
		Args:       []*core.Type{core.TString, core.TString},
		Returns:    []*core.Type{core.TAny},
		BarrierPos: -1,
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			name, err := args[0].AsConcreteString()
			if err != nil {
				return nil, err
			}
			text, err := args[1].AsConcreteString()
			if err != nil {
				return nil, err
			}
			f, ok := format.DefaultFormats()[name]
			if !ok {
				return nil, fmt.Errorf("decode: no format %q", name)
			}
			return f.Decode(text)
		}),
	}},
}

// encode writes a value as the writer it names: `encode "json" {a: 1}` is
// the text {"a":1}.
var encode = core.NativeFunc{
	Name: "encode",
	Signatures: []core.Signature{{
		Args:       []*core.Type{core.TString, core.TAny},
		Returns:    []*core.Type{core.TString},
		BarrierPos: -1,
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			name, err := args[0].AsConcreteString()
			if err != nil {
				return nil, err
			}
			for _, k := range format.EmitKinds() {
				if k.Name == name {
					out, err := k.Encode(args[1], nil)
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewString(out)}, nil
				}
			}
			return nil, fmt.Errorf("encode: no writer %q", name)
		}),
	}},
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
