package sift

import (
	"io"
	"strings"
	"testing"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	"github.com/boru-lang/boru/praxis/go/output"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// language is a registry of the language as far as boru:sift's body
// needs it: the kernel's words, basic's with content's kinds, pure's (the
// module words among them) and praxis's print, the sugars bound to their
// words, and the parser. It writes and reads nothing of the process's.
func language() (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = io.Discard, io.Discard, strings.NewReader("")
	for _, install := range []func(*core.Registry) error{
		basic.Register, content.Install, pure.Register, output.InstallPrint,
	} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	for kind, word := range map[core.SugarKind]string{
		core.SugarUsurp: "usurp", core.SugarStackArgs: "stack-args",
		core.SugarForwardArgs: "forward-args", core.SugarForceArity: "force-arity",
		core.SugarLambda: "afn", core.SugarGenHead: "gen",
		core.SugarGenApply: "of", core.SugarGenDefault: "default",
	} {
		r.BindSugarWord(kind, word)
	}
	r.SetParseFunc(parser.Parse)
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// host lends language to the module's home and names inherited as the
// capability slots a home takes from its importer.
func host(inherited ...string) bodymod.Host {
	return bodymod.Host{NewRegistry: language, Inherited: func() []string { return inherited }}
}

// newParent is a program's registry of the language, offering boru:sift on
// h and the modules its body imports: boru:string-util, boru:array-util
// and boru:minilang — the last a stand-in (minilang).
func newParent(t *testing.T, h bodymod.Host) *core.Registry {
	t.Helper()
	r, err := language()
	if err != nil {
		t.Fatal(err)
	}
	r.Modules.Resolver = pure.NativeResolver(Module(h), puremods.StringUtil(), puremods.ArrayUtil(), minilang)
	return r
}

// minilang stands in for boru:minilang, which is pure/query's: praxis does
// not depend on it, and sift's body uses its `mini re` only inside the
// words that match a pattern, so the body loads with a module that binds
// nothing, and the words that need no pattern answer. Lang's tests run
// sift on the real one (lang/spec/module-sift.tsv, sift_test.boru).
var minilang = pure.NativeModule{
	Name: "minilang",
	Build: func(parent *core.Registry) (core.ModuleDesc, error) {
		return core.ModuleDesc{ID: parent.Modules.NextID(), Exports: map[string]*core.OrderedMap{}}, nil
	},
}

// canonRun parses src and runs it on r, answering the result stack in
// canonical form; an error fails the test.
func canonRun(t *testing.T, r *core.Registry, src string) string {
	t.Helper()
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	res, err := core.NewTop(r).Run(toks)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return core.Canon(res)
}

// exampleSource reassembles example lines into boru source: the `;#`
// commentary comes off, and lines that were only a comment drop out.
func exampleSource(lines []string) string {
	var kept []string
	for _, line := range lines {
		if i := strings.Index(line, ";#"); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}
