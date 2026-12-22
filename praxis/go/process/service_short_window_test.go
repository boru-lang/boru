package process

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// TestNativeReturnsFnsGuardShortWindow pins NUR332's guard on the Service
// `add` check half, a ReturnsFn the failed-dispatch recovery reached over a
// window shorter than its signature. (`fold`, `outer` and `inner` stranded
// with too few operands panicked the check pass, and `as` and `behave` did
// too; all five are pure's: pure/go/array_test.go, behave_test.go.) The
// check pass no longer hands a short window to a ReturnsFn; the Service
// `add` check half also refuses to index one and answers nothing — its
// guard predates NUR332 and was reached only through the recovery's short
// window, which declaredReturnCarriers now refuses at the source.
func TestNativeReturnsFnsGuardShortWindow(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		args := make([]core.Value, n)
		for i := range args {
			args[i] = core.NewInteger(1)
		}
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Errorf("service add over %d operand(s) panicked: %v", n, rec)
				}
			}()
			if out := serviceAddCheck(args, r); len(out) != 0 {
				t.Errorf("service add over %d operand(s) = %#v, want nothing", n, out)
			}
		}()
	}
}
