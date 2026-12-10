package native

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	parser "github.com/boru-lang/boru/parser/go"
)

// The kernel leaves a registry quiet (core.NewRegistry): output discarded,
// no input, its warnings dropped. The language is the process's own and
// keeps the process's streams, and prints the kernel's warnings on its error
// stream, as it always has (library manners, design/CLI-BASE-LAYER.0.md
// §3.7).

// TestDefaultRegistryKeepsTheProcessStreams: the language's registry reads
// and writes the process's streams and prints the kernel's warnings; the
// kernel's own registry, under it, does neither.
func TestDefaultRegistryKeepsTheProcessStreams(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	if r.Output != os.Stdout || r.ErrOutput != os.Stderr || r.Input != os.Stdin {
		t.Errorf("the language's registry must use the process's streams, got %T %T %T", r.Output, r.ErrOutput, r.Input)
	}
	if r.Warn == nil {
		t.Error("the language's registry must print the kernel's warnings")
	}
	bare, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if bare.Output != io.Discard || bare.ErrOutput != io.Discard || bare.Warn != nil {
		t.Error("the kernel's registry must stay quiet under the language")
	}
}

// TestWarningsReachTheWarningRegistrysErrorStream: a tape nearing its
// ceiling prints "boru: warning: …" on the error stream of the registry the
// run was on — a fork's own, when the fork has one — and on no other.
func TestWarningsReachTheWarningRegistrysErrorStream(t *testing.T) {
	r, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	// A tape of 8 entries that may grow once, to 16: the loop's ten values
	// grow it to its ceiling.
	r.TapeConfig = TapeConfig{InitialSize: 8, MaxGrows: 1, GrowthFactor: 2}
	var parentErr, forkErr bytes.Buffer
	r.ErrOutput = &parentErr
	fork := r.ForkConcurrent()
	fork.ErrOutput = &forkErr
	toks, err := parser.Parse("for 10 [ i ]")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := NewTop(fork).Run(toks); err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, pct := range []string{"90", "95", "99"} {
		if want := "boru: warning: tape at " + pct + "% of its 16-entry ceiling"; !strings.Contains(forkErr.String(), want) {
			t.Errorf("the fork's error stream lacks %q: %q", want, forkErr.String())
		}
	}
	if parentErr.Len() != 0 {
		t.Errorf("a warning on the fork reached its parent's error stream: %q", parentErr.String())
	}
	// A registry whose error stream a host took away prints nothing.
	r.ErrOutput = nil
	writeWarning(r, "dropped")
	if parentErr.Len() != 0 {
		t.Errorf("a registry with no error stream printed: %q", parentErr.String())
	}
}
