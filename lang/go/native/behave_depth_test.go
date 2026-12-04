package native

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// A `behave` wrapper is a Behavior from outside the kernel, and a walk
// calls a Behavior it cannot read with a count of its own. So the wrapper
// says what it does: its Format and Equal are the Behavior beneath it's,
// wherever no canon body runs (core.FormatDelegating, core.EqualDelegating),
// and a canon body refused at the bound is the walk's refusal, not text
// (core.StrictFormatter) — NUR535. The programs that ended the process are
// rows of lang/spec/edge-containers-2.tsv; these pin each arm.

func TestBehaveWrapperNamesWhatItDelegatesTo(t *testing.T) {
	r := w9Reg(t)
	if _, err := w9Run(t, r, `
def S (refine List)
behave size/q (fn [[xs:S] [Integer] [42]])
def C (refine List)
behave canon/q (fn [[a:C] [String] ['c']])`); err != nil {
		t.Fatalf("installing the slots: %v", err)
	}
	sized := r.LookupTypeName("S").Behavior().(*userBehavior)
	canoned := r.LookupTypeName("C").Behavior().(*userBehavior)

	// With no canon body, Format and Equal are the wrapped Behavior's.
	if sized.prev == nil {
		t.Fatal("the size slot wrapped nothing: S has no Behavior beneath it")
	}
	if got := sized.DelegatesFormatTo(); got != sized.prev {
		t.Errorf("S formats by %T, want the Behavior it wraps (%T)", got, sized.prev)
	}
	if got := sized.DelegatesEqualTo(); got != sized.prev {
		t.Errorf("S compares by %T, want the Behavior it wraps (%T)", got, sized.prev)
	}

	// A canon body renders the value itself — until it renders a value of
	// its own type, which is then the wrapped Behavior's to render.
	if got := canoned.DelegatesFormatTo(); got != nil {
		t.Errorf("C, with a canon body, formats by %T; want its own body", got)
	}
	canoned.inRender = true
	if got := canoned.DelegatesFormatTo(); got != canoned.prev {
		t.Errorf("C inside its own canon body formats by %T, want the wrapped Behavior", got)
	}
	canoned.inRender = false

	// Wrapping nothing, each is the default's.
	bare := &userBehavior{typeName: "B"}
	if bare.DelegatesFormatTo() != core.DefaultBehavior || bare.DelegatesEqualTo() != core.DefaultBehavior {
		t.Error("a wrapper over nothing does not name the default")
	}
	if !bare.Equal(NewInteger(1), NewInteger(1)) || bare.Equal(NewInteger(1), NewInteger(2)) {
		t.Error("a wrapper over nothing does not compare as the default does")
	}
}

func TestBehaveCanonBodyRefusalIsTheWalks(t *testing.T) {
	r := w9Reg(t)

	// Delegating, FormatStrict is the wrapped Behavior's text.
	bare := &userBehavior{typeName: "B"}
	if s, err := bare.FormatStrict(NewInteger(5)); err != nil || s != "5" {
		t.Errorf("FormatStrict of a wrapper over nothing = %q, %v; want 5", s, err)
	}

	// A body that fails for another reason is shown as the failure, by
	// both forms: that is no refusal.
	failing := &userBehavior{registry: r, typeName: "E", canonBody: []Value{NewInteger(5)}}
	s, err := failing.FormatStrict(NewInteger(1))
	if err != nil || !strings.HasPrefix(s, "<E canon-error: ") {
		t.Errorf("FormatStrict of a failing body = %q, %v; want the canon-error text", s, err)
	}
	if got := failing.Format(NewInteger(1)); got != s {
		t.Errorf("Format of a failing body = %q, want FormatStrict's %q", got, s)
	}

	// A body that renders the value it is given, nested past the bound, is
	// refused with it: FormatStrict returns the refusal, and Format, which
	// can only answer with text, shows it as the failure.
	out, err := w9Run(t, r, `
def D (refine List)
behave canon/q (fn [[a:D] [String] [canon [a]]])
def x 1 for [0 10001] [ def x [x] ]
def d:D x
d`)
	if err != nil || len(out) == 0 {
		t.Fatalf("building a D past the bound: %v", err)
	}
	d := out[len(out)-1]
	deep := r.LookupTypeName("D").Behavior().(*userBehavior)
	if s, err := deep.FormatStrict(d); !core.IsValueTooDeep(err) {
		t.Errorf("FormatStrict of a body refused at the bound = %.40q, %v; want the refusal", s, err)
	}
	if got := deep.Format(d); !strings.HasPrefix(got, "<D canon-error: ") || !strings.Contains(got, "evaluation_limit") {
		t.Errorf("Format of a body refused at the bound = %.80q; want the refusal shown as the failure", got)
	}
	if _, err := core.StringStrict(d); !core.IsValueTooDeep(err) {
		t.Errorf("StringStrict of the D: %v; want the refusal", err)
	}
}
