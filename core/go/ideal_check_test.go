package core

import "testing"

// CheckIdealInstantiate runs, in check mode, the check-mode mirror of the
// kind that claims the make target: with the target as written, the
// source and the position. The kind is found after a type literal is
// resolved to the body it was declared with, and found whether enabled or
// not. Outside check mode, for a target no kind claims, and for a kind
// with no mirror, nothing runs.
func TestCheckIdealInstantiate(t *testing.T) {
	r := newTestRegistry(t)
	node := r.Types.MintType("ProbeKind", TScalar)
	target := NewTypeLiteral(node)
	body := NewString("probe-body")
	target.SetTypeBody(body)

	type call struct {
		target, src Value
		pos         SrcPos
	}
	var calls []call
	r.Ideals.Register(&Ideal{
		Name:    "Probe",
		Enabled: true,
		Accepts: func(v Value) bool {
			s, err := AsString(v)
			return err == nil && s == "probe-body"
		},
		CheckInstantiate: func(_ *Registry, typ, data Value, pos SrcPos) {
			calls = append(calls, call{typ, data, pos})
		},
	})
	src := NewString("src")
	site := SrcPos{Row: 4, Col: 2}

	CheckIdealInstantiate(nil, target, src, site)
	CheckIdealInstantiate(r, target, src, site)
	if len(calls) != 0 {
		t.Fatalf("the mirror ran outside check mode: %d calls", len(calls))
	}

	defer r.Check.Begin()()
	CheckIdealInstantiate(r, target, src, site)
	if len(calls) != 1 {
		t.Fatalf("the mirror ran %d times, want 1", len(calls))
	}
	if got := calls[0]; IDOf(&got.target) != IDOf(&target) || IDOf(&got.src) != IDOf(&src) || got.pos != site {
		t.Errorf("the mirror was given (%s, %s, %v), want the target as written, the source and the site",
			got.target.String(), got.src.String(), got.pos)
	}

	// A target no kind claims, and one the kernel's Record kind claims —
	// a kind with no mirror.
	CheckIdealInstantiate(r, NewTypeLiteral(TInteger), src, site)
	CheckIdealInstantiate(r, NewTypeLiteral(TRecord), src, site)
	if len(calls) != 1 {
		t.Errorf("a mirror ran for a target its kind does not claim: %d calls", len(calls))
	}

	// A disabled kind still claims its target, as the run's refusal names it.
	r.Ideals.Get("Probe").Enabled = false
	CheckIdealInstantiate(r, target, src, site)
	if len(calls) != 2 {
		t.Errorf("a disabled kind's mirror did not run: %d calls", len(calls))
	}
}
