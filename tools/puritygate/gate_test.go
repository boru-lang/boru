package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/unitchecker"
)

// TestMain lets the test binary serve as go vet's vet tool, as the gate's
// own binary does, so the tests that run checkCalls run the analyser
// under test.
func TestMain(m *testing.M) {
	if vetToolMode(os.Args[1:]) {
		unitchecker.Main(Calls)
	}
	os.Exit(m.Run())
}

// writeTree writes each file, path → content, under root.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// standIn is a stand-in repository the go tool can list offline: the
// kernel modules, with no requirement of their own; the family list; and
// pure/go, which requires the kernel's core and imports it.
func standIn() map[string]string {
	return map[string]string{
		"core/go/go.mod":                "module github.com/boru-lang/boru/core/go\n\ngo 1.27.0\n",
		"core/go/core.go":               "package core\n\nimport \"strings\"\n\n// Upper is the stand-in kernel's API.\nfunc Upper(s string) string { return strings.ToUpper(s) }\n",
		"parser/go/go.mod":              "module github.com/boru-lang/boru/parser/go\n\ngo 1.27.0\n",
		"check/go/go.mod":               "module github.com/boru-lang/boru/check/go\n\ngo 1.27.0\n",
		"tools/puritygate/families.tsv": "# no family yet\n",
		"pure/go/go.mod":                pureMod,
		"pure/go/pure.go":               "package pure\n\nimport core \"github.com/boru-lang/boru/core/go\"\n\n// Shout is a pure word's Go.\nfunc Shout(s string) string { return core.Upper(s) + \"!\" }\n",
	}
}

const pureMod = `module github.com/boru-lang/boru/pure/go

go 1.27.0

require github.com/boru-lang/boru/core/go v0.0.0

replace github.com/boru-lang/boru/core/go => ../../core/go
`

// offline runs the go tool with no workspace and no network, as a stand-in
// repository needs.
func offline(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOPROXY", "off")
}

// standInRoot writes the stand-in repository, changed by edits (a path
// whose content is "" is removed), and returns its root.
func standInRoot(t *testing.T, edits map[string]string) string {
	t.Helper()
	files := standIn()
	for name, body := range edits {
		if body == "" {
			delete(files, name)
			continue
		}
		files[name] = body
	}
	root := t.TempDir()
	writeTree(t, root, files)
	return root
}

func TestGatePassesAPureModule(t *testing.T) {
	offline(t)
	root := standInRoot(t, nil)
	var out, errs bytes.Buffer
	if code := gate([]string{"-root", root}, &out, &errs); code != 0 {
		t.Fatalf("gate = %d, want 0\nstdout: %s\nstderr: %s", code, &out, &errs)
	}
	want := "puritygate: pure/go: pure (requirements, imports, closure on 4 platforms, calls)\n"
	if out.String() != want || errs.Len() > 0 {
		t.Errorf("stdout %q, stderr %q; want stdout %q and no stderr", &out, &errs, want)
	}
}

func TestGateFailsAnImpureModule(t *testing.T) {
	offline(t)
	root := standInRoot(t, map[string]string{
		"pure/go/pure.go": `package pure

import (
	"fmt"
	"os"
)

var count int

// Shout counts, prints and reads the environment.
func Shout(s string) string {
	count++
	fmt.Println(s)
	return os.Getenv(s)
}
`,
	})
	var out, errs bytes.Buffer
	if code := gate([]string{"-root", root}, &out, &errs); code != 1 {
		t.Fatalf("gate = %d, want 1\nstdout: %s\nstderr: %s", code, &out, &errs)
	}
	if want := "puritygate: pure/go: 3 problem(s)"; !strings.HasPrefix(out.String(), want) {
		t.Errorf("stdout %q, want it to start %q", &out, want)
	}
	for _, want := range []string{
		"puritygate: 3 problem(s) — a pure module computes and changes nothing",
		"pure/go/pure.go imports os: a standard-library package that can act",
		"pure/go/pure.go:12:2: writes package-level variable count after initialisation",
		"pure/go/pure.go:13:6: fmt.Println writes to the process's standard output",
	} {
		if !strings.Contains(errs.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, &errs)
		}
	}
}

func TestGateCannotRun(t *testing.T) {
	offline(t)
	noModule := standInRoot(t, map[string]string{"pure/go/go.mod": "", "pure/go/pure.go": "", "pure/README.md": "none yet\n"})
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"an unknown flag", []string{"-nope"}, "flag provided but not defined: -nope"},
		{"a stray argument", []string{"-root", noModule, "pure/go"}, `unexpected argument "pure/go"`},
		{"no repository", []string{"-root", filepath.Join(noModule, "absent")}, "no such file or directory"},
		{"no pure module", []string{"-root", noModule}, "the gate would pass by reading nothing"},
	} {
		var out, errs bytes.Buffer
		if code := gate(c.args, &out, &errs); code != 2 || !strings.Contains(errs.String(), c.want) {
			t.Errorf("%s: gate = %d, stderr %q; want 2 and %q", c.name, code, &errs, c.want)
		}
	}
}

