package native

import (
	"errors"
	"fmt"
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

// A canon body's run can be refused by the nesting count: here, a chain of
// values each rendered by its own type's body, which renders the value
// inside it — one body inside another, a run a level. The refusal is not
// the body's failure, to be shown as text in the value's place: it goes up
// as it was raised, and every word whose answer is the render is refused
// with it, as with the refusal of a value nested too deep (NUR551). A
// display has no error to return, and shows the refusal's marker. The
// limit is lowered here; under the default the chain is 10,000 types long.
func TestBehaveCanonBodyRefusedByTheCountGoesUp(t *testing.T) {
	const chain = `
def prev 1
for %d [
  def T (refine Map)
  behave canon/q (fn [[a:T] [String] [` + "`<${canon (a get \"inner\")}>`" + `]])
  def v:T {inner: prev}
  def prev v
]
`
	run := func(n int, tail string) ([]Value, error) {
		r := w9Reg(t)
		r.SetRunDepthLimit(40)
		return w9Run(t, r, fmt.Sprintf(chain, n)+tail)
	}
	wantCount := func(what string, err error) {
		t.Helper()
		var be *core.BoruError
		if !errors.As(err, &be) || be.Code != "evaluation_limit" || !strings.Contains(be.Detail, "nested too deeply") || core.IsValueTooDeep(err) {
			t.Errorf("%s: err = %v; want the nesting count's refusal", what, err)
		}
	}

	// Inside the limit the chain renders through.
	if out, err := run(5, "canon prev"); err != nil || len(out) != 1 || out[0].String() != "'<<<<<1>>>>>'" {
		t.Fatalf("a chain of five: %v, %v; want '<<<<<1>>>>>'", out, err)
	}

	// Past it, each word whose answer is the render is refused.
	for _, tail := range []string{"canon prev", "size (canon prev)", "size `${prev}`", "canon [1 prev]"} {
		out, err := run(60, tail)
		if err == nil {
			t.Errorf("%s: %v; want the refusal", tail, out)
			continue
		}
		wantCount(tail, err)
	}

	// The refusal is an error like any: a `do` traps it, and the run goes on.
	if out, err := run(60, "do [canon prev] drop 7"); err != nil || len(out) != 1 || out[0].String() != "7" {
		t.Errorf("do over the refused render: %v, %v; want 7", out, err)
	}

	// From outside any run, the count's refusal is still its own when the
	// outermost body's run hands it back: a strict render is refused with
	// it, and a display shows its marker.
	out, err := run(60, "prev")
	if err != nil || len(out) != 1 {
		t.Fatalf("building the chain: %v, %v", out, err)
	}
	prev := out[0]
	_, err = core.StringStrict(prev)
	wantCount("StringStrict from outside a run", err)
	if got := prev.String(); !strings.HasPrefix(got, "<evaluation nested too deeply") || strings.Contains(got, "canon-error") {
		t.Errorf("the display = %.80q; want the refusal's marker", got)
	}
	// The behave wrapper itself hands it up, where a body's own failure is
	// text (TestBehaveCanonBodyRefusalIsTheWalks).
	_, err = prev.Parent().Behavior().(*userBehavior).FormatStrict(prev)
	wantCount("FormatStrict", err)
	if got := prev.Parent().Behavior().(*userBehavior).Format(prev); !strings.HasPrefix(got, "<T canon-error: ") {
		t.Errorf("Format = %.60q; want the refusal shown as the failure", got)
	}
}

// An interpolation hole is its value's text. A canon body can give a value
// nested past the bound a text without reading it through, and the hole is
// that text. The analysis pass's carrier probe answers yes for a value it
// cannot read to its end; at run time it made up the type String in the
// hole's place, so the kernel asks it only under analysis (NUR535). A value
// with no text — no canon body, or one that reads the value — is refused.
func TestBehaveCanonTextFillsAnInterpolationHole(t *testing.T) {
	const setup = `
def T (refine Map)
behave canon/q (fn [[a:T] [String] ['leaf']])
def R (refine Map)
behave canon/q (fn [[a:R] [String] [canon [a.inner]]])
`
	for _, c := range []struct {
		name, n, hole string
		want          string // the hole's string, or "" for the refusal
	}{
		{"a canon body's text, inside the bound", "100", "def t:T {inner: y} `${t}`", `'leaf'`},
		{"a canon body's text, past the bound", "10001", "def t:T {inner: y} `${t}`", `'leaf'`},
		{"a canon body's text among literal text", "10001", "def t:T {inner: y} `<${t}>`", `'<leaf>'`},
		{"a canon body that reads the value, inside the bound", "3", "def t:R {inner: y} `${t}`", `'[{a:{a:{a:1}}}]'`},
		{"a canon body that reads the value, past the bound", "10001", "def t:R {inner: y} `${t}`", ""},
		{"no canon body, past the bound", "10001", "def t {inner: y} `${t}`", ""},
	} {
		r := w9Reg(t)
		out, err := w9Run(t, r, setup+"def y 1 for [0 "+c.n+"] [ def y {a: y} ]\n"+c.hole)
		if c.want == "" {
			if !core.IsValueTooDeep(err) {
				t.Errorf("%s: %v, %v; want the refusal", c.name, out, err)
			}
			continue
		}
		if err != nil || len(out) != 1 || !IsConcrete(&out[0]) || out[0].String() != c.want {
			t.Errorf("%s: %v, %v; want %s", c.name, out, err, c.want)
		}
	}
}
