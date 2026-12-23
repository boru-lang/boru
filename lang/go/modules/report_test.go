package modules

import (
	"strings"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
)

// reportRegistry returns a registry with the language's boru:report
// (pure/go/modules) installed as defs, as `import "boru:report"` would.
// The module's own words are tested where it lives (pure/go/modules).
func reportRegistry(t *testing.T) *native.Registry {
	t.Helper()
	r, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	m, ok := find("report")
	if !ok {
		t.Fatal("the language offers no boru:report")
	}
	desc, err := m.Build(r)
	if err != nil {
		t.Fatal(err)
	}
	for name, exp := range desc.Exports {
		r.Defs.Push(name, native.NewMap(exp))
	}
	return r
}

func runReportBoru(t *testing.T, r *native.Registry, src string) []native.Value {
	t.Helper()
	values, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, err := native.NewTop(r).Run(values)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return out
}

// boru:test's results table renders through boru:report: the two modules
// meet in lang's language, which offers both (boru:test from
// praxis/go/modules/test, InstallTestExports; boru:report from
// pure/go/modules).
func TestResultsThroughReport(t *testing.T) {
	r := reportRegistry(t)
	if err := InstallTestExports(r); err != nil {
		t.Fatal(err)
	}
	runReportBoru(t, r, `
		Test.test "ok" [1 1 Assert.equal]
		Test.test "bad" [1 2 Assert.equal]
	`)
	result := runReportBoru(t, r, `Test.results Report.value`)
	s, _ := native.AsString(result[0])
	if !strings.Contains(s, "name") || !strings.Contains(s, "ok") || !strings.Contains(s, "bad") {
		t.Errorf("results table missing expected columns or rows:\n%s", s)
	}
}
