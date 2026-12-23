package test

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	pure "github.com/boru-lang/boru/pure/go"
)

// calc is a module written in boru whose home is a coverage source
// (bodymod.Module.Cover): a coverage run reports its body's rows as the
// importing program executes them. Its executable rows are 2, 3, 4, 5, 7,
// 8 and 10 — a row of `]]` holds no word, and a list of numbers (primes)
// holds none either. minus is defined and never called, so its body's row,
// 8, is the one a run that calls plus leaves uncovered.
var calc = &bodymod.Module{
	Name:  "calc",
	Cover: true,
	Body: `
def offset 40
def primes [2 3 5]
def plus fn [[n:Integer] [Integer] [
  offset add n
]]
def minus fn [[n:Integer] [Integer] [
  offset sub n
]]
export "Calc" {plus: plus/v minus: minus/v primes: primes}
`,
}

// coverRun runs src on a registry of the language that offers boru:test
// and boru:calc to import.
func coverRun(t *testing.T, src string) ([]core.Value, error) {
	t.Helper()
	r := newLanguage(t)
	r.Modules.Resolver = pure.NativeResolver(testModule, pure.NativeModule{
		Name:  calc.Name,
		Build: func(parent *core.Registry) (core.ModuleDesc, error) { return calc.Build(host(), parent) },
	})
	vals, perr := parser.Parse(src)
	if perr != nil {
		t.Fatalf("parse: %v", perr)
	}
	return core.NewTop(r).Run(vals)
}

// Test.cover [body] records the rows the module-under-test executes; Test.coverage
// reports {covered,total,percent,uncovered} against the module's denominator.
func TestCoverAPIEndToEnd(t *testing.T) {
	// The module-under-test is imported INSIDE Test.cover so its module-load
	// def lines are counted alongside the runtime execution its ops drive.
	out, err := coverRun(t, `
import "boru:test"
Test.cover [
  import "boru:calc"
  Calc.plus 2 drop
]
Test.coverage "boru:calc"`)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 result (the report), got %d: %v", len(out), out)
	}
	rep, rerr := core.AsMap(out[0])
	if rerr != nil || !core.IsConcrete(&out[0]) {
		t.Fatalf("report is not a map: %v", out[0])
	}
	get := func(k string) core.Value { v, _ := rep.Get(k); return v }
	total, _ := addrOf(get("total")).AsConcreteInteger()
	covered, _ := addrOf(get("covered")).AsConcreteInteger()
	pct, _ := addrOf(get("percent")).AsConcreteFloat()
	if total != 7 || covered != 6 {
		t.Fatalf("covered %d of %d rows, want 6 of 7 (rows 2-5, 7 and 10 run; 8 does not)", covered, total)
	}
	if want := 600.0 / 7; pct != want {
		t.Fatalf("percent = %v, want %v", pct, want)
	}
	// uncovered lists the rows that did not run: minus's body.
	if got := core.Canon([]core.Value{get("uncovered")}); got != "[8]" {
		t.Fatalf("uncovered = %s, want [8]", got)
	}
}

// Test.coverage on an unregistered id raises test_cover_no_source.
func TestCoverAPINoSource(t *testing.T) {
	_, err := coverRun(t, `import "boru:test"  Test.coverage "boru:nonesuch"`)
	if err == nil {
		t.Fatalf("expected an error for an unregistered coverage id")
	}
	if got := err.Error(); !contains(got, "test_cover_no_source") {
		t.Fatalf("error = %q, want test_cover_no_source", got)
	}
}

// CoverageFor + ArmCoverageCollector are the Go seams the `boru test --coverage`
// runner uses: an unregistered id reports ok=false; a registered source reports
// covered/total against the rows the armed collector recorded.
func TestCoverageForAPI(t *testing.T) {
	r, err := language()
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)

	if _, _, ok := CoverageFor(r, "nope"); ok {
		t.Fatal("unregistered id must report ok=false")
	}

	// A 2-executable-row source; arm the collector, record one row, report.
	r.RegisterCoverSource("m", "def a 1\ndef b 2\n")
	disarm := ArmCoverageCollector(r)
	defer disarm()
	activeCover(r).record("m", 1)

	covered, uncovered, ok := CoverageFor(r, "m")
	if !ok {
		t.Fatal("registered id must report ok=true")
	}
	// Row 1 was recorded (covered), so row 2 is the sole uncovered line.
	if len(covered) != 1 || covered[0] != 1 {
		t.Fatalf("covered = %v, want [1]", covered)
	}
	if len(uncovered) != 1 || uncovered[0] != 2 {
		t.Fatalf("uncovered = %v, want [2]", uncovered)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
