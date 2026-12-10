package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// canon writes each control character as the escape the parser reads, and
// every other character as it is (NUR531). Its three forms: single quotes,
// double quotes for a single quote alone, single quotes with escapes for the
// rest. A byte that is not UTF-8 is written as it is, in every form.
func TestCanonStringEscapesControls(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain", `'plain'`},
		{"it's", `"it's"`},
		{`a"b'c`, `'a"b\'c'`},
		{`a\b`, `'a\\b'`},
		{"\n\t\r", `'\n\t\r'`},
		{"a\x1bb", `'a\u001bb'`},
		{"\x00\x1f", `'\u0000\u001f'`},
		{"\b\v\f", `'\u0008\u000b\u000c'`},
		{"\x7f", `'\u007f'`},
		{"\u0080\u0085\u009f", `'\u0080\u0085\u009f'`},
		{" é日", "' é日'"},
		{"it's\x1b", `'it\'s\u001b'`},
		{"\x1b\"", `'\u001b"'`},
		{"k\xff", "'k\xff'"},
		{"\xc2", "'\xc2'"},
		{"\xc2A", "'\xc2A'"},
		{"\xffit's\x1b", "'\xffit\\'s\\u001b'"},
	}
	for _, c := range cases {
		if got := canonString(c.in); got != c.want {
			t.Errorf("canonString(%q) = %q, want %q", c.in, got, c.want)
		}
		if got := NewString(c.in).String(); got != c.want {
			t.Errorf("the value print of %q = %q, want canon's %q", c.in, got, c.want)
		}
	}
}

// A template's literal text takes the same escapes, beside its own: the
// backtick, the backslash and a `$` before `{`.
func TestCanonTemplateEscapesControls(t *testing.T) {
	v := NewInterpString([]InterpPart{
		{Lit: "a\x1b`\\${"},
		{Expr: []Value{NewWord("x")}},
		{Lit: "\x7f\u0085\n\xff$"},
	})
	want := "`a\\u001b\\`\\\\\\${${x}\\u007f\\u0085\\n\xff$`"
	if got := CanonValue(v); got != want {
		t.Errorf("canon of the template = %q, want %q", got, want)
	}
	if got, want := v.String(), `interp('a\u001b`+"`"+`\\${' ${word(x)} '\u007f\u0085\n`+"\xff"+`$')`; got != want {
		t.Errorf("the value print of the template = %q, want %q", got, want)
	}
}

// The value print spells a map's key as canon does, in a plain map, a
// typed map's entries and a record's fields; a mini literal's source is
// quoted as a string is.
func TestValuePrintKeysAsCanon(t *testing.T) {
	om := NewOrderedMap()
	om.Set("a b", NewInteger(1))
	om.Set("k\x1b", NewString("v\x1b"))
	om.Set("bare", NewInteger(2))
	if got, want := NewMap(om).String(), `{'a b':1 'k\u001b':'v\u001b' bare:2}`; got != want {
		t.Errorf("map print = %q, want %q", got, want)
	}
	tm := NewTypedMapWithEntries(NewTypeLiteral(TInteger), []ChildEntry{{Key: "a b", Value: NewInteger(1)}})
	if got, want := tm.String(), `{:Integer 'a b':1}`; got != want {
		t.Errorf("typed map print = %q, want %q", got, want)
	}
	if got, want := NewSugar(SugarInfo{Kind: SugarMini, Name: "re", Src: "a\x1b'"}).String(), `sugar(mini re 'a\u001b\'')`; got != want {
		t.Errorf("mini marker print = %q, want %q", got, want)
	}
}

