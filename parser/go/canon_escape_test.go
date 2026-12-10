package parser

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// canonWritesNoControl fails when src, a canon spelling, holds a control
// character a terminal acts on: a byte below U+0020, DEL, or a C1 control
// (U+0080–U+009F, the bytes C2 80–C2 9F). Newline and tab are controls too;
// canon spells them as escapes, so none is allowed here (NUR531).
func canonWritesNoControl(t *testing.T, what, src string) {
	t.Helper()
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c < 0x20 || c == 0x7f || (c == 0xc2 && i+1 < len(src) && src[i+1] >= 0x80 && src[i+1] <= 0x9f) {
			t.Fatalf("%s: canon %q writes the control byte %#x at %d", what, src, c, i)
		}
	}
}

// stringReadsBack checks canon's spelling of s, and the value print's,
// parse back to the one String s and hold no control character.
func stringReadsBack(t *testing.T, s string) {
	t.Helper()
	v := core.NewString(s)
	src := core.CanonValue(v)
	if shown := v.String(); shown != src {
		t.Fatalf("string %q: the value print %q is not canon's %q", s, shown, src)
	}
	canonWritesNoControl(t, fmt.Sprintf("string %q", s), src)
	vals, err := Parse(src)
	if err != nil {
		t.Fatalf("string %q: canon %q does not parse: %v", s, src, err)
	}
	if len(vals) != 1 {
		t.Fatalf("string %q: canon %q parses to %d values", s, src, len(vals))
	}
	got, err := core.AsString(vals[0])
	if err != nil || got != s {
		t.Fatalf("string %q: canon %q reads back as %q (%v)", s, src, got, err)
	}
}

// Every string reads back from canon, and canon writes no control
// character (NUR531): each control character alone and between letters,
// beside each quote and a backslash, the characters on either edge of the
// controls, and bytes that are not UTF-8 — which canon writes as they are,
// since the parser reads a raw byte back as itself and no escape spells one.
func TestCanonStringReadsBack(t *testing.T) {
	var cases []string
	for r := rune(0); r <= 0xa0; r++ {
		c := string(r)
		cases = append(cases, c, "a"+c+"b", c+"'", "'"+c+"\"", c+"\\", "\\"+c)
	}
	cases = append(cases,
		"", "plain", "it's", `say "hi"`, `it's "x"`, `back\slash`, "tab\there", "é\x1b日本",
		"\xff", "a\xffb", "\xc3'", "\xc3\"", "'\xe2\x82", "\xc2", "\xc2A", "\xed\xa0\x80", "\xc2\x9f\xc2",
		"${x}", "`tick`", "  ", "\U0001F600",
	)
	for _, s := range cases {
		stringReadsBack(t, s)
	}
	rng := rand.New(rand.NewSource(531))
	for i := 0; i < 4000; i++ {
		b := make([]byte, rng.Intn(24))
		for j := range b {
			b[j] = byte(rng.Intn(256))
		}
		stringReadsBack(t, string(b))
	}
}

// A map key reads back from canon and from the value print as the one key
// it is, whatever it holds: a key that is not a bare word is quoted as a
// string is (NUR531).
func TestCanonMapKeyReadsBack(t *testing.T) {
	keys := []string{"plain", "a b", "a\x1bb", "it's", "\x00", "a\u0085b", "a\x7f", "k\xff", "[1 2]", ""}
	for _, k := range keys {
		om := core.NewOrderedMap()
		om.Set(k, core.NewInteger(1))
		v := core.NewMap(om)
		for _, src := range []string{core.CanonValue(v), v.String()} {
			canonWritesNoControl(t, fmt.Sprintf("key %q", k), src)
			vals, err := Parse(src)
			if err != nil || len(vals) != 1 {
				t.Fatalf("key %q: %q does not parse to one value: %v", k, src, err)
			}
			m, err := core.AsMap(vals[0])
			if err != nil {
				t.Fatalf("key %q: %q reads back as %s, not a map", k, src, vals[0].String())
			}
			if got := m.Keys(); len(got) != 1 || got[0] != k {
				t.Fatalf("key %q: %q reads back with the keys %q", k, src, got)
			}
		}
	}
}

