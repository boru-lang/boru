package timeutil

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// specClock is the instant the language's spec runners fix the clock at
// (test/go/langspec, check_accuracy and specgen run under a FixedClock
// there), so the rows that read the time answer the same here.
var specClock = time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

// The module passes its own spec rows: each row of its corpus file runs on
// a registry with the kernel's, basic's and pure's words and this module
// offered with its words reading the spec clock (specRegistry), and is read
// as test/specfix reads it — the result stack in canonical form, or an
// `ERROR:<text>` the error contains. Every row runs here: the module needs
// nothing of the language beyond pure, so a row that fails has found
// something the module, or pure, lost. (A row that needs more of the
// language belongs in another file; the whole language runs this one too,
// in test/go/langspec.)
func TestSpecRows(t *testing.T) {
	for _, file := range []string{"lang/spec/module-time.tsv"} {
		path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
		t.Run(strings.TrimSuffix(filepath.Base(file), ".tsv"), func(t *testing.T) {
			ran := 0
			eachRow(t, path, func(line int, input, expected string) {
				ran++
				if out, err := runRow(t, input); !rowPasses(out, err, expected) {
					t.Errorf("%s:%d: %s\n  want %s\n  got  %s", file, line, input, expected, outcome(out, err))
				}
			})
			if ran == 0 {
				t.Errorf("%s: no rows", file)
			}
		})
	}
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
	r, err := specRegistry()
	if err != nil {
		t.Fatal(err)
	}
	program, err := parser.Parse(input)
	if err != nil {
		return nil, err
	}
	return core.NewTop(r).Run(program)
}

// specRegistry is newTestRegistry offering boru:time-util with its words
// reading the spec clock.
func specRegistry() (*core.Registry, error) {
	return newTestRegistry(ModuleWith(fixedAt(specClock)))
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
