// licence_test.go pins the name of the repository's licence file.
//
// Every boru module lives in a subdirectory of the repository (core/go,
// parser/go, …). When the go command builds the zip of such a module it
// copies the repository's root licence into the zip only if that file is
// named exactly LICENSE — not LICENSE.md, not LICENSE.txt. The rule is in
// cmd/go/internal/modfetch and, in the form anyone can call, in
// golang.org/x/mod/zip.CreateFromVCS.
//
// A module zip without a licence is one pkg.go.dev will not document and
// licence scanners flag, for every module at once. The name is also easy
// to change back in passing, because a forge renders either spelling —
// which is how the file came to be LICENSE.md in the first place.
package docexamples

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRootLicenceIsNamedLICENSE(t *testing.T) {
	root := docRoot()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("reading the repository root: %v", err)
	}
	found := false
	for _, e := range entries {
		name := e.Name()
		if name == "LICENSE" {
			found = e.Type().IsRegular()
			continue
		}
		// A second root licence under another spelling is how the
		// rename back starts: the go command would still read LICENSE,
		// and the two would drift.
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "LICENSE") || strings.HasPrefix(upper, "LICENCE") {
			t.Errorf("root file %q: the licence must be the one file named exactly LICENSE", name)
		}
	}
	if !found {
		t.Fatalf("no regular file named exactly LICENSE at the repository root: " +
			"the go command copies no other name into a module zip")
	}
	text, err := os.ReadFile(filepath.Join(root, "LICENSE"))
	if err != nil {
		t.Fatalf("reading LICENSE: %v", err)
	}
	if !strings.Contains(string(text), "MIT License") {
		t.Errorf("LICENSE does not state the MIT License the README names")
	}
}
