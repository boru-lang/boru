package process

// The check-mode halves of the words (their ReturnsFns), as the kernel's
// check mode runs them: each program runs in check mode on a registry of its
// own, and the test reads what the pass recorded. The full check pass (the
// check module's analysis and its rescue of excused diagnostics) runs these
// halves too, in test/go/langspec and lang/go.

import (
	"strings"
	"testing"

	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// checkRun runs src in check mode on a registry of its own and answers
// what the pass recorded: its diagnostics and the reads it noted as a
// binding slot's.
func checkRun(t *testing.T, src string) ([]core.CheckDiagnostic, map[core.SlotRead]bool) {
	t.Helper()
	r := seam5Reg(t)
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	end := r.Check.Begin()
	_, err = core.NewTop(r).Run(program)
	diags, reads := r.Check.Diagnostics, r.Check.SlotBoundReads
	end()
	if err != nil {
		t.Fatalf("%s: check mode refused it: %v", src, err)
	}
	return diags, reads
}

// patrunErrors is the patrun_error diagnostics among diags.
func patrunErrors(diags []core.CheckDiagnostic) []core.CheckDiagnostic {
	var out []core.CheckDiagnostic
	for _, d := range diags {
		if d.Code == "patrun_error" {
			out = append(out, d)
		}
	}
	return out
}

// A typed table's `add` of a value the pass can prove is not the declared
// type is the runtime's refusal, found before the run — at the value.
func TestPatrunAddCheckFlagsAProvenWrongValue(t *testing.T) {
	const src = `def r (patrun String)  add {a:1} 5 r`
	got := patrunErrors(func() []core.CheckDiagnostic { d, _ := checkRun(t, src); return d }())
	if len(got) != 1 || got[0].Detail != "add: value must be a String, got Integer" ||
		got[0].Col != strings.Index(src, "5 r")+1 || !got[0].RuntimeMirror {
		t.Fatalf("diagnostics = %+v, want the one refusal at the value", got)
	}
	// A value of the declared type, and one the pass cannot prove, are not
	// flagged.
	for _, ok := range []string{
		`def r (patrun String)  add {a:1} "A" r`,
		`def r (patrun String)  def f fn [[v:Any] [] [ add {a:1} v r ]]`,
		`def r (patrun Any)  add {a:1} 5 r`,
	} {
		if d, _ := checkRun(t, ok); len(patrunErrors(d)) != 0 {
			t.Errorf("%s: flagged %+v", ok, patrunErrors(d))
		}
	}
}

// `find` on a table the pass has no shape for answers any value, as a value
// the pass cannot model does; the check pass's recovery asks it over
// whatever operands the call had.
func TestPatrunFindCheckWithoutAShape(t *testing.T) {
	r := seam5Reg(t)
	for name, args := range map[string][]core.Value{
		"no operands":    nil,
		"one operand":    {core.NewMap(core.NewOrderedMap())},
		"no table":       {core.NewMap(core.NewOrderedMap()), core.NewInteger(1)},
		"no store shape": {core.NewMap(core.NewOrderedMap()), core.NewCarrier(content.TPatrun)},
	} {
		out := patrunFindReturns(args, r)
		if len(out) != 1 || !out[0].Carrier() || !core.IsDynamic(&out[0]) || !out[0].Parent().Equal(core.TAny) {
			t.Errorf("%s: find answered %v, want a dynamic Any", name, out)
		}
	}
	if out := patrunFindReturns(nil, nil); len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Errorf("without a registry: find answered %v, want a dynamic Any", out)
	}
}

// A service handler's reads of a name its pattern's binding slot binds are
// the slot's: the run binds the name around the handler. Its check half
// notes each such read, by name and position, for the check pass to excuse
// (NUR064); it notes no read of a name no slot binds, and nothing for a
// pattern with no slots.
func TestServiceAddCheckNotesSlotReads(t *testing.T) {
	const src = `def s (service {}) add {op:"create" text:String} ([req:Map state:Any] => [ text texx ]) s`
	_, reads := checkRun(t, src)
	want := core.SlotRead{Name: "text", Row: 1, Col: strings.Index(src, "text texx") + 1}
	if len(reads) != 1 || !reads[want] {
		t.Fatalf("noted %v, want only %v", reads, want)
	}
	// A handler with several signatures has each one's reads noted.
	const two = `def s (service {}) add {op:"create" text:String} (fn [[req:Map state:Any] [Any] [ text ] [req:Map state:Any prior:Any] [Any] [ text ]]) s`
	if _, reads := checkRun(t, two); len(reads) != 2 {
		t.Errorf("a handler of two signatures: noted %v, want 2 reads", reads)
	}
	for _, none := range []string{
		`def s (service {}) add {op:"create"} ([req:Map state:Any] => [ text ]) s`,
		`def s (service {}) add {op:"create" text:"plain"} ([req:Map state:Any] => [ text ]) s`,
	} {
		if _, reads := checkRun(t, none); len(reads) != 0 {
			t.Errorf("%s: noted %v, want none", none, reads)
		}
	}
}
