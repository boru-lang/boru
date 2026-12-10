package native

import (
	"bytes"
	"strings"
	"testing"

	parser "github.com/boru-lang/boru/parser/go"
)

// The loop drivers' trace notes: every driver's Describe is what `trace`
// prints for an iteration. The collection words' drivers are pure's, and
// so are their notes' tests (pure/go/loop_drivers_trace_test.go); here
// filter's driver (filter_driver.go) runs under RunTrace and its notes are
// pinned, and the map forms' lambda error arms run beside the lambda forms
// that pass, since `=>`, the lambda sugar, is lang's.

// traceLoop runs src under RunTrace on a registry carrying the
// boru:array-util words bare, returning the canonical result, the trace
// text and the run error.
func traceLoop(t *testing.T, src string) (string, string, error) {
	t.Helper()
	r := arrayTestReg()
	r.SetParseFunc(parser.Parse)
	toks, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	var buf bytes.Buffer
	r.Output = &buf
	res, runErr := RunTrace(r, toks, &buf)
	return Canon(res), buf.String(), runErr
}

// filter's quotation form is a driven loop, as the collection words' are:
// an iteration's note names the element it tests, and a body that fails
// names the element it failed on.
func TestFilterTraceNotes(t *testing.T) {
	got, out, err := traceLoop(t, `filter [0 gt] [1 -2 3]`)
	if err != nil || got != `[1 3]` {
		t.Fatalf("filter [0 gt] = %s / %v, want [1 3]", got, err)
	}
	for _, n := range []string{"loop filter 1/3", "filter 3/3"} {
		if !strings.Contains(out, n) {
			t.Errorf("trace lacks %q:\n%s", n, out)
		}
	}
	if _, _, err := traceLoop(t, `filter [zzz_undef_word_xyz] [1 2]`); err == nil || !strings.Contains(err.Error(), "filter") {
		t.Errorf("filter over a failing body: want an error naming filter, got %v", err)
	}
}

// The map forms' lambda arms report a body error or an empty result under
// the entry's key, each beside the lambda form that runs.
func TestMapLambdaArmsReportTheKey(t *testing.T) {
	errs := map[string]string{
		`for-each ([kv:Any] => [zzz_undef_word_xyz]) {a:1}`:         `for-each: key "a"`,
		`fold ([acc:Any kv:Any] => [acc drop]) {a:1 b:2}`:           `fold: key "b": body produced no result`,
		`scan ([acc:Any kv:Any] => [zzz_undef_word_xyz]) {a:1 b:2}`: `scan: key "b"`,
	}
	for src, want := range errs {
		if _, _, err := traceLoop(t, src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want an error containing %q, got %v", src, want, err)
		}
	}
	oks := map[string]string{
		`for-each ([kv:Any] => [kv]) {a:1}`:          ``,
		`fold ([acc:Any kv:Any] => [acc]) {a:1 b:2}`: `1`,
		`scan ([acc:Any kv:Any] => [acc]) {a:1 b:2}`: `{a:1 b:1}`,
	}
	for src, want := range oks {
		if got, _, err := traceLoop(t, src); err != nil || got != want {
			t.Errorf("%q = %s / %v, want %s", src, got, err, want)
		}
	}
}