func TestCheckRepositoryReportsAPartThatCannotRun(t *testing.T) {
	offline(t)
	for _, c := range []struct {
		name  string
		edits map[string]string
		want  string
	}{
		{"no kernel module", map[string]string{"check/go/go.mod": ""}, "check/go/go.mod"},
		{"no family list", map[string]string{"tools/puritygate/families.tsv": ""}, "families.tsv"},
		{"a file that does not parse", map[string]string{"pure/go/broken.go": "package pure\n\nimport (\n"}, "pure/go, imports:"},
		{"an import the go tool cannot find", map[string]string{"pure/go/more.go": "package pure\n\nimport _ \"example.com/absent/pkg\"\n"}, "pure/go, closure:"},
	} {
		root := standInRoot(t, c.edits)
		if _, err := checkRepository(root, "unused", &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want one naming %q", c.name, err, c.want)
		}
	}
}

func TestVetToolMode(t *testing.T) {
	for args, want := range map[string]bool{
		"-V=full":                 true,
		"-flags":                  true,
		"-json /tmp/b001/vet.cfg": true,
		"-root ../..":             false,
		"":                        false,
	} {
		if got := vetToolMode(strings.Fields(args)); got != want {
			t.Errorf("vetToolMode(%q) = %v, want %v", args, got, want)
		}
	}
}

func TestPureModules(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"pure/go/go.mod":             "module a\n",
		"pure/format/go/go.mod":      "module b\n",
		"pure/go/testdata/m/go.mod":  "module c\n",
		"pure/_retired/go.mod":       "module d\n",
		"pure/.cache/go.mod":         "module e\n",
		"pure/go/internal/notes.txt": "not a module\n",
	})
	got, err := pureModules(root)
	if want := []string{"pure/format/go", "pure/go"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("pureModules = %v, %v; want %v", got, err, want)
	}
	if _, err := pureModules(t.TempDir()); err == nil {
		t.Error("pureModules of a tree with no pure/ directory: no error")
	}
}

func TestReadFamilies(t *testing.T) {
	mods := []string{"pure/go", "pure/format/go"}
	for _, c := range []struct {
		name, file string
		want       map[string][]string
		err        string
	}{
		{"a row", "# the formats\n\npure/format/go\texample.com/yaml, example.com/toml\n", map[string][]string{"pure/format/go": {"example.com/yaml", "example.com/toml"}}, ""},
		{"no tab", "pure/format/go example.com/yaml\n", nil, "families.tsv:1: a row is"},
		{"no module", "pure/format/go\t \n", nil, "families.tsv:1: a row is"},
		{"no such family", "pure/nosuch/go\texample.com/jq\n", nil, "families.tsv:1: pure/nosuch/go is no module under pure/"},
		{"two rows", "pure/format/go\texample.com/yaml\npure/format/go\texample.com/toml\n", nil, "families.tsv:2: pure/format/go has a row already"},
	} {
		root := t.TempDir()
		writeTree(t, root, map[string]string{familiesFile: c.file})
		got, err := readFamilies(root, mods)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: err = %v, want %q", c.name, err, c.err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: readFamilies = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
	if _, err := readFamilies(t.TempDir(), mods); err == nil {
		t.Error("readFamilies with no file: no error")
	}
}

func TestCheckRequirements(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"core/go/go.mod":   "module github.com/boru-lang/boru/core/go\n\ngo 1.27.0\n\nrequire example.com/dec v1.0.0\n",
		"parser/go/go.mod": "module github.com/boru-lang/boru/parser/go\n\ngo 1.27.0\n\nrequire example.com/grammar v1.0.0 // indirect\n",
		"check/go/go.mod":  "module github.com/boru-lang/boru/check/go\n\ngo 1.27.0\n",
		"pure/go/go.mod": `module github.com/boru-lang/boru/pure/go

go 1.27.0

require (
	github.com/boru-lang/boru/core/go v0.0.0
	github.com/boru-lang/boru/check/go v0.0.0
	github.com/boru-lang/boru/parser/go v0.0.0
	github.com/boru-lang/boru/pure/format/go v0.0.0
	github.com/boru-lang/boru/lang/go v0.0.0
	example.com/dec v1.0.0 // indirect
	example.com/grammar v1.0.0 // indirect
	example.com/net v1.0.0
	example.com/yaml v1.0.0
)
`,
	})
	kernel, err := kernelRequirements(root)
	if want := map[string]bool{"example.com/dec": true, "example.com/grammar": true}; err != nil || !reflect.DeepEqual(kernel, want) {
		t.Fatalf("kernelRequirements = %v, %v; want %v", kernel, err, want)
	}
	for _, c := range []struct {
		family []string
		want   []string
	}{
		{nil, []string{
			"pure/go/go.mod requires github.com/boru-lang/boru/lang/go: a pure module requires the kernel (core/go, parser/go, check/go) and pure modules only",
			"pure/go/go.mod requires example.com/net, which the kernel does not",
			"pure/go/go.mod requires example.com/yaml, which the kernel does not",
		}},
		{[]string{"example.com/yaml"}, []string{
			"pure/go/go.mod requires github.com/boru-lang/boru/lang/go",
			"pure/go/go.mod requires example.com/net, which the kernel does not",
		}},
	} {
		got, err := checkRequirements(root, "pure/go", kernel, c.family)
		if err != nil || len(got) != len(c.want) {
			t.Errorf("family %v: checkRequirements = %q, %v; want %d problem(s)", c.family, got, err, len(c.want))
			continue
		}
		for i := range got {
			if !strings.HasPrefix(got[i], c.want[i]) {
				t.Errorf("family %v: problem %d = %q, want it to start %q", c.family, i, got[i], c.want[i])
			}
		}
	}
	if _, err := checkRequirements(root, "pure/absent", kernel, nil); err == nil {
		t.Error("checkRequirements of a directory with no go.mod: no error")
	}
	writeTree(t, root, map[string]string{"pure/bad/go.mod": "module\n"})
	if _, err := checkRequirements(root, "pure/bad", kernel, nil); err == nil {
		t.Error("checkRequirements of a go.mod that does not parse: no error")
	}
	if _, err := kernelRequirements(t.TempDir()); err == nil {
		t.Error("kernelRequirements with no kernel: no error")
	}
}

