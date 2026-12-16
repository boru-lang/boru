package modules

import (
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
)

// w9TestHandler extracts a named test-module native handler (sig 0) for a
// white-box call that bypasses the compiler so the interpreter arms run.
func w9TestHandler(t *testing.T, parent *native.Registry, word string) native.Handler {
	t.Helper()
	for _, nf := range testNatives(parent) {
		if nf.Name == word {
			return nf.Signatures[0].DispatchHandler()
		}
	}
	t.Fatalf("test native %q not found", word)
	return nil
}

// --- test.go interpreter-path body compile failures --------------------------------

// TestW9TestBodyInterpreterRefusals drives the interpreter-path
// RequireConcreteList rejections of Test.describe (251), Test.test (303) and
// Assert.throws (447) by invoking the handlers directly with a type-literal
// List (the compiler never runs, so the closure arm is bypassed).
func TestW9TestBodyInterpreterRefusals(t *testing.T) {
	parent := mcovReg(t)
	litL := native.NewTypeLiteral(native.TList)

	if _, err := w9TestHandler(t, parent, "test-describe")(
		[]native.Value{native.NewString("g"), litL}, nil, nil, parent); err == nil {
		t.Error("Test.describe interpreter path: non-concrete body should error")
	}
	if _, err := w9TestHandler(t, parent, "test-test")(
		[]native.Value{native.NewString("n"), litL}, nil, nil, parent); err == nil {
		t.Error("Test.test interpreter path: non-concrete body should error")
	}
	if _, err := w9TestHandler(t, parent, "assert-throws")(
		[]native.Value{litL}, nil, nil, parent); err == nil {
		t.Error("Assert.throws interpreter path: non-concrete body should error")
	}
}

// TestW9TestRecordPathAndSkip drives test-record's path-collection loop
// (537-540) and its check-mode side-effect suppression (526).
func TestW9TestRecordPathAndSkip(t *testing.T) {
	parent := mcovReg(t)
	h := w9TestHandler(t, parent, "test-record")
	pathList := native.NewList([]native.Value{native.NewString("group"), native.NewString("sub")})
	args := []native.Value{
		native.NewString("case"), pathList, native.NewBoolean(false),
		native.NewNone(), native.NewNone(), native.NewNone(), native.NewInteger(3),
	}

	// 537-540: normal (non-check) record with a two-element path list.
	if _, err := h(args, nil, nil, parent); err != nil {
		t.Fatalf("test-record: %v", err)
	}

	// 526-528: check mode suppresses the side-effecting write.
	restore := parent.Check.Begin()
	defer restore()
	if !parent.Check.SkipsSideEffect() {
		t.Fatal("expected check mode to skip side effects")
	}
	if _, err := h(args, nil, nil, parent); err != nil {
		t.Fatalf("test-record (check mode): %v", err)
	}
}

// TestW9ReportSkipsNonMapResult drives report()'s non-map result skip
// (test.go:1176): a value appended to the run.results that AsMap declines.
func TestW9ReportSkipsNonMapResult(t *testing.T) {
	parent := mcovReg(t)
	run := activeRun(parent)
	run.mu.Lock()
	run.results = append(run.results, native.NewInteger(0)) // not a map
	run.mu.Unlock()
	_ = run.report() // must not panic; the non-map entry is skipped
}
