package net

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// hostWords are the words a host adds to the module (HostWords): the
// language's are prepare and direct, its SDK's, which this package's own
// registry does not have. A row that calls one is the host's as well as
// this module's; the whole language runs it (test/go/langspec), and here
// it is counted and passed over.
var hostWords = []string{"Net.prepare", "Net.direct"}

// The module passes its own spec rows: each row of its corpus file runs on
// a registry of its own (specRegistry) and is read as test/specfix reads
// it — the result stack in canonical form, or an `ERROR:<text>` the error
// contains. The whole language runs the file too, in test/go/langspec.
func TestSpecRows(t *testing.T) {
	for _, file := range []string{"lang/spec/module-net.tsv"} {
		path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
		t.Run(strings.TrimSuffix(filepath.Base(file), ".tsv"), func(t *testing.T) {
			ran, host := 0, 0
			eachRow(t, path, func(line int, input, expected string) {
				if callsHostWord(input) {
					host++
					return
				}
				ran++
				if out, err := runRow(t, input); !rowPasses(out, err, expected) {
					t.Errorf("%s:%d: %s\n  want %s\n  got  %s", file, line, input, expected, outcome(out, err))
				}
			})
			if ran == 0 {
				t.Errorf("%s: no rows", file)
			}
			t.Logf("%d rows run on this module alone; %d call a host's word", ran, host)
		})
	}
}

// callsHostWord reports whether a row's program calls one of hostWords.
func callsHostWord(input string) bool {
	for _, w := range hostWords {
		if strings.Contains(input, w) {
			return true
		}
	}
	return false
}

// specRegistry is a default registry (defaultRegistry) with the parser
// wired.
func specRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	r.SetParseFunc(parser.Parse)
	return r
}

// eachRow calls row with each data row of the .tsv file at path: its line
// number, its input and its expected column.
func eachRow(t *testing.T, path string, row func(line int, input, expected string)) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimRight(scanner.Text(), " \t")
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		input, rest, ok := strings.Cut(text, "\t")
		if !ok {
			t.Errorf("%s:%d: a row is input<TAB>expected, got %q", path, line, text)
			continue
		}
		expected, _, _ := strings.Cut(rest, "\t")
		row(line, strings.TrimSpace(input), strings.TrimSpace(expected))
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

// runRow runs input on a registry of its own (specRegistry).
func runRow(t *testing.T, input string) ([]core.Value, error) {
	t.Helper()
	program, err := parser.Parse(input)
	if err != nil {
		return nil, err
	}
	return core.NewTop(specRegistry(t)).Run(program)
}

// rowPasses reports whether a row's outcome is the one its expected
// column states.
func rowPasses(out []core.Value, err error, expected string) bool {
	if want, ok := strings.CutPrefix(expected, "ERROR:"); ok {
		return err != nil && strings.Contains(err.Error(), want)
	}
	return err == nil && core.Canon(out) == expected
}

// outcome is a row's outcome as its expected column would state it.
func outcome(out []core.Value, err error) string {
	if err != nil {
		return "ERROR:" + err.Error()
	}
	return core.Canon(out)
}
