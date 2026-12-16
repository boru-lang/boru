package pure

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The native-module kit (native_module.go): a module written in Go, its
// home, its wrappers, and the resolver a host offers it through. The util
// modules of pure/go/modules are built on it and tested there; these tests
// pin the kit itself, on a module made here.

// kitTwice is an Integer word that doubles its argument.
var kitTwice = core.NativeFunc{
	Name: "twice",
	Signatures: []core.Signature{{
		Args:    []*core.Type{core.TInteger},
		Returns: []*core.Type{core.TInteger},
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			n, err := args[0].AsConcreteInteger()
			if err != nil {
				return nil, err
			}
			return []core.Value{core.NewInteger(2 * n)}, nil
		}),
		BarrierPos: -1,
	}},
}

// kitApply runs a quoted body: the word a wrapper's caller hands it is the
// caller's, not the home's.
var kitApply = core.NativeFunc{
	Name: "apply-to",
	Signatures: []core.Signature{{
		Args:       []*core.Type{core.TList, core.TAny},
		NoEvalArgs: map[int]bool{0: true},
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
			body, err := core.AsList(args[0])
			if err != nil {
				return nil, err
			}
			return core.NewTop(r).Run(append([]core.Value{args[1]}, body.Elems()...))
		}),
		BarrierPos: -1,
	}},
}

// kitNameless is a native no registry accepts: a word needs a name.
var kitNameless = core.NativeFunc{Name: "", Signatures: kitTwice.Signatures}

// kitModule is a module of kitTwice and kitApply, exported under KitTest,
// with a type export, an export the builder stamped itself, and an empty
// namespace beside them.
func kitModule() NativeModule {
	return NativeModule{
		Name: "kit-test",
		Build: func(parent *core.Registry) (core.ModuleDesc, error) {
			desc, err := BuildNative(parent, "boru:kit-test", "KitTest",
				[]core.NativeFunc{kitTwice, kitApply},
				func(home *core.Registry) *core.OrderedMap {
					exports := WrapNatives([]core.NativeFunc{kitTwice, kitApply}, home)
					exports.Set("Kind", core.NewTypeLiteral(core.TInteger))
					exports.Set("stamped", core.NewFunction(core.FnDefInfo{
						Name: "stamped", Module: "boru:elsewhere", Export: "Elsewhere",
						Doc: "its own summary", Examples: []string{"its own example"},
					}))
					return exports
				})
			if err != nil {
				return desc, err
			}
			desc.Exports["Empty"] = nil
			return desc, nil
		},
		Docs: map[string]string{"twice": "Double an Integer.", "stamped": "not this one"},
		Examples: map[string][]string{
			"twice":   {"KitTest.twice 21   ;# 42"},
			"stamped": {"not this one"},
		},
	}
}

// kitFn is the function the export key names in desc's namespace ns.
func kitFn(t *testing.T, desc core.ModuleDesc, ns, key string) core.FnDefInfo {
	t.Helper()
	v, ok := desc.Exports[ns].Get(key)
	if !ok {
		t.Fatalf("%s.%s is not exported", ns, key)
	}
	fn, ok := core.FnDefCopy(v.Data())
	if !ok {
		t.Fatalf("%s.%s is not a function: %v", ns, key, v)
	}
	return fn
}

