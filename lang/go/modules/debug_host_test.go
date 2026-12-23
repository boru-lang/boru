package modules

import (
	"errors"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
)

// boru:debug on the language (debugModule): Debug.disasm compiles its body
// on a default registry of the language's, asked for at each call — so a
// seam set after the module is installed reaches it, and the seam's
// failure is the word's. The module itself is tested where it lives
// (praxis/go/modules/debug); Debug.modules lists the language's modules
// (TestScryListsTheLanguagesModules).
func TestDebugDisasmOnTheLanguage(t *testing.T) {
	r := pcovReg(t)
	if err := InstallDebugExports(r); err != nil {
		t.Fatal(err)
	}
	vals, err := parser.Parse(`Debug.disasm [ 1 add 2 ]`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := native.NewTop(r).Run(vals)
	if err != nil || len(out) != 1 || out[0].String() != `'1 2 add'` {
		t.Fatalf("Debug.disasm on the language: %v / %v, want '1 2 add'", out, err)
	}
	seam6dFailRegistryAfter(t, 0)
	if err := pcovErr(t, r, `Debug.disasm [ 1 add 2 ]`); !errors.Is(err, errSeam6D) {
		t.Errorf("Debug.disasm when the language cannot build its registry: %v, want the seam's error", err)
	}
}
