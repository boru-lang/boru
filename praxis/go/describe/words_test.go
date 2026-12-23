package describe

import (
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Tests for the words (words.go): help and describe, as a program calls
// them, and the schema views describe gives a class and a surface.

// Install registers help and describe, once per registry, under the name
// praxis/describe; a second Install adds nothing.
func TestInstall(t *testing.T) {
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	before := r.RegisteredWordNames()
	for range 2 {
		if err := Install(r); err != nil {
			t.Fatal(err)
		}
	}
	var added []string
	for _, name := range r.RegisteredWordNames() {
		if !slices.Contains(before, name) {
			added = append(added, name)
		}
	}
	slices.Sort(added)
	if !slices.Equal(added, []string{"describe", "help"}) {
		t.Errorf("Install added %v; want [describe help]", added)
	}
	if !r.Installed("praxis/describe") {
		t.Error("the set is not recorded as installed under praxis/describe")
	}
	if n := len(r.Lookup("describe").Signatures); n != 4 {
		t.Errorf("describe has %d signatures after two Installs; want 4", n)
	}
}

// describe takes its name as a String, an Atom, or a bare word it quotes,
// and each writes what Name writes; it leaves nothing on the stack.
func TestDescribeForms(t *testing.T) {
	want := described(reg(t), "add")
	for _, src := range []string{`describe "add"`, `describe add/q`, `describe add`} {
		stack, printed, err := run(reg(t), src)
		if err != nil || stack != "" {
			t.Errorf("%s = %q, %v; want no result", src, stack, err)
		}
		if printed != want {
			t.Errorf("%s wrote:\n%s\nwant what Name writes:\n%s", src, printed, want)
		}
	}
}

func TestHelpOverview(t *testing.T) {
	_, printed, err := run(reg(t), `help`)
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	if !strings.Contains(printed, "boru") {
		t.Errorf("help output should mention boru, got %q", printed)
	}
}

func TestDescribeIndex(t *testing.T) {
	_, printed, err := run(reg(t), `describe`)
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if !strings.Contains(printed, "boru language reference") {
		t.Errorf("describe index missing header, got %q", printed[:min(len(printed), 120)])
	}
}

func TestDescribeWord(t *testing.T) {
	_, printed, err := run(reg(t), `describe 'add'`)
	if err != nil {
		t.Fatalf("describe 'add': %v", err)
	}
	if !strings.Contains(printed, "add") {
		t.Errorf("describe 'add' output missing the word, got %q", printed)
	}

	// An unknown name reports, it does not error.
	_, printed, err = run(reg(t), `describe 'zz-no-such-word-zz'`)
	if err != nil {
		t.Fatalf("describe unknown: %v", err)
	}
	if !strings.Contains(printed, "no description available") {
		t.Errorf("describe unknown should say so, got %q", printed)
	}
}

// describe on a class-bound name renders the schema view (formatTypeSchema).
func TestDescribeClassSchema(t *testing.T) {
	_, printed, err := run(reg(t), `def Point class {x:Integer y:0} describe 'Point'`)
	if err != nil {
		t.Fatalf("describe class: %v", err)
	}
	for _, frag := range []string{"class", "Fields:", "(required)", "(default)", "make Point"} {
		if !strings.Contains(printed, frag) {
			t.Errorf("class schema missing %q, got %q", frag, printed)
		}
	}

	// The refine chain marks inherited fields and names the parent.
	_, printed, err = run(reg(t),
		`def Point class {x:Integer y:0} def Point3 refine Point {z:3} describe 'Point3'`)
	if err != nil {
		t.Fatalf("describe refined class: %v", err)
	}
	for _, frag := range []string{"Refines:", "(inherited)"} {
		if !strings.Contains(printed, frag) {
			t.Errorf("refined schema missing %q, got %q", frag, printed)
		}
	}
}

// describe on a surface-bound name renders the contract view
// (formatSurfaceSchema), including the fn-shape rendering.
func TestDescribeSurfaceSchema(t *testing.T) {
	_, printed, err := run(reg(t),
		`def Shape surface {area: (fnsig [[Self] [Float]])} describe 'Shape'`)
	if err != nil {
		t.Fatalf("describe surface: %v", err)
	}
	for _, frag := range []string{"surface", "Required operations", "area", "Conformance"} {
		if !strings.Contains(printed, frag) {
			t.Errorf("surface schema missing %q, got %q", frag, printed)
		}
	}
}

// formatSurfaceSchema declines a non-surface value.
func TestFormatSurfaceSchemaNonSurface(t *testing.T) {
	if got := formatSurfaceSchema("X", core.NewInteger(1)); got != "" {
		t.Errorf("formatSurfaceSchema(non-surface) = %q, want empty", got)
	}
}