func TestNativeModuleResolveStampsExports(t *testing.T) {
	desc, err := kitModule().Resolve(opsReg(t))
	if err != nil {
		t.Fatal(err)
	}
	if desc.Ref != "boru:kit-test" || desc.Kind != "native" {
		t.Fatalf("Ref, Kind = %q, %q; want boru:kit-test, native", desc.Ref, desc.Kind)
	}
	// A function the builder left bare gets its provenance and the
	// module's docs of it.
	twice := kitFn(t, desc, "KitTest", "twice")
	if twice.Module != "boru:kit-test" || twice.Export != "KitTest" || twice.Doc != "Double an Integer." ||
		len(twice.Examples) != 1 || twice.Examples[0] != "KitTest.twice 21   ;# 42" {
		t.Errorf("twice = Module %q Export %q Doc %q Examples %q", twice.Module, twice.Export, twice.Doc, twice.Examples)
	}
	// One with no docs gets its provenance only.
	apply := kitFn(t, desc, "KitTest", "apply-to")
	if apply.Module != "boru:kit-test" || apply.Export != "KitTest" || apply.Doc != "" || len(apply.Examples) != 0 {
		t.Errorf("apply-to = Module %q Export %q Doc %q Examples %q", apply.Module, apply.Export, apply.Doc, apply.Examples)
	}
	// What the builder set stays: no field of it is overwritten.
	stamped := kitFn(t, desc, "KitTest", "stamped")
	if stamped.Module != "boru:elsewhere" || stamped.Export != "Elsewhere" || stamped.Doc != "its own summary" ||
		len(stamped.Examples) != 1 || stamped.Examples[0] != "its own example" {
		t.Errorf("stamped = Module %q Export %q Doc %q Examples %q", stamped.Module, stamped.Export, stamped.Doc, stamped.Examples)
	}
	// A value that is not a function is left as it is.
	kind, _ := desc.Exports["KitTest"].Get("Kind")
	if !core.IsTypeLiteral(&kind) {
		t.Errorf("Kind = %v, want the type literal the builder exported", kind)
	}
	// A namespace the builder gave no map is an empty one.
	if om, ok := desc.Exports["Empty"]; !ok || om == nil || om.Len() != 0 {
		t.Errorf("the namespace with no map = %v (%v), want an empty map", om, ok)
	}
}

func TestNativeModuleResolveBuildError(t *testing.T) {
	refusal := errors.New("kit: cannot build")
	m := NativeModule{Name: "broken", Build: func(*core.Registry) (core.ModuleDesc, error) {
		return core.ModuleDesc{}, refusal
	}}
	desc, err := m.Resolve(opsReg(t))
	if !errors.Is(err, refusal) {
		t.Fatalf("Resolve = %v, want the builder's refusal", err)
	}
	if desc.Ref != "" || desc.Kind != "" {
		t.Errorf("a refused build is not stamped: Ref %q Kind %q", desc.Ref, desc.Kind)
	}
}

func TestNativeResolver(t *testing.T) {
	shadowed := NativeModule{Name: "kit-test", Build: func(*core.Registry) (core.ModuleDesc, error) {
		return core.ModuleDesc{}, errors.New("the earlier of two modules with one name is not the one resolved")
	}}
	resolve := NativeResolver(shadowed, kitModule())
	desc, err := resolve("kit-test", opsReg(t))
	if err != nil || desc.Ref != "boru:kit-test" {
		t.Fatalf("resolve kit-test = %q, %v", desc.Ref, err)
	}
	_, err = resolve("nope", opsReg(t))
	if err == nil || err.Error() != "unknown native module: boru:nope" {
		t.Fatalf("resolve nope = %v", err)
	}
	var be *core.BoruError
	if errors.As(err, &be) {
		t.Errorf("the refusal carries no code of its own, got %q", be.Code)
	}
	if UnknownNativeModule("x").Error() != "unknown native module: boru:x" {
		t.Errorf("UnknownNativeModule = %q", UnknownNativeModule("x"))
	}
}