// A template's literal text reads back from canon, its controls escaped
// as a quoted string's are, beside a hole that keeps its place.
func TestCanonTemplateTextReadsBack(t *testing.T) {
	rng := rand.New(rand.NewSource(626))
	texts := []string{"a\x1bb", "\x00", "x\x7f\u0085y", "`${", "\\", "k\xff", "line\nnext\ttab\rret"}
	for i := 0; i < 2000; i++ {
		b := make([]byte, 1+rng.Intn(16))
		for j := range b {
			b[j] = byte(rng.Intn(256))
		}
		texts = append(texts, string(b))
	}
	for _, lit := range texts {
		v := core.NewInterpString([]core.InterpPart{{Lit: lit}, {Expr: []core.Value{core.NewWord("x")}}, {Lit: lit}})
		src := core.CanonValue(v)
		canonWritesNoControl(t, fmt.Sprintf("template %q", lit), src)
		vals, err := Parse(src)
		if err != nil || len(vals) != 1 {
			t.Fatalf("template %q: canon %q does not parse to one value: %v", lit, src, err)
		}
		parts, err := core.AsInterpString(vals[0])
		if err != nil || len(parts) != 3 || parts[0].Lit != lit || parts[2].Lit != lit || len(parts[1].Expr) != 1 {
			t.Fatalf("template %q: canon %q reads back as %s", lit, src, vals[0].String())
		}
	}
}

// An atom reads back from canon whatever its name (NUR531). Where canon
// writes `name/q` the parser reads the one atom of that name; where it
// writes the call that makes the atom, `(make Atom '…')`, the parser reads
// that call — the canon of what it reads is the text again — with the name
// as its string. Either way canon writes no control character. The names
// mix the characters a word holds (letters, digits, `_ $ - @`, and the
// letters of number literals), the marks the lexer splits on, quotes,
// controls and bytes that are not UTF-8, so the word rule canon spells by
// (core atomNameIsWord) is held to the parser.
func TestCanonAtomReadsBack(t *testing.T) {
	alphabet := []string{
		"a", "Z", "é", "日", "0", "1", "9", "٣", "_", "$", "-", "@", "d", "D", "e", "x", "b", "n",
		".", ":", "/", "?", "!", "#", "<", ">", "|", ",", ";", "'", "\"", "`", "\\", "(", ")",
		"[", "]", "{", "}", "+", "*", "=", "%", "&", "~", "^",
		" ", "\t", "\n", "\x1b", "\x00", "\x7f", "\u0085", "\xff",
	}
	names := []string{"", "foo", "0d5", "-0d5", "0D_", "0d", "0dx", "1x", "1e", "1e-", "0x", "-", "--", "tmp$g1", "a b", "a.b", "1.5", "it's"}
	rng := rand.New(rand.NewSource(97))
	for i := 0; i < 4000; i++ {
		var b strings.Builder
		for n := 1 + rng.Intn(6); n > 0; n-- {
			b.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		names = append(names, b.String())
	}
	for _, name := range names {
		atomReadsBack(t, name)
	}
}

// atomReadsBack checks canon's spelling of the atom name reads back as it.
func atomReadsBack(t *testing.T, name string) {
	t.Helper()
	src := core.CanonValue(core.NewAtom(name))
	canonWritesNoControl(t, fmt.Sprintf("atom %q", name), src)
	vals, err := Parse(src)
	if err != nil {
		t.Fatalf("atom %q: canon %q does not parse: %v", name, src, err)
	}
	if strings.HasSuffix(src, "/q") && !strings.HasPrefix(src, "(") {
		got, err := core.AsAtom(vals[0])
		if len(vals) != 1 || err != nil || got != name {
			t.Fatalf("atom %q: canon %q reads back as %s", name, src, core.CanonValues(vals))
		}
		return
	}
	if back := core.CanonValues(vals); back != src {
		t.Fatalf("atom %q: canon %q reads back as %q", name, src, back)
	}
	if len(vals) == 1 && core.IsParenExpr(&vals[0]) {
		call, _ := core.AsParenExpr(&vals[0])
		if len(call) == 3 {
			if s, err := core.AsString(call[2]); err == nil && s == name {
				return
			}
		}
	}
	t.Fatalf("atom %q: canon %q is not the call that makes it: %s", name, src, core.CanonValues(vals))
}
