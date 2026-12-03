// fromrepo_copies_test.go holds the copies of fromRepo together.
//
// A test that reads a file the repository keeps outside its module — a spec
// corpus beside the module, another module's fixture, a document — asks for
// the path through fromRepo, which skips the test where the repository is
// not around the module: the module cache a consumer tests a dependency
// from (scripts/test-modcache.sh runs the published modules' tests there).
//
// The helper cannot be imported. The modules it serves are published, and
// a package they shared would be one more module each of them required.
// So it is copied — one fromrepo_test.go per test package — and each copy
// states where the repository's root is from its own directory. Two things
// could then go wrong without a sound, and the tests here make them loud:
//
//   - a repoRoot that does not reach the root. fromRepo takes the go.work
//     it finds there to mean "the repository is here, so a missing path is
//     a failure". With a wrong repoRoot it finds none, and a corpus that
//     moved would skip its suite inside the repository instead of failing;
//   - a copy that drifted from the others: a fix made in one place.
//
// And the helper's three answers are run, not read: the last test builds a
// module around one copy and has go test it with and without a repository.
package docexamples

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	fromRepoRootRe    = regexp.MustCompile(`(?m)^const repoRoot = "([^"]*)"$`)
	fromRepoPackageRe = regexp.MustCompile(`(?m)^package \w+$`)
)

// fromRepoCopies returns every fromrepo_test.go in the workspace's modules.
func fromRepoCopies(t *testing.T) []string {
	t.Helper()
	root := docRoot()
	work, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		t.Fatalf("reading go.work: %v", err)
	}
	var copies []string
	for _, dir := range workspaceModules(t, string(work)) {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && d.Name() == "fromrepo_test.go" {
				copies = append(copies, path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", dir, err)
		}
	}
	if len(copies) == 0 {
		t.Fatalf("no fromrepo_test.go in any workspace module: the walk found nothing to hold")
	}
	return copies
}

// fromRepoText is a copy with its two own lines — the package clause and
// the repoRoot — set to the ones given.
func fromRepoText(src, pkg, repoRoot string) string {
	src = fromRepoPackageRe.ReplaceAllLiteralString(src, "package "+pkg)
	return fromRepoRootRe.ReplaceAllLiteralString(src, `const repoRoot = "`+repoRoot+`"`)
}

func TestFromRepoCopies(t *testing.T) {
	rootInfo, err := os.Stat(docRoot())
	if err != nil {
		t.Fatalf("the repository root: %v", err)
	}
	texts := map[string][]string{} // a copy's text, its own two lines aside → the copies that have it
	for _, path := range fromRepoCopies(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		src := string(data)
		m := fromRepoRootRe.FindStringSubmatch(src)
		if m == nil {
			t.Errorf("%s: no `const repoRoot = \"…\"` line", path)
			continue
		}
		claimed := filepath.Join(filepath.Dir(path), filepath.FromSlash(m[1]))
		if info, err := os.Stat(claimed); err != nil || !os.SameFile(info, rootInfo) {
			t.Errorf("%s: repoRoot %q is %s, which is not the repository's root — "+
				"fromRepo would find no go.work there and skip, inside the repository, a test whose file is gone",
				path, m[1], filepath.Clean(claimed))
		}
		text := fromRepoText(src, "p", ".")
		texts[text] = append(texts[text], path)
	}
	if len(texts) > 1 {
		var groups []string
		for _, paths := range texts {
			groups = append(groups, strings.Join(paths, " "))
		}
		sort.Strings(groups)
		t.Errorf("the copies of fromRepo are %d texts, beyond each one's package clause and repoRoot — "+
			"the helper is one text, copied, and a change to it is made in every copy:\n  %s",
			len(texts), strings.Join(groups, "\n  "))
	}
}

// TestFromRepoDecides runs the helper. A module is laid out around one copy,
// one directory below a stand-in root, and go test runs it three times: with
// no repository around it, with one, and with the file it asks for.
func TestFromRepoDecides(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command on PATH to run the helper with")
	}
	copies := fromRepoCopies(t)
	data, err := os.ReadFile(copies[0])
	if err != nil {
		t.Fatal(err)
	}
	goMod, err := os.ReadFile(filepath.Join(docRoot(), "core", "go", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	floor := goDirectiveRe.FindStringSubmatch(string(goMod))
	if floor == nil {
		t.Fatal("core/go/go.mod has no go directive")
	}

	root := t.TempDir()
	mod := filepath.Join(root, "mod")
	if err := os.Mkdir(mod, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(mod, "go.mod"), "module example.test/probe\n\ngo "+floor[1]+"\n")
	write(filepath.Join(mod, "fromrepo_test.go"), fromRepoText(string(data), "probe", ".."))
	write(filepath.Join(mod, "probe_test.go"), `package probe

import (
	"path/filepath"
	"testing"
)

// Inside reads a file of the module's own: there wherever the module is.
func TestInside(t *testing.T) {
	if got := fromRepo(t, "go.mod"); got != "go.mod" {
		t.Fatalf("fromRepo returned %q for a path that is there", got)
	}
}

// Beside reads one the repository keeps next to the module.
func TestBeside(t *testing.T) {
	fromRepo(t, filepath.Join(repoRoot, "corpus"))
}
`)

	// run returns go test's verdict on each of the two tests.
	run := func() (inside, beside string) {
		t.Helper()
		cmd := exec.Command("go", "test", "-count=1", "-v", ".")
		cmd.Dir = mod
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
		out, _ := cmd.CombinedOutput() // a failing test is one of the answers
		verdict := func(name string) string {
			for _, v := range []string{"PASS", "FAIL", "SKIP"} {
				if strings.Contains(string(out), "--- "+v+": "+name+" ") {
					return v
				}
			}
			t.Fatalf("go test reported no verdict for %s:\n%s", name, out)
			return ""
		}
		return verdict("TestInside"), verdict("TestBeside")
	}

	// The module alone — a module cache: the test that reads beside the
	// module is skipped, the one that reads inside it runs.
	if inside, beside := run(); inside != "PASS" || beside != "SKIP" {
		t.Errorf("no repository around the module: inside %s, beside %s; want PASS, SKIP", inside, beside)
	}
	// The repository is here and the file is not: that is a failure. A skip
	// would let a suite whose corpus moved pass by reading nothing.
	write(filepath.Join(root, "go.work"), "go "+floor[1]+"\n\nuse ./mod\n")
	if inside, beside := run(); inside != "PASS" || beside != "FAIL" {
		t.Errorf("a repository around the module, the file missing: inside %s, beside %s; want PASS, FAIL", inside, beside)
	}
	// The repository is here and so is the file.
	write(filepath.Join(root, "corpus"), "")
	if inside, beside := run(); inside != "PASS" || beside != "PASS" {
		t.Errorf("a repository around the module, the file there: inside %s, beside %s; want PASS, PASS", inside, beside)
	}
}