// A program imports the module through the resolver and calls its words:
// a wrapper runs as a word of its caller's, so the body a word is handed
// runs on the caller's registry and sees the caller's words.
func TestNativeModuleImported(t *testing.T) {
	r := opsReg(t)
	r.Modules.Resolver = NativeResolver(kitModule())
	r.RegisterNativeFunc(dupWord)
	out, err := w9Run(t, r, `import "boru:kit-test" KitTest.twice 21`)
	if err != nil || len(out) != 1 || core.Canon(out) != "42" {
		t.Fatalf("KitTest.twice 21 = %v (%v), want 42", out, err)
	}
	out, err = w9Run(t, r, `KitTest.apply-to [dup mul] 7`)
	if err != nil || core.Canon(out) != "49" {
		t.Fatalf("KitTest.apply-to [dup mul] 7 = %v (%v), want 49", out, err)
	}
	// The namespace the builder gave no map is bound, and empty.
	out, err = w9Run(t, r, `Empty size`)
	if err != nil || core.Canon(out) != "0" {
		t.Fatalf("Empty size = %v (%v), want 0", out, err)
	}
	if _, err := w9Run(t, r, `import "boru:nope"`); err == nil ||
		err.Error() != "import: unknown native module: boru:nope" {
		t.Fatalf(`import "boru:nope" = %v`, err)
	}
}

func TestModuleHome(t *testing.T) {
	home, err := ModuleHome("boru:kit-test", kitTwice)
	if err != nil {
		t.Fatal(err)
	}
	if home.Types.MintOwner != "boru:kit-test" {
		t.Errorf("MintOwner = %q", home.Types.MintOwner)
	}
	if home.Lookup("twice") == nil {
		t.Error("the home has no twice")
	}
	if home.Lookup("add") != nil {
		t.Error("the home holds its natives and nothing else, but has add")
	}
	if _, err := ModuleHome("boru:kit-test", kitNameless); err == nil ||
		!strings.Contains(err.Error(), "word name cannot be empty") {
		t.Errorf("ModuleHome with a nameless native = %v", err)
	}
}

func TestRegisterNatives(t *testing.T) {
	home, err := ModuleHome("boru:kit-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := RegisterNatives(home, kitTwice, kitApply); err != nil {
		t.Fatal(err)
	}
	if home.Lookup("twice") == nil || home.Lookup("apply-to") == nil {
		t.Error("RegisterNatives left a native out")
	}
	if err := RegisterNatives(home, kitNameless); err == nil {
		t.Error("RegisterNatives accepted a nameless native")
	}
}

// bodyWord is the word a wrapper signature's body names: [Word(name)].
func bodyWord(t *testing.T, sig core.FnSig) string {
	t.Helper()
	impl, ok := sig.Impl.(*core.BoruImpl)
	if !ok || len(impl.Body) != 1 || !core.IsWord(&impl.Body[0]) {
		t.Fatalf("wrapper impl = %#v, want a body of one word", sig.Impl)
	}
	w, _ := core.AsWord(&impl.Body[0])
	return w.Name
}

func TestWrapNative(t *testing.T) {
	home, err := ModuleHome("boru:kit-test", kitApply)
	if err != nil {
		t.Fatal(err)
	}
	withReturnsFn := kitApply
	withReturnsFn.Signatures = []core.Signature{kitApply.Signatures[0]}
	withReturnsFn.Signatures[0].ReturnsFn = core.ReturnsIdentity(1, 0)
	withReturnsFn.Signatures[0].BarrierPos = 1
	fn, ok := core.FnDefCopy(WrapNative(withReturnsFn, home).Data())
	if !ok || fn.Name != "apply-to" || fn.Registry != home || len(fn.Signatures) != 1 {
		t.Fatalf("WrapNative = %+v", fn)
	}
	sig := fn.Signatures[0]
	if bodyWord(t, sig) != "apply-to" {
		t.Errorf("body word = %q", bodyWord(t, sig))
	}
	if len(sig.Params) != 2 || sig.Params[0].Type != core.TList || sig.Params[1].Type != core.TAny || sig.Params[0].Name != "" {
		t.Errorf("params = %+v, want the native's unnamed List, Any", sig.Params)
	}
	if !sig.NoEvalArgs[0] || sig.BarrierPos != 1 || sig.ReturnsFn == nil {
		t.Errorf("NoEvalArgs %v BarrierPos %d ReturnsFn set %v: want the native's own", sig.NoEvalArgs, sig.BarrierPos, sig.ReturnsFn != nil)
	}
	exports := WrapNatives([]core.NativeFunc{kitTwice, kitApply}, home)
	if got := exports.Keys(); len(got) != 2 || got[0] != "twice" || got[1] != "apply-to" {
		t.Errorf("WrapNatives keys = %v", got)
	}
}

