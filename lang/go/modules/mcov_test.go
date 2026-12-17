package modules

import (
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
)

// The registry, run and value helpers lang's module tests share. They
// were boru:minilang's tests', which moved with the module to
// pure/query/go/modules, where that module's tests have copies of their
// own.

// mcovReg builds a registry with the module resolver wired.
func mcovReg(t *testing.T) *native.Registry {
	t.Helper()
	r, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	InstallResolver(r)
	return r
}

func mcovRun(t *testing.T, r *native.Registry, src string) []native.Value {
	t.Helper()
	vals, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, err := native.NewTop(r).Run(vals)
	if err != nil {
		t.Fatalf("run: %v\n--- src ---\n%s", err, src)
	}
	return out
}

func mcovErr(t *testing.T, r *native.Registry, src string) error {
	t.Helper()
	vals, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	_, rerr := native.NewTop(r).Run(vals)
	return rerr
}

// s7bMap returns an empty concrete opts map.
func s7bMap() native.Value { return native.NewMap(native.NewOrderedMap()) }

// mcovFilterFn builds a Function value with the standard 3-param filter
// signature (src, opts, subject).
func mcovFilterFn() native.Value {
	return native.NewFunction(native.FnDefInfo{
		Name: "covfn",
		Signatures: []native.FnSig{{
			Params: []native.FnParam{
				{Type: native.TString}, {Type: native.TMap}, {Type: native.TString},
			},
		}},
	})
}
