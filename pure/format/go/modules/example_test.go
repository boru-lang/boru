package modules_test

import (
	"errors"
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/pure/format/go/modules"
	pure "github.com/boru-lang/boru/pure/go"
)

// A host offers boru:emitlang beside pure's sets and its macro words: a
// program imports the module, and the emit word writes a value in the kind
// it names, or in its natural format when it names none. A kind the module
// does not hold is refused.
func Example() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	if err := pure.Register(r); err != nil {
		fmt.Println(err)
		return
	}
	if err := pure.InstallMacro(r); err != nil {
		fmt.Println(err)
		return
	}
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(modules.EmitLang())
	r.MarkReady()
	for _, src := range []string{
		`import "boru:emitlang"  emit json {a:1 b:[2 3]}`,
		`import "boru:emitlang"  emit yaml {a:1}`,
		`import "boru:emitlang"  emit [1 2 3]`,
		`import "boru:emitlang"  EmitLang.kinds`,
		`import "boru:emitlang"  emit nosuch 1`,
	} {
		program, err := parser.Parse(src)
		if err != nil {
			fmt.Println(err)
			return
		}
		out, err := core.NewTop(r).Run(program)
		var be *core.BoruError
		if errors.As(err, &be) {
			fmt.Println(be.Code)
			continue
		}
		fmt.Println(core.Canon(out))
	}
	// Output:
	// '{"a":1,"b":[2,3]}'
	// 'a: 1'
	// '[1,2,3]'
	// [json/q jsonic/q yaml/q csv/q tsv/q toml/q ini/q xml/q]
	// emit_unknown_lang
}

// A host's own writer is a function value: NewEmitLangFn builds one over a
// Go handler, and the emit word takes it in a kind's place once a name
// holds it. Its options are its own; no import is needed to use it.
func ExampleNewEmitLangFn() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	if err := pure.Register(r); err != nil {
		fmt.Println(err)
		return
	}
	if err := pure.InstallMacro(r); err != nil {
		fmt.Println(err)
		return
	}
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	shout, err := modules.NewEmitLangFn(modules.EmitLangSpec{
		Name: "shout",
		Handler: func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			s, err := core.AsString(args[0])
			if err != nil {
				return nil, err
			}
			return []core.Value{core.NewString(s + "!")}, nil
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	core.InstallDef(r, "shout", shout)
	program, err := parser.Parse(`emit shout "hello"`)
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
	// Output:
	// 'hello!'
}

// A host offers boru:parselang beside pure's sets and its macro words: a
// program imports the module, and the parse word reads a document's text in
// the kind it names — the tabnas readers' kinds, which ParseLang.kinds
// lists. A kind the module does not hold is refused; a host adds its own
// after the readers' with ParseLangWith.
func ExampleParseLang() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	if err := pure.Register(r); err != nil {
		fmt.Println(err)
		return
	}
	if err := pure.InstallMacro(r); err != nil {
		fmt.Println(err)
		return
	}
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(modules.ParseLang())
	r.MarkReady()
	for _, src := range []string{
		`import "boru:parselang"  parse json '{"a":[1,2]}'`,
		`import "boru:parselang"  parse toml 'x = 1'`,
		`import "boru:parselang"  ParseLang.kinds`,
		`import "boru:parselang"  parse nosuch 'x'`,
	} {
		program, err := parser.Parse(src)
		if err != nil {
			fmt.Println(err)
			return
		}
		out, err := core.NewTop(r).Run(program)
		var be *core.BoruError
		if errors.As(err, &be) {
			fmt.Println(be.Code)
			continue
		}
		fmt.Println(core.Canon(out))
	}
	// Output:
	// {a:[1 2]}
	// {x:1}
	// [ini/q json/q jsonic/q json5/q jsonc/q csv/q toml/q yaml/q xml/q zon/q markdown/q feed/q]
	// parse_unknown_lang
}

// A host's own parser is a function value: NewParseLangFn builds one over a
// Go handler, which gets the source already read to a String, and the parse
// word takes it in a kind's place once a name holds it. No import is needed
// to use it.
func ExampleNewParseLangFn() {
	r, err := core.NewRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	r.InitRootContext()
	if err := pure.Register(r); err != nil {
		fmt.Println(err)
		return
	}
	if err := pure.InstallMacro(r); err != nil {
		fmt.Println(err)
		return
	}
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	words, err := modules.NewParseLangFn(modules.ParseLangSpec{
		Name:    "words",
		Returns: []*core.Type{core.TList},
		Handler: func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			s, err := core.AsString(args[0])
			if err != nil {
				return nil, err
			}
			var out []core.Value
			for _, w := range strings.Fields(s) {
				out = append(out, core.NewString(w))
			}
			return []core.Value{core.NewList(out)}, nil
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	core.InstallDef(r, "words", words)
	program, err := parser.Parse(`parse words 'to be or not'`)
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
	// Output:
	// ['to' 'be' 'or' 'not']
}
