package parser

// The declarative-grammar loader's contract arms — the Go twin of
// parser/ts/src/declgrammar.test.ts: the compiled artifact is grammar.json
// and loads, and every unknown-name path (edit op, token, action hook,
// condition hook) fails parser construction loudly.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	jsonic "github.com/tabnas/jsonic/go"
)

func TestDeclGrammarLoads(t *testing.T) {
	g := loadDeclGrammar()
	if g.Schema != 1 {
		t.Fatalf("schema = %d, want 1", g.Schema)
	}
	if len(g.Tokens) < 15 || len(g.Edits) < 2 {
		t.Fatalf("artifact too small: %d tokens, %d edits", len(g.Tokens), len(g.Edits))
	}
}

// The compiled grammar is the artifact: grammar_gen.go is what
// grammar.json renders to, and the literal it declares is what decoding
// the file answers. After a change to grammar.json, BORU_UPDATE_GOLDEN=1
// rewrites grammar_gen.go from it.
func TestDeclGrammarLiteral(t *testing.T) {
	raw, err := os.ReadFile("grammar.json")
	if err != nil {
		t.Fatal(err)
	}
	var g declGrammar
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatalf("grammar.json: %v", err)
	}
	src := renderDeclGrammar(t, g)
	if os.Getenv("BORU_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile("grammar_gen.go", src, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Skip("grammar_gen.go rewritten from grammar.json")
	}
	have, err := os.ReadFile("grammar_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(have, src) {
		t.Fatal("grammar_gen.go is not what grammar.json renders to: run BORU_UPDATE_GOLDEN=1 go test -run TestDeclGrammarLiteral ./parser/go")
	}
	if !reflect.DeepEqual(declGrammarData, g) {
		t.Fatal("the compiled grammar is not what grammar.json decodes to")
	}
}

// renderDeclGrammar is the source of grammar_gen.go for g: a literal the
// compiler lays out as data, with the alternates' text markers in an
// array it addresses.
func renderDeclGrammar(t *testing.T, g declGrammar) []byte {
	t.Helper()
	var b strings.Builder
	b.WriteString(`// Code generated from grammar.json by TestDeclGrammarLiteral; DO NOT EDIT.

package parser

// declGrammarData is grammar.json, compiled: a parser build applies it
// without decoding the file (loadDeclGrammar). After a change to
// grammar.json, regenerate it:
//
//	BORU_UPDATE_GOLDEN=1 go test -run TestDeclGrammarLiteral ./parser/go
`)
	fmt.Fprintf(&b, "var declGrammarData = declGrammar{\nSchema: %d,\nTokens: []declToken{\n", g.Schema)
	for _, tok := range g.Tokens {
		if tok.Text != "" {
			fmt.Fprintf(&b, "{Name: %q, Text: %q},\n", tok.Name, tok.Text)
		} else {
			fmt.Fprintf(&b, "{Name: %q},\n", tok.Name)
		}
	}
	b.WriteString("},\nEdits: []declEdit{\n")
	var texts []string
	for _, e := range g.Edits {
		fmt.Fprintf(&b, "{Rule: %q, Op: %q, Alts: []declAlt{\n", e.Rule, e.Op)
		for _, a := range e.Alts {
			var f []string
			if a.S != nil {
				groups := make([]string, len(a.S))
				for i, grp := range a.S {
					names := make([]string, len(grp))
					for k, n := range grp {
						names[k] = strconv.Quote(n)
					}
					groups[i] = "{" + strings.Join(names, ", ") + "}"
				}
				f = append(f, "S: [][]string{"+strings.Join(groups, ", ")+"}")
			}
			if a.P != "" {
				f = append(f, "P: "+strconv.Quote(a.P))
			}
			if a.R != "" {
				f = append(f, "R: "+strconv.Quote(a.R))
			}
			if a.B != 0 {
				f = append(f, "B: "+strconv.Itoa(a.B))
			}
			if a.Text != nil {
				f = append(f, fmt.Sprintf("Text: &declText[%d]", len(texts)))
				texts = append(texts, *a.Text)
			}
			if a.A != "" {
				f = append(f, "A: "+strconv.Quote(a.A))
			}
			if a.C != "" {
				f = append(f, "C: "+strconv.Quote(a.C))
			}
			b.WriteString("{" + strings.Join(f, ", ") + "},\n")
		}
		b.WriteString("}},\n")
	}
	b.WriteString("},\n}\n\n// declText holds the alternates' text markers, which the literal\n// addresses.\nvar declText = [...]string{")
	for i, s := range texts {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(s))
	}
	b.WriteString("}\n")
	out, err := format.Source([]byte(b.String()))
	if err != nil {
		t.Fatalf("the rendered grammar_gen.go does not parse: %v", err)
	}
	return out
}

func declPanics(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatalf("want panic containing %q, got none", want)
		}
		msg, ok := rec.(string)
		if !ok || !strings.Contains(msg, want) {
			t.Fatalf("panic %v does not contain %q", rec, want)
		}
	}()
	fn()
}

func TestDeclGrammarUnknownNames(t *testing.T) {
	j := SafeMake(jsonic.Options{})
	tins := map[string]jsonic.Tin{}
	empty := declHooks{}

	declPanics(t, "unknown edit op", func() {
		applyDeclEdits(j, declGrammar{Schema: 1, Edits: []declEdit{{Rule: "val", Op: "sideways"}}}, tins, empty)
	})
	declPanics(t, "unknown token", func() {
		applyDeclEdits(j, declGrammar{Schema: 1, Edits: []declEdit{{
			Rule: "val", Op: "setOpen", Alts: []declAlt{{S: [][]string{{"ZZTOP"}}}},
		}}}, tins, empty)
	})
	declPanics(t, "unknown action hook", func() {
		applyDeclEdits(j, declGrammar{Schema: 1, Edits: []declEdit{{
			Rule: "val", Op: "setOpen", Alts: []declAlt{{A: "ghost"}},
		}}}, tins, empty)
	})
	declPanics(t, "unknown condition hook", func() {
		applyDeclEdits(j, declGrammar{Schema: 1, Edits: []declEdit{{
			Rule: "val", Op: "setOpen", Alts: []declAlt{{C: "ghost"}},
		}}}, tins, empty)
	})
}

// TestDeclGrammarAllOps routes every edit op through a real rule spec —
// the Go twin of declgrammar.test.ts's helper spies (the committed
// artifact uses only the prepend ops, so the append/set arms need
// synthetic edits).
func TestDeclGrammarAllOps(t *testing.T) {
	j := SafeMake(jsonic.Options{})
	tins := map[string]jsonic.Tin{}
	empty := declHooks{}
	text := "x"
	edits := make([]declEdit, 0, 6)
	for _, op := range []string{
		"prependOpen", "appendOpen", "setOpen",
		"prependClose", "appendClose", "setClose",
	} {
		edits = append(edits, declEdit{Rule: "val", Op: op, Alts: []declAlt{{Text: &text}}})
	}
	applyDeclEdits(j, declGrammar{Schema: 1, Edits: edits}, tins, empty)
}
