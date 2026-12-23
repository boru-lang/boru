package modules

// The modules' own recursive walkers of a value count its depth on the
// kernel's bound (core.ValueWalk): the formatter's doc and tree, and a
// tensor's nested lists and its list view (the shape census and the deps
// walk of the self-knowledge words are tested where their constructor
// lives, pure/go/modules; Debug.sizeof's where boru:debug lives,
// praxis/go/modules/debug; the subjects of the jp / jq / sp /
// xp queries where
// boru:minilang lives, pure/query/go/modules; a grammar's declarative maps
// where boru:parse lives, pure/format/go/grammar; the check pass's fold
// test for a pure parser where boru:parselang lives,
// pure/format/go/modules; and the TUI's focus order and a vault backend's
// result where boru:tui and boru:vault live, praxis/go/modules/tui and
// vault). Each meets a value nested past core.MaxValueDepth, or one that
// holds itself, and stops: a word whose answer is the walk refuses it
// (`evaluation_limit`), and a test that answers a yes or a no answers the
// careful way. Before the count a value that holds itself ran each walk
// until the Go stack ran out, which ends the process (NUR535).

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
)

// isRefusal reports err is the refusal of a value past the bound, as the
// engine raises it.
func isRefusal(err error) bool {
	return err != nil && (core.IsValueTooDeep(err) || strings.Contains(err.Error(), "evaluation_limit"))
}

// depthNestList is the integer 1 inside levels lists: a value whose
// integer is levels deep.
func depthNestList(levels int) native.Value {
	v := native.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = native.NewList([]native.Value{v})
	}
	return v
}

// depthRefused runs src and asserts the run is refused.
func depthRefused(t *testing.T, src string) {
	t.Helper()
	if err := pcovErr(t, pcovReg(t), src); !isRefusal(err) {
		t.Fatalf("%s\n: %v, want the refusal", src, err)
	}
}

// Debug.sizeof and the shape census (Debug.shape, Scry.shape) refuse a
// value that holds itself, through the whole language. The walks
// themselves are tested where the modules live (praxis/go/modules/debug,
// TestSizeofDepth; pure/go/modules, TestScryShapeDepth).
func TestDebugWalksDepth(t *testing.T) {
	for _, src := range []string{
		`import "boru:debug" def m (flex {}) m set 'self' m drop Debug.sizeof m`,
		`import "boru:debug" def m (flex {}) m set 'self' m drop Debug.shape m`,
		`import "boru:scry" def m (flex {}) m set 'self' m drop Scry.shape m`,
	} {
		depthRefused(t, src)
	}
}

// Fmt.render refuses a doc that holds itself, and Fmt.tree source nested
// past the bound, through the whole language. The walks themselves are
// tested where the module lives (pure/go/modules, TestFmtRenderDepth and
// TestFmtTreeDepth).
func TestFmtDepth(t *testing.T) {
	depthRefused(t, `import "boru:fmt" def d (flex {fmt:'group'}) d set 'body' d drop Fmt.render 80 d`)
	depthRefused(t, `import "boru:fmt" Fmt.tree "`+strings.Repeat("[", 6000)+strings.Repeat("]", 6000)+`"`)
}

// make Tensor refuses a list that holds itself, and convert raises the
// refusal of a tensor ranked past the bound as it is, through the whole
// language. The walks themselves are tested where the module lives
// (pure/go/modules, TestTensorDepth).
func TestTensorDepth(t *testing.T) {
	r := pcovReg(t)
	depthRefused(t, `import "boru:matrix-util" def l (flex []) push l l drop make MatrixUtil.Tensor l`)
	err := pcovErr(t, r, `import "boru:matrix-util" def ones (each [drop 1] (range 0 10001))
convert List (make MatrixUtil.Tensor {shape: ones data: [5]})`)
	if !isRefusal(err) || strings.Contains(err.Error(), "convert_error") {
		t.Fatalf("convert List of a tensor ranked past the bound: %v, want the refusal as it is", err)
	}
}
