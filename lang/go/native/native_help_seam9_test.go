package native

import (
	"testing"

	parser "github.com/boru-lang/boru/parser/go"
)

// Seam-9 coverage (W9_nativeC) for native_help.go: the dynamic-help
// notes, the makeDynamicEval ParseFunc/parse-error arms, and the
// FnDefFuncInfo edge arms — driven directly (FS-hermetic). The inferReturns
// helpers' own arms are pure's (pure/go/sigreturns_test.go).

// EnableDynamicHelp notes, in the registry itself, each word registered
// after MarkReady, and leaves the host's OnRegisterHook to the host.
// Describing a noted word without a ParseFunc evaluates nothing and
// records nothing, so a later describe with one still evaluates.
func TestW9EnableDynamicHelpNotes(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	EnableDynamicHelp(r)
	if r.OnRegisterHook != nil {
		t.Fatal("EnableDynamicHelp must leave OnRegisterHook to the host")
	}
	late := Signature{
		Args:       []*Type{TInteger},
		Impl:       Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) { return args, nil }),
		Returns:    []*Type{TInteger},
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
	// ParseFunc == nil → nil (32.24,34.3).
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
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
	r := seam5Reg(t)
	if _, err := seam5Run(r, `def myval 42`); err != nil {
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
	r := seam5Reg(t)
	if _, err := seam5Run(r, `import module [export "Foo" {a:1}]`); err != nil {
		t.Fatalf("import module: %v", err)
	}
	if info := BuildQualifiedFuncInfo(r, "Foo.a"); info != nil {
		t.Fatalf("BuildQualifiedFuncInfo(non-fn export) = %v, want nil", info)
	}
}

func TestW9FnDefFuncInfoInferReturns(t *testing.T) {
	// A core word whose first sig carries no authored Returns takes the
	// inferReturns else branch (188.9,190.4).
	r := seam5Reg(t)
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
	fn := &FnDefInfo{Signatures: []Signature{{BarrierPos: 0}, {BarrierPos: 0}}}
	if fnDefForwardEligible(fn) {
		t.Fatal("all-BarrierPos-0 fn must not be forward-eligible")
	}
	// Sanity: a nonzero barrier flips it true.
	fn2 := &FnDefInfo{Signatures: []Signature{{BarrierPos: 0}, {BarrierPos: 2}}}
	if !fnDefForwardEligible(fn2) {
		t.Fatal("a nonzero-barrier sig must be forward-eligible")
	}
}