func TestCheckImports(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"pure/go/ok.go": `package pure

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	_ "github.com/boru-lang/boru/core/go/sub"
	_ "github.com/boru-lang/boru/pure/format/go"
	_ "example.com/yaml/v3/node"
)

var _ = fmt.Sprint(strings.ToUpper(""), core.X)
`,
		"pure/go/acts.go": `package pure

import (
	"C"
	"net/http"
	"os"
	"unsafe"

	_ "github.com/boru-lang/boru/lang/go"
	_ "example.com/net"
)
`,
		"pure/go/sub/sub.go":    "package sub\n\nimport \"time\"\n",
		"pure/go/acts_test.go":  "package pure\n\nimport \"os\"\n",
		"pure/go/gen.go":        "//go:build ignore\n\npackage main\n\nimport \"os\"\n",
		"pure/go/testdata/x.go": "package x\n\nimport \"os\"\n",
		"pure/go/nested/go.mod": "module nested\n",
		"pure/go/nested/n.go":   "package nested\n\nimport \"os\"\n",
		"pure/go/README.md":     "import \"os\"\n",
	})
	want := []string{
		`pure/go/acts.go imports C: cgo links the C library`,
		`pure/go/acts.go imports net/http: a standard-library package that can act`,
		`pure/go/acts.go imports os: a standard-library package that can act`,
		`pure/go/acts.go imports unsafe: a standard-library package that can act`,
		`pure/go/acts.go imports github.com/boru-lang/boru/lang/go: a pure package imports the kernel's packages and pure ones only`,
		`pure/go/acts.go imports example.com/net: a third-party package that is not its family's`,
		`pure/go/ok.go imports example.com/yaml/v3/node: a third-party package that is not its family's`,
		`pure/go/sub/sub.go imports time: a standard-library package that can act`,
	}
	check := func(family []string, want []string) {
		t.Helper()
		got, err := checkImports(root, "pure/go", family)
		if err != nil || len(got) != len(want) {
			t.Fatalf("family %v: checkImports = %q, %v; want %d problem(s)", family, got, err, len(want))
		}
		for i := range got {
			if !strings.HasPrefix(got[i], want[i]) {
				t.Errorf("family %v: problem %d = %q, want it to start %q", family, i, got[i], want[i])
			}
		}
	}
	check(nil, want)
	check([]string{"example.com/yaml/v3"}, append(append([]string(nil), want[:6]...), want[7]))

	writeTree(t, root, map[string]string{"pure/go/broken.go": "package pure\n\nimport (\n"})
	if _, err := checkImports(root, "pure/go", nil); err == nil {
		t.Error("checkImports of a file that does not parse: no error")
	}
	if _, err := checkImports(root, "pure/absent", nil); err == nil {
		t.Error("checkImports of a directory that is not there: no error")
	}
}

