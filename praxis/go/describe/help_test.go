package describe

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
)

// Tests for help.go: the dynamic-help notes, the makeDynamicEval
// ParseFunc/parse-error arms and its hermetic evaluation, and the
// FnDefFuncInfo edge arms — driven directly (FS-hermetic). The inferReturns
// helpers' own arms are pure's (pure/go/sigreturns_test.go).

// EnableDynamicHelp notes, in the registry itself, each word registered
// after MarkReady, and leaves the host's OnRegisterHook to the host.
// Describing a noted word without a ParseFunc evaluates nothing and
// records nothing, so a later describe with one still evaluates.
func TestW9EnableDynamicHelpNotes(t *testing.T) {
	r := reg(t)
	r.SetParseFunc(nil) // a host that gives the registry no parser
	EnableDynamicHelp(r)
	if r.OnRegisterHook != nil {
		t.Fatal("EnableDynamicHelp must leave OnRegisterHook to the host")
	}
	late := core.Signature{
		Args: []*core.Type{core.TInteger},
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			return args, nil
		}),
		Returns:    []*core.Type{core.TInteger},
		BarrierPos: -1,
	}
	r.Register("w9-late", late)
	if !r.IsHelpWord("w9-late") {
		t.Fatal("a word registered after MarkReady must be noted")
	}
	if r.IsHelpWord("add") {
		t.Fatal("a word registered before MarkReady must not be noted")
	}

	// No ParseFunc: makeDynamicEval answers nil, so nothing is evaluated
	// and nothing recorded.
	info := BuildFuncInfo(r, "w9-late")
	if info == nil {
		t.Fatal("premise: w9-late resolves")
	}
	_ = FormatWordHelp(r, *info)
	if _, done := r.HelpExamples("w9-late"); done {
		t.Fatal("a describe that evaluated nothing must record nothing")
	}
}

func TestW9MakeDynamicEval(t *testing.T) {
	// ParseFunc == nil → nil.
	r := reg(t)
	r.SetParseFunc(nil)
	if makeDynamicEval(r) != nil {
		t.Fatal("makeDynamicEval must return nil when ParseFunc is unset")
	}

	// The eval closure surfaces a parse error (37.17,39.4).
	r.SetParseFunc(parser.Parse)
	eval := makeDynamicEval(r)
	if eval == nil {
		t.Fatal("makeDynamicEval must return a func when ParseFunc is set")
	}
	if _, err := eval("("); err == nil {
		t.Fatal("eval of unparseable source must return the parse error")
	}
}

func TestW9BuildFuncInfoPlainDef(t *testing.T) {
	// A plain def (not a fn) returns a FuncInfo carrying only its help
	// Entry (216.23,221.4).
	r := reg(t)
	if _, err := runSrc(r, `def myval 42`); err != nil {
		t.Fatalf("def: %v", err)
	}
	info := BuildFuncInfo(r, "myval")
	if info == nil || info.Name != "myval" {
		t.Fatalf("BuildFuncInfo(def) = %v", info)
	}
}

func TestW9BuildQualifiedFuncInfoNonFn(t *testing.T) {
	// A module export that is a plain value (not a function) yields nil
	// from the qualified-describe path (141.9,143.3).
	r := reg(t)
	if _, err := runSrc(r, `import module [export "Foo" {a:1}]`); err != nil {
		t.Fatalf("import module: %v", err)
	}
	if info := BuildQualifiedFuncInfo(r, "Foo.a"); info != nil {
		t.Fatalf("BuildQualifiedFuncInfo(non-fn export) = %v, want nil", info)
	}
}

func TestW9FnDefFuncInfoInferReturns(t *testing.T) {
	// A core word whose first sig carries no authored Returns takes the
	// inferReturns else branch (188.9,190.4).
	r := reg(t)
	fn := r.Lookup("add")
	if fn == nil {
		t.Fatal("add must be registered")
	}
	info := FnDefFuncInfo("add", fn)
	if info == nil || len(info.Sigs) == 0 {
		t.Fatalf("FnDefFuncInfo(add) = %v", info)
	}
}

func TestW9FnDefForwardEligibleAllStack(t *testing.T) {
	// Every sig pinned to BarrierPos 0 → not forward-eligible (208.2,208.14).
	fn := &core.FnDefInfo{Signatures: []core.Signature{{BarrierPos: 0}, {BarrierPos: 0}}}
	if fnDefForwardEligible(fn) {
		t.Fatal("all-BarrierPos-0 fn must not be forward-eligible")
	}
	// Sanity: a nonzero barrier flips it true.
	fn2 := &core.FnDefInfo{Signatures: []core.Signature{{BarrierPos: 0}, {BarrierPos: 2}}}
	if !fnDefForwardEligible(fn2) {
		t.Fatal("a nonzero-barrier sig must be forward-eligible")
	}
}

// A word registered after MarkReady, on a registry with dynamic help,
// shows the results of its synthesised examples when it is described.
// They are evaluated on the registry itself and hermetically: what the
// example writes goes nowhere, it reads an empty input, its file access is
// a fresh in-memory file system seeded with the files a..e, and the
// registry's own output, input and file access are as they were after.
// The results are the registry's, so a second describe evaluates nothing.
func TestSyntheticExampleShowsItsResult(t *testing.T) {
	r := reg(t)
	EnableDynamicHelp(r)
	var out bytes.Buffer
	r.Output, r.Input = &out, strings.NewReader("the host's input")
	before := praxis.HostFileOps(r)

	calls := 0
	var read []byte
	var seeded string
	r.RegisterNativeFunc(core.NativeFunc{
		Name: "zzhelp-twice",
		Signatures: []core.Signature{{
			Args: []*core.Type{core.TInteger},
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				calls++
				fmt.Fprint(r.Output, "written by the example")
				read, _ = io.ReadAll(r.Input)
				body, _ := praxis.HostFileOps(r).ReadFile("a")
				seeded = string(body)
				n, _ := args[0].AsConcreteInteger()
				return []core.Value{core.NewInteger(2 * n)}, nil
			}),
			Returns:    []*core.Type{core.TInteger},
			BarrierPos: -1,
		}},
	})

	page := described(r, "zzhelp-twice")
	if got := describedLine(t, page, "zzhelp-twice 2"); got != "zzhelp-twice 2 ;# 4" {
		t.Errorf("the example line reads %q, want its result shown", got)
	}
	if calls != 1 || len(read) != 0 || seeded != "file-a-content" {
		t.Errorf("the example ran %d times, read %q, and found file a holding %q; want once, nothing, file-a-content", calls, read, seeded)
	}
	if out.Len() != 0 {
		t.Errorf("the example wrote %q to the registry's output", out.String())
	}
	if rest, _ := io.ReadAll(r.Input); string(rest) != "the host's input" {
		t.Errorf("the registry's input was read: %q left", rest)
	}
	if praxis.HostFileOps(r) != before {
		t.Error("the registry's file access was not restored")
	}

	if again := described(r, "zzhelp-twice"); again != page || calls != 1 {
		t.Errorf("a second describe ran the example again (%d runs) or changed the page", calls)
	}
}
