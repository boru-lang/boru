package vm

import (
	"path/filepath"
	"strings"
	"testing"
)

// The module passes its own spec rows: each row of its corpus file runs on
// a language of its own (newLanguage: the kernel's, basic's and pure's
// words and print, offering boru:vm, whose sandboxes are the same
// language), and is read as test/specfix reads it — the result stack in
// canonical form, or an `ERROR:<text>` the error contains. Every row runs
// here: the module needs nothing of the language beyond what newLanguage
// builds, so a row that fails has found something the module, or the
// words under it, lost. (The whole language runs the file too, in
// test/go/langspec.)
func TestSpecRows(t *testing.T) {
	file := "lang/spec/module-vm.tsv"
	path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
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
}

// In check mode a row that runs is not refused: the check-mode halves of
// the words (Vm.parse's dry pass, the report shape Vm.check answers)
// model what the words answer, and none of them stops a program the words
// run. The full check pass runs these halves too, in test/go/langspec.
func TestSpecRowsCheck(t *testing.T) {
	file := "lang/spec/module-vm.tsv"
	path := fromRepo(t, filepath.Join(repoRoot, filepath.FromSlash(file)))
	ran := 0
	eachRow(t, path, func(line int, input, expected string) {
		if strings.HasPrefix(expected, "ERROR:") {
			return
		}
		ran++
		if _, err := runRow(t, input, true); err != nil {
			t.Errorf("%s:%d: %s\n  check mode refused it: %v", file, line, input, err)
		}
	})
	if ran == 0 {
		t.Errorf("%s: no rows", file)
	}
}
