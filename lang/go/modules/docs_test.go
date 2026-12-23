package modules

import (
	"sort"
	"strings"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/describe"
)

// TestModuleExportDocs asserts that every native-module FUNCTION export has a
// one-line Doc (sourced from its module's own Docs, and stamped by
// pure.NativeModule.Resolve). It also pins
// the provenance: each function export gets its Module (import id) and
// Export (namespace) stamped. This keeps the doc table from falling behind
// the export set — a new export without a doc fails here, the describe-DX
// analogue of the ADR-003 spec-coverage guard.
//
// Type exports (capitalised names) are not functions and are
// intentionally not required to carry a Doc.
func TestModuleExportDocs(t *testing.T) {
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	reg.SetParseFunc(parser.Parse) // boru modules parse their source on import
	InstallResolver(reg)           // boru:repl's boru preamble imports boru:net / boru:vm

	var missing []string
	names := Names()
	sort.Strings(names)
	for _, name := range names {
		desc, derr := Resolve(name, reg)
		if derr != nil {
			t.Fatalf("resolve module %q: %v", name, derr)
		}
		nss := make([]string, 0, len(desc.Exports))
		for ns := range desc.Exports {
			nss = append(nss, ns)
		}
		sort.Strings(nss)
		for _, ns := range nss {
			om := desc.Exports[ns]
			for _, key := range om.Keys() {
				v, _ := om.Get(key)
				fn, ok := describe.FnDefFromValue(v)
				if !ok {
					continue // type export or non-function value
				}
				qualified := ns + "." + key
				if fn.Module != desc.Ref {
					t.Errorf("%s: Module = %q, want %q", qualified, fn.Module, desc.Ref)
				}
				if fn.Export != ns {
					t.Errorf("%s: Export = %q, want %q", qualified, fn.Export, ns)
				}
				if fn.Doc == "" {
					missing = append(missing, qualified)
				}
			}
		}
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("%d native-module function export(s) have no Doc summary. "+
			"Add an entry per word to the module's own Docs, where it lives "+
			"(pure/go/modules, praxis/go/modules, praxis/sdk/go/model, …):\n  %s",
			len(missing), join(missing))
	}
}

// Authored examples must actually REPLACE the generated permutations in
// the rendered output, for both the qualified-name path (an imported
// namespace) and the module-path path (describe "boru:net:fetch"). This is
// the behaviour the whole registry exists to produce.
func TestDescribeUsesAuthoredExamples(t *testing.T) {
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	reg.SetParseFunc(parser.Parse)
	InstallResolver(reg)

	var b strings.Builder
	describe.Name(reg, &b, "boru:net:fetch")
	out := b.String()
	if !strings.Contains(out, `Net.fetch "https://api.example.com/v1/orders"`) {
		t.Errorf("describe did not show the authored fetch examples:\n%s", out)
	}
	// The generated permutation for fetch's [String Map] sig. Its
	// presence would mean the authored lines did not take precedence.
	if strings.Contains(out, "Net.fetch 'a' {a:1,b:2}") {
		t.Errorf("the generated permutations survived alongside authored examples:\n%s", out)
	}

	// An export with no authored examples keeps the generated ones —
	// opt-in, not a silent loss of the existing output.
	b.Reset()
	describe.Name(reg, &b, "boru:array-util:reshape")
	if got := b.String(); !strings.Contains(got, ";#") {
		t.Errorf("an export without authored examples lost its generated ones:\n%s", got)
	}
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += "\n  "
		}
		out += v
	}
	return out
}
