package native

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/describe"
)

// TestMicronLeafTableSync guards the property table of the describe
// package (praxis/go/describe's members.go, which the LSP's member
// completion reads) against drift from the real property resolver, which
// is lang's: every property the table lists for a leaf must be one
// getMicronReturns recognises (not a None miss), and an invented key must
// miss. If a leaf gains or loses a property, this fails until the table is
// updated.
func TestMicronLeafTableSync(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, leaf := range describe.MicronLeafNames() {
		lt := core.Builtin.Lookup("Scalar/Micron/" + leaf)
		if lt == nil {
			t.Fatalf("leaf type Scalar/Micron/%s not registered", leaf)
		}
		carrier := core.NewCarrier(lt)
		for _, m := range describe.MembersOfType(leaf, nil) {
			out := getMicronReturns([]core.Value{core.NewString(m.Name), carrier}, r)
			if len(out) != 1 {
				t.Fatalf("%s.%s: getMicronReturns arity %d", leaf, m.Name, len(out))
			}
			// A real property narrows to a typed OR dynamic carrier; only an
			// unknown key returns a None carrier.
			if out[0].Parent() != nil && out[0].Parent().Equal(core.TNone) {
				t.Errorf("%s.%s is in the table but getMicronReturns reports it unknown (None)", leaf, m.Name)
			}
		}
		// An invented member must miss (→ None), proving the leaf case exists.
		out := getMicronReturns([]core.Value{core.NewString("zzNotAProp"), carrier}, r)
		if !(out[0].Parent() != nil && out[0].Parent().Equal(core.TNone)) {
			t.Errorf("%s: unknown key did not return a None carrier (got %v)", leaf, out[0])
		}
	}
}