func TestWrap(t *testing.T) {
	home, err := ModuleHome("boru:kit-test", kitTwice)
	if err != nil {
		t.Fatal(err)
	}
	v := Wrap("twice", home,
		WrapSig{
			Params:    []core.FnParam{{Type: core.TList}, {Type: core.TMap}, {Type: core.TAny}},
			Returns:   []*core.Type{core.TAny},
			NoEval:    map[int]bool{0: true},
			NoEvalMap: map[int]bool{1: true},
			Quote:     map[int]bool{2: true},
		},
		WrapSig{Params: []core.FnParam{{Type: core.TInteger}}, StackOnly: true},
	)
	fn, _ := core.FnDefCopy(v.Data())
	if fn.Name != "twice" || fn.Registry != home || len(fn.Signatures) != 2 {
		t.Fatalf("Wrap = %+v", fn)
	}
	fwd, stack := fn.Signatures[0], fn.Signatures[1]
	if bodyWord(t, fwd) != "twice" || bodyWord(t, stack) != "twice" {
		t.Error("every signature's body is the word")
	}
	if fwd.BarrierPos != -1 || !fwd.NoEvalArgs[0] || !fwd.NoEvalMapArgs[1] || !fwd.QuoteArgs[2] || len(fwd.Returns) != 1 {
		t.Errorf("forward sig = %+v", fwd)
	}
	if stack.BarrierPos != 0 {
		t.Errorf("a stack-only sig's barrier = %d, want 0", stack.BarrierPos)
	}
	ts := TypeSig([]*core.Type{core.TInteger, core.TString}, core.TBoolean)
	if len(ts.Params) != 2 || ts.Params[1].Type != core.TString || len(ts.Returns) != 1 || ts.Returns[0] != core.TBoolean || ts.StackOnly {
		t.Errorf("TypeSig = %+v", ts)
	}
	typed, _ := core.FnDefCopy(WrapTyped("twice", home, core.TInteger, core.TInteger).Data())
	if len(typed.Signatures) != 1 || typed.Signatures[0].Params[0].Type != core.TInteger ||
		typed.Signatures[0].Returns[0] != core.TInteger || typed.Signatures[0].BarrierPos != -1 {
		t.Errorf("WrapTyped = %+v", typed)
	}
}

func TestNativeDescAndBuildNative(t *testing.T) {
	parent := opsReg(t)
	home, err := ModuleHome("boru:kit-test", kitTwice)
	if err != nil {
		t.Fatal(err)
	}
	a := NativeDesc(parent, "KitTest", home, core.NewOrderedMap())
	b := NativeDesc(parent, "KitTest", home, core.NewOrderedMap())
	if a.Src != home || a.ID == b.ID || a.Exports["KitTest"] == nil || len(a.Exports) != 1 {
		t.Errorf("NativeDesc = Src %p ID %v (then %v) Exports %v", a.Src, a.ID, b.ID, a.Exports)
	}
	if _, err := BuildNative(parent, "boru:kit-test", "KitTest", []core.NativeFunc{kitNameless},
		func(*core.Registry) *core.OrderedMap {
			t.Error("exports is not made for a home that was refused")
			return nil
		}); err == nil {
		t.Error("BuildNative accepted a nameless native")
	}
	desc, err := DelegatingModule(parent, "boru:kit-test", "KitTest", []core.NativeFunc{kitTwice, kitApply})
	if err != nil {
		t.Fatal(err)
	}
	if desc.Src.Types.MintOwner != "boru:kit-test" {
		t.Errorf("the home's owner = %q", desc.Src.Types.MintOwner)
	}
	if got := desc.Exports["KitTest"].Keys(); len(got) != 2 || got[0] != "twice" || got[1] != "apply-to" {
		t.Errorf("DelegatingModule exports = %v", got)
	}
}