// The JSON print writes JSON strings: what encoding/json reads back as the
// same text, for every control character, a quote and a backslash, with
// DEL and the C1 controls escaped too and a byte that is not UTF-8 written
// as U+FFFD (NUR531).
func TestJSONPrintWritesJSONStrings(t *testing.T) {
	var texts []string
	for r := rune(0); r <= 0xa0; r++ {
		texts = append(texts, "a"+string(r)+"b")
	}
	texts = append(texts, `q"b\s`, "é日\U0001F600")
	for _, s := range texts {
		out := jsonString(s)
		var back string
		if err := json.Unmarshal([]byte(out), &back); err != nil || back != s {
			t.Fatalf("jsonString(%q) = %s, which reads back as %q (%v)", s, out, back, err)
		}
		for i := 0; i < len(out); i++ {
			if c := out[i]; c < 0x20 || c == 0x7f || (c == 0xc2 && i+1 < len(out) && out[i+1] <= 0x9f) {
				t.Fatalf("jsonString(%q) = %q writes the control byte %#x", s, out, c)
			}
		}
	}
	if got, want := jsonString("a\xffb"), "\"a�b\""; got != want {
		t.Errorf("jsonString of a byte that is not UTF-8 = %q, want %q", got, want)
	}
	om := NewOrderedMap()
	om.Set("k\x1b\"", NewList([]Value{NewString("v\x07"), NewTypeLiteral(TInteger)}))
	out := FormatValueJSON(NewMap(om))
	if want := `{"k\u001b\"": ["v\u0007", "Integer"]}`; out != want {
		t.Errorf("the JSON print = %q, want %q", out, want)
	}
	if !json.Valid([]byte(out)) {
		t.Errorf("the JSON print %q is not JSON", out)
	}
	if got, want := FormatValueJSON(NewList([]Value{NewDepScalar(DepGT, NewInteger(1))})), `["(Integer gt 1)"]`; got != want {
		t.Errorf("the JSON print of a bounded scalar = %q, want %q", got, want)
	}
}

// A diagnostic's labels and value renders escape what they show: a map's
// key as canon spells it, and a long string cut on a character's boundary
// and quoted as canon quotes it — even one whose bytes are all
// continuation bytes, where no boundary comes before the cut.
func TestDiagnosticRendersEscape(t *testing.T) {
	om := NewOrderedMap()
	om.Set("a\x1bb", NewString("c\x1b"))
	if got, want := diagValue(NewMap(om)), `{'a\u001bb':'c\u001b'}`; got != want {
		t.Errorf("diagValue = %q, want %q", got, want)
	}
	tape := NewTape([]Value{NewString(strings.Repeat("a", 19) + "é\x1b")}, 1)
	if got := describeStackTypes(tape, 1); !strings.Contains(got, `'aaaaaaaaaaaaaaaaaaa...'`) {
		t.Errorf("a string cut inside a character: %q", got)
	}
	tape = NewTape([]Value{NewString("\x1b" + strings.Repeat("b", 30))}, 1)
	if got := describeStackTypes(tape, 1); !strings.Contains(got, `'\u001bbbbbbbbbbbbbbbbbbbb...'`) {
		t.Errorf("a long string holding a control: %q", got)
	}
	tape = NewTape([]Value{NewString(strings.Repeat("\x80", 30))}, 1)
	if got := describeStackTypes(tape, 1); !strings.Contains(got, `'...'`) {
		t.Errorf("a string of continuation bytes: %q", got)
	}
	tm := NewOrderedMap()
	tm.Set("a b", NewString("x\x1b"))
	if got := TraceColorize(NewMap(tm)); !strings.Contains(got, `'a b'`) || !strings.Contains(got, `'x\u001b'`) {
		t.Errorf("the trace of a map = %q, want its key and value escaped", got)
	}
}

