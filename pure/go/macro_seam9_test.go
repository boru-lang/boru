package pure

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// W9_nativeB — coverage for macro.go's handlers and the namespace
// resolution helpers (mini / parse / emit). The namespace helpers each do
// an independent Defs.Top + namespace-facet lookup; the guard arms are
// driven directly by binding the namespace to a plain value or leaving it
// unbound. See design/TEST-SEAMS.10.md.

// --- macroHandler arg guards ---

func TestW9MacroHandlerNonConcreteList(t *testing.T) {
	r := opsReg(t)
	if _, err := macroHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, r); err == nil {
		t.Fatal("macro: non-concrete list must error")
	}
}

func TestW9MacroHandlerNonWordParam(t *testing.T) {
	r := opsReg(t)
	// [[5] [body]] — the single param is a literal, not a bare name.
	spec := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewInteger(5)}),
		core.NewList([]core.Value{core.NewWord("body")}),
	})
	if _, err := macroHandler([]core.Value{spec}, nil, nil, r); err == nil {
		t.Fatal("macro: non-word param must error")
	}
}

func TestW9MacroHandlerBareValueBody(t *testing.T) {
	r := opsReg(t)
	// [[a] 5] — a bare (non-list) body is wrapped into a single-element body.
	spec := core.NewList([]core.Value{
		core.NewList([]core.Value{core.NewWord("a")}),
		core.NewInteger(5),
	})
	out, err := macroHandler([]core.Value{spec}, nil, nil, r)
	if err != nil {
		t.Fatalf("macro bare body: %v", err)
	}
	if len(out) != 1 || !out[0].Parent().Equal(core.TFunction) {
		t.Fatalf("macro should yield a Function, got %v", core.Canon(out))
	}
}

// --- miniHandler / parseHandler: kind must be a literal ---

func TestW9MiniHandlerKindNotLiteral(t *testing.T) {
	r := opsReg(t)
	if _, err := miniHandler([]core.Value{core.NewInteger(5), core.NewString("x"), core.NewMap(core.NewOrderedMap())}, nil, nil, r); err == nil {
		t.Fatal("mini: non-literal kind must error")
	}
}

func TestW9ParseHandlerKindNotLiteral(t *testing.T) {
	r := opsReg(t)
	if _, err := parseHandler([]core.Value{core.NewInteger(5), core.NewString("x")}, nil, nil, r); err == nil {
		t.Fatal("parse: non-literal kind must error")
	}
}

// --- mini namespace helpers ---

func TestW9MiniKindExportUnbound(t *testing.T) {
	r := opsReg(t) // MiniLang not imported
	if _, ok := miniKindExport(r, "lang_re"); ok {
		t.Fatal("miniKindExport must fail when MiniLang is unbound")
	}
}

func TestW9MiniKindExportNonModuleExport(t *testing.T) {
	r := opsReg(t)
	r.Defs.Push("MiniLang", core.NewInteger(5)) // bound, but not a module namespace
	if _, ok := miniKindExport(r, "lang_re"); ok {
		t.Fatal("miniKindExport must fail when MiniLang is not a module namespace")
	}
}

func TestW9MiniPartialFnWrapperMissing(t *testing.T) {
	r := opsReg(t) // MiniLang unbound → miniKindExport fails
	if _, ok := miniPartialFn(r, "re", "lang_re", []core.Value{core.NewEnd()}); ok {
		t.Fatal("miniPartialFn must decline when the wrapper is missing")
	}
}

func TestW9MiniPartialFnWrapperNotFnDef(t *testing.T) {
	r := opsReg(t)
	fields := core.NewOrderedMap()
	fields.Set("lang_re", core.NewInteger(5)) // export is not an FnDef
	r.Defs.Push("MiniLang", testModuleNamespace("MiniLang", fields, core.Value{}))
	if _, ok := miniPartialFn(r, "re", "lang_re", []core.Value{core.NewEnd()}); ok {
		t.Fatal("miniPartialFn must decline when the export is not an FnDef")
	}
}

// (The miniCompileExport / miniInvokeBoruCompile seams died with the boru
// compile-hook surface — hooks are Go-only builtin machinery now.)

func TestW9MiniKindRegisteredNonModuleExport(t *testing.T) {
	r := opsReg(t)
	r.Defs.Push("MiniLang", core.NewInteger(5))
	if miniKindRegistered(r, "lang_re") {
		t.Fatal("miniKindRegistered must be false when MiniLang is not a module namespace")
	}
}

// --- parse namespace helpers + deferred-kind tracking ---

func TestW9ParseKindRegisteredNonModuleExport(t *testing.T) {
	r := opsReg(t)
	r.Defs.Push("ParseLang", core.NewInteger(5))
	if parseKindRegistered(r, "parse_calc") {
		t.Fatal("parseKindRegistered must be false when ParseLang is not a module namespace")
	}
}

func TestW9EmitKindRegisteredNonModuleExport(t *testing.T) {
	r := opsReg(t)
	r.Defs.Push("EmitLang", core.NewInteger(5))
	if emitKindRegistered(r, "emit_json") {
		t.Fatal("emitKindRegistered must be false when EmitLang is not a module namespace")
	}
}

// (The deferred parse-KIND machinery — MarkParseKindDeferred and the
// parselang-deferred-dispatch recorder — was deleted with Parse.register:
// grammar parsers are now Parse.parser Function VALUES dispatched through
// parselang-fn-dispatch.)