func TestCheckClosure(t *testing.T) {
	offline(t)
	everywhere := "(this machine, linux/amd64, darwin/arm64, windows/amd64)"
	for _, c := range []struct {
		name  string
		edits map[string]string
		want  []string
	}{
		{"the kernel's own packages", nil, nil},
		{"a process through the kernel", map[string]string{
			"core/go/run.go": "package core\n\nimport _ \"os/exec\"\n",
		}, []string{
			"github.com/boru-lang/boru/pure/go reaches os/exec: github.com/boru-lang/boru/pure/go → github.com/boru-lang/boru/core/go → os/exec " + everywhere,
		}},
		{"cgo", map[string]string{
			"core/go/cgo.go": "package core\n\n// int answer(void) { return 42; }\nimport \"C\"\n",
		}, []string{
			"github.com/boru-lang/boru/pure/go reaches github.com/boru-lang/boru/core/go, which has cgo files: github.com/boru-lang/boru/pure/go → github.com/boru-lang/boru/core/go " + everywhere,
			"github.com/boru-lang/boru/pure/go reaches runtime/cgo: github.com/boru-lang/boru/pure/go → github.com/boru-lang/boru/core/go → runtime/cgo " + everywhere,
		}},
		{"a file for one platform", map[string]string{
			"core/go/dial_windows.go": "package core\n\nimport _ \"net\"\n",
		}, []string{
			"github.com/boru-lang/boru/pure/go reaches net: github.com/boru-lang/boru/pure/go → github.com/boru-lang/boru/core/go → net (windows/amd64)",
		}},
	} {
		root := standInRoot(t, c.edits)
		got, err := checkClosure(root, "pure/go")
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: checkClosure =\n%q, %v\nwant\n%q", c.name, got, err, c.want)
		}
	}
	root := standInRoot(t, map[string]string{"pure/go/go.mod": "// no module directive\n"})
	if _, err := checkClosure(root, "pure/go"); err == nil || !strings.Contains(err.Error(), "no module directive") {
		t.Errorf("checkClosure of a go.mod with no module: err = %v", err)
	}
	if _, err := checkClosure(root, "pure/absent"); err == nil {
		t.Error("checkClosure of a directory with no go.mod: no error")
	}
	root = standInRoot(t, map[string]string{"pure/go/pure.go": ""})
	if _, err := checkClosure(root, "pure/go"); err == nil || !strings.Contains(err.Error(), "no package of github.com/boru-lang/boru/pure/go") {
		t.Errorf("checkClosure of a module with no package: err = %v", err)
	}
}

func TestReadGraph(t *testing.T) {
	graph, cgo, roots, err := readGraph([]byte("m:: a C\nm/sub:cgo: m\na::\nruntime/cgo:cgo:\n"), "m")
	if err != nil ||
		!reflect.DeepEqual(graph, map[string][]string{"m": {"a", "runtime/cgo"}, "m/sub": {"m"}, "a": {}, "runtime/cgo": {}}) ||
		!reflect.DeepEqual(cgo, []string{"m/sub"}) || !reflect.DeepEqual(roots, []string{"m", "m/sub"}) {
		t.Errorf("readGraph = %v, %v, %v, %v", graph, cgo, roots, err)
	}
	if _, _, _, err := readGraph([]byte("no colons here\n"), "m"); err == nil {
		t.Error("readGraph of a malformed line: no error")
	}
	if _, _, _, err := readGraph([]byte("a::\n"), "m"); err == nil {
		t.Error("readGraph with no package of the module: no error")
	}
}

func TestImportChain(t *testing.T) {
	graph := map[string][]string{"m": {"a", "b"}, "a": {"c"}, "b": {"d"}, "d": {"c"}}
	if got := importChain(graph, "m", "c"); !reflect.DeepEqual(got, []string{"m", "a", "c"}) {
		t.Errorf("importChain(m, c) = %v, want the shortest chain [m a c]", got)
	}
	if got := importChain(graph, "a", "d"); got != nil {
		t.Errorf("importChain(a, d) = %v, want nil", got)
	}
}

func TestCheckCalls(t *testing.T) {
	offline(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got, err := checkCalls(standInRoot(t, nil), "pure/go", self)
	if err != nil || got != nil {
		t.Errorf("checkCalls of a pure module = %q, %v; want nothing", got, err)
	}
	root := standInRoot(t, map[string]string{
		"pure/go/say.go": "package pure\n\nimport \"fmt\"\n\n// Say prints.\nfunc Say() { fmt.Println(\"x\") }\n",
	})
	got, err = checkCalls(root, "pure/go", self)
	want := "pure/go/say.go:6:18: fmt.Println writes to the process's standard output"
	if err != nil || len(got) != 1 || !strings.HasPrefix(got[0], want) {
		t.Errorf("checkCalls = %q, %v; want one problem starting %q", got, err, want)
	}
}
