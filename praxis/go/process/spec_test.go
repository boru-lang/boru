package process

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// The Patrun words pass their own spec rows: each row of patrun.tsv runs
// on a registry of its own (defaultRegistry, with the parser) and is read
// as test/specfix reads it — the result stack in canonical form, or an
// `ERROR:<text>` the error contains. Every row runs here: the words need
// nothing of the language beyond pure, so a row that fails has found
// something the words, or pure, lost. (The whole language runs the file
// too, in test/go/langspec.)
func TestSpecRows(t *testing.T) {
	for _, file := range []string{"lang/spec/patrun.tsv"} {
		path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
		t.Run(strings.TrimSuffix(filepath.Base(file), ".tsv"), func(t *testing.T) {
			ran := 0
			eachRow(t, path, func(line int, input, expected string) {
				ran++
				if out, err := runRow(t, input, false); !rowPasses(out, err, expected) {
					t.Errorf("%s:%d: %s\n  want %s\n  got  %s", file, line, input, expected, outcome(out, err))
				}
			})
			if ran == 0 {
				t.Errorf("%s: no rows", file)
			}
		})
	}
}

// In check mode a row that runs is not refused: the check-mode halves of
// the words (their ReturnsFns) model what the words answer, and none of
// them stops a program the words run.
func TestSpecRowsCheck(t *testing.T) {
	file := "lang/spec/patrun.tsv"
	path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
	eachRow(t, path, func(line int, input, expected string) {
		if strings.HasPrefix(expected, "ERROR:") {
			return
		}
		if _, err := runRow(t, input, true); err != nil {
			t.Errorf("%s:%d: %s\n  check mode refused it: %v", file, line, input, err)
		}
	})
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

// runRow runs input on a registry of its own (seam5Reg), in check mode when
// check is set.
func runRow(t *testing.T, input string, check bool) ([]core.Value, error) {
	t.Helper()
	r := seam5Reg(t)
	program, err := parser.Parse(input)
	if err != nil {
		return nil, err
	}
	if check {
		defer r.Check.Begin()()
	}
	return core.NewTop(r).Run(program)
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
