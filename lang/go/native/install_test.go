package native

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The language is installed as sets of words (langSets, core's Install),
// and the kernel keeps each word's signatures in the one order they sort
// in. These tests hold the two promises that follows from: the sets give
// the same table in any order, and a registry that has a set already
// keeps each of its signatures once.

// buildFromSets installs sets on a fresh kernel registry in the order
// given and returns it marked ready. With readyAt in range, the registry
// is marked ready before the readyAt-th set, so the sets after it are
// installed on a ready registry and the finishing steps run again after
// each.
func buildFromSets(t *testing.T, sets []func(*Registry) error, readyAt int) *Registry {
	t.Helper()
	r, err := newEngRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for i, install := range sets {
		if i == readyAt {
			r.MarkReady()
		}
		if err := install(r); err != nil {
			t.Fatalf("set %d: %v", i, err)
		}
	}
	r.MarkReady()
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLangSetsInstallInAnyOrder(t *testing.T) {
	want := dumpSignatureTable(buildFromSets(t, langSets(), -1))
	check := func(name string, sets []func(*Registry) error, readyAt int) {
		t.Helper()
		if got := dumpSignatureTable(buildFromSets(t, sets, readyAt)); got != want {
			t.Fatalf("%s (ready before set %d): the table is not the canonical order's\n%s",
				name, readyAt, firstDiff(want, got))
		}
	}

	reversed := langSets()
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	check("reversed", reversed, -1)
	check("reversed", reversed, len(reversed)/2)

	rng := rand.New(rand.NewPCG(2026, 12))
	for trial := range 24 {
		sets := langSets()
		rng.Shuffle(len(sets), func(i, j int) { sets[i], sets[j] = sets[j], sets[i] })
		readyAt := -1
		if trial%2 == 1 {
			readyAt = rng.IntN(len(sets))
		}
		check("shuffled", sets, readyAt)
	}
}

func TestLangSetsInstallOnce(t *testing.T) {
	r := buildFromSets(t, langSets(), -1)
	want := dumpSignatureTable(r)
	// Every set again, and the language's Register on top: each Install
	// finds its name recorded and does nothing.
	for _, install := range langSets() {
		if err := install(r); err != nil {
			t.Fatal(err)
		}
	}
	Register(r)
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	if got := dumpSignatureTable(r); got != want {
		t.Fatalf("a second install changed the table\n%s", firstDiff(want, got))
	}
	if !r.Installed("lang/math") || !r.Installed("basic/definitions") {
		t.Fatal("the sets are recorded as installed")
	}
	if r.Installed("lang/no-such-set") {
		t.Fatal("a set never installed is not recorded")
	}
}

// signatureLines renders the signatures r holds for name, in its order.
func signatureLines(r *Registry, name string) (string, int) {
	fn := r.Lookup(name)
	if fn == nil {
		return "", 0
	}
	var b strings.Builder
	for i := range fn.Signatures {
		b.WriteString(renderSig(&fn.Signatures[i]))
		b.WriteByte('\n')
	}
	return b.String(), len(fn.Signatures)
}

// A module's sub-registry is a default registry, and seeding it with the
// language (initModuleRegistry) once registered the list words and def's
// keyword forms on it a second time: def had 95 signatures there for 47.
func TestModuleRegistryHoldsEachSignatureOnce(t *testing.T) {
	r := seam5Reg(t)
	sub := captureSubRegistry(t)
	dir := t.TempDir()
	r.BaseDir = dir
	lib := "def twice fn [[n:Integer] [Integer] [n mul 2]]\nexport \"Lib\" {twice: twice/v}\n"
	if err := os.WriteFile(filepath.Join(dir, "lib.boru"), []byte(lib), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := seam5Run(r, `import "./lib.boru" Lib.twice 21`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].String() != "42" {
		t.Fatalf("the module's function answers: got %v", out)
	}
	child := sub()
	if child == nil {
		t.Fatal("no module registry was made")
	}
	for _, name := range r.Defs.Names() {
		want, n := signatureLines(r, name)
		// export is the module's own: the module registry replaces the
		// top level's no-op with the handler that collects its exports.
		if n == 0 || name == "export" {
			continue
		}
		if got, _ := signatureLines(child, name); got != want {
			t.Fatalf("%s: the module registry's signatures are not the importer's\n%s",
				name, firstDiff(want, got))
		}
	}
	if _, n := signatureLines(child, "def"); n == 0 || n > 60 {
		t.Fatalf("def holds each of its signatures once in the module registry: got %d", n)
	}
}

// The scalar defaults are a finishing step: it attaches a word's defaults
// the first time it finds the word, and leaves a word it has done, or one
// no set has registered, as it is.
func TestScalarOpDefaultsStep(t *testing.T) {
	bare, err := newEngRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := finishScalarOpDefaults(bare, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	if err := bare.Err(); err != nil {
		t.Fatalf("a word no set registered is skipped, not refused: %v", err)
	}
	if bare.Lookup("add") != nil {
		t.Fatal("no defaults are attached to a word no set registered")
	}

	r := buildFromSets(t, langSets(), -1)
	want, n := signatureLines(r, "add")
	coreDefaults := 0
	for i := range r.Lookup("add").Signatures {
		if r.Lookup("add").Signatures[i].CoreDefault {
			coreDefaults++
		}
	}
	if coreDefaults == 0 {
		t.Fatalf("add carries its scalar defaults: %d signatures, none a default", n)
	}
	// A set installed on the ready registry runs the step again: every word
	// is done, so it attaches nothing twice.
	if err := r.Install("test/after-ready", func(*Registry) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got, _ := signatureLines(r, "add"); got != want {
		t.Fatalf("a second run attached the defaults again\n%s", firstDiff(want, got))
	}
	// A run handed an empty record attaches them again: the record the
	// registry keeps is what keeps a run from repeating one.
	if err := finishScalarOpDefaults(r, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	if _, again := signatureLines(r, "add"); again != n+coreDefaults {
		t.Fatalf("a step with no record attaches each default once more: %d, want %d", again, n+coreDefaults)
	}
}

// A host that wraps the module seeding to add words of its own has them in
// a module's modules too: seeding a module installs the language and keeps
// the module configuration its importer handed down.
func TestModuleSeedingKeepsTheHostsWrapper(t *testing.T) {
	r := seam5Reg(t)
	prev := r.Modules.InitFunc
	seeded := 0
	r.Modules.InitFunc = func(child *Registry) {
		prev(child)
		seeded++
		child.RegisterNativeFunc(NativeFunc{Name: "host-seven", Signatures: []Signature{{
			Args: []*Type{},
			Impl: Go(func([]Value, map[string]Value, []Value, *Registry) ([]Value, error) {
				return []Value{NewInteger(7)}, nil
			}),
			Returns:    []*Type{TInteger},
			BarrierPos: -1,
		}}})
	}
	dir := t.TempDir()
	r.BaseDir = dir
	files := map[string]string{
		"inner.boru": "def s (host-seven)\nexport \"Inner\" {seven: s}\n",
		"outer.boru": "import \"./inner.boru\"\ndef s Inner.seven\nexport \"Outer\" {seven: s}\n",
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := seam5Run(r, `import "./outer.boru" Outer.seven`)
	if err != nil {
		t.Fatalf("the host's word reaches the module a module imports: %v", err)
	}
	if len(out) != 1 || out[0].String() != "7" || seeded != 2 {
		t.Fatalf("both modules are seeded by the host's wrapper: got %v after %d seedings", out, seeded)
	}
	// The negative half: without the wrapper the word is the host's alone.
	plain := seam5Reg(t)
	plain.BaseDir = dir
	if _, err := seam5Run(plain, `import "./outer.boru" Outer.seven`); err == nil ||
		!strings.Contains(err.Error(), "undefined_word") {
		t.Fatalf("a module seeded by the language alone has no host word: %v", err)
	}
}