// A display writes each control character in what it shows bare as a
// quoted string spells it, and every other byte as it is: a backslash, a
// quote, a character of several bytes, a byte that is not UTF-8. Text
// with no control is returned as it is.
func TestEscapeControls(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"plain", "plain"},
		{`a\b'"`, `a\b'"`},
		{"é日\xff", "é日\xff"},
		{"a\x1bb", `a\u001bb`},
		{"\n\t\r", `\n\t\r`},
		{"x\x00\x1f\x7f", `x\u0000\u001f\u007f`},
		{"\u0080\u0085\u009f", `\u0080\u0085\u009f`},
		{"\xc2", "\xc2"},
		{"é\x1b\xff\u0085", `é\u001b` + "\xff" + `\u0085`},
	}
	for _, c := range cases {
		if got := escapeControls(c.in); got != c.want {
			t.Errorf("escapeControls(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// canon writes an atom whose name is a word as `name/q`, and any other
// as the call that makes it: a name with a control character, which no
// word holds, an empty name, a space, a mark the lexer splits on, and a
// name the lexer reads as a big number. Whether `name/q` reads back is
// held to the parser by parser/go's TestCanonAtomReadsBack.
func TestCanonAtom(t *testing.T) {
	cases := []struct{ name, want string }{
		{"foo", "foo/q"},
		{"tmp$g1", "tmp$g1/q"},
		{"a-b_c@d", "a-b_c@d/q"},
		{"1x", "1x/q"},
		{"-", "-/q"},
		{"é日", "é日/q"},
		{"0d", "0d/q"},
		{"0dx", "(make Atom '0dx')"},
		{"a\x1bb", `(make Atom 'a\u001bb')`},
		{"", "(make Atom '')"},
		{"a b", "(make Atom 'a b')"},
		{"a.b", "(make Atom 'a.b')"},
		{"it's", `(make Atom "it's")`},
		{"0d5", "(make Atom '0d5')"},
		{"-0D_", "(make Atom '-0D_')"},
		{"x\u0085", `(make Atom 'x\u0085')`},
	}
	for _, c := range cases {
		if got := CanonValue(NewAtom(c.name)); got != c.want {
			t.Errorf("canon of the atom %q = %q, want %q", c.name, got, c.want)
		}
	}
	// A union's atom alternatives: a word bare, as the union has always
	// written one, and any other name as canonAtom writes it.
	u := NewDisjunct([]Value{NewAtom("a\x1bb"), NewAtom("green")})
	if got, want := CanonValue(u), `(make Atom 'a\u001bb') tor green`; got != want {
		t.Errorf("canon of the union = %q, want %q", got, want)
	}
	if got, want := u.String(), `a\u001bb tor green`; got != want {
		t.Errorf("the value print of the union = %q, want %q", got, want)
	}
}

// The value print shows an atom's name, a path and an Error value's
// message bare, its control characters escaped (NUR531) — alone and
// inside a list, in the trace and in a stack label. The text of each,
// which print writes at the top and a string conversion reads, is the
// value's own: an atom's name, a path's segments and an Error's message
// as they are.
func TestDisplayEscapesNamesPathsAndMessages(t *testing.T) {
	atom := NewAtom("a\x1bb")
	path := NewPathon([]string{"d\x1be", "f"}, true)
	errv := NewError(&BoruError{Code: "raised", Detail: "x\x1by\nz"})
	for _, c := range []struct {
		v          Value
		shown      string
		text, line string
	}{
		{atom, `a\u001bb`, "a\x1bb", "a\x1bb"},
		{path, `/d\u001be/f`, "/d\x1be/f", "/d\x1be/f"},
		{errv, `error(x\u001by\nz)`, `error(x\u001by\nz)`, "x\x1by\nz"},
	} {
		if got := c.v.String(); got != c.shown {
			t.Errorf("the value print = %q, want %q", got, c.shown)
		}
		if got, want := NewList([]Value{c.v}).String(), "["+c.shown+"]"; got != want {
			t.Errorf("the value print in a list = %q, want %q", got, want)
		}
		if got := ValToString(c.v); got != c.text {
			t.Errorf("the text = %q, want %q", got, c.text)
		}
		if got := FormatForPrint(c.v); got != c.line {
			t.Errorf("print = %q, want %q", got, c.line)
		}
		if got, want := FormatForPrint(NewList([]Value{c.v})), "["+c.shown+"]"; got != want {
			t.Errorf("print of a list = %q, want %q", got, want)
		}
	}
	if got := TraceColorize(atom); !strings.Contains(got, `a\u001bb`) || strings.Contains(got, "a\x1bb") {
		t.Errorf("the trace of an atom = %q, want its name escaped", got)
	}
	tape := NewTape([]Value{atom}, 1)
	if got := describeStackTypes(tape, 1); !strings.Contains(got, `atom(a\u001bb)`) {
		t.Errorf("the stack label of an atom = %q, want its name escaped", got)
	}
	// A payload with no spelling of its own — a name under a type above
	// its own, a string under Atom — prints as fmt writes it, its control
	// characters escaped; the comparison of last resort still reads it as
	// fmt writes it, so two payloads the escape would make one print stay
	// two.
	for _, c := range []struct {
		name string
		got  string
	}{
		{"the value print of a name under Any", MintRetagged(addrOf(NewAtom("a\x1bb")), TAny).String()},
		{"the trace of a string under Atom", TraceColorize(MintRetagged(addrOf(NewString("a\x1bb")), TAtom))},
	} {
		// (the trace's own colours are escape sequences: the name is what
		// must not be raw)
		if strings.Contains(c.got, "a\x1bb") || !strings.Contains(c.got, `{a\u001bb}`) {
			t.Errorf("%s = %q, want the payload escaped", c.name, c.got)
		}
	}
	raw, lit := MintRetagged(addrOf(NewAtom("a\x1bb")), TAny), MintRetagged(addrOf(NewAtom(`a\u001bb`)), TAny)
	if raw.String() != lit.String() || ValuesEqual(raw, lit) {
		t.Errorf("a name holding ESC and one holding its escape: prints %q and %q, equal %v; want one print and two values", raw.String(), lit.String(), ValuesEqual(raw, lit))
	}
}
