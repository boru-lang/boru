package lang_test

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	lang "github.com/boru-lang/boru/lang/go"
)

// describe_examples_engine_test.go pins that the example results `describe`
// computes for a word defined after startup are the describing engine's own:
// two engines that define the same name differently each show their own
// answer, a new definition in one engine shows the new answer, and engines
// describing at once — or await branches defining words at once — share
// nothing (the race lane runs this package under -race). Help kept the
// results in one package map keyed by the example's text, and lang noted
// each such word through a hook bound to the registry that set it, which
// every fork inherited.

// describedExampleLines answers the lines of a describe's output that show
// an example of word with its result, with their spacing collapsed.
func describedExampleLines(out, word string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), word+" ") && strings.Contains(l, ";#") {
			lines = append(lines, strings.Join(strings.Fields(l), " "))
		}
	}
	return lines
}

func describeOn(t *testing.T, b *lang.Boru, src, word string) []string {
	t.Helper()
	var out bytes.Buffer
	b.SetOutput(&out)
	if _, err := b.Run(src); err != nil {
		t.Fatal(err)
	}
	return describedExampleLines(out.String(), word)
}

func engineForDescribe(t *testing.T) *lang.Boru {
	t.Helper()
	b, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDescribeExamplesAreTheEnginesOwn(t *testing.T) {
	a, b := engineForDescribe(t), engineForDescribe(t)
	gotA := describeOn(t, a, "def bump fn [[x:Integer] [Integer] [x add 1]]  describe bump", "bump")
	gotB := describeOn(t, b, "def bump fn [[x:Integer] [Integer] [x mul 10]]  describe bump", "bump")
	if want := []string{"bump 2 ;# 3"}; !slices.Equal(gotA, want) {
		t.Errorf("engine A shows %q, want %q", gotA, want)
	}
	if want := []string{"bump 2 ;# 20"}; !slices.Equal(gotB, want) {
		t.Errorf("engine B shows %q, want its own definition's %q", gotB, want)
	}
	// Described again with no new definition, the engine shows the same.
	if got := describeOn(t, a, "describe bump", "bump"); !slices.Equal(got, gotA) {
		t.Errorf("engine A described again shows %q, want %q", got, gotA)
	}
	// A new definition in the same engine shows the new answer.
	gotA = describeOn(t, a, "def bump fn [[x:Integer] [Integer] [x sub 1]]  describe bump", "bump")
	if want := []string{"bump 2 ;# 1"}; !slices.Equal(gotA, want) {
		t.Errorf("engine A after a new definition shows %q, want %q", gotA, want)
	}
}

// An example whose result documented nothing is evaluated again at the
// next describe. demo calls later, which is not yet defined: demo's example
// ends in undefined_word, which documents nothing, so describe shows the
// placeholder. Once later is defined, describing demo again shows the
// result, as it did before the results were the registry's.
func TestDescribeRetriesAnExampleLeftOut(t *testing.T) {
	b := engineForDescribe(t)
	got := describeOn(t, b, "def demo fn [[x:Integer] [Integer] [later x]]  describe demo", "demo")
	if want := []string{"demo 2 ;# ..."}; !slices.Equal(got, want) {
		t.Errorf("with later undefined, describe demo shows %q, want %q", got, want)
	}
	got = describeOn(t, b, "def later fn [[x:Integer] [Integer] [x add 1]]  describe demo", "demo")
	if want := []string{"demo 2 ;# 3"}; !slices.Equal(got, want) {
		t.Errorf("once later is defined, describe demo shows %q, want %q", got, want)
	}
	// Kept once found: described again, it shows the same.
	if again := describeOn(t, b, "describe demo", "demo"); !slices.Equal(again, got) {
		t.Errorf("described again, demo shows %q, want %q", again, got)
	}
}

func TestDescribeAtOnceInEightEngines(t *testing.T) {
	engines := make([]*lang.Boru, 8)
	for i := range engines {
		engines[i] = engineForDescribe(t)
	}
	got := make([][]string, len(engines))
	var wg sync.WaitGroup
	for i, b := range engines {
		wg.Add(1)
		go func(i int, b *lang.Boru) {
			defer wg.Done()
			var out bytes.Buffer
			b.SetOutput(&out)
			src := fmt.Sprintf("def w fn [[x:Integer] [Integer] [x add %d]]  describe w", i)
			if _, err := b.Run(src); err != nil {
				t.Error(err)
				return
			}
			got[i] = describedExampleLines(out.String(), "w")
		}(i, b)
	}
	wg.Wait()
	for i := range got {
		if want := []string{fmt.Sprintf("w 2 ;# %d", 2+i)}; !slices.Equal(got[i], want) {
			t.Errorf("engine %d shows %q, want its own definition's %q", i, got[i], want)
		}
	}
}

// Eight await branches each define a function: each branch runs on a fork,
// and each fork notes its word in its own copy, never in its parent's.
func TestAwaitBranchesDefineWordsAtOnce(t *testing.T) {
	b := engineForDescribe(t)
	var branches []string
	for i := 0; i < 8; i++ {
		branches = append(branches, fmt.Sprintf("[def f%d fn [[x:Integer] [Integer] [x add %d]] f%d 1]", i, i, i))
	}
	got, err := b.Run(`import "boru:time-util" end TimeUtil.await [` + strings.Join(branches, " ") + `]`)
	if err != nil {
		t.Fatal(err)
	}
	if s := fmt.Sprint(got); s != "[[1 2 3 4 5 6 7 8]]" {
		t.Fatalf("await answered %s, want [[1 2 3 4 5 6 7 8]]", s)
	}
}
