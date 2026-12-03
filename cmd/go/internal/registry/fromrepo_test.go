package registry

import (
	"os"
	"path/filepath"
	"testing"
)

// repoRoot is the repository's root, from this package's directory.
const repoRoot = "../../../.."

// fromRepo returns path — a file or a directory this test reads from the
// repository, outside the module's own directory — and skips the test when
// the repository is not around the module. That is how a consumer meets
// the module: `go test` of a dependency runs in the module cache, where a
// module zip unpacks to the module's directory and nothing beside it.
//
// Inside the repository a missing path FAILS. The workspace file at
// repoRoot says the repository is here, so the path was moved or deleted,
// and a test that skipped then would pass by reading nothing.
//
// One copy per test package that reads beyond its module, each with its
// own repoRoot: test/go/docexamples (fromrepo_copies_test.go) holds every
// copy to this text and every repoRoot to the repository's root, and runs
// the three answers. `make test-modcache` runs the published modules'
// tests from a module cache, which is what finds a test that did not ask.
func fromRepo(t *testing.T, path string) string {
	t.Helper()
	_, err := os.Stat(path)
	if err == nil {
		return path
	}
	work := filepath.Join(repoRoot, "go.work")
	if _, werr := os.Stat(work); werr == nil {
		t.Fatalf("%v — and the repository is here (%s), so the path this test reads from it is gone", err, work)
	}
	t.Skipf("%v: the repository is not around this module (no %s) — a module zip carries the module's own directory alone", err, work)
	return path
}
