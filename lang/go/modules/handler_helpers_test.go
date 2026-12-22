package modules

import (
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
)

// The helpers the module suites share for driving a native's handlers
// directly. They lived with the boru:time-util suite, which moved to
// praxis/go/modules/timeutil with the module; that package carries its
// own copies.

// w4Handler invokes the idx-th signature's Go handler directly, asserting it
// never panics (ADR-005: bad args are errors, not crashes).
func w4Handler(t *testing.T, n native.NativeFunc, idx int, r *native.Registry, args ...native.Value) ([]native.Value, error) {
	t.Helper()
	var out []native.Value
	var err error
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				t.Fatalf("%s sig %d panicked: %v", n.Name, idx, rec)
			}
		}()
		h := n.Signatures[idx].DispatchHandler()
		if h == nil {
			t.Fatalf("%s sig %d has no Go handler", n.Name, idx)
		}
		out, err = h(args, nil, nil, r)
	}()
	return out, err
}

// findNativeWave3 returns the named NativeFunc from a module natives slice.
func findNativeWave3(t *testing.T, natives []native.NativeFunc, name string) native.NativeFunc {
	t.Helper()
	for _, n := range natives {
		if n.Name == name {
			return n
		}
	}
	t.Fatalf("native %q not found", name)
	return native.NativeFunc{}
}
