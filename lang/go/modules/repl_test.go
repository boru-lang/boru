package modules

import (
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
)

// boru:repl is praxis's (praxis/go/modules/repl), and its tests are there,
// a session end to end among them. Its body imports boru:net and boru:vm;
// lang offers it on the language its body host lends (body_host.go), and
// those two among its own modules. A program that imports boru:repl alone
// serves on lang's language and closes.
func TestReplOnLangsModules(t *testing.T) {
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.SetParseFunc(parser.Parse)
	InstallResolver(reg)
	program, err := parser.Parse(`import "boru:repl" def ln (Repl.serve {port: 0}) Repl.close ln; "ok"`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := native.NewTop(reg).Run(program)
	if err != nil || native.Canon(out) != "'ok'" {
		t.Errorf("serve and close with boru:repl alone: %s, %v", native.Canon(out), err)
	}
}
