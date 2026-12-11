package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

func TestSeam6C2ModuleGetArms(t *testing.T) {
	// Not a module value at all.
	if _, ok := moduleGet(core.NewInteger(1), "kind"); ok {
		t.Fatal("integer must not answer module fields")
	}
	inst := core.NewModuleInstance(core.ModuleDesc{})
	// Kind defaults to inline.
	kind, ok := moduleGet(inst, "kind")
	if !ok {
		t.Fatal("kind must resolve")
	}
	if s, _ := core.AsString(kind); s != "inline" {
		t.Fatalf("empty kind must default to inline, got %v", kind)
	}
	// Unknown key.
	if _, ok := moduleGet(inst, "nope"); ok {
		t.Fatal("unknown key must not resolve")
	}
}

func TestSeam6C2ModuleInstGetReturnsArms(t *testing.T) {
	// Wrong arity: dynamic Any.
	out := moduleInstGetReturns([]core.Value{core.NewString("kind")}, nil)
	if len(out) != 1 || !out[0].Parent().ConformsTo(core.TAny) {
		t.Fatalf("expected dynamic Any for wrong arity, got %v", out)
	}
	// Unknown key on a concrete pair: dynamic Any.
	inst := core.NewModuleInstance(core.ModuleDesc{Kind: "file"})
	out = moduleInstGetReturns([]core.Value{core.NewString("nope"), inst}, nil)
	if len(out) != 1 || !out[0].Parent().ConformsTo(core.TAny) {
		t.Fatalf("expected dynamic Any for unknown key, got %v", out)
	}
	// Positive pairs: closed fields keep their types.
	out = moduleInstGetReturns([]core.Value{core.NewString("kind"), inst}, nil)
	if len(out) != 1 || !out[0].Parent().ConformsTo(core.TString) {
		t.Fatalf("expected String carrier for kind, got %v", out)
	}
	out = moduleInstGetReturns([]core.Value{core.NewString("exports"), inst}, nil)
	if len(out) != 1 || !out[0].Parent().ConformsTo(core.TList) {
		t.Fatalf("expected List carrier for exports, got %v", out)
	}
}

func TestSeam6C2ModuleNSSyntheticAndMiss(t *testing.T) {
	r := opsReg(t)
	fields := core.NewOrderedMap()
	fields.Set("a", core.NewInteger(1))
	// What import binds for the export E: a map of its fields with the
	// module-namespace facet.
	ns := core.WithModuleNS(core.NewMap(fields), "E", core.NewModuleInstance(core.ModuleDesc{Ref: "m"}))
	// Synthetics answer through the shared map handlers' hook…
	if v, ok := moduleNSGetSynthetic(ns, "$name"); !ok {
		t.Fatal("$name must resolve via the synthetic hook")
	} else if s, _ := core.AsString(v); s != "E" {
		t.Fatalf("expected E, got %v", v)
	}
	// …while plain keys and non-namespaces fall through to the map read.
	if _, ok := moduleNSGetSynthetic(ns, "a"); ok {
		t.Fatal("a plain export key must fall through to the map read")
	}
	if _, ok := moduleNSGetSynthetic(core.NewInteger(1), "$name"); ok {
		t.Fatal("a non-namespace must not answer synthetics")
	}
	// The strict-miss error carries the module wording + the export keys.
	err := moduleNSGetrMiss(r, ns, "zz", core.SrcPos{})
	if err == nil || !strings.Contains(err.Error(), `export "zz" not found in module`) {
		t.Fatalf("expected the module-flavored miss, got %v", err)
	}
}

func TestSeam6C2ModuleInstHandlers(t *testing.T) {
	r := opsReg(t)
	lit := core.NewTypeLiteral(core.TModule)
	if _, err := getModuleInstHandler([]core.Value{core.NewString("kind"), lit}, nil, nil, r); err == nil {
		t.Fatal("get on a Module type literal must error")
	}
	if _, err := getrModuleInstHandler([]core.Value{core.NewString("kind"), lit}, nil, nil, r); err == nil {
		t.Fatal("getr on a Module type literal must error")
	}

	inst := core.NewModuleInstance(core.ModuleDesc{Kind: "file", Ref: "m"})
	// get: unknown key answers None.
	out, err := getModuleInstHandler([]core.Value{core.NewString("nope"), inst}, nil, nil, r)
	if err != nil || len(out) != 1 || !core.IsNoneShape(out[0]) {
		t.Fatalf("expected None for unknown key, got %v / %v", out, err)
	}
	// getr: known key answers the field.
	out, err = getrModuleInstHandler([]core.Value{core.NewString("kind"), inst}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("expected kind value, got %v / %v", out, err)
	}
	if s, _ := core.AsString(out[0]); s != "file" {
		t.Fatalf("expected file, got %v", out[0])
	}
	// getr: unknown key raises not_found.
	_, err = getrModuleInstHandler([]core.Value{core.NewString("nope"), inst}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "not found in Module") {
		t.Fatalf("expected not_found, got %v", err)
	}
}

// The macro words find a kind through the module namespace bound in
// scope: an unbound name and a binding that is no namespace answer
// nothing, a namespace answers its exports and no others.
func TestSeam6C2ModuleNamespaceBoundAndExport(t *testing.T) {
	r := opsReg(t)
	// Unbound name.
	if moduleNamespaceBound(r, "Nope") {
		t.Fatal("unbound name must not report a namespace")
	}
	if _, ok := moduleNamespaceExport(r, "Nope", "x"); ok {
		t.Fatal("unbound name must answer no exports")
	}
	// Bound, but not a namespace.
	r.Defs.Push("NotNS", core.NewInteger(5))
	if moduleNamespaceBound(r, "NotNS") {
		t.Fatal("a non-namespace binding must not report a namespace")
	}
	if _, ok := moduleNamespaceExport(r, "NotNS", "x"); ok {
		t.Fatal("a non-namespace binding must answer no exports")
	}
	// Bound namespace: present and missing exports.
	fields := core.NewOrderedMap()
	fields.Set("x", core.NewInteger(7))
	r.Defs.Push("NS", testModuleNamespace("NS", fields, core.Value{}))
	if !moduleNamespaceBound(r, "NS") {
		t.Fatal("a bound namespace must report true")
	}
	if v, ok := moduleNamespaceExport(r, "NS", "x"); !ok {
		t.Fatal("export x must resolve")
	} else if n, _ := core.AsInteger(v); n != 7 {
		t.Fatalf("expected 7, got %v", v)
	}
	if _, ok := moduleNamespaceExport(r, "NS", "y"); ok {
		t.Fatal("a missing export must not resolve")
	}
}
