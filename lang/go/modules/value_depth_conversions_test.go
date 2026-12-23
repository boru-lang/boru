package modules

// A module that hands a value to Go code as Go data, where that data is
// what the module acts on — a sandbox's policy, a model's args — converts
// it with the form that refuses a value nested past core.MaxValueDepth, or
// one that holds itself (`evaluation_limit`). The lenient form gives one
// marker in the value's place, and a module that used it acted on the
// marker: Vm.run-with read a policy that held such a value as an empty
// policy, which allows every word (NUR535). (A custom grammar's token,
// node and result are tested where boru:parse lives,
// pure/format/go/grammar; a body on the wire, a vault option, a TUI frame
// and a sandbox's policy where boru:net, boru:vault, boru:tui and boru:vm
// live, in praxis/go/modules/net, vault, tui and vm.)

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
)

// depthSelfMap is a flex map that holds itself under "self".
func depthSelfMap() native.Value {
	om := native.NewOrderedMap()
	self := native.NewFlexMap(om)
	om.Set("self", self)
	return self
}

// isRefusal reports err is the refusal of a value past the bound, as the
// engine raises it.
func isRefusal(err error) bool {
	return err != nil && (core.IsValueTooDeep(err) || strings.Contains(err.Error(), "evaluation_limit"))
}

// A model's args are handed to the build as Go data: args that hold
// themselves are refused, not dropped.
func TestModelNewRefusesArgsPastTheBound(t *testing.T) {
	r := pcovReg(t)
	if err := pcovErr(t, r, `import "boru:model" Model.new {src:'x: 1' args:{k:1}}`); err != nil {
		t.Fatalf("Model.new with args: %v", err)
	}
	err := pcovErr(t, r, `import "boru:model" def a (flex {}) a set 'self' a drop Model.new {src:'x: 1' args:a}`)
	if !isRefusal(err) {
		t.Fatalf("Model.new with args that hold themselves: %v, want the refusal", err)
	}
}
