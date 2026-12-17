package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// upKind is a host kind named name whose parser answers the source in
// upper case, with a summary and an example.
func upKind(name string) ParseKind {
	return ParseKind{
		Spec: ParseLangSpec{
			Name:    name,
			Returns: []*core.Type{core.TString},
			Pure:    true,
			Handler: formatParseHandler(name, upFormat{}),
		},
		Doc:      "Host kind " + name + ": the source in upper case.",
		Examples: []string{"parse " + name + " 'hi'"},
	}
}

// hostKindRegistry is a test registry whose boru:parselang holds kinds
// after the tabnas kinds, with boru:parselang imported.
func hostKindRegistry(t *testing.T, kinds ...ParseKind) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	r.Modules.Resolver = pure.NativeResolver(ParseLangWith(kinds...))
	if _, err := runEmitTop(t, r, `import "boru:parselang"`); err != nil {
		t.Fatal(err)
	}
	return r
}

// A host's kinds follow the tabnas kinds, in the order the host gave them:
// ParseLang.kinds lists them there, `parse <kind>` reaches the host's
// parser, and describe shows the summary and examples the host gave.
func TestParseLangWithKinds(t *testing.T) {
	r := hostKindRegistry(t, upKind("up"), upKind("shout"))
	kinds, err := runEmitTop(t, r, `ParseLang.kinds`)
	if err != nil || !strings.HasSuffix(kinds, " feed/q up/q shout/q]") {
		t.Errorf("ParseLang.kinds = %s (%v), want the tabnas kinds, then up and shout", kinds, err)
	}
	oneString(t, "parse up 'hi'", topRun(t, r, `parse up 'hi'`), "HI")
	oneString(t, "ParseLang.parse_shout", topRun(t, r, `ParseLang.parse_shout 'yo' {} end`), "YO")

	m := ParseLangWith(upKind("up"), ParseKind{Spec: ParseLangSpec{Name: "bare", Handler: nopParser}})
	if m.Docs["parse_up"] != upKind("up").Doc || len(m.Examples["parse_up"]) != 1 {
		t.Errorf("the host kind's summary and examples: %q %q", m.Docs["parse_up"], m.Examples["parse_up"])
	}
	if _, ok := m.Docs["parse_bare"]; ok {
		t.Error("a host kind with no summary has none in Docs")
	}
	if _, ok := m.Examples["parse_bare"]; ok {
		t.Error("a host kind with no examples has none in Examples")
	}
	withDocs := ParseLangWith(upKind("up"))
	problems, err := docProblems(withDocs, testRegistry(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Errorf("a host kind's docs: %s", p)
	}
}

// A kind's result type is what its spec declares, Any when it declares
// none.
func TestParseLangWithReturns(t *testing.T) {
	bare := ParseKind{Spec: ParseLangSpec{Name: "bare", Handler: nopParser}}
	desc, err := ParseLangWith(upKind("up"), bare).Resolve(testRegistry(t))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]*core.Type{"parse_up": core.TString, "parse_bare": core.TAny} {
		v, ok := desc.Exports["ParseLang"].Get(key)
		if !ok {
			t.Errorf("no export %s", key)
			continue
		}
		fd, ok := core.FnDefOf(v.Data())
		if !ok {
			t.Errorf("%s: %v is not a function value", key, v)
			continue
		}
		sigs := fd.OwnSigs()
		if len(sigs) != 1 || len(sigs[0].Returns) != 1 || !sigs[0].Returns[0].Equal(want) {
			t.Errorf("%s: the value's returns are not [%s]: %v", key, want, v)
		}
	}
}

// ParseLangWith keeps its own copy of the kinds: a change to the caller's
// slice after the call does not reach the module.
func TestParseLangWithCopiesKinds(t *testing.T) {
	kinds := []ParseKind{upKind("up")}
	m := ParseLangWith(kinds...)
	kinds[0] = upKind("changed")
	r := testRegistry(t)
	r.Modules.Resolver = pure.NativeResolver(m)
	out, err := runEmitTop(t, r, `import "boru:parselang"  ParseLang.kinds`)
	if err != nil || !strings.HasSuffix(out, " up/q]") {
		t.Errorf("ParseLang.kinds = %s (%v), want up last", out, err)
	}
}

// A kind is checked when the module is built, so the import raises: a
// kind with no name or no handler, more than one result type, a name that
// is no word's, or the name of a kind before it — a tabnas kind's, or the
// host's own. A host kind named like a tabnas kind does not take the
// tabnas kind's summary.
func TestParseLangWithRefusals(t *testing.T) {
	two := []*core.Type{core.TAny, core.TAny}
	for _, c := range []struct {
		name  string
		kinds []ParseKind
		want  string
	}{
		{"no name", []ParseKind{{Spec: ParseLangSpec{Handler: nopParser}}}, `register parser: Name must not be empty`},
		{"no handler", []ParseKind{{Spec: ParseLangSpec{Name: "x"}}}, `register parser "x": Handler must not be nil`},
		{"two results", []ParseKind{{Spec: ParseLangSpec{Name: "x", Handler: nopParser, Returns: two}}}, `a parser yields exactly one result`},
		{"no word's name", []ParseKind{upKind("not a word")}, `register parser "not a word": name is not a valid word`},
		{"a tabnas kind's name", []ParseKind{upKind("json")}, `register parser "json": already registered`},
		{"a host kind's name", []ParseKind{upKind("up"), upKind("up")}, `register parser "up": already registered`},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := ParseLangWith(c.kinds...)
			if _, err := m.Build(testRegistry(t)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Build: %v, want an error holding %q", err, c.want)
			}
			r := testRegistry(t)
			r.Modules.Resolver = pure.NativeResolver(m)
			if _, err := runEmitTop(t, r, `import "boru:parselang"`); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("import: %v, want an error holding %q", err, c.want)
			}
		})
	}
	if got, want := ParseLangWith(upKind("json")).Docs["parse_json"], ParseLang().Docs["parse_json"]; got != want {
		t.Errorf("a host kind named json took the summary %q, want the tabnas kind's %q", got, want)
	}
}

// A Format's decoder is a parser value: bound to a name, `parse <name>`
// reaches it with no import (the value form is import-free).
func TestNewFormatParserFnRoundTrip(t *testing.T) {
	r := testRegistry(t)
	up, err := NewFormatParserFn("up", upFormat{})
	if err != nil {
		t.Fatal(err)
	}
	core.InstallDef(r, "up", up)
	oneString(t, "parse up 'hi'", topRun(t, r, `parse up 'hi'`), "HI")
}
