package grammar

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// boru:parse mints ParseGrammar on its own home, so the type is the
// module's: a program that imports it cannot extend a core word with a
// signature anchored on it (extend_owner), as it cannot on any other
// module's type. (Before the move the type was minted on a registry whose
// mint owner was the program's, so a program could.)
func TestParseGrammarOwner(t *testing.T) {
	r := grammarReg(t)
	gT := grammarRun(t, r, "g")[0].Parent()
	if gT.Name() != "ParseGrammar" || gT.OwnerID() != "boru:parse" {
		t.Fatalf("the grammar's type is %s, owned by %q; want ParseGrammar, owned by boru:parse", gT.Name(), gT.OwnerID())
	}
	bindValue(t, r, "GT", "typeof g")
	toks, err := parser.Parse(`[[x:GT] [Integer] [42]]`)
	if err != nil {
		t.Fatal(err)
	}
	lst, err := core.AsList(toks[0])
	if err != nil {
		t.Fatal(err)
	}
	info, err := core.ParseFnDef(r, lst.Elems())
	if err != nil {
		t.Fatal(err)
	}
	if !r.IsBuiltinWord("size") {
		t.Fatal("size is not a core word here, so this does not test an extension")
	}
	if err := core.InstallWordExtension(r, "size", info); err == nil || !strings.Contains(err.Error(), "extend_owner") {
		t.Errorf("extending size on ParseGrammar: %v, want extend_owner", err)
	}
}

// Each parser's inner word is named from a count its module's home keeps:
// the parsers one registry builds are parse-parser-1, -2, …, and another
// registry's count starts again at 1, for registries share no count. They
// build parsers at once with nothing between them to race on (run with
// -race).
func TestParseParsersOnRegistriesAtOnce(t *testing.T) {
	const registries, parsers = 4, 8
	errs := make(chan error, registries)
	var wg sync.WaitGroup
	for range registries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- buildParsers(parsers)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
}

// buildParsers builds n parsers on a registry of its own, parses with each,
// and holds each parser's inner word to its place in the count: the work
// one goroutine of TestParseParsersOnRegistriesAtOnce does, so it answers
// an error rather than failing the test.
func buildParsers(n int) error {
	r, err := newTestRegistry()
	if err != nil {
		return err
	}
	run := func(src string) ([]core.Value, error) {
		program, err := parser.Parse(src)
		if err != nil {
			return nil, err
		}
		return core.NewTop(r).Run(program)
	}
	if _, err := run(grammarImports); err != nil {
		return err
	}
	for i := 1; i <= n; i++ {
		out, err := run(`Parse.grammar`)
		if err != nil {
			return err
		}
		core.InstallDef(r, "g", out[0])
		if _, err := run(`Parse.abnf g 'op = "inc"' {start:'op'}`); err != nil {
			return err
		}
		out, err = run(`Parse.parser g`)
		if err != nil {
			return err
		}
		if fd, ok := core.FnDefOf(out[0].Data()); !ok || fd.Name != fmt.Sprintf("parse-parser-%d", i) {
			return fmt.Errorf("parser %d: %v, want the word parse-parser-%d", i, out[0], i)
		}
		core.InstallDef(r, "p", out[0])
		if _, err := run(`parse p 'inc'`); err != nil {
			return fmt.Errorf("parser %d: %w", i, err)
		}
	}
	return nil
}
